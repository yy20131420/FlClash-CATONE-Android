//go:build android

package mobile

import (
	"errors"

	catonemobile "catone/client/mobileapi"
)

// CatoneSocketProtector is implemented by Android VpnService. Returning false
// prevents CATONE from sending packets on an unprotected socket.
type CatoneSocketProtector interface {
	Protect(fd int32) (bool, error)
}

type catoneSocketProtector struct {
	handler CatoneSocketProtector
}

func (p catoneSocketProtector) Protect(fd int32) bool {
	if p.handler == nil {
		return false
	}
	protected, err := p.handler.Protect(fd)
	return err == nil && protected
}

// CatoneTunnel owns the authenticated CATONE QUIC session and a bridge attached
// to a TUN descriptor established by Android VpnService. It never creates a VPN.
type CatoneTunnel struct {
	session *catonemobile.TunnelSession
}

// DialCatoneTunnel performs real TLS 1.3/CATONE authentication and requires
// Android to protect the exact UDP socket before the first QUIC packet is sent.
func DialCatoneTunnel(serverIP string, port int32, serverName, userID string, token []byte, protector CatoneSocketProtector) (*CatoneTunnel, error) {
	if protector == nil {
		return nil, errors.New("CATONE requires an Android VpnService socket protector")
	}
	session, err := catonemobile.DialTunnel(serverIP, port, serverName, userID, token, catoneSocketProtector{handler: protector})
	if err != nil {
		return nil, err
	}
	return &CatoneTunnel{session: session}, nil
}

// StartTun attaches to an existing Android VpnService TUN descriptor.
func (t *CatoneTunnel) StartTun(fd int32, mtu int32) error {
	if t == nil || t.session == nil {
		return errors.New("CATONE tunnel is not connected")
	}
	return t.session.StartTun(fd, mtu)
}

func (t *CatoneTunnel) StopTun() error {
	if t == nil || t.session == nil {
		return nil
	}
	return t.session.StopTun()
}

func (t *CatoneTunnel) IsTunRunning() bool {
	return t != nil && t.session != nil && t.session.IsTunRunning()
}

func (t *CatoneTunnel) LastError() string {
	if t == nil || t.session == nil {
		return ""
	}
	return t.session.LastError()
}

func (t *CatoneTunnel) Close() error {
	if t == nil || t.session == nil {
		return nil
	}
	return t.session.Close()
}
