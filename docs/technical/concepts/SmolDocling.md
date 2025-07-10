---
title: SmolDocling Overview
summary: Key features and integration notes for IBM's SmolDocling model.
updated: 2026-10-08
---

*A nimble hummingbird hovers over a stack of papers, eager to turn images into tidy text.*

`SmolDocling` is a compact vision-language model built by IBM Research. It converts document images into structured text using **DocTags** technology.

## Features

- Efficient tokenization via DocTags for full compatibility with DoclingDocuments【c1cce2†L21-L22】.
- OCR with bounding boxes and layout preservation for accurate document structure【c1cce2†L23-L34】.
- Code and formula recognition, chart extraction, table handling and figure classification【c1cce2†L25-L33】.
- Fast inference with VLLM, averaging 0.35 s per page on an A100 GPU【c1cce2†L35-L36】.

The public demo at <https://smoldoclingai.org/> explains that SmolDocling preserves layout, tables, code blocks and formulas with high accuracy【2e2eec†L1-L7】. It exports to HTML, Markdown and JSON through Docling integration【2e2eec†L41-L44】.

## Llama.cpp Support

Starting with commit `b5866`, llama.cpp introduces `LLM_TYPE_256M` and recognizes the `<end_of_utterance>` token so SmolDocling models load without manual tweaks. Ensure your `LLAMA_CPP_REV` points to a revision at or beyond this tag to enable the new model type.

## Usage Tips

1. Install the model from Hugging Face: `ds4sd/SmolDocling-256M-preview`.
2. Use `AutoProcessor` and `AutoModelForVision2Seq` from Transformers as shown in the official README.
3. For large batches, the VLLM backend reduces inference time significantly.

## Takeaway

SmolDocling brings reliable document conversion to Fluxibri. With DocTags preserving structure and llama.cpp now supporting the model directly, our hummingbird helpers can ingest pages quickly and output clean text for downstream tasks.
