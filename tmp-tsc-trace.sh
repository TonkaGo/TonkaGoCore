#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
echo "=== listFiles ==="
./node_modules/.bin/tsc --noEmit --listFilesOnly 2>/dev/null | grep -E "PropertiesTable|PredefinedPropertiesTab" || true
echo "=== grep Promise ==="
grep -n "Promise" src/studio/features/elements/PropertiesTable.tsx src/studio/features/administration/PredefinedPropertiesTab.tsx || true
echo "=== tsconfig ==="
cat tsconfig.json
echo "=== direct tsc ==="
./node_modules/.bin/tsc --noEmit; echo "TSC_RC=$?"
