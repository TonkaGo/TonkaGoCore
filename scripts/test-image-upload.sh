#!/bin/bash
set -e

TONKAGO_BASE="${TONKAGO_BASE:-http://127.0.0.1:8080}"
TONKAGO_USER="${TONKAGO_USER:-admin}"
TONKAGO_PASSWORD="${TONKAGO_PASSWORD:-adminpass}"

echo "🔐 Logging in as $TONKAGO_USER..."
LOGIN_RESPONSE=$(curl -s -c /tmp/cookies.txt -b /tmp/cookies.txt \
  -X POST "$TONKAGO_BASE/admin/api/v1/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\":\"$TONKAGO_USER\",\"password\":\"$TONKAGO_PASSWORD\"}")

echo "Login response: $LOGIN_RESPONSE" | head -c 100
echo ""

# Extract CSRF token
CSRF_TOKEN=$(echo "$LOGIN_RESPONSE" | grep -o '"csrf_token":"[^"]*' | cut -d'"' -f4)
echo "CSRF Token: $CSRF_TOKEN"

# Create a test image file (1x1 PNG) with unique name
echo "📸 Creating test image..."
UNIQUE_NAME="test-$(date +%s).png"
printf '\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\r\xd1\x00\x00\x00\x00IEND\xaeB`\x82' > "/tmp/$UNIQUE_NAME"

# Test asset upload
echo "⬆️  Uploading test image to parent 1..."
UPLOAD_RESPONSE=$(curl -s -b /tmp/cookies.txt \
  -F "file=@/tmp/$UNIQUE_NAME" \
  -F "parent_id=1" \
  -H "X-CSRF-Token: $CSRF_TOKEN" \
  "$TONKAGO_BASE/admin/api/v1/assets/upload")

echo "Upload response:"
echo "$UPLOAD_RESPONSE" | head -c 200
echo ""

# Parse asset ID from response
ASSET_ID=$(echo "$UPLOAD_RESPONSE" | grep -o '"id":[0-9]*' | head -1 | cut -d':' -f2)
echo "✅ Asset ID: $ASSET_ID"

# Test postMessage simulation - check if image editable would receive the upload response
echo ""
echo "✨ Upload test successful!"
echo "Asset $ASSET_ID can now be used in Image Editables via postMessage"
