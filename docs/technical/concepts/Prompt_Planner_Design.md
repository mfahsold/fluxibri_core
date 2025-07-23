---
title: Prompt Planner Design
summary: Coordinating multi-tier prompts and dynamic parameters.
updated: 2027-08-15
---

# Prompt Planner Design

*A curious hummingbird hovers between tasks, stitching prompts into a single flight.*

## Overview

Fluxibri currently runs a single-shot prompt flow. This document sketches how a dedicated **Prompt Planner** can orchestrate multiple tiers such as Planner, Draft, Critic, Refiner and Auditor. The planner will live inside the orchestrator process and expose a simple API to execute a prompt set.

## Finite State Machine

Each tier is treated as a state in a small FSM. The planner fills a template, calls the LLM via gRPC and stores the response before moving to the next state. Retrieval and auditing steps are optional flags on each tier.

```go
// Tier contains the template and behaviour for one stage.
type Tier struct {
    Template string
    Role     string
    UseRAG   bool
    Audit    bool
}

// Planner drives tiers through the worker service.
func (p *Planner) Run(ctx context.Context, tiers []Tier) (string, error) {
    var ans string
    for i, t := range tiers {
        q := fillTemplate(t.Template, ans)
        if t.UseRAG {
            docs, _ := p.Search.MultiStep(ctx, q, 4)
            q = attach(docs, q)
        }
        out, err := p.Worker.Generate(ctx, &pb.GenerateRequest{
            Prompt:     q,
            Role:       t.Role,
            Temperature: p.Temp,
        })
        if err != nil {
            return "", err
        }
        ans = out.GetText()
        if t.Audit {
            p.AuditStore.Save(i, ans)
        }
    }
    return ans, nil
}
```

## Parameter Injection

The gRPC `GenerateRequest` already includes fields like `temperature`, `max_tokens` and `output_format`. The orchestrator should forward these directly from user requests. A small helper can read defaults from the template YAML and override them when the client specifies custom values.

```go
func buildRequest(base TemplateParams, user *pb.GenerateRequest) *pb.GenerateRequest {
    req := &pb.GenerateRequest{Prompt: base.Prompt, Role: base.Role}
    if user != nil {
        if user.Temperature != 0 { req.Temperature = user.Temperature }
        if user.MaxTokens != 0 { req.MaxTokens = user.MaxTokens }
        if user.OutputFormat != "" { req.OutputFormat = user.OutputFormat }
    } else {
        req.Temperature = base.Temperature
        req.MaxTokens = base.MaxTokens
        req.OutputFormat = base.OutputFormat
    }
    return req
}
```

## Template Storage

Prompt sets live in versioned YAML files. Each tier lists its template, role and default parameters. The planner loads the YAML at startup so updates require no code change.

```yaml
- name: draft
  role: "Draft Author"
  template: "{{.Prev}}"
  temperature: 0.6
- name: critic
  role: "Critic"
  template: "Please review: {{.Prev}}"
  temperature: 0.25
  audit: true
```

## Takeaway

By structuring prompts as YAML tiers and respecting runtime parameters, the planner keeps Fluxibri flexible while enabling complex multi-step reasoning.
## Branching and Parallelism
*The hummingbird splits its path yet stays on course.*

The planner can run multiple tier sequences concurrently using `errgroup`. Each branch processes its own draft → critic → refine cycle. A scoring function then selects the strongest branch, or merges partial answers. This mode activates via `--strategy parallel` and keeps metrics per branch.


## Implementation Steps
*A quick flutter maps our flight path toward multi-tier prompts.*

1. Parse YAML templates from `prompts/` at startup and register each tier.
2. Wrap existing retrieval and worker calls into `PlannerFSM` with sequential execution.
3. Inject user parameters with `buildRequest` so CLI overrides take effect.
4. Expose `--temperature`, `--output-format` and `--role` flags in `fluxibri generate`.
5. Add optional `--interactive` mode to confirm or edit each tier result.
6. Emit per-tier traces via OpenTelemetry and store audits in Redis.
7. Prototype `--strategy parallel` to run branches with errgroup and merge results via a scoring callback.

## Fallback Worker Routing
*When GPUs rest, our bird visits a CPU nest.*

A small helper picks the best worker based on queue depth. If all GPU workers
are busy, the planner sends the request to a CPU worker instead.

The orchestrator scheduler now implements this logic using the workers'
active job count. When every GPU node runs at least five jobs, a CPU node is
selected automatically.

```go
func pickWorker(ctx context.Context, class string) (pb.LLMServiceClient, error) {
    w, err := registry.NextIdle(class)
    if err == nil && w.QueueDepth < 5 {
        return w.Client, nil
    }
    cw, err := registry.NextIdle("cpu")
    return cw.Client, err
}
```

## Plugin Template Hooks
*New nectar flows when hooks shape each prompt.*

The planner can load plug-ins that tweak templates before execution.

```go
type TemplateHook interface {
    Transform(t *PromptTier, state map[string]string) error
}

func (p *Planner) applyHooks(t PromptTier, s map[string]string) PromptTier {
    for _, h := range p.hooks {
        _ = h.Transform(&t, s)
    }
    return t
}
```

## Takeaway

These milestones guide the planner from concept to working feature while keeping the design modular.
