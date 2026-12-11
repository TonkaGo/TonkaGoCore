#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
echo "=== typecheck ==="
bun run typecheck
echo "TC_RC=$?"
echo "=== tests ==="
bun test 2>&1 | tail -5
echo "=== build ==="
bun run build 2>&1 | tail -10
ls -la dist/assets/ | grep -E 'index-.*\.(js|css)'
echo "=== served bundle ==="
curl -s http://127.0.0.1:8080/admin | grep -o 'index-[A-Za-z0-9_-]*\.js' | head -1
curl -s -o /dev/null -w 'health:%{http_code}\n' http://127.0.0.1:8080/healthz
for pat in properties-table studio-toast-host document-versions-split extras-inherit-toggle predefined-badge; do
  if grep -l "$pat" dist/assets/*.css >/dev/null 2>&1; then echo "css $pat: yes"; else echo "css $pat: NO"; fi
done
for pat in properties-table inline_hint; do
  if grep -l "$pat" dist/assets/*.js >/dev/null 2>&1; then echo "js $pat: yes"; else echo "js $pat: NO"; fi
done
