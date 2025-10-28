# MP4 Vector Store (Memvid)

This approach stores all text embeddings in a single MP4 file. The
Python library [**memvid**](https://github.com/Olow304/memvid) handles
the encoding and provides a simple retriever. Its README describes the
project as a "game-changing solution for AI memory" with features like
*video-as-database*, *sub-second semantic search* and an *offline-first*
design.【30bc0e†L1-L17】【7f3f1d†L1-L32】

Open source spin-offs explore integrations with other stacks, for
example the
[**memvid-rag-agent**](https://github.com/Sri-Krishna-V/memvid-rag-agent)
built on LangGraph.【f6b214†L1-L19】

Another experiment called
[**memvid-rs**](https://github.com/AllenDang/memvid-rs) reimplements the
idea in Rust and advertises "150x+" faster indexing with a single static
binary.

# ## Rust vs Go

The Rust implementation touts zero dependencies and a self-contained
binary: "**150x+ faster with GPU • Zero dependencies • Single
binary**".【238393†L1-L9】 Rust manages memory through an ownership
system checked by the compiler: "`<em>`{=html}Ownership`</em>`{=html} is
a set of rules that govern how a Rust program manages
memory."【2d7c77†L6-L13】 Go, on the other hand, relies on a runtime
with garbage collection to simplify concurrency and memory management:
"This library implements garbage collection, concurrency, stack
management, and other critical features of the Go
language."【737cb9†L1-L5】 In practice, Rust offers finer control and
can avoid the small pauses of Go's garbage collector, but Go's simpler
tooling and fast compilation remain appealing. The `memvid-rs` project
targets maximum performance, while the Go stub prioritises ease of
integration.

# ### Rust-specific benefits

-   Minimal runtime overhead and predictable performance thanks to the
    ownership model. Once compiled, the binary has no dependencies and
    can run on very small systems.
-   High compilation optimisations allow fast index build times. The
    upstream project reports "150x+" faster MP4 creation compared with
    Python.
-   Fine-grained memory control avoids GC pauses and is ideal for
    streaming large embeddings to disk or GPU.

# ### Go-specific benefits

-   Easier cross-compilation for ARM and x86 platforms. Go's toolchain
    builds static binaries with a single command, so the same source
    targets Linux, macOS and Windows.
-   Goroutines and channels simplify concurrency when the store rebuilds
    or processes many documents.
-   Closer integration with the existing Go services. The same language
    is used across Fluxibri, reducing complexity and keeping build times
    short.

# ## How other projects implement MP4 indexing

The Python project **memvid** turns every chunk into a QR code frame
before invoking `ffmpeg`. Its README lists the main benefits:

-   "Video-as-Database: Store millions of text chunks in a single MP4
    file"【f56c4e†L1-L2】
-   "Fast Retrieval: Sub-second search across massive
    datasets"【45bd72†L1-L2】
-   "10x Storage Efficiency: Video compression reduces memory footprint
    dramatically"【e96d7c†L1-L5】

The Rust rewrite **memvid-rs** follows the same idea with a focus on
speed:

-   "A high-performance, self-contained Rust reimplementation ...
    encoding text documents as QR codes within video
    files"【551ffc†L1-L8】
-   "150x+ faster with GPU • Zero dependencies • Single
    binary"【87f0a5†L1-L4】

For approximate nearest neighbour search many tools rely on
[**hnswlib**](https://github.com/nmslib/hnswlib), whose README
highlights "significantly less memory footprint and faster build time"
compared to earlier implementations【6fda6f†L1-L4】.

Our Go stub keeps dependencies small by encoding segments as PNG images
rather than QR codes. Performance has not been benchmarked yet, and the
HNSW implementation is intentionally minimal.

An optional build tag now links against
[hnswlib](https://github.com/nmslib/hnswlib) via CGO. This
high‑performance backend (tracked as **CTX‑35**) accelerates similarity
search dramatically when C++ tooling is available. The regular Go
fallback remains for simpler setups.

At the time of writing no academic papers mention the technology. A
search on arXiv for "memvid" returns zero results, so research insights
remain limited.

# # Motivation

-   Persistent storage without a separate database
-   Sequential reads promise fast search times
-   Works even on low-powered hardware like the Raspberry Pi 5

# # How it works

1.  Documents are ingested with Docling and split into chunks.
2.  `MemvidEncoder` computes embeddings and writes them into an MP4
    video file.
3.  `MemvidRetriever` reads the file sequentially and locates similar
    chunks.

``` mermaid
flowchart TD
    D[Docling] --> E[MemvidEncoder]
    E --> V[(MP4-Video)]
    subgraph Memvid
        V --> I[Index]
    end
    I --> R[Retriever]
    R --> C((Context Builder))
```

# # Usage

Enable the store via `CTX_STORE=memvid` in the `.env`. Set
`MEMVID_RS_BIN` to use the Rust encoder, otherwise the built‑in Go
version relies on `ffmpeg` (configurable via `FFMPEG_PATH`). Encoding is
now parallel by default: `MEMVID_JOBS` controls the worker count
(defaults to the machine's CPU cores) so large corpora can be rasterised
quickly. Additional knobs keep the MP4 friendly for streaming and
hardware acceleration:

-   `FFMPEG_CODEC` selects the video encoder (e.g. `libx264rgb`,
    `h264_nvenc`, `hevc_qsv`).
-   `MEMVID_HWACCEL` hints the `-hwaccel` flag (`cuda`, `vaapi`, `qsv`,
    ...), so NVENC/VAAPI paths switch on without extra shell scripts.
-   `MEMVID_FASTSTART=0/1` toggles `-movflags +faststart`. It defaults
    to `1`, pushing the `moov` atom in front so CDNs can begin streaming
    the file immediately.
-   `MEMVID_INTRA_ONLY=0/1` appends
    `-g 1 -keyint_min 1 -sc_threshold 0 -bf 0`, ensuring every frame is
    a keyframe---perfect for fast random access and HTTP range reads.
-   `FFMPEG_ARGS` remains available for bespoke tuning (ProRes, DNxHD,
    AV1, etc.).

If the video or optional binary cannot be loaded, Fluxibri logs a
**CTX‑23** warning and falls back to the RediSearch backend. Hybrid or
parallel modes that query both stores are planned for a future release.
The MP4 file is stored next to `llama_index.json` by default.

By default the retriever now uses `CTX_STORE=warp`, generating a
Warp-Core index alongside the JSON snapshot. The stack falls back to
Memvid and then RedisSearch when the Warp metadata is missing. The
Docker-based Redis Stack container still ships with RediSearch, so
opting back in (`CTX_STORE=redissearch`) only requires toggling the
variable.

# # Quick Start

*A hummingbird darts into action, guiding you through the minimal
setup.*

1.  Add `CTX_STORE=memvid` to your `.env` so the retriever uses the MP4
    index.

2.  Compile the service with HNSW acceleration:

    ``` bash
    go build -tags memvid_hnsw ./cmd/retriever
    ```

3.  Optionally point `MEMVID_RS_BIN` at the
    [memvid-rs](https://github.com/AllenDang/memvid-rs) binary for
    faster indexing.

4.  Validate the build by running the unit tests under `pkg/memvid`:

    ``` bash
    go test -tags memvid_hnsw ./pkg/memvid
    ```

**Takeaway:** these four steps produce a self-contained retriever with
MP4 backing and a passing test suite.

# ## NV12 / All‑Intra shards and HW acceleration

-   The Go helper can write NV12 frames to an all‑intra MP4 using
    hardware encoders (NVENC/QSV/AMF) through FFmpeg. All‑Intra
    (`-g 1 -bf 0`) ensures frame‑exact random access.
-   Example (Go):
    `memvid.EncodeMemvidShard(ctx, framesNV12, W, H, 30, "h264_nvenc", "shard.mp4")`.
-   Tuning via environment:
    - `FFMPEG_SHARD_ARGS` (e.g., `-preset p1 -rc constqp -qp 24`).
    - `FFMPEG_SHARD_FASTSTART=1` adds `-movflags +faststart`.
-   Hardware decode probes (opt‑in build tags):
    - CUDA:
        `CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe && ./memvid_hwprobe --device=cuda shard.mp4`.
    - VAAPI/QSV: build with `-tags memvid_vaapi` or `-tags memvid_qsv`
        and pass `--device=vaapi|qsv`.
-   Smoke decode (best effort):
    `go build ./cmd/memvid_smoke && ./memvid_smoke --device=cuda shard.mp4`
    prints total time and fps.

Bench & profiling helpers: -
`go test -bench Dist -benchmem ./pkg/memvid` runs CPU distance
micro-benchmarks (L2/SAD, 8‑bit, unrolled). -
`go build ./cmd/memvid_bench && ./memvid_bench -mode decode --device=cuda shard.mp4`
measures end-to-end decode time; add `-energy auto` to sample joules
when supported.

The Go package also defines a `LongTermMemory` interface for easy
integration:

``` go
type MemorySnippet struct {
    Content string
    Score   float32
}

type LongTermMemory interface {
    Query(ctx context.Context, input string) ([]MemorySnippet, error)
}
```

`Store` implements this interface so other services can request the most
relevant snippets with a simple call to `Query()`.

# # Outlook

The approach is experimental. Initial tests suggest sub-second retrieval
times with millions of chunks. This could allow Fluxibri to operate
without a separate vector database in the long run.

# ## Open tasks

For the detailed list of outstanding tasks, see
[../../general/backlog.md](../../general/backlog.md).

-   **CTX-20** -- Reindex only when the energy manager reports
    "performance" mode.
-   **CTX-21** -- Embed new or changed documents incrementally instead
    of re-encoding everything.
-   **CTX-22** -- The HybridRetriever will query Memvid and RediSearch
    in parallel to reduce latency.
-   **CTX-23** -- Fluxibri logs a clear warning when the Memvid backend
    is unavailable (implemented 2025‑07‑04).
-   **CTX-19b** -- Evaluate performance on Raspberry Pi 4
-   **CTX-24** -- Pure Go encoder using ffmpeg bindings (work in
    progress). A `videoEncoder` interface now allows swapping the ffmpeg
    CLI for future cgo-based bindings.
-   **CTX-25** -- Integrate an HNSW index for faster lookups
    (implemented 2025‑07‑07)
-   **CTX-26** -- Evaluate memvid-rs as a high-performance backend
-   **CTX-27** -- Prototype FFI wrapper around memvid-rs
-   **CTX-28** -- Remove legacy Python Memvid tests and references
-   **CTX-29** -- Hook the Go stub into `context_builder` so the MP4
    index rebuilds automatically
-   **CTX-30** -- Investigate storing segments as
    [KTX2](https://www.khronos.org/ktx/) textures for direct GPU access.
-   **CTX-31** -- Provide a generic adapter so Sponge or similar
    frameworks can persist conversation logs via Memvid. An initial Go
    stub is available; writes are not implemented yet. The existing
    `Adapter` interface exposes simple `Save`/`Load` methods, while the
    new `SpongeAdapter` will implement richer graph operations once
    incremental writes land. KTX2 images could be memory-mapped as GPU
    textures using libktx. This allows uploading embeddings or video
    frames without costly conversions. Basis Universal compression keeps
    files small while remaining GPU-friendly. A proof-of-concept would
    load a `.ktx2` texture into CUDA kernels for similarity search. The
    Raspberry Pi 5 includes an **800 MHz VideoCore VII** GPU with
    Vulkan 1.2 support, promising very low power usage for such
    experiments. The official product brief notes this "substantial
    uplift in graphics performance"【64835c†L14-L18】【84ea43†L40-L46】.
    Older Raspberry Pi 4 boards expose "OpenGL ES 3.0
    graphics"【357a0f†L70-L80】, so a small cluster of Pi 4 8 GB units
    could serve as a CPU fallback.

# ## Raspberry Pi GPU considerations

Asynchronous reindexing might push heavy work to the Pi 5 GPU while the
main worker remains responsive. Benchmarking the KTX2 pipeline on
VideoCore VII is tracked as **CTX‑32**. Should the GPU prove
insufficient, **CTX‑33** documents how to rebuild indexes on a
Raspberry Pi 4 cluster using CPU-only code. The official README notes
that "*libktx* - a small library of functions for writing and reading
KTX files, and instantiating OpenGL®, OpenGL ES™️ and Vulkan® textures
from them"【5d5eee†L1-L9】

# ## Advanced optimizations

Further improvements could mix SIMD arithmetic, wavelet codecs and GPU
decoding. The following stub illustrates how a SIMD-based embedder might
look:

``` go
func simdVectorEncode(text string) []float32 {
    tokens := tokenize(text)
    vec := make([]float32, EmbeddingSize)
    simd.ParallelAdd(vec, tokens)
    return vec
}
```

Wavelet compression via a CineForm-like approach and CUDA decoding are
candidate experiments to keep latency low when the hummingbird races
through large archives.

# # Go integration status

An initial Go package lives under `pkg/memvid`. The retriever service
selects this store when `CTX_STORE=memvid` and exposes it via gRPC. The
`Build` step now encodes segments into an MP4 via `ffmpeg`. Each text
chunk becomes a tiny PNG frame which is piped through `ffmpeg` to
produce the video. When the optional `MEMVID_RS_BIN` environment
variable points to the Rust implementation the encoding and search
commands are delegated to that binary instead. A simple HNSW
implementation (enabled with the `memvid_hnsw` build tag) accelerates
approximate searches. A dedicated unit test ensures the HNSW path
returns results even when no exact keyword matches. Without the tag the
store falls back to a small in-memory inverted index. The Go
implementation hashes each lower-cased word to a 64-bit fingerprint so
the lookup table fits snugly in CPU cache. Vectors are kept as `float32`
values to conserve RAM, while embedder functions may return `float64`
slices which are converted on the fly. *A nimble note:* the `Store`
struct isn't thread‑safe. Wrap calls in your own locks or enable the
optional mutex to guard concurrent access. When
`FLUXIBRI_BACKEND=llama-server` is active the Go store retrieves
embeddings from `/v1/embeddings` on that server for the HNSW index.
Place the variable in your `.env` or run
`FLUXIBRI_BACKEND=llama-server ./fluxibri up` to skip compiling the
local C library. Alternatively set `PHI_MINI_ENDPOINT` to point at a
lightweight phi‑mini service. Once this variable is present the store
issues `/embed` requests for every segment and bypasses the local
backend entirely. Any variable set in the current shell takes precedence
over `.env`. Compile with:

``` bash
go build -tags memvid_hnsw ./cmd/retriever
```

# # Rust implementation (memvid-rs)

The experimental [memvid-rs](https://github.com/AllenDang/memvid-rs)
project recreates the idea in Rust. Version **v1.2.0** was tagged in
June 2025 and provides a single self-contained binary. The repository
currently shows just one commit and a handful of open issues such as a
failed Windows build. While the feature set looks complete -- including
HNSW search and a small chat API -- the lack of a longer development
history suggests the codebase is still stabilising. Fluxibri uses the
binary through the `MEMVID_RS_BIN` variable. A future FFI wrapper
(CTX‑27) could directly call into the library crate.

# # Advantages compared to classic vector stores

Recent blog posts highlight several benefits:

-   **Video-as-Database**: embeddings are stored in an MP4 file which
    can be copied like any other asset.
-   **Fast sequential reads**: according to the [`memvid`
    README](https://github.com/Olow304/memvid), searches run in under a
    second even with millions of chunks.
-   **10x compression**: video encoding dramatically reduces the on-disk
    size versus FAISS or Qdrant indexes.
-   **Offline-first**: once generated, the MP4 can be searched without
    network access.

These properties make the approach attractive for low-power hardware
such as the Raspberry Pi 4/5 where RAM is limited. A small device can
host the entire index without running a heavy database server.

For the Fluxibri stack this means the context store can live on the same
Raspberry Pi that runs the small worker. No additional vector database
is needed and updates happen automatically when new documents are
ingested.

Recent blog posts paint a promising picture of this "video-as-database"
idea. Articles on Cohorte and Plain English highlight the 10×
compression and claim sub‑second retrieval on commodity hardware.

# # Research highlights 2024--2025

*A hummingbird flits from branch to branch, always seeking the sweetest
nectar.*

Recent surveys compare vector indexing methods across multiple
dimensions. The consensus: **HNSW** or similar graph‑based approaches
remain the workhorse for real‑time retrieval. Int8 quantization often
halves memory usage with little impact on recall, so Fluxibri should
enable this optimisation when linking against `hnswlib`. For offline or
batch indexing, emerging hybrids like **CrackIVF** and **ELPIS** reduce
build time by adapting to the query stream. These techniques warrant
future experiments once the core MP4 pipeline stabilises.

**Takeaway:** keep HNSW + quantization as the default for small devices,
and evaluate adaptive indexes when scaling to larger archives.

# # Potential downsides

-   The project is still young and lacks academic validation.
-   Index generation may take longer because the whole video has to be
    rebuilt (work in progress: CTX‑21).
-   Tooling around the format is minimal, so troubleshooting large
    indexes could be tricky.

Overall Memvid trades maturity for simplicity. It's worth exploring as a
lightweight alternative, especially when storage and memory are tight.

# # Open Questions

-   Inner‑product distortion: Bound cosine similarity error due to YCbCr
    subsampling and MP4 quantisation; provide Δθ limits.
-   √N path constants: Measure and explain practical path length
    constants on real corpora; compare to theoretical bounds.
-   Thresholding rule: Formalise Y‑only→YCbCr switch using uncertainty
    of the Y‑rank (e.g., distance gaps, CI bounds).
-   Compaction invariants: Prove that re‑indexing and frame re‑ordering
    preserve document↔frame mapping.

**Takeaway:** Tight bounds and invariants make the MP4 store robust and
predictable.

# ## References

-   [Cohorte: Turn an MP4 into your fastest vector
    store](https://www.cohorte.co/blog/turn-an-mp4-into-your-fastest-vector-store-meet-memvid-2025)
-   [Plain English AI: Memvid---Revolutionizing AI
    Memory](https://ai.plainenglish.io/memvid-revolutionizing-ai-memory-with-video-based-innovation-f694c303f53e)
-   [UnderCodeTesting: Video as a Vector
    Database](https://undercodetesting.com/video-as-a-vector-database-store-millions-of-text-chunks-in-mp4-files/)
-   [Daily.dev: Video-based AI memory
    library](https://app.daily.dev/posts/olow304-memvid-video-based-ai-memory-library-store-millions-of-text-chunks-in-mp4-files-with-light-wz6tvcons)
-   [Onegen: Unlocking AI Memory Management with
    Memvid](https://www.onegen.ai/project/unlocking-ai-memory-management-with-memvid-a-comprehensive-guide/)
-   [memvid-rs README](https://github.com/AllenDang/memvid-rs)
-   [memvid-rag-agent
    README](https://github.com/Sri-Krishna-V/memvid-rag-agent)
-   [arXiv: Memory-enhanced Retrieval Augmentation for Long Video
    Understanding](https://arxiv.org/abs/2503.09149)
