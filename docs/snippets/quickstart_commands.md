```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
cp .env.example .env
set -o allexport; source .env; set +o allexport
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
HF_HUB_DOWNLOAD_TIMEOUT=900 bash scripts/quickstart.sh  # set FETCH_LATEST_LLAMA=0 to skip auto-update
pkg-config --exists llama && echo "llama.pc ✅"
docker ps --format '{{.Names}}' | grep -q '^redis-stack$' && echo "redis-stack ✅"
ls "$MODEL_CACHE" | head
CGO_ENABLED=1 go test -tags llama ./... -timeout 90s
```
