#!/bin/bash
# scripts/test_vl_performance.sh
# Tests the Performance Tier (Qwen2-VL) for Vision Capabilities

# Endpoint (Assuming port-forward or direct access)
API_URL="${1:-http://localhost:8085}"
IMAGE_URL="https://upload.wikimedia.org/wikipedia/commons/thumb/d/dd/Gfp-wisconsin-madison-the-nature-boardwalk.jpg/2560px-Gfp-wisconsin-madison-the-nature-boardwalk.jpg"

echo "=== Fluxibri Performance Tier VL Test ==="
echo "Target: $API_URL"

# 1. Health Check
echo ""
echo "[1/3] Checking Health..."
HTTP_CODE=$(curl -o /dev/null -s -w "%{http_code}" "$API_URL/health")
if [ "$HTTP_CODE" -ne 200 ]; then
    echo "ERROR: Health check failed (HTTP $HTTP_CODE). Is the service running/forwarded?"
    exit 1
else
    echo "OK (HTTP 200)"
fi

# 2. Get Model ID
echo ""
echo "[2/3] Resolving Model ID..."
MODEL_ID=$(curl -s "$API_URL/v1/models" | jq -r '.data[0].id')
if [ -z "$MODEL_ID" ] || [ "$MODEL_ID" == "null" ]; then
    echo "ERROR: Could not retrieve model ID."
    exit 1
fi
echo "Model ID: $MODEL_ID"

# 3. Vision Inference Test
echo ""
echo "[3/3] Testing Vision Inference (Image)..."
echo "Sending request with boardwalk image..."

RESPONSE=$(curl -s "$API_URL/v1/chat/completions" \
  -H "Content-Type: application/json" \
  -d "{
    \"model\": \"$MODEL_ID\",
    \"messages\": [
      {
        \"role\": \"user\",
        \"content\": [
          {\"type\": \"text\", \"text\": \"Describe this image in one sentence.\"},
          {\"type\": \"image_url\", \"image_url\": {\"url\": \"$IMAGE_URL\"}}
        ]
      }
    ]
  }")

# Check for errors in response
if echo "$RESPONSE" | grep -q "error"; then
    echo "FAILED: API returned an error:"
    echo "$RESPONSE" | jq .
    echo ""
    echo "NOTE: Vision features might be disabled on this node (Jetson) due to mmproj loading issues."
else
    CONTENT=$(echo "$RESPONSE" | jq -r '.choices[0].message.content')
    if [ "$CONTENT" == "null" ]; then
       echo "FAILED: No content returned. Raw response:"
       echo "$RESPONSE"
    else
       echo "SUCCESS!"
       echo "Response: $CONTENT"
    fi
fi
