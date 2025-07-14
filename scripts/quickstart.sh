#!/usr/bin/env bash
# Simplified setup for Fluxibri
set -euo pipefail
cd "$(dirname "$0")/.."

# 1) Ensure Go modules
echo "▶ go mod tidy"
go mod tidy

# 2) Install system prerequisites
echo "▶ installing prerequisites"
./fluxibri install --yes

# 3) Verify Go version
echo "▶ go version"
go version

# 4) Install Go toolchain and build llama.cpp
bash scripts/install_go_local.sh

# 5) Generate and load CGO flags
if [[ ! -f local_env/llama_env.sh ]]; then
  mkdir -p local_env
  go run ./cmd/llama_flags > local_env/llama_env.sh
fi
source local_env/llama_env.sh
scripts/check_prereqs.sh

# 6) Run unit tests
CGO_ENABLED=1 go test -tags llama ./...

# 7) Build binaries
GOFLAGS="-ldflags='-s -w' -trimpath" go build -ldflags="-s -w" -trimpath -o fluxibri ./cmd/fluxibri

go build -tags llama -o llama_runner ./cmd/llama_runner

go build -tags llama -o menu ./cmd/menu

# 8) Install dependencies and modules
scripts/setup_redisearch.sh

sudo apt install -y pre-commit || \
    pip install --user --break-system-packages pre-commit
pre-commit install

# 9) Environment configuration
if [[ ! -f .env ]]; then
  cp .env.example .env
fi

./fluxibri model env --download

# 10) Verify the CLI
go build -tags llama -o fluxibri ./cmd/fluxibri
go run -tags llama ./cmd/fluxibri --help

# 11) Start the development stack
./fluxibri devstack --build
