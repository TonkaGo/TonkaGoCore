#!/usr/bin/env bash
set -eu
cp "/mnt/c/Users/manue/.copilot/session-state/e693964e-189c-48fb-a2f7-7a074a05c0e2/files/msg-studio-robust.txt" /tmp/msg-studio-robust.txt
cp "/mnt/c/Users/manue/.copilot/session-state/e693964e-189c-48fb-a2f7-7a074a05c0e2/files/msg-core-robust.txt" /tmp/msg-core-robust.txt

echo "=== STUDIO ==="
cd /var/www/tonkago/studio
git status --short
git add -A
git commit -F /tmp/msg-studio-robust.txt
git push
git log --oneline -2

echo "=== CORE ==="
cd /var/www/tonkago
git status --short
git add -A
git commit -F /tmp/msg-core-robust.txt
git push
git log --oneline -3

echo "=== SHOP ==="
cd /var/www/TonkaGoShop
git status --short
git diff --stat || true
printf 'Bump Go to 1.27.5\n\nCo-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>\n' > /tmp/msg-shop.txt
git add -A
git commit -F /tmp/msg-shop.txt
git push
git log --oneline -2

echo "=== NEWSLETTER ==="
cd /var/www/TonkaGoNewsletter
git status --short
git diff --stat || true
printf 'Bump Go to 1.27.5\n\nCo-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>\n' > /tmp/msg-nl.txt
git add -A
git commit -F /tmp/msg-nl.txt
git push
git log --oneline -2

echo "=== SKELETON ==="
cd /var/www/skeleton
git status --short
git diff --stat || true
printf 'Bump Go to 1.27.5\n\nCo-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>\n' > /tmp/msg-skel.txt
git add -A
git commit -F /tmp/msg-skel.txt
git push || git push -u origin HEAD
git branch --show-current
git log --oneline -3

rm -f /var/www/tonkago/tmp-commitall.sh
echo "ALL_PUSHED"
