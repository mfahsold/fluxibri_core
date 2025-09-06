```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
git submodule update --remote --recursive third_party/llama.cpp
cp .env.example .env
# edit MODEL_CACHE and HF_TOKEN if needed
set -o allexport; source .env; set +o allexport
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
source local_env/llama_env.sh
HF_HUB_DOWNLOAD_TIMEOUT=900 bash scripts/quickstart.sh --start-model-server # set FETCH_LATEST_LLAMA=0 to skip submodule update; add --start-model-server to launch the demo server
```

The quickstart script sets `NO_DOTENV=1` so the unit tests ignore `.env` values.

### Redis password {#redis-password}

If `REDIS_PASSWORD` is set, the quickstart scripts automatically include `-a $REDIS_PASSWORD` in the Redis health check. Leave the variable empty for local testing or add the flag yourself when running the container manually.

### Devstack How‑To {#devstack}
*A nimble wingbeat boots the local stack.*

Run the local stack (Redis, Retriever, Orchestrator, Worker) from the CLI. Use Redis container automatically or an external Redis.

```bash
# From the repo root, after the quickstart prerequisites above

# Option A (recommended): use RedisSearch as retriever backend and Redis container automatically
REDIS_USE_DOCKER=1 CTX_STORE=redissearch go run ./cmd/fluxibri devstack --debug

# Option B: opt‑in to the in‑tree memvid store (requires index)
CTX_STORE=memvid go run ./cmd/fluxibri devstack --debug

# Optional: CPU/GPU backend override
go run ./cmd/fluxibri devstack --backend llama     # GPU-first (default)
go run -tags=bitnet ./cmd/fluxibri devstack --backend bitnet  # CPU-first BitNet draft

# Optional: build a tiny docs index first (improves memvid results)
go run ./cmd/context_builder --docs context_builder/documents --out context_builder/documents/idx.json

# Stop the stack with Ctrl‑C; the CLI will terminate all child processes cleanly.
```

Notes
- The CLI picks free ports automatically and prints them (gRPC + Prometheus).
- If `libllama.a` is missing, run `scripts/setup_llama_cpp.sh --force` and retry.
- Set `REDIS_PASSWORD` for protected instances; health checks will use `-a`.
- Switch stores by changing `CTX_STORE` (`redissearch` or `memvid`).
- Verify local health quickly with `fluxibri self-check`. Ask a question with `fluxibri ask "…"`.

Takeaway: `devstack` brings up a local, offline slice with clear knobs and clean shutdown via Ctrl‑C.
