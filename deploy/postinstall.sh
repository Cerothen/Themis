#!/bin/sh
# .deb post-install: system user, data dir, service.
set -e
if ! getent passwd themis >/dev/null; then
  adduser --system --group --home /var/lib/themis --no-create-home themis
fi
install -d -o themis -g themis -m 0750 /var/lib/themis
chown root:themis /etc/themis/themis.yaml 2>/dev/null || true
chmod 0640 /etc/themis/themis.yaml 2>/dev/null || true
if [ -d /run/systemd/system ]; then
  systemctl daemon-reload
  systemctl enable themis.service >/dev/null 2>&1 || true
  systemctl restart themis.service || true
fi
