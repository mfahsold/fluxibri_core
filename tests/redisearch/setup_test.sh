#!/usr/bin/env bash
# Test helper for setup_redisearch.sh
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMPDIR=$(mktemp -d)
trap 'rm -rf "$TMPDIR"' EXIT

mkdir -p "$TMPDIR/bin"

# Fake redisearch module to copy
mkdir -p "$TMPDIR/mockpkg"
printf 'dummy' > "$TMPDIR/mockpkg/redisearch.so"
touch "$TMPDIR/mockpkg/mock.deb"

# Mock sudo to avoid secure_path issues
cat > "$TMPDIR/bin/sudo" <<'EOS'
#!/usr/bin/env bash
if [[ $1 == "-n" ]]; then
  shift
fi
if [[ $1 == "-v" ]]; then
  exit 0
fi
exec "$@"
EOS
chmod +x "$TMPDIR/bin/sudo"

# Mock apt-get
cat > "$TMPDIR/bin/apt-get" <<'EOS'
#!/usr/bin/env bash
if [[ $1 == "download" ]]; then
  cp "$MOCK_DEB" "$(pwd)/redis-redisearch_1.deb"
  exit 0
fi
exit 0
EOS
chmod +x "$TMPDIR/bin/apt-get"

# Mock dpkg-deb
cat > "$TMPDIR/bin/dpkg-deb" <<'EOS'
#!/usr/bin/env bash
if [[ $1 == "-x" ]]; then
  deb="$2"
  dest="$3"
  mkdir -p "$dest"
  cp "$MOCK_SO" "$dest/redisearch.so"
  mkdir -p "$(dirname "$deb")"
  touch "$deb"
  exit 0
fi
exit 0
EOS
chmod +x "$TMPDIR/bin/dpkg-deb"

export PATH="$TMPDIR/bin:$PATH"
export MOCK_DEB="$TMPDIR/mockpkg/mock.deb"
export MOCK_SO="$TMPDIR/mockpkg/redisearch.so"
export REDIS_MODULES_DIR="$TMPDIR/modules"

mkdir -p "$REDIS_MODULES_DIR"

( cd "$TMPDIR" && "$REPO_ROOT/scripts/setup_redisearch.sh" )

test -f "$REDIS_MODULES_DIR/redisearch.so"

# verify early exit when module already exists
( cd "$TMPDIR" && "$REPO_ROOT/scripts/setup_redisearch.sh" )

test -f "$REDIS_MODULES_DIR/redisearch.so"

# run again with --force to ensure rebuild path works
( cd "$TMPDIR" && "$REPO_ROOT/scripts/setup_redisearch.sh" --force )

test -f "$REDIS_MODULES_DIR/redisearch.so"
