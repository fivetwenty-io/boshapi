package http_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HTTP/2 frame types, flags, and the error code that the bare server in
// refusingH2Server reads and writes (RFC 9113, section 6).
const (
	h2FrameData     = 0x0
	h2FrameHeaders  = 0x1
	h2FrameRST      = 0x3
	h2FrameSettings = 0x4
	h2FramePing     = 0x6
	h2FrameWindow   = 0x8

	h2FlagEndStream  = 0x1
	h2FlagAck        = 0x1
	h2FlagEndHeaders = 0x4
	h2FlagPadded     = 0x8

	h2RefusedStream = 0x7

	h2ClientPreface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"

	// h2TaskAnswer is the HPACK block of a 302 to /tasks/7 with an empty
	// body. It holds :status 302, location /tasks/7, and content-length 0,
	// each a literal without indexing that names its header by its index in
	// the static table (RFC 7541, appendix A).
	h2TaskAnswer = "\x08\x03302" + "\x0f\x1f\x08/tasks/7" + "\x0f\x0d\x010"
)

// h2Stream is what refusingH2Server saw of one stream.
type h2Stream struct {
	endStream bool
	dataBytes int
}

// refusingH2Server is a bare HTTP/2 server over TLS. It refuses the first
// stream with RST_STREAM REFUSED_STREAM, as a proxy at its stream limit or in
// a graceful shutdown does, which tells the client the request was not
// processed and may be sent again. It answers every later stream with a 302
// to /tasks/7, the director's answer to an upload.
type refusingH2Server struct {
	addr string

	mu      sync.Mutex
	streams []*h2Stream
	byID    map[uint32]*h2Stream
}

func newRefusingH2Server(t *testing.T) *refusingH2Server {
	t.Helper()

	certSource := httptest.NewTLSServer(nil)
	cert := certSource.TLS.Certificates[0]

	certSource.Close()

	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"h2"},
		MinVersion:   tls.VersionTLS12,
	})
	require.NoError(t, err)

	server := &refusingH2Server{addr: listener.Addr().String(), byID: map[uint32]*h2Stream{}}

	var (
		connMu sync.Mutex
		conns  []net.Conn
	)

	t.Cleanup(func() {
		_ = listener.Close()

		connMu.Lock()
		defer connMu.Unlock()

		for _, conn := range conns {
			_ = conn.Close()
		}
	})

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			connMu.Lock()
			conns = append(conns, conn)
			connMu.Unlock()

			go server.serve(conn)
		}
	}()

	return server
}

// seen returns a copy of the streams the server saw, in order.
func (s *refusingH2Server) seen() []h2Stream {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]h2Stream, 0, len(s.streams))
	for _, stream := range s.streams {
		out = append(out, *stream)
	}

	return out
}

func (s *refusingH2Server) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	_, err := io.ReadFull(conn, make([]byte, len(h2ClientPreface)))
	if err != nil {
		return
	}

	if writeH2Frame(conn, h2FrameSettings, 0, 0, nil) != nil {
		return
	}

	header := make([]byte, 9)

	for {
		_, err := io.ReadFull(conn, header)
		if err != nil {
			return
		}

		length := int(header[0])<<16 | int(header[1])<<8 | int(header[2])
		payload := make([]byte, length)

		_, err = io.ReadFull(conn, payload)
		if err != nil {
			return
		}

		err = s.handle(conn, header, payload)
		if err != nil {
			return
		}
	}
}

// handle answers one frame, whose 9-byte header is header.
func (s *refusingH2Server) handle(conn net.Conn, header, payload []byte) error {
	frameType, flags := header[3], header[4]
	streamID := binary.BigEndian.Uint32(header[5:]) & 0x7fffffff

	switch frameType {
	case h2FrameSettings:
		if flags&h2FlagAck == 0 {
			return writeH2Frame(conn, h2FrameSettings, h2FlagAck, 0, nil)
		}
	case h2FramePing:
		if flags&h2FlagAck == 0 {
			return writeH2Frame(conn, h2FramePing, h2FlagAck, 0, payload)
		}
	case h2FrameHeaders:
		s.mu.Lock()
		stream := &h2Stream{endStream: flags&h2FlagEndStream != 0}
		s.streams = append(s.streams, stream)
		s.byID[streamID] = stream
		first := len(s.streams) == 1
		s.mu.Unlock()

		if first {
			return writeH2Frame(conn, h2FrameRST, 0, streamID, binary.BigEndian.AppendUint32(nil, h2RefusedStream))
		}

		return writeH2Frame(conn, h2FrameHeaders, h2FlagEndHeaders|h2FlagEndStream, streamID, []byte(h2TaskAnswer))
	case h2FrameData:
		data := len(payload)
		if flags&h2FlagPadded != 0 && data > 0 {
			data -= 1 + int(payload[0])
		}

		s.mu.Lock()
		if stream := s.byID[streamID]; stream != nil {
			stream.dataBytes += data
			stream.endStream = stream.endStream || flags&h2FlagEndStream != 0
		}
		s.mu.Unlock()

		// The window grows by the frame's length, which the first three
		// bytes of its header hold, as a 4-byte increment.
		if len(payload) > 0 {
			return writeH2Frame(conn, h2FrameWindow, 0, 0, append([]byte{0}, header[:3]...))
		}
	}

	return nil
}

func writeH2Frame(conn net.Conn, frameType, flags byte, streamID uint32, payload []byte) error {
	length := uint32(len(payload)) //nolint:gosec // a test frame is far below the 16 MiB HTTP/2 limit

	frame := binary.BigEndian.AppendUint32(nil, length)[1:]
	frame = append(frame, frameType, flags)
	frame = binary.BigEndian.AppendUint32(frame, streamID)

	_, err := conn.Write(append(frame, payload...))

	return err //nolint:wrapcheck // a test server only stops on the error
}

// TestPostStreamIsNotResentEmptyAfterAnHTTP2RefusedStream pins that an
// upload over HTTP/2 is never sent a second time when the server refuses its
// stream. net/http resends a refused request when it can rewind the body, and
// a streamed body cannot be rewound, so a resend would carry an empty body,
// which a director would answer with a task for an empty tarball.
func TestPostStreamIsNotResentEmptyAfterAnHTTP2RefusedStream(t *testing.T) {
	t.Parallel()

	server := newRefusingH2Server(t)
	directorURL := "https://" + server.addr

	clients, err := boshhttp.NewClients(&boshapi.Config{DirectorURL: directorURL, SkipTLSVerify: true})
	require.NoError(t, err)

	client := boshhttp.NewClient(directorURL, nil, boshhttp.WithClients(clients),
		boshhttp.WithRetryConfig(retriesForTests, time.Millisecond, time.Millisecond))
	t.Cleanup(client.StreamClient().CloseIdleConnections)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	payload := []byte(strings.Repeat("T", 100000))

	resp, err := client.PostStream(ctx, "/releases", nil, tarballType, bytes.NewReader(payload), int64(len(payload)))
	require.Error(t, err, "the upload got answer %+v from a resend", resp)

	streams := server.seen()
	require.Len(t, streams, 1, "the server saw the upload on %d streams: %+v", len(streams), streams)
	assert.False(t, streams[0].endStream && streams[0].dataBytes == 0, "the upload went out with no body")
}

// armedConn fails its next Write with a connection reset that wrote nothing,
// once armed, as a keep-alive connection the server closed while it sat idle
// does. It counts the POST requests that reach the connection.
type armedConn struct {
	net.Conn

	armed *atomic.Bool
	posts *atomic.Int32
}

func (c *armedConn) Write(data []byte) (int, error) {
	if c.armed.CompareAndSwap(true, false) {
		return 0, &net.OpError{Op: "write", Net: "tcp", Err: syscall.ECONNRESET}
	}

	if bytes.HasPrefix(data, []byte(http.MethodPost+" ")) {
		c.posts.Add(1)
	}

	return c.Conn.Write(data) //nolint:wrapcheck // the transport reads the connection's own error
}

// TestPostStreamIsNotResentAfterAReusedConnectionFails pins that an upload
// over HTTP/1.1 is never sent a second time when its first write on a reused
// keep-alive connection fails with nothing written. net/http resends such a
// request on a new connection when it can rewind the body, and a streamed
// body cannot be rewound, so a resend would carry no body.
func TestPostStreamIsNotResentAfterAReusedConnectionFails(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		if req.Method == http.MethodPost {
			answerWithTask(writer, req)

			return
		}

		writeString(t, writer, `{}`)
	})

	var (
		armed  atomic.Bool
		posts  atomic.Int32
		dials  atomic.Int32
		dialer net.Dialer
	)

	transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		dials.Add(1)

		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err //nolint:wrapcheck // the transport reads the dialer's own error
		}

		return &armedConn{Conn: conn, armed: &armed, posts: &posts}, nil
	}}
	t.Cleanup(transport.CloseIdleConnections)

	client := fastRetries(server.URL, boshhttp.WithClients(&boshhttp.Clients{
		JSON:   &http.Client{Transport: transport},
		Stream: &http.Client{Transport: transport},
	}))

	_, err := client.Get(context.Background(), "/info", nil)
	require.NoError(t, err)

	armed.Store(true)

	payload := []byte(strings.Repeat("U", 200000))
	source := &countingReader{reader: bytes.NewReader(payload)}

	_, err = client.PostStream(context.Background(), "/releases", nil, tarballType, source, int64(len(payload)))
	require.Error(t, err)

	assert.Zero(t, posts.Load(), "the upload was written to a connection after its first write failed")
	assert.Equal(t, int32(1), dials.Load(), "the upload dialled a new connection to send itself again")
	assert.Zero(t, source.read.Load(), "the reader was read for an upload whose first write failed")
}
