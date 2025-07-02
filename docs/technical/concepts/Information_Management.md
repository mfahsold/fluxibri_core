---
title: Information Management
summary: Research notes on organising project documentation and integrating LLM tools.
updated: 2025-07-17
---

# Information Management for Documentation

This page summarises research on effective documentation practices and proposes first steps to integrate them into Fluxibri.
For a list of pending documentation tasks, see [../../general/backlog.md](../../general/backlog.md).

## Research Highlights

- **Software Documentation Management Issues and Practices: A Survey** (Satish & Anand, 2016) outlines common pain points such as outdated pages, scattered ownership and missing review cycles. The authors emphasise a clear maintenance plan and central index.
- **Docs as Code** from the Write the Docs community recommends treating documentation like source code: version control, issue tracking and automated tests. The approach integrates writers with developers and keeps docs close to the code base. Their guide notes that automated tests and metadata checks keep the docs reliable.
- **Papra** is an AGPLv3 project that provides a minimalistic document management and archiving platform. The repository ships a Dockerfile, making it easy to run alongside our API while keeping license boundaries clear.

## Proposed Methodology Stub

1. **Unified index** – keep `docs_index.json` up to date via `gen_doc_index`. Each file's YAML header provides the metadata needed for retrieval.
   The file lives outside version control; generate it locally when docs change.
2. **Review workflow** – add documentation checks to pull requests so changes remain in sync with code.
3. **AI-assisted curation** – experiment with summarising pages using language models to surface outdated sections. Start with optional `scripts/summarise_doc.sh`.

## Integration with Fluxibri

Fluxibri already embraces a docs‑as‑code workflow. The `gen_doc_index` CLI written in Go keeps `docs_index.json` current whenever `dev_startup.sh` runs. Pull requests should regenerate the index and include concise summaries so retrieval tools stay accurate. Automated checks can verify that changed documents have an updated `updated` field.

The optional script `scripts/summarise_doc.sh` can feed each Markdown file to an LLM and store a short synopsis. These summaries help identify stale content and can seed retrieval indexes for the context builder.

These ideas will evolve as we evaluate tooling and team preferences. See [LLM-Friendly Documentation](../guides/LLM_Friendly_Docs.md) for conventions that make the content easier to parse.
