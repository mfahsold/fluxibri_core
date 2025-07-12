---
title: Prompt2Answer Pipeline
summary: Multi-node flow from prompt to answer with memvid retrieval.
updated: 2026-10-10
---

*A swift hover links every node in our flock.*

The orchestrator accepts a prompt and turns it into an embedding. A quick memvid search adds the top matches as context. It then looks up idle workers in Redis, filtered by `modelClass`, and dispatches the job via gRPC. Each worker registers itself with fields like:

```bash
HSET nodes:<id> status idle modelClass gemma addr 127.0.0.2
EXPIRE nodes:<id> 30
```

Workers refresh the TTL every few seconds so offline nodes vanish naturally. The chosen worker loads its model, mixes any LoRA adapter and streams tokens back. For offline mode the orchestrator can instead push jobs onto a Redis channel.

```mermaid
sequenceDiagram
    participant Client
    participant Orchestrator
    participant Redis
    participant Worker
    Client->>Orchestrator: prompt
    Orchestrator->>Redis: search context
    Orchestrator->>Worker: gRPC request
    Worker-->>Redis: heartbeat
    Worker-->>Orchestrator: answer
    Orchestrator-->>Client: reply
```

*Takeaway: heartbeats keep the roster fresh while memvid ensures fast context retrieval.*

## Implementation Sketch

The snippets below outline a basic Go setup. Error handling is trimmed for brevity.

```go
func handlePrompt(p Prompt) (string, error) {
    emb := embedModel.Encode(p.Text)
    hits := memvid.Search(emb, 5)
    ctx := joinChunks(hits)

    ws := GetIdleWorkers(p.ModelClass)
    w := chooseWorker(ws)
    model := w.model
    if p.UseLoRA {
        model = lora.MetaMix(w.model, p.LoraAdapter)
    }
    resp, err := callWorkerRPC(w.addr, p.Text, ctx, model)
    if err != nil {
        markWorkerFailed(w.id)
        return retryWithAnotherWorker(p)
    }
    return resp.Answer, nil
}

func startWorker(id, class string) {
    redis.HSet("nodes:"+id, map[string]string{
        "status":     "idle",
        "modelClass": class,
        "address":    localAddr,
    })
    go heartbeat(id)
    srv := grpc.NewServer()
    RegisterLLMServiceServer(srv, &LLMService{model: loadModel(class)})
    srv.Serve(listener)
}

func heartbeat(id string) {
    for range time.Tick(5 * time.Second) {
        redis.SetEX("node:"+id+":hb", 10*time.Second, "OK")
    }
}
```

```go
// fallback when direct RPC is unavailable
func dispatchViaPubSub(rdb *redis.Client, ch string, req *LLMRequest) error {
    data, _ := json.Marshal(req)
    return rdb.Publish(ctx, ch, data).Err()
}

// chooses the least loaded idle worker for a model class
func chooseWorker(ws []Worker, class string) Worker {
    var best Worker
    for _, w := range ws {
        if w.ModelClass != class || w.Status != "idle" {
            continue
        }
        if best.ID == "" || w.Active < best.Active {
            best = w
        }
    }
    return best
}
```

*Takeaway: pub/sub fallback and load-aware selection keep the flock resilient.*


