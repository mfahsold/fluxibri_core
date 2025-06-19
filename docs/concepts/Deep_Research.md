---
title: Deep Research
summary: Planned multi-step research assistant using dynamic retrieval loops.
updated: 2025-07-28
---

# Deep Research

Fluttering like a curious hummingbird, this module dives for facts as your prompts take flight.

"Deep Research" aims to let Fluxibri answer complex questions over several retrieval
steps. Instead of loading context once, the system will request extra snippets while
the LLM generates text. The long term goal mirrors multi-hop searches known from
cloud chatbots but runs fully offline.

## Goals

With wings beating to a steady rhythm, we break tasks into manageable pieces.

- Decompose difficult queries into sub tasks.
- Trigger additional searches via the gRPC backchannel.
- Merge snippets and supply citations for each source.
- Allow optional self-reflection cycles so the LLM can verify its own draft.

## Planned structure

The hummingbird's looping flight patterns inspire this sequence of modules.

1. **Planner** – small Go package that coordinates retrieval steps. The current
   code in `pkg/deepresearch` retrieves from `Retriever` and merges any results
   from the Backchannel. Reranking via **CTX-16** will follow later.
2. **Backchannel** – workers ask the planner for more context during generation.
   The orchestrator already exposes `BackchannelService`; the planner will call it once per sub query and aggregate the results.
3. **Self-reflection loop** – after the first draft the planner can request another
   search if information is missing. This aligns with backlog task **CTX-17**.

### Pseudocode outline

From nest to flower and back, this loop sketches the planner logic.

```go
func MultiStepSearch(q string) (string, error) {
    plan := planner.Split(q)
    for i, step := range plan {
        ctx := retriever.Search(step.Query)
        if backchannel.Enabled() {
            extra := backchannel.Fetch(step.Query)
            ctx.Snippets = append(ctx.Snippets, extra...)
        }
        plan[i].Context = rerank(ctx.Snippets) // CTX-16
    }
    return llm.Generate(plan)
}
```

## Integration points

Every branch feeds back to the hive of data services.

- `pkg/deepresearch` uses the generated gRPC stubs from `proto/fluxibri/orchestrator`.
- The planner runs inside the orchestrator process so it can access Redis and the
  Retriever client.
- Workers enable `ENABLE_BACKCHANNEL` to receive streamed snippets.

## Next steps

Our wings buzz toward the coming milestones.

- Expand `Planner.MultiStepSearch` to issue backchannel requests and wait for
  streamed snippets.
- Add a cross-encoder rerank stage once **CTX-16** lands.
- Document example prompts that demonstrate how the planner iterates.

