---
title: Local Infrastructure Setup
summary: Step-by-step guide to mount FluxShare via NFS and run Redis Stack.
updated: 2026-09-15
---

# Local Infrastructure Setup

*A curious hummingbird loops around your equipment, eager for a sturdy perch.*

This guide walks through a reproducible setup for a small Fluxibri lab.
It covers the NFS share, Redis Stack installation and the essential
`.env` tweaks so the `devstack` command can launch the stack without hiccups.

## 1. NFS Server on the Raspberry Pi

```bash
sudo mkdir -p /srv/fluxshare/models
sudo chown codeai:codeai /srv/fluxshare /srv/fluxshare/models
sudo chmod 2775 /srv/fluxshare /srv/fluxshare/models
```

Add these lines to `/etc/exports`:

```
/srv/fluxshare           192.168.2.0/24(rw,async,no_subtree_check,fsid=0,crossmnt)
/srv/fluxshare/models    192.168.2.0/24(rw,async,no_subtree_check)
```

Reload the configuration and restart the services:

```bash
sudo exportfs -ra
sudo systemctl restart rpcbind nfs-server
```

Verify the exports:

```bash
showmount -e raspberrypi
```

### Permissions and `root_squash`

*A wary hummingbird hovers until each flower opens its petals.*

NFS exports often enable `root_squash`, mapping UID 0 to `nfsnobody`. A
directory that only grants access to `root` therefore becomes
unreadable for regular users. Keep the `lost+found` folder restricted but
allow others to traverse the share:

```bash
sudo chmod o+rx /srv/fluxshare/models
sudo chmod -R o+rx /srv/fluxshare/models/*
# or with ACLs
sudo setfacl -R -m u:codeai:rx /srv/fluxshare/models
sudo setfacl -d -m u:codeai:rx /srv/fluxshare/models
sudo exportfs -ra
```

After reloading the exports `tree -d -L 2 /mnt/fluxibri-models` works
without `sudo`. The system-created `lost+found` folder remains owned by
`root` and can be ignored.

## 2. Client Setup on `codeai-x1`

Update `/etc/hosts` so the Pi is reachable as `raspi` and ensure the
interface is awake:

```bash
192.168.2.22    raspi
getent hosts raspi
ping -c1 raspi
```

Prepare the mount point and attach the share:

```bash
sudo umount -l /mnt/fluxibri-models || true
sudo rm -rf /mnt/fluxibri-models
sudo mkdir -p /mnt/fluxibri-models
sudo mount -v -t nfs4 raspi:/srv/fluxshare/models /mnt/fluxibri-models
ls /mnt/fluxibri-models
```

Persist the mount in `/etc/fstab`:

```
raspi:/srv/fluxshare/models   /mnt/fluxibri-models   nfs4   defaults,_netdev   0 0
```

## 3. Redis Stack Server

*A nimble hummingbird wings across all architectures, landing on any branch.*

Fluxibri relies on the official multi-arch image `redis/redis-stack-server:latest`. It runs unchanged on amd64 and arm64. The
helper script `scripts/start_redis_stack.sh` automatically adds `--platform linux/arm64` when it detects an ARM host.

Launch Redis with a persistent volume:

```bash
docker run -d --name ${REDIS_CONTAINER_NAME:-redis-stack} \
  -v redis_data:/data \
  -p 6379:6379 \
  --health-cmd="redis-cli ping" --health-interval=10s \
  redis/redis-stack-server:latest
```

Prefer Compose? Use this minimal file:

```yaml
version: "3"
services:
  redis:
    image: redis/redis-stack-server:latest
    ports:
      - "6379:6379"
    volumes:
        - redis_data:/data
    healthcheck:
      test: ["CMD-SHELL", "redis-cli $${REDIS_PASSWORD:+-a $$REDIS_PASSWORD} ping"]
      interval: 10s
      start_period: 30s
      retries: 5
```

When `REDIS_PASSWORD` is set, adjust the check to include the password:

```yaml
  healthcheck:
    test: ["CMD-SHELL", "redis-cli -a \"$REDIS_PASSWORD\" ping"]
    interval: 10s
    start_period: 30s
    retries: 5
```

`scripts/check_prereqs.sh` relies on this health check and waits until Docker
marks the container `healthy` before it continues.

`redis-cli MODULE LIST` inside the container should show `search` (legacy `ft` on older stacks), confirming the RediSearch module is loaded. Use `docker exec -it $REDIS_CONTAINER_NAME redis-cli PING` to verify connectivity. Set `REDIS_CONTAINER_NAME` when the container name differs from the default.

Fluxibri normally runs Redis via Docker. Configure `packages.redis.io` and install `redis-stack-server` only when you need a persistent host service. The package sets up a systemd unit under `/var/lib/redis-stack`.

## 4. Fluxibri `.env`

Set the model cache path and Redis details:

```dotenv
MODEL_CACHE=/mnt/fluxibri-models
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_MODULES_DIR=modules
REDIS_CONTAINER_NAME=redis-stack
```

Copy `.env.example` to `.env` and adjust the paths and Hugging Face token
as needed. The `devstack` command loads this file automatically.

### Shared Model Directory

*Fluxibri loads weights from `${MODEL_CACHE}` first. The mount step only runs when the files are absent, using `scripts/mount_model_cache.sh` during startup.*

The large worker remains asleep until you uncomment `BIG_MODEL_PATH` in `.env`.

## 5. Launching the Stack

Run `fluxibri devstack` to build the docs index and start the services:

```bash
fluxibri devstack
```

Run `fluxibri up` next time to reuse the images.

Feathery automation: append `--auto-download` to grab missing weights on the fly.

Use `go run ./cmd/fluxibri prompt "Hallo Welt"` to confirm the stack
responds.

## 6. Local Sync Workaround

When the NFS share is unavailable you can mirror the models via `rsync`:

```bash
rsync -avz pi@raspi:/srv/fluxshare/models/ ./models/
export MODEL_CACHE=$(pwd)/models
```

## Takeaway

With a shared model cache and Redis Stack in place, `devstack`
should spin up the hummingbird's nest in one swift motion.
