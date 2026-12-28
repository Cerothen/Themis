# Multi-stage build: web UI and games, then a static Go binary, then a minimal runtime.
# Both build stages run on the building machine and Go compiles for the target, without emulation.
# Build from the repository root:  docker build -f deploy/docker/Dockerfile .
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
COPY server/openapi/ /src/server/openapi/
COPY docs/ /src/docs/
COPY shared/ /src/shared/
RUN mkdir -p /src/server/internal/webui/dist && npm run build

FROM --platform=$BUILDPLATFORM node:22-alpine AS games
WORKDIR /src/games
COPY games/package.json games/package-lock.json ./
RUN npm ci
COPY games/ ./
COPY shared/games/ /src/shared/games/
RUN mkdir -p /src/server/internal/games/builtin && npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS server
ARG VERSION=s0.0.0-dev
ARG COMMIT=unknown
WORKDIR /src/server
COPY shared/screentime/ /src/shared/screentime/
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/internal/webui/dist/ ./internal/webui/dist/
COPY --from=games /src/server/internal/games/builtin/ ./internal/games/builtin/
ARG TARGETOS TARGETARCH TARGETVARIANT
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} go build -trimpath \
    -ldflags "-s -w -X github.com/Cerothen/themis/server/internal/version.Version=${VERSION} -X github.com/Cerothen/themis/server/internal/version.Commit=${COMMIT} -X github.com/Cerothen/themis/server/internal/version.BuiltAt=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -o /out/themis ./cmd/themis

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/themis /usr/local/bin/themis
ENV THEMIS_DATA_DIR=/data \
    THEMIS_LISTEN_ADDRESS=:8080
VOLUME ["/data"]
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/themis"]
CMD ["serve"]
