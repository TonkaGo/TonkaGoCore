#!/usr/bin/env bash
# E2E smoke test of the studio API against a running server: login,
# role round-trip, permission catalog, quick search, document versions.
# Usage: TONKAGO_BASE=http://127.0.0.1:8080 bash scripts/e2e-studio-check.sh
set -euo pipefail

BASE="${TONKAGO_BASE:-http://127.0.0.1:8080}"
API="$BASE/admin/api/v1"
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

fail() { echo "FAIL: $1" >&2; exit 1; }

USER="${TONKAGO_USER:-admin}"
PASS="${TONKAGO_PASSWORD:?TONKAGO_PASSWORD fehlt}"

code=$(curl -s -o /dev/null -w "%{http_code}" -c "$JAR" -X POST "$API/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\":\"$USER\",\"password\":\"$PASS\"}")
[ "$code" = "200" ] || fail "login = $code"
echo "ok: login"

CSRF=$(curl -s -b "$JAR" "$API/auth/me" | grep -o '"csrf_token":"[^"]*"' | cut -d'"' -f4)
[ -n "$CSRF" ] || fail "no csrf token"

# Permission catalog (admin-only).
code=$(curl -s -o /dev/null -w "%{http_code}" -b "$JAR" "$API/permissions")
[ "$code" = "200" ] || fail "permissions = $code"
echo "ok: permission catalog"

# Role round-trip.
ROLE=$(curl -s -b "$JAR" -X POST "$API/roles" -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" \
  -d '{"name":"E2E-Editor","description":"Smoke","permissions":["assets.upload"],"workspaces":[{"element_type":"document","path_prefix":"/e2e","can_list":true,"can_view":true}]}')
ROLE_ID=$(echo "$ROLE" | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
[ -n "${ROLE_ID:-}" ] || fail "role create: $ROLE"
code=$(curl -s -o /dev/null -w "%{http_code}" -b "$JAR" -X DELETE "$API/roles/$ROLE_ID" -H "X-CSRF-Token: $CSRF")
[ "$code" = "200" ] || fail "role delete = $code"
echo "ok: role round-trip"

# Invalid workspace path is rejected.
code=$(curl -s -o /dev/null -w "%{http_code}" -b "$JAR" -X POST "$API/roles" -H "X-CSRF-Token: $CSRF" \
  -H "Content-Type: application/json" \
  -d '{"name":"E2E-Bad","permissions":[],"workspaces":[{"element_type":"document","path_prefix":"e2e"}]}')
[ "$code" = "400" ] || fail "bad workspace path = $code"
echo "ok: workspace validation"

# Quick search.
code=$(curl -s -o /dev/null -w "%{http_code}" -b "$JAR" "$API/search/quick?q=home")
[ "$code" = "200" ] || fail "quick search = $code"
echo "ok: quick search"

# Document create + save + versions + restore.
DOC=$(curl -s -b "$JAR" -X POST "$API/documents" -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" \
  -d '{"site_id":1,"key":"e2e-versions","type":"page"}')
DOC_ID=$(echo "$DOC" | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
[ -n "${DOC_ID:-}" ] || fail "document create: $DOC"
curl -s -b "$JAR" -X POST "$API/documents/$DOC_ID/save" -H "X-CSRF-Token: $CSRF" \
  -H "Content-Type: application/json" \
  -d '{"editables":[{"name":"headline","type":"input","data":{"text":"Eins"}}]}' > /dev/null
code=$(curl -s -o /dev/null -w "%{http_code}" -b "$JAR" "$API/documents/$DOC_ID/versions")
[ "$code" = "200" ] || fail "document versions = $code"
code=$(curl -s -o /dev/null -w "%{http_code}" -b "$JAR" -X POST "$API/documents/$DOC_ID/restore" \
  -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" -d '{"version":1}')
[ "$code" = "200" ] || fail "document restore = $code"
curl -s -b "$JAR" -X DELETE "$API/documents/$DOC_ID?force=true" -H "X-CSRF-Token: $CSRF" > /dev/null
echo "ok: document versions + restore"

echo "E2E studio check passed."
