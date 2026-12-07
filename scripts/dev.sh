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
  set -- up -d --build
fi

exec docker compose --env-file "$ENV_FILE" "$@"
