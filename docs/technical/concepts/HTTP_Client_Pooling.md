---
title: Shared HTTP Client
summary: Reuse connections for llama-server and vLLM backends.
updated: 2026-07-12
---

*A nimble hum glides through open sockets.*

vLLM and llama-server both call remote HTTP endpoints for completions and embeddings. By sharing a single `http.Client` we keep connection pools alive and avoid repeated `http.Post` calls.

## Pseudocode

```go
var shared = &http.Client{
    Timeout: 60 * time.Second,
    Transport: &http.Transport{
        MaxIdleConnsPerHost: 2,
    },
}

func postJSON(ctx context.Context, url string, payload any) (*http.Response, error) {
    data, _ := json.Marshal(payload)
    req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
    if err != nil { return nil, err }
    req.Header.Set("Content-Type", "application/json")
    return shared.Do(req)
}
```

## Sketch

```mermaid
flowchart LR
    C[/client pool/]
    V[vLLM]
    L[llama-server]
    V--requests-->C
    L--requests-->C
    C--reused TCP-->Remote
```

**Takeaway:** one client handles all outbound HTTP so our hummingbird streams tokens without extra handshakes.
