---
title: Rootless Containers
summary: Run Podman or Docker without root privileges for safer local builds.
updated: 2025-09-19
---

# Rootless container basics

A tiny bird chirps from the command line, telling us that not every container must soar with root powers. Both Podman and Docker can flap their wings in user space, keeping the host secure.

## Podman rootless mode

Podman was designed with rootless operation in mind. Install the `podman` package and make sure `fusermount` is available. Starting a container is then as simple as:

```bash
podman run --rm quay.io/containers/podman:latest hello
```

User namespaces ensure the container sees itself as root while the real system stays untouched. Check the storage location under `~/.local/share/containers` if disk usage becomes an issue.

Takeaway: Podman needs no system daemon, so each user runs containers independently without extra privileges.

## Docker rootless mode

Docker can join the hummingbird dance with the `dockerd-rootless-setuptool.sh install` script. It configures subuids, subgids and launches a user‑level daemon listening on `unix:///run/user/$UID/docker.sock`.

After installation, start the daemon with:

```bash
systemctl --user start docker
```

Use `docker context use rootless` to target the new socket. Images live under `~/.local/share/docker`. Some kernel features like cgroup v1 may need tweaking; consult the installer hints if networking fails.

Takeaway: Docker's rootless mode offers familiar commands with reduced risk, though it still runs a user daemon.

## When to choose which

Podman suits minimal setups or environments with strict security policies. Docker remains a drop‑in replacement when compatibility with existing compose files is paramount.

Whichever route you choose, rootless operation keeps our hummingbird safe from system‑wide mishaps while containers hover gracefully in user space.
