#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
bun run build 2>&1 | head -n 60
