#!/bin/sh
set -e
if [ -d /run/systemd/system ] && [ "$1" = "remove" ]; then
  systemctl disable --now themis-update.path >/dev/null 2>&1 || true
  systemctl stop themis.service || true
  systemctl disable themis.service >/dev/null 2>&1 || true
fi
