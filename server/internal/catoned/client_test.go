package catoned

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	catoneclient "catone/client"
	"catone/protocol/wire"
)

func TestGoClientAuthenticatesAndForwardsTCPAndUDP(t *testing.T) {
	serverCert, roots := newTestCertificate(t)
	token := [32]byte{0x2f, 0x4a, 0x61, 0x77}
	tokenHash := sha256.Sum256(token[:])
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	server, err := New(Options{
		ListenAddr:          "127.0.0.1:0",
		TLSConfig:           &tls.Config{Certificates: []tls.Certificate{serverCert}},
		Users:               map[string][32]byte{"android-device": tokenHash},
		AllowedPrivateCIDRs: []*net.IPNet{loopback},
		IdleTimeout:         10 * time.Second,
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
			conn, err := echoListener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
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
			n, peer, err := udpEcho.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if _, err := udpEcho.WriteToUDP(buf[:n], peer); err != nil {
				return
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	catone, err := catoneclient.Dial(ctx, catoneclient.Config{
		ServerAddress: server.Addr().String(),
		ServerName:    "localhost",
		RootCAs:       roots,
		UserID:        "android-device",
		Token:         token,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer catone.Close()
	if got := catone.AuthOK().Capabilities; got&wire.RequiredCapabilities != wire.RequiredCapabilities {
		t.Fatalf("negotiated capabilities = %#x", got)
	}
	echoHost, echoPortText, err := net.SplitHostPort(echoListener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var echoPort uint16
	if _, err := fmt.Sscanf(echoPortText, "%d", &echoPort); err != nil {
		t.Fatal(err)
	}
	flow, err := catone.OpenTCP(ctx, wire.Address{Host: echoHost, Port: echoPort})
	if err != nil {
		t.Fatal(err)
	}
	message := []byte("CATONE client to server TCP flow")
	if _, err := flow.Write(message); err != nil {
		t.Fatal(err)
	}
	if err := flow.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	response, err := io.ReadAll(flow)
	if err != nil {
		t.Fatal(err)
	}
	if string(response) != string(message) {
		t.Fatalf("TCP response = %q, want %q", response, message)
	}
	_ = flow.Close()

	udpPort := uint16(udpEcho.LocalAddr().(*net.UDPAddr).Port)
	udpFlow, err := catone.OpenUDP(ctx, wire.Address{Host: "127.0.0.1", Port: udpPort})
	if err != nil {
		t.Fatal(err)
	}
	defer udpFlow.Close()
	udpMessage := []byte("CATONE client to server UDP datagram")
	if n, err := udpFlow.Write(udpMessage); err != nil || n != len(udpMessage) {
		t.Fatalf("UDP Write = %d, %v", n, err)
	}
	_ = udpFlow.SetReadDeadline(time.Now().Add(5 * time.Second))
	udpResponse := make([]byte, 256)
	n, err := udpFlow.Read(udpResponse)
	if err != nil {
		t.Fatal(err)
	}
	if string(udpResponse[:n]) != string(udpMessage) {
		t.Fatalf("UDP response = %q, want %q", udpResponse[:n], udpMessage)
	}
}
