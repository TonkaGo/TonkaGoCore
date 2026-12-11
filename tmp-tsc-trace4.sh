#!/usr/bin/env bash
set -u
export PATH="$HOME/.local/bin:$HOME/.bun/bin:$PATH"
cd /var/www/tonkago/studio || exit 1
echo "=== lines 138-142 with cat -A head ==="
sed -n '138,142p' src/studio/features/administration/PredefinedPropertiesTab.tsx | cat -A | head -10
echo "=== line 140 exact ==="
awk 'NR==140' src/studio/features/administration/PredefinedPropertiesTab.tsx
echo "=== all PropertiesTable imports ==="
grep -rn "PropertiesTable" src --include="*.tsx" --include="*.ts" | head -20
echo "=== tsbuildinfo ==="
find . -maxdepth 3 -name "*.tsbuildinfo" | head
ls -la *.tsbuildinfo 2>/dev/null || true
