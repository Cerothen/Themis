# Build helpers. Versions follow docs/spec/versioning.md (UTC build time).
STAMP   := $(shell date -u +%y.%m.%d%H%M)
SERVER_VERSION ?= s$(STAMP)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -s -w \
	-X github.com/Cerothen/themis/server/internal/version.Version=$(SERVER_VERSION) \
	-X github.com/Cerothen/themis/server/internal/version.Commit=$(COMMIT) \
	-X github.com/Cerothen/themis/server/internal/version.BuiltAt=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)

.PHONY: all web games server openapi test generate test-agent test-agent-live test-browser test-emulator test-games windows-app test-windows test-ios test-security
all: web games server

web:
	cd web && npm ci && npm run build

# The built-in games, embedded in the server.
games:
	cd games && npm ci && npm run build

test-games:
	cd games && npm ci && npm run typecheck && npm run build && (npm test & t=$$!; npm run layout && wait $$t)

server:
	cd server && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../dist/themis ./cmd/themis

generate:
	cd server && go generate ./...

openapi:
	cd server && go run ./cmd/themis openapi > openapi/openapi.yaml
	cd web && npm run gen:api

test:
	cd shared/screentime && go vet ./... && go test ./...
	cd server && go vet ./... && go test ./...
	cd web && npm run typecheck && npm test

# Security only: attacks on a running server (docs/spec/security.md), races in the connections that
# stay open, and libraries with known holes. The race detector needs a C compiler.
VULNDB ?= https://vuln.go.dev
VULNCHECK := $(CURDIR)/dist/tools/govulncheck -db $(VULNDB)
test-security:
	GOBIN=$(CURDIR)/dist/tools go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
	cd server && go test ./internal/app ./internal/auth ./internal/ca ./internal/guard ./internal/seal
	cd server && CGO_ENABLED=1 go test -race ./internal/hub ./internal/terminal
	cd server && $(VULNCHECK) ./...
	cd agents/windows && $(VULNCHECK) ./... && GOOS=windows $(VULNCHECK) ./...
	for d in web games agents/windows/ui; do (cd $$d && npm audit --omit=dev) || exit 1; done

# The web app in a browser against a server with sample data. Run `make web server SERVER_VERSION=dev` first (a
# test expects a development build), and once
# `npx playwright install chromium` in web/ (or set CHROMIUM_PATH).
test-browser:
	cd web && npm run test:browser

# The debug app on a booted Android emulator (adb must see exactly one device) against a server
# with sample data. ONLY=calls,reboot runs single steps.
APK ?= agents/android/app/build/outputs/apk/debug/app-debug.apk
test-emulator:
	python3 agents/android/e2e/emulator.py --server dist/themis --apk $(APK) $(if $(ONLY),--only $(ONLY))

# The Android app: its rules, then its screens in a simulated Android.
test-agent:
	cd agents/android && ./gradlew :domain:test :app:testDebugUnitTest

# The Windows app, unsigned: the server signs it when it is uploaded. Debug builds: KIND=debug.
KIND ?= release
windows-app:
	agents/windows/build.sh d$(STAMP) dist/themis-windows-$(KIND).exe $(KIND)

# Its rules and pages, the agent against a server on a pretended computer (run `make server` first),
# and whether the Windows parts compile.
test-windows:
	cd agents/windows/ui && npm ci && npm run typecheck && npm run build
	cd agents/windows && gofmt -l . && THEMIS_SERVER=$(CURDIR)/dist/themis go test ./... && GOOS=windows go build -o /dev/null ./cmd/agent && go build -o build/preview ./cmd/preview
	cd agents/windows/ui && THEMIS_SERVER=$(CURDIR)/dist/themis npm test

# What runs without a Mac of the iPhone and iPad app: the agent inside it against a server (run
# `make server` first), and the rules that hold while the app is closed (needs Swift).
test-ios:
	cd agents/ios/bridge && gofmt -l . && go vet ./... && THEMIS_SERVER=$(CURDIR)/dist/themis go test ./...
	cd agents/ios && swift test

# The app's network code against a running server that holds demo data. Start one first:
#   dist/themis demo --data-dir DIR
#   THEMIS_LISTEN_ADDRESS=127.0.0.1:18990 dist/themis serve --data-dir DIR
TEST_SERVER ?= http://127.0.0.1:18990
test-agent-live:
	cd agents/android && THEMIS_TEST_SERVER=$(TEST_SERVER) ./gradlew :app:testDebugUnitTest --rerun
