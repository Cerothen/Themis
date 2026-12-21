# Build helpers. Versions follow docs/spec/versioning.md (UTC build time).
STAMP   := $(shell date -u +%y.%m.%d%H%M)
SERVER_VERSION ?= s$(STAMP)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -s -w \
	-X github.com/Cerothen/themis/server/internal/version.Version=$(SERVER_VERSION) \
	-X github.com/Cerothen/themis/server/internal/version.Commit=$(COMMIT) \
	-X github.com/Cerothen/themis/server/internal/version.BuiltAt=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)

.PHONY: all web server openapi test generate test-agent test-agent-live
all: web server

web:
	cd web && npm ci && npm run build

server:
	cd server && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../dist/themis ./cmd/themis

generate:
	cd server && go generate ./...

openapi:
	cd server && go run ./cmd/themis openapi > openapi/openapi.yaml
	cd web && npm run gen:api

test:
	cd server && go vet ./... && go test ./...
	cd web && npm run typecheck && npm test

# The Android app: its rules, then its screens in a simulated Android.
test-agent:
	cd agents/android && ./gradlew :domain:test :app:testDebugUnitTest

# The app's network code against a running server that holds demo data. Start one first:
#   dist/themis demo --data-dir DIR
#   THEMIS_LISTEN_ADDRESS=127.0.0.1:18990 dist/themis serve --data-dir DIR
TEST_SERVER ?= http://127.0.0.1:18990
test-agent-live:
	cd agents/android && THEMIS_TEST_SERVER=$(TEST_SERVER) ./gradlew :app:testDebugUnitTest --rerun
