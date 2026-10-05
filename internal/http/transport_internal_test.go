package http

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTransportSettings(t *testing.T) {
	t.Parallel()

	transport, err := newTransport(&boshapi.Config{HTTPTimeout: 7 * time.Second, SkipTLSVerify: true})
	require.NoError(t, err)

	assert.Equal(t, 7*time.Second, transport.ResponseHeaderTimeout)
	assert.Equal(t, 10*time.Second, transport.TLSHandshakeTimeout)
	assert.EqualValues(t, tls.VersionTLS12, transport.TLSClientConfig.MinVersion)
	assert.True(t, transport.TLSClientConfig.InsecureSkipVerify)
	assert.NotNil(t, transport.TLSClientConfig.RootCAs)
}

var errNoSystemRoots = errors.New("the keychain is locked")

func failingRoots() (*x509.CertPool, error) { return nil, errNoSystemRoots }

func TestNewTransportFailsWhenTheSystemRootsCannotLoad(t *testing.T) {
	t.Parallel()

	transport, err := newTransportWithRoots(&boshapi.Config{}, failingRoots)
	require.ErrorIs(t, err, errNoSystemRoots)
	assert.Nil(t, transport)
	assert.Contains(t, err.Error(), "system certificate roots")
	assert.Contains(t, err.Error(), "CACert")
	assert.Contains(t, err.Error(), "SkipTLSVerify")
	assert.Contains(t, err.Error(), "trust store")
}

func TestNewTransportDoesNotNeedTheSystemRootsWhenVerificationIsOff(t *testing.T) {
	t.Parallel()

	transport, err := newTransportWithRoots(&boshapi.Config{SkipTLSVerify: true}, failingRoots)
	require.NoError(t, err)
	assert.True(t, transport.TLSClientConfig.InsecureSkipVerify)
}

// certPEM returns a certificate as PEM text, as a test server presents it.
func certPEM(t *testing.T) (string, *x509.Certificate) {
	t.Helper()

	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	cert := server.Certificate()

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})), cert
}

func TestAddCACertReadsPEMTextThatHasAPreamble(t *testing.T) {
	t.Parallel()

	pemText, cert := certPEM(t)

	// openssl x509 -text writes the certificate's details before the PEM.
	withPreamble := "Certificate:\n    Data:\n        Version: 3 (0x2)\n        Serial Number: 1\n" + pemText

	got := x509.NewCertPool()
	require.NoError(t, addCACert(got, withPreamble))

	want := x509.NewCertPool()
	want.AddCert(cert)

	assert.True(t, got.Equal(want), "the certificate after the preamble is trusted")
}

func TestAddCACertDoesNotEchoAHugeValueThatIsNotAFile(t *testing.T) {
	t.Parallel()

	blob := strings.Repeat("not a path nor a pem ", 500)

	err := addCACert(x509.NewCertPool(), blob)
	require.ErrorIs(t, err, boshapi.ErrInvalidCACert)

	assert.Less(t, len(err.Error()), 1500, "the error must not repeat the whole value")
	assert.Contains(t, err.Error(), "not a path nor a pem", "it still shows how the value starts")
	assert.Contains(t, err.Error(), "-----BEGIN", "it says what a PEM value starts with")
}

func TestAddCACertRefusesABundleWithACorruptBlock(t *testing.T) {
	t.Parallel()

	good, _ := certPEM(t)

	notBase64 := "-----BEGIN CERTIFICATE-----\n%%% this is not base64 %%%\n-----END CERTIFICATE-----\n"
	notDER := string(pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: []byte(base64.StdEncoding.EncodeToString([]byte("not a certificate"))),
	}))

	// A block with PEM headers is not read as a certificate, even when its
	// body is one, so the same certificate that parses without headers must
	// be refused with them.
	goodBlock, _ := pem.Decode([]byte(good))
	require.NotNil(t, goodBlock)

	withHeaders := string(pem.EncodeToMemory(&pem.Block{
		Type:    "CERTIFICATE",
		Headers: map[string]string{"Proc-Type": "4,ENCRYPTED"},
		Bytes:   goodBlock.Bytes,
	}))

	tests := map[string]struct {
		bundle string
		want   []string
	}{
		"a block with PEM headers, after a good one": {
			bundle: good + withHeaders, want: []string{"2 -----BEGIN CERTIFICATE-----", "only 1 of them", "every block"},
		},
		"a block that is not base64, after a good one": {
			bundle: good + notBase64, want: []string{"2 -----BEGIN CERTIFICATE-----", "only 1 of them", "every block"},
		},
		"a block that is not a certificate": {
			bundle: good + notDER, want: []string{"certificate 2", "complete, unmodified copy"},
		},
		"a corrupt block before a good one": {
			bundle: notDER + good, want: []string{"certificate 1", "complete, unmodified copy"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := addCACert(x509.NewCertPool(), test.bundle)
			require.ErrorIs(t, err, boshapi.ErrInvalidCACert)

			for _, text := range test.want {
				assert.Contains(t, err.Error(), text)
			}
		})
	}
}

func TestAddCACertTrustsEveryCertificateOfAGoodBundle(t *testing.T) {
	t.Parallel()

	good, cert := certPEM(t)

	pool := x509.NewCertPool()
	require.NoError(t, addCACert(pool, "# my CAs\n"+good+"\nsome text between\n"+good+"trailing text\n"))

	want := x509.NewCertPool()
	want.AddCert(cert)

	assert.True(t, pool.Equal(want))
}

func TestNewTransportVerifiesCertificatesUnlessToldNotTo(t *testing.T) {
	t.Parallel()

	// A stub loader keeps the test off the real system roots, which differ
	// from one machine to the next.
	_, cert := certPEM(t)
	stubRoots := x509.NewCertPool()
	stubRoots.AddCert(cert)

	transport, err := newTransportWithRoots(&boshapi.Config{}, func() (*x509.CertPool, error) { return stubRoots, nil })
	require.NoError(t, err)

	assert.False(t, transport.TLSClientConfig.InsecureSkipVerify, "verification is on when SkipTLSVerify is unset")
	assert.EqualValues(t, tls.VersionTLS12, transport.TLSClientConfig.MinVersion)
	assert.True(t, transport.TLSClientConfig.RootCAs.Equal(stubRoots), "the roots are the loader's")
	assert.Equal(t, defaultRequestWindow, transport.ResponseHeaderTimeout, "a zero HTTPTimeout is the 60 second window")
}
