---
title: Future Ideas
summary: Research insights on modern approaches to run Go code efficiently
updated: 2025-06-26
---

## Efficient and robust Go code

- **Profile-guided optimization (PGO)** improves runtime. Go 1.22 notes that most programs see 2–14% faster execution when PGO is enabled.
- **Closer GC metadata** in Go 1.22 reduces memory overhead by about 1% and speeds up programs 1–3%.
- **Tune the garbage collector** via the `GOGC` environment variable. Cloudflare shows that adjusting `GOGC` and enabling `GODEBUG=gctrace=1` reveals collection impact.
- **Crypto performance** can jump dramatically with Cloudflare's Go fork, which reports AES‑128‑GCM at over 2 GB/s—about 23× faster than Go 1.4.2.
- **Concurrency mindset** from Effective Go: *Do not communicate by sharing memory; instead, share memory by communicating.*

### Code hygiene to prevent waste

- **Use static analysis**: run `go vet` and [Staticcheck](https://staticcheck.io/) to catch common mistakes early.
- **Format and lint** with `gofmt` or `goimports` so the codebase stays consistent.
- **Close resources** promptly. File handles and network connections leak memory if left open.
- **Pass `context.Context`** into goroutines and cancel them to avoid goroutine leaks.
- **Profile with `pprof`** to track down unexpected allocations or CPU spikes.

## Open questions

- Should Cloudflare's crypto optimisations be integrated or are upstream updates sufficient?
- Is PGO worth the build overhead for all services or only CPU-heavy ones?
- How much can upcoming generational GC shrink resource usage further?
- Investigate whether a tool like r.jina.ai could automate stable citation snippets for blog posts.
