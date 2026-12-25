# X (Twitter) Launch Thread & Single-Post Kit

> **Character Budget:** Every post below is verified under **280 raw characters** (2026-12-25 6-node refresh).

---

## Option A — 7-Post Linked Launch Thread (Recommended)

### Post 1 / 7 — Hook & Product Vision
**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)  
**Alt text:** `Fluxibri 6-node architecture diagram showing solar telemetry and OpenAI/Voice/ACP/MCP clients feeding Rust Powergate (:8091), routing to RX 7900 XT ROCm, Mac M2 Pro MLX/Metal, ThinkPad T14s Hexagon NPU, Jetson Orin Nano CUDA, and dual Raspberry Pi 5 nodes.`

```text
What if your local AI followed the sun instead of assuming infinite power?

Meet Fluxibri (MIT): 6 heterogeneous nodes—RX 7900 XT ROCm, Mac MLX, Jetson CUDA, Hexagon NPU & dual Pi 5—under one solar contract.

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/ 1/7
```

---

### Post 2 / 7 — A Day in a Solar-Aware AI Household
**Attach image:** [`../../docs/assets/blog/fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png)  
**Alt text:** `Timeline chart of a solar-powered AI household from 06:00 to 22:00 across morning ramp, solar peak, cloud transient deferral, and fail-closed nightfall.`

```text
Cloud AI hides watts behind an API key. Local AI often pins models 24/7.

Fluxibri makes solar surplus & battery SOC a runtime contract:
08:00 Ramp -> Jetson/NPU small tier
12:00 Peak -> RX 7900 XT + full swarm
13:20 Cloud -> checkpoint & 503
20:30 Night -> fail-closed 2/7
```

---

### Post 3 / 7 — Inside Powergate (`:8091`): Honest Verdicts, Zero Cloud Leak
**Attach image:** [`../../docs/assets/blog/fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png)  
**Alt text:** `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus allowing fast text and single vision while refusing 300 W voice and 900 W batch with retry_after_s.`

```text
Every OpenAI, ACP & MCP call passes Powergate (:8091) first.

Zero silent cloud fallback. At 182 W solar surplus:
- Fast chat & 1-turn vision: ALLOWED
- 300 W voice & 900 W batch: HTTP 503 + Retry-After

Jobs checkpoint to SQLite and resume when the sun returns. 3/7
```

---

### Post 4 / 7 — Heterogeneous Native Silicon (Measured 2026-12-25)
*(No image attachment — balances visual rhythm between Posts 3 and 5.)*

```text
6 native runtimes, zero lowest-common-denominator containers:
- RX 7900 XT ROCm Q8_0: 45.8 tok/s (94 ms TTFT, 6 W idle)
- Mac M2 Pro: 26.3 Metal / 22.9 MLX
- Jetson CUDA: 17.8 tok/s
- T14s NPU/CPU: 11.0 / 12.9* tok/s
- Pi 5 Worker Tarkh: 9.7 tok/s 4/7
```

---

### Post 5 / 7 — Parallel Swarm & Bare-Metal Rust Control Plane
**Attach image:** [`../../docs/assets/blog/fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png)  
**Alt text:** `Measured 6-node benchmark chart showing 45.8 tok/s RX 7900 XT ROCm, Mac Metal/MLX, Jetson CUDA, T14s baselines, Pi 5 Tarkh 9.7 tok/s, a 5-host parallel swarm totaling 96.6 tok/s with 0 errors, and Rust control-plane RSS (6.1 MB gate, 0.44-0.55 MiB proxy).`

```text
One `model: "swarm"` wave hit 5 unique physical hosts in parallel:
96.6 tok/s combined decode, 0 errors.

Rust control plane stays tiny:
- Powergate: 6.1 MB RSS, 3,768 rps /power
- Standby proxy: 0.44-0.55 MiB static musl (Linux) + WarmProbe 5/7
```

---

### Post 6 / 7 — Lean 4 Fleet Invariants & Durable Solar Agents
*(Text-only deep-tech hook before final CTA.)*

```text
Safety invariants aren't left to vibes.

7 Lean 4 proof suites (make verify-lean) formally verify:
- Every fleet model resolves to a live endpoint
- Every tier budget fits inside the max-surplus cap
- No model exceeds its host's RAM/VRAM ceiling 6/7
```

---

### Post 7 / 7 — Try the 60-Second Solar Simulator
*(Renders link card automatically from URLs.)*

```text
No solar inverter yet? Run `make up` on any laptop to watch Powergate's solar simulator shift across dawn, clouds & night in 60s.

Essay:
https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/

GitHub (MIT):
https://github.com/mfahsold/fluxibri_core 7/7
```

---

## Option B — Standalone Single Announcement Post

**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)

```text
Meet Fluxibri: MIT solar-aware local AI across 6 native nodes.

- RX 7900 XT ROCm Q8_0: 45.8 tok/s (6 W idle)
- 5-host parallel swarm: 96.6 tok/s, 0 errors
- 6.1 MB Rust gate + 7 Lean 4 proof suites

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/
```
