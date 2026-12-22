#!/usr/bin/env bash
# One-shot project rename: tonkago -> tonkago (module, env vars, branding).
set -euo pipefail
cd /var/www/tonkago

# Collect the candidate file list once (text files only, skip build dirs).
files=$(grep -rIl -e tonkago -e TonkaGo -e TONKAGO . 2>/dev/null \
  | grep -v node_modules | grep -v "\.git/" | grep -v "/dist/" || true)

echo "files: $(echo "$files" | wc -l)"

for f in $files; do
  sed -i \
    -e 's#github\.com/tonkago-cms/tonkago#github.com/TonkaGo/TonkaGoCore#g' \
    -e 's/TONKAGO_/TONKAGO_/g' \
    -e 's/tonkago\.toml/tonkago.toml/g' \
    -e 's/TonkaGo-Studio/TonkaGo-Studio/g' \
    -e 's/TonkaGo/TonkaGo/g' \
    -e 's/tonkago/tonkago/g' \
    "$f"
done

# Leftover standalone uppercase pattern (rare), e.g. TONKAGO without underscore.
for f in $files; do
  sed -i 's/TONKAGO/TONKAGO/g' "$f"
done

# Verify nothing is left (excluding vendored/binary noise).
rest=$(grep -rIl -e tonkago -e TonkaGo -e TONKAGO . 2>/dev/null \
  | grep -v node_modules | grep -v "\.git/" | grep -v "/dist/" || true)
if [ -n "$rest" ]; then
  echo "REMAINING FILES:"
  echo "$rest"
else
  echo "ALL_CLEAR"
fi
