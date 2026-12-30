# syntax=docker/dockerfile:1.7
# The stage "runtime" is published as ghcr.io/tonkago/core. Projects build on it:
# they replace /app/tonkago with their own program and add the Studio image,
# templates and bricks. The last stage also contains the Studio.

FROM --platform=$BUILDPLATFORM oven/bun:1 AS studio-build
WORKDIR /app/studio
ADD https://github.com/TonkaGo/TonkaGoStudio.git#fb905f3df19209efbcbb9d682357a647ccf03e57 ./
COPY openapi /app/openapi
RUN bun install --frozen-lockfile
RUN bun run codegen && bun run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS builder
ARG TARGETOS TARGETARCH
WORKDIR /build
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY *.go ./
COPY bundle/ ./bundle/
COPY cmd ./cmd
COPY i18n ./i18n
COPY site ./site
COPY internal ./internal
COPY migrations ./migrations
COPY migration ./migration
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/tonkago ./cmd/tonkago

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl webp libavif-bin imagemagick libimage-exiftool-perl librsvg2-bin ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 tonkago \
    && useradd --system --uid 10001 --gid tonkago --home-dir /tmp --shell /usr/sbin/nologin tonkago \
    && install -d -o tonkago -g tonkago \
        /data /data/storage /data/static /data/extensions /app

COPY --from=builder /out/tonkago /app/tonkago

# Set TONKAGO_THEMES_DIR to the project theme mounted at runtime.
ENV TONKAGO_BIND_ADDR=0.0.0.0:8080 \
    TONKAGO_DATA_DIR=/data \
    TONKAGO_ADMIN_DIST_DIR=/app/admin-dist \
    TONKAGO_COOKIE_SECURE=true \
    TONKAGO_LOG=info,tonkago=debug \
    HOME=/tmp

EXPOSE 8080
USER tonkago

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/tonkago"]
CMD ["serve"]

FROM runtime
COPY --from=studio-build /app/studio/dist /app/admin-dist
