---
title: FluxiCollab
summary: Lightweight message hub for worker coordination.
updated: 2026-11-30
---

*A bright hum echoes across the network.*

FluxiCollab lets workers share short text updates without a full message queue. Each client subscribes with a unique ID and receives every broadcast.

## Overview

The package exposes a `Hub` that manages subscribers:

- `Subscribe(id)` returns a channel and a cleanup function.
- `Broadcast(msg)` sends a message to all current listeners.
- `Subscribers()` reports how many clients are connected.

Wrap the hub in gRPC, REST or WebSocket handlers to suit your infrastructure.

## Takeaway

Use FluxiCollab when you need a quick way for local workers to coordinate tasks.
