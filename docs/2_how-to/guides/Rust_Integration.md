---
title: "Integrating Rust code into the Go stack"
updated: 2026-01-09
---

# Integrating Rust code into the Go stack

Fluxibri mostly uses Go, but experimental features like the Memvid
vector store also offer a Rust implementation. We can either call a
compiled binary or link Rust code directly via cgo.

The overall workflow is shown in the [Quickstart
section](../../1_tutorials/quickstart_tldr.md), and [Environment
Variables](../../3_reference/Environment_Variables_Complete.md) lists the relevant variables.

# # 1. Call the binary

The simplest approach is to compile the Rust project as a standalone
executable and run it from Go. For Memvid this is controlled with
`MEMVID_RS_BIN`. When set, the store delegates index creation and search
to that binary.

Steps:

1.  Install the Rust toolchain (`rustup` and `cargo`).
2.  Clone and build the project: `cargo build --release`.
3.  Set `MEMVID_RS_BIN` to the path of the resulting binary.
4.  Cross-compile the binary for the target platform if needed
    (`--target=aarch64-unknown-linux-gnu` for Raspberry Pi).

# # 2. Use cgo for direct FFI

For tighter integration the Rust project must expose a C-compatible API.
The Rust code can export functions with `#[no_mangle]` and compile as a
static library:

``` bash
cargo build --release --lib --features c-api
```

Go then calls these functions via cgo:

``` go
// #cgo LDFLAGS: -L${SRCDIR}/../rust/target/release -lmemvid_rs
// #include "memvid_rs.h"
import "C"
```

Fluxibri itself hides CGO details behind the `llm_service` package.
Prefer `llm_service.Load` and `llm_service.Free` when working with
`llama.cpp` to avoid sprinkling `import "C"` across the code base.

A thin wrapper translates Go types to the C interface.

# ## Considerations

-   Enable `CGO_ENABLED=1` when building.
-   Provide the cross-compiler (e.g. `aarch64-linux-gnu-gcc`) if
    targeting ARM.
-   Keep the exported API small to avoid complex memory ownership
    issues.

# # When to prefer Rust

Rust offers predictable performance and no garbage collector pauses. A
self-contained binary fits well on small systems. Go is simpler to
deploy and already used across Fluxibri. Starting with the binary
approach keeps the system lean; an FFI wrapper (backlog item CTX‑27) is
only needed if binary calls become a bottleneck.
