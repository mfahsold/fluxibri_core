---
title: Git LFS Tips
summary: Short guide to clone, fetch and monitor large files efficiently.
updated: 2025-07-23
---

# Git LFS Tips

When working with large model weights you may notice that editors or Git tooling
trigger repeated `git-lfs` commands. The following tips help keep clones small
and downloads predictable.

## Skip LFS files during clone

Avoid fetching all weights when you only need the sources:

```bash
GIT_LFS_SKIP_SMUDGE=1 git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

Use `git lfs fetch -I "models/phi-3*"` to download specific weights later.

## Inspect tracked files

```bash
git lfs ls-files   # list pointers in the current HEAD
git lfs status     # show objects to fetch or push
```

If your models do not appear here they are only local files and slow down the
editor scan but are not part of Git LFS.
## Store models outside the repository

Large `.git/lfs` directories slow down editors that call `git lfs status`. Move the downloaded weights to a separate folder and point `MODEL_CACHE` there:

```bash
MODEL_CACHE="/mnt/fluxibri-models"
```

See [Model_Management.md](Model_Management.md) for details on fetching the weights.


## Monitor progress and cleanup

Set an absolute path for progress logs and follow it in another terminal:

```bash
GIT_LFS_PROGRESS=/tmp/lfs.progress git lfs pull
tail -f /tmp/lfs.progress
```

Reduce CPU usage on constrained machines:

```bash
git config --global lfs.concurrenttransfers 2
```

Remove leftover objects after pruning remote references:

```bash
git lfs prune --verify-remote --force
```

Watch the cache size grow while downloading:

```bash
watch -n1 'du -sh .git/lfs/objects'
```

These commands help keep the repository responsive even with hundreds of
megabytes stored via Git LFS.
