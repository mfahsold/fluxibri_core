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

Configure the package repository and install the service:

```bash
curl -fsSL https://packages.redis.io/gpg \
  | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg

echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] \
  https://packages.redis.io/deb jammy main" \
  | sudo tee /etc/apt/sources.list.d/redis.list

sudo apt-get update
sudo apt-get install redis-stack-server
```

`redis-cli MODULE LIST` should now show `search` (legacy `ft` on older stacks),
confirming the RediSearch module is loaded. Create a convenient symlink:

```bash
sudo ln -s /opt/redis-stack/bin/redis-cli /usr/local/bin/redis-cli
```

The package installs a systemd service so Redis starts automatically. The unit
uses the user `redis` with `/var/lib/redis-stack` as its working directory and
listens on port `6379`. Verify the setup with:

```bash
sudo systemctl status redis-stack-server
/opt/redis-stack/bin/redis-cli PING
```

## 4. Fluxibri `.env`

Set the model cache path and Redis details:

```dotenv
MODEL_CACHE=/mnt/fluxibri-models
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_MODULES_DIR=modules
```

Copy `.env.example` to `.env` and adjust the paths and Hugging Face token
as needed. The `devstack` command loads this file automatically.

*Feathery check:* `fluxibri devstack` looks for models under `${MODEL_CACHE}`
before it mounts `${MODEL_CACHE_SERVER}` or downloads new weights. The startup
calls `scripts/mount_model_cache.sh` when the files are missing. The large
worker remains asleep until you uncomment `BIG_MODEL_PATH` in `.env`.

## 5. Launching the Stack

Run the helper script to fetch `redisearch.so`, build the docs index and
start the services:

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
