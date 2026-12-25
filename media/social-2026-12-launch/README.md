# Fluxibri Social & Media Kit — "When Your AI Follows the Sun"

Ready-to-publish editorial package derived from the canonical Fluxibri product & architecture essay, refreshed on **2026-12-25** for the **6-node heterogeneous fleet** (including `fluxibri-server` RX 7900 XT ROCm 7.2.4 and dedicated `pi-worker` Tarkh v2.4.1).

## Canonical URLs

- **Canonical Full Article (GitHub Pages):** `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`
- **Canonical Source Markdown:** [../../docs/blog/solar-aware-local-ai.md](../../docs/blog/solar-aware-local-ai.md)
- **GitHub Repository (MIT):** `https://github.com/mfahsold/fluxibri_core`
- **Documentation Home:** `https://mfahsold.github.io/fluxibri_core/`

## Visual Media Assets (1600×900 PNG, 16:9)

All four high-resolution PNG cards live in [`docs/assets/blog/`](../../docs/assets/blog/) and are sized cleanly for Medium headers, X/Twitter large image cards, Mastodon attachments, and Bluesky 16:9 embeds:

| # | File | Recommended Placement | Suggested Alt Text (Accessibility) |
|---|---|---|---|
| 1 | [`fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png) | Medium cover image · Post 1 of X / Mastodon / Bluesky threads | `Fluxibri 6-node architecture diagram: solar and battery telemetry plus OpenAI, Voice, ACP, and MCP clients feed Powergate (:8091, Rust authority with 6.1 MB peak RSS and 3,768 rps), which checks energy budgets, 7 Lean 4 proof suites, context fit, and read-only WarmProbes before routing to fluxibri-server (Ryzen 7 7800X3D + RX 7900 XT 20 GiB ROCm 7.2.4), Mac M2 Pro (MLX/Metal/MFLUX/PxlTshirt/Sand3D), ThinkPad T14s (Hexagon HTP v73 NPU + Oryon CPU), Jetson Orin Nano (CUDA), Raspberry Pi 5 Edge I/O (AX8850 vision + room voice), and a dedicated Raspberry Pi 5 Tarkh v2.4.1 worker.` |
| 2 | [`fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png) | Medium Section 1 · Post 2 of X / Mastodon / Bluesky threads | `Timeline chart of a solar-powered AI household from 06:00 to 22:00 showing PV generation and household load curves across four phases: 08:00 morning ramp (small tier on Jetson/NPU), 12:00 solar peak (full fleet + batch queue), 13:20 cloud transient (graceful 503 deferral at durable checkpoint), and 20:30 nightfall (fail-closed battery guard).` |
| 3 | [`fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png) | Medium Section 2 · Post 3 or 4 of X / Mastodon / Bluesky threads | `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus: interactive small text and single vision turns are allowed, continuous 300 W voice and 900 W background batch jobs return explicit refusals with retry_after_s, alongside explainable gate.request logs and passing Lean 4 proof checks.` |
| 4 | [`fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png) | Medium Section 3 · Benchmark post in X / Mastodon / Bluesky threads | `Measured 6-node benchmark card from 2026-12-25: decode throughput bars for fluxibri-server RX 7900 XT Gemma 4 12B Q8_0 (45.8 tok/s, 94 ms TTFT, 6 W idle), Mac M2 Pro SmolSwarm-9B Metal (26.3 tok/s) and Gemma 4 12B MLX (22.9 tok/s), Jetson Orin Nano CUDA (17.8 tok/s), ThinkPad T14s clean-RAM baselines (12.9 tok/s 35B MoE, 11.0 tok/s 4B Hexagon NPU), and dedicated Pi 5 Worker Tarkh v2.4.1 (9.7 tok/s), alongside a live 5-host parallel swarm wave totaling 96.6 tok/s across 5 unique physical hosts with zero errors, plus Rust control-plane footprints (6.1 MB gate RSS, 0.44-0.55 MiB static musl proxy, 528 KiB AX8850 vision RSS).` |
| 5 | [`social-card.png`](../../docs/assets/social-card.png) | Default OpenGraph fallback (1200×630) | `Fluxibri — solar-aware AI on your own hardware.` |

## Channel Deliverables in This Folder

1. **[`medium-article.md`](medium-article.md)** — Import/paste-ready Medium story with subtitle, 5 Medium tags, canonical URL setting instructions (to preserve SEO authority on GitHub Pages), and image upload markers with alt text.
2. **[`x-thread.md`](x-thread.md)** — 7-post linked X (Twitter) launch thread (every post verified ≤ 280 characters) + standalone single-post option.
3. **[`mastodon-thread.md`](mastodon-thread.md)** — 5-post linked Fediverse / Mastodon thread (every post verified ≤ 500 characters) with Post 1 `Public` / Posts 2–5 `Unlisted` etiquette and CamelCase hashtags.
4. **[`bluesky-thread.md`](bluesky-thread.md)** — 6-post linked Bluesky thread (every post verified ≤ 300 graphemes).

## Recommended Cross-Posting Sequence

1. **Push `main`** so GitHub Actions (`pages.yml`) publishes the updated `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`.
2. **Coordinate shared accounts** (`@mfahsold` on Medium, X, Mastodon, Bluesky): space Fluxibri posts cleanly alongside Lixity editorial posts so followers get a clear narrative on each account.
3. **Publish on Medium** with **Story Settings → Advanced Settings → Customize Canonical Link** set to `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`.
4. **Post the X, Mastodon, and Bluesky threads** with exact alt text copied from this README, then record verified live URLs (following Lixity's `sync-publications` / `record_publication` pattern).
