#!/bin/bash
set -e

# Configuration
API_URL="http://localhost:18080/v1/chat/completions"
MODEL_ID="performance-v2"
IMAGE_URL="https://upload.wikimedia.org/wikipedia/commons/thumb/d/dd/Gfp-wisconsin-madison-the-nature-boardwalk.jpg/2560px-Gfp-wisconsin-madison-the-nature-boardwalk.jpg"
VIDEO_URL="https://upload.wikimedia.org/wikipedia/commons/transcoded/c/c0/Big_Buck_Bunny_4K.webm/Big_Buck_Bunny_4K.webm.360p.vp9.webm"

TEMP_DIR=$(mktemp -d)

echo "Created temp dir: $TEMP_DIR"

cleanup() {
  echo "Cleaning up..."
  rm -rf "$TEMP_DIR"
}
trap cleanup EXIT

# 1. Image Test
echo "----------------------------------------------------------------"
echo "TEST 1: Image Analysis (Qwen2-VL-2B via Endpoint)"
echo "Downloading image..."
curl -sL "$IMAGE_URL" -o "$TEMP_DIR/image.jpg"

if [ ! -f "$TEMP_DIR/image.jpg" ]; then
    echo "Error: Image download failed"
    exit 1
fi

# Encode to base64
IMAGE_B64=$(base64 -w 0 "$TEMP_DIR/image.jpg")

echo "Sending request to $API_URL..."
RESPONSE=$(curl -s "$API_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "'"$MODEL_ID"'",
    "messages": [
      {
        "role": "user",
        "content": [
          {"type": "text", "text": "Describe this image in one sentence."},
          {"type": "image_url", "image_url": {"url": "data:image/jpeg;base64,'"$IMAGE_B64"'"}}
        ]
      }
    ],
    "max_tokens": 100
  }')

echo "Response:"
echo "$RESPONSE" | jq . || echo "$RESPONSE"
echo ""

# 2. Video Test
echo "----------------------------------------------------------------"
echo "TEST 2: Video Analysis (Frame Extraction -> Multi-Image)"
echo "Downloading video to $TEMP_DIR/video.webm..."
# Download first 2MB to keep it fast/small if possible, else full.
# Use full download for safety.
curl -sL "$VIDEO_URL" -o "$TEMP_DIR/video.webm"

if [ ! -s "$TEMP_DIR/video.webm" ]; then
    echo "Error: Video download failed or empty"
    exit 1
fi
echo "Video size: $(du -h $TEMP_DIR/video.webm)"

echo "EXTRACTING FRAMES using ffmpeg..."
# Extract 3 frames
ffmpeg -i "$TEMP_DIR/video.webm" -ss 00:00:05 -vf "fps=1,scale=320:-1" -vframes 3 "$TEMP_DIR/frame_%03d.jpg" -y -loglevel error

if [ ! -f "$TEMP_DIR/frame_001.jpg" ]; then
  echo "Error: Frame extraction failed"
  ls -l "$TEMP_DIR"
  exit 1
fi

echo "Frames extracted:"
ls -l "$TEMP_DIR"/frame_*.jpg

# Construct the payload
CONTENT_ARRAY='[{"type": "text", "text": "Describe the movement in these video frames."}'
for img in "$TEMP_DIR"/frame_*.jpg; do
  B64=$(base64 -w 0 "$img")
  CONTENT_ARRAY+=', {"type": "image_url", "image_url": {"url": "data:image/jpeg;base64,'"$B64"'"}}'
done
CONTENT_ARRAY+=']'

echo "Sending multi-frame request..."
RESPONSE_VIDEO=$(curl -s "$API_URL" \
  -H "Content-Type: application/json" \
  -d "{
    \"model\": \"$MODEL_ID\",
    \"messages\": [
      {
        \"role\": \"user\",
        \"content\": $CONTENT_ARRAY
      }
    ],
    \"max_tokens\": 100
  }")

echo "Response:"
echo "$RESPONSE_VIDEO" | jq . || echo "$RESPONSE_VIDEO"
echo ""

echo "Test Complete."
