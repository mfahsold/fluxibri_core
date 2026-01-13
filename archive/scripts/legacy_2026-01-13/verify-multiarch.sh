#!/usr/bin/env bash
set -euo pipefail

# verify-multiarch.sh IMAGE [platforms]
# Example: ./scripts/verify-multiarch.sh 10.43.173.243:5000/exo:v7 linux/amd64,linux/arm64

IMAGE=${1:-}
REQUIRED_PLATFORMS=${2:-"linux/amd64,linux/arm64"}

if [ -z "$IMAGE" ]; then
  echo "Usage: $0 IMAGE [platforms]"
  exit 2
fi

# Inspect manifest
if ! docker buildx imagetools inspect "$IMAGE" >/tmp/_imagetools.inspect 2>/dev/null; then
  echo "❌ Could not inspect image '$IMAGE' (imagetools failed)"
  exit 3
fi

AVAILABLE_PLATFORMS=$(grep -i "Platform:" /tmp/_imagetools.inspect \
  | awk -F"Platform:" '{print $2}' \
  | sed 's/^ *//' \
  | awk -F"/" '{print $1"/"$2}' \
  | sort -u \
  | tr '\n' ',' \
  | sed 's/,$//')

# Normalise
IFS=',' read -r -a req_arr <<< "${REQUIRED_PLATFORMS// /}"
IFS=',' read -r -a avail_arr <<< "${AVAILABLE_PLATFORMS// /}"

missing=()
for r in "${req_arr[@]}"; do
  found=0
  for a in "${avail_arr[@]}"; do
    if [ "$r" = "$a" ]; then
      found=1
      break
    fi
  done
  if [ $found -eq 0 ]; then
    missing+=("$r")
  fi
done

if [ ${#missing[@]} -eq 0 ]; then
  echo "✅ Multi-arch manifest OK for image: $IMAGE"
  echo "   Platforms: $AVAILABLE_PLATFORMS"
  exit 0
else
  echo "❌ Missing platforms in image manifest: ${missing[*]}"
  echo "   Available platforms: $AVAILABLE_PLATFORMS"
  exit 4
fi
