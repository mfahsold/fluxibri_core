#!/usr/bin/env bash
set -e
if [ $# -lt 2 ]; then
  echo "Usage: $0 URL START_LINE [END_LINE]" >&2
  exit 1
fi
URL=$1
START=$2
END=${3:-$2}
HASH=$(printf '%s:%s-%s' "$URL" "$START" "$END" | sha1sum | cut -c1-6)
# fetch snippet from r.jina.ai
curl -Ls "https://r.jina.ai/$URL" | sed -n "${START},${END}p"
echo "«${HASH}†L${START}-L${END}»"
