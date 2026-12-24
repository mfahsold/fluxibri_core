# X (Twitter) Launch Thread & Single-Post Kit

> **Character Budget:** Every post below is verified under **280 raw characters** (and well under X's `t.co` 23-character URL-weighted limit), so it pastes cleanly into X natively or any thread scheduler without truncation.

---

## Option A — 7-Post Linked Launch Thread (Recommended)

### Post 1 / 7 — Hook & Product Vision
**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)  
**Alt text:** `Fluxibri architecture diagram: solar and battery telemetry plus OpenAI/ACP/MCP clients feed Powergate (:8091, Rust authority), which checks energy budgets, Lean 4 fleet proofs, context fit, and read-only WarmProbes before routing to Mac Apple Silicon MLX, NVIDIA Jetson CUDA, Snapdragon ThinkPad Hexagon NPU, and Raspberry Pi 5 workers.`

```text
What if your local AI followed the sun instead of assuming infinite power?

Meet Fluxibri: an MIT-licensed, solar-aware local AI runtime uniting Mac, Jetson, Hexagon NPU & Pi 5 in one solar-governed fleet.

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/ 1/7
```

---

### Post 2 / 7 — A Day in a Solar-Aware AI Household
**Attach image:** [`../../docs/assets/blog/fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png)  
**Alt text:** `Timeline chart of a solar-powered AI household from 06:00 to 22:00 showing PV generation and household load curves across four phases: 08:00 morning ramp (small tier on Jetson/NPU), 12:00 solar peak (full fleet + batch queue), 13:20 cloud transient (graceful 503 deferral at durable checkpoint), and 20:30 nightfall (fail-closed battery guard).`

```text
Cloud AI hides watts behind an API key. Local AI often pins models 24/7.

Fluxibri makes solar surplus & battery SOC a runtime contract:
08:00 Ramp -> small tier on Jetson/NPU
12:00 Peak -> full Mac + batch queue
13:20 Cloud -> pause at checkpoint
20:30 Night -> fail-closed 2/7
```

---

### Post 3 / 7 — Inside Powergate (`:8091`): Honest Verdicts, Zero Cloud Leak
**Attach image:** [`../../docs/assets/blog/fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png)  
**Alt text:** `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus: interactive small text (gemma4-e2b) and single vision turns are allowed, continuous 300 W voice and 900 W background batch jobs return explicit refusals with retry_after_s, alongside explainable gate.request logs and passing Lean 4 proof checks.`

```text
Every OpenAI, ACP & MCP call passes Powergate (:8091) first.

Zero silent cloud fallback. At 182 W solar surplus:
- Fast chat & 1-turn vision: ALLOWED
- 300 W voice & 900 W batch: HTTP 503 + Retry-After

Agents checkpoint to SQLite and resume when the sun returns. 3/7
```

---

### Post 4 / 7 — Heterogeneous Native Silicon Over Lowest-Common-Denominator Containers
*(No image attachment needed — keeps visual rhythm balanced between Posts 3 and 5.)*

```text
Fluxibri routes to native silicon instead of one lowest-common-denominator runtime:

- Mac M2 Pro: Unsloth MLX (0.61s TTFT)
- Jetson Orin Nano: CUDA (0.095s TTFT, 33 tok/s)
- ThinkPad T14s: Hexagon NPU (45.2 tok/s)
- Pi 5: sanoTTS (0.52s) + AX8850 vision (0.76s) 4/7
```

---

### Post 5 / 7 — Rust Control Plane: 6.1 MB Gate & 1.7 MiB Non-Waking Proxy
**Attach image:** [`../../docs/assets/blog/fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png)  
**Alt text:** `Benchmark summary across four native workers (Mac M2 Pro MLX 0.61s first token, Jetson Orin Nano CUDA 0.095s first token at ~33 tok/s, ThinkPad T14s Hexagon NPU 45.2 tok/s, Raspberry Pi 5 sanoTTS 0.524s and AX8850 vision 0.755s) plus Rust vs Python control-plane bars showing 6.1 MB vs 26.1 MB Powergate RSS, 1.7 MiB vs 19.3 MiB standby proxy RSS, and 3,768 rps /power throughput.`

```text
A solar-aware runtime shouldn't waste watts on its own control plane.

We moved Powergate & our standby proxy to single-binary Rust:
- Powergate: 6.1 MB RSS (vs 26.1 MB Python), 3,768 rps
- Standby proxy: 1.7 MiB RSS (11x smaller) + non-waking WarmProbe 5/7
```

---

### Post 6 / 7 — Lean 4 Fleet Invariants & Durable Solar Agents
*(Text-only deep-tech hook before final CTA.)*

```text
Safety invariants aren't left to vibes.

7 Lean 4 proof suites (make verify-lean) formally verify:
- Every fleet model resolves to a live endpoint
- Every tier budget fits inside the global max-surplus cap
- No model exceeds its host's physical RAM/VRAM ceiling 6/7
```

---

### Post 7 / 7 — Try the 60-Second Solar Simulator
*(Renders link card automatically from URLs.)*

```text
No solar inverter yet? Try the local solar simulator in 60 seconds (make up + live watt budgets).

Full architecture essay:
https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/

GitHub (MIT):
https://github.com/mfahsold/fluxibri_core 7/7
```

---

## Option B — Standalone Single Announcement Post

**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)

```text
Meet Fluxibri: an open-source solar-aware local AI fleet.

- Rust Powergate (6.1 MB) + 7 Lean 4 proof suites
- Mac MLX, Jetson CUDA, Hexagon NPU 45 tok/s & Pi 5
- Fail-closed 503 + SQLite resume, no cloud leak

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/
```
