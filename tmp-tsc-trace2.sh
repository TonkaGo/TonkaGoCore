#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
echo "=== which node/bun ==="
which node || true
which bun || true
bun --version || true
ls node_modules/.bin/tsc
head -3 node_modules/.bin/tsc
echo "=== bun tsc ==="
bunx tsc --noEmit; echo "BUNX_TSC_RC=$?"
echo "=== bun run typecheck verbose ==="
bun run typecheck; echo "SCRIPT_RC=$?"
