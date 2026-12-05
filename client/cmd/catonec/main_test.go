package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureLoopback(t *testing.T) {
	for _, address := range []string{"127.0.0.1:1080", "[::1]:1080", "127.0.0.2:0"} {
		if err := ensureLoopback(address); err != nil {
			t.Errorf("ensureLoopback(%q): %v", address, err)
		}
	}
	for _, address := range []string{"0.0.0.0:1080", "[::]:1080", "localhost:1080", ":1080", "not-an-address"} {
		if err := ensureLoopback(address); err == nil {
			t.Errorf("ensureLoopback(%q) accepted a non-loopback listener", address)
		}
	}
}

func TestReadTokenRequiresPrivateFileAndExactRawBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	expected := bytes.Repeat([]byte{0xa5}, 32)
	if err := os.WriteFile(path, expected, 0o600); err != nil {
		t.Fatal(err)
	}
	token, err := readToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(token[:], expected) {
		t.Fatal("readToken returned different token bytes")
	}
	wipe(token[:])

	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readToken(path); err == nil {
		t.Fatal("readToken accepted a token file accessible to group/other users")
	}

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, expected[:31], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readToken(path); err == nil {
		t.Fatal("readToken accepted a token with a non-32-byte length")
	}
}
