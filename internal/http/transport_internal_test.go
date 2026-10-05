package http

import (
	"crypto/tls"
	"crypto/x509"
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
