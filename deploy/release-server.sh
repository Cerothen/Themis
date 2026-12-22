#!/usr/bin/env bash
# Builds server release artifacts into dist/release: archives for Linux
# and Windows, .deb packages, and checksums.txt.
#   VERSION=s26.12.150130 deploy/release-server.sh
# TARGETS="linux/amd64 windows/amd64" builds only those.
# Needs Go, Node (for the web UI and the games) and nfpm (go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest).
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION="${VERSION:-s$(date -u +%y.%m.%d%H%M)}"
NUM="${VERSION#s}"
COMMIT=$(git rev-parse --short HEAD)
OUT=dist/release
rm -rf "$OUT" && mkdir -p "$OUT"

(cd games && npm ci && npm run build)
(cd web && npm ci && npm run build)

LDFLAGS="-s -w -X github.com/Cerothen/themis/server/internal/version.Version=$VERSION -X github.com/Cerothen/themis/server/internal/version.Commit=$COMMIT -X github.com/Cerothen/themis/server/internal/version.BuiltAt=$(date -u +%Y-%m-%dT%H:%M:%SZ)"

targets="${TARGETS:-linux/amd64 linux/arm64 linux/arm/7 windows/amd64 windows/arm64}"
for t in $targets; do
  IFS=/ read -r os arch arm <<<"$t"
  label=$arch; [ -n "${arm:-}" ] && label="armv$arm"
  stage=$(mktemp -d)
  bin=themis; [ "$os" = windows ] && bin=themis.exe
  (cd server && CGO_ENABLED=0 GOOS=$os GOARCH=$arch GOARM=${arm:-} go build -trimpath -ldflags "$LDFLAGS" -o "$stage/$bin" ./cmd/themis)
  mkdir -p "$stage/deploy/config" "$stage/deploy/systemd"
  cp LICENSE README.md "$stage/"
  cp deploy/config/themis.yaml "$stage/deploy/config/"
  if [ "$os" = linux ]; then
    cp deploy/systemd/themis.service "$stage/deploy/systemd/"
    cp deploy/postinstall.sh "$stage/deploy/"
    tar -czf "$OUT/themis_${NUM}_${os}_${label}.tar.gz" -C "$stage" .
    debarch=$arch; [ "$label" = armv7 ] && debarch=armhf
    mkdir -p dist/deb && cp "$stage/themis" dist/deb/themis
    DEB_ARCH=$debarch DEB_VERSION=$NUM nfpm package -f deploy/nfpm.yaml -p deb \
      -t "$OUT/themis_${NUM}_linux_${debarch}.deb"
  else
    (cd "$stage" && zip -qr "$OLDPWD/$OUT/themis_${NUM}_${os}_${label}.zip" .)
  fi
  rm -rf "$stage"
done

(cd "$OUT" && sha256sum * > checksums.txt)
ls -l "$OUT"
