---
title: Deep Research
summary: Planned multi-step research assistant using dynamic retrieval loops.
updated: 2025-07-27
---

# Deep Research

"Deep Research" aims to let Fluxibri answer complex questions over several retrieval
steps. Instead of loading context once, the system will request extra snippets while
the LLM generates text. The long term goal mirrors multi-hop searches known from
cloud chatbots but runs fully offline.

## Goals

- Decompose difficult queries into sub tasks.
- Trigger additional searches via the gRPC backchannel.
- Merge snippets and supply citations for each source.
- Allow optional self-reflection cycles so the LLM can verify its own draft.

## Planned structure

1. **Planner** – small Go package that coordinates retrieval steps. The initial stub
   lives in `pkg/deepresearch` and currently forwards a query to the existing
   `Retriever` service. Future versions will incorporate the Backchannel and
   reranking from **CTX-16**.
2. **Backchannel** – workers ask the planner for more context during generation.
   The orchestrator already exposes `BackchannelService`; the planner will call it
   once per sub query and aggregate the results.
3. **Self-reflection loop** – after the first draft the planner can request another
   search if information is missing. This aligns with backlog task **CTX-17**.

## Integration points

- `pkg/deepresearch` uses the generated gRPC stubs from `proto/fluxibri/orchestrator`.
- The planner runs inside the orchestrator process so it can access Redis and the
  Retriever client.
- Workers enable `ENABLE_BACKCHANNEL` to receive streamed snippets.

## Next steps


- The planner now issues a single backchannel request whenever a `Backclient` is
  available. Looping and reranking will follow once **CTX-16** and **CTX-17**
  land.
- When **CTX-16** lands the planner reranks snippets with a small cross-encoder.

- Document example prompts that demonstrate how the planner iterates.

## Pseudocode sketch

*A small code fragment flutters by to illustrate the idea.*

```go
func (p *Planner) Answer(ctx context.Context, q string, k int) (string, error) {
    docs, err := p.MultiStepSearch(ctx, "job-"+uuid.NewString(), q, int32(k))
    if err != nil { return "", err }
    prompt := attachDocs(q, docs)
    out, err := p.Worker.Generate(ctx, &pb.GenerateRequest{Prompt: prompt})
    if err != nil { return "", err }
    ans := out.GetText()
    if p.NeedsMore(ans) {
        follow := refineQuery(q, ans)
        return p.Answer(ctx, follow, k)
    }
    return ans, nil
}
```

These steps set the stage for deeper research experiments.

