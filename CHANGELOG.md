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
- Service interface exposes `Close()` for graceful shutdown.d
- Renamed `LLAMASERVER_ENDPOINT` to `LLAMA_SERVER_ENDPOINT`.
- Dropped the legacy `LLAMASERVER_ENDPOINT` fallback. Use `LLAMA_SERVER_ENDPOINT` exclusively.
- Fixed Buildx cache failures when `target llama-build` lacked an annotated `index.json`.
- Removed `scripts/fluxi.sh` and `scripts/dev_stack.sh`. All docs now reference the `fluxibri` CLI directly and CI jobs no longer rely on the wrappers.

