#!/usr/bin/env bash
# Install or update the server on Debian/Ubuntu (via .deb) or any other Linux
# with systemd (binary install).
#
#   curl -fsSL https://raw.githubusercontent.com/Cerothen/themis/main/deploy/install.sh | sudo bash
#
# Options (environment): VERSION=s26.12.150130 to pin a release.
set -euo pipefail

REPO="Cerothen/themis"
VERSION="${VERSION:-}"

die() { echo "error: $*" >&2; exit 1; }
[ "$(id -u)" -eq 0 ] || die "run as root (sudo)"
command -v curl >/dev/null || die "curl is required"

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l|armhf) ARCH=armv7 ;;
  *) die "unsupported CPU: $(uname -m)" ;;
esac

if [ -z "$VERSION" ]; then
  # Server releases are tagged s<YY.MM.DDHHmm>; take the newest.
  VERSION=$(curl -fsSL "https://api.github.com/repos/$REPO/releases?per_page=30" \
    | grep -o '"tag_name": *"s[0-9.]*"' | head -n1 | sed 's/.*"\(s[0-9.]*\)"/\1/')
  [ -n "$VERSION" ] || die "could not find a server release"
fi
NUM="${VERSION#s}"
BASE="https://github.com/$REPO/releases/download/$VERSION"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
echo "Installing $VERSION for $ARCH"

if command -v dpkg >/dev/null && command -v apt-get >/dev/null; then
  DEBARCH=$ARCH; [ "$ARCH" = armv7 ] && DEBARCH=armhf
  curl -fsSL -o "$TMP/themis.deb" "$BASE/themis_${NUM}_linux_${DEBARCH}.deb"
  curl -fsSL -o "$TMP/checksums.txt" "$BASE/checksums.txt"
  (cd "$TMP" && grep " themis_${NUM}_linux_${DEBARCH}.deb\$" checksums.txt | sed "s| themis_.*| themis.deb|" | sha256sum -c -)
  apt-get install -y "$TMP/themis.deb"
else
  curl -fsSL -o "$TMP/themis.tar.gz" "$BASE/themis_${NUM}_linux_${ARCH}.tar.gz"
  curl -fsSL -o "$TMP/checksums.txt" "$BASE/checksums.txt"
  (cd "$TMP" && grep " themis_${NUM}_linux_${ARCH}.tar.gz\$" checksums.txt | sed "s| themis_.*| themis.tar.gz|" | sha256sum -c -)
  tar -xzf "$TMP/themis.tar.gz" -C "$TMP"
  install -m 0755 "$TMP/themis" /usr/bin/themis
  install -d /etc/themis
  [ -f /etc/themis/themis.yaml ] || install -m 0640 "$TMP/deploy/config/themis.yaml" /etc/themis/themis.yaml
  install -m 0644 "$TMP/deploy/systemd/themis.service" /etc/systemd/system/themis.service
  sh "$TMP/deploy/postinstall.sh" configure
fi

echo
echo "Installed $(/usr/bin/themis version)"
echo "Config: /etc/themis/themis.yaml   Data: /var/lib/themis"
echo "Open http://<this-host>:8080 to create the first admin account."
