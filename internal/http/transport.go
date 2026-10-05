package http

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

const (
	dialTimeout          = 30 * time.Second
	tlsHandshakeTimeout  = 10 * time.Second
	defaultRequestWindow = 60 * time.Second
	pemBlockPrefix       = "-----BEGIN"
)

// Clients holds the two HTTP clients that share one TLS-aware transport.
// JSON carries a whole-request timeout and suits small API calls. Stream has
// no whole-request timeout, so a long download is bounded by its context once
// the response headers have arrived.
type Clients struct {
	JSON   *http.Client
	Stream *http.Client
}

// NewClients builds the JSON and stream clients for the given configuration.
// It fails with boshapi.ErrInvalidCACert when CACert cannot be used.
func NewClients(cfg *boshapi.Config) (*Clients, error) {
	transport, err := newTransport(cfg)
	if err != nil {
		return nil, err
	}

	timeout := cfg.HTTPTimeout
	if timeout <= 0 {
		timeout = defaultRequestWindow
	}

	return &Clients{
		JSON:   &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: noRedirect},
		Stream: &http.Client{Transport: transport, CheckRedirect: noRedirect},
	}, nil
}

// noRedirect stops net/http following a redirect. The director answers a
// task-creating request with a 302 whose Location header is the result, and
// following a 307 or 308 would resend a mutation's body.
func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// newTransport returns a transport cloned from http.DefaultTransport that
// trusts the system roots plus cfg.CACert.
func newTransport(cfg *boshapi.Config) (*http.Transport, error) {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}

	if cfg.CACert != "" {
		err := addCACert(pool, cfg.CACert)
		if err != nil {
			return nil, err
		}
	}

	headerTimeout := cfg.HTTPTimeout
	if headerTimeout <= 0 {
		headerTimeout = defaultRequestWindow
	}

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{}
	}

	transport := base.Clone()
	transport.DialContext = (&net.Dialer{Timeout: dialTimeout, KeepAlive: dialTimeout}).DialContext
	transport.TLSHandshakeTimeout = tlsHandshakeTimeout
	transport.ResponseHeaderTimeout = headerTimeout
	transport.TLSClientConfig = &tls.Config{
		RootCAs:            pool,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.SkipTLSVerify, // #nosec G402 -- opt-in through Config.SkipTLSVerify
	}

	return transport, nil
}

// addCACert adds the PEM text, or the PEM file whose path is given, to pool.
func addCACert(pool *x509.CertPool, caCert string) error {
	pemData := []byte(caCert)

	if !strings.HasPrefix(strings.TrimSpace(caCert), pemBlockPrefix) {
		data, err := os.ReadFile(caCert)
		if err != nil {
			return fmt.Errorf("%w: CACert does not start with %q, so it was read as the file path %q, "+
				"which could not be read (%w); check that the path exists and is readable, "+
				"or pass the certificate itself as PEM text", boshapi.ErrInvalidCACert, pemBlockPrefix, caCert, err)
		}

		pemData = data
	}

	if !pool.AppendCertsFromPEM(pemData) {
		return fmt.Errorf("%w: the PEM held no certificates; check that CACert contains "+
			"at least one -----BEGIN CERTIFICATE----- block", boshapi.ErrInvalidCACert)
	}

	return nil
}
