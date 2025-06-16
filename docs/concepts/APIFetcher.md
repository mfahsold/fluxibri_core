---
title: APIFetcher Service
summary: Central gRPC service to perform outbound API requests.
updated: 2025-07-09
---

The **APIFetcher** component encapsulates HTTP requests on behalf of other
Fluxibri services. Workers call the `APIFetcher.Fetch` RPC with a URL and
optional headers. The orchestrator performs the request and returns the
response body plus status code.

Centralizing outbound traffic keeps the network surface small and allows future
filtering or rate limiting. The current implementation supports simple GET
requests but accepts a custom method and header map for flexibility.

Example proto definition:

```proto
service APIFetcher {
  rpc Fetch(APICallRequest) returns (APICallResponse);
}
```

This service lays the groundwork for automated web searches or scheduled data
imports described in [FutureIdeas](../FutureIdeas.md). External APIs can deliver
fresh documents which are then stored in `CTX_DOC_DIR` for indexing.
