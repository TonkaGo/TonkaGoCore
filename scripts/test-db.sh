#!/usr/bin/env bash
# Use a private database for this run. Never remove a pre-existing container.
set -euo pipefail
cd "$(dirname "$0")/.."

export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 32)
PG=$(docker run --rm -d --tmpfs /var/lib/postgresql/data \
  -e POSTGRES_USER=tonkago -e POSTGRES_PASSWORD -e POSTGRES_DB=tonkago \
  -p 127.0.0.1::5432 postgres:16-bookworm -c max_connections=300)
trap 'docker stop "$PG" >/dev/null 2>&1 || true' EXIT
PG_PORT=$(docker port "$PG" 5432/tcp)
[[ $PG_PORT =~ ^127\.0\.0\.1:[0-9]+$ ]]
ready() {
  docker exec "$PG" pg_isready -h 127.0.0.1 -U tonkago -d tonkago >/dev/null 2>&1
}
for _ in {1..60}; do
  if ready; then break; fi
  sleep 1
done
ready
export TEST_DATABASE_URL="postgres://tonkago:$POSTGRES_PASSWORD@$PG_PORT/tonkago?sslmode=disable"
unset POSTGRES_PASSWORD
./scripts/test.sh
