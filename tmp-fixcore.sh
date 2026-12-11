#!/usr/bin/env bash
set -eu
cd /var/www/tonkago
git rm --cached tmp-commitall.sh || true
rm -f tmp-commitall.sh
printf 'Remove accidentally committed temp script\n\nCo-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>\n' > /tmp/msg-fix.txt
git add -A
git commit -F /tmp/msg-fix.txt || echo "nothing to commit"
git push
echo "== core status =="
git status --short
git log --oneline -4
ls tmp-*.sh 2>/dev/null || echo "no tmp scripts left"
echo "== probes =="
curl -s -o /dev/null -w 'health:%{http_code} ' http://127.0.0.1:8080/healthz
curl -s -o /dev/null -w 'ready:%{http_code} ' http://127.0.0.1:8080/readyz
curl -s http://127.0.0.1:8080/admin | grep -o 'index-[A-Za-z0-9_-]*\.js' | head -1
