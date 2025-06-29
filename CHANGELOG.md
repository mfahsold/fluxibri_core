# Changelog

## [Unreleased]
- Bumped Go module dependencies using `go get -u`.
- Tidied `go.mod` and `go.sum`.
- Added `worker_batcher` prototype with Redis queue, HTTP submission and KV cache reuse.
- Fixed `.env` loading on shells with `set -u` so variables referenced before
  their definition no longer trigger errors.
- ONNX backend now auto-initializes `past_key_values` inputs for Phi-3 models.
