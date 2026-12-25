# Bluesky Launch Thread (6 Linked Posts)

> **Character Budget:** Every post below is verified at **≤ 300 graphemes / characters** (2026-12-25 6-node refresh).

---

## Post 1 / 6 — Hook & Product Vision
**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)  
**Alt text:** `Fluxibri 6-node architecture diagram showing solar telemetry and OpenAI/Voice/ACP/MCP clients feeding Rust Powergate (:8091), routing to RX 7900 XT ROCm, Mac M2 Pro MLX/Metal, ThinkPad T14s Hexagon NPU, Jetson Orin Nano CUDA, and dual Raspberry Pi 5 nodes.`

```text
What if your local AI followed the sun instead of pretending power is infinite?

Fluxibri (MIT): 6 native nodes—RX 7900 XT ROCm, Mac MLX/Metal, Jetson CUDA, Hexagon NPU & dual Pi 5—under one solar contract.

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/ 1/6
```

---

## Post 2 / 6 — The Solar Day as a Scheduling Contract
**Attach image:** [`../../docs/assets/blog/fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png)  
**Alt text:** `Timeline chart of a solar-powered AI household from 06:00 to 22:00 across morning ramp, solar peak, cloud transient deferral, and fail-closed nightfall.`

```text
Cloud AI hides watts behind an API key. Local AI often pins VRAM 24/7.

Fluxibri schedules compute across your real solar curve:
- 08:00 Ramp: Jetson / NPU small tier
- 12:00 Peak: RX 7900 XT + full swarm
- 13:20 Cloud: pause at checkpoint
- 20:30 Night: fail-closed guard 2/6
```

---

## Post 3 / 6 — Inside Powergate (`:8091`)
**Attach image:** [`../../docs/assets/blog/fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png)  
**Alt text:** `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus allowing fast text and single vision while refusing 300 W voice and 900 W batch with retry_after_s.`

```text
Every OpenAI, ACP & MCP call passes Powergate (:8091) before waking a worker.

Zero silent cloud fallback. At 182 W surplus, fast chat & 1-turn vision pass; 300 W voice & 900 W batch get HTTP 503 + Retry-After and checkpoint to SQLite until sun returns. 3/6
```

---

## Post 4 / 6 — Native 6-Node Heterogeneous Fleet
*(Text-only post for pacing.)*

```text
6 native runtimes measured 2026-12-25:
- RX 7900 XT ROCm Q8_0: 45.8 tok/s (94 ms TTFT, 6 W idle)
- Mac M2 Pro: 26.3 Metal / 22.9 MLX
- Jetson CUDA: 17.8 tok/s
- T14s NPU/CPU: 11.0 / 12.9* tok/s
- Pi 5 Worker Tarkh: 9.7 tok/s + AX8850 vision 0.75 s (5 W) 4/6
```

---

## Post 5 / 6 — Parallel Swarm, Rust Control Plane & Lean 4
**Attach image:** [`../../docs/assets/blog/fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png)  
**Alt text:** `Measured 6-node benchmark chart showing 45.8 tok/s RX 7900 XT ROCm, Mac Metal/MLX, Jetson CUDA, T14s baselines, Pi 5 Tarkh 9.7 tok/s, a 5-host parallel swarm totaling 96.6 tok/s with 0 errors, and Rust control-plane RSS (6.1 MB gate, 0.44-0.55 MiB proxy).`

```text
One `model: "swarm"` wave hit 5 unique physical hosts in parallel: 96.6 tok/s combined decode, 0 errors.

Rust control plane:
- Powergate: 6.1 MB RSS, 3,768 rps
- Standby proxy: 0.44-0.55 MiB static musl
- 7 Lean 4 proof suites verifying RAM & watt budgets 5/6
```

---

## Post 6 / 6 — Try the 60-Second Solar Simulator
**Embed Link Card:** `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`

```text
No solar inverter yet? Run `make up` on any laptop to test the built-in solar simulator across morning ramp, cloud transients & nightfall in 60s.

Essay: https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/
Code (MIT): https://github.com/mfahsold/fluxibri_core 6/6
```
