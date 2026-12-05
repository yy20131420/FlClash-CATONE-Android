// Package tunbridge adapts CATONE TCP streams and fixed-target UDP associations
// to Outline SDK's flow-based TUN-to-transport interfaces.
package tunbridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	catclient "catone/client"
	"catone/protocol/wire"
	"golang.getoutline.org/sdk/network/packetrelay"
	"golang.getoutline.org/sdk/transport"
)

const (
	maxPacketRelayFlows = 64
	packetQueueDepth    = 64
	udpOpenTimeout      = 10 * time.Second
)

var (
	errRelayClosed = errors.New("CATONE packet relay is closed")
	errTargetLimit = errors.New("CATONE UDP association limit reached")
)

type tcpFlow interface {
	io.Reader
	io.Writer
	Close() error
	CloseRead()
	CloseWrite() error
	SetDeadline(time.Time) error
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
}

type udpFlow interface {
	io.Reader
	io.Writer
	Close() error
	SetDeadline(time.Time) error
}

type tcpOpener func(context.Context, wire.Address) (tcpFlow, error)
type udpOpener func(context.Context, wire.Address) (udpFlow, error)

// Adapters contains the interfaces required by lwip2transport. Close the relay
// when its owning tunnel stops; the TCP opener uses the same authenticated
// CATONE session supplied to NewAdapters.
type Adapters struct {
	TCP transport.StreamDialer
	UDP *PacketRelay
}

// NewAdapters binds Outline's flow APIs to one authenticated CATONE client.
func NewAdapters(c *catclient.Client) (*Adapters, error) {
	if c == nil {
		return nil, errors.New("CATONE client is required")
	}
	auth := c.AuthOK()
	if auth.MaxUDPAssociations > 0 && auth.MaxUDPPayload == 0 {
		return nil, errors.New("CATONE AUTH_OK has an invalid UDP payload limit")
	}
	tcp := &streamDialer{open: func(ctx context.Context, address wire.Address) (tcpFlow, error) {
		return c.OpenTCP(ctx, address)
	}}
	udp := newPacketRelay(uint32(auth.MaxUDPAssociations), int(auth.MaxUDPPayload), func(ctx context.Context, address wire.Address) (udpFlow, error) {
		return c.OpenUDP(ctx, address)
	})
	return &Adapters{TCP: tcp, UDP: udp}, nil
}

type streamDialer struct{ open tcpOpener }

var _ transport.StreamDialer = (*streamDialer)(nil)

func (d *streamDialer) DialStream(ctx context.Context, target string) (transport.StreamConn, error) {
	if d == nil || d.open == nil {
		return nil, errors.New("CATONE TCP dialer is not configured")
	}
	address, err := parseDestination(target)
	if err != nil {
		return nil, fmt.Errorf("invalid TUN TCP destination: %w", err)
	}
	flow, err := d.open(ctx, address)
	if err != nil {
		return nil, err
	}
	return &tcpStreamConn{flow: flow, remote: endpointAddr{network: "tcp", value: address.HostPort()}}, nil
}

type tcpStreamConn struct {
	flow   tcpFlow
	remote net.Addr
}

var _ transport.StreamConn = (*tcpStreamConn)(nil)

func (c *tcpStreamConn) Read(p []byte) (int, error)         { return c.flow.Read(p) }
func (c *tcpStreamConn) Write(p []byte) (int, error)        { return c.flow.Write(p) }
func (c *tcpStreamConn) Close() error                       { return c.flow.Close() }
func (c *tcpStreamConn) CloseRead() error                   { c.flow.CloseRead(); return nil }
func (c *tcpStreamConn) CloseWrite() error                  { return c.flow.CloseWrite() }
func (c *tcpStreamConn) LocalAddr() net.Addr                { return endpointAddr{network: "tcp", value: "catone"} }
func (c *tcpStreamConn) RemoteAddr() net.Addr               { return c.remote }
func (c *tcpStreamConn) SetDeadline(t time.Time) error      { return c.flow.SetDeadline(t) }
func (c *tcpStreamConn) SetReadDeadline(t time.Time) error  { return c.flow.SetReadDeadline(t) }
func (c *tcpStreamConn) SetWriteDeadline(t time.Time) error { return c.flow.SetWriteDeadline(t) }

type endpointAddr struct{ network, value string }

func (a endpointAddr) Network() string { return a.network }
func (a endpointAddr) String() string  { return a.value }

type PacketRelay struct {
	open       udpOpener
	maxTargets uint32
	maxPayload int
	mu         sync.Mutex
	targets    uint32
	flows      map[*udpAssociation]struct{}
	closed     bool
}

var _ packetrelay.PacketRelay = (*PacketRelay)(nil)

func newPacketRelay(maxTargets uint32, maxPayload int, open udpOpener) *PacketRelay {
	return &PacketRelay{open: open, maxTargets: maxTargets, maxPayload: maxPayload, flows: make(map[*udpAssociation]struct{})}
}

// NewAssociation creates one bounded per-flow packet queue. Target-specific CATONE
// associations are opened lazily by SendPacket and never shared between lwIP flows.
func (r *PacketRelay) NewAssociation() (packetrelay.PacketSender, packetrelay.PacketReceiver, error) {
	if r == nil {
		return nil, nil, packetrelay.ErrClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, nil, packetrelay.ErrClosed
	}
	if len(r.flows) >= maxPacketRelayFlows {
		return nil, nil, errors.New("CATONE packet relay flow limit reached")
	}
	a := &udpAssociation{relay: r, targets: make(map[netip.AddrPort]*udpTarget), packets: make(chan receivedPacket, packetQueueDepth), done: make(chan struct{})}
	r.flows[a] = struct{}{}
	return a, a, nil
}

// Close closes every flow and target association owned by this relay.
func (r *PacketRelay) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	flows := make([]*udpAssociation, 0, len(r.flows))
	for flow := range r.flows {
		flows = append(flows, flow)
	}
	r.mu.Unlock()
	for _, flow := range flows {
		_ = flow.Close()
	}
	return nil
}

type receivedPacket struct {
	payload []byte
	source  netip.AddrPort
}

type udpTarget struct {
	address netip.AddrPort
	flow    udpFlow
}

type udpAssociation struct {
	relay     *PacketRelay
	mu        sync.Mutex
	targets   map[netip.AddrPort]*udpTarget
	packets   chan receivedPacket
	done      chan struct{}
	closeOnce sync.Once
}

var _ packetrelay.PacketSender = (*udpAssociation)(nil)
var _ packetrelay.PacketReceiver = (*udpAssociation)(nil)

func (a *udpAssociation) SendPacket(p []byte, destination netip.AddrPort) error {
	if a == nil || a.relay == nil {
		return packetrelay.ErrClosed
	}
	if !destination.IsValid() || destination.Port() == 0 || destination.Addr().Zone() != "" {
		return errors.New("CATONE UDP destination must be a valid unzoned IP address and nonzero port")
	}
	if len(p) > a.relay.maxPayload {
		return fmt.Errorf("CATONE UDP payload %d exceeds negotiated limit %d", len(p), a.relay.maxPayload)
	}
	select {
	case <-a.done:
		return packetrelay.ErrClosed
	default:
	}

	a.mu.Lock()
	select {
	case <-a.done:
		a.mu.Unlock()
		return packetrelay.ErrClosed
	default:
	}
	target := a.targets[destination]
	if target == nil {
		if a.relay.open == nil || a.relay.maxTargets == 0 {
			a.mu.Unlock()
			return errors.New("CATONE server does not allow UDP associations")
		}
		if err := a.relay.reserveTarget(); err != nil {
			a.mu.Unlock()
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), udpOpenTimeout)
		flow, err := a.relay.open(ctx, wire.Address{Host: destination.Addr().String(), Port: destination.Port()})
		cancel()
		if err != nil {
			a.relay.releaseTarget()
			a.mu.Unlock()
			return err
		}
		select {
		case <-a.done:
			_ = flow.Close()
			a.relay.releaseTarget()
			a.mu.Unlock()
			return packetrelay.ErrClosed
		default:
		}
		target = &udpTarget{address: destination, flow: flow}
		a.targets[destination] = target
		go a.receiveLoop(target)
	}
	a.mu.Unlock()

	n, err := target.flow.Write(p)
	if err != nil {
		return fmt.Errorf("send CATONE UDP datagram: %w", err)
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

func (r *PacketRelay) reserveTarget() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return errRelayClosed
	}
	if r.targets >= r.maxTargets {
		return errTargetLimit
	}
	r.targets++
	return nil
}

func (r *PacketRelay) releaseTarget() {
	r.mu.Lock()
	if r.targets > 0 {
		r.targets--
	}
	r.mu.Unlock()
}

func (a *udpAssociation) receiveLoop(target *udpTarget) {
	buf := make([]byte, a.relay.maxPayload+1)
	for {
		n, err := target.flow.Read(buf)
		if err != nil {
			a.removeTarget(target)
			return
		}
		if n > a.relay.maxPayload {
			continue
		}
		packet := receivedPacket{payload: append([]byte(nil), buf[:n]...), source: target.address}
		select {
		case a.packets <- packet:
		case <-a.done:
			return
		default: // bounded receive queue: drop newest packet rather than block lwIP.
		}
	}
}

func (a *udpAssociation) removeTarget(target *udpTarget) {
	a.mu.Lock()
	removed := a.targets[target.address] == target
	if removed {
		delete(a.targets, target.address)
	}
	a.mu.Unlock()
	if removed {
		_ = target.flow.Close()
		a.relay.releaseTarget()
	}
}

func (a *udpAssociation) ReceivePackets(handler packetrelay.PacketHandler) error {
	if a == nil || handler == nil {
		return errors.New("CATONE packet receiver and handler are required")
	}
	for {
		select {
		case packet := <-a.packets:
			if err := handler.HandlePacket(packet.payload, packet.source); err != nil {
				return err
			}
		case <-a.done:
			return packetrelay.ErrClosed
		}
	}
}

func (a *udpAssociation) Close() error {
	if a == nil {
		return nil
	}
	a.closeOnce.Do(func() {
		close(a.done)
		a.mu.Lock()
		targets := make([]*udpTarget, 0, len(a.targets))
		for _, target := range a.targets {
			targets = append(targets, target)
		}
		a.targets = make(map[netip.AddrPort]*udpTarget)
		a.mu.Unlock()
		for _, target := range targets {
			_ = target.flow.Close()
			a.relay.releaseTarget()
		}
		a.relay.mu.Lock()
		delete(a.relay.flows, a)
		a.relay.mu.Unlock()
	})
	return nil
}

func parseDestination(hostport string) (wire.Address, error) {
	address, err := wire.AddressFromHostPort(hostport)
	if err != nil {
		return wire.Address{}, err
	}
	if ip := net.ParseIP(address.Host); ip == nil {
		return wire.Address{}, fmt.Errorf("TUN flow destination %q is not an IP address", address.Host)
	}
	return address, nil
}
