---
title: Reference Style
summary: How to cite web sources consistently in Fluxibri docs.
updated: 2025-06-14
---

# Referencing Guidelines

Fluxibri documents use small code-style blocks to cite external sources. A citation looks like this:

```«source»
```

where `source` is the ID from the terminal snippet followed by line numbers, for example `0c5108†L1-L10`. These IDs are printed whenever we fetch content via `curl -Ls https://r.jina.ai/...`.

Place the citation directly after the sentence it supports. Multiple citations may appear in one line if needed. Collect important quotes via `curl` with `sed -n` or `grep` to keep them short.

Referencing ensures we can trace every claim back to an archived or public webpage. Use web.archive.org or Wikipedia whenever possible so the links remain stable.


## Using the helper script

Run `scripts/make_citation.sh <url> <start> [end]` to fetch a snippet via r.jina.ai and generate a short ID automatically. The script prints the chosen lines followed by a code block with the citation marker, e.g.:

```bash
$ scripts/make_citation.sh https://example.com/article 10 15
Important line
Another line
«abc123†L10-L15»
```

Copy the citation marker into your document right after the quoted sentence.

