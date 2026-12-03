# syntax=docker/dockerfile:1.7

FROM oven/bun:1 AS frontend
WORKDIR /app/frontend
COPY frontend/package.json frontend/bun.lock ./
COPY openapi /app/openapi
RUN bun install --frozen-lockfile
COPY frontend/ ./
RUN bun run codegen && bun run build

FROM golang:1.27-bookworm AS builder
WORKDIR /build
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY embed.go ./
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY templates ./templates
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/patina ./cmd/patina

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 patina \
    && useradd --system --uid 10001 --gid patina --home-dir /tmp --shell /usr/sbin/nologin patina \
    && install -d -o patina -g patina \
        /data /data/storage /data/templates /data/static /data/extensions /app

COPY --from=builder /out/patina /app/patina
COPY --from=frontend /app/frontend/dist /app/admin-dist

# Built-in templates are embedded in the binary; /data/templates holds the
# user overrides (ARCHITECTURE_GO.md §15.1).
ENV PATINA_BIND_ADDR=0.0.0.0:8080 \
    PATINA_DATA_DIR=/data \
    PATINA_COOKIE_SECURE=true \
    PATINA_LOG=info,patina=debug \
    HOME=/tmp

EXPOSE 8080
USER patina

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/patina"]
CMD ["serve"]
