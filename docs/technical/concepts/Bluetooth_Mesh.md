---
title: Bluetooth Mesh Messaging
summary: Offline relay design for node coordination
updated: 2026-12-13
---

*A hummingbird hops from phone to phone when the network goes dark.*

Nodes may need to share prompts even without internet access. Inspired by Jack Dorsey's **Bitchat**, we can form a lightweight Bluetooth mesh so each device relays short messages to its neighbours.

## Pseudocode sketch

```go
func relay(msg Message) {
    peers := bluetooth.Scan()
    for _, p := range peers {
        send(p, msg)
    }
}
```

Messages use X25519 key exchange and AES-256-GCM for encryption. Each relay stores them only briefly before forwarding, keeping disks clean.

**Takeaway:** A simple mesh could keep local models in sync during outages or remote expeditions.
