---
title: Canonical Links
summary: Why canonical links matter when cross-posting articles.
updated: 2025-07-18
---

# Canonical Links for Cross‑Posting

A canonical link declares the preferred source of a page. When the same article appears on multiple sites—say Medium and your own blog—search engines might penalise the duplicates. Adding a `canonical` field in the page header generates a `<link rel="canonical">` tag so crawlers know which URL to index.

## When to Use Them

Use a canonical link whenever you republish identical or near-identical content. The canonical URL should point to the version you consider the "main" source. All alternate copies reference this URL. Search engines consolidate ranking signals there, so you avoid competing with yourself.

## Implementation in the doc server

Markdown files can include a `canonical:` entry in their YAML front matter. Our Fiber doc server with Bleve search keeps this field when exporting static pages. Example:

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

## Cross-posting on major platforms

When republishing your article, each platform offers a dedicated place to supply the canonical URL:

- **Medium** – open *Story settings* and use **Customize canonical link** under *Advanced settings*.
- **Dev.to** – add `canonical_url:` to the YAML front matter at the top of your post.
- **Fluxibri docs** – include a `canonical:` field in the Markdown front matter as shown above.

### Example workflow

1. Publish the article on your blog.
2. Copy the text to Medium using *Import Story* (or paste it) and set the canonical link to your blog URL in *Story settings*.
3. Create a Dev.to post with front matter similar to:
   ```markdown
   ---
   title: Your title
   canonical_url: https://your.blog/example
   ---
   ```
4. Publish the copies. Search engines consolidate ranking signals on the blog version thanks to the canonical tags.
