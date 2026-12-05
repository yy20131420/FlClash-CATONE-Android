package tunbridge

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	catclient "catone/client"
	"golang.getoutline.org/sdk/network/lwip2transport"
	"golang.org/x/sys/unix"
)

const supportedMTU = 1500

var (
	bridgeStateMu   sync.Mutex
	bridgeActive    bool
	ErrBridgeActive = errors.New("CATONE TUN bridge is already active")
)

// Bridge owns only a duplicated reference to the VpnService-owned TUN file
// descriptor. The VpnService remains the sole creator and lifecycle authority.
type Bridge struct {
	tun       *os.File
	device    io.ReadWriteCloser
	relay     *PacketRelay
	mtu       int
	failures  chan error
	done      chan struct{}
	workers   sync.WaitGroup
	closeOnce sync.Once
	errMu     sync.Mutex
	bridgeErr error
	closeErr  error
}

// StartTun connects an existing Android VpnService TUN descriptor to one
// authenticated CATONE session. MTU must be 1500 because the selected Outline
// lwIP device currently exposes a fixed 1500-byte packet MTU.
func StartTun(fd int32, mtu int32, c *catclient.Client) (*Bridge, error) {
	if c == nil {
		return nil, errors.New("CATONE client is required")
	}
	if fd < 0 {
		return nil, errors.New("TUN file descriptor must be non-negative")
	}
	if mtu != supportedMTU {
		return nil, fmt.Errorf("Outline lwIP TUN bridge requires MTU %d, got %d", supportedMTU, mtu)
	}

	bridgeStateMu.Lock()
	if bridgeActive {
		bridgeStateMu.Unlock()
		return nil, ErrBridgeActive
	}
	bridgeActive = true
	bridgeStateMu.Unlock()
	rollback := true
	defer func() {
		if rollback {
			bridgeStateMu.Lock()
			bridgeActive = false
			bridgeStateMu.Unlock()
		}
	}()

	dupFD, err := unix.Dup(int(fd))
	if err != nil {
		return nil, fmt.Errorf("duplicate VpnService TUN descriptor: %w", err)
	}
	unix.CloseOnExec(dupFD)
	tunFile := os.NewFile(uintptr(dupFD), "catone-vpn-tun-dup")
	if tunFile == nil {
		_ = unix.Close(dupFD)
		return nil, errors.New("create file handle for duplicated TUN descriptor")
	}

	adapters, err := NewAdapters(c)
	if err != nil {
		_ = tunFile.Close()
		return nil, err
	}
	device, err := lwip2transport.ConfigureDeviceWithRelay(adapters.TCP, adapters.UDP)
	if err != nil {
		_ = adapters.UDP.Close()
		_ = tunFile.Close()
		return nil, fmt.Errorf("configure Outline lwIP device: %w", err)
	}
	if device.MTU() != supportedMTU {
		_ = device.Close()
		_ = adapters.UDP.Close()
		_ = tunFile.Close()
		return nil, fmt.Errorf("Outline lwIP device MTU changed: want %d, got %d", supportedMTU, device.MTU())
	}

	b := &Bridge{
		tun:      tunFile,
		device:   device,
		relay:    adapters.UDP,
		mtu:      int(mtu),
		failures: make(chan error, 2),
		done:     make(chan struct{}),
	}
	rollback = false
	b.workers.Add(2)
	go b.pumpTunToDevice()
	go b.pumpDeviceToTun()
	go b.supervise()
	return b, nil
}

func (b *Bridge) pumpTunToDevice() {
	defer b.workers.Done()
	packet := make([]byte, b.mtu+1)
	for {
		n, err := b.tun.Read(packet)
		if err != nil {
			b.report(err)
			return
		}
		if n == 0 {
			continue
		}
		if n > b.mtu {
			b.report(fmt.Errorf("TUN input packet exceeds configured MTU %d", b.mtu))
			return
		}
		written, err := b.device.Write(packet[:n])
		if err != nil {
			b.report(fmt.Errorf("write IP packet to lwIP device: %w", err))
			return
		}
		if written != n {
			b.report(io.ErrShortWrite)
			return
		}
	}
}

func (b *Bridge) pumpDeviceToTun() {
	defer b.workers.Done()
	packet := make([]byte, b.mtu+1)
	for {
		n, err := b.device.Read(packet)
		if err != nil {
			b.report(fmt.Errorf("read IP packet from lwIP device: %w", err))
			return
		}
		if n == 0 {
			continue
		}
		if n > b.mtu {
			b.report(fmt.Errorf("lwIP output packet exceeds configured MTU %d", b.mtu))
			return
		}
		written, err := b.tun.Write(packet[:n])
		if err != nil {
			b.report(fmt.Errorf("write IP packet to VpnService TUN: %w", err))
			return
		}
		if written != n {
			b.report(io.ErrShortWrite)
			return
		}
	}
}

func (b *Bridge) report(err error) {
	if err == nil {
		return
	}
	select {
	case <-b.done:
		return
	default:
	}
	select {
	case b.failures <- err:
	default:
	}
}

func (b *Bridge) supervise() {
	select {
	case err := <-b.failures:
		b.errMu.Lock()
		if b.bridgeErr == nil {
			b.bridgeErr = err
		}
		b.errMu.Unlock()
		_ = b.Close()
	case <-b.done:
	}
}

// Done is closed when the bridge is stopped or a TUN/device I/O failure occurs.
func (b *Bridge) Done() <-chan struct{} {
	if b == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return b.done
}

// Wait blocks until the bridge closes and returns its terminal I/O error, if any.
func (b *Bridge) Wait() error {
	if b == nil {
		return nil
	}
	<-b.done
	b.errMu.Lock()
	defer b.errMu.Unlock()
	return b.bridgeErr
}

// Close tears down the duplicate descriptor and the Outline device, without
// closing the original descriptor retained by the VpnService.
func (b *Bridge) Close() error {
	if b == nil {
		return nil
	}
	b.closeOnce.Do(func() {
		close(b.done)
		if b.relay != nil {
			_ = b.relay.Close()
		}
		if b.device != nil {
			b.closeErr = b.device.Close()
		}
		if b.tun != nil {
			if err := b.tun.Close(); b.closeErr == nil {
				b.closeErr = err
			}
		}
		b.workers.Wait()
		bridgeStateMu.Lock()
		bridgeActive = false
		bridgeStateMu.Unlock()
	})
	return b.closeErr
}
