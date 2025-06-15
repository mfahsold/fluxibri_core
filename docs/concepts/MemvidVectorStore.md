---
title: MP4 Vector Store
summary: Experimental approach for storing document embeddings in an MP4 file and searching them quickly.
updated: 2025-06-20
---

# MP4 Vector Store (Memvid)

This approach stores all text embeddings in a single MP4 file. The Python library [**memvid**](https://github.com/Olow304/memvid) handles the encoding and provides a simple retriever.
Its README describes the project as a "game-changing solution for AI memory" with features like *video-as-database*, *sub-second semantic search* and an *offline-first* design.【30bc0e†L1-L17】【7f3f1d†L1-L32】

Open source spin-offs explore integrations with other stacks, for example the [**memvid-rag-agent**](https://github.com/Sri-Krishna-V/memvid-rag-agent) built on LangGraph.【f6b214†L1-L19】

Another experiment called [**memvid-rs**](https://github.com/AllenDang/memvid-rs)
reimplements the idea in Rust and advertises "150x+" faster indexing with a
single static binary.

### Rust vs Go

The Rust implementation touts zero dependencies and a self-contained binary:
"**150x+ faster with GPU • Zero dependencies • Single binary**".【238393†L1-L9】
Rust manages memory through an ownership system checked by the compiler:
"<em>Ownership</em> is a set of rules that govern how a Rust program manages memory."【2d7c77†L6-L13】
Go, on the other hand, relies on a runtime with garbage collection to simplify
concurrency and memory management: "This library implements garbage collection,
concurrency, stack management, and other critical features of the Go language."【737cb9†L1-L5】
In practice, Rust offers finer control and can avoid the small pauses of Go's
garbage collector, but Go's simpler tooling and fast compilation remain
appealing. The `memvid-rs` project targets maximum performance, while the Go
stub prioritises ease of integration.

#### Rust-specific benefits

- Minimal runtime overhead and predictable performance thanks to the
  ownership model. Once compiled, the binary has no dependencies and can run on
  very small systems.
- High compilation optimisations allow fast index build times. The upstream
  project reports "150x+" faster MP4 creation compared with Python.
- Fine-grained memory control avoids GC pauses and is ideal for streaming large
  embeddings to disk or GPU.

#### Go-specific benefits

- Easier cross-compilation for ARM and x86 platforms. Go's toolchain builds
  static binaries with a single command, so the same source targets Linux,
  macOS and Windows.
- Goroutines and channels simplify concurrency when the store rebuilds or
  processes many documents.
- Closer integration with the existing Go services. The same language is used
  across Fluxibri, reducing complexity and keeping build times short.

At the time of writing no academic papers mention the technology. A search on arXiv for "memvid" returns zero results, so research insights remain limited.

## Motivation
- Persistent storage without a separate database
- Sequential reads promise fast search times
- Works even on low-powered hardware like the Raspberry Pi 5

## How it works
1. Documents are ingested with Docling and split into chunks.
2. `MemvidEncoder` computes embeddings and writes them into an MP4 video file.
3. `MemvidRetriever` reads the file sequentially and locates similar chunks.

```mermaid
flowchart TD
    D[Docling] --> E[MemvidEncoder]
    E --> V[(MP4-Video)]
    subgraph Memvid
        V --> I[Index]
    end
    I --> R[Retriever]
    R --> C((Context Builder))
```

## Usage

Enable the store via `CTX_STORE=memvid` in the `.env`. If the index or optional `memvid-rs` binary cannot be loaded, Fluxibri logs a **CTX‑23** warning and falls back to the RedisSearch backend. In the experimental hybrid mode (`CTX_STORE=hybrid`) Memvid and RediSearch are queried in parallel. The MP4 file is stored next to `llama_index.json` by default.

## Outlook

The approach is experimental. Initial tests suggest sub-second retrieval times with millions of chunks. This could allow Fluxibri to operate without a separate vector database in the long run.

### Open tasks

- **CTX-20** – Reindex only when the energy manager reports "performance" mode.
- **CTX-21** – Embed new or changed documents incrementally instead of re-encoding everything.
- **CTX-22** – The HybridRetriever will query Memvid and LlamaIndex in parallel to reduce latency.
- **CTX-23** – Fluxibri logs a clear warning when the Memvid backend is unavailable (implemented 2025‑07‑04).
- **CTX-19b** – Evaluate performance on Raspberry Pi 4
- **CTX-24** – Pure Go encoder using ffmpeg bindings
- **CTX-25** – Integrate an HNSW index for faster lookups
- **CTX-26** – Evaluate memvid-rs as a high-performance backend
- **CTX-27** – Prototype FFI wrapper around memvid-rs
- **CTX-28** – Remove legacy Python Memvid tests and references
- **CTX-29** – Hook the Go stub into `context_builder` so the MP4 index
  rebuilds automatically

## Go integration status
An initial Go package lives under `pkg/memvid`. The retriever service selects
this store when `CTX_STORE=memvid` and exposes it via gRPC. During `Build` the
stub writes each segment to the MP4 file immediately while scanning the
documents, keeping memory usage low. Segments are also stored in a lightweight
in-memory index for fast keyword lookups. If `MEMVID_RS_BIN` points to the Rust
implementation, both the build and search steps delegate to that binary. The final
implementation will rely on an HNSW index for fast approximate searches and use
ffmpeg bindings to write the MP4 file.

## Rust implementation (memvid-rs)

The experimental [memvid-rs](https://github.com/AllenDang/memvid-rs) project
recreates the idea in Rust. Version **v1.2.0** was tagged in June 2025 and
provides a single self-contained binary. The repository currently shows just one
commit and a handful of open issues such as a failed Windows build. While the
feature set looks complete – including HNSW search and a small chat API – the
lack of a longer development history suggests the codebase is still stabilising.
Fluxibri uses the binary through the `MEMVID_RS_BIN` variable. A future FFI
wrapper (CTX‑27) could directly call into the library crate.

## Advantages compared to classic vector stores
Recent blog posts highlight several benefits:

- **Video-as-Database**: embeddings are stored in an MP4 file which can be copied like any other asset.
- **Fast sequential reads**: according to the [`memvid` README](https://github.com/Olow304/memvid), searches run in under a second even with millions of chunks.
- **10x compression**: video encoding dramatically reduces the on-disk size versus FAISS or Qdrant indexes.
- **Offline-first**: once generated, the MP4 can be searched without network access.

These properties make the approach attractive for low-power hardware such as the Raspberry Pi 4/5 where RAM is limited. A small device can host the entire index without running a heavy database server.

For the Fluxibri stack this means the context store can live on the same
Raspberry Pi that runs the small worker. No additional vector database is needed
and updates happen automatically when new documents are ingested.

Recent blog posts paint a promising picture of this "video-as-database" idea. Articles on Cohorte and Plain English highlight the 10× compression and claim sub‑second retrieval on commodity hardware.

## Potential downsides
- The project is still young and lacks academic validation.
- Index generation may take longer because the whole video has to be rebuilt (work in progress: CTX‑21).
- Tooling around the format is minimal, so troubleshooting large indexes could be tricky.

Overall Memvid trades maturity for simplicity. It’s worth exploring as a lightweight alternative, especially when storage and memory are tight.

### References
- [Cohorte: Turn an MP4 into your fastest vector store](https://www.cohorte.co/blog/turn-an-mp4-into-your-fastest-vector-store-meet-memvid-2025)
- [Plain English AI: Memvid—Revolutionizing AI Memory](https://ai.plainenglish.io/memvid-revolutionizing-ai-memory-with-video-based-innovation-f694c303f53e)
- [UnderCodeTesting: Video as a Vector Database](https://undercodetesting.com/video-as-a-vector-database-store-millions-of-text-chunks-in-mp4-files/)
- [Daily.dev: Video-based AI memory library](https://app.daily.dev/posts/olow304-memvid-video-based-ai-memory-library-store-millions-of-text-chunks-in-mp4-files-with-light-wz6tvcons)
- [Onegen: Unlocking AI Memory Management with Memvid](https://www.onegen.ai/project/unlocking-ai-memory-management-with-memvid-a-comprehensive-guide/)
- [memvid-rs README](https://github.com/AllenDang/memvid-rs)
- [memvid-rag-agent README](https://github.com/Sri-Krishna-V/memvid-rag-agent)
- [arXiv: Memory-enhanced Retrieval Augmentation for Long Video Understanding](https://arxiv.org/abs/2503.09149)
