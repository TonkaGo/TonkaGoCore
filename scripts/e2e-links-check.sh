#!/usr/bin/env bash
# E2E check of the link-document + navigation work against a live server.
set -euo pipefail

export PATH=/home/manuel/.local/go/bin:/home/manuel/go/bin:/usr/bin:/bin
cd /var/www/tonkago

export TONKAGO_DATABASE_URL="postgres://tonkago:tonkago@localhost:5434/tonkago?sslmode=disable"
export TONKAGO_DATA_DIR=/tmp/tonkago-e2e-data
export TONKAGO_SESSION_SECRET=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
export TONKAGO_BIND_ADDR=127.0.0.1:8130
export TONKAGO_LOG=warn

rm -rf /tmp/tonkago-e2e-data
docker rm -f tonkago-e2e-pg >/dev/null 2>&1 || true
docker run -d --name tonkago-e2e-pg \
  -e POSTGRES_USER=tonkago -e POSTGRES_PASSWORD=tonkago -e POSTGRES_DB=tonkago \
  -p 5434:5432 postgres:16-bookworm >/dev/null
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
  docker exec tonkago-e2e-pg pg_isready -U tonkago -d tonkago >/dev/null 2>&1 && break
  sleep 1
done
go build -o /tmp/tonkago-e2e ./cmd/tonkago
/tmp/tonkago-e2e migrate >/dev/null
TONKAGO_USER_PASSWORD=s3cret-password /tmp/tonkago-e2e user create admin admin@example.tld Admin --admin >/dev/null

/tmp/tonkago-e2e serve &
SERVER_PID=$!
trap 'kill $SERVER_PID 2>/dev/null || true' EXIT
sleep 2

BASE=http://127.0.0.1:8130/admin/api/v1

# Login → session cookie + CSRF token.
curl -s -c /tmp/tonkago-e2e-cookies -X POST "$BASE/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"s3cret-password"}' > /tmp/tonkago-e2e-login.json
CSRF=$(sed -n 's/.*"csrf_token":"\([^"]*\)".*/\1/p' /tmp/tonkago-e2e-login.json)
if [ -z "$CSRF" ]; then
  echo "E2E FAIL: no csrf token"; cat /tmp/tonkago-e2e-login.json; exit 1
fi
AUTH=(-b /tmp/tonkago-e2e-cookies -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json")

create() {
  curl -s "${AUTH[@]}" -X POST "$BASE/documents" -d "$1"
}

# Root page (Startseite), subpage below it, a folder with a page, an external link.
ROOT=$(create '{"site_id":1,"key":"start","type":"page","language":"de"}')
ROOT_ID=$(node -e "console.log(JSON.parse(process.argv[1]).id)" "$ROOT" 2>/dev/null \
  || echo "$ROOT" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
SUB=$(create "{\"site_id\":1,\"parent_id\":$ROOT_ID,\"key\":\"ueber-uns\",\"type\":\"page\",\"language\":\"de\"}")
SUB_ID=$(echo "$SUB" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
FOLDER=$(create "{\"site_id\":1,\"parent_id\":$ROOT_ID,\"key\":\"gruppe\",\"type\":\"folder\"}")
FOLDER_ID=$(echo "$FOLDER" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
FOLDERPAGE=$(create "{\"site_id\":1,\"parent_id\":$FOLDER_ID,\"key\":\"detail\",\"type\":\"page\",\"language\":\"de\"}")
FOLDERPAGE_ID=$(echo "$FOLDERPAGE" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
LINK=$(create "{\"site_id\":1,\"parent_id\":$ROOT_ID,\"key\":\"extern\",\"type\":\"link\"}")
LINK_ID=$(echo "$LINK" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
SUBLINK=$(create "{\"site_id\":1,\"parent_id\":$FOLDER_ID,\"key\":\"mail\",\"type\":\"link\"}")
SUBLINK_ID=$(echo "$SUBLINK" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)

echo "root=$ROOT_ID sub=$SUB_ID folder=$FOLDER_ID folderpage=$FOLDERPAGE_ID link=$LINK_ID sublink=$SUBLINK_ID"

settings() {
  curl -s "${AUTH[@]}" -X PUT "$BASE/documents/$1/settings" -d "$2"
}

# Site root (Startseite) + navigation labels.
curl -s "${AUTH[@]}" -X PUT "$BASE/sites/1" \
  -d "{\"root_document_id\":$ROOT_ID,\"domains\":[],\"error_document_id\":null}" >/dev/null

for id in $ROOT_ID $SUB_ID $FOLDER_ID $FOLDERPAGE_ID; do
  settings "$id" '{"template":"site/pages/default.html","language":"de","nav_name":"…","nav_hidden":false}' >/dev/null
done
settings "$LINK_ID" '{"template":"","language":"de","nav_name":"Extern","nav_hidden":false,"link_target":"https://example.org"}' >/dev/null
settings "$SUBLINK_ID" "{\"template\":\"\",\"language\":\"de\",\"nav_name\":\"Mail\",\"nav_hidden\":false,\"link_target\":\"mailto:hi@example.org\"}" >/dev/null

# Publish everything.
for id in $ROOT_ID $SUB_ID $FOLDER_ID $FOLDERPAGE_ID $LINK_ID $SUBLINK_ID; do
  curl -s "${AUTH[@]}" -X POST "$BASE/documents/$id/publish" -d '{"editables":[]}' >/dev/null
done

# Navigation on a subpage: nested children and resolved link targets.
NAV=$(curl -s "http://127.0.0.1:8130/start/ueber-uns")
echo "$NAV" | grep -q "site-nav-sub" || { echo "E2E FAIL: no subpage nesting in nav"; echo "$NAV"; exit 1; }
echo "$NAV" | grep -q 'href="https://example.org"' || { echo "E2E FAIL: external link not in nav"; exit 1; }
echo "$NAV" | grep -q 'href="mailto:hi@example.org"' || { echo "E2E FAIL: mailto link not in nav"; exit 1; }

# Public link document redirects to the resolved target.
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:8130/start/extern")
LOCATION=$(curl -s -o /dev/null -w "%{redirect_url}" "http://127.0.0.1:8130/start/extern")
[ "$STATUS" = "302" ] || { echo "E2E FAIL: link status $STATUS"; exit 1; }
[ "$LOCATION" = "https://example.org/" ] || [ "$LOCATION" = "https://example.org" ] || { echo "E2E FAIL: redirect to $LOCATION"; exit 1; }

# Renaming the target updates nothing in the link (reference is by ID)
# — the link document itself has no page body; verify the settings echo the IDs.

# Internal link over ID: create a target page, point the link at it and
# verify the redirect follows renames of the target.
ZIEL=$(create "{\"site_id\":1,\"parent_id\":$ROOT_ID,\"key\":\"ziel\",\"type\":\"page\",\"language\":\"de\"}")
ZIEL_ID=$(echo "$ZIEL" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
VERWEIS=$(create "{\"site_id\":1,\"parent_id\":$ROOT_ID,\"key\":\"verweis\",\"type\":\"link\"}")
VERWEIS_ID=$(echo "$VERWEIS" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
settings "$VERWEIS_ID" "{\"template\":\"\",\"language\":\"de\",\"nav_name\":\"Verweis\",\"nav_hidden\":true,\"link_document_id\":$ZIEL_ID,\"link_asset_id\":null,\"link_target\":\"\"}" >/dev/null
curl -s "${AUTH[@]}" -X POST "$BASE/documents/$ZIEL_ID/publish" -d '{"editables":[]}' >/dev/null
curl -s "${AUTH[@]}" -X POST "$BASE/documents/$VERWEIS_ID/publish" -d '{"editables":[]}' >/dev/null

LOCATION=$(curl -s -o /dev/null -w "%{redirect_url}" "http://127.0.0.1:8130/start/verweis")
[ "$LOCATION" = "http://127.0.0.1:8130/start/ziel" ] || [ "$LOCATION" = "/start/ziel" ] || { echo "E2E FAIL: internal link redirect to $LOCATION"; exit 1; }

curl -s "${AUTH[@]}" -X POST "$BASE/documents/$ZIEL_ID/rename" -d '{"key":"ziel-neu"}' >/dev/null
LOCATION=$(curl -s -o /dev/null -w "%{redirect_url}" "http://127.0.0.1:8130/start/verweis")
[ "$LOCATION" = "http://127.0.0.1:8130/start/ziel-neu" ] || [ "$LOCATION" = "/start/ziel-neu" ] || { echo "E2E FAIL: after rename redirect to $LOCATION"; exit 1; }

# Asset link: upload a file, link it by ID and verify the redirect to
# the public asset download.
echo "e2e asset" > /tmp/tonkago-e2e-asset.txt
ASSET=$(curl -s -b /tmp/tonkago-e2e-cookies -H "X-CSRF-Token: $CSRF" -F "file=@/tmp/tonkago-e2e-asset.txt" "$BASE/assets/upload")
ASSET_ID=$(echo "$ASSET" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
DATEILINK=$(create "{\"site_id\":1,\"parent_id\":$ROOT_ID,\"key\":\"datei\",\"type\":\"link\"}")
DATEILINK_ID=$(echo "$DATEILINK" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
settings "$DATEILINK_ID" "{\"template\":\"\",\"language\":\"de\",\"nav_name\":\"Datei\",\"nav_hidden\":true,\"link_asset_id\":$ASSET_ID,\"link_document_id\":null,\"link_target\":\"\"}" >/dev/null
curl -s "${AUTH[@]}" -X POST "$BASE/documents/$DATEILINK_ID/publish" -d '{"editables":[]}' >/dev/null

LOCATION=$(curl -s -o /dev/null -w "%{redirect_url}" "http://127.0.0.1:8130/start/datei")
[ "$LOCATION" = "http://127.0.0.1:8130/asset/$ASSET_ID" ] || [ "$LOCATION" = "/asset/$ASSET_ID" ] || { echo "E2E FAIL: asset link redirect to $LOCATION"; exit 1; }
CONTENT=$(curl -s "http://127.0.0.1:8130/asset/$ASSET_ID")
[ "$CONTENT" = "e2e asset" ] || { echo "E2E FAIL: asset download body = $CONTENT"; exit 1; }

# Deep nesting: six levels must all appear in the navigation (no depth
# cap) — childless pages carry no expand arrow in the studio (child_count).
PARENT=$ROOT_ID
CHAIN_IDS=""
for i in 1 2 3 4 5 6; do
  NODE=$(create "{\"site_id\":1,\"parent_id\":$PARENT,\"key\":\"ebene$i\",\"type\":\"page\",\"language\":\"de\"}")
  NODE_ID=$(echo "$NODE" | tr ',' '\n' | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)
  CHAIN_IDS="$CHAIN_IDS $NODE_ID"
  PARENT=$NODE_ID
done
for id in $CHAIN_IDS; do
  curl -s "${AUTH[@]}" -X POST "$BASE/documents/$id/publish" -d '{"editables":[]}' >/dev/null
done
NAV=$(curl -s "http://127.0.0.1:8130/start/ebene1")
echo "$NAV" | grep -q 'href="/start/ebene1/ebene2/ebene3/ebene4/ebene5/ebene6"' \
  || { echo "E2E FAIL: sixth level missing from navigation"; exit 1; }

# child_count comes with the tree lists (arrow only with children).
CHILDLESS=$(curl -s "${AUTH[@]}" "$BASE/documents?parent_id=$ROOT_ID")
echo "$CHILDLESS" | grep -q '"child_count"' || { echo "E2E FAIL: child_count missing from tree lists"; exit 1; }

# Studio grids: object grid (unpublished included, search, order) and
# asset grid (search, type filter, pagination).
GRID=$(curl -s "${AUTH[@]}" "$BASE/objects/grid?q=Alpha&order=key%20asc")
echo "$GRID" | grep -q '"items"' || { echo "E2E FAIL: object grid response invalid: $GRID"; exit 1; }
AGRID=$(curl -s "${AUTH[@]}" "$BASE/assets/grid?type=image&per_page=5")
echo "$AGRID" | grep -q '"pages"' || { echo "E2E FAIL: asset grid response invalid: $AGRID"; exit 1; }
SITES=$(curl -s "${AUTH[@]}" "$BASE/documents/sites")
echo "$SITES" | grep -q 'root_document_id' || { echo "E2E FAIL: sites missing root_document_id: $SITES"; exit 1; }

echo "E2E OK: navigation nesting, external + mailto links, redirects (external + internal over ID, follows rename, asset download), deep nesting, child_count, grids, sites root_document_id"
