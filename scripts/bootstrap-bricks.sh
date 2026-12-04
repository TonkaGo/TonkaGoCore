#!/usr/bin/env bash
# Clone the TonkaGoBricks repository into ./bricks (the dev stack's
# brick folder) when it is missing; the customer owns this folder and
# can change it freely.
set -euo pipefail
cd "$(dirname "$0")/.."

BRICKS_DIR="${1:-bricks}"
if [ -d "$BRICKS_DIR/headline" ]; then
  echo "bricks already present in $BRICKS_DIR"
  exit 0
fi
if [ -n "$(ls -A "$BRICKS_DIR" 2>/dev/null)" ]; then
  echo "brick dir $BRICKS_DIR is not empty — leaving it alone" >&2
  exit 0
fi
git clone https://github.com/TonkaGo/TonkaGoBricks.git "$BRICKS_DIR"
ls "$BRICKS_DIR"
