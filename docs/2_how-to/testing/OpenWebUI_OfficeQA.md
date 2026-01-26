---
title: "Open WebUI OfficeQA Manual Tests"
summary: Prepare and ingest the OfficeQA benchmark into Open WebUI for manual RAG checks.
updated: 2025-12-17
---

# Open WebUI OfficeQA Manual Tests

Use the Databricks OfficeQA benchmark to validate RAG responses in Open WebUI. This guide prepares the dataset, uploads the Treasury Bulletin sources as a Knowledge base, and outlines a repeatable manual test flow.

## Prerequisites

- Internet access from your workstation (downloads the public OfficeQA repo)
- Access to Open WebUI (`https://openwebui.fluxibri.lan`)
- `python3`, `curl`, and `tar` installed locally

## 1) Prepare the OfficeQA artifacts

Run the helper script to pull the dataset and build Open WebUI-ready bundles:

```bash
./scripts/ops/openwebui_prepare_officeqa.sh
```

Outputs:
- `data/benchmarks/officeqa/officeqa.csv` – upstream benchmark
- `data/benchmarks/officeqa/treasury_bulletins_parsed/` – parsed Treasury Bulletin text files
- `data/benchmarks/officeqa/officeqa_questions.jsonl` – Q/A + metadata for manual checks
- `data/benchmarks/officeqa/openwebui_officeqa_docs.tar.gz` – upload-ready Knowledge bundle

## 2) Create an OfficeQA Knowledge base in Open WebUI

1. Open `https://openwebui.fluxibri.lan` and sign in.
2. Go to **Knowledge** → **New Dataset** (or **Upload Data** if a dataset already exists).
3. Name it `OfficeQA`, choose **Files**, and upload `data/benchmarks/officeqa/openwebui_officeqa_docs.tar.gz`.
4. Recommended chunking: chunk size `1600`, overlap `200`, splitter `markdown` (keeps tables reasonably intact).
5. Wait for ingestion to finish; verify documents count roughly matches the tarball contents.

## 3) Run manual RAG checks with OfficeQA questions

1. Pick a test case from `data/benchmarks/officeqa/officeqa_questions.jsonl` (sample across `difficulty` levels).
   - Example selection: `jq -r 'select(.difficulty==\"hard\") | .uid + \": \" + .question' data/benchmarks/officeqa/officeqa_questions.jsonl | head -n 5`
2. In Open WebUI, start a new chat, select your model (LiteLLM-backed OpenAI endpoint), and enable the `OfficeQA` Knowledge dataset for retrieval.
3. Paste the chosen question as the user message. Do not reveal the ground-truth answer yet.
4. Compare the model response against the `answer` field in `officeqa_questions.jsonl`.
5. Record observations: correctness, use of retrieved citations, latency, and whether the answer includes numeric precision.

## 4) Refresh or clean up

- Re-run `./scripts/ops/openwebui_prepare_officeqa.sh` to refresh data if the upstream repo updates.
- Remove the dataset from Open WebUI if storage is tight; you can re-upload the tarball later.
