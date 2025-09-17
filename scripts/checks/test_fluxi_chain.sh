#!/usr/bin/env bash
# test_fluxi_chain.sh - verify startup scripts without launching containers
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

stubdir=$(mktemp -d)
trap 'rm -rf "$stubdir"' EXIT

stub(){
  printf '#!/usr/bin/env bash\necho stub %s "$@" >&2\nexit 0\n' "$1" >"$stubdir/$1"
  chmod +x "$stubdir/$1"
}

stub_ko(){
  cat <<'EOS' >"$stubdir/ko"
#!/usr/bin/env bash
echo stub ko "$@" >&2
if [[ $1 == version ]]; then echo v0.20.0; fi
exit 0
EOS
  chmod +x "$stubdir/ko"
}

stub_go(){
  cat <<'EOS' >"$stubdir/go"
#!/usr/bin/env bash
if [[ $1 == version ]]; then
  echo "go version go1.25.1 linux/amd64"
else
  echo stub go "$@" >&2
fi
exit 0
EOS
  chmod +x "$stubdir/go"
}

stub docker
stub_ko
stub nc
stub_go

mkdir -p models
: > models/dummy.gguf
export SMALL_MODEL_PATH=models/dummy.gguf
export SMALL_MODEL_REPO=
export BIG_MODEL_REPO=
export BIG_MODEL_PATH=$SMALL_MODEL_PATH

bash scripts/setup_llama_cpp.sh --dry-run
PATH="$stubdir:$PATH" RUN_TESTS=0 go run ./cmd/fluxibri dev-up --dry-run
PATH="$stubdir:$PATH" RUN_TESTS=0 go run ./cmd/devstack --dry-run
PATH="$stubdir:$PATH" go run ./cmd/devstack --dry-run
