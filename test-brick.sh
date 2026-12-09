#!/bin/bash
set -e
cookies=$(mktemp)
trap "rm -f $cookies" EXIT

curl -s -c "$cookies" -b "$cookies" -X POST http://127.0.0.1:8080/admin/login \
  -d 'username=admin&password=adminpass' > /dev/null

echo "=== Document 22 (Editables Demo Page) in EDITMODE ==="
curl -s -b "$cookies" 'http://127.0.0.1:8080/admin-api/documents/22' | \
  python3 -c 'import sys, json; d=json.load(sys.stdin); print(d.get("preview", "NO_PREVIEW")[:4000])'

echo ""
echo "=== Checking for data-tonkago-editable in Brick ==="
curl -s -b "$cookies" 'http://127.0.0.1:8080/admin-api/documents/22' | \
  python3 -c 'import sys, json; d=json.load(sys.stdin); p=d.get("preview", ""); print("Found data-tonkago-editable: " + ("YES" if "data-tonkago-editable" in p else "NO")); print("Found data-tonkago-type=image: " + ("YES" if "data-tonkago-type=\"image\"" in p else "NO"))'
