package mobileapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"

	catclient "catone/client"
	"catone/client/tunbridge"
	"catone/protocol/wire"
)

// TunnelSession is an authenticated CATONE client whose flows can be attached
// to an already-established Android VpnService TUN descriptor. It does not
// create a VPN interface or request VPN permission itself.
type TunnelSession struct {
	client  *catclient.Client
	mu      sync.Mutex
	bridge  *tunbridge.Bridge
	closed  bool
	lastErr string
}

// DialTunnel resolves no hostnames and uses the supplied numeric server IP.
// protect must call VpnService.protect(fd) on this exact UDP socket. The
// credential token is copied into CATONE's fixed-size authentication field;
// callers retain ownership of their byte slice and should wipe it after return.
func DialTunnel(serverIP string, port int32, serverName string, userID string, token []byte, protect SocketProtector) (*TunnelSession, error) {
	ip := net.ParseIP(serverIP)
	if ip == nil {
		return nil, errors.New("CATONE tunnel requires a resolved numeric server IP")
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("CATONE server port is out of range")
	}
	if serverName == "" || userID == "" {
		return nil, errors.New("CATONE TLS server name and user ID are required")
	}
	if len(token) != wire.TokenSize {
		return nil, fmt.Errorf("CATONE token must be exactly %d bytes", wire.TokenSize)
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

	var tokenField [wire.TokenSize]byte
	copy(tokenField[:], token)
	address := net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))
	client, err := catclient.Dial(context.Background(), catclient.Config{
		ServerAddress: address,
		ServerName:    serverName,
		UserID:        userID,
		Token:         tokenField,
		PacketConn:    packetConn,
	})
	for i := range tokenField {
		tokenField[i] = 0
	}
	if err != nil {
		return nil, err
	}
	return &TunnelSession{client: client}, nil
}

// StartTun attaches the authenticated session to a TUN descriptor already
// created by the owning VpnService. The bridge duplicates fd; caller retains
// and continues to own the original TUN descriptor. Current stack MTU is 1500.
func (s *TunnelSession) StartTun(fd int32, mtu int32) error {
	if s == nil {
		return errors.New("CATONE tunnel session is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.client == nil {
		return errors.New("CATONE tunnel session is closed")
	}
	if s.bridge != nil {
		return tunbridge.ErrBridgeActive
	}
	bridge, err := tunbridge.StartTun(fd, mtu, s.client)
	if err != nil {
		return err
	}
	s.bridge = bridge
	go func() {
		err := bridge.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.bridge == bridge {
			if err != nil {
				s.lastErr = err.Error()
			}
			s.bridge = nil
		}
	}()
	return nil
}

// StopTun stops only the flow bridge; the VpnService remains responsible for
// closing the original TUN descriptor and any foreground-service lifecycle.
func (s *TunnelSession) StopTun() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	bridge := s.bridge
	s.bridge = nil
	s.mu.Unlock()
	if bridge == nil {
		return nil
	}
	return bridge.Close()
}

func (s *TunnelSession) IsTunRunning() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	bridge := s.bridge
	s.mu.Unlock()
	if bridge == nil {
		return false
	}
	select {
	case <-bridge.Done():
		return false
	default:
		return true
	}
}

func (s *TunnelSession) LastError() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

// Close stops the TUN bridge before closing the single CATONE QUIC session.
func (s *TunnelSession) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	bridge := s.bridge
	s.bridge = nil
	client := s.client
	s.client = nil
	s.mu.Unlock()
	if bridge != nil {
		_ = bridge.Close()
	}
	if client != nil {
		return client.Close()
	}
	return nil
}
