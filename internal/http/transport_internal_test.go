package http

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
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
