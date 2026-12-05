package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"catone/server/internal/catoned"
)

func main() {
	configPath := flag.String("config", "", "path to CATONE YAML configuration (required)")
	flag.Parse()
	if *configPath == "" {
		slog.Error("missing required --config")
		os.Exit(2)
	}
	options, err := catoned.LoadOptions(*configPath)
	if err != nil {
		slog.Error("load CATONE configuration", "error", err)
		os.Exit(1)
	}
	server, err := catoned.New(options)
	if err != nil {
		slog.Error("initialize CATONE server", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	slog.Info("CATONE QUIC listener started", "address", server.Addr().String(), "alpn", "catone/1")
	if err := server.Serve(ctx); err != nil {
		slog.Error("CATONE server stopped", "error", err)
		os.Exit(1)
	}
	slog.Info("CATONE server stopped")
}
