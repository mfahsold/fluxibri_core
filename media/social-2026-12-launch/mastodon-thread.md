# Mastodon / Fediverse Launch Thread (5 Linked Posts)

> **Character Budget & Fediverse Etiquette:** Every post below is verified under **500 characters** (standard Mastodon instance limit). Uses **Post 1 Public + Posts 2–5 Unlisted** (standard Fediverse threading etiquette so timelines aren't flooded), **CamelCase hashtags** for screen-reader accessibility, and complete image alt texts.

---

## Post 1 / 5 — Visibility: `Public`
**Attach image:** [`../../docs/assets/blog/fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png)  
**Alt text:** `Fluxibri architecture diagram: solar and battery telemetry plus OpenAI/ACP/MCP clients feed Powergate (:8091, Rust authority), which checks energy budgets, Lean 4 fleet proofs, context fit, and read-only WarmProbes before routing to Mac Apple Silicon MLX, NVIDIA Jetson CUDA, Snapdragon ThinkPad Hexagon NPU, and Raspberry Pi 5 workers.`

```text
What happens when your local AI runtime treats rooftop solar surplus and home battery state-of-charge as first-class scheduling constraints instead of assuming infinite power?

We wrote up the architecture & product vision behind Fluxibri — an MIT-licensed, loopback-only local AI fleet across Apple Silicon, Jetson, Snapdragon NPU & Raspberry Pi 5:

https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/

#LocalAI #SolarEnergy #RustLang #SelfHosted #OpenSource 1/5
```

---

## Post 2 / 5 — Visibility: `Unlisted` (reply to Post 1)
**Attach image:** [`../../docs/assets/blog/fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png)  
**Alt text:** `Timeline chart of a solar-powered AI household from 06:00 to 22:00 showing PV generation and household load curves across four phases: 08:00 morning ramp (small tier on Jetson/NPU), 12:00 solar peak (full fleet + batch queue), 13:20 cloud transient (graceful 503 deferral at durable checkpoint), and 20:30 nightfall (fail-closed battery guard).`

```text
Cloud inference hides watt-hours behind an API key; conventional self-hosted setups often keep heavy models pinned in VRAM 24/7.

Fluxibri separates interactive chat from deferrable work across the solar curve:
- Morning ramp (~180 W): small tier on low-watt Jetson / Hexagon NPU
- Solar noon (~900 W+): deep coding swarms & queued research dossiers
- Cloud transient or low battery: HTTP 503 + Retry-After, zero silent cloud fallback 2/5
```

---

## Post 3 / 5 — Visibility: `Unlisted` (reply to Post 2)
**Attach image:** [`../../docs/assets/blog/fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png)  
**Alt text:** `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus: interactive small text (gemma4-e2b) and single vision turns are allowed, continuous 300 W voice and 900 W background batch jobs return explicit refusals with retry_after_s, alongside explainable gate.request logs and passing Lean 4 proof checks.`

```text
Every OpenAI, ACP, or MCP request hits Powergate (:8091) before touching a GPU or NPU.

Verdicts are fail-closed and inspectable via `curl localhost:8091/power`:
- Explicit capability flags (small/medium/large text, vision, voice, batch)
- Dynamic routing scores capability, context fit, latency tier & a read-only WarmProbe that checks idle workers without waking sleeping models
- SQLite checkpoints let paused dossiers & Git-worktree tasks resume cleanly 3/5
```

---

## Post 4 / 5 — Visibility: `Unlisted` (reply to Post 3)
**Attach image:** [`../../docs/assets/blog/fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png)  
**Alt text:** `Benchmark summary across four native workers (Mac M2 Pro MLX 0.61s first token, Jetson Orin Nano CUDA 0.095s first token at ~33 tok/s, ThinkPad T14s Hexagon NPU 45.2 tok/s, Raspberry Pi 5 sanoTTS 0.524s and AX8850 vision 0.755s) plus Rust vs Python control-plane bars showing 6.1 MB vs 26.1 MB Powergate RSS, 1.7 MiB vs 19.3 MiB standby proxy RSS, and 3,768 rps /power throughput.`

```text
Two engineering bets kept the runtime honest:

1. Native silicon over container lowest-common-denominator: Mac M2 Pro (Unsloth MLX, 0.61s TTFT), Jetson Orin Nano (CUDA, 0.095s TTFT), ThinkPad T14s (Hexagon NPU, 45.2 tok/s!) & Pi 5 (sanoTTS 0.52s + AX8850 vision).
2. Rust control plane + Lean 4 proofs: Powergate takes 6.1 MB RSS (3,768 rps), the idle worker proxy takes 1.7 MiB RSS (11x smaller than Python), and 7 Lean 4 suites prove RAM & budget invariants. 4/5
```

---

## Post 5 / 5 — Visibility: `Unlisted` (reply to Post 4)
*(Link preview card renders automatically.)*

```text
You don't need a solar roof or four machines to try it: `make up` boots Powergate on one laptop with a built-in solar signal simulator so you can test morning ramp, passing clouds, and nightfall in 60 seconds.

Canonical essay:
https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/

Repository (MIT, with stdlib Python rollback kept alongside Rust):
https://github.com/mfahsold/fluxibri_core

#FormalVerification #Lean4 #EdgeAI #SolarPunk 5/5
```
