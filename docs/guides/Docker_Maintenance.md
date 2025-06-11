---
title: Docker Maintenance
summary: Free disk space and reset Docker on demand.
updated: 2025-07-15
---

# Docker Cleanup and Reset

This guide lists useful commands to reclaim disk space or start with a fresh Docker daemon. Run them in the given order, from safe to destructive.

## Stop and remove containers

```bash
docker stop $(docker ps -q)
docker container prune -f
```

## Free unused resources

```bash
docker system prune -a -f
# remove volumes as well
docker system prune -a --volumes -f
```

## Clear BuildKit cache

`docker system prune` does **not** touch the build cache. When space becomes tight run:

```bash
docker builder prune -a -f
```

## Clean up Compose stacks

```bash
docker compose down -v --remove-orphans
```

## Hard reset on Linux

```bash
sudo systemctl stop docker
sudo rm -rf /var/lib/docker /var/lib/containerd
sudo systemctl start docker
```

For rootless Docker remove `~/.local/share/docker` instead of `/var/lib/docker` before restarting the daemon.

## Docker Desktop

The graphical client offers *Settings → Reset → "Reset to factory defaults"*. Use this as a last resort to recreate the underlying disk image.

Regular maintenance keeps the local registry and build cache small without slowing down rebuilds.
