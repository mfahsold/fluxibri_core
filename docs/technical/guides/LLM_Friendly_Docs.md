---
title: LLM-Friendly Documentation
summary: Guide for structured, machine-readable documentation.
updated: 2025-07-24
---

# LLM-Friendly Documentation

This guide collects ideas on how we can prepare the project materials so that language models can easily search and understand them. All automated tools should start by reading [AGENTS.md](../../AGENTS.md) for repository rules, including the expanded test policy. See also the [Information Management](../concepts/Information_Management.md) concept for a broader workflow discussion.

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

Fluxibri no longer vendors `llama.cpp`. Initialise the submodule with:

```bash
git submodule add https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
git config -f .gitmodules submodule.third_party/llama.cpp.branch master
git submodule sync third_party/llama.cpp
git submodule update --init --remote third_party/llama.cpp
```

`scripts/setup_llama_cpp.sh` then compiles `libllama.a` for the current
architecture. If Go cannot fetch the sources automatically, run:

1. `go env -w GOPRIVATE=github.com/go-skynet/*`
2. `go env -w GONOSUMDB=github.com/go-skynet/*`

The `go.mod` file contains a local `replace` directive so the Go compiler uses
the freshly cloned sources. Docker builds call the same script to keep the
image self-contained.

Even without CGO support, `llama.cpp` ships a minimal stub so `go build` and
`go test` succeed on machines lacking the C library. Prediction and embedding
calls simply report that CGO is required.

`setup_llama_cpp.sh` now simply builds `llama.cpp` using the checked-in sources.

### Updating llama.cpp


To update the sources, run:

```bash
git pull
scripts/setup_llama_cpp.sh
```
This rebuilds `libllama.a` using the refreshed checkout.

> **Note**: `ko build` may warn about a _dirty_ state if the submodule is not
> updated. Run `git status --short` before committing to ensure no unexpected
> files remain.
