---
title: Quickstart Commands
summary: Canonical shell snippet for the bootstrapping script
updated: 2025-10-15
canonical: quickstart
review:
  needed: false
  tags:
    - canonical_snippet
  summary: "Single source of truth for quickstart commands; other docs should link here rather than duplicating."
---

*A hummingbird zips along the keyboard, guiding feathers toward the fastest launch.*

# Quickstart Commands

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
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

Phases live under `scripts/quickstart/` (prepare ➝ build ➝ quick tests ➝ smoke ➝ launch). The launch phase only runs when you pass `--launch`; provisioning stops after tests by default so you can decide when to start the stack. Each phase respects stamp files in `logs/.qs_*` so unchanged trees skip rebuilds; add `--force-*` flags when you need a fresh pass. Quick tests disable CGO by default and lean on the Go test cache so repeated runs finish in a few seconds, while the smoke target (`scripts/quickstart.sh --tests=smoke`) exercises the full llama/WebRTC stack.

**Takeaway:** keep these commands handy and the flock will bootstrap in one smooth glide.

### Redis password {#redis-password}

If `REDIS_PASSWORD` is set, the build phase forwards it to Redis health checks when `--with-redis` is enabled. Leave the variable empty for local testing or add the flag yourself when running the container manually.

## Troubleshooting

- If you use the bundled registry, start it once: `docker compose -f docker-compose.registry.yml up -d`
- If port 5000 is busy, the installer automatically falls back to `REGISTRY_PORT=5050` and sets `REGISTRY=127.0.0.1:5050` for image tags. Override explicitly if needed.
- If port 8081 is busy on your host, set `LLAMA_SERVER_HOST_PORT` to a free port (e.g., `export LLAMA_SERVER_HOST_PORT=8088`) before running `fluxibri up`. The installer now auto-falls back to a free alternative when possible.
- Configure via TUI: run `fluxibri up` and choose “Configure” to edit ports, roles and flags. Values apply to the current process and persist to `.env.local`.
- Voice/WebRTC: set `VOICE_SIGNAL_ADDR` (e.g., `127.0.0.1:59100`) to enable HTTP signaling in the voice service.
- Orchestrator bridge: set `VOICE_SIGNAL_URL` (e.g., `http://127.0.0.1:59100`) so kiosks can post SDP offers to `/api/v1/voice/webrtc/offer`.
  - TTS (Piper): set `PIPER_BIN` (path to `piper`) and `PIPER_MODEL_PATH` (voice model `.onnx`); the voice service will synthesize audio via Piper.
  - VAD (Silero): export `HUGGINGFACE_TOKEN` so quickstart can download the Silero ONNX model, or set `SILERO_VAD_MODEL_PATH` manually.
- Generate an example overlay: `fluxibri env example` writes `.env.local.example` you can copy to `.env.local`.
- Go services are optional. The `go_worker_big`, `go_context_builder`, and `go_energy_manager` services are gated behind the Compose profile `go`. Enable them with `COMPOSE_PROFILES=go` if you want to run the Go variants:
  - `COMPOSE_PROFILES=go fluxibri up` or `COMPOSE_PROFILES=go docker compose -f deploy/compose/docker-compose.yml up -d`
- For CPUs (no NVIDIA), set: `export LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server`
- Set `MODEL_REGISTRY` and `HF_TOKEN` for private Hugging Face downloads.
- Inspect running services: `docker compose -f deploy/compose/docker-compose.yml ps`
- Tail logs: `fluxibri logs` (TUI) or `fluxibri logs --plain --filter orchestrator` (stdout)

### WebRTC Kiosk ↔ Voice quick test

```
# Start voice_service with signaling
VOICE_SIGNAL_ADDR=127.0.0.1:59100 ./voice_service &

# Let orchestrator bridge the kiosk offer (set once)
export VOICE_SIGNAL_URL=http://127.0.0.1:59100

# In the browser: open the demo to send an SDP offer
xdg-open http://127.0.0.1:59100/demo || open http://127.0.0.1:59100/demo

# Kiosk calls (from the app) to negotiate via orchestrator
curl -sS -X POST -H 'Content-Type: application/sdp' --data-binary @offer.sdp \
  http://localhost:9000/api/v1/voice/webrtc/offer > answer.sdp
```
