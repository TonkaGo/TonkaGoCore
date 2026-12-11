#!/usr/bin/env bash
set -eu
cp "/mnt/c/Users/manue/.copilot/session-state/e693964e-189c-48fb-a2f7-7a074a05c0e2/files/msg-studio-props.txt" /tmp/msg-studio-props.txt
cp "/mnt/c/Users/manue/.copilot/session-state/e693964e-189c-48fb-a2f7-7a074a05c0e2/files/msg-core-props.txt" /tmp/msg-core-props.txt
echo "=== STUDIO ==="
cd /var/www/tonkago/studio
git add -A
git commit -F /tmp/msg-studio-props.txt
git push
git log --oneline -2
echo "=== CORE ==="
cd /var/www/tonkago
git add -A
git commit -F /tmp/msg-core-props.txt
git push
git log --oneline -3
git status --short
cd studio && git status --short
echo "=== probes ==="
curl -s -o /dev/null -w 'health:%{http_code}\n' http://127.0.0.1:8080/healthz
curl -s http://127.0.0.1:8080/admin | grep -o 'index-[A-Za-z0-9_-]*\.js' | head -1
rm -f /var/www/tonkago/tmp-props-ship.sh
ls /var/www/tonkago/tmp-*.sh 2>/dev/null || echo "no tmp scripts left"
