package catoned

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"catone/protocol/wire"
	quic "github.com/quic-go/quic-go"
)

const (
	defaultMaxConnections     = 128
	defaultMaxStreams         = 32
	defaultMaxUDPAssociations = 8
	defaultMaxUDPPayload      = 1000
	maxUsedAssociationIDs     = 4096
	serverDrainTimeout        = 3 * time.Second
	maxAuthNonces             = 262144
	maxAuthNoncesPerUser      = 8192
	authNonceLifetime         = time.Hour
	authNonceSweepInterval    = time.Minute
)

type Options struct {
	ListenAddr             string
	TLSConfig              *tls.Config
	Users                  map[string][32]byte // SHA-256 of each 32-byte token; raw tokens are never stored.
	MaxConnections         int
	MaxStreams             uint16
	MaxUDPAssociations     uint16
	MaxUDPPayload          uint16
	HandshakeTimeout       time.Duration
	IdleTimeout            time.Duration
	ConnectTimeout         time.Duration
	UDPAssociationIdleTime time.Duration
	AllowedTargetCIDRs     []*net.IPNet // optional complete destination allowlist; required for public listeners.
	AllowedPrivateCIDRs    []*net.IPNet // explicit exceptions for otherwise denied non-public targets.
}

type Server struct {
	listener   *quic.Listener
	options    Options
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	closing    bool
	active     map[*quic.Conn]struct{}
	sessions   map[*session]struct{}
	connSlots  chan struct{}
	replayMu   sync.Mutex
	authNonces map[string]map[[wire.ClientNonceSize]byte]time.Time
	nonceCount int
	nonceSweep time.Time
	closeOnce  sync.Once
	closeErr   error
}

func New(options Options) (*Server, error) {
	if options.TLSConfig == nil {
		return nil, errors.New("CATONE requires a TLS server config")
	}
	if len(options.TLSConfig.Certificates) == 0 && options.TLSConfig.GetCertificate == nil {
		return nil, errors.New("CATONE requires a server certificate")
	}
	if len(options.Users) == 0 {
		return nil, errors.New("CATONE requires at least one configured user token hash")
	}
	for id, hash := range options.Users {
		if id == "" || len(id) > wire.MaxUserID || hash == ([32]byte{}) {
			return nil, fmt.Errorf("invalid user credential entry %q", id)
		}
	}
	if options.ListenAddr == "" {
		options.ListenAddr = "127.0.0.1:8443"
	}
	if options.MaxConnections == 0 {
		options.MaxConnections = defaultMaxConnections
	}
	if options.MaxStreams == 0 {
		options.MaxStreams = defaultMaxStreams
	}
	if options.MaxUDPAssociations == 0 {
		options.MaxUDPAssociations = defaultMaxUDPAssociations
	}
	if options.MaxUDPPayload == 0 {
		options.MaxUDPPayload = defaultMaxUDPPayload
	}
	if options.MaxConnections < 1 || options.MaxConnections > 100000 || options.MaxStreams > 4096 || options.MaxUDPAssociations > 1024 || options.MaxUDPPayload > 1100 {
		return nil, errors.New("CATONE resource or datagram limits are outside safe bounds")
	}
	if !isLoopbackListenAddress(options.ListenAddr) && len(options.AllowedTargetCIDRs) == 0 {
		return nil, errors.New("CATONE non-loopback listener requires an explicit allowed_target_cidrs allowlist")
	}
	if options.HandshakeTimeout == 0 {
		options.HandshakeTimeout = 5 * time.Second
	}
	if options.IdleTimeout == 0 {
		options.IdleTimeout = 30 * time.Second
	}
	if options.ConnectTimeout == 0 {
		options.ConnectTimeout = 10 * time.Second
	}
	if options.UDPAssociationIdleTime == 0 {
		options.UDPAssociationIdleTime = 60 * time.Second
	}
	if options.HandshakeTimeout < time.Second || options.IdleTimeout < 5*time.Second || options.ConnectTimeout < time.Second || options.UDPAssociationIdleTime < 5*time.Second {
		return nil, errors.New("CATONE timeouts are outside safe bounds")
	}

	tlsConfig := options.TLSConfig.Clone()
	tlsConfig.MinVersion = tls.VersionTLS13
	tlsConfig.MaxVersion = tls.VersionTLS13
	tlsConfig.NextProtos = []string{wire.ALPN}
	tlsConfig.ClientAuth = tls.NoClientCert
	quicConfig := &quic.Config{
		Versions:              []quic.Version{quic.Version1},
		EnableDatagrams:       true,
		Allow0RTT:             false,
		HandshakeIdleTimeout:  options.HandshakeTimeout,
		MaxIdleTimeout:        options.IdleTimeout,
		MaxIncomingStreams:    int64(options.MaxStreams) + 1, // one dedicated control stream plus TCP streams
		MaxIncomingUniStreams: -1,
		KeepAlivePeriod:       0, // the authenticated peer sends application PING frames
	}
	listener, err := quic.ListenAddr(options.ListenAddr, tlsConfig, quicConfig)
	if err != nil {
		return nil, fmt.Errorf("listen CATONE QUIC: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		listener:   listener,
		options:    options,
		ctx:        ctx,
		cancel:     cancel,
		active:     make(map[*quic.Conn]struct{}),
		sessions:   make(map[*session]struct{}),
		connSlots:  make(chan struct{}, options.MaxConnections),
		authNonces: make(map[string]map[[wire.ClientNonceSize]byte]time.Time),
	}, nil
}

func (s *Server) Addr() net.Addr { return s.listener.Addr() }

// Serve accepts QUIC connections until ctx is cancelled or the listener closes.
func (s *Server) Serve(ctx context.Context) error {
	stop := context.AfterFunc(ctx, func() { _ = s.Close() })
	defer stop()
	var handlers sync.WaitGroup
	defer handlers.Wait()
	for {
		conn, err := s.listener.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, quic.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
				_ = s.Close()
				return nil
			}
			_ = s.Close()
			return err
		}
		select {
		case s.connSlots <- struct{}{}:
		default:
			_ = conn.CloseWithError(0x10, "CATONE resource limit")
			continue
		}
		s.mu.Lock()
		if s.closing {
			s.mu.Unlock()
			<-s.connSlots
			_ = conn.CloseWithError(0x10, "CATONE server closing")
			continue
		}
		s.active[conn] = struct{}{}
		s.mu.Unlock()
		handlers.Add(1)
		go func(c *quic.Conn) {
			defer handlers.Done()
			defer func() {
				s.mu.Lock()
				delete(s.active, c)
				s.mu.Unlock()
				<-s.connSlots
			}()
			s.handleConn(c)
		}(conn)
	}
}

func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closing = true
		connections := make([]*quic.Conn, 0, len(s.active))
		for conn := range s.active {
			connections = append(connections, conn)
		}
		sessions := make([]*session, 0, len(s.sessions))
		authenticated := make(map[*quic.Conn]struct{}, len(s.sessions))
		for session := range s.sessions {
			sessions = append(sessions, session)
			authenticated[session.conn] = struct{}{}
		}
		s.mu.Unlock()
		s.cancel()
		s.closeErr = s.listener.Close()
		for _, session := range sessions {
			session.beginShutdown()
		}
		for _, conn := range connections {
			if _, ok := authenticated[conn]; !ok {
				_ = conn.CloseWithError(0x11, "CATONE server shutdown")
			}
		}
	})
	return s.closeErr
}

func (s *Server) handleConn(conn *quic.Conn) {
	defer func() { _ = conn.CloseWithError(0, "CATONE session ended") }()
	state := conn.ConnectionState()
	if state.TLS.Version != tls.VersionTLS13 || state.TLS.NegotiatedProtocol != wire.ALPN || !state.SupportsDatagrams.Local || !state.SupportsDatagrams.Remote {
		return
	}
	ctx, cancel := context.WithCancel(conn.Context())
	defer cancel()
	control, err := conn.AcceptStream(ctx)
	if err != nil {
		return
	}
	_ = control.SetReadDeadline(time.Now().Add(s.options.HandshakeTimeout))
	frame, err := wire.ReadValidatedFrame(control, wire.MaxControlFrame)
	if err != nil || frame.Type != wire.FrameAuth {
		return
	}
	auth, err := wire.ParseAuthRequest(frame.Payload)
	if err != nil {
		return
	}
	hash, userExists := s.options.Users[auth.UserID]
	tokenHash := sha256.Sum256(auth.Token[:])
	valid := subtle.ConstantTimeCompare(hash[:], tokenHash[:])
	if !userExists || valid != 1 {
		writeAuthErr(control, conn, s.options.HandshakeTimeout)
		return
	}
	if !s.rememberAuthNonce(auth.UserID, auth.ClientNonce, time.Now()) {
		// Use the same response as invalid credentials so replay rejection does
		// not disclose whether an account or token exists.
		writeAuthErr(control, conn, s.options.HandshakeTimeout)
		return
	}
	if err := writeAuthOK(control, s.options); err != nil {
		return
	}
	_ = control.SetReadDeadline(time.Time{})
	session := newSession(s, conn, control, auth.UserID, ctx)
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return
	}
	s.sessions[session] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.sessions, session)
		s.mu.Unlock()
	}()
	session.run()
}

func writeAuthErr(control *quic.Stream, conn *quic.Conn, timeout time.Duration) {
	if wire.WriteFrame(control, wire.Frame{Type: wire.FrameAuthErr, Payload: u16(uint16(wire.ErrAuthFailed))}, wire.MaxControlFrame) != nil {
		return
	}
	// Finish the response stream before closing the QUIC connection. Waiting
	// for peer close (bounded by HandshakeTimeout) avoids racing the AUTH_ERR
	// packet against CONNECTION_CLOSE and still bounds unauthenticated peers.
	_ = control.Close()
	closeCtx, closeCancel := context.WithTimeout(conn.Context(), timeout)
	<-closeCtx.Done()
	closeCancel()
}

// rememberAuthNonce rejects duplicate client nonces for a bounded replay
// window. The cache is process-local and bounded; QUIC/TLS replay protection
// remains the primary transport guarantee because CATONE disables 0-RTT.
func (s *Server) rememberAuthNonce(userID string, nonce [wire.ClientNonceSize]byte, now time.Time) bool {
	s.replayMu.Lock()
	defer s.replayMu.Unlock()
	if s.authNonces == nil {
		s.authNonces = make(map[string]map[[wire.ClientNonceSize]byte]time.Time)
	}
	if s.nonceSweep.IsZero() || now.Sub(s.nonceSweep) >= authNonceSweepInterval {
		for user, nonces := range s.authNonces {
			for seen, expiry := range nonces {
				if !expiry.After(now) {
					delete(nonces, seen)
					s.nonceCount--
				}
			}
			if len(nonces) == 0 {
				delete(s.authNonces, user)
			}
		}
		s.nonceSweep = now
	}
	userNonces := s.authNonces[userID]
	if _, duplicate := userNonces[nonce]; duplicate {
		return false
	}
	if len(userNonces) >= maxAuthNoncesPerUser || s.nonceCount >= maxAuthNonces {
		return false
	}
	if userNonces == nil {
		userNonces = make(map[[wire.ClientNonceSize]byte]time.Time)
		s.authNonces[userID] = userNonces
	}
	userNonces[nonce] = now.Add(authNonceLifetime)
	s.nonceCount++
	return true
}

func writeAuthOK(control *quic.Stream, options Options) error {
	var reply wire.AuthOK
	if _, err := rand.Read(reply.SessionID[:]); err != nil {
		return err
	}
	reply.ProtocolMinor = 0
	reply.Capabilities = wire.RequiredCapabilities | wire.CapabilityIPv6
	reply.MaxStreams = options.MaxStreams
	reply.MaxUDPAssociations = options.MaxUDPAssociations
	reply.MaxUDPPayload = options.MaxUDPPayload
	reply.IdleTimeoutSeconds = uint16(options.IdleTimeout / time.Second)
	reply.HeartbeatSeconds = 10
	return wire.WriteFrame(control, wire.Frame{Type: wire.FrameAuthOK, Payload: reply.MarshalBinary()}, wire.MaxControlFrame)
}

func u16(v uint16) []byte {
	return binary.BigEndian.AppendUint16(nil, v)
}

type session struct {
	server             *Server
	conn               *quic.Conn
	control            *quic.Stream
	controlWrite       sync.Mutex
	userID             string
	ctx                context.Context
	cancel             context.CancelFunc
	streamSlots        chan struct{}
	assocMu            sync.Mutex
	assocWG            sync.WaitGroup
	associations       map[uint32]*udpAssociation
	seenAssociationIDs map[uint32]struct{}
	draining           atomic.Bool
	drainDone          chan struct{}
	shutdownOnce       sync.Once
	drainOnce          sync.Once
}

func newSession(server *Server, conn *quic.Conn, control *quic.Stream, userID string, parent context.Context) *session {
	ctx, cancel := context.WithCancel(parent)
	return &session{
		server:             server,
		conn:               conn,
		control:            control,
		userID:             userID,
		ctx:                ctx,
		cancel:             cancel,
		streamSlots:        make(chan struct{}, server.options.MaxStreams),
		associations:       make(map[uint32]*udpAssociation),
		seenAssociationIDs: make(map[uint32]struct{}),
		drainDone:          make(chan struct{}),
	}
}

func (s *session) beginShutdown() {
	s.shutdownOnce.Do(func() {
		s.assocMu.Lock()
		s.draining.Store(true)
		s.assocMu.Unlock()
		_ = s.writeControl(wire.Frame{Type: wire.FrameGoAway, Payload: u16(uint16(wire.ErrServerShutdown))})
		go func() {
			timer := time.NewTimer(serverDrainTimeout)
			defer timer.Stop()
			select {
			case <-timer.C:
				s.forceClose()
			case <-s.drainDone:
			}
		}()
	})
}

func (s *session) forceClose() {
	s.drainOnce.Do(func() {
		close(s.drainDone)
		_ = s.conn.CloseWithError(0x11, "CATONE server shutdown")
	})
}

func (s *session) run() {
	var workers sync.WaitGroup
	workers.Add(2)
	go func() { defer workers.Done(); defer s.cancel(); s.controlLoop() }()
	go func() { defer workers.Done(); defer s.cancel(); s.datagramLoop() }()
	for {
		stream, err := s.conn.AcceptStream(s.ctx)
		if err != nil {
			break
		}
		select {
		case s.streamSlots <- struct{}{}:
			workers.Add(1)
			go func(st *quic.Stream) {
				defer workers.Done()
				defer func() { <-s.streamSlots }()
				s.handleTCPStream(st)
			}(stream)
		default:
			sendTCPError(stream, wire.ErrResourceLimit)
		}
	}
	s.cancel()
	_ = s.control.SetReadDeadline(time.Now())
	s.closeAssociations()
	s.assocWG.Wait()
	_ = s.control.Close()
	workers.Wait()
	if s.draining.Load() {
		s.forceClose()
	} else {
		_ = s.conn.CloseWithError(0, "CATONE session stopping")
	}
}

func (s *session) writeControl(frame wire.Frame) error {
	s.controlWrite.Lock()
	defer s.controlWrite.Unlock()
	return wire.WriteFrame(s.control, frame, wire.MaxControlFrame)
}

func (s *session) controlLoop() {
	for {
		_ = s.control.SetReadDeadline(time.Now().Add(s.server.options.IdleTimeout))
		frame, err := wire.ReadValidatedFrame(s.control, wire.MaxControlFrame)
		if err != nil {
			return
		}
		switch frame.Type {
		case wire.FramePing:
			if len(frame.Payload) != 8 || s.writeControl(wire.Frame{Type: wire.FramePong, Payload: frame.Payload}) != nil {
				return
			}
		case wire.FramePong:
			if len(frame.Payload) != 8 {
				return
			}
		case wire.FrameUDPAssocOpen:
			if !s.openAssociation(frame.Payload) {
				return
			}
		case wire.FrameUDPAssocClose:
			id, _, err := wire.ParseUDPAssocClose(frame.Payload)
			if err != nil {
				return
			}
			s.removeAssociation(id)
		case wire.FrameError:
			scope, id, _, err := wire.ParseErrorPayload(frame.Payload)
			if err != nil {
				return
			}
			switch scope {
			case wire.ErrorScopeSession:
				return
			case wire.ErrorScopeUDPAssociation:
				s.removeAssociation(id)
			case wire.ErrorScopeStream:
				// The control stream has no stream association to cancel.
				return
			}
		default:
			return // unknown or wrong-direction control frames are protocol errors in v1
		}
	}
}

func (s *session) openAssociation(payload []byte) bool {
	id, address, err := wire.ParseUDPAssocOpen(payload)
	if err != nil {
		return false
	}
	s.assocMu.Lock()
	if s.draining.Load() {
		s.assocMu.Unlock()
		return s.writeAssociationError(id, wire.ErrServerShutdown) == nil
	}
	_, seen := s.seenAssociationIDs[id]
	if seen || len(s.associations) >= int(s.server.options.MaxUDPAssociations) || len(s.seenAssociationIDs) >= maxUsedAssociationIDs {
		activeLimitReached := len(s.associations) >= int(s.server.options.MaxUDPAssociations)
		totalLimitReached := len(s.seenAssociationIDs) >= maxUsedAssociationIDs
		s.assocMu.Unlock()
		code := wire.ErrMalformedFrame
		if !seen && (activeLimitReached || totalLimitReached) {
			code = wire.ErrResourceLimit
		}
		if err := s.writeAssociationError(id, code); err != nil {
			return false
		}
		return !seen
	}
	s.seenAssociationIDs[id] = struct{}{}
	s.assocMu.Unlock()

	ctx, cancel := context.WithTimeout(s.ctx, s.server.options.ConnectTimeout)
	ip, code := resolveAndAuthorize(ctx, address, s.server.options.AllowedTargetCIDRs, s.server.options.AllowedPrivateCIDRs)
	cancel()
	if code != 0 {
		if err := s.writeAssociationError(id, code); err != nil {
			return false
		}
		return true
	}
	udpConn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: ip, Port: int(address.Port)})
	if err != nil {
		if err := s.writeAssociationError(id, wire.ErrConnectFailed); err != nil {
			return false
		}
		return true
	}
	assoc := &udpAssociation{session: s, id: id, conn: udpConn, closed: make(chan struct{})}
	assoc.lastActivity.Store(time.Now().UnixNano())
	s.assocMu.Lock()
	if s.ctx.Err() != nil {
		s.assocMu.Unlock()
		assoc.close()
		return false
	}
	s.associations[id] = assoc
	s.assocWG.Add(1)
	s.assocMu.Unlock()
	go func() { defer s.assocWG.Done(); assoc.receiveLoop() }()
	payloadOK, _ := wire.UDPAssocOKPayload(id, s.server.options.MaxUDPPayload)
	if err := s.writeControl(wire.Frame{Type: wire.FrameUDPAssocOK, Payload: payloadOK}); err != nil {
		s.removeAssociation(id)
		return false
	}
	return true
}

func (s *session) writeAssociationError(id uint32, code wire.ErrorCode) error {
	payload, err := wire.ErrorPayload(wire.ErrorScopeUDPAssociation, id, code)
	if err != nil {
		return err
	}
	return s.writeControl(wire.Frame{Type: wire.FrameError, Payload: payload})
}

func (s *session) datagramLoop() {
	for {
		packet, err := s.conn.ReceiveDatagram(s.ctx)
		if err != nil {
			return
		}
		id, payload, err := wire.ParseUDPDatagram(packet)
		if err != nil || len(payload) > int(s.server.options.MaxUDPPayload) {
			continue
		}
		s.assocMu.Lock()
		assoc := s.associations[id]
		s.assocMu.Unlock()
		if assoc == nil {
			continue
		}
		assoc.lastActivity.Store(time.Now().UnixNano())
		if _, err := assoc.conn.Write(payload); err == nil {
			assoc.lastActivity.Store(time.Now().UnixNano())
		}
	}
}

func (s *session) removeAssociation(id uint32) {
	s.assocMu.Lock()
	assoc := s.associations[id]
	delete(s.associations, id)
	s.assocMu.Unlock()
	if assoc != nil {
		assoc.close()
	}
}

func (s *session) expireAssociation(id uint32, assoc *udpAssociation) {
	s.assocMu.Lock()
	if s.associations[id] != assoc {
		s.assocMu.Unlock()
		return
	}
	delete(s.associations, id)
	s.assocMu.Unlock()
	assoc.close()
	p, _ := wire.UDPAssocClosePayload(id, 1)
	_ = s.writeControl(wire.Frame{Type: wire.FrameUDPAssocClose, Payload: p})
}

func (s *session) closeAssociations() {
	s.assocMu.Lock()
	all := make([]*udpAssociation, 0, len(s.associations))
	for id, assoc := range s.associations {
		delete(s.associations, id)
		all = append(all, assoc)
	}
	s.assocMu.Unlock()
	for _, assoc := range all {
		assoc.close()
	}
}

type udpAssociation struct {
	session      *session
	id           uint32
	conn         *net.UDPConn
	closed       chan struct{}
	closeOnce    sync.Once
	lastActivity atomic.Int64
}

func (a *udpAssociation) close() {
	a.closeOnce.Do(func() {
		close(a.closed)
		_ = a.conn.Close()
	})
}

func (a *udpAssociation) receiveLoop() {
	buf := make([]byte, 65535)
	for {
		select {
		case <-a.closed:
			return
		case <-a.session.ctx.Done():
			return
		default:
		}
		_ = a.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, err := a.conn.Read(buf)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				last := time.Unix(0, a.lastActivity.Load())
				if time.Since(last) >= a.session.server.options.UDPAssociationIdleTime {
					a.session.expireAssociation(a.id, a)
					return
				}
				continue
			}
			return
		}
		a.lastActivity.Store(time.Now().UnixNano())
		if n > int(a.session.server.options.MaxUDPPayload) {
			continue
		}
		packet, err := wire.UDPDatagramPayload(a.id, buf[:n])
		if err != nil {
			continue
		}
		if err := a.session.conn.SendDatagram(packet); err != nil {
			// RFC 9221 DATAGRAM is best effort. A path that cannot carry the packet
			// drops it; no CATONE fragmentation or retransmission is attempted.
			continue
		}
	}
}

func (s *session) handleTCPStream(stream *quic.Stream) {
	_ = stream.SetReadDeadline(time.Now().Add(s.server.options.HandshakeTimeout))
	frame, err := wire.ReadValidatedFrame(stream, wire.MaxControlFrame)
	if err != nil {
		stream.CancelRead(0)
		stream.CancelWrite(0)
		return
	}
	if frame.Type != wire.FrameTCPOpen {
		sendTCPError(stream, wire.ErrMalformedFrame)
		return
	}
	address, err := wire.DecodeTCPOpen(frame.Payload)
	if err != nil {
		sendTCPError(stream, wire.ErrMalformedFrame)
		return
	}
	if s.draining.Load() {
		sendTCPError(stream, wire.ErrServerShutdown)
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, s.server.options.ConnectTimeout)
	defer cancel()
	ip, code := resolveAndAuthorize(ctx, address, s.server.options.AllowedTargetCIDRs, s.server.options.AllowedPrivateCIDRs)
	if code != 0 {
		sendTCPError(stream, code)
		return
	}
	dialer := net.Dialer{Timeout: s.server.options.ConnectTimeout}
	started := time.Now()
	target, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), fmt.Sprint(address.Port)))
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			sendTCPError(stream, wire.ErrConnectTimeout)
		} else {
			sendTCPError(stream, wire.ErrConnectFailed)
		}
		return
	}
	defer target.Close()
	connectMillis := time.Since(started).Milliseconds()
	if connectMillis < 0 {
		connectMillis = 0
	}
	if connectMillis > int64(^uint32(0)) {
		connectMillis = int64(^uint32(0))
	}
	if err := wire.WriteFrame(stream, wire.Frame{Type: wire.FrameTCPOpenOK, Payload: wire.TCPConnectResultPayload(uint32(connectMillis))}, wire.MaxControlFrame); err != nil {
		return
	}
	_ = stream.SetReadDeadline(time.Time{})
	_ = stream.SetWriteDeadline(time.Time{})
	copyDone := make(chan error, 2)
	go func() {
		_, err := io.Copy(target, stream)
		if tcp, ok := target.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		copyDone <- err
	}()
	go func() {
		_, err := io.Copy(stream, target)
		if err == nil {
			_ = stream.Close()
		}
		copyDone <- err
	}()
	first := <-copyDone
	if first != nil {
		stream.CancelRead(0)
		stream.CancelWrite(0)
		_ = target.Close()
	}
	<-copyDone
}

func sendTCPError(stream *quic.Stream, code wire.ErrorCode) {
	_ = wire.WriteFrame(stream, wire.Frame{Type: wire.FrameTCPOpenErr, Payload: u16(uint16(code))}, wire.MaxControlFrame)
	_ = stream.Close()
}

func resolveAndAuthorize(ctx context.Context, address wire.Address, targetCIDRs, privateCIDRs []*net.IPNet) (net.IP, wire.ErrorCode) {
	var candidates []net.IP
	if ip := net.ParseIP(address.Host); ip != nil {
		candidates = []net.IP{ip}
	} else {
		if !isValidDomain(address.Host) {
			return nil, wire.ErrConnectFailed
		}
		resolved, err := net.DefaultResolver.LookupIPAddr(ctx, address.Host)
		if err != nil || len(resolved) == 0 {
			return nil, wire.ErrConnectFailed
		}
		for _, result := range resolved {
			if result.IP == nil {
				return nil, wire.ErrPolicyDenied
			}
			candidates = append(candidates, result.IP)
		}
	}
	for _, ip := range candidates {
		if !targetIPAllowed(ip, targetCIDRs, privateCIDRs) {
			return nil, wire.ErrPolicyDenied
		}
	}
	return append(net.IP(nil), candidates[0]...), 0
}

func isValidDomain(host string) bool {
	if len(host) == 0 || len(host) > wire.MaxDomainName || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(strings.ToLower(host), ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}
	return true
}

func targetIPAllowed(ip net.IP, targetCIDRs, privateCIDRs []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if len(targetCIDRs) > 0 {
		allowed := false
		for _, cidr := range targetCIDRs {
			if cidr != nil && cidr.Contains(ip) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || !ip.IsGlobalUnicast() {
		return ipWithinAny(ip, privateCIDRs) || ipWithinAny(ip, targetCIDRs)
	}
	// Treat carrier-grade NAT and special-use ranges as non-public unless explicitly allowed.
	blocked := []string{"100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24"}
	for _, raw := range blocked {
		_, network, _ := net.ParseCIDR(raw)
		if network.Contains(ip) {
			return ipWithinAny(ip, privateCIDRs) || ipWithinAny(ip, targetCIDRs)
		}
	}
	return true
}

func ipWithinAny(ip net.IP, networks []*net.IPNet) bool {
	for _, network := range networks {
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

func isLoopbackListenAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ParseTokenHash converts a configured lowercase or uppercase SHA-256 hex string.
func ParseTokenHash(value string) ([32]byte, error) {
	var hash [32]byte
	b, decodeErr := hex.DecodeString(value)
	if decodeErr != nil || len(b) != len(hash) {
		return hash, errors.New("token_sha256 must be exactly 64 hexadecimal characters")
	}
	copy(hash[:], b)
	return hash, nil
}

// LoadOptions reads a restrictive YAML config. Config files may contain credential
// hashes and therefore must not be accessible to group or other users.
func LoadOptions(path string) (Options, error) {
	return loadOptionsYAML(path)
}

func ResolvePath(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}
