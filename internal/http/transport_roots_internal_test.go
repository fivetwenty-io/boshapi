package http

import (
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// warnRecorder is a logger that keeps its warnings.
type warnRecorder struct {
	mu       sync.Mutex
	warnings []map[string]interface{}
}

func (*warnRecorder) Debug(string, map[string]interface{}) {}
func (*warnRecorder) Info(string, map[string]interface{})  {}
func (*warnRecorder) Error(string, map[string]interface{}) {}

func (r *warnRecorder) Warn(_ string, fields map[string]interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.warnings = append(r.warnings, fields)
}

// privateCA returns the certificate a test server presents, as PEM text.
func privateCA(t *testing.T) (string, *x509.Certificate) {
	t.Helper()

	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	cert := server.Certificate()

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})), cert
}

func TestNewTransportTrustsCACertAloneWhenTheSystemRootsCannotLoad(t *testing.T) {
	t.Parallel()

	caPEM, cert := privateCA(t)
	logger := &warnRecorder{}

	transport, err := newTransportWithRoots(&boshapi.Config{CACert: caPEM, Logger: logger}, failingRoots)
	require.NoError(t, err)

	want := x509.NewCertPool()
	want.AddCert(cert)

	assert.True(t, transport.TLSClientConfig.RootCAs.Equal(want), "only CACert is trusted")
	assert.False(t, transport.TLSClientConfig.InsecureSkipVerify)

	require.Len(t, logger.warnings, 1)
	assert.Equal(t, errNoSystemRoots.Error(), logger.warnings[0]["error"])
}

func TestNewTransportTrustsCACertAloneWithoutALogger(t *testing.T) {
	t.Parallel()

	caPEM, cert := privateCA(t)

	transport, err := newTransportWithRoots(&boshapi.Config{CACert: caPEM}, failingRoots)
	require.NoError(t, err)

	want := x509.NewCertPool()
	want.AddCert(cert)

	assert.True(t, transport.TLSClientConfig.RootCAs.Equal(want))
}

func TestNewTransportStillRefusesABadCACertWhenTheSystemRootsCannotLoad(t *testing.T) {
	t.Parallel()

	logger := &warnRecorder{}
	cfg := &boshapi.Config{CACert: "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n", Logger: logger}

	transport, err := newTransportWithRoots(cfg, failingRoots)
	require.ErrorIs(t, err, boshapi.ErrInvalidCACert)
	assert.Nil(t, transport)
	assert.Empty(t, logger.warnings, "a transport that was not built warns of nothing")
}

func TestNewTransportDoesNotWarnWhenTheSystemRootsLoad(t *testing.T) {
	t.Parallel()

	caPEM, _ := privateCA(t)
	logger := &warnRecorder{}

	_, err := newTransportWithRoots(&boshapi.Config{CACert: caPEM, Logger: logger},
		func() (*x509.CertPool, error) { return x509.NewCertPool(), nil })
	require.NoError(t, err)
	assert.Empty(t, logger.warnings)
}
