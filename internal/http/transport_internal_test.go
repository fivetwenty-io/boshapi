package http

import (
	"crypto/tls"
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
