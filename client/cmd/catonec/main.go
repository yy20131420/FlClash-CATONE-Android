// Command catonec starts a CATONE client and a loopback-only SOCKS5 proxy.
// The raw 32-byte token is loaded from a private file and never appears in argv.
package main

import (
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	catclient "catone/client"
	"catone/client/socks5"
)

func main() {
	serverAddress := flag.String("server", "", "CATONE QUIC server host:port (required)")
	serverName := flag.String("server-name", "", "TLS certificate DNS/IP name; defaults to the server host")
	userID := flag.String("user", "", "CATONE user ID (required)")
	tokenFile := flag.String("token-file", "", "file containing exactly 32 raw token bytes (required)")
	listenAddress := flag.String("listen", "127.0.0.1:1080", "loopback SOCKS5 listen address")
	caFile := flag.String("ca-file", "", "optional PEM CA bundle for private CATONE server certificates")
	version := flag.Bool("version", false, "print version")
	flag.Parse()
	if *version {
		fmt.Println("catonec development build; CATONE Protocol v1 0.1-draft")
		return
	}
	if *serverAddress == "" || *userID == "" || *tokenFile == "" {
		fatal(errors.New("--server, --user and --token-file are required"))
	}
	if err := ensureLoopback(*listenAddress); err != nil {
		fatal(err)
	}
	token, err := readToken(*tokenFile)
	if err != nil {
		fatal(err)
	}
	defer wipe(token[:])
	var roots *x509.CertPool
	if *caFile != "" {
		pem, err := os.ReadFile(*caFile)
		if err != nil {
			fatal(fmt.Errorf("read CA bundle: %w", err))
		}
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			fatal(errors.New("CA bundle contains no usable certificates"))
		}
	}
	client, err := catclient.Dial(context.Background(), catclient.Config{
		ServerAddress: *serverAddress,
		ServerName:    *serverName,
		RootCAs:       roots,
		UserID:        *userID,
		Token:         token,
	})
	if err != nil {
		fatal(err)
	}
	defer client.Close()
	wipe(token[:])

	listener, err := net.Listen("tcp", *listenAddress)
	if err != nil {
		fatal(fmt.Errorf("listen SOCKS5: %w", err))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(os.Stderr, "CATONE authenticated; SOCKS5 listening on %s (loopback only)\n", listener.Addr())
	if err := socks5.Serve(ctx, listener, client); err != nil {
		fatal(err)
	}
}

func ensureLoopback(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid SOCKS5 listen address: %w", err)
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsLoopback() {
		return errors.New("SOCKS5 listener must use a loopback IP such as 127.0.0.1 or [::1]")
	}
	return nil
}

func readToken(path string) ([32]byte, error) {
	var token [32]byte
	info, err := os.Stat(path)
	if err != nil {
		return token, fmt.Errorf("stat token file: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return token, errors.New("token file must not grant group or other access (chmod 600)")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return token, fmt.Errorf("read token file: %w", err)
	}
	if len(data) != len(token) {
		wipe(data)
		return token, errors.New("token file must contain exactly 32 raw bytes; hex text and trailing newline are not accepted")
	}
	copy(token[:], data)
	wipe(data)
	return token, nil
}

func wipe(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "catonec:", err)
	os.Exit(1)
}
