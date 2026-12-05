// Package mobileapi exposes the CATONE QUIC transport to Android through gomobile.
// It deliberately exposes raw QUIC streams and RFC 9221 DATAGRAMs, not HTTP/3.
package mobileapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"catone/protocol/wire"
	quic "github.com/quic-go/quic-go"
)

const (
	alpn              = "catone/1"
	handshakeTimeout  = 10 * time.Second
	streamOpenTimeout = 5 * time.Second
)

// SocketProtector is implemented by Android code and must call
// VpnService.protect(fd) on the exact UDP socket used by this transport.
type SocketProtector interface {
	Protect(fd int32) bool
}

// Session owns one authenticated-transport-ready QUIC connection. CATONE AUTH
// is intentionally sent by the Kotlin engine over OpenBidirectionalStream.
type Session struct {
	transport *quic.Transport
	conn      *quic.Conn
	state     quic.ConnectionState
	closeOnce sync.Once
	closeErr  error
}

// Dial connects to a numeric server IP. Android resolves the configured host
// with the platform resolver first, while serverName remains the TLS DNS/IP
// identity to verify. No certificate bypass, HTTP/3, TCP, or 0-RTT fallback is
// available. protect must be non-nil and runs before any QUIC packet is sent.
func Dial(serverIP string, port int32, serverName string, protect SocketProtector) (*Session, error) {
	ip := net.ParseIP(serverIP)
	if ip == nil {
		return nil, errors.New("CATONE mobile transport requires a resolved numeric server IP")
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("CATONE server port is out of range")
	}
	if serverName == "" {
		return nil, errors.New("CATONE TLS server name is required")
	}
	if protect == nil {
		return nil, errors.New("CATONE requires a VpnService.protect socket callback")
	}

	packetConn, err := net.ListenUDP("udp", nil)
	if err != nil {
		return nil, fmt.Errorf("open CATONE UDP socket: %w", err)
	}
	if err := protectUDPSocket(packetConn, protect); err != nil {
		_ = packetConn.Close()
		return nil, err
	}

	remote := &net.UDPAddr{IP: ip, Port: int(port)}
	transport := &quic.Transport{Conn: packetConn}
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	tlsConfig := &tls.Config{
		ServerName: serverName,
		MinVersion: tls.VersionTLS13,
		MaxVersion: tls.VersionTLS13,
		NextProtos: []string{alpn},
		// InsecureSkipVerify is intentionally not set. With RootCAs nil, Go uses
		// the platform system roots (Android's system CA directories included).
	}
	conn, err := transport.Dial(ctx, remote, tlsConfig, &quic.Config{
		Versions:              []quic.Version{quic.Version1},
		EnableDatagrams:       true,
		Allow0RTT:             false,
		HandshakeIdleTimeout:  handshakeTimeout,
		MaxIdleTimeout:        30 * time.Second,
		MaxIncomingStreams:    -1,
		MaxIncomingUniStreams: -1,
	})
	if err != nil {
		_ = transport.Close()
		return nil, fmt.Errorf("CATONE QUIC/TLS connection failed: %w", err)
	}
	state := conn.ConnectionState()
	if !state.TLS.HandshakeComplete || state.TLS.Version != tls.VersionTLS13 || state.TLS.NegotiatedProtocol != alpn {
		_ = conn.CloseWithError(0x02, "CATONE transport parameters rejected")
		_ = transport.Close()
		return nil, errors.New("CATONE requires a verified TLS 1.3 catone/1 handshake")
	}
	if !state.SupportsDatagrams.Local || !state.SupportsDatagrams.Remote {
		_ = conn.CloseWithError(0x04, "CATONE DATAGRAM unsupported")
		_ = transport.Close()
		return nil, errors.New("CATONE peer did not negotiate RFC 9221 DATAGRAM")
	}
	return &Session{transport: transport, conn: conn, state: state}, nil
}

func protectUDPSocket(conn *net.UDPConn, protector SocketProtector) error {
	syscallConn, err := conn.SyscallConn()
	if err != nil {
		return fmt.Errorf("obtain CATONE UDP socket descriptor: %w", err)
	}
	var protected bool
	var protectErr error
	if err := syscallConn.Control(func(fd uintptr) {
		if fd > uintptr(^uint32(0)>>1) {
			protectErr = errors.New("CATONE UDP socket descriptor is out of range")
			return
		}
		if !protector.Protect(int32(fd)) {
			protectErr = errors.New("VpnService.protect rejected the CATONE UDP socket")
			return
		}
		protected = true
	}); err != nil {
		return fmt.Errorf("protect CATONE UDP socket: %w", err)
	}
	if protectErr != nil {
		return protectErr
	}
	if !protected {
		return errors.New("CATONE UDP socket was not protected")
	}
	return nil
}

func (s *Session) NegotiatedALPN() string {
	if s == nil {
		return ""
	}
	return s.state.TLS.NegotiatedProtocol
}

func (s *Session) TLSVersion() int32 {
	if s == nil {
		return 0
	}
	return int32(s.state.TLS.Version)
}

// CertificateHostnameVerified is true only after the default Go TLS verifier
// completed with the requested serverName and platform trust roots.
func (s *Session) CertificateHostnameVerified() bool {
	return s != nil && s.state.TLS.HandshakeComplete && len(s.state.TLS.VerifiedChains) > 0
}

// ZeroRTTUsed is always false: Dial does not enable early data and waits for
// the complete handshake before returning.
func (s *Session) ZeroRTTUsed() bool { return false }

func (s *Session) DatagramsNegotiated() bool {
	return s != nil && s.state.SupportsDatagrams.Local && s.state.SupportsDatagrams.Remote
}

// PeerMaxDatagramPayload returns 0 because quic-go exposes the negotiated
// RFC 9221 boolean but not the peer's numeric transport-parameter limit.
// CATONE's authenticated AUTH_OK.max_udp_payload remains the application limit.
func (s *Session) PeerMaxDatagramPayload() int32 { return 0 }

func (s *Session) OpenBidirectionalStream() (*Stream, error) {
	if s == nil || s.conn == nil {
		return nil, errors.New("CATONE QUIC session is closed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), streamOpenTimeout)
	defer cancel()
	stream, err := s.conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, fmt.Errorf("open CATONE QUIC stream: %w", err)
	}
	return &Stream{stream: stream}, nil
}

func (s *Session) SendDatagram(payload []byte) error {
	if s == nil || s.conn == nil {
		return errors.New("CATONE QUIC session is closed")
	}
	defer wipe(payload)
	if !s.DatagramsNegotiated() {
		return errors.New("CATONE RFC 9221 DATAGRAM was not negotiated")
	}
	if err := s.conn.SendDatagram(payload); err != nil {
		return fmt.Errorf("send CATONE QUIC DATAGRAM: %w", err)
	}
	return nil
}

func (s *Session) ReceiveDatagram(timeoutMillis int64) ([]byte, error) {
	if s == nil || s.conn == nil {
		return nil, errors.New("CATONE QUIC session is closed")
	}
	if timeoutMillis < 1 || timeoutMillis > 60000 {
		return nil, errors.New("CATONE DATAGRAM timeout must be 1..60000 milliseconds")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMillis)*time.Millisecond)
	defer cancel()
	payload, err := receiveDatagramOrEmpty(ctx, s.conn.ReceiveDatagram)
	if err != nil {
		return nil, fmt.Errorf("receive CATONE QUIC DATAGRAM: %w", err)
	}
	return payload, nil
}

// receiveDatagramOrEmpty maps a bounded receive timeout to an empty sentinel.
// Every CATONE DATAGRAM has a five-byte envelope, so an empty result cannot be
// confused with a valid protocol packet by the Android adapter.
func receiveDatagramOrEmpty(
	ctx context.Context,
	receive func(context.Context) ([]byte, error),
) ([]byte, error) {
	payload, err := receive(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		return []byte{}, nil
	}
	return payload, err
}

func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		if s.conn != nil {
			s.closeErr = s.conn.CloseWithError(0, "CATONE session closed")
		}
		if s.transport != nil {
			if err := s.transport.Close(); s.closeErr == nil {
				s.closeErr = err
			}
		}
	})
	return s.closeErr
}

// Stream wraps a CATONE QUIC bidirectional stream. Write accepts wire bytes;
// ReadFrame reads one bounded, type-validated CATONE frame including its header.
type Stream struct {
	stream  *quic.Stream
	mu      sync.Mutex
	readMu  sync.Mutex
	readErr error
	closed  bool
}

func (s *Stream) Write(payload []byte) error {
	if s == nil || s.stream == nil {
		return errors.New("CATONE QUIC stream is closed")
	}
	defer wipe(payload)
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("CATONE QUIC stream is closed")
	}
	written, err := s.stream.Write(payload)
	if err != nil {
		return fmt.Errorf("write CATONE QUIC stream: %w", err)
	}
	if written != len(payload) {
		return io.ErrShortWrite
	}
	return nil
}

func (s *Stream) ReadFrame() ([]byte, error) {
	if s == nil || s.stream == nil {
		return nil, errors.New("CATONE QUIC stream is closed")
	}
	s.readMu.Lock()
	defer s.readMu.Unlock()
	frame, err := wire.ReadValidatedFrame(&preservingReader{reader: s.stream, pending: &s.readErr}, wire.MaxControlFrame)
	if err != nil {
		return nil, fmt.Errorf("read CATONE frame: %w", err)
	}
	var encoded bytes.Buffer
	if err := wire.WriteFrame(&encoded, frame, wire.MaxControlFrame); err != nil {
		wipe(frame.Payload)
		return nil, fmt.Errorf("encode CATONE frame: %w", err)
	}
	wipe(frame.Payload)
	return encoded.Bytes(), nil
}

func (s *Stream) Read(maxBytes int32) ([]byte, error) {
	if s == nil || s.stream == nil {
		return nil, errors.New("CATONE QUIC stream is closed")
	}
	if maxBytes < 1 || maxBytes > wire.MaxControlFrame {
		return nil, errors.New("CATONE QUIC stream read size must be 1..65536 bytes")
	}
	s.readMu.Lock()
	defer s.readMu.Unlock()
	buf := make([]byte, int(maxBytes))
	n, err := (&preservingReader{reader: s.stream, pending: &s.readErr}).Read(buf)
	if err != nil {
		wipe(buf)
		return nil, err
	}
	return buf[:n], nil
}

// preservingReader follows io.Reader's rule that callers must process n > 0
// bytes before a simultaneous error. It defers that error to the next read.
type preservingReader struct {
	reader  io.Reader
	pending *error
}

func (r *preservingReader) Read(p []byte) (int, error) {
	if *r.pending != nil {
		err := *r.pending
		*r.pending = nil
		return 0, err
	}
	n, err := r.reader.Read(p)
	if n > 0 && err != nil {
		*r.pending = err
		return n, nil
	}
	return n, err
}

func (s *Stream) CloseWrite() error {
	if s == nil || s.stream == nil {
		return nil
	}
	return s.stream.Close()
}

func (s *Stream) CancelRead() {
	if s == nil || s.stream == nil {
		return
	}
	s.stream.CancelRead(0)
}

func (s *Stream) Close() error {
	if s == nil || s.stream == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	s.stream.CancelRead(0)
	return s.stream.Close()
}

func wipe(p []byte) {
	for i := range p {
		p[i] = 0
	}
}

var _ syscall.Conn = (*net.UDPConn)(nil)
