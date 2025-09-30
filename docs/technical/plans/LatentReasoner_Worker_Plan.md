---
title: "LatentReasoner Worker Plan"
summary: LSP-01 implementation notes for the LatentReasoner gRPC service and the initial activation-steering prototype.
updated: 2025-09-30
---

Goal
- Deliver a `LatentReasoner` worker tier with gRPC contract parity and a first runnable prototype using activation steering (latent CoT vectors), without requiring model retraining.

Contract
- Proto: `proto/fluxibri/latent/latent.proto` — `Reason(LatentRequest) -> (LatentReply)`.
- Modes: `steer` (activation steering), `ccot` (compressed/continuous CoT), `coconut`, `hrm`.

Prototype Choice
- Start with `steer` mode:
  - Compute per‑layer latent CoT direction vectors from small calibration pairs (with vs. without CoT prompting) on a 7B instruct model (Llama/Qwen).
  - Inject at inference: `h_l := h_l + α * v_l` via forward hooks; α adapted by difficulty.
  - Rationale: inference‑only, no finetuning; fast to iterate and measure token savings on math/logic sets.

Implementation Sketch
- Worker process: PyTorch service (HTTP/gRPC shim) that exposes `LatentReasoner.Reason`.
- Embeddings: accept optional Warp‑Core embeddings (flat float array) and project to the model hidden size as an additive context vector.
- Outputs: final answer only + a compact latent trace summary (e.g., last‑layer PCA(8) as `trace`).

Dev setup (Python)
- Create `workers/latent_steer/` with `server.py` and `requirements.txt` containing `grpcio`, `grpcio-tools`, `torch`.
- Generate Python stubs: `python -m grpc_tools.protoc -I proto --python_out=workers/latent_steer --grpc_python_out=workers/latent_steer proto/fluxibri/latent/latent.proto`.
- Start server locally on `:9105` and point CLI live bench via `--latent-addr localhost:9105` once live mode is implemented.

Integration
- Orchestrator routes structured tasks to the latent worker behind a feature flag `LATENT_REASONER_ENABLED=1`.
- QoS consumes `confidence` and `evidence_note` to fuse with classic results or fallback on low confidence.

Validation
- Use `pkg/latentreasoner/bench` to compare tokens, latency, and tokens/Joule vs. classic path on GSM8k subset + Sudoku.
- Exit per PRD: ≥20% fewer tokens and ≥10% energy savings with accuracy parity on pilot tasks.
