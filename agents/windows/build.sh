#!/bin/sh
# Builds the Windows app on any system with Go and Node:
#   build.sh <version> <file.exe> [debug]
# Debug builds keep a log for the web app and accept the extra PIN; never hand them out.
set -eu
version=$1 out=$(realpath -m "$2") kind=${3:-release}
echo "$version" | grep -Eqx 'd[0-9]{2}\.[0-9]{2}\.[0-9]{6}' || { echo "the version must look like d26.12.220900" >&2; exit 2; }
cd "$(dirname "$0")"
(cd ui && { [ -d node_modules ] || npm ci --silent; } && npm run --silent build)
number=$(echo "$version" | sed -E 's/^d(..)\.(..)\.(..)(....)$/\1.\2.\3.\4/')
(cd winres && go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --out ../cmd/agent/rsrc --arch amd64 --file-version "$number" --product-version "$number")
at=github.com/Cerothen/themis/agents/windows/core
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath ${kind:+-tags "$kind"} \
	-ldflags "-s -w -H=windowsgui -X '$at.Marker=themis-agent-version:$version;' -X $at.MinServer=${MIN_SERVER:-}" -o "$out" ./cmd/agent
