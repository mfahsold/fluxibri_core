# Bluesky Launch Thread (6 Linked Posts)

> **Character Budget:** Every post below is strictly verified at **≤ 300 graphemes / characters** (Bluesky's hard protocol limit), leaving room for native image embeds or website link cards.

---

## Post 1 / 6 — Hook & Product Vision
**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)  
**Alt text:** `Fluxibri architecture diagram: solar and battery telemetry plus OpenAI/ACP/MCP clients feed Powergate (:8091, Rust authority), which checks energy budgets, Lean 4 fleet proofs, context fit, and read-only WarmProbes before routing to Mac Apple Silicon MLX, NVIDIA Jetson CUDA, Snapdragon ThinkPad Hexagon NPU, and Raspberry Pi 5 workers.`

```text
What if your local AI followed the sun instead of pretending household electricity is infinite?

We built Fluxibri: an MIT-licensed, solar-aware local AI runtime across Mac MLX, Jetson CUDA, Snapdragon NPU & Pi 5.

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/ 1/6
```

---

## Post 2 / 6 — The Solar Day as a Scheduling Contract
**Attach image:** [`../../docs/assets/blog/fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png)  
**Alt text:** `Timeline chart of a solar-powered AI household from 06:00 to 22:00 showing PV generation and household load curves across four phases: 08:00 morning ramp (small tier on Jetson/NPU), 12:00 solar peak (full fleet + batch queue), 13:20 cloud transient (graceful 503 deferral at durable checkpoint), and 20:30 nightfall (fail-closed battery guard).`

```text
Cloud AI hides watts behind an API key. Typical local AI pins heavy models in RAM 24/7.

Fluxibri schedules compute across your real solar curve:
- 08:00 Ramp: small tier on Jetson / NPU
- 12:00 Peak: full Mac + batch queue
- 13:20 Cloud: pause at checkpoint
- 20:30 Night: fail-closed guard 2/6
```

---

## Post 3 / 6 — Inside Powergate (`:8091`)
**Attach image:** [`../../docs/assets/blog/fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png)  
**Alt text:** `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus: interactive small text (gemma4-e2b) and single vision turns are allowed, continuous 300 W voice and 900 W background batch jobs return explicit refusals with retry_after_s, alongside explainable gate.request logs and passing Lean 4 proof checks.`

```text
Every OpenAI, ACP & MCP call passes Powergate (:8091) before waking a worker.

Zero silent cloud fallback. At 182 W surplus, fast chat & 1-turn vision pass; 300 W voice & 900 W batch get an honest HTTP 503 + Retry-After and checkpoint to SQLite until the sun returns. 3/6
```

---

## Post 4 / 6 — Native Heterogeneous Fleet
*(Text-only post for pacing.)*

```text
Instead of one container lowest-common-denominator, Fluxibri targets native silicon on each node:

- Mac M2 Pro: Unsloth MLX (0.61s TTFT)
- Jetson Orin Nano: CUDA (0.095s TTFT, 33 tok/s)
- ThinkPad T14s: Hexagon NPU (45.2 tok/s!)
- Raspberry Pi 5: sanoTTS (0.52s) + AX8850 vision (0.76s) 4/6
```

---

## Post 5 / 6 — Rust Control Plane & Lean 4 Proofs
**Attach image:** [`../../docs/assets/blog/fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png)  
**Alt text:** `Benchmark summary across four native workers (Mac M2 Pro MLX 0.61s first token, Jetson Orin Nano CUDA 0.095s first token at ~33 tok/s, ThinkPad T14s Hexagon NPU 45.2 tok/s, Raspberry Pi 5 sanoTTS 0.524s and AX8850 vision 0.755s) plus Rust vs Python control-plane bars showing 6.1 MB vs 26.1 MB Powergate RSS, 1.7 MiB vs 19.3 MiB standby proxy RSS, and 3,768 rps /power throughput.`

```text
A solar-aware runtime shouldn't waste watts on its own plumbing:

- Rust Powergate: 6.1 MB RSS (vs 26.1 MB Python), 3,768 rps
- Rust standby proxy: 1.7 MiB RSS (11x smaller) + non-waking WarmProbe
- 7 Lean 4 proof suites verifying fleet RAM ceilings & watt-budget invariants 5/6
```

---

## Post 6 / 6 — Try the 60-Second Solar Simulator
**Embed Link Card:** `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`

```text
No solar inverter yet? Run `make up` on any laptop to test the built-in solar simulator across morning ramp, cloud transients & nightfall in 60s.

Essay: https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/
Code (MIT): https://github.com/mfahsold/fluxibri_core 6/6
```
