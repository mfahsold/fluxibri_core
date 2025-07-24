---
title: Distance Metric Evaluation
summary: Quick benchmark comparing COSINE and L2 retrieval.
updated: 2025-08-30
---

*A gentle hover finds the best angle.* We ran the new `memvid` HNSW index with both distance metrics.
A tiny two-vector test shows COSINE retrieves the correct neighbour when magnitudes differ, while L2 prefers the shorter vector.

**Takeaway:** COSINE distance better reflects semantic similarity for our embeddings, so the default index now uses it.
