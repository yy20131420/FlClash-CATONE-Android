package catoned

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	catoneclient "catone/client"
	catonesocks "catone/client/socks5"
	"catone/protocol/wire"
	quic "github.com/quic-go/quic-go"
)

func TestParseTokenHash(t *testing.T) {
	input := hex.EncodeToString(make([]byte, 31)) + "01"
	got, err := ParseTokenHash(input)
	if err != nil {
		t.Fatal(err)
	}
	if got[31] != 1 {
		t.Fatalf("last byte = %d", got[31])
	}
	for _, invalid := range []string{"", "abc", string(make([]byte, 64)), input[:63] + "zz"} {
		if _, err := ParseTokenHash(invalid); err == nil {
			t.Fatalf("accepted invalid hash %q", invalid)
		}
	}
}

func TestTargetIPAllowed(t *testing.T) {
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	_, allowedPublic, _ := net.ParseCIDR("203.0.113.0/24")
	cases := []struct {
		name    string
		ip      string
		target  []*net.IPNet
		private []*net.IPNet
		want    bool
	}{
		{"public-default", "8.8.8.8", nil, nil, true},
		{"loopback-default-deny", "127.0.0.1", nil, nil, false},
		{"loopback-explicit-private-exception", "127.0.0.1", nil, []*net.IPNet{loopback}, true},
		{"target-allowlist-hit", "203.0.113.9", []*net.IPNet{allowedPublic}, nil, true},
		{"target-allowlist-miss", "8.8.8.8", []*net.IPNet{allowedPublic}, nil, false},
		{"documentation-range-deny", "203.0.113.9", nil, nil, false},
		{"cgnat-deny", "100.100.100.200", nil, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := targetIPAllowed(net.ParseIP(tc.ip), tc.target, tc.private); got != tc.want {
				t.Fatalf("targetIPAllowed(%s) = %v, want %v", tc.ip, got, tc.want)
			}
		})
	}
}

func TestResolveAndAuthorizeLiteralAndDomainValidation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ip, code := resolveAndAuthorize(ctx, wire.Address{Host: "127.0.0.1", Port: 443}, nil, nil)
	if ip != nil || code != wire.ErrPolicyDenied {
		t.Fatalf("private literal result = %v, %v", ip, code)
	}
	if _, code := resolveAndAuthorize(ctx, wire.Address{Host: "bad_name.example", Port: 443}, nil, nil); code != wire.ErrConnectFailed {
		t.Fatalf("invalid domain error = %v", code)
	}
}

func TestLoadOptionsRequiresPrivateConfigPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("listen_addr: 127.0.0.1:8443\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOptions(path); err == nil {
		t.Fatal("accepted world-readable credential config")
	}
}

func TestQuicTCPAndUDPEndToEnd(t *testing.T) {
	serverCert, roots := newTestCertificate(t)
	token := [32]byte{0x82, 0x11, 0x07, 0x55}
	tokenHash := sha256.Sum256(token[:])
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	server, err := New(Options{
		ListenAddr:             "127.0.0.1:0",
		TLSConfig:              &tls.Config{Certificates: []tls.Certificate{serverCert}},
		Users:                  map[string][32]byte{"device-test": tokenHash},
		AllowedPrivateCIDRs:    []*net.IPNet{loopback},
		IdleTimeout:            10 * time.Second,
		UDPAssociationIdleTime: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	serveCtx, stopServer := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(serveCtx) }()
	t.Cleanup(func() {
		stopServer()
		_ = server.Close()
		select {
		case err := <-serveDone:
			if err != nil {
				t.Errorf("server Serve: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("server did not stop")
		}
	})

	echoListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoListener.Close()
	go func() {
		for {
			c, err := echoListener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) { defer conn.Close(); _, _ = io.Copy(conn, conn) }(c)
		}
	}()

	udpEcho, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer udpEcho.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := udpEcho.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = udpEcho.WriteToUDP(buf[:n], addr)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	clientTLS := &tls.Config{RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS13, NextProtos: []string{wire.ALPN}}
	conn, err := quic.DialAddr(ctx, server.Addr().String(), clientTLS, &quic.Config{
		EnableDatagrams:       true,
		Allow0RTT:             false,
		MaxIncomingStreams:    8,
		MaxIncomingUniStreams: -1,
		HandshakeIdleTimeout:  3 * time.Second,
		MaxIdleTimeout:        10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseWithError(0, "test done")
	state := conn.ConnectionState()
	if state.TLS.Version != tls.VersionTLS13 || state.TLS.NegotiatedProtocol != wire.ALPN || !state.SupportsDatagrams.Remote {
		t.Fatalf("unexpected QUIC/TLS state: %#v", state)
	}

	control, err := conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var auth wire.AuthRequest
	auth.UserID = "device-test"
	auth.Token = token
	if _, err := rand.Read(auth.ClientNonce[:]); err != nil {
		t.Fatal(err)
	}
	payload, err := auth.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameAuth, Payload: payload}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	reply, err := wire.ReadFrame(control, wire.MaxControlFrame)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Type != wire.FrameAuthOK {
		t.Fatalf("AUTH reply type = %x", reply.Type)
	}
	if _, err := wire.ParseAuthOK(reply.Payload); err != nil {
		t.Fatal(err)
	}

	// Replaying the exact AUTH payload on a fresh TLS/QUIC connection must not
	// create another authenticated session, even with otherwise valid credentials.
	replayConn, err := quic.DialAddr(ctx, server.Addr().String(), clientTLS, &quic.Config{
		EnableDatagrams: true, Allow0RTT: false, MaxIncomingStreams: 2, MaxIncomingUniStreams: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	replayStream, err := replayConn.OpenStreamSync(ctx)
	if err != nil {
		_ = replayConn.CloseWithError(0, "test done")
		t.Fatal(err)
	}
	if err := wire.WriteFrame(replayStream, wire.Frame{Type: wire.FrameAuth, Payload: payload}, wire.MaxControlFrame); err != nil {
		_ = replayConn.CloseWithError(0, "test done")
		t.Fatal(err)
	}
	replayReply, err := wire.ReadValidatedFrame(replayStream, wire.MaxControlFrame)
	if err != nil {
		_ = replayConn.CloseWithError(0, "test done")
		t.Fatal(err)
	}
	if replayReply.Type != wire.FrameAuthErr || len(replayReply.Payload) != 2 || binary.BigEndian.Uint16(replayReply.Payload) != uint16(wire.ErrAuthFailed) {
		_ = replayConn.CloseWithError(0, "test done")
		t.Fatalf("replayed AUTH response = %#v, want generic AUTH_ERR", replayReply)
	}
	_ = replayConn.CloseWithError(0, "test done")

	// TCP test uses a real QUIC stream and demonstrates FIN/half-close propagation.
	tcpStream, err := conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	echoHost, echoPortText, _ := net.SplitHostPort(echoListener.Addr().String())
	echoPort, err := strconv.Atoi(echoPortText)
	if err != nil {
		t.Fatal(err)
	}
	tcpOpen, err := wire.EncodeTCPOpen(wire.Address{Host: echoHost, Port: uint16(echoPort)})
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(tcpStream, wire.Frame{Type: wire.FrameTCPOpen, Payload: tcpOpen}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	openReply, err := wire.ReadFrame(tcpStream, wire.MaxControlFrame)
	if err != nil {
		t.Fatal(err)
	}
	if openReply.Type != wire.FrameTCPOpenOK || len(openReply.Payload) != 4 {
		t.Fatalf("TCP_OPEN reply = %#v", openReply)
	}
	if _, err := tcpStream.Write([]byte("catone-tcp")); err != nil {
		t.Fatal(err)
	}
	if err := tcpStream.Close(); err != nil {
		t.Fatal(err)
	}
	echoed, err := io.ReadAll(tcpStream)
	if err != nil {
		t.Fatal(err)
	}
	if string(echoed) != "catone-tcp" {
		t.Fatalf("TCP echo = %q", echoed)
	}

	// UDP test uses the documented association target and the RFC 9221 DATAGRAM envelope.
	udpPort := uint16(udpEcho.LocalAddr().(*net.UDPAddr).Port)
	assocOpen, err := wire.UDPAssocOpenPayload(71, wire.Address{Host: "127.0.0.1", Port: udpPort})
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameUDPAssocOpen, Payload: assocOpen}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	assocReply, err := wire.ReadFrame(control, wire.MaxControlFrame)
	if err != nil {
		t.Fatal(err)
	}
	if assocReply.Type != wire.FrameUDPAssocOK {
		t.Fatalf("UDP_ASSOC reply type = %x", assocReply.Type)
	}
	if id, _, err := wire.ParseUDPAssocOK(assocReply.Payload); err != nil || id != 71 {
		t.Fatalf("UDP_ASSOC_OK = %x, %v", id, err)
	}
	packet, err := wire.UDPDatagramPayload(71, []byte("catone-udp"))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.SendDatagram(packet); err != nil {
		t.Fatal(err)
	}
	response, err := conn.ReceiveDatagram(ctx)
	if err != nil {
		t.Fatal(err)
	}
	responseID, responsePayload, err := wire.ParseUDPDatagram(response)
	if err != nil || responseID != 71 || string(responsePayload) != "catone-udp" {
		t.Fatalf("UDP echo = id %d, %q, %v", responseID, responsePayload, err)
	}
	closePayload, _ := wire.UDPAssocClosePayload(71, 0)
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameUDPAssocClose, Payload: closePayload}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
}

func TestSOCKS5LoopbackTCPAndUDPOverCATONE(t *testing.T) {
	serverCert, roots := newTestCertificate(t)
	token := [32]byte{0x43, 0x41, 0x54, 0x4f, 0x4e, 0x45}
	tokenHash := sha256.Sum256(token[:])
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	server, err := New(Options{
		ListenAddr:          "127.0.0.1:0",
		TLSConfig:           &tls.Config{Certificates: []tls.Certificate{serverCert}},
		Users:               map[string][32]byte{"socks-test": tokenHash},
		AllowedPrivateCIDRs: []*net.IPNet{loopback},
	})
	if err != nil {
		t.Fatal(err)
	}
	serveCtx, stopServer := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(serveCtx) }()
	t.Cleanup(func() {
		stopServer()
		_ = server.Close()
		select {
		case err := <-serveDone:
			if err != nil {
				t.Errorf("server Serve: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("server did not stop")
		}
	})

	tcpEcho, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcpEcho.Close()
	go func() {
		for {
			conn, err := tcpEcho.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	udpEcho, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer udpEcho.Close()
	go func() {
		buffer := make([]byte, 2048)
		for {
			n, addr, err := udpEcho.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			_, _ = udpEcho.WriteToUDP(buffer[:n], addr)
		}
	}()

	client, err := catoneclient.Dial(context.Background(), catoneclient.Config{
		ServerAddress: server.Addr().String(), ServerName: "localhost", RootCAs: roots,
		UserID: "socks-test", Token: token,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	socksCtx, stopSocks := context.WithCancel(context.Background())
	socksDone := make(chan error, 1)
	go func() { socksDone <- catonesocks.Serve(socksCtx, listener, client) }()
	t.Cleanup(func() {
		stopSocks()
		_ = listener.Close()
		select {
		case err := <-socksDone:
			if err != nil {
				t.Errorf("SOCKS5 Serve: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("SOCKS5 server did not stop")
		}
	})

	proxyAddress := listener.Addr().String()
	connect := func(request []byte) net.Conn {
		t.Helper()
		conn, err := net.DialTimeout("tcp", proxyAddress, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
			t.Fatal(err)
		}
		var method [2]byte
		if _, err := io.ReadFull(conn, method[:]); err != nil || method != [2]byte{5, 0} {
			t.Fatalf("SOCKS5 method = %v, %v", method, err)
		}
		if _, err := conn.Write(request); err != nil {
			t.Fatal(err)
		}
		return conn
	}

	tcpPort := uint16(tcpEcho.Addr().(*net.TCPAddr).Port)
	tcpRequest := []byte{5, 1, 0, 1, 127, 0, 0, 1, byte(tcpPort >> 8), byte(tcpPort)}
	tcpClient := connect(tcpRequest)
	var tcpReply [10]byte
	if _, err := io.ReadFull(tcpClient, tcpReply[:]); err != nil || tcpReply[1] != 0 {
		t.Fatalf("SOCKS5 TCP CONNECT reply = %v, %v", tcpReply, err)
	}
	if _, err := tcpClient.Write([]byte("catone-socks-tcp")); err != nil {
		t.Fatal(err)
	}
	echoed := make([]byte, len("catone-socks-tcp"))
	if _, err := io.ReadFull(tcpClient, echoed); err != nil || string(echoed) != "catone-socks-tcp" {
		t.Fatalf("SOCKS5 TCP echo = %q, %v", echoed, err)
	}

	udpRequest := []byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}
	udpControl := connect(udpRequest)
	var udpReply [10]byte
	if _, err := io.ReadFull(udpControl, udpReply[:]); err != nil || udpReply[1] != 0 {
		t.Fatalf("SOCKS5 UDP ASSOCIATE reply = %v, %v", udpReply, err)
	}
	relay := &net.UDPAddr{IP: net.IPv4(udpReply[4], udpReply[5], udpReply[6], udpReply[7]), Port: int(binary.BigEndian.Uint16(udpReply[8:]))}
	udpClient, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer udpClient.Close()
	_ = udpClient.SetReadDeadline(time.Now().Add(4 * time.Second))
	udpPort := uint16(udpEcho.LocalAddr().(*net.UDPAddr).Port)
	udpPacket := []byte{0, 0, 0, 1, 127, 0, 0, 1, byte(udpPort >> 8), byte(udpPort)}
	udpPacket = append(udpPacket, []byte("catone-socks-udp")...)
	if _, err := udpClient.WriteToUDP(udpPacket, relay); err != nil {
		t.Fatal(err)
	}
	response := make([]byte, 256)
	n, _, err := udpClient.ReadFromUDP(response)
	if err != nil {
		t.Fatal(err)
	}
	if n < 10 || response[0] != 0 || response[1] != 0 || response[2] != 0 || response[3] != 1 || string(response[10:n]) != "catone-socks-udp" {
		t.Fatalf("SOCKS5 UDP response = %v", response[:n])
	}
}

func TestServerCloseGoAwayDrainRejectsNewSessionsAndIsIdempotent(t *testing.T) {
	serverCert, roots := newTestCertificate(t)
	token := [32]byte{0x61, 0x74, 0x6f, 0x6e, 0x65}
	tokenHash := sha256.Sum256(token[:])
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	server, err := New(Options{
		ListenAddr:          "127.0.0.1:0",
		TLSConfig:           &tls.Config{Certificates: []tls.Certificate{serverCert}},
		Users:               map[string][32]byte{"shutdown-test": tokenHash},
		AllowedPrivateCIDRs: []*net.IPNet{loopback},
	})
	if err != nil {
		t.Fatal(err)
	}
	serveCtx, stopServer := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(serveCtx) }()
	defer func() {
		stopServer()
		_ = server.Close()
		select {
		case err := <-serveDone:
			if err != nil {
				t.Errorf("server Serve: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("server did not stop")
		}
	}()

	echoListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoListener.Close()
	go func() {
		for {
			conn, err := echoListener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	udpEcho, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer udpEcho.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := udpEcho.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = udpEcho.WriteToUDP(buf[:n], addr)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, server.Addr().String(), &tls.Config{
		RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS13, NextProtos: []string{wire.ALPN},
	}, &quic.Config{EnableDatagrams: true, MaxIncomingStreams: 4, MaxIncomingUniStreams: -1})
	if err != nil {
		t.Fatal(err)
	}
	control, err := conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth := wire.AuthRequest{UserID: "shutdown-test", Token: token}
	if _, err := rand.Read(auth.ClientNonce[:]); err != nil {
		t.Fatal(err)
	}
	payload, err := auth.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameAuth, Payload: payload}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	if reply, err := wire.ReadValidatedFrame(control, wire.MaxControlFrame); err != nil || reply.Type != wire.FrameAuthOK {
		t.Fatalf("AUTH reply = %#v, %v", reply, err)
	}
	echoHost, echoPortText, err := net.SplitHostPort(echoListener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	echoPort, err := strconv.Atoi(echoPortText)
	if err != nil {
		t.Fatal(err)
	}
	activeStream, err := conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	openPayload, err := wire.EncodeTCPOpen(wire.Address{Host: echoHost, Port: uint16(echoPort)})
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(activeStream, wire.Frame{Type: wire.FrameTCPOpen, Payload: openPayload}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	if reply, err := wire.ReadValidatedFrame(activeStream, wire.MaxControlFrame); err != nil || reply.Type != wire.FrameTCPOpenOK {
		t.Fatalf("initial TCP_OPEN reply = %#v, %v", reply, err)
	}
	udpPort := uint16(udpEcho.LocalAddr().(*net.UDPAddr).Port)
	udpAssociationOpen, err := wire.UDPAssocOpenPayload(77, wire.Address{Host: "127.0.0.1", Port: udpPort})
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameUDPAssocOpen, Payload: udpAssociationOpen}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	udpAssociationReply, err := wire.ReadValidatedFrame(control, wire.MaxControlFrame)
	if err != nil || udpAssociationReply.Type != wire.FrameUDPAssocOK {
		t.Fatalf("initial UDP_ASSOC_OPEN reply = %#v, %v", udpAssociationReply, err)
	}
	if associationID, _, err := wire.ParseUDPAssocOK(udpAssociationReply.Payload); err != nil || associationID != 77 {
		t.Fatalf("initial UDP_ASSOC_OK = %d, %v", associationID, err)
	}

	closeDone := make(chan struct{})
	go func() {
		for i := 0; i < 8; i++ {
			_ = server.Close()
		}
		close(closeDone)
	}()
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		t.Fatal("concurrent Close did not return")
	}
	goAway, err := wire.ReadValidatedFrame(control, wire.MaxControlFrame)
	if err != nil {
		t.Fatalf("read GOAWAY: %v", err)
	}
	if goAway.Type != wire.FrameGoAway || binary.BigEndian.Uint16(goAway.Payload) != uint16(wire.ErrServerShutdown) {
		t.Fatalf("GOAWAY = %#v, want SERVER_SHUTDOWN", goAway)
	}
	udpOpen, err := wire.UDPAssocOpenPayload(99, wire.Address{Host: "127.0.0.1", Port: 53})
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(control, wire.Frame{Type: wire.FrameUDPAssocOpen, Payload: udpOpen}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	udpError, err := wire.ReadValidatedFrame(control, wire.MaxControlFrame)
	if err != nil || udpError.Type != wire.FrameError {
		t.Fatalf("new UDP association error = %#v, %v", udpError, err)
	}
	scope, associationID, code, err := wire.ParseErrorPayload(udpError.Payload)
	if err != nil || scope != wire.ErrorScopeUDPAssociation || associationID != 99 || code != wire.ErrServerShutdown {
		t.Fatalf("new UDP association ERROR = scope:%d id:%d code:%#04x err:%v", scope, associationID, code, err)
	}
	udpPacket, err := wire.UDPDatagramPayload(77, []byte("still-udp-draining"))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.SendDatagram(udpPacket); err != nil {
		t.Fatalf("send on existing UDP association during drain: %v", err)
	}
	udpResponse, err := conn.ReceiveDatagram(ctx)
	if err != nil {
		t.Fatalf("receive on existing UDP association during drain: %v", err)
	}
	responseID, responsePayload, err := wire.ParseUDPDatagram(udpResponse)
	if err != nil || responseID != 77 || string(responsePayload) != "still-udp-draining" {
		t.Fatalf("existing UDP flow during drain = id:%d payload:%q err:%v", responseID, responsePayload, err)
	}
	if _, err := activeStream.Write([]byte("still-draining")); err != nil {
		t.Fatalf("write on existing TCP flow during drain: %v", err)
	}
	echoed := make([]byte, len("still-draining"))
	if _, err := io.ReadFull(activeStream, echoed); err != nil || string(echoed) != "still-draining" {
		t.Fatalf("existing TCP flow during drain = %q, %v", echoed, err)
	}
	newFlow, err := conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(newFlow, wire.Frame{Type: wire.FrameTCPOpen, Payload: openPayload}, wire.MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	newFlowReply, err := wire.ReadValidatedFrame(newFlow, wire.MaxControlFrame)
	if err != nil || newFlowReply.Type != wire.FrameTCPOpenErr || len(newFlowReply.Payload) != 2 || binary.BigEndian.Uint16(newFlowReply.Payload) != uint16(wire.ErrServerShutdown) {
		t.Fatalf("new TCP flow during drain = %#v, %v; want SERVER_SHUTDOWN", newFlowReply, err)
	}

	newCtx, newCancel := context.WithTimeout(context.Background(), time.Second)
	defer newCancel()
	if newConn, err := quic.DialAddr(newCtx, server.Addr().String(), &tls.Config{
		RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS13, NextProtos: []string{wire.ALPN},
	}, &quic.Config{EnableDatagrams: true, MaxIncomingStreams: 2, MaxIncomingUniStreams: -1}); err == nil {
		_ = newConn.CloseWithError(0, "test done")
		t.Fatal("new session connected after Server.Close")
	}

	select {
	case <-conn.Context().Done():
	case <-time.After(serverDrainTimeout + time.Second):
		t.Fatal("authenticated connection was not force-closed after drain timeout")
	}
	_ = conn.CloseWithError(0, "test done")
}

func newTestCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	certificate, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return certificate, roots
}
