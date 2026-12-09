#!/usr/bin/env bash
# Run the Go test suite against a throwaway PostgreSQL container
# (scripts/test-db.sh). DB tests skip without TEST_DATABASE_URL.
set -euo pipefail
cd "$(dirname "$0")/.."

PG=tonkago-test-pg
PG_PORT=5433

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" \
  -e POSTGRES_USER=tonkago \
  -e POSTGRES_PASSWORD=tonkago \
  -e POSTGRES_DB=tonkago \
  -p "$PG_PORT:5432" \
  postgres:16-bookworm -c max_connections=300 >/dev/null

for _ in $(seq 1 60); do
  if docker exec "$PG" pg_isready -U tonkago -d tonkago >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "$PG" pg_isready -U tonkago -d tonkago >/dev/null

export TEST_DATABASE_URL="postgres://tonkago:tonkago@localhost:$PG_PORT/tonkago?sslmode=disable"
./scripts/test.sh
