---
title: Raspberry Pi NFS Share
summary: Verify and mount the shared model directory across all nodes.
updated: 2026-07-11
---

# Raspberry Pi NFS Share

Tiny wings hover above a single branch, ready to share their nectar.

This guide shows how to confirm the NFS export on the Raspberry Pi and mount it on each Fluxibri node.

## 1. Confirm the export

On the Raspberry Pi, check that `/srv/models` is exported:

```bash
showmount -e
```

Ensure `/etc/exports` contains a line like:

```bash
/srv/models 192.168.2.0/24(rw,sync,no_subtree_check,no_root_squash)
```

Reload the export table:

```bash
sudo exportfs -ra
```

### Set permissive rights

The export maps all clients to the `nobody` user. Grant write access by
opening the directory:

```bash
sudo chown root:root /srv/models
sudo chmod 0777 /srv/models
```
This prevents permission errors when workers upload models.

## 2. Mount from a worker

Tiny wings flutter over the LAN to test the share.

On a worker node run:

```bash
sudo umount /mnt/fluxibri-models || true
sudo mount -t nfs4 192.168.2.22:/srv/models /mnt/fluxibri-models
ls -l /mnt/fluxibri-models
```

You should see `hello_from_pi.txt` alongside `lost+found` and other model files.

## 3. Persist the mount

Add the share to `/etc/fstab` so it survives reboots:

```bash
# Fluxibri Model Share
192.168.2.22:/srv/models /mnt/fluxibri-models nfs defaults,_netdev 0 0
```

Apply the entry:

```bash
sudo mount -a
```

## 4. Update Fluxibri

Set your environment to point at the mounted directory:

```bash
MODEL_CACHE=/mnt/fluxibri-models
ONNX_MODEL_PATH=${MODEL_CACHE}/phi3-mini-4k-instruct-cpu-int4-rtn-block-32-acc-level-4.onnx
```
If you want `fluxi build` to mount the share automatically, add

```bash
MODEL_CACHE_SERVER=192.168.2.22:/srv/models
```
to your `.env`.

Restart the services to pick up the change:

```bash
sudo systemctl restart fluxibri-orchestrator
sudo systemctl restart fluxibri-worker-small
sudo systemctl restart fluxibri-worker-big
```

## Takeaway

A single Pi now feeds the entire flock. Each worker mounts the same directory and pulls models directly from `/srv/models` after every boot.

