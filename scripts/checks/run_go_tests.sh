#!/usr/bin/env bash
# Run Go tests with coverage when relevant files changed.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

GO_BIN=${GO_BINARY:-go}
flux_require_command "$GO_BIN" pkg-config

cd "$(flux_repo_root)"

export PKG_CONFIG_PATH="$("$GO_BIN" env GOPATH)/pkg/mod/pkgconfig:$(pkg-config --variable pc_path pkg-config)"

staged=$(git diff --cached --name-only || true)
if ! grep -Eq '\.go$|^go\.mod$|^go\.sum$' <<< "$staged"; then
  if [[ -f coverage.xml ]]; then
    latest_test=$(find . -name '*_test.go' -type f -print0 \
      | xargs -0 stat -c '%Y %n' \
      | sort -n | tail -1 | cut -d' ' -f2- || true)
    if [[ -n "$latest_test" && coverage.xml -nt "$latest_test" ]]; then
      exit 0
    fi
  fi
fi

GO_RUN="$GO_BIN run ./cmd/tools/loadenv >/dev/null"
source_env="source config/env/llama_env.sh"
install_cover="command -v gocover-cobertura >/dev/null || $GO_BIN install github.com/t-yuki/gocover-cobertura@v0.0.0-20211026094919-dc1569a5d03b"
run_tests="$GO_BIN test ./... -count=1 -p=4 -timeout 15m -coverprofile=coverage.out"
convert="gocover-cobertura < coverage.out > coverage.xml"

bash -c "$GO_RUN && $source_env && ($install_cover); $run_tests && $convert"
