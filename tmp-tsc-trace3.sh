#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
echo "=== all PropertiesTable files ==="
find src -name "*PropertiesTable*" -o -name "*PredefinedPropertiesTab*" | sort
echo "=== duplicate search in node_modules/.bun cache ==="
ls -d node_modules/.bun 2>/dev/null || true
echo "=== grep onSaveDefinition everywhere in src ==="
grep -rn "onSaveDefinition" src | head -20
echo "=== tsc pretty ==="
bunx tsc --noEmit --pretty false 2>&1 | head -20
echo "=== touch check: stat mtimes ==="
ls -l --time-style=full-iso src/studio/features/elements/PropertiesTable.tsx src/studio/features/administration/PredefinedPropertiesTab.tsx
date
