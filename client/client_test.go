package client

import (
	"errors"
	"testing"
	"time"

	"catone/protocol/wire"
)

func TestUDPConnWriteRejectsPayloadOverNegotiatedLimit(t *testing.T) {
	a := &UDPConn{client: &Client{}, id: 7, packets: make(chan []byte), done: make(chan struct{})}
	a.max.Store(4)
	a.established.Store(true)
	if n, err := a.Write([]byte("12345")); n != 0 || err == nil {
		t.Fatalf("Write over limit = %d, %v", n, err)
	}
}

func TestUDPConnCloseWakesReader(t *testing.T) {
	a := &UDPConn{client: &Client{}, id: 9, packets: make(chan []byte), done: make(chan struct{})}
	close(a.done)
	readDone := make(chan error, 1)
	go func() { _, err := a.Read(make([]byte, 8)); readDone <- err }()
	select {
	case err := <-readDone:
		if !errors.Is(err, errClientClosed) {
			t.Fatalf("Read after close = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Read was not woken by association close")
	}
}

func TestClientAssociationIDsNeverReuse(t *testing.T) {
	c := &Client{}
	first, err := c.nextAssociationID()
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.nextAssociationID()
	if err != nil {
		t.Fatal(err)
	}
	if first == 0 || second == 0 || first == second {
		t.Fatalf("association IDs = %d, %d", first, second)
	}
	c.nextAssoc.Store(uint64(^uint32(0)) - 1)
	if got, err := c.nextAssociationID(); err != nil || got != ^uint32(0) {
		t.Fatalf("last valid association ID = %d, %v", got, err)
	}
	if got, err := c.nextAssociationID(); err == nil || got != 0 {
		t.Fatalf("first exhausted allocation = %d, %v", got, err)
	}
	if got, err := c.nextAssociationID(); err == nil || got != 0 {
		t.Fatalf("allocation after exhaustion = %d, %v", got, err)
	}
}

func TestLateUDPAssociationOKForIssuedIDDoesNotCloseSession(t *testing.T) {
	c := &Client{
		closed:       make(chan struct{}),
		associations: make(map[uint32]*UDPConn),
	}
	c.nextAssoc.Store(1)
	payload, err := wire.UDPAssocOKPayload(1, 512)
	if err != nil {
		t.Fatal(err)
	}
	c.handleAssocOK(payload)
	select {
	case <-c.closed:
		t.Fatal("late UDP_ASSOC_OK for an already-issued ID closed the session")
	default:
	}
}

func TestUDPAssociationOKForNeverIssuedIDClosesSession(t *testing.T) {
	c := &Client{
		closed:       make(chan struct{}),
		associations: make(map[uint32]*UDPConn),
	}
	payload, err := wire.UDPAssocOKPayload(1, 512)
	if err != nil {
		t.Fatal(err)
	}
	c.handleAssocOK(payload)
	select {
	case <-c.closed:
	default:
		t.Fatal("UDP_ASSOC_OK for a never-issued ID did not close the session")
	}
}

func TestGoAwayStartsOneFiniteDrain(t *testing.T) {
	c := &Client{closed: make(chan struct{}), associations: make(map[uint32]*UDPConn)}
	c.beginGoAwayDrain()
	c.beginGoAwayDrain()
	if !c.draining.Load() {
		t.Fatal("GOAWAY did not mark the client draining")
	}
	select {
	case <-c.closed:
		t.Fatal("client closed immediately instead of draining")
	default:
	}
	select {
	case <-c.closed:
	case <-time.After(goAwayDrainTimeout + time.Second):
		t.Fatal("client session was not closed at the end of the drain window")
	}
}

func TestUDPAssocPayloadLimitIsApplicationPayloadOnly(t *testing.T) {
	p, err := wire.UDPDatagramPayloadWithLimit(11, []byte("abcd"), 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != wire.UDPDatagramOverhead+4 {
		t.Fatalf("encoded length = %d", len(p))
	}
	if _, err := wire.UDPDatagramPayloadWithLimit(11, []byte("abcde"), 4); !errors.Is(err, wire.ErrFrameTooLarge) {
		t.Fatalf("over-limit error = %v", err)
	}
}
