---
title: Git Cleanup
summary: Trim stale branches and tidy local history.
updated: 2025-11-05
---

# Git Cleanup

A hummingbird sweeps old twigs from its nest with quick flicks. In the same spirit, these commands keep your repository light and ready for the next flight.

## Remove vanished remotes

```bash
git fetch --prune
git branch -vv | grep 'gone]' | awk '{print $1}' | xargs git branch -D
```
This fetches updates and deletes local branches that no longer exist upstream.

## Delete merged branches on origin

```bash
git push origin --delete <branch>
```
When a feature has landed, remove its remote branch so others see a clear list.

## Prune remote references

```bash
git remote prune origin
```
This discards stale tracking references that `--prune` missed.

## Review open pull requests

```bash
gh pr list
```
Inspect outstanding work, then close and tidy with:

```bash
gh pr close <id> --delete-branch
```

**Takeaway:** regular cleanup keeps history concise and your hummingbird's course uncluttered.
