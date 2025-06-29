---
title: Model Metrics
summary: Measure response time, power usage and answer quality per model.
updated: 2026-07-11
---

*A swift flutter reveals the strength of each feather.*

Tracking how long a model takes to answer, how much energy it consumes and how accurate the response is helps the orchestrator pick the best tool. The plan below sketches a small collector service.

## Pseudocode

```go
// MetricRecord represents one completed prompt.
type MetricRecord struct {
    Model     string
    Duration  time.Duration
    Energy_mJ float64
    Tokens    int
    Quality   float64
}

func measureAnswer(m WorkerModel, prompt string) (MetricRecord, error) {
    startE := energy.MilliJoule()
    start := time.Now()
    ans, err := m.Generate(prompt)
    if err != nil {
        return MetricRecord{}, err
    }
    q := ragnarok.Score(prompt, ans)
    record := MetricRecord{
        Model:     m.Name(),
        Duration:  time.Since(start),
        Energy_mJ: energy.MilliJoule() - startE,
        Tokens:    len(tokenize(ans)),
        Quality:   q,
    }
    metrics.Save(record)
    return record, nil
}
```

## FluxMetrics integration

```go
// Interceptor wraps the Generate RPC so every request records energy usage.
func FluxInterceptor(next pb.LLMServiceClient) pb.LLMServiceClient {
    return client{next: next}
}

type client struct{ next pb.LLMServiceClient }

func (c client) Generate(ctx context.Context, in *pb.GenerateRequest, opts ...grpc.CallOption) (*pb.GenerateReply, error) {
    startE := energy.MilliJoule()
    start := time.Now()
    out, err := c.next.Generate(ctx, in, opts...)
    rec := MetricRecord{
        Model:     in.GetModel(),
        Duration:  time.Since(start),
        Energy_mJ: energy.MilliJoule() - startE,
        Tokens:    len(out.GetTokens()),
    }
    metrics.Save(rec)
    return out, err
}
```

Existing projects like [RAPL Measurement Workflows](https://github.com/CRC-FONDA/RAPL_measurement_workflows) and the [Minimal RAPL Tool](https://github.com/TheElectronWill/cpu-energy-consumption-comparative-analysis) demonstrate reliable CPU power readings via Intel RAPL.

**Takeaway:** consistent metrics let us compare models and schedule the most efficient worker for each job.
