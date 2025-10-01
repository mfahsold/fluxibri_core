---
title: Redis Streams with go-redis
summary: This guide has been consolidated into the Redis Configuration Guide.
updated: 2025-10-01
---

# Redis Streams → Redis Configuration Guide

**This document has been merged into the comprehensive [Redis Configuration Guide](../guides/Redis_Configuration.md).**

## Quick Links

- **Full Redis Guide**: [Redis_Configuration.md](../guides/Redis_Configuration.md)
- **Redis Streams Section**: [Redis_Configuration.md#redis-streams](../guides/Redis_Configuration.md#redis-streams)
- **Auto-Reclaim Pattern**: [Redis_Configuration.md#auto-reclaim-pattern](../guides/Redis_Configuration.md#auto-reclaim-pattern)
- **Stream Configuration**: [Redis_Configuration.md#stream-configuration](../guides/Redis_Configuration.md#stream-configuration)

Redis Streams let workers claim tasks with consumer groups. When a worker crashes before acknowledging an entry, the message remains pending. We use `XAutoClaim` to automatically fetch entries idle longer than a threshold so another consumer can retry them.

```go
res, next, err := rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
    Stream:   "jobs",
    Group:    "workers",
    Consumer: "reclaimer-1",
    MinIdle:  5 * time.Minute,
    Start:    "0-0",
}).Result()
if err != nil {
    log.Fatalf("auto-claim failed: %v", err)
}
for _, msg := range res {
    // handle msg and acknowledge once processed
    rdb.XAck(ctx, "jobs", "workers", msg.ID)
}
// next contains the ID to continue scanning older messages
_ = next
```

`MinIdle` defines how long a message must sit unacknowledged before it can be claimed. This retry logic keeps the stream moving even when consumers drop offline.

Takeaway: XAutoClaim simplifies reprocessing by grabbing idle entries without listing all pendings manually.
