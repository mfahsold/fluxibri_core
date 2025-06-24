---
title: Plugin Architecture
summary: How connectors and worker types register with the orchestrator.
updated: 2025-08-30
---

# Plugin Architecture

*A curious hummingbird darts between plugins, eager to try every new feeder.*

Fluxibri's orchestrator exposes simple hooks so additional connectors and worker types can join the swarm without modifying core code. Each plugin registers itself during `init()` and is discovered at startup.

## Connector registration

Connectors are lightweight modules that fetch or transform external data. They implement `RegisterConnector(name string, fn ConnectorFunc)` from `pkg/connector`:

```go
func init() {
    connector.Register("rss", NewRSSConnector)
}
```

The orchestrator stores a map of available connectors and invokes them when a job references the matching name. Connectors may run within the orchestrator process or as separate gRPC services.

## Worker registration

Worker binaries announce themselves via the [Node Registry](../guides/NodeRegistry.md). Each worker sends a `RegisterNode` request and maintains a heartbeat:

```go
nr.RegisterNode(ctx, &pb.RegisterNodeRequest{Name: name, Ip: ip})
workerutil.StartHeartbeat(ctx, nr, name, 30*time.Second)
```

Different worker types—micro, small, big—share the same registration flow. The orchestrator selects a node based on the scheduler and energy manager settings.

## Takeaway

Plugins keep the hummingbird agile. By registering connectors and workers dynamically, Fluxibri can grow new capabilities without rebuilding the core.

