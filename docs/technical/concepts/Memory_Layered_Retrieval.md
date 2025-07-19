---
title: Memory-Layered Retrieval
summary: Cache helpful snippets so the hummingbird recalls them quickly.
updated: 2025-07-28
---

# Memory-Layered Retrieval

*A swift hum stores each nectar drop for the next journey.*

## Why a Memory Layer?

Rohan Paul's article [State of Memory-Augmented Language Models](https://www.rohan-paul.com/p/state-of-memory-augmented-language) collects recent work on external memory for LLMs. Papers like **MemReasoner** and **MemLong** show that dedicated memory modules handle long conversations more efficiently than huge context windows.

Fluxibri can benefit from a small `MemoryStore` that persists useful snippets between requests. When the retriever finds good answers, it stores them under the query hash so later prompts can recall them directly.

```mermaid
graph LR
    Prompt -->|search| Retriever
    Retriever -->|results| MemoryStore
    MemoryStore -->|context| Orchestrator
```

### Prototype `MemoryStore`

```go
type Store interface {
    Add(q string, docs []*pb.Document, ttl time.Duration) error
    Lookup(q string, k int) ([]*pb.Document, error)
}
```

An in-memory map with expiration works for the first experiments. Redis or SQLite could scale the same API when sessions grow.

**Takeaway:** layering memory between retrieval and generation keeps prompts short while letting the hummingbird remember more conversations.

## Go-Based Encoder Prototype

*A nimble wing might skip the heavy ffmpeg path.*

Recent tests show that piping frames through ffmpeg adds startup cost on low-power devices. A small Go encoder could keep everything in one binary. The existing `videoEncoder` interface from **CTX-24** already separates the MP4 pipeline from the retriever logic.

### PNG encoding/decoding

```go
func encodePNG(w io.Writer, img image.Image) error {
    enc := png.Encoder{CompressionLevel: png.BestCompression}
    return enc.Encode(w, img)
}

func decodePNG(r io.Reader) (image.Image, error) {
    return png.Decode(r)
}
```

### Benchmark goals

- 1080p frames encoded at 30 fps using pure Go should stay within 10% of the current ffmpeg CLI.
- Streaming from memory to memory must avoid temporary files and remain below 50 MB/s bandwidth.
- The retriever should decode a frame in under 5 ms on a modern laptop CPU.

**Takeaway:** with these targets met, Fluxibri would drop the external ffmpeg dependency and ship a simpler, more portable worker.
