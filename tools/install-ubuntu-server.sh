#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "Usage: sudo $0 /path/to/catoned /path/to/config-directory" >&2
  echo "Config directory must contain server.yaml, server.crt and server.key." >&2
  exit 2
}
[[ $# -eq 2 ]] || usage
binary=$(realpath -- "$1")
config_dir=$(realpath -- "$2")

if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  echo "run this installer as root (for example, with sudo)" >&2
  exit 1
fi
for command in systemctl install useradd getent; do
  command -v "$command" >/dev/null || { echo "required command not found: $command" >&2; exit 1; }
done
[[ -f "$binary" && -x "$binary" ]] || { echo "catoned binary is missing or not executable" >&2; exit 1; }
for file in server.yaml server.crt server.key; do
  [[ -f "$config_dir/$file" ]] || { echo "missing $config_dir/$file" >&2; exit 1; }
done
[[ ! -e /etc/systemd/system/catone.service ]] || { echo "catone.service already exists; refusing to overwrite" >&2; exit 1; }
[[ ! -e /etc/catone/server.yaml ]] || { echo "/etc/catone/server.yaml already exists; refusing to overwrite credentials" >&2; exit 1; }

if ! getent group catone >/dev/null; then
  groupadd --system catone
fi
if ! getent passwd catone >/dev/null; then
  useradd --system --gid catone --home-dir /nonexistent --no-create-home \
    --shell /usr/sbin/nologin catone
fi
install -d -o root -g catone -m 0750 /etc/catone
install -o catone -g catone -m 0600 "$config_dir/server.yaml" /etc/catone/server.yaml
install -o root -g root -m 0644 "$config_dir/server.crt" /etc/catone/server.crt
install -o catone -g catone -m 0600 "$config_dir/server.key" /etc/catone/server.key
install -o root -g root -m 0755 "$binary" /usr/local/bin/catoned

cat >/etc/systemd/system/catone.service <<'EOF'
[Unit]
Description=CATONE Protocol server
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=catone
Group=catone
ExecStart=/usr/local/bin/catoned --config /etc/catone/server.yaml
Restart=on-failure
RestartSec=3s
NoNewPrivileges=true
PrivateTmp=true
PrivateDevices=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
RestrictRealtime=true
LockPersonality=true
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
LimitNOFILE=16384
TasksMax=512

[Install]
WantedBy=multi-user.target
EOF
chmod 0644 /etc/systemd/system/catone.service
systemctl daemon-reload
if ! systemctl enable --now catone.service; then
  echo "service failed to start; inspect: journalctl -u catone.service" >&2
  exit 1
fi
printf 'CATONE server installed and started. Check: systemctl status catone.service\n'
printf 'Review your firewall and permit only the configured UDP listen port. The installer does not change firewall rules.\n'
