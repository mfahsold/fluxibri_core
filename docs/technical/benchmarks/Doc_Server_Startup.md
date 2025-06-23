---
title: Doc Server Startup
summary: Benchmark of Markdown parsing before and after parallel loading.
updated: 2026-06-23
---

# Doc Server Startup

A tiny hum carries the server aloft, so we timed how long it takes to spread its wings.

## Benchmark results

| Version | ns/op | allocs |
| ------- | ----- | ------ |
| sequential | 227911 | 591 |
| concurrent | 426239 | 604 |

The sequential implementation remains faster on this machine, so the hummingbird lands with a simpler approach. Future runs may differ on slower disks.

**Takeaway:** concurrency adds overhead for our small docs set; keep an eye on the numbers as the collection grows.
