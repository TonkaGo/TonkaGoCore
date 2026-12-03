#!/usr/bin/env bash
# Run the Go test suite against a throwaway PostgreSQL container
# (scripts/test-db.sh). DB tests skip without TEST_DATABASE_URL.
set -euo pipefail
cd "$(dirname "$0")/.."

PG=patina-test-pg
PG_PORT=5433

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" \
  -e POSTGRES_USER=patina \
  -e POSTGRES_PASSWORD=patina \
  -e POSTGRES_DB=patina \
  -p "$PG_PORT:5432" \
  postgres:16-bookworm >/dev/null

for _ in $(seq 1 60); do
  if docker exec "$PG" pg_isready -U patina -d patina >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "$PG" pg_isready -U patina -d patina >/dev/null

export TEST_DATABASE_URL="postgres://patina:patina@localhost:$PG_PORT/patina?sslmode=disable"
./scripts/test.sh
