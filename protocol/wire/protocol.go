// Package wire implements the CATONE Protocol v1 application wire format.
// It does not implement QUIC, TLS, authentication policy, or forwarding.
package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	ALPN                       = "catone/1"
	AuthVersion         uint16 = 1
	MaxUserID                  = 64
	TokenSize                  = 32
	ClientNonceSize            = 16
	SessionIDSize              = 16
	MaxControlFrame            = 64 * 1024 // LEN counts TYPE + FLAGS + PAYLOAD, excluding its own 4 bytes.
	MaxDomainName              = 253
	UDPDatagramKind     byte   = 0x30
	UDPDatagramOverhead        = 5
)

type FrameType byte

const (
	FrameAuth          FrameType = 0x01
	FrameAuthOK        FrameType = 0x02
	FrameAuthErr       FrameType = 0x03
	FramePing          FrameType = 0x04
	FramePong          FrameType = 0x05
	FrameUDPAssocOpen  FrameType = 0x06
	FrameUDPAssocOK    FrameType = 0x07
	FrameUDPAssocClose FrameType = 0x08
	FrameError         FrameType = 0x09
	FrameGoAway        FrameType = 0x0a
	FrameTCPOpen       FrameType = 0x20
	FrameTCPOpenOK     FrameType = 0x21
	FrameTCPOpenErr    FrameType = 0x22
)
const (
	CapabilityTCP         uint32 = 0x01
	CapabilityUDPDatagram uint32 = 0x02
	CapabilityIPv6        uint32 = 0x04
	RequiredCapabilities         = CapabilityTCP | CapabilityUDPDatagram
	KnownCapabilities            = RequiredCapabilities | CapabilityIPv6
)

// ErrorScope is the scope byte carried by ERROR. Scope values are a CATONE v1
// implementation clarification because the draft defined the field but not values.
const (
	ErrorScopeSession        byte = 0
	ErrorScopeStream         byte = 1
	ErrorScopeUDPAssociation byte = 2
)

type ErrorCode uint16

const (
	ErrAuthFailed            ErrorCode = 0x0001
	ErrVersionUnsupported    ErrorCode = 0x0002
	ErrMalformedFrame        ErrorCode = 0x0003
	ErrUnsupportedCapability ErrorCode = 0x0004
	ErrPolicyDenied          ErrorCode = 0x0005
	ErrConnectTimeout        ErrorCode = 0x0006
	ErrConnectFailed         ErrorCode = 0x0007
	ErrResourceLimit         ErrorCode = 0x0008
	ErrUDPTooLarge           ErrorCode = 0x0009
	ErrServerShutdown        ErrorCode = 0x000a
	ErrInternal              ErrorCode = 0x000b
)

var (
	ErrMalformed     = errors.New("malformed CATONE frame")
	ErrFrameTooLarge = errors.New("CATONE frame exceeds configured limit")
)

type Frame struct {
	Type    FrameType
	Flags   byte
	Payload []byte
}

// ReadFrame reads a length-prefixed CATONE frame without allocating before the
// declared length has been validated. max is the maximum LEN value (TYPE+FLAGS+PAYLOAD).
func ReadFrame(r io.Reader, max uint32) (Frame, error) {
	if max < 2 || max > MaxControlFrame {
		return Frame{}, fmt.Errorf("invalid frame limit %d", max)
	}
	var length [4]byte
	if _, err := io.ReadFull(r, length[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(length[:])
	if n < 2 {
		return Frame{}, fmt.Errorf("%w: length %d is below header size", ErrMalformed, n)
	}
	if n > max {
		return Frame{}, ErrFrameTooLarge
	}
	body := make([]byte, int(n))
	if _, err := io.ReadFull(r, body); err != nil {
		return Frame{}, err
	}
	if body[1] != 0 {
		return Frame{}, fmt.Errorf("%w: nonzero flags", ErrMalformed)
	}
	if !isKnownFrameType(FrameType(body[0])) {
		return Frame{}, fmt.Errorf("%w: unknown frame type 0x%02x", ErrMalformed, body[0])
	}
	return Frame{Type: FrameType(body[0]), Flags: body[1], Payload: body[2:]}, nil
}

func ReadValidatedFrame(r io.Reader, max uint32) (Frame, error) {
	f, err := ReadFrame(r, max)
	if err != nil {
		return Frame{}, err
	}
	if err := ValidateFramePayload(f); err != nil {
		return Frame{}, err
	}
	return f, nil
}

func isKnownFrameType(t FrameType) bool {
	switch t {
	case FrameAuth, FrameAuthOK, FrameAuthErr, FramePing, FramePong, FrameUDPAssocOpen, FrameUDPAssocOK, FrameUDPAssocClose, FrameError, FrameGoAway, FrameTCPOpen, FrameTCPOpenOK, FrameTCPOpenErr:
		return true
	default:
		return false
	}
}

func ValidateFramePayload(f Frame) error {
	want := func(n int) error {
		if len(f.Payload) != n {
			return fmt.Errorf("%w: frame payload length", ErrMalformed)
		}
		return nil
	}
	switch f.Type {
	case FrameAuth:
		_, err := ParseAuthRequest(f.Payload)
		return err
	case FrameAuthOK:
		_, err := ParseAuthOK(f.Payload)
		return err
	case FrameAuthErr, FrameTCPOpenErr:
		return want(2)
	case FramePing, FramePong:
		return want(8)
	case FrameUDPAssocOpen:
		_, _, err := ParseUDPAssocOpen(f.Payload)
		return err
	case FrameUDPAssocOK:
		_, _, err := ParseUDPAssocOK(f.Payload)
		return err
	case FrameUDPAssocClose:
		_, _, err := ParseUDPAssocClose(f.Payload)
		return err
	case FrameError:
		_, _, _, err := ParseErrorPayload(f.Payload)
		return err
	case FrameGoAway:
		return want(2)
	case FrameTCPOpen:
		_, err := DecodeTCPOpen(f.Payload)
		return err
	case FrameTCPOpenOK:
		return want(4)
	default:
		return fmt.Errorf("%w: unknown frame type", ErrMalformed)
	}
}

// WriteFrame serializes one CATONE frame. max uses the same LEN semantics as ReadFrame.
func WriteFrame(w io.Writer, frame Frame, max uint32) error {
	if max < 2 || max > MaxControlFrame {
		return fmt.Errorf("invalid frame limit %d", max)
	}
	if frame.Flags != 0 {
		return fmt.Errorf("%w: v1 flags must be zero", ErrMalformed)
	}
	if !isKnownFrameType(frame.Type) {
		return fmt.Errorf("%w: unknown frame type 0x%02x", ErrMalformed, byte(frame.Type))
	}
	length := uint64(len(frame.Payload)) + 2
	if length > uint64(max) || length > uint64(MaxControlFrame) {
		return ErrFrameTooLarge
	}
	var header [6]byte
	binary.BigEndian.PutUint32(header[:4], uint32(length))
	header[4] = byte(frame.Type)
	header[5] = frame.Flags
	if err := writeFull(w, header[:]); err != nil {
		return err
	}
	return writeFull(w, frame.Payload)
}
func writeFull(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if n < 0 || n > len(p) {
			return errors.New("writer returned invalid byte count")
		}
		p = p[n:]
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

type AuthRequest struct {
	UserID      string
	Token       [TokenSize]byte
	ClientNonce [ClientNonceSize]byte
}

func (a AuthRequest) MarshalBinary() ([]byte, error) {
	if !validUserID(a.UserID) {
		return nil, fmt.Errorf("%w: invalid user ID", ErrMalformed)
	}
	p := make([]byte, 0, 2+1+len(a.UserID)+1+TokenSize+ClientNonceSize)
	p = binary.BigEndian.AppendUint16(p, AuthVersion)
	p = append(p, byte(len(a.UserID)))
	p = append(p, a.UserID...)
	p = append(p, TokenSize)
	p = append(p, a.Token[:]...)
	p = append(p, a.ClientNonce[:]...)
	return p, nil
}
func ParseAuthRequest(p []byte) (AuthRequest, error) {
	var a AuthRequest
	if len(p) < 2+1+1+TokenSize+ClientNonceSize || binary.BigEndian.Uint16(p[:2]) != AuthVersion {
		return a, fmt.Errorf("%w: invalid AUTH version or length", ErrMalformed)
	}
	n := int(p[2])
	if n < 1 || n > MaxUserID || len(p) != 2+1+n+1+TokenSize+ClientNonceSize {
		return a, fmt.Errorf("%w: invalid AUTH user ID length", ErrMalformed)
	}
	a.UserID = string(p[3 : 3+n])
	if !validUserID(a.UserID) || p[3+n] != TokenSize {
		return AuthRequest{}, fmt.Errorf("%w: invalid AUTH fields", ErrMalformed)
	}
	copy(a.Token[:], p[4+n:4+n+TokenSize])
	copy(a.ClientNonce[:], p[4+n+TokenSize:])
	return a, nil
}
func validUserID(s string) bool {
	if len(s) < 1 || len(s) > MaxUserID || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

type AuthOK struct {
	SessionID          [SessionIDSize]byte
	ProtocolMinor      uint16
	Capabilities       uint32
	MaxStreams         uint16
	MaxUDPAssociations uint16
	MaxUDPPayload      uint16
	IdleTimeoutSeconds uint16
	HeartbeatSeconds   uint16
}

func (a AuthOK) MarshalBinary() []byte {
	p := make([]byte, 0, 32)
	p = append(p, a.SessionID[:]...)
	p = binary.BigEndian.AppendUint16(p, a.ProtocolMinor)
	p = binary.BigEndian.AppendUint32(p, a.Capabilities)
	p = binary.BigEndian.AppendUint16(p, a.MaxStreams)
	p = binary.BigEndian.AppendUint16(p, a.MaxUDPAssociations)
	p = binary.BigEndian.AppendUint16(p, a.MaxUDPPayload)
	p = binary.BigEndian.AppendUint16(p, a.IdleTimeoutSeconds)
	p = binary.BigEndian.AppendUint16(p, a.HeartbeatSeconds)
	return p
}
func ParseAuthOK(p []byte) (AuthOK, error) {
	var a AuthOK
	if len(p) != 32 {
		return a, fmt.Errorf("%w: AUTH_OK must be 32 bytes", ErrMalformed)
	}
	copy(a.SessionID[:], p[:16])
	a.ProtocolMinor = binary.BigEndian.Uint16(p[16:18])
	a.Capabilities = binary.BigEndian.Uint32(p[18:22])
	a.MaxStreams = binary.BigEndian.Uint16(p[22:24])
	a.MaxUDPAssociations = binary.BigEndian.Uint16(p[24:26])
	a.MaxUDPPayload = binary.BigEndian.Uint16(p[26:28])
	a.IdleTimeoutSeconds = binary.BigEndian.Uint16(p[28:30])
	a.HeartbeatSeconds = binary.BigEndian.Uint16(p[30:32])
	if a.Capabilities&^KnownCapabilities != 0 || a.Capabilities&RequiredCapabilities != RequiredCapabilities {
		return AuthOK{}, fmt.Errorf("%w: unsupported or missing required capabilities", ErrMalformed)
	}
	return a, nil
}

type Address struct {
	Host string
	Port uint16
}

// EncodeAddress emits IPv4, IPv6, or IDNA A-label ASCII Address encoding.
func EncodeAddress(a Address) ([]byte, error) {
	if a.Port == 0 || a.Host == "" {
		return nil, fmt.Errorf("%w: address host and nonzero port are required", ErrMalformed)
	}
	var p []byte
	if ip := net.ParseIP(a.Host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			p = append(p, 0x01)
			p = append(p, ip4...)
		} else {
			p = append(p, 0x02)
			p = append(p, ip.To16()...)
		}
	} else {
		host := strings.ToLower(a.Host)
		if !validDomain(host) {
			return nil, fmt.Errorf("%w: domain must be an IDNA A-label ASCII name", ErrMalformed)
		}
		p = append(p, 0x03, byte(len(host)))
		p = append(p, host...)
	}
	p = binary.BigEndian.AppendUint16(p, a.Port)
	return p, nil
}

// DecodeAddress parses one address and reports the number of bytes consumed.
// The caller must enforce whether trailing bytes are allowed for its frame.
func DecodeAddress(p []byte) (Address, int, error) {
	if len(p) < 1 {
		return Address{}, 0, ErrMalformed
	}
	var host string
	var offset int
	switch p[0] {
	case 0x01:
		if len(p) < 7 {
			return Address{}, 0, ErrMalformed
		}
		host, offset = net.IP(p[1:5]).String(), 5
	case 0x02:
		if len(p) < 19 {
			return Address{}, 0, ErrMalformed
		}
		host, offset = net.IP(p[1:17]).String(), 17
	case 0x03:
		if len(p) < 2 {
			return Address{}, 0, ErrMalformed
		}
		n := int(p[1])
		if n < 1 || n > MaxDomainName || len(p) < 2+n+2 {
			return Address{}, 0, ErrMalformed
		}
		host = string(p[2 : 2+n])
		if !validDomain(host) {
			return Address{}, 0, ErrMalformed
		}
		offset = 2 + n
	default:
		return Address{}, 0, fmt.Errorf("%w: unknown address type %d", ErrMalformed, p[0])
	}
	port := binary.BigEndian.Uint16(p[offset : offset+2])
	if port == 0 {
		return Address{}, 0, fmt.Errorf("%w: port zero", ErrMalformed)
	}
	return Address{Host: host, Port: port}, offset + 2, nil
}
func validDomain(s string) bool {
	if len(s) == 0 || len(s) > MaxDomainName || strings.HasSuffix(s, ".") {
		return false
	}
	for _, label := range strings.Split(strings.ToLower(s), ".") {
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
func EncodeTCPOpen(a Address) ([]byte, error) { return EncodeAddress(a) }
func DecodeTCPOpen(p []byte) (Address, error) {
	a, n, err := DecodeAddress(p)
	if err != nil {
		return Address{}, err
	}
	if n != len(p) {
		return Address{}, fmt.Errorf("%w: trailing TCP_OPEN bytes", ErrMalformed)
	}
	return a, nil
}
func UDPAssocOpenPayload(id uint32, a Address) ([]byte, error) {
	if id == 0 {
		return nil, fmt.Errorf("%w: association ID zero", ErrMalformed)
	}
	e, err := EncodeAddress(a)
	if err != nil {
		return nil, err
	}
	p := binary.BigEndian.AppendUint32(nil, id)
	return append(p, e...), nil
}
func ParseUDPAssocOpen(p []byte) (uint32, Address, error) {
	if len(p) < 11 {
		return 0, Address{}, ErrMalformed
	}
	id := binary.BigEndian.Uint32(p[:4])
	a, n, err := DecodeAddress(p[4:])
	if err != nil || 4+n != len(p) || id == 0 {
		return 0, Address{}, ErrMalformed
	}
	return id, a, nil
}
func UDPDatagramPayload(id uint32, payload []byte) ([]byte, error) {
	if id == 0 {
		return nil, fmt.Errorf("%w: association ID zero", ErrMalformed)
	}
	p := make([]byte, 5, 5+len(payload))
	p[0] = UDPDatagramKind
	binary.BigEndian.PutUint32(p[1:5], id)
	return append(p, payload...), nil
}
func UDPDatagramPayloadWithLimit(id uint32, payload []byte, max uint16) ([]byte, error) {
	if len(payload) > int(max) {
		return nil, fmt.Errorf("%w: UDP payload %d exceeds negotiated limit %d", ErrFrameTooLarge, len(payload), max)
	}
	return UDPDatagramPayload(id, payload)
}
func ParseUDPDatagram(p []byte) (uint32, []byte, error) {
	if len(p) < 5 || p[0] != UDPDatagramKind {
		return 0, nil, ErrMalformed
	}
	id := binary.BigEndian.Uint32(p[1:5])
	if id == 0 {
		return 0, nil, ErrMalformed
	}
	return id, p[5:], nil
}
func UDPAssocClosePayload(id uint32, reason uint16) ([]byte, error) {
	if id == 0 {
		return nil, fmt.Errorf("%w: association ID zero", ErrMalformed)
	}
	p := binary.BigEndian.AppendUint32(nil, id)
	return binary.BigEndian.AppendUint16(p, reason), nil
}
func ParseUDPAssocClose(p []byte) (uint32, uint16, error) {
	if len(p) != 6 {
		return 0, 0, ErrMalformed
	}
	id := binary.BigEndian.Uint32(p[:4])
	if id == 0 {
		return 0, 0, ErrMalformed
	}
	return id, binary.BigEndian.Uint16(p[4:]), nil
}
func ErrorPayload(scope byte, id uint32, code ErrorCode) ([]byte, error) {
	if scope > ErrorScopeUDPAssociation || (scope != ErrorScopeUDPAssociation && id != 0) || (scope == ErrorScopeUDPAssociation && id == 0) {
		return nil, fmt.Errorf("%w: invalid ERROR scope or association ID", ErrMalformed)
	}
	p := []byte{scope}
	p = binary.BigEndian.AppendUint32(p, id)
	return binary.BigEndian.AppendUint16(p, uint16(code)), nil
}
func ParseErrorPayload(p []byte) (scope byte, id uint32, code ErrorCode, err error) {
	if len(p) != 7 {
		err = ErrMalformed
		return
	}
	scope, id, code = p[0], binary.BigEndian.Uint32(p[1:5]), ErrorCode(binary.BigEndian.Uint16(p[5:]))
	if scope > ErrorScopeUDPAssociation || (scope != ErrorScopeUDPAssociation && id != 0) || (scope == ErrorScopeUDPAssociation && id == 0) {
		err = fmt.Errorf("%w: invalid ERROR scope or association ID", ErrMalformed)
	}
	return
}
func TCPConnectResultPayload(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }
func UDPAssocOKPayload(id uint32, max uint16) ([]byte, error) {
	if id == 0 {
		return nil, ErrMalformed
	}
	p := binary.BigEndian.AppendUint32(nil, id)
	return binary.BigEndian.AppendUint16(p, max), nil
}
func ParseUDPAssocOK(p []byte) (id uint32, max uint16, err error) {
	if len(p) != 6 {
		err = ErrMalformed
		return
	}
	id = binary.BigEndian.Uint32(p[:4])
	max = binary.BigEndian.Uint16(p[4:])
	if id == 0 {
		err = ErrMalformed
	}
	return
}
func AddressFromHostPort(hp string) (Address, error) {
	h, p, err := net.SplitHostPort(hp)
	if err != nil {
		return Address{}, err
	}
	v, err := strconv.ParseUint(p, 10, 16)
	if err != nil || v == 0 {
		return Address{}, fmt.Errorf("invalid target port")
	}
	return Address{Host: h, Port: uint16(v)}, nil
}
func (a Address) HostPort() string { return net.JoinHostPort(a.Host, strconv.Itoa(int(a.Port))) }
