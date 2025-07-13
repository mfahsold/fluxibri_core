---
title: Reference Style
summary: How to cite web sources consistently in Fluxibri docs.
updated: 2025-07-17
---

*A humble hummingbird ushers us in.*

# Referencing Guidelines

Fluxibri documents use small code-style blocks to cite external sources. A citation looks like this:

```«source»
```

where `source` is the ID from the terminal snippet followed by line numbers, for example `0c5108†L1-L10`. The IDs come from the helper command below that extracts lines from a web page.

Place the citation directly after the sentence it supports. Multiple citations may appear in one line if needed. Collect important quotes via `curl` with `sed -n` or `grep` to keep them short. When a page is heavy on JavaScript, `lynx -dump` converts it to plain text first so the line numbers stay consistent.

Referencing ensures we can trace every claim back to an archived or public webpage. Use web.archive.org or Wikipedia whenever possible so the links remain stable.

## Using the helper command

Run the `curl` command to fetch a snippet and generate a short ID automatically. The example below downloads the page, extracts lines 10–15 and prints the citation marker:

```bash
HASH=$(printf '%s:%s-%s' "https://example.com/article" 10 15 | sha1sum | cut -c1-6)
curl -Ls https://example.com/article | sed -n '10,15p'
echo "«${HASH}†L10-L15»"
Important line
Another line
«abc123†L10-L15»
```

For pages that rely heavily on JavaScript use `lynx -dump` instead of `curl`:

```bash
HASH=$(printf '%s:%s-%s' "https://example.com/article" 10 15 | sha1sum | cut -c1-6)
lynx -dump -width=200 https://example.com/article | sed -n '10,15p'
echo "«${HASH}†L10-L15»"
```

Copy the citation marker into your document right after the quoted sentence.

