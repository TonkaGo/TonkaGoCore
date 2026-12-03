#!/usr/bin/env bash
# Run fmt, clippy and tests inside the official Rust image.
# Used because the host WSL image has no C linker (see AGENTS.md).
# A throwaway PostgreSQL container backs the #[sqlx::test] repository tests.
set -euo pipefail
cd "$(dirname "$0")/.."

NETWORK=patina-test-net
PG=patina-test-pg

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker network create "$NETWORK" >/dev/null 2>&1 || true
docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" --network "$NETWORK" \
  -e POSTGRES_USER=patina \
  -e POSTGRES_PASSWORD=patina \
  -e POSTGRES_DB=patina \
  postgres:16-bookworm >/dev/null

ready=0
for _ in $(seq 1 60); do
  if docker exec "$PG" pg_isready -U patina -d patina >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [ "$ready" -ne 1 ]; then
  echo "PostgreSQL test container did not become ready" >&2
  exit 1
fi

docker run --rm --network "$NETWORK" \
  -v "$PWD":/work \
  -w /work \
  -v patina-cargo-registry:/usr/local/cargo/registry \
  -v patina-rustup:/usr/local/rustup \
  -v patina-target:/target \
  -e CARGO_TARGET_DIR=/target \
  -e DATABASE_URL="postgres://patina:patina@$PG:5432/patina" \
  rust:1-bookworm \
  sh -c 'set -e; cargo fmt --check; cargo clippy --all-targets -- -D warnings; cargo test'
