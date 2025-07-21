---
title: Redis Streams with go-redis
summary: Example of reclaiming pending entries using XAutoClaim.
updated: 2026-12-12
---

*Amid the stream's currents, our hummingbird reclaims lost messages.*

From the [Tech Stack Overview](TechStack_Overview.md):

```
Go orchestrator queues jobs in Redis Streams and selects workers based on energy mode.
```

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
