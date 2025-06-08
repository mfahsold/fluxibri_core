---
title: LLM-freundliche Dokumentation
summary: Leitfaden für eine strukturierte, maschinenlesbare Dokumentation.
updated: 2025-06-06
---

# LLM-Friendly Documentation

This guide collects ideas on how we can prepare the project materials so that language models can easily search and understand them.

## 1. Clear metadata
- Each Markdown file starts with a YAML header (`---`) containing the keys `title`, `summary`, and `updated`.
- Tools can read this information and take it into account when indexing.

## 2. Consistent structure
- Sections follow a fixed order: goal, context, implementation, further links.
- Tables always use the same header row so that automations can parse them cleanly.

## 3. Short summaries
- At the beginning of each file is a concise summary (2–3 sentences).
- This helps retrieval systems load only the relevant documents.

## 4. Automatic index
- A script (`scripts/gen_doc_index.py`) generates a JSON list from all Markdown files
  with the path as well as `title` and `summary` from the YAML header.
- This file can be read directly by the Context Builder.

## 5. Example for YAML header
```markdown
---
title: Dokumentation
summary: Übersicht über alle Konzepte und Guides.
updated: 2025-06-06
---
```

This makes it easy to determine what a file is for and when it was last edited.
