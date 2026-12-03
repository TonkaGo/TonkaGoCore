# syntax=docker/dockerfile:1.7

ARG RUST_VERSION=1

FROM rust:${RUST_VERSION}-bookworm AS builder
WORKDIR /build
COPY Cargo.toml Cargo.lock rust-toolchain.toml rustfmt.toml ./
COPY crates ./crates
COPY migrations ./migrations
RUN cargo build --release --locked --bin patina

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 patina \
    && useradd --system --uid 10001 --gid patina --home-dir /tmp --shell /usr/sbin/nologin patina \
    && install -d -o patina -g patina \
        /data /data/storage /data/templates /data/static /data/extensions /app

COPY --from=builder /build/target/release/patina /app/patina
COPY --chown=root:root templates /app/templates

ENV PATINA_BIND_ADDR=0.0.0.0:8080 \
    PATINA_DATA_DIR=/data \
    PATINA_BUILTIN_TEMPLATES_DIR=/app/templates \
    PATINA_COOKIE_SECURE=true \
    PATINA_LOG=info,patina=debug \
    HOME=/tmp

EXPOSE 8080
USER patina

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/patina"]
CMD ["serve"]
