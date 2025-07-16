#!/usr/bin/env bash
# Simplified setup for Fluxibri
set -euo pipefail
cd "$(dirname "$0")/.."

# 1) Ensure Go modules
echo "▶ go mod tidy"
go mod tidy

echo "▶ building fluxibri CLI"
CGO_ENABLED=1 go build -tags llama -o fluxibri ./cmd/fluxibri

# 2) Install system prerequisites
echo "▶ installing prerequisites"
./fluxibri install --yes

# 3) Verify Go version
echo "▶ go version"
go version

# 4) Fetch submodules when missing
echo "▶ ensuring submodules"
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp

# 5) Install Go toolchain and build llama.cpp
bash scripts/install_go_local.sh

# 6) Generate and load CGO flags
if [[ ! -f local_env/llama_env.sh ]]; then
  mkdir -p local_env
  go run ./cmd/llama_flags > local_env/llama_env.sh
fi
source local_env/llama_env.sh
scripts/check_prereqs.sh

# 7) Run unit tests
CGO_ENABLED=1 go test -tags llama ./...

# 8) Build binaries
go build -tags llama -o llama_runner ./cmd/llama_runner

go build -tags llama -o menu ./cmd/menu

# 9) Install dependencies and modules
scripts/setup_redisearch.sh

sudo apt install -y pre-commit || \
    pip install --user --break-system-packages pre-commit
pre-commit install

# 10) Environment configuration
if [[ ! -f .env ]]; then
  cp .env.example .env
fi

./fluxibri model env --download

# 11) Verify the CLI
./fluxibri --help

# 12) Start the development stack
./fluxibri devstack --build
