# Fluxibri Social & Media Kit — "When Your AI Follows the Sun"

Ready-to-publish editorial package derived from the canonical Fluxibri product & architecture essay.

## Canonical URLs

- **Canonical Full Article (GitHub Pages):** `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`
- **Canonical Source Markdown:** [../../docs/blog/solar-aware-local-ai.md](../../docs/blog/solar-aware-local-ai.md)
- **GitHub Repository (MIT):** `https://github.com/mfahsold/fluxibri_core`
- **Documentation Home:** `https://mfahsold.github.io/fluxibri_core/`

## Visual Media Assets (1600×900 PNG, 16:9)

All four high-resolution PNG cards live in [`docs/assets/blog/`](../../docs/assets/blog/) and are sized cleanly for Medium headers, X/Twitter large image cards, Mastodon attachments, and Bluesky 16:9 embeds:

| # | File | Recommended Placement | Suggested Alt Text (Accessibility) |
|---|---|---|---|
| 1 | [`fluxibri-vision-hero.png`](../../docs/assets/blog/fluxibri-vision-hero.png) | Medium cover image · Post 1 of X / Mastodon / Bluesky threads | `Fluxibri architecture diagram: solar and battery telemetry plus OpenAI/ACP/MCP clients feed Powergate (:8091, Rust authority), which checks energy budgets, Lean 4 fleet proofs, context fit, and read-only WarmProbes before routing to Mac Apple Silicon MLX, NVIDIA Jetson CUDA, Snapdragon ThinkPad Hexagon NPU, and Raspberry Pi 5 workers.` |
| 2 | [`fluxibri-solar-day-decisions.png`](../../docs/assets/blog/fluxibri-solar-day-decisions.png) | Medium Section 1 · Post 2 of X / Mastodon / Bluesky threads | `Timeline chart of a solar-powered AI household from 06:00 to 22:00 showing PV generation and household load curves across four phases: 08:00 morning ramp (small tier on Jetson/NPU), 12:00 solar peak (full fleet + batch queue), 13:20 cloud transient (graceful 503 deferral at durable checkpoint), and 20:30 nightfall (fail-closed battery guard).` |
| 3 | [`fluxibri-powergate-verdict.png`](../../docs/assets/blog/fluxibri-powergate-verdict.png) | Medium Section 2 · Post 3 or 4 of X / Mastodon / Bluesky threads | `Live terminal capture of Powergate (:8091) at 182.7 W solar surplus: interactive small text (gemma4-e2b) and single vision turns are allowed, continuous 300 W voice and 900 W background batch jobs return explicit refusals with retry_after_s, alongside explainable gate.request logs and passing Lean 4 proof checks.` |
| 4 | [`fluxibri-fleet-benchmarks.png`](../../docs/assets/blog/fluxibri-fleet-benchmarks.png) | Medium Section 3 · Benchmark post in X / Mastodon / Bluesky threads | `Benchmark summary across four native workers (Mac M2 Pro MLX 0.61s first token, Jetson Orin Nano CUDA 0.095s first token at ~33 tok/s, ThinkPad T14s Hexagon NPU 45.2 tok/s, Raspberry Pi 5 sanoTTS 0.524s and AX8850 vision 0.755s) plus Rust vs Python control-plane bars showing 6.1 MB vs 26.1 MB Powergate RSS, 1.7 MiB vs 19.3 MiB standby proxy RSS, and 3,768 rps /power throughput.` |
| 5 | [`social-card.png`](../../docs/assets/social-card.png) | Default OpenGraph fallback (1200×630) | `Fluxibri — solar-aware AI on your own hardware.` |

## Channel Deliverables in This Folder

1. **[`medium-article.md`](medium-article.md)** — Import/paste-ready Medium story with subtitle, 5 Medium tags, canonical URL setting instructions (to preserve SEO authority on GitHub Pages), image upload markers with alt text, and Medium-compatible ASCII/code blocks (since Medium does not render Mermaid natively).
2. **[`x-thread.md`](x-thread.md)** — 7-post linked X (Twitter) launch thread (every post strictly verified ≤ 280 characters) + a standalone single-post option, paired with exact media attachments and alt texts.
3. **[`mastodon-thread.md`](mastodon-thread.md)** — 5-post linked Fediverse / Mastodon thread (each post verified ≤ 500 characters) tailored for the open-source, self-hosting, Rust, and formal-verification community, with CamelCase `#SolarPunk` / `#LocalAI` hashtags and alt text.
4. **[`bluesky-thread.md`](bluesky-thread.md)** — 6-post linked Bluesky thread (every post strictly verified ≤ 300 graphemes) with clean link-card and image pairings.

## Recommended Cross-Posting Sequence

1. **Push `main`** so GitHub Actions (`pages.yml`) publishes `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`.
2. **Publish on Medium** using **Story Settings → Advanced Settings → Customize Canonical Link** set to `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`.
3. **Post the X, Mastodon, and Bluesky threads**, linking Post 1 or the final CTA post to the canonical GitHub Pages essay (and optionally cross-linking the Medium mirror in a reply for Medium readers).
