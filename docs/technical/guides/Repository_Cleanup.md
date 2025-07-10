---
title: Git Repository Cleanup
summary: Keep the repository lean and avoid stale branches.
updated: 2025-12-07
---

# Git Repository Cleanup

The following steps help keep a local clone lean and avoid confusing merge histories.
See the [README](README.md) in this folder for related how-to guides.

## 1. Create a tag backup

```bash
git tag archive/cleanup-$(date +%F)
git push --tags
```
This snapshot lets you recover any commit later while local models remain untouched.

## 2. Fast-forward to origin

```bash
git fetch --all --prune
git merge --ff-only origin/main
```
`--prune` removes obsolete references and a fast-forward keeps the history linear.

## 3. Update submodules safely

```bash
git submodule foreach 'git stash'
git submodule update --init --recursive --remote --merge
```
Stash unfinished work first, then fetch the latest submodule commits.

## Reset the Llama sources

Sometimes stale metadata tangles our wings. Sweep away old sources and fetch them fresh:

```bash
rm -rf third_party/llama.cpp third_party/llama.cpp
scripts/setup_llama_cpp.sh   # rebuilds with all cores
```

After running the script the fresh sources appear under `third_party/llama.cpp`.

**Takeaway:** after this reset, both submodules are ready for builds and `git submodule status` shows their commit hashes.

## 4. Classify branches

```bash
git branch -r --merged origin/main
```
Lists remote branches fully merged into `main`. Remove them with `git push origin --delete <branch>`.

```bash
git branch -r --no-merged origin/main
```
Shows branches with outstanding commits. Inspect them via

```bash
git cherry -v origin/main origin/feature_x
```
A `+` indicates commits missing from `main`.

## 5. Delete merged branches on GitHub

Enable **Settings → "Automatically delete head branches"** so GitHub cleans up merged pull requests.

## 6. Salvage partially merged work

```bash
git checkout -b salvage/feature_x origin/feature_x
git rebase -i origin/main
# drop or squash commits as needed
git checkout main
git merge --squash salvage/feature_x
```
This keeps the history flat while preserving important changes.

## 7. Automated housekeeping

Run a weekly job to prune inactive branches:

```bash
git for-each-ref --format='%(refname:short) %(committerdate:unix)' refs/remotes/origin \
  | awk '$2 < (systime()-90*24*3600)' | cut -d' ' -f1 > old.txt
xargs -a old.txt -I % git push origin --delete %
```

Regular cleanup keeps clone times short and prevents outdated heads from cluttering the project.
