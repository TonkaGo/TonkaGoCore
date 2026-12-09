#!/bin/bash
set -e
cd /var/www/tonkago
docker run --rm -v /var/www/tonkago/studio:/workspace -w /workspace node:20-slim bash -c 'npm install && npm run build'
echo "✓ Studio build complete"
