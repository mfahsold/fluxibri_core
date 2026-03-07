---
title: "Ragnar`\u0`{=tex}0f6k Benchmark"
updated: 2026-01-09
---

*A humble hummingbird ushers us in.*

# Ragnar`\u0`{=tex}0f6k Benchmark

Fluxibri integrates a minimal wrapper around the
[Ragnar`\u0`{=tex}0f6k](https://arxiv.org/abs/2406.16828) framework. The
benchmark expects a JSONL dataset containing query, answer and
prediction fields.

This benchmark assumes the stack was started via the [Quickstart
section](../../1_tutorials/quickstart_tldr.md).

``` bash
go run ./cmd/ragnarok -dataset path/to/samples.jsonl
```

The tool prints the accuracy across all examples:

    Ragnar\u00f6k benchmark accuracy 0.85 (17/20)

# # Goal of Ragnar`\u0`{=tex}0f6k

Ragnar`\u0`{=tex}0f6k benchmarks retrieval augmented generation systems.
It measures how often a prediction exactly matches the provided answer.
Fluxibri bundles only a minimal local implementation, but the dataset
structure mirrors the full framework.

# # Example dataset

Each line of the JSONL file contains a `query`, the correct `answer`,
and a `prediction` produced by your system:

``` json
{"query":"How tall is Everest?","answer":"8848m","prediction":"8848m"}
{"query":"Capital of France","answer":"Paris","prediction":"Lyon"}
{"query":"First man on the moon","answer":"Neil Armstrong","prediction":"Neil Armstrong"}
```

# # Advantages

-   Quickly measure accuracy to compare different retrieval strategies
-   Easy to extend because the format has only a few fields
-   No external dependencies required for evaluation

# # Disadvantages

-   Small datasets may not fully reflect real user behaviour
-   Exact match accuracy does not capture the quality of complex answers
-   Results depend heavily on the chosen examples

# # Ragnarök comparison

This approach from [Ragnarök](https://arxiv.org/abs/2406.16828) provides
several advantages over smaller test scripts or frameworks like
**RAGAs** or the LangChain benchmarks:

-   Unified metrics and a reproducible format make it easy to compare
    with the published baselines.

-   Providing MS MARCO V2.1 as a standardised collection lets you start
    experiments without gathering your own data.

-   An optional web UI simplifies crowd benchmarks and evaluating custom
    examples.
