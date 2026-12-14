#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

ENV_FILE="${TONKAGO_ENV_FILE:-}"
if [[ -z "$ENV_FILE" ]]; then
  if [[ -f .env.local ]]; then
    ENV_FILE=.env.local
  else
    ENV_FILE=.env
  fi
fi

if [[ ! -f "$ENV_FILE" ]]; then
  printf 'Environment file not found: %s\n' "$ENV_FILE" >&2
  printf 'Create .env.local from .env.example, then set a session secret.\n' >&2
  exit 1
fi

if [[ $# -eq 0 ]]; then
  # Default dev path: host-built skeleton binary + studio dist (the
  # docker-compose.local-build.yml override). A bare `docker compose up`
  # would recreate the container from the stale tonkago:test image
  # (bundles and squash migration missing) and crash-loop on the
  # out-of-order goose check. Rebuild the binary first if needed:
  #   (cd /var/www/skeleton && go build -o ../tonkago/bin/tonkago ./cmd/tonkago)
  #   (cd studio && bun run build)
  # --force-recreate for the app container: replacing the mounted
  # bin/tonkago file does not restart the already-running process,
  # so a plain `up -d` would keep serving the old binary.
  set -- -f docker-compose.yml -f docker-compose.local-build.yml up -d --force-recreate tonkago
fi

# Volumes in docker-compose.yml are external (protected against
# `docker compose down -v` since the 2026-12-14 data loss). Create
# them idempotently before `up`: `docker volume create` on an existing
# volume is a no-op and never deletes data.
for volume in tonkago_postgres-data tonkago_tonkago-data tonkago_redis-data tonkago_opensearch-data; do
  docker volume create "$volume" >/dev/null
done

exec docker compose --env-file "$ENV_FILE" "$@"
