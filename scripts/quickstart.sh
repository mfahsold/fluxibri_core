#!/usr/bin/env bash
# Simplified setup for Fluxibri
set -euo pipefail
cd "$(dirname "$0")/.."

# 1) Ensure Go modules
echo "▶ go mod tidy"
go mod tidy

# 2) Verify Go version
echo "▶ go version"
go version

# 3) Install Go toolchain and build llama.cpp
bash scripts/install_go_local.sh

# 4) Load CGO flags and verify the binding
source local_env/llama_env.sh
scripts/check_llama_env.sh

# 5) Build binaries
GOFLAGS="-ldflags='-s -w' -trimpath" go build -ldflags="-s -w" -trimpath -o fluxibri ./cmd/fluxibri

go build -tags llama -o llama_runner ./cmd/llama_runner

go build -tags llama -o menu ./cmd/menu

# 6) Install dependencies and modules
./fluxibri install --yes
scripts/setup_redisearch.sh

sudo apt install -y pre-commit || \
    pip install --user --break-system-packages pre-commit
pre-commit install

# 7) Environment configuration
if [[ ! -f .env ]]; then
  cp .env.example .env
fi

./fluxibri model env --download
./fluxibri devstack --build

# 8) Run tests and verify
export CGO_ENABLED=1
go test -tags llama ./...

go build -tags llama -o fluxibri ./cmd/fluxibri

go run -tags llama ./cmd/fluxibri --help
