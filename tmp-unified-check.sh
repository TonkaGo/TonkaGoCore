#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
bun run typecheck
echo "TC_RC=$?"
bun test 2>&1 | tail -5
bun run build 2>&1 | tail -8
ls dist/assets/ | grep -E 'index-.*\.(js|css)'
curl -s http://127.0.0.1:8080/admin | grep -o 'index-[A-Za-z0-9_-]*\.js' | head -1
curl -s -o /dev/null -w 'health:%{http_code}\n' http://127.0.0.1:8080/healthz
grep -l "properties-table" dist/assets/*.js >/dev/null && echo "table in bundle: yes" || echo "table in bundle: NO"
grep -l "properties-table" dist/assets/*.css >/dev/null && echo "table css: yes" || echo "table css: NO"
grep -l "inline_hint" dist/assets/*.js >/dev/null && echo "inline_hint key: yes" || echo "inline_hint key: NO"
