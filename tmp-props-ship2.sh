#!/usr/bin/env bash
set -eu
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$HOME/.local/go/bin:$HOME/go/bin:$PATH"
echo "=== rebuild final (catalog + bundle) ==="
cd /var/www/tonkago/studio
bun run build 2>&1 | tail -6
curl -s http://127.0.0.1:8080/admin | grep -o 'index-[A-Za-z0-9_-]*\.js' | head -1
curl -s -o /dev/null -w 'health:%{http_code}\n' http://127.0.0.1:8080/healthz
echo "=== STUDIO commit ==="
printf 'Unify properties tables and group SCSS by area\n\nCo-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>\n' > /tmp/msg-studio-unified.txt
git status --short
git add -A
git commit -F /tmp/msg-studio-unified.txt
git push
git log --oneline -3
echo "=== CORE commit ==="
cd /var/www/tonkago
printf 'Document unified properties UI and grouped styles\n\nCo-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>\n' > /tmp/msg-core-unified.txt
git status --short
git add -A
git commit -F /tmp/msg-core-unified.txt
git push
git log --oneline -3
git status --short
cd studio && git status --short
rm -f /var/www/tonkago/tmp-unified2.sh /var/www/tonkago/tmp-sass-err.sh /var/www/tonkago/tmp-tsc-trace.sh /var/www/tonkago/tmp-tsc-trace2.sh /var/www/tonkago/tmp-tsc-trace3.sh /var/www/tonkago/tmp-tsc-trace4.sh /var/www/tonkago/tmp-props-ship2.sh
ls /var/www/tonkago/tmp-*.sh /var/www/tonkago/tmp-*.py 2>/dev/null || echo "no tmp files left"
