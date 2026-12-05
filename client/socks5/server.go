// Package socks5 exposes an authenticated CATONE client as a loopback SOCKS5
// proxy. The caller owns the CATONE session and must bind the listener to a
// loopback address; this package does not add SOCKS authentication.
package socks5

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	catclient "catone/client"
	"catone/protocol/wire"
)

const (
	version5          = 5
	methodNoAuth      = 0
	methodUnsupported = 0xff
	cmdConnect        = 1
	cmdUDPAssociate   = 3
	replySucceeded    = 0
	replyGeneral      = 1
	replyDenied       = 2
	replyNetwork      = 3
	replyHost         = 4
	replyRefused      = 5
	replyCommand      = 7
	replyAddress      = 8
	addressIPv4       = 1
	addressDomain     = 3
	addressIPv6       = 4
	clientIdleTimeout = 10 * time.Second
	connectTimeout    = 10 * time.Second
)

// Serve accepts SOCKS5 clients until ctx is cancelled or listener is closed.
// SOCKS has no-authentication mode, so bind listener to loopback only.
func Serve(ctx context.Context, listener net.Listener, client *catclient.Client) error {
	if listener == nil || client == nil {
		return errors.New("CATONE SOCKS5 requires a listener and authenticated client")
	}
	if !isLoopbackListener(listener.Addr()) {
		return errors.New("CATONE SOCKS5 listener must bind to a loopback IP address")
	}
	if client.AuthOK().MaxStreams == 0 {
		return errors.New("CATONE server did not allow TCP streams")
	}
	var active sync.Map
	var handlers sync.WaitGroup
	stop := context.AfterFunc(ctx, func() {
		_ = listener.Close()
		active.Range(func(key, _ any) bool {
			_ = key.(net.Conn).Close()
			return true
		})
	})
	defer func() {
		stop()
		_ = listener.Close()
		active.Range(func(key, _ any) bool {
			_ = key.(net.Conn).Close()
			return true
		})
		handlers.Wait()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("accept CATONE SOCKS5 connection: %w", err)
		}
		active.Store(conn, struct{}{})
		handlers.Add(1)
		go func() {
			defer handlers.Done()
			defer active.Delete(conn)
			defer conn.Close()
			handleClient(ctx, conn, client)
		}()
	}
}

func handleClient(parent context.Context, conn net.Conn, client *catclient.Client) {
	_ = conn.SetDeadline(time.Now().Add(clientIdleTimeout))
	var greeting [2]byte
	if _, err := io.ReadFull(conn, greeting[:]); err != nil || greeting[0] != version5 || greeting[1] == 0 {
		return
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	noAuth := false
	for _, method := range methods {
		if method == methodNoAuth {
			noAuth = true
			break
		}
	}
	if !noAuth {
		_, _ = conn.Write([]byte{version5, methodUnsupported})
		return
	}
	if _, err := conn.Write([]byte{version5, methodNoAuth}); err != nil {
		return
	}

	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil || header[0] != version5 || header[2] != 0 {
		return
	}
	requested, err := readAddress(conn, header[3])
	if err != nil {
		_ = writeReply(conn, replyAddress, nil)
		return
	}
	if header[1] == cmdConnect {
		handleConnect(parent, conn, client, requested)
		return
	}
	if header[1] == cmdUDPAssociate {
		handleUDPAssociate(parent, conn, client, requested)
		return
	}
	_ = writeReply(conn, replyCommand, nil)
}

func handleConnect(parent context.Context, local net.Conn, client *catclient.Client, address wire.Address) {
	if _, err := wire.EncodeTCPOpen(address); err != nil {
		_ = writeReply(local, replyAddress, nil)
		return
	}
	ctx, cancel := context.WithTimeout(parent, connectTimeout)
	defer cancel()
	remote, err := client.OpenTCP(ctx, address)
	if err != nil {
		_ = writeReply(local, mapConnectError(err), nil)
		return
	}
	defer remote.Close()
	if err := writeReply(local, replySucceeded, nil); err != nil {
		return
	}
	_ = local.SetDeadline(time.Time{})
	_ = remote.SetDeadline(time.Time{})
	copyDone := make(chan error, 2)
	go func() {
		_, err := io.Copy(remote, local)
		_ = remote.CloseWrite()
		copyDone <- err
	}()
	go func() {
		_, err := io.Copy(local, remote)
		if tcp, ok := local.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		} else {
			_ = local.Close()
		}
		copyDone <- err
	}()
	first := <-copyDone
	if first != nil {
		_ = local.Close()
		_ = remote.Close()
	}
	<-copyDone
}

func mapConnectError(err error) byte {
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "policy") || strings.Contains(message, "denied"):
		return replyDenied
	case strings.Contains(message, "timeout"):
		return replyHost
	case strings.Contains(message, "refused"):
		return replyRefused
	default:
		return replyNetwork
	}
}

func handleUDPAssociate(parent context.Context, control net.Conn, client *catclient.Client, requested wire.Address) {
	maxAssociations := int(client.AuthOK().MaxUDPAssociations)
	if maxAssociations < 1 {
		_ = writeReply(control, replyCommand, nil)
		return
	}
	peerIP, err := hostIP(control.RemoteAddr())
	if err != nil {
		_ = writeReply(control, replyGeneral, nil)
		return
	}
	if requested.Host != "" {
		if ip := net.ParseIP(requested.Host); ip != nil && !ip.IsUnspecified() && !ip.Equal(peerIP) {
			_ = writeReply(control, replyDenied, nil)
			return
		}
	}
	localIP, err := loopbackFor(control.LocalAddr(), peerIP)
	if err != nil {
		_ = writeReply(control, replyGeneral, nil)
		return
	}
	udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: localIP})
	if err != nil {
		_ = writeReply(control, replyGeneral, nil)
		return
	}
	defer udpConn.Close()
	bound := udpConn.LocalAddr().(*net.UDPAddr)
	boundAddress := &wire.Address{Host: bound.IP.String(), Port: uint16(bound.Port)}
	if err := writeReply(control, replySucceeded, boundAddress); err != nil {
		return
	}
	_ = control.SetDeadline(time.Time{})

	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var clientAddressMu sync.RWMutex
	var clientAddress *net.UDPAddr
	if requested.Port != 0 {
		clientAddress = &net.UDPAddr{IP: append(net.IP(nil), peerIP...), Port: int(requested.Port)}
	}
	var targetMapMu sync.Mutex
	targets := make(map[udpTargetKey]*udpTarget)
	closeTargets := func() {
		targetMapMu.Lock()
		all := make([]*udpTarget, 0, len(targets))
		for _, target := range targets {
			all = append(all, target)
		}
		targets = make(map[udpTargetKey]*udpTarget)
		targetMapMu.Unlock()
		for _, target := range all {
			target.close()
		}
	}
	defer closeTargets()

	go func() {
		var data [1]byte
		if n, err := control.Read(data[:]); n != 0 || err != nil {
			cancel()
		}
	}()

	buffer := make([]byte, 65535)
	for {
		if ctx.Err() != nil {
			return
		}
		_ = udpConn.SetReadDeadline(time.Now().Add(time.Second))
		n, source, err := udpConn.ReadFromUDP(buffer)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			return
		}
		if !source.IP.Equal(peerIP) {
			continue
		}
		address, payload, err := parseUDPRequest(buffer[:n])
		if err != nil || len(payload) > int(client.AuthOK().MaxUDPPayload) {
			continue
		}
		clientAddressMu.Lock()
		if clientAddress == nil {
			clientAddress = &net.UDPAddr{IP: append(net.IP(nil), source.IP...), Port: source.Port}
		}
		allowedSource := clientAddress.IP.Equal(source.IP) && clientAddress.Port == source.Port
		clientAddressMu.Unlock()
		if !allowedSource {
			continue
		}

		target, err := getTarget(ctx, client, address, maxAssociations, targets, &targetMapMu, udpConn, &clientAddressMu, &clientAddress)
		if err != nil {
			continue
		}
		target.lastUsed.Store(time.Now().UnixNano())
		if _, err := target.conn.Write(payload); err != nil {
			target.close()
			targetMapMu.Lock()
			delete(targets, target.key)
			targetMapMu.Unlock()
		}
	}
}

type udpTargetKey struct {
	host string
	port uint16
}

type udpTarget struct {
	key      udpTargetKey
	address  wire.Address
	conn     *catclient.UDPConn
	proxyUDP *net.UDPConn
	peerMu   *sync.RWMutex
	peer     **net.UDPAddr
	closed   chan struct{}
	once     sync.Once
	lastUsed atomic.Int64
}

func getTarget(
	ctx context.Context,
	client *catclient.Client,
	address wire.Address,
	maxAssociations int,
	targets map[udpTargetKey]*udpTarget,
	mu *sync.Mutex,
	proxyUDP *net.UDPConn,
	peerMu *sync.RWMutex,
	peer **net.UDPAddr,
) (*udpTarget, error) {
	key := udpTargetKey{host: address.Host, port: address.Port}
	mu.Lock()
	defer mu.Unlock()
	if target := targets[key]; target != nil {
		target.lastUsed.Store(time.Now().UnixNano())
		return target, nil
	}
	if len(targets) >= maxAssociations {
		var oldest *udpTarget
		for _, candidate := range targets {
			if oldest == nil || candidate.lastUsed.Load() < oldest.lastUsed.Load() {
				oldest = candidate
			}
		}
		if oldest != nil {
			delete(targets, oldest.key)
			oldest.close()
		}
	}
	openCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	remote, err := client.OpenUDP(openCtx, address)
	if err != nil {
		return nil, err
	}
	target := &udpTarget{
		key: key, address: address, conn: remote, proxyUDP: proxyUDP,
		peerMu: peerMu, peer: peer, closed: make(chan struct{}),
	}
	target.lastUsed.Store(time.Now().UnixNano())
	targets[key] = target
	go target.readLoop()
	return target, nil
}

func (t *udpTarget) close() {
	t.once.Do(func() {
		close(t.closed)
		_ = t.conn.Close()
	})
}

func (t *udpTarget) readLoop() {
	buffer := make([]byte, 65535)
	for {
		if err := t.conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			return
		}
		n, err := t.conn.Read(buffer)
		if err != nil {
			select {
			case <-t.closed:
				return
			default:
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			return
		}
		packet, err := encodeUDPResponse(t.address, buffer[:n])
		if err != nil {
			continue
		}
		t.peerMu.RLock()
		peer := t.peer
		var peerCopy *net.UDPAddr
		if peer != nil && *peer != nil {
			peerCopy = &net.UDPAddr{IP: append(net.IP(nil), (*peer).IP...), Port: (*peer).Port}
		}
		t.peerMu.RUnlock()
		if peerCopy != nil {
			_, _ = t.proxyUDP.WriteToUDP(packet, peerCopy)
		}
	}
}

func readAddress(reader io.Reader, atyp byte) (wire.Address, error) {
	var address wire.Address
	switch atyp {
	case addressIPv4:
		var ip [4]byte
		if _, err := io.ReadFull(reader, ip[:]); err != nil {
			return address, err
		}
		address.Host = net.IP(ip[:]).String()
	case addressIPv6:
		var ip [16]byte
		if _, err := io.ReadFull(reader, ip[:]); err != nil {
			return address, err
		}
		address.Host = net.IP(ip[:]).String()
	case addressDomain:
		var size [1]byte
		if _, err := io.ReadFull(reader, size[:]); err != nil {
			return address, err
		}
		if size[0] == 0 {
			return address, errors.New("empty SOCKS5 domain")
		}
		domain := make([]byte, int(size[0]))
		if _, err := io.ReadFull(reader, domain); err != nil {
			return address, err
		}
		address.Host = string(domain)
	default:
		return address, fmt.Errorf("unsupported SOCKS5 address type %d", atyp)
	}
	var port [2]byte
	if _, err := io.ReadFull(reader, port[:]); err != nil {
		return address, err
	}
	address.Port = binary.BigEndian.Uint16(port[:])
	return address, nil
}

func parseUDPRequest(packet []byte) (wire.Address, []byte, error) {
	if len(packet) < 4 || packet[0] != 0 || packet[1] != 0 || packet[2] != 0 {
		return wire.Address{}, nil, errors.New("SOCKS5 UDP fragmentation is unsupported")
	}
	reader := bytes.NewReader(packet[4:])
	address, err := readAddress(reader, packet[3])
	if err != nil {
		return wire.Address{}, nil, err
	}
	if address.Port == 0 {
		return wire.Address{}, nil, errors.New("SOCKS5 UDP target port is zero")
	}
	payloadOffset := len(packet) - reader.Len()
	payload := packet[payloadOffset:]
	if _, err := wire.UDPAssocOpenPayload(1, address); err != nil {
		return wire.Address{}, nil, err
	}
	return address, payload, nil
}

func encodeUDPResponse(address wire.Address, payload []byte) ([]byte, error) {
	encoded, err := encodeAddress(address)
	if err != nil {
		return nil, err
	}
	result := make([]byte, 3+len(encoded)+len(payload))
	copy(result[3:], encoded)
	copy(result[3+len(encoded):], payload)
	return result, nil
}

func encodeAddress(address wire.Address) ([]byte, error) {
	if _, err := wire.UDPAssocOpenPayload(1, address); err != nil {
		return nil, err
	}
	var out []byte
	if ip := net.ParseIP(address.Host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			out = append(out, addressIPv4)
			out = append(out, ip4...)
		} else if ip16 := ip.To16(); ip16 != nil {
			out = append(out, addressIPv6)
			out = append(out, ip16...)
		}
	} else {
		if len(address.Host) > 255 {
			return nil, errors.New("SOCKS5 domain is too long")
		}
		out = append(out, addressDomain, byte(len(address.Host)))
		out = append(out, address.Host...)
	}
	return binary.BigEndian.AppendUint16(out, address.Port), nil
}

func writeReply(writer io.Writer, reply byte, bound *wire.Address) error {
	var address []byte
	if bound == nil {
		address = []byte{addressIPv4, 0, 0, 0, 0, 0, 0}
	} else {
		var err error
		address, err = encodeAddress(*bound)
		if err != nil {
			address = []byte{addressIPv4, 0, 0, 0, 0, 0, 0}
		}
	}
	response := []byte{version5, reply, 0}
	response = append(response, address...)
	_, err := writer.Write(response)
	return err
}

func hostIP(address net.Addr) (net.IP, error) {
	host, _, err := net.SplitHostPort(address.String())
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return nil, errors.New("SOCKS5 peer address is not an IP")
	}
	return ip, nil
}

func isLoopbackListener(address net.Addr) bool {
	host, _, err := net.SplitHostPort(address.String())
	if err != nil {
		return false
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func loopbackFor(local net.Addr, peerIP net.IP) (net.IP, error) {
	host, _, err := net.SplitHostPort(local.String())
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip != nil && !ip.IsUnspecified() {
		if !ip.IsLoopback() {
			return nil, errors.New("SOCKS5 UDP relay must bind to loopback")
		}
		return ip, nil
	}
	if peerIP.To4() != nil {
		return net.ParseIP("127.0.0.1"), nil
	}
	return net.ParseIP("::1"), nil
}
