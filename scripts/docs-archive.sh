#!/usr/bin/env bash
set -euo pipefail

# Small helper to archive a doc (move -> docs/7_archive, add front matter)
# Usage: scripts/docs-archive.sh path/to/doc.md

SRC=${1:?path to doc}
if [ ! -f "$SRC" ]; then
  echo "File not found: $SRC" >&2
  exit 2
fi
BASE=$(basename "$SRC")
DEST_DIR=docs/7_archive/auto_archive_$(date +%Y-%m-%d)
mkdir -p "$DEST_DIR"
DEST="$DEST_DIR/${BASE%.*}_archived_$(date +%Y_%m_%d).md"

echo "Archiving $SRC -> $DEST"
# Create archived copy with front matter and original content as blockquote
cat > "$DEST" <<EOF
---
title: "${BASE%.*} (archived $(date +%Y-%m-%d))"
summary: "Archived copy of $SRC"
updated: $(date +%Y-%m-%d)
archived: true
---

> Original file archived from: $SRC

$(sed 's/^/> /' "$SRC")
EOF

# Replace original with a redirect stub
cat > "$SRC" <<EOF
---
title: "${BASE%.*} (moved)"
summary: "This page was archived and moved to $DEST"
updated: $(date +%Y-%m-%d)
---

This document has been archived and moved to 
`$DEST`.
EOF

echo "Done. Created $DEST and replaced $SRC with redirect stub."
