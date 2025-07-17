---
title: APIFetcher Service
summary: Central gRPC service to perform outbound API requests.
updated: 2025-08-01
---

*A nimble hummingbird fetches updates from afar.*

The **APIFetcher** component encapsulates HTTP requests on behalf of other
Fluxibri services. Workers call the `APIFetcher.Fetch` RPC with a URL and
optional headers. The orchestrator performs the request and returns the
response body plus status code.
The orchestrator exposes this RPC alongside others described in [Orchestrator overview](../guides/Orchestrator.md).

Centralizing outbound traffic keeps the network surface small and allows future
filtering or rate limiting. The current implementation supports simple GET
requests but accepts a custom method and header map for flexibility.

Responses may be cached in Redis for a configurable time-to-live. Set
`--cache-ttl` when launching the standalone server to enable this store.
Workers then receive identical bodies straight from Redis if the entry
has not expired.

Example proto definition:

```proto
service APIFetcher {
  rpc Fetch(APICallRequest) returns (APICallResponse);
}
```

This service lays the groundwork for automated web searches or scheduled data
imports described in [FutureIdeas](../../FutureIdeas.md). External APIs can deliver
fresh documents which are then stored in `CTX_DOC_DIR` for indexing.

For stable citations or offline text processing the response can be piped
through `lynx -dump` to strip HTML markup. Integrating `lynx` with the
`APIFetcher` keeps network access and content extraction in one place.

*Takeaway: centralising API fetches keeps our network footprint small and caching simple.*
