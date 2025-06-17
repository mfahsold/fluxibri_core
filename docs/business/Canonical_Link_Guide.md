---
title: Canonical Links
summary: Why canonical links matter when cross-posting articles.
updated: 2025-07-17
---

# Canonical Links for Cross‑Posting

A canonical link declares the preferred source of a page. When the same article appears on multiple sites—say Medium and your own blog—search engines might penalise the duplicates. Adding a `canonical` field in the page header generates a `<link rel="canonical">` tag so crawlers know which URL to index.

## When to Use Them

Use a canonical link whenever you republish identical or near-identical content. The canonical URL should point to the version you consider the "main" source. All alternate copies reference this URL. Search engines consolidate ranking signals there, so you avoid competing with yourself.

## Implementation in MkDocs

Markdown files can include a `canonical:` entry in their YAML front matter. MkDocs passes this value through to the generated HTML. Example:

```markdown
---
canonical: https://medium.com/@fluxibri/go-c-static-binding-for-ai-exploring-libbinding-a
---
```

The resulting page includes:

```html
<link rel="canonical" href="https://medium.com/@fluxibri/go-c-static-binding-for-ai-exploring-libbinding-a"/>
```

## Benefits

- Avoids duplicate-content penalties in search results.
- Ensures backlinks and shares accumulate on the canonical URL.
- Clarifies which version is authoritative when readers encounter multiple copies.

Canonical links are especially valuable when submitting articles to outlets like freeCodeCamp, Dev.to or CodeProject. These sites honour the tag so your main blog retains credit while still reaching their audience.
