package mobileapi

import (
	"context"
	"errors"
	"io"
	"testing"
)

type dataAndErrorReader struct {
	data []byte
	read bool
}

func (r *dataAndErrorReader) Read(p []byte) (int, error) {
	if r.read {
		return 0, io.EOF
	}
	r.read = true
	return copy(p, r.data), io.EOF
}

func TestPreservingReaderReturnsDataBeforePendingError(t *testing.T) {
	var pending error
	reader := &preservingReader{
		reader:  &dataAndErrorReader{data: []byte("partial payload")},
		pending: &pending,
	}
	buffer := make([]byte, 64)
	n, err := reader.Read(buffer)
	if err != nil {
		t.Fatalf("first read returned error before data was consumed: %v", err)
	}
	if got, want := string(buffer[:n]), "partial payload"; got != want {
		t.Fatalf("first read got %q, want %q", got, want)
	}
	n, err = reader.Read(buffer)
	if n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("second read = (%d, %v), want (0, EOF)", n, err)
	}
}

func TestReceiveDatagramMapsOnlyDeadlineToEmptySentinel(t *testing.T) {
	packet, err := receiveDatagramOrEmpty(context.Background(), func(context.Context) ([]byte, error) {
		return nil, context.DeadlineExceeded
	})
	if err != nil || len(packet) != 0 {
		t.Fatalf("timeout result = (%x, %v), want empty packet and nil error", packet, err)
	}

	wantErr := errors.New("transport closed")
	_, err = receiveDatagramOrEmpty(context.Background(), func(context.Context) ([]byte, error) {
		return nil, wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("transport error = %v, want %v", err, wantErr)
	}

	wantPacket := []byte{0x30, 0, 0, 0, 1, 0xaa}
	packet, err = receiveDatagramOrEmpty(context.Background(), func(context.Context) ([]byte, error) {
		return wantPacket, nil
	})
	if err != nil || string(packet) != string(wantPacket) {
		t.Fatalf("packet result = (%x, %v), want %x and nil error", packet, err, wantPacket)
	}
}
