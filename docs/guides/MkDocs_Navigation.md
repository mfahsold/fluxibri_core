---
title: MkDocs Navigation Options
summary: Overview of Material theme features to organise the sidebar.
updated: 2025-07-18
---

# MkDocs Navigation Options

This page collects useful settings for the Material theme that make the left sidebar easier to navigate. They are all enabled in `mkdocs.yml` under `theme.features`.

- **navigation.tabs** – show top-level sections as tabs above the sidebar.
- **navigation.sections** – group second-level pages so long menus stay manageable.
- **navigation.expand** – keep all sections expanded by default.
- **navigation.prune** – remove hidden items from the HTML for faster page loads; disable when using `navigation.expand`.
- **navigation.path** – display a breadcrumb trail above the page title on small screens.
- **toc.integrate** – move the table of contents into the sidebar.
- **toc.follow** – automatically scroll the sidebar so the active heading stays visible.

Combine these flags to suit the size of your documentation. `navigation.expand` is great for small projects, while `navigation.prune` keeps large sites lean.

## Hugo comparison

Hugo’s [Docsy](https://www.docsy.dev/) theme builds the left navigation from the directory tree. Ordering is controlled via the `weight` parameter. The sidebar can be made compact or foldable by setting parameters in `hugo.toml`:

```toml
[params.ui]
sidebar_menu_compact = true
sidebar_menu_foldable = true
ul_show = 1
sidebar_cache_limit = 1000
```

Pages can hide themselves from the menu with `toc_hide: true`. Docsy also supports icons and manual links via front-matter fields.
