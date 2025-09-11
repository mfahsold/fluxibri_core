# Quickstart Commands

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

### One‑Command Up {#up}

Our hummingbird prefers one clean swoop — up and flutter.

Use the consolidated command to install prerequisites, ensure models, build images and start the Docker stack.

```bash
# 1) Point to your local registry (if using the included registry compose)
export REGISTRY=127.0.0.1:5050

# 2) Ensure models from .env or MODELS_FILE (optional flag validates GGUF headers)
fluxibri model ensure --verify-header

# 3) Build and start everything (prompts to install prerequisites if missing)
fluxibri up -v   # launches an interactive TUI menu by default
# Headless mode for CI/scripting:
#   FLUXIBRI_NONINTERACTIVE=1 fluxibri up -v
#   or: fluxibri up --non-interactive -v

# Distributed roles (controller/workers)
# Controller node:
fluxibri up --role controller -v
# Worker nodes (point to controller’s overlay IP, e.g., Tailscale):
fluxibri up --role workers --controller 100.64.0.10 -v
# env overrides also work:
#   REDIS_URL=redis://100.64.0.10:6379/0 \
#   LLAMA_SERVER_ENDPOINT=http://100.64.0.10:8080 \
#   fluxibri up --role workers -v

# The 'up' command will:
#  - run a prerequisite check and optionally 'fluxibri install --yes'
#  - ensure configured models exist (download only when needed)
#  - build images and start the compose stack using TAG=$(git rev-parse --short HEAD)
```

## Troubleshooting

- If you use the bundled registry, start it once: `docker compose -f docker-compose.registry.yml up -d`
- If port 5000 is busy, the installer automatically falls back to `REGISTRY_PORT=5050` and sets `REGISTRY=127.0.0.1:5050` for image tags. Override explicitly if needed.
- If port 8081 is busy on your host, set `LLAMA_SERVER_HOST_PORT` to a free port (e.g., `export LLAMA_SERVER_HOST_PORT=8088`) before running `fluxibri up`. The installer now auto-falls back to a free alternative when possible.
- Configure via TUI: run `fluxibri up` and choose “Configure” to edit ports, roles and flags. Values apply to the current process and persist to `.env.local`.
- Generate an example overlay: `fluxibri env example` writes `.env.local.example` you can copy to `.env.local`.
- Go services are optional. The `go_worker_big`, `go_context_builder`, and `go_energy_manager` services are gated behind the Compose profile `go`. Enable them with `COMPOSE_PROFILES=go` if you want to run the Go variants:
  - `COMPOSE_PROFILES=go fluxibri up` or `COMPOSE_PROFILES=go docker compose -f deploy/compose/docker-compose.yml up -d`
- For CPUs (no NVIDIA), set: `export LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server`
- Set `MODEL_REGISTRY` and `HF_TOKEN` for private Hugging Face downloads.
- Inspect running services: `docker compose -f deploy/compose/docker-compose.yml ps`
- Tail logs: `fluxibri logs` or `docker compose -f deploy/compose/docker-compose.yml logs -f orchestrator retriever`

Takeaway: `fluxibri up` now guides you via a Bubble Tea TUI by default; use the non‑interactive options for scripts.
