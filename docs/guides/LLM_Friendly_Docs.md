---
title: LLM-Friendly Documentation
summary: Guide for structured, machine-readable documentation.
updated: 2025-06-17
---

# LLM-Friendly Documentation

This guide collects ideas on how we can prepare the project materials so that language models can easily search and understand them. All automated tools should start by reading [AGENTS.md](../../AGENTS.md) for repository rules. See also the [Information Management](../concepts/Information_Management.md) concept for a broader workflow discussion.

Citation guidelines live in [Reference_Style.md](Reference_Style.md).

## 1. Clear metadata
- Each Markdown file starts with a YAML header (`---`) containing the keys `title`, `summary`, and `updated`.
- Tools can read this information and take it into account when indexing.

## 2. Plain language
- Short sentences keep the text easy for language models to parse.
- Minimal jargon prevents misunderstandings; link to definitions when specialized terms are unavoidable.

## 3. Consistent structure
- Sections follow a fixed order: goal, context, implementation, further links.
- Tables always use the same header row so that automations can parse them cleanly.

## 4. Short summaries
- At the beginning of each file is a concise summary (2–3 sentences).
- This helps retrieval systems load only the relevant documents.

## 5. Automatic index
- The `gen_doc_index` CLI (`go run ./cmd/gen_doc_index`) generates a JSON list from all Markdown files
  with the path as well as `title` and `summary` from the YAML header.
- This file can be read directly by the Context Builder.

## 6. Example for YAML header
```markdown
---
title: Documentation
summary: Overview of all concepts and guides.
updated: 2025-06-06
---
```

This makes it easy to determine what a file is for and when it was last edited.

## 7. Minimal document count

Whenever possible extend an existing file instead of starting a new one.
Related topics belong together so readers find information quickly. New research
should link back to the main playbook or overview document.
Recent cleanup removed duplicate concept, guide, status and test files so the main documents serve as the single source.

## GPU Build (cuBLAS)

Fluxibri includes a vendored copy of
[`go-llama.cpp`](https://github.com/mfahsold/go-llama.cpp) under
`third_party/go-llama.cpp`. The fork removes all demo packages and carries the
tag **v0.1.3-cuda** for reference. The helper script
`scripts/setup_llama_cpp.sh` prepares the module for CGO builds.
If Go cannot access the forked repository, run these commands manually:

1. `go env -w GOPRIVATE=github.com/mfahsold/*`
2. `go env -w GONOSUMDB=github.com/mfahsold/*`

The script ensures the Go module uses the tagged fork via
`replace github.com/go-skynet/go-llama.cpp => github.com/mfahsold/go-llama.cpp v0.1.3-cuda`
and compiles `libbinding.a` automatically. The Dockerfiles also build the
library during image creation so container builds do not depend on host
artifacts. This avoids submodules and keeps the builds reproducible with a
single source checkout.

Even without CGO the hummingbird still takes flight: `go-llama.cpp` ships a
minimal stub so `go build` and `go test` succeed on machines lacking the C
library. Prediction and embedding calls simply report that CGO is required.

`setup_llama_cpp.sh` now applies the CUDA patch with `patch -N` and pins the
`llama.cpp` sources to a known good commit. `build_everything.sh` invokes the
helper for the target architecture and aborts early when
`third_party/go-llama.cpp/build/<arch>/libbinding.a` is missing. This solved the
After patching, the script scans for .rej or .orig files and aborts when hunks fail to apply.
previous "-lbinding not found" errors during image compilation.

### Updating go-llama.cpp

The fork currently follows the `master` branch and pins `llama.cpp`
to commit `201cc11a`. The setup script checks out this revision so the CUDA
patch applies without fuss. To check for updates and
the submodule run:

```bash
git submodule update --remote third_party/go-llama.cpp
scripts/setup_llama_cpp.sh
```

This fetches the latest revision and rebuilds `libbinding.a` if needed.
When upgrading beyond `201cc11a`, set `LLAMA_CPP_COMMIT` to the new
revision and adapt the CUDA patch accordingly.

> **Note**: `ko build` may warn about a _dirty_ state. The CUDA patch modifies
> the `llama.cpp` sources so Git detects changes. Run `git status --short`
> before committing to ensure no unexpected files remain.
