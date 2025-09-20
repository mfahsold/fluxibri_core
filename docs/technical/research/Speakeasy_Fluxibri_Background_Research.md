---
title: Fluxibri↔Speakeasy Background Research
summary: Evidence and references for offline voice, energy-aware orchestration, and cluster packaging on Raspberry Pi and Linux
updated: 2025-09-21
---

*A chorus of hummingbirds gathers facts before the flight.*

## Whisper.cpp (STT) on ARM/Linux
*Soft trills become crisp transcripts.*

- Implementation: whisper.cpp is a plain C/C++ port of Whisper with ARM NEON optimizations and a stable C API, designed for CPU-only use and optional GPU backends.
- Model memory: upstream docs list approximate RAM needs: tiny ~273 MB, base ~388 MB, small ~852 MB, medium ~2.1 GB, large ~3.9 GB. These fit Pi 5 (16 GB) easily for base/small tiers.
- Formats & pipelines: input is 16‑bit PCM 16 kHz mono; `ffmpeg -ar 16000 -ac 1 -c:a pcm_s16le` conversion is standard.
- Quantization: integer quantization (e.g., q5_0) reduces disk/RAM and often improves speed on CPU.

References:
- whisper.cpp README (memory table, ARM NEON, quantization): https://github.com/ggml-org/whisper.cpp (raw: https://raw.githubusercontent.com/ggml-org/whisper.cpp/master/README.md)

Takeaway: Use `base` or `small` GGML/GGUF models on Pi 5; keep 16 kHz WAV conversion and quantized weights as defaults for fast, offline STT.

## Silero VAD (ONNX)
*A keen ear marks the start and the hush.*

- Speed: Silero VAD processes ~30 ms chunks in <1 ms on a single CPU thread; ONNX Runtime can be 4–5× faster in some setups.
- Portability: ships PyTorch + ONNX models; ONNX Runtime runs broadly (Linux/ARM). Lightweight (~2 MB).
- Quality: trained on large multilingual corpora; robust to noise.

References:
- Silero VAD README (performance and portability): https://github.com/snakers4/silero-vad (raw: https://raw.githubusercontent.com/snakers4/silero-vad/master/README.md)

Takeaway: Use ONNX Runtime VAD in-process to segment audio cheaply before passing speech windows to Whisper.

## Piper (TTS)
*Bright notes flow from modest wattage.*

- Engine: fast local neural TTS with espeak‑ng phonemization; exposes CLI, HTTP server, Python and C/C++ APIs.
- Models: ONNX voices per‑language; German voices available; widely used on resource‑constrained devices.
- Packaging: `pip install piper-tts` (OHF-Voice piper1-gpl), plus voice `.onnx` + `.onnx.json` files.

References:
- Piper project (OHF-Voice): https://github.com/OHF-Voice/piper1-gpl (raw: https://raw.githubusercontent.com/OHF-Voice/piper1-gpl/master/README.md)
- Voice catalog and samples: https://github.com/OHF-Voice/piper1-gpl/blob/main/docs/VOICES.md and https://rhasspy.github.io/piper-samples

Takeaway: Bundle a German voice (e.g., de_DE) by default and stream synthesis as WAV; keep model files on FluxShare for reuse across nodes.

## Translation (Argos/LibreTranslate)
*A quick glide bridges languages offline.*

- Argos Translate provides offline NMT with installable `.argosmodel` packs; LibreTranslate offers a REST API over Argos.
- Can pivot via English when direct pairs aren’t installed; uses OpenNMT/CTranslate2 underneath; GPU support optional.

References:
- Argos Translate README and packages index: https://github.com/argosopentech/argos-translate (raw: https://raw.githubusercontent.com/argosopentech/argos-translate/master/README.md)

Takeaway: Keep Argos optional in the voice worker; for kiosk, use translation→English to unify parsing paths when needed.

## K3s on Raspberry Pi
*A light control plane perches on the Pi.*

- K3s is a single‑binary Kubernetes distribution with minimal deps; supports arm64; bundles containerd, CoreDNS, metrics server, etc.
- Install via `curl -sfL https://get.k3s.io | sh -` on the Pi; join agents with `K3S_URL`/`K3S_TOKEN`.
- Local‑path storage and Helm‑controller make small clusters simple; use Kustomize/Helm for manifests.

References:
- K3s README and docs: https://github.com/k3s-io/k3s (raw: https://raw.githubusercontent.com/k3s-io/k3s/master/README.md)

Takeaway: Run K3s server on Pi 5; deploy orchestrator, voice, retriever, and Redis as pods with FluxShare mounted read‑only for models.

## Energy Telemetry (NVML) and Budgeting
*Measure the wind to time each wingbeat.*

- NVML reports power draw, utilization, clocks, and temperatures; sampled at sub‑second cadence it can drive budget heuristics.
- Practical cadence: 200–500 ms strikes a good latency/overhead balance for interactive workloads; aggregate to 1–5 s windows for metrics.

References:
- NVIDIA NVML API Reference Guide (PDF): https://docs.nvidia.com/deploy/NVML_API_Reference_Guide.pdf

Takeaway: Poll NVML at ~250 ms for dispatch decisions; export smoothed gauges for dashboards; fall back to CPU‑only estimators when no GPU.

## Shared Models & Caching
*One pantry feeds many nests.*

- Centralize Whisper/Piper/Argos/LLM assets under `/mnt/fluxibri-models` (FluxShare) to avoid duplication across nodes.
- Provide a preloader that fetches, verifies checksums/sizes, and writes a manifest JSON; mount read‑only in pods.

Takeaway: A single, verified model cache accelerates cold starts and simplifies upgrades across the cluster.

## Security & Networking
*Trust the flock, guard the edges.*

- Begin with cluster‑internal gRPC (insecure acceptable in lab); layer mTLS as nodes and exposure grow.
- Keep Redis passworded; narrow service ports; avoid external ingress until needed.

Takeaway: Default to private LAN trust, plan for staged mTLS, and secure Redis even in dev.

## Backlog Implications
*Research steers the sprint flightpath.*

- Prioritise a Go voice worker using whisper.cpp + Silero VAD + Piper with optional Argos, streaming transcripts + confidence and returning WAV audio.
- Add orchestrator `QueueVoice` routing with confidence‑based grammar→LLM fallback and Honey Badger energy gating.
- Stand up K3s on Pi 5 and ship manifests for orchestrator/voice/retriever/Redis with a shared FluxShare mount and Prometheus scraping.

Takeaway: Evidence supports a CPU‑first offline voice MVP on Pi 5, with K3s packaging and energy‑aware dispatch to unlock GPU nodes when power allows.

