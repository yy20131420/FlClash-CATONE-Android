package catoned

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const maxConfigBytes = 1 << 20

type fileConfig struct {
	ListenAddr string `yaml:"listen_addr"`
	TLS        struct {
		CertFile string `yaml:"cert_file"`
		KeyFile  string `yaml:"key_file"`
	} `yaml:"tls"`
	Users  []fileUser `yaml:"users"`
	Limits struct {
		MaxConnections     int    `yaml:"max_connections"`
		MaxStreams         uint16 `yaml:"max_streams"`
		MaxUDPAssociations uint16 `yaml:"max_udp_associations"`
		MaxUDPPayload      uint16 `yaml:"max_udp_payload"`
		HandshakeTimeout   string `yaml:"handshake_timeout"`
		IdleTimeout        string `yaml:"idle_timeout"`
		ConnectTimeout     string `yaml:"connect_timeout"`
		UDPIdleTimeout     string `yaml:"udp_association_idle_timeout"`
	} `yaml:"limits"`
	AllowedTargetCIDRs  []string `yaml:"allowed_target_cidrs"`
	AllowedPrivateCIDRs []string `yaml:"allow_private_cidrs"`
}

type fileUser struct {
	ID          string `yaml:"id"`
	TokenSHA256 string `yaml:"token_sha256"`
}

func loadOptionsYAML(path string) (Options, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Options{}, fmt.Errorf("stat CATONE config: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Options{}, errors.New("CATONE config must be a regular file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return Options{}, errors.New("CATONE config contains credential hashes and must be readable only by its owner (chmod 600)")
	}
	f, err := os.Open(path)
	if err != nil {
		return Options{}, fmt.Errorf("open CATONE config: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil {
		return Options{}, fmt.Errorf("read CATONE config: %w", err)
	}
	if len(data) > maxConfigBytes {
		return Options{}, errors.New("CATONE config exceeds 1 MiB")
	}
	var cfg fileConfig
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Options{}, fmt.Errorf("parse CATONE YAML config: %w", err)
	}
	if cfg.TLS.CertFile == "" || cfg.TLS.KeyFile == "" {
		return Options{}, errors.New("CATONE config requires tls.cert_file and tls.key_file")
	}
	base := filepath.Dir(path)
	certPath := ResolvePath(base, cfg.TLS.CertFile)
	keyPath := ResolvePath(base, cfg.TLS.KeyFile)
	certificate, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return Options{}, fmt.Errorf("load CATONE TLS key pair: %w", err)
	}
	users := make(map[string][32]byte, len(cfg.Users))
	for _, user := range cfg.Users {
		if _, duplicate := users[user.ID]; duplicate {
			return Options{}, fmt.Errorf("duplicate CATONE user ID %q", user.ID)
		}
		hash, err := ParseTokenHash(user.TokenSHA256)
		if err != nil {
			return Options{}, fmt.Errorf("invalid token hash for user %q", user.ID)
		}
		users[user.ID] = hash
	}
	parseCIDRs := func(field string, values []string) ([]*net.IPNet, error) {
		var networks []*net.IPNet
		for _, raw := range values {
			_, network, err := net.ParseCIDR(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid %s entry %q", field, raw)
			}
			networks = append(networks, network)
		}
		return networks, nil
	}
	targetCIDRs, err := parseCIDRs("allowed_target_cidrs", cfg.AllowedTargetCIDRs)
	if err != nil {
		return Options{}, err
	}
	privateCIDRs, err := parseCIDRs("allow_private_cidrs", cfg.AllowedPrivateCIDRs)
	if err != nil {
		return Options{}, err
	}
	parseDuration := func(name, value string) (time.Duration, error) {
		if value == "" {
			return 0, nil
		}
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return 0, fmt.Errorf("%s must be a positive duration such as 10s", name)
		}
		return duration, nil
	}
	handshake, err := parseDuration("limits.handshake_timeout", cfg.Limits.HandshakeTimeout)
	if err != nil {
		return Options{}, err
	}
	idle, err := parseDuration("limits.idle_timeout", cfg.Limits.IdleTimeout)
	if err != nil {
		return Options{}, err
	}
	connect, err := parseDuration("limits.connect_timeout", cfg.Limits.ConnectTimeout)
	if err != nil {
		return Options{}, err
	}
	udpIdle, err := parseDuration("limits.udp_association_idle_timeout", cfg.Limits.UDPIdleTimeout)
	if err != nil {
		return Options{}, err
	}

	return Options{
		ListenAddr:             cfg.ListenAddr,
		TLSConfig:              &tls.Config{Certificates: []tls.Certificate{certificate}},
		Users:                  users,
		MaxConnections:         cfg.Limits.MaxConnections,
		MaxStreams:             cfg.Limits.MaxStreams,
		MaxUDPAssociations:     cfg.Limits.MaxUDPAssociations,
		MaxUDPPayload:          cfg.Limits.MaxUDPPayload,
		HandshakeTimeout:       handshake,
		IdleTimeout:            idle,
		ConnectTimeout:         connect,
		UDPAssociationIdleTime: udpIdle,
		AllowedTargetCIDRs:     targetCIDRs,
		AllowedPrivateCIDRs:    privateCIDRs,
	}, nil
}
