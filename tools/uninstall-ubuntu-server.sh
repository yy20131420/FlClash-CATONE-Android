#!/usr/bin/env bash
set -euo pipefail

purge_config=false
if [[ $# -gt 1 ]]; then
  echo "Usage: sudo $0 [--purge-config]" >&2
  exit 2
fi
if [[ $# -eq 1 ]]; then
  [[ "$1" == "--purge-config" ]] || { echo "only supported option: --purge-config" >&2; exit 2; }
  purge_config=true
fi
if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  echo "run this uninstaller as root (for example, with sudo)" >&2
  exit 1
fi
command -v systemctl >/dev/null || { echo "systemctl is required" >&2; exit 1; }

if [[ -f /etc/systemd/system/catone.service ]]; then
  systemctl disable --now catone.service || true
  rm -f -- /etc/systemd/system/catone.service
  systemctl daemon-reload
  systemctl reset-failed catone.service >/dev/null 2>&1 || true
fi
rm -f -- /usr/local/bin/catoned
if [[ "$purge_config" == true ]]; then
  rm -rf -- /etc/catone
else
  echo "Configuration and credentials retained at /etc/catone. Use --purge-config to remove them."
fi
if getent passwd catone >/dev/null; then
  userdel catone || true
fi
if getent group catone >/dev/null; then
  groupdel catone || true
fi
printf 'CATONE service and binary removed.\n'
