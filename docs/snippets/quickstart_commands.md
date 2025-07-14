```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
go mod tidy                    # ensure all module dependencies are fetched
go version # ensure Go 1.24 or newer is available
scripts/install_go_local.sh    # installs Go, builds llama.cpp and writes local_env/llama_env.sh
source local_env/llama_env.sh    # load environment variables for llama.cpp
# verify CGO flags and archives
scripts/check_llama_env.sh
# see docs/technical/guides/LlamaCPP_Setup.md for troubleshooting
go build -ldflags="-s -w" -trimpath -o fluxibri ./cmd/fluxibri
# build the optional demos that rely on llama.cpp
go build -tags llama -o llama_runner ./cmd/llama_runner
go build -tags llama -o menu ./cmd/menu
./fluxibri install --yes
scripts/setup_redisearch.sh       # ensures redisearch.so exists in ${REDIS_MODULES_DIR:-modules}
sudo apt install pre-commit || \
    pip install --user --break-system-packages pre-commit  # install the hooks helper
pre-commit install        # run once if you want the Git hooks
cp .env.example .env        # edit SMALL_MODEL_REPO to your Hugging Face repo
./fluxibri model env --download
./fluxibri devstack --build   # builds images and starts the stack
# rebuild the stack only after code changes; otherwise use 'fluxibri up'
# or add $PWD to PATH and run 'fluxibri devstack --build'
export CGO_ENABLED=1  # required for cgo-based libraries
go test -tags llama ./...
go build -tags llama -o fluxibri ./cmd/fluxibri
go run -tags llama ./cmd/fluxibri --help
```
