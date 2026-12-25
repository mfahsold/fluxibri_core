# Mastodon / Fediverse Launch Thread (5 Linked Posts)

> **Character Budget & Fediverse Etiquette:** Every post below is verified under **500 characters** (2026-12-25 6-node refresh). Uses **Post 1 `Public` + Posts 2–5 `Unlisted`**, CamelCase hashtags for screen-reader accessibility, and complete image alt texts.

---

## Post 1 / 5 — Visibility: `Public`
**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)  
**Alt text:** `Fluxibri 6-node architecture diagram showing solar telemetry and OpenAI/Voice/ACP/MCP clients feeding Rust Powergate (:8091), routing to RX 7900 XT ROCm, Mac M2 Pro MLX/Metal, ThinkPad T14s Hexagon NPU, Jetson Orin Nano CUDA, and dual Raspberry Pi 5 nodes.`

```text
What happens when your local AI runtime treats rooftop solar surplus and battery state-of-charge as first-class scheduling constraints instead of assuming infinite power?

Updated architecture & live numbers for Fluxibri — an MIT-licensed, loopback-only local AI fleet across 6 nodes (RX 7900 XT ROCm, Mac MLX/Metal, Jetson CUDA, Hexagon NPU & dual Pi 5):

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/

#LocalAI #SolarEnergy #RustLang #SelfHosted #OpenSource 1/5
```

---

## Post 2 / 5 — Visibility: `Unlisted` (reply to Post 1)
**Attach image:** [`../../docs/assets/blog/fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png)  
**Alt text:** `Timeline chart of a solar-powered AI household from 06:00 to 22:00 across morning ramp, solar peak, cloud transient deferral, and fail-closed nightfall.`

```text
Cloud inference hides watt-hours behind an API key; typical self-hosted setups keep heavy models pinned in VRAM 24/7.

Fluxibri separates interactive chat from deferrable work across the solar curve:
- Morning ramp (~180 W): Jetson CUDA / Hexagon NPU small tier
- Solar noon (~900 W+): RX 7900 XT Q8_0 burst, swarms & dossiers
- Cloud transient or low battery: HTTP 503 + Retry-After, zero silent cloud fallback 2/5
```

---

## Post 3 / 5 — Visibility: `Unlisted` (reply to Post 2)
**Attach image:** [`../../docs/assets/blog/fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png)  
**Alt text:** `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus allowing fast text and single vision while refusing 300 W voice and 900 W batch with retry_after_s.`

```text
Every OpenAI, ACP, or MCP call hits Powergate (:8091) before touching a GPU or NPU.

Verdicts are fail-closed and inspectable via `curl localhost:8091/power`:
- Explicit capability flags (small/large text, vision, voice, batch)
- Exact worker token counts + read-only WarmProbe that never wakes sleeping weights
- Plain-language `system_status` + SQLite checkpoints for paused work 3/5
```

---

## Post 4 / 5 — Visibility: `Unlisted` (reply to Post 3)
**Attach image:** [`../../docs/assets/blog/fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png)  
**Alt text:** `Measured 6-node benchmark chart showing 45.8 tok/s RX 7900 XT ROCm, Mac Metal/MLX, Jetson CUDA, T14s baselines, Pi 5 Tarkh 9.7 tok/s, a 5-host parallel swarm totaling 96.6 tok/s with 0 errors, and Rust control-plane RSS (6.1 MB gate, 0.44-0.55 MiB proxy).`

```text
Live 2026-12-25 numbers across 6 native nodes (no container sprawl):
- RX 7900 XT ROCm Q8_0: 45.8 tok/s (94 ms TTFT, 6 W idle)
- Mac M2 Pro: 26.3 Metal / 22.9 MLX
- Jetson Orin Nano CUDA: 17.8 tok/s (85.1 prefill)
- T14s NPU/CPU baselines: 11.0 / 12.9 tok/s
- Pi 5 Tarkh worker: 9.7 tok/s + Pi 5 AX8850 vision 0.75 s (5 W)

One `model: "swarm"` wave fanned across 5 unique hosts: 96.6 tok/s sum, 0 errors. Rust gate: 6.1 MB RSS; musl proxy: 0.44-0.55 MiB. 4/5
```

---

## Post 5 / 5 — Visibility: `Unlisted` (reply to Post 4)
*(Link preview card renders automatically.)*

```text
You don't need a solar roof or six machines to try it: `make up` boots Powergate on one laptop with a built-in solar signal simulator so you can test morning ramp, passing clouds, and nightfall in 60 seconds.

Canonical essay:
https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/

Repository (MIT, with stdlib Python rollback + 7 Lean 4 suites):
https://github.com/mfahsold/fluxibri_core

#FormalVerification #Lean4 #EdgeAI #SolarPunk 5/5
```
