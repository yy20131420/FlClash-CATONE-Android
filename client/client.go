// Package client implements the CATONE v1 QUIC client transport.
// A caller may supply a protected UDP PacketConn, which is useful for Android
// VpnService.protect() integration. The client never falls back to TCP/HTTP3.
package client

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"catone/protocol/wire"
	quic "github.com/quic-go/quic-go"
)

const defaultHandshakeTimeout = 10 * time.Second
const goAwayDrainTimeout = 3 * time.Second

var errClientClosed = errors.New("CATONE client is closed")
var errClientDraining = errors.New("CATONE client is draining and will not open new flows")

// Config defines one authenticated CATONE session. The raw token is held only
// in process memory and is never included in returned errors or logs.
type Config struct {
	ServerAddress    string
	ServerName       string
	RootCAs          *x509.CertPool
	UserID           string
	Token            [wire.TokenSize]byte
	PacketConn       net.PacketConn
	HandshakeTimeout time.Duration
}

type Client struct {
	conn         *quic.Conn
	transport    *quic.Transport
	auth         wire.AuthOK
	control      *quic.Stream
	writeMu      sync.Mutex
	closeOnce    sync.Once
	closed       chan struct{}
	closeMu      sync.Mutex
	closeErr     error
	assocMu      sync.Mutex
	associations map[uint32]*UDPConn
	nextAssoc    atomic.Uint64
	idExhausted  atomic.Bool
	draining     atomic.Bool
}

// Dial establishes QUIC v1/TLS 1.3 with catone/1, requires RFC 9221 DATAGRAM,
// disables 0-RTT, validates the server certificate, and authenticates with AUTH.
func Dial(ctx context.Context, cfg Config) (*Client, error) {
	if cfg.ServerAddress == "" || cfg.UserID == "" {
		return nil, errors.New("CATONE server address and user ID are required")
	}
	serverHost, _, err := net.SplitHostPort(cfg.ServerAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid CATONE server address: %w", err)
	}
	if cfg.ServerName == "" {
		cfg.ServerName = serverHost
	}
	if cfg.HandshakeTimeout <= 0 {
		cfg.HandshakeTimeout = defaultHandshakeTimeout
	}
	remote, err := net.ResolveUDPAddr("udp", cfg.ServerAddress)
	if err != nil {
		return nil, fmt.Errorf("resolve CATONE server: %w", err)
	}
	packetConn := cfg.PacketConn
	if packetConn == nil {
		packetConn, err = net.ListenUDP("udp", nil)
		if err != nil {
			return nil, fmt.Errorf("open CATONE UDP socket: %w", err)
		}
	}
	transport := &quic.Transport{Conn: packetConn}
	client := &Client{transport: transport, closed: make(chan struct{}), associations: make(map[uint32]*UDPConn)}
	fail := func(err error) (*Client, error) { _ = transport.Close(); return nil, err }
	connectCtx, cancel := context.WithTimeout(ctx, cfg.HandshakeTimeout)
	defer cancel()
	tlsConfig := &tls.Config{RootCAs: cfg.RootCAs, ServerName: cfg.ServerName, MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, NextProtos: []string{wire.ALPN}}
	conn, err := transport.Dial(connectCtx, remote, tlsConfig, &quic.Config{Versions: []quic.Version{quic.Version1}, EnableDatagrams: true, Allow0RTT: false, HandshakeIdleTimeout: cfg.HandshakeTimeout, MaxIdleTimeout: 30 * time.Second, MaxIncomingStreams: -1, MaxIncomingUniStreams: -1})
	if err != nil {
		return fail(fmt.Errorf("CATONE QUIC/TLS connection failed: %w", err))
	}
	client.conn = conn
	state := conn.ConnectionState()
	if state.TLS.Version != tls.VersionTLS13 || state.TLS.NegotiatedProtocol != wire.ALPN || !state.TLS.HandshakeComplete {
		_ = conn.CloseWithError(0x02, "CATONE transport parameters rejected")
		return fail(errors.New("CATONE requires a completed TLS 1.3 catone/1 handshake"))
	}
	if !state.SupportsDatagrams.Local || !state.SupportsDatagrams.Remote {
		_ = conn.CloseWithError(0x04, "CATONE DATAGRAM unsupported")
		return fail(errors.New("CATONE peer did not negotiate RFC 9221 DATAGRAM"))
	}
	control, err := conn.OpenStreamSync(connectCtx)
	if err != nil {
		_ = conn.CloseWithError(0, "CATONE control stream failed")
		return fail(fmt.Errorf("open CATONE control stream: %w", err))
	}
	client.control = control
	var auth wire.AuthRequest
	auth.UserID = cfg.UserID
	auth.Token = cfg.Token
	if _, err := rand.Read(auth.ClientNonce[:]); err != nil {
		_ = conn.CloseWithError(0, "CATONE nonce generation failed")
		return fail(errors.New("generate CATONE client nonce"))
	}
	payload, err := auth.MarshalBinary()
	for i := range auth.Token {
		auth.Token[i] = 0
	}
	if err != nil {
		_ = conn.CloseWithError(0, "CATONE AUTH encoding failed")
		return fail(fmt.Errorf("encode CATONE AUTH: %w", err))
	}
	_ = control.SetDeadline(time.Now().Add(cfg.HandshakeTimeout))
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameAuth, Payload: payload}, wire.MaxControlFrame); err != nil {
		zero(payload)
		_ = conn.CloseWithError(0, "CATONE AUTH send failed")
		return fail(fmt.Errorf("send CATONE AUTH: %w", err))
	}
	zero(payload)
	reply, err := wire.ReadValidatedFrame(control, wire.MaxControlFrame)
	if err != nil {
		_ = conn.CloseWithError(0, "CATONE AUTH response failed")
		return fail(fmt.Errorf("read CATONE AUTH response: %w", err))
	}
	switch reply.Type {
	case wire.FrameAuthErr:
		_ = conn.CloseWithError(0, "CATONE authentication failed")
		return fail(errors.New("CATONE authentication failed"))
	case wire.FrameAuthOK:
		client.auth, err = wire.ParseAuthOK(reply.Payload)
		if err != nil {
			_ = conn.CloseWithError(0, "CATONE AUTH_OK malformed")
			return fail(fmt.Errorf("parse CATONE AUTH_OK: %w", err))
		}
	default:
		_ = conn.CloseWithError(0, "CATONE unexpected AUTH response")
		return fail(errors.New("CATONE server returned an unexpected authentication response"))
	}
	_ = control.SetDeadline(time.Time{})
	go client.controlLoop()
	go client.datagramLoop()
	go client.pingLoop()
	return client, nil
}

func (c *Client) writeControl(frame wire.Frame) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return wire.WriteFrame(c.control, frame, wire.MaxControlFrame)
}

func (c *Client) controlLoop() {
	for {
		frame, err := wire.ReadValidatedFrame(c.control, wire.MaxControlFrame)
		if err != nil {
			_ = c.Close()
			return
		}
		switch frame.Type {
		case wire.FramePing:
			if len(frame.Payload) != 8 || c.writeControl(wire.Frame{Type: wire.FramePong, Payload: frame.Payload}) != nil {
				_ = c.Close()
				return
			}
		case wire.FramePong:
			if len(frame.Payload) != 8 {
				_ = c.Close()
				return
			}
		case wire.FrameUDPAssocOK:
			c.handleAssocOK(frame.Payload)
		case wire.FrameUDPAssocClose:
			c.handleAssocClose(frame.Payload)
		case wire.FrameError:
			c.handleError(frame.Payload)
		case wire.FrameGoAway:
			if len(frame.Payload) != 2 {
				_ = c.Close()
				return
			}
			c.beginGoAwayDrain()
		default:
			_ = c.Close()
			return
		}
	}
}

func (c *Client) beginGoAwayDrain() {
	c.assocMu.Lock()
	first := c.draining.CompareAndSwap(false, true)
	c.assocMu.Unlock()
	if !first {
		return
	}
	go func() {
		timer := time.NewTimer(goAwayDrainTimeout)
		defer timer.Stop()
		select {
		case <-timer.C:
			_ = c.Close()
		case <-c.closed:
		}
	}()
}

func (c *Client) handleAssocOK(p []byte) {
	id, max, err := wire.ParseUDPAssocOK(p)
	if err != nil {
		_ = c.Close()
		return
	}
	c.assocMu.Lock()
	a := c.associations[id]
	if a == nil {
		wasIssued := uint64(id) <= c.nextAssoc.Load()
		c.assocMu.Unlock()
		if wasIssued {
			// A locally canceled OpenUDP can race a delayed server ACK. Since IDs
			// are never reused, close that stale server-side association and keep
			// the rest of the session alive.
			if c.conn != nil && c.control != nil {
				payload, _ := wire.UDPAssocClosePayload(id, 1)
				_ = c.writeControl(wire.Frame{Type: wire.FrameUDPAssocClose, Payload: payload})
			}
			return
		}
		_ = c.Close()
		return
	}
	if max > c.auth.MaxUDPPayload || !a.established.CompareAndSwap(false, true) {
		c.assocMu.Unlock()
		_ = c.Close()
		return
	}
	a.max.Store(uint32(max))
	select {
	case a.open <- nil:
		c.assocMu.Unlock()
	default:
		c.assocMu.Unlock()
		_ = c.Close()
	}
}
func (c *Client) handleAssocClose(p []byte) {
	id, _, err := wire.ParseUDPAssocClose(p)
	if err != nil {
		_ = c.Close()
		return
	}
	c.removeAssociation(id, errors.New("CATONE UDP association closed by server"))
}
func (c *Client) handleError(p []byte) {
	scope, id, code, err := wire.ParseErrorPayload(p)
	if err != nil {
		_ = c.Close()
		return
	}
	if scope == wire.ErrorScopeSession {
		_ = c.Close()
		return
	}
	if scope == wire.ErrorScopeUDPAssociation {
		c.removeAssociation(id, fmt.Errorf("CATONE UDP association rejected with error code %#04x", code))
	} else {
		_ = c.Close()
	}
}

func (c *Client) datagramLoop() {
	for {
		p, err := c.conn.ReceiveDatagram(context.Background())
		if err != nil {
			select {
			case <-c.closed:
				return
			default:
				_ = c.Close()
				return
			}
		}
		id, payload, err := wire.ParseUDPDatagram(p)
		if err != nil {
			continue
		}
		c.assocMu.Lock()
		a := c.associations[id]
		c.assocMu.Unlock()
		if a == nil || len(payload) > int(a.max.Load()) {
			continue
		}
		cp := append([]byte(nil), payload...)
		select {
		case a.packets <- cp:
		default:
		}
	}
}

func (c *Client) pingLoop() {
	interval := time.Duration(c.auth.HeartbeatSeconds) * time.Second
	idle := time.Duration(c.auth.IdleTimeoutSeconds) * time.Second
	if interval <= 0 || (idle > 0 && interval >= idle/2) {
		interval = 10 * time.Second
		if idle > 0 && interval >= idle/2 {
			interval = idle / 3
		}
	}
	if interval < time.Second {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-c.closed:
			return
		case <-ticker.C:
			var nonce [8]byte
			if _, err := rand.Read(nonce[:]); err != nil || c.writeControl(wire.Frame{Type: wire.FramePing, Payload: nonce[:]}) != nil {
				_ = c.Close()
				return
			}
		}
	}
}

func (c *Client) AuthOK() wire.AuthOK {
	if c == nil {
		return wire.AuthOK{}
	}
	return c.auth
}

// OpenUDP opens an authenticated UDP association to address.
func (c *Client) OpenUDP(ctx context.Context, address wire.Address) (*UDPConn, error) {
	if c == nil || c.conn == nil {
		return nil, errClientClosed
	}
	select {
	case <-c.closed:
		return nil, errClientClosed
	default:
	}
	if c.draining.Load() {
		return nil, errClientDraining
	}
	id, err := c.nextAssociationID()
	if err != nil {
		return nil, err
	}
	if c.auth.MaxUDPAssociations == 0 {
		return nil, errors.New("CATONE server does not allow UDP associations")
	}
	a := &UDPConn{client: c, id: id, open: make(chan error, 1), packets: make(chan []byte, 64), done: make(chan struct{})}
	c.assocMu.Lock()
	if c.draining.Load() {
		c.assocMu.Unlock()
		return nil, errClientDraining
	}
	if len(c.associations) >= int(c.auth.MaxUDPAssociations) {
		c.assocMu.Unlock()
		return nil, errors.New("CATONE UDP association limit reached")
	}
	c.associations[id] = a
	c.assocMu.Unlock()
	payload, err := wire.UDPAssocOpenPayload(id, address)
	if err != nil {
		c.removeAssociation(id, err)
		return nil, fmt.Errorf("encode CATONE UDP_ASSOC_OPEN: %w", err)
	}
	if err = c.writeControl(wire.Frame{Type: wire.FrameUDPAssocOpen, Payload: payload}); err != nil {
		c.removeAssociation(id, err)
		return nil, fmt.Errorf("send CATONE UDP_ASSOC_OPEN: %w", err)
	}
	select {
	case err = <-a.open:
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		c.removeAssociation(id, ctx.Err())
		return nil, ctx.Err()
	case <-c.closed:
		return nil, errClientClosed
	}
	return a, nil
}

func (c *Client) nextAssociationID() (uint32, error) {
	if c.idExhausted.Load() {
		return 0, errors.New("CATONE UDP association ID space exhausted")
	}
	next := c.nextAssoc.Add(1)
	if next == 0 || next > uint64(^uint32(0)) {
		c.idExhausted.Store(true)
		return 0, errors.New("CATONE UDP association ID space exhausted")
	}
	return uint32(next), nil
}

func (c *Client) removeAssociation(id uint32, err error) {
	c.assocMu.Lock()
	a := c.associations[id]
	delete(c.associations, id)
	c.assocMu.Unlock()
	if a != nil {
		a.finish(err)
	}
}

// Close ends the session and closes the underlying UDP socket.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.closeOnce.Do(func() {
		close(c.closed)
		c.assocMu.Lock()
		all := make([]*UDPConn, 0, len(c.associations))
		for id, a := range c.associations {
			delete(c.associations, id)
			all = append(all, a)
		}
		c.assocMu.Unlock()
		for _, a := range all {
			a.finish(errClientClosed)
		}
		if c.conn != nil {
			c.closeErr = c.conn.CloseWithError(0, "CATONE client closed")
		}
		if c.transport != nil {
			if err := c.transport.Close(); c.closeErr == nil {
				c.closeErr = err
			}
		}
	})
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	return c.closeErr
}

// UDPConn is one established CATONE UDP association.
type UDPConn struct {
	client      *Client
	id          uint32
	max         atomic.Uint32
	established atomic.Bool
	open        chan error
	packets     chan []byte
	done        chan struct{}
	finishOnce  sync.Once
	deadlineMu  sync.Mutex
	deadline    time.Time
}

func (a *UDPConn) ID() uint32 { return a.id }
func (a *UDPConn) finish(err error) {
	a.finishOnce.Do(func() {
		close(a.done)
		select {
		case a.open <- err:
		default:
		}
	})
}
func (a *UDPConn) Read(p []byte) (int, error) {
	if a == nil {
		return 0, errClientClosed
	}
	a.deadlineMu.Lock()
	d := a.deadline
	a.deadlineMu.Unlock()
	var timer <-chan time.Time
	var t *time.Timer
	if !d.IsZero() {
		t = time.NewTimer(time.Until(d))
		defer t.Stop()
		timer = t.C
	}
	select {
	case packet := <-a.packets:
		n := copy(p, packet)
		return n, nil
	case <-a.done:
		return 0, errClientClosed
	case <-timer:
		return 0, context.DeadlineExceeded
	}
}
func (a *UDPConn) Write(p []byte) (int, error) {
	if a == nil {
		return 0, errClientClosed
	}
	select {
	case <-a.done:
		return 0, errClientClosed
	default:
	}
	max := a.max.Load()
	if len(p) > int(max) {
		return 0, fmt.Errorf("CATONE UDP payload %d exceeds negotiated limit %d", len(p), max)
	}
	packet, err := wire.UDPDatagramPayloadWithLimit(a.id, p, uint16(max))
	if err != nil {
		return 0, err
	}
	if err = a.client.conn.SendDatagram(packet); err != nil {
		return 0, fmt.Errorf("send CATONE UDP datagram: %w", err)
	}
	return len(p), nil
}
func (a *UDPConn) SetDeadline(d time.Time) error {
	a.deadlineMu.Lock()
	a.deadline = d
	a.deadlineMu.Unlock()
	return nil
}
func (a *UDPConn) SetReadDeadline(d time.Time) error { return a.SetDeadline(d) }
func (a *UDPConn) Close() error {
	if a == nil {
		return nil
	}
	select {
	case <-a.done:
		return nil
	default:
	}
	a.client.removeAssociation(a.id, errClientClosed)
	p, err := wire.UDPAssocClosePayload(a.id, 0)
	if err == nil {
		if e := a.client.writeControl(wire.Frame{Type: wire.FrameUDPAssocClose, Payload: p}); err == nil {
			err = e
		}
	}
	return err
}

// OpenTCP opens one authenticated CATONE TCP stream to address.
func (c *Client) OpenTCP(ctx context.Context, address wire.Address) (*TCPConn, error) {
	if c == nil || c.conn == nil {
		return nil, errors.New("CATONE client is not connected")
	}
	select {
	case <-c.closed:
		return nil, errClientClosed
	default:
	}
	if c.draining.Load() {
		return nil, errClientDraining
	}
	stream, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, fmt.Errorf("open CATONE TCP stream: %w", err)
	}
	if c.draining.Load() {
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return nil, errClientDraining
	}
	payload, err := wire.EncodeTCPOpen(address)
	if err != nil {
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return nil, fmt.Errorf("encode CATONE TCP_OPEN: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = stream.SetDeadline(deadline)
	}
	if err := wire.WriteFrame(stream, wire.Frame{Type: wire.FrameTCPOpen, Payload: payload}, wire.MaxControlFrame); err != nil {
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return nil, fmt.Errorf("send CATONE TCP_OPEN: %w", err)
	}
	reply, err := wire.ReadValidatedFrame(stream, wire.MaxControlFrame)
	if err != nil {
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return nil, fmt.Errorf("read CATONE TCP_OPEN response: %w", err)
	}
	switch reply.Type {
	case wire.FrameTCPOpenErr:
		if len(reply.Payload) != 2 {
			stream.CancelRead(0)
			stream.CancelWrite(0)
			return nil, errors.New("CATONE server returned malformed TCP_OPEN_ERR")
		}
		code := uint16(reply.Payload[0])<<8 | uint16(reply.Payload[1])
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return nil, fmt.Errorf("CATONE TCP_OPEN rejected with error code %#04x", code)
	case wire.FrameTCPOpenOK:
		if len(reply.Payload) != 4 {
			stream.CancelRead(0)
			stream.CancelWrite(0)
			return nil, errors.New("CATONE server returned malformed TCP_OPEN_OK")
		}
	default:
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return nil, errors.New("CATONE server returned an unexpected TCP_OPEN response")
	}
	_ = stream.SetDeadline(time.Time{})
	return &TCPConn{stream: stream}, nil
}

type TCPConn struct{ stream *quic.Stream }

func (c *TCPConn) Read(p []byte) (int, error)         { return c.stream.Read(p) }
func (c *TCPConn) Write(p []byte) (int, error)        { return c.stream.Write(p) }
func (c *TCPConn) CloseWrite() error                  { return c.stream.Close() }
func (c *TCPConn) CloseRead()                         { c.stream.CancelRead(0) }
func (c *TCPConn) SetDeadline(t time.Time) error      { return c.stream.SetDeadline(t) }
func (c *TCPConn) SetReadDeadline(t time.Time) error  { return c.stream.SetReadDeadline(t) }
func (c *TCPConn) SetWriteDeadline(t time.Time) error { return c.stream.SetWriteDeadline(t) }
func (c *TCPConn) Close() error {
	if c == nil || c.stream == nil {
		return nil
	}
	c.stream.CancelRead(0)
	return c.stream.Close()
}
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
