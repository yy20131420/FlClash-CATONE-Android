package wire

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestFrameRoundTripAndLengthSemantics(t *testing.T) {
	var buf bytes.Buffer
	want := Frame{Type: FramePing, Payload: []byte{0, 1, 2, 3, 4, 5, 6, 7}}
	if err := WriteFrame(&buf, want, MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(buf.Bytes()); got != "0000000a04000001020304050607" {
		t.Fatalf("wire bytes = %s", got)
	}
	got, err := ReadFrame(&buf, MaxControlFrame)
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != want.Type || got.Flags != 0 || !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("round trip mismatch: %#v", got)
	}
}

func TestReadFrameRejectsInvalidLengthsAndFlags(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		max  uint32
		want error
	}{
		{"short-header", []byte{0, 0, 0, 1}, MaxControlFrame, ErrMalformed},
		{"too-large-before-body", []byte{0, 1, 0, 1}, 64, ErrFrameTooLarge},
		{"nonzero-flags", []byte{0, 0, 0, 2, 1, 1}, MaxControlFrame, ErrMalformed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadFrame(bytes.NewReader(tc.data), tc.max)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestValidateFramePayloadEnforcesTypeSpecificShape(t *testing.T) {
	validPing := Frame{Type: FramePing, Payload: []byte{0, 1, 2, 3, 4, 5, 6, 7}}
	if err := ValidateFramePayload(validPing); err != nil {
		t.Fatalf("valid PING: %v", err)
	}
	if err := ValidateFramePayload(Frame{Type: FramePing, Payload: []byte{1, 2, 3}}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("short PING payload: %v", err)
	}
	if err := ValidateFramePayload(Frame{Type: FrameAuthErr, Payload: []byte{1}}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("short AUTH_ERR payload: %v", err)
	}
	if err := ValidateFramePayload(Frame{Type: FrameGoAway, Payload: []byte{0}}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("short GOAWAY payload: %v", err)
	}
	if err := ValidateFramePayload(Frame{Type: FrameError, Payload: []byte{0, 0, 0, 0, 1, 0, 1}}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("ERROR with session scope and nonzero association: %v", err)
	}
}

func TestFrameLength65536IsAcceptedOnlyWhenBodyIsPresent(t *testing.T) {
	// LEN includes TYPE + FLAGS, so this body has 65536 bytes after the prefix.
	raw := append([]byte{0, 1, 0, 0, byte(FramePing), 0}, make([]byte, 65534)...)
	if len(raw) != 65536+4 {
		t.Fatalf("test frame size = %d", len(raw))
	}
	got, err := ReadFrame(bytes.NewReader(raw), MaxControlFrame)
	if err != nil || got.Type != FramePing || len(got.Payload) != 65534 {
		t.Fatalf("LEN=65536 read = %#v, %v", got, err)
	}
	if _, err := ReadFrame(bytes.NewReader(raw[:len(raw)-1]), MaxControlFrame); err == nil {
		t.Fatal("accepted truncated LEN=65536 body")
	}
}

func TestAuthRequestRoundTrip(t *testing.T) {
	var auth AuthRequest
	auth.UserID = "device-01"
	for i := range auth.Token {
		auth.Token[i] = byte(i)
	}
	for i := range auth.ClientNonce {
		auth.ClientNonce[i] = byte(0xa0 + i)
	}
	encoded, err := auth.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 2+1+len(auth.UserID)+1+TokenSize+ClientNonceSize {
		t.Fatalf("AUTH length = %d", len(encoded))
	}
	got, err := ParseAuthRequest(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != auth.UserID || got.Token != auth.Token || got.ClientNonce != auth.ClientNonce {
		t.Fatalf("round trip mismatch: %#v", got)
	}
	if _, err := ParseAuthRequest(append(encoded, 0)); !errors.Is(err, ErrMalformed) {
		t.Fatalf("trailing AUTH byte: %v", err)
	}
}

func TestAuthRejectsControlCharacters(t *testing.T) {
	for _, userID := range []string{"device\n01", "device\u008501"} {
		if _, err := (AuthRequest{UserID: userID}).MarshalBinary(); err == nil {
			t.Errorf("accepted control character in user ID %q", userID)
		}
	}
}

func TestAuthOKRoundTrip(t *testing.T) {
	var auth AuthOK
	for i := range auth.SessionID {
		auth.SessionID[i] = byte(i + 1)
	}
	auth.ProtocolMinor = 7
	auth.Capabilities = RequiredCapabilities | CapabilityIPv6
	auth.MaxStreams = 128
	auth.MaxUDPAssociations = 16
	auth.MaxUDPPayload = 1000
	auth.IdleTimeoutSeconds = 30
	auth.HeartbeatSeconds = 10
	got, err := ParseAuthOK(auth.MarshalBinary())
	if err != nil {
		t.Fatal(err)
	}
	if got != auth {
		t.Fatalf("round trip mismatch: got %#v, want %#v", got, auth)
	}
}

func TestAddressVectors(t *testing.T) {
	cases := []struct {
		name string
		addr Address
		wire string
	}{
		{"ipv4", Address{Host: "192.0.2.1", Port: 443}, "01c000020101bb"},
		{"ipv6", Address{Host: "2001:db8::1", Port: 53}, "0220010db80000000000000000000000010035"},
		{"domain", Address{Host: "example.com", Port: 80}, "030b6578616d706c652e636f6d0050"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := EncodeAddress(tc.addr)
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(encoded); got != tc.wire {
				t.Fatalf("encoded %s, want %s", got, tc.wire)
			}
			got, n, err := DecodeAddress(encoded)
			if err != nil || n != len(encoded) || got.Port != tc.addr.Port {
				t.Fatalf("decode = %#v, %d, %v", got, n, err)
			}
			if tc.name == "ipv6" {
				if got.Host != "2001:db8::1" {
					t.Fatalf("IPv6 host = %s", got.Host)
				}
			} else if got.Host != tc.addr.Host {
				t.Fatalf("host = %s, want %s", got.Host, tc.addr.Host)
			}
		})
	}
}

func TestAddressRejectsInvalidInput(t *testing.T) {
	for _, addr := range []Address{{Host: "example.com", Port: 0}, {Host: "bad_name.example", Port: 80}} {
		if _, err := EncodeAddress(addr); err == nil {
			t.Fatalf("accepted invalid address %#v", addr)
		}
	}
	for _, encoded := range [][]byte{{}, {4}, {1, 1}, {1, 1, 2, 3, 4, 0, 0}, {3, 0, 0, 80}, {3, 1, '-', 0, 80}} {
		if _, _, err := DecodeAddress(encoded); err == nil {
			t.Fatalf("accepted invalid address bytes %x", encoded)
		}
	}
}

func TestAddressPortBoundaries(t *testing.T) {
	for _, port := range []uint16{1, ^uint16(0)} {
		encoded, err := EncodeAddress(Address{Host: "example.com", Port: port})
		if err != nil {
			t.Fatalf("port %d: %v", port, err)
		}
		decoded, n, err := DecodeAddress(encoded)
		if err != nil || n != len(encoded) || decoded.Port != port {
			t.Fatalf("port %d decode = %#v, %d, %v", port, decoded, n, err)
		}
	}
}

func TestUDPVectorsAndAssociationLifecycleFrames(t *testing.T) {
	addr := Address{Host: "203.0.113.7", Port: 5353}
	open, err := UDPAssocOpenPayload(0x01020304, addr)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(open); got != "0102030401cb00710714e9" {
		t.Fatalf("UDP_ASSOC_OPEN = %s", got)
	}
	id, gotAddr, err := ParseUDPAssocOpen(open)
	if err != nil || id != 0x01020304 || gotAddr != addr {
		t.Fatalf("parsed OPEN = %x, %#v, %v", id, gotAddr, err)
	}

	datagram, err := UDPDatagramPayload(id, []byte("dns"))
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(datagram); got != "3001020304646e73" {
		t.Fatalf("DATAGRAM = %s", got)
	}
	gotID, payload, err := ParseUDPDatagram(datagram)
	if err != nil || gotID != id || string(payload) != "dns" {
		t.Fatalf("parsed DATAGRAM = %x, %q, %v", gotID, payload, err)
	}

	closeFrame, err := UDPAssocClosePayload(id, 2)
	if err != nil {
		t.Fatal(err)
	}
	closedID, reason, err := ParseUDPAssocClose(closeFrame)
	if err != nil || closedID != id || reason != 2 {
		t.Fatalf("parsed CLOSE = %x, %d, %v", closedID, reason, err)
	}
}

func TestControlPayloadLengthValidation(t *testing.T) {
	if _, _, _, err := ParseErrorPayload(make([]byte, 6)); !errors.Is(err, ErrMalformed) {
		t.Fatalf("short ERROR payload: %v", err)
	}
	if _, _, err := ParseUDPAssocOpen([]byte{0, 0, 0, 0, 1, 1, 2, 3, 4, 0, 1}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("zero association ID: %v", err)
	}
	if _, err := ErrorPayload(ErrorScopeSession, 1, ErrInternal); !errors.Is(err, ErrMalformed) {
		t.Fatalf("session ERROR with association ID: %v", err)
	}
	if _, err := ErrorPayload(ErrorScopeUDPAssociation, 0, ErrInternal); !errors.Is(err, ErrMalformed) {
		t.Fatalf("UDP ERROR with zero association ID: %v", err)
	}
	encoded, err := ErrorPayload(ErrorScopeUDPAssociation, 1, ErrInternal)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ParseErrorPayload(encoded); err != nil {
		t.Fatalf("valid encoded ERROR: %v", err)
	}
}

func TestSharedGoldenVectors(t *testing.T) {
	data, err := os.ReadFile("../test-vectors/v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Version int               `json:"version"`
		Vectors map[string]string `json:"vectors"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 {
		t.Fatalf("fixture version = %d, want 1", fixture.Version)
	}
	vector := func(name string) []byte {
		t.Helper()
		encoded, ok := fixture.Vectors[name]
		if !ok {
			t.Fatalf("missing shared vector %q", name)
		}
		decoded, err := hex.DecodeString(encoded)
		if err != nil {
			t.Fatalf("decode vector %q: %v", name, err)
		}
		return decoded
	}

	var frame bytes.Buffer
	if err := WriteFrame(&frame, Frame{Type: FramePing, Payload: []byte{0, 1, 2, 3, 4, 5, 6, 7}}, MaxControlFrame); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(frame.Bytes(), vector("ping_frame")) {
		t.Fatalf("PING vector mismatch: %x", frame.Bytes())
	}

	var auth AuthRequest
	auth.UserID = "device-01"
	for i := range auth.Token {
		auth.Token[i] = byte(i)
	}
	for i := range auth.ClientNonce {
		auth.ClientNonce[i] = byte(0xa0 + i)
	}
	authBytes, err := auth.MarshalBinary()
	if err != nil || !bytes.Equal(authBytes, vector("auth_request")) {
		t.Fatalf("AUTH vector mismatch: %x, err=%v", authBytes, err)
	}

	var authOK AuthOK
	for i := range authOK.SessionID {
		authOK.SessionID[i] = byte(i + 1)
	}
	authOK.ProtocolMinor = 7
	authOK.Capabilities = 7
	authOK.MaxStreams = 128
	authOK.MaxUDPAssociations = 16
	authOK.MaxUDPPayload = 1000
	authOK.IdleTimeoutSeconds = 30
	authOK.HeartbeatSeconds = 10
	if !bytes.Equal(authOK.MarshalBinary(), vector("auth_ok")) {
		t.Fatalf("AUTH_OK vector mismatch: %x", authOK.MarshalBinary())
	}

	addresses := map[string]Address{
		"address_ipv4":   {Host: "192.0.2.1", Port: 443},
		"address_ipv6":   {Host: "2001:db8::1", Port: 53},
		"address_domain": {Host: "example.com", Port: 80},
	}
	for name, address := range addresses {
		encoded, err := EncodeAddress(address)
		if err != nil || !bytes.Equal(encoded, vector(name)) {
			t.Errorf("%s vector mismatch: %x, err=%v", name, encoded, err)
		}
	}
	open, err := UDPAssocOpenPayload(0x01020304, Address{Host: "203.0.113.7", Port: 5353})
	if err != nil || !bytes.Equal(open, vector("udp_assoc_open")) {
		t.Fatalf("UDP_ASSOC_OPEN vector mismatch: %x, err=%v", open, err)
	}
	datagram, err := UDPDatagramPayload(0x01020304, []byte("dns"))
	if err != nil || !bytes.Equal(datagram, vector("udp_datagram")) {
		t.Fatalf("DATAGRAM vector mismatch: %x, err=%v", datagram, err)
	}
	closePayload, err := UDPAssocClosePayload(0x01020304, 2)
	if err != nil || !bytes.Equal(closePayload, vector("udp_assoc_close_payload")) {
		t.Fatalf("UDP_ASSOC_CLOSE vector mismatch: %x, err=%v", closePayload, err)
	}
}

func TestSharedInvalidFrameVectors(t *testing.T) {
	data, err := os.ReadFile("../test-vectors/v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Vectors map[string]string `json:"vectors"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	decode := func(name string) []byte {
		b, err := hex.DecodeString(fixture.Vectors[name])
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, name := range []string{"bad_flags_frame", "unknown_type_frame", "length_below_header"} {
		if _, err := ReadFrame(bytes.NewReader(decode(name)), MaxControlFrame); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := ReadValidatedFrame(bytes.NewReader(decode("bad_ping_payload_frame")), MaxControlFrame); !errors.Is(err, ErrMalformed) {
		t.Fatalf("bad_ping_payload_frame: got %v", err)
	}
}

func TestControlPayloadVectorsAndBoundaries(t *testing.T) {
	if got, _, _, err := ParseErrorPayload([]byte{2, 1, 2, 3, 4, 0, 9}); err != nil || got != ErrorScopeUDPAssociation {
		t.Fatalf("ERROR vector: %d, %v", got, err)
	}
	for _, p := range [][]byte{{0, 1, 2, 3, 4, 0, 9}, {3, 0, 0, 0, 0, 0, 9}} {
		if _, _, _, err := ParseErrorPayload(p); !errors.Is(err, ErrMalformed) {
			t.Errorf("accepted invalid ERROR %x", p)
		}
	}
	if _, err := ParseAuthOK((&AuthOK{Capabilities: RequiredCapabilities | 0x80000000}).MarshalBinary()); !errors.Is(err, ErrMalformed) {
		t.Fatalf("accepted reserved capability: %v", err)
	}
	if _, err := UDPDatagramPayloadWithLimit(1, make([]byte, 1000), 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := UDPDatagramPayloadWithLimit(1, make([]byte, 1001), 1000); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("oversize UDP: %v", err)
	}
}
