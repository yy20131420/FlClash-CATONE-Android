package tunbridge

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"sync"
	"testing"
	"time"

	"catone/protocol/wire"
	"golang.getoutline.org/sdk/network/packetrelay"
)

type testTCPFlow struct {
	readClosed  bool
	writeClosed bool
	closed      bool
}

func (f *testTCPFlow) Read([]byte) (int, error)         { return 0, io.EOF }
func (f *testTCPFlow) Write(p []byte) (int, error)      { return len(p), nil }
func (f *testTCPFlow) Close() error                     { f.closed = true; return nil }
func (f *testTCPFlow) CloseRead()                       { f.readClosed = true }
func (f *testTCPFlow) CloseWrite() error                { f.writeClosed = true; return nil }
func (f *testTCPFlow) SetDeadline(time.Time) error      { return nil }
func (f *testTCPFlow) SetReadDeadline(time.Time) error  { return nil }
func (f *testTCPFlow) SetWriteDeadline(time.Time) error { return nil }

func TestStreamDialerMapsTUNAddressAndPreservesHalfClose(t *testing.T) {
	var got wire.Address
	flow := &testTCPFlow{}
	dialer := &streamDialer{open: func(_ context.Context, address wire.Address) (tcpFlow, error) {
		got = address
		return flow, nil
	}}
	conn, err := dialer.DialStream(context.Background(), "[2001:db8::1]:443")
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != "2001:db8::1" || got.Port != 443 {
		t.Fatalf("CATONE TCP target = %#v", got)
	}
	if got := conn.RemoteAddr().String(); got != "[2001:db8::1]:443" {
		t.Fatalf("remote address = %q", got)
	}
	if err := conn.CloseRead(); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if !flow.readClosed || !flow.writeClosed {
		t.Fatalf("half-close not forwarded: read=%v write=%v", flow.readClosed, flow.writeClosed)
	}
	if _, err := dialer.DialStream(context.Background(), "example.com:443"); err == nil {
		t.Fatal("accepted a domain name for a TUN IP flow")
	}
}

type fakeUDPFlow struct {
	in      chan []byte
	done    chan struct{}
	once    sync.Once
	writeMu sync.Mutex
}

func newFakeUDPFlow() *fakeUDPFlow {
	return &fakeUDPFlow{in: make(chan []byte, 8), done: make(chan struct{})}
}
func (f *fakeUDPFlow) Read(p []byte) (int, error) {
	select {
	case packet := <-f.in:
		return copy(p, packet), nil
	case <-f.done:
		return 0, errors.New("fake UDP flow closed")
	}
}
func (f *fakeUDPFlow) Write(p []byte) (int, error) {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()
	select {
	case f.in <- append([]byte(nil), p...):
		return len(p), nil
	case <-f.done:
		return 0, errors.New("fake UDP flow closed")
	}
}
func (f *fakeUDPFlow) Close() error                { f.once.Do(func() { close(f.done) }); return nil }
func (f *fakeUDPFlow) SetDeadline(time.Time) error { return nil }

type packetResult struct {
	payload string
	source  netip.AddrPort
}
type packetCollector struct{ packets chan packetResult }

func (c packetCollector) HandlePacket(p []byte, source netip.AddrPort) error {
	c.packets <- packetResult{payload: string(p), source: source}
	return nil
}

func TestPacketRelaySplitsFixedTargetAssociationsAndClosesReceiver(t *testing.T) {
	var mu sync.Mutex
	opened := make(map[netip.AddrPort]int)
	relay := newPacketRelay(2, 100, func(_ context.Context, address wire.Address) (udpFlow, error) {
		ip, err := netip.ParseAddr(address.Host)
		if err != nil {
			return nil, err
		}
		key := netip.AddrPortFrom(ip, address.Port)
		mu.Lock()
		opened[key]++
		mu.Unlock()
		return newFakeUDPFlow(), nil
	})
	sender, receiver, err := relay.NewAssociation()
	if err != nil {
		t.Fatal(err)
	}
	collector := packetCollector{packets: make(chan packetResult, 4)}
	receiveDone := make(chan error, 1)
	go func() { receiveDone <- receiver.ReceivePackets(collector) }()

	first := netip.MustParseAddrPort("192.0.2.20:53")
	second := netip.MustParseAddrPort("[2001:db8::53]:5353")
	for _, tc := range []struct {
		payload string
		target  netip.AddrPort
	}{{"one", first}, {"two", second}, {"again", first}} {
		if err := sender.SendPacket([]byte(tc.payload), tc.target); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]netip.AddrPort{}
	for i := 0; i < 3; i++ {
		select {
		case packet := <-collector.packets:
			seen[packet.payload] = packet.source
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for CATONE UDP response")
		}
	}
	if seen["one"] != first || seen["again"] != first || seen["two"] != second {
		t.Fatalf("response sources = %#v", seen)
	}
	mu.Lock()
	firstOpens, secondOpens := opened[first], opened[second]
	mu.Unlock()
	if firstOpens != 1 || secondOpens != 1 {
		t.Fatalf("target associations opened = first:%d second:%d, want one each", firstOpens, secondOpens)
	}
	if err := sender.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-receiveDone:
		if !errors.Is(err, packetrelay.ErrClosed) {
			t.Fatalf("ReceivePackets after Close = %v, want ErrClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("closing sender did not release active ReceivePackets")
	}
}

func TestPacketRelayEnforcesNegotiatedTargetLimit(t *testing.T) {
	opened := 0
	relay := newPacketRelay(1, 8, func(_ context.Context, _ wire.Address) (udpFlow, error) {
		opened++
		return newFakeUDPFlow(), nil
	})
	sender, _, err := relay.NewAssociation()
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.SendPacket([]byte("a"), netip.MustParseAddrPort("192.0.2.1:53")); err != nil {
		t.Fatal(err)
	}
	if err := sender.SendPacket([]byte("b"), netip.MustParseAddrPort("192.0.2.2:53")); !errors.Is(err, errTargetLimit) {
		t.Fatalf("second target error = %v, want target limit", err)
	}
	if opened != 1 {
		t.Fatalf("opened %d CATONE associations, want 1", opened)
	}
	if err := sender.SendPacket(make([]byte, 9), netip.MustParseAddrPort("192.0.2.1:53")); err == nil {
		t.Fatal("accepted payload above negotiated maximum")
	}
	_ = sender.Close()
	if err := relay.Close(); err != nil {
		t.Fatal(err)
	}
}
