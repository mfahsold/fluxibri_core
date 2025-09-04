---
title: Metrics & Privacy
summary: Scoreboard for KPIs and the default privacy posture.
updated: 2025-09-04
---

*A small hummingbird counts each beat, then guards the nest.*

## Scoreboard
- Recall@10: [fill from latest benchmark]
- F1@10: [fill from latest benchmark]
- P90 latency (ask→answer): [ms]
- Tokens/Joule (delta vs. baseline): [%]
- Energy per token (standard model): [J/token]
- Renewable‑usage ratio (last 7 days): [local kWh / total kWh]
- Last updated: [YYYY‑MM‑DD]

## How we measure
- Benchmarks: `go test -tags benchmark ./...` runs retrieval and inference benches on a mini‑corpus (HotpotQA/NQ/MS MARCO subsets). Results export to `benchmarks/latest.json`.
- Prometheus: Orchestrator/workers export latency and energy samples; a tiny summariser writes deltas to `metrics/tpj.json`.
- Hardware notes: Every published metric carries CPU/GPU, RAM and model details.

Open calibrations
- Sampling cadence: validate 100–250 ms NVML/rapl intervals vs. workload burstiness; document aliasing risks.
- CPU inclusion: specify method for combining CPU+GPU energy; provide fallback rules and error bounds.
- Token boundaries: unify counting rules (whitespace, BOS/EOS) to keep TPJ comparable across workers.

## Publishing rules
- Claims gating (PRD): publish energy claims only when Tokens/Joule ≥ 30% over local baseline and energy ≤ 3 J/token for the standard model.
- Always include dataset + hardware footnotes and the “last updated” date.
- Keep “strictly local” as default in copy; plugins remain opt‑in and clearly labelled.

## Privacy defaults
- Local‑first: inference and retrieval run locally by default; optional plugins are opt‑in.
- TLS & secrets: enable TLS for gRPC/HTTP; store secrets in `.env`/secret store; never commit secrets.
- Logs: structured logs omit PII by default; rotation is enabled; optional “Erase” API removes chat logs on request.

Takeaway: One glance shows quality, speed and efficiency while the defaults keep your data local and private.
