# Changelog

## [Unreleased]
- Bumped Go module dependencies using `go get -u`.
- Tidied `go.mod` and `go.sum`.
- Added `worker_batcher` prototype with Redis queue, HTTP submission and KV cache reuse.
- Fixed `.env` loading on shells with `set -u` so variables referenced before
  their definition no longer trigger errors.
- ONNX backend now auto-initializes `past_key_values` inputs for Phi-3 models.
- ONNX backend reuses `past_key_values` across decoding steps.
- OpenAI-compatible `api_server` streams chat and embedding responses via SSE.
- Service interface exposes `Close()` for graceful shutdown.
- Renamed `LLAMASERVER_ENDPOINT` to `LLAMA_SERVER_ENDPOINT`; the old name still works.
- Added `LLAMA_SERVER_IMAGE` to configure the llama-server container; set it to `ghcr.io/ggml-org/llama.cpp:server` for CPU-only runs.
