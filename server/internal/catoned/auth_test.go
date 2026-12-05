package catoned

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"catone/protocol/wire"
	quic "github.com/quic-go/quic-go"
)

func TestQuicAuthenticationFailuresAreGeneric(t *testing.T) {
	serverCert, roots := newTestCertificate(t)
	validToken := [32]byte{0x17, 0x29, 0x31, 0x43}
	validTokenHash := sha256.Sum256(validToken[:])
	server, err := New(Options{
		ListenAddr: "127.0.0.1:0",
		TLSConfig:  &tls.Config{Certificates: []tls.Certificate{serverCert}},
		Users:      map[string][32]byte{"registered-device": validTokenHash},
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

	cases := []struct {
		name   string
		userID string
		token  [32]byte
	}{
		{name: "unknown-user", userID: "unregistered-device", token: validToken},
		{name: "wrong-token", userID: "registered-device", token: [32]byte{0xa5, 0x5a}},
	}
	var commonReply []byte
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			conn, err := quic.DialAddr(ctx, server.Addr().String(), &tls.Config{
				RootCAs:    roots,
				ServerName: "localhost",
				MinVersion: tls.VersionTLS13,
				NextProtos: []string{wire.ALPN},
			}, &quic.Config{
				EnableDatagrams:       true,
				Allow0RTT:             false,
				MaxIncomingStreams:    2,
				MaxIncomingUniStreams: -1,
				HandshakeIdleTimeout:  2 * time.Second,
				MaxIdleTimeout:        5 * time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.CloseWithError(0, "test complete")
			control, err := conn.OpenStreamSync(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var request wire.AuthRequest
			request.UserID = tc.userID
			request.Token = tc.token
			if _, err := rand.Read(request.ClientNonce[:]); err != nil {
				t.Fatal(err)
			}
			payload, err := request.MarshalBinary()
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
			if reply.Type != wire.FrameAuthErr || len(reply.Payload) != 2 {
				t.Fatalf("AUTH failure reply = type %#x payload %x", reply.Type, reply.Payload)
			}
			if got := uint16(reply.Payload[0])<<8 | uint16(reply.Payload[1]); got != uint16(wire.ErrAuthFailed) {
				t.Fatalf("AUTH failure code = %#x, want generic AUTH_FAILED", got)
			}
			if commonReply == nil {
				commonReply = append([]byte(nil), reply.Payload...)
			} else if string(reply.Payload) != string(commonReply) {
				t.Fatalf("authentication failure detail differs between cases: %x vs %x", reply.Payload, commonReply)
			}
		})
	}
}

func TestRememberAuthNonceConcurrencyExpiryAndUserIsolation(t *testing.T) {
	server := &Server{}
	now := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	var nonce [wire.ClientNonceSize]byte
	nonce[0] = 0x5a
	if !server.rememberAuthNonce("user-a", nonce, now) {
		t.Fatal("first nonce was rejected")
	}
	if server.rememberAuthNonce("user-a", nonce, now.Add(time.Second)) {
		t.Fatal("duplicate nonce was accepted")
	}

	var workers sync.WaitGroup
	var accepted atomic.Int32
	for i := 0; i < 64; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if server.rememberAuthNonce("user-a", nonce, now.Add(2*time.Second)) {
				accepted.Add(1)
			}
		}()
	}
	workers.Wait()
	if got := accepted.Load(); got != 0 {
		t.Fatalf("concurrent duplicate accepts = %d, want 0", got)
	}
	if !server.rememberAuthNonce("user-b", nonce, now.Add(2*time.Second)) {
		t.Fatal("same nonce for a different user was rejected")
	}
	if !server.rememberAuthNonce("user-a", nonce, now.Add(authNonceLifetime+authNonceSweepInterval)) {
		t.Fatal("nonce was not reusable after its replay window expired")
	}
}

func TestRememberAuthNoncePerUserLimitIsBounded(t *testing.T) {
	server := &Server{}
	now := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	for i := 0; i < maxAuthNoncesPerUser; i++ {
		var nonce [wire.ClientNonceSize]byte
		binary.BigEndian.PutUint64(nonce[:8], uint64(i+1))
		if !server.rememberAuthNonce("user-a", nonce, now) {
			t.Fatalf("nonce %d was rejected before per-user cache limit", i)
		}
	}
	var overLimit [wire.ClientNonceSize]byte
	binary.BigEndian.PutUint64(overLimit[:8], uint64(maxAuthNoncesPerUser+1))
	if server.rememberAuthNonce("user-a", overLimit, now) {
		t.Fatal("per-user cache accepted a nonce over its configured bound")
	}
	if !server.rememberAuthNonce("user-b", overLimit, now) {
		t.Fatal("one user's full nonce cache blocked another user")
	}
}

// Keep the net import linked to the documented loopback-only fixture address
// without relying on an external network or hostname lookup.
var _ net.Addr = (*net.UDPAddr)(nil)
