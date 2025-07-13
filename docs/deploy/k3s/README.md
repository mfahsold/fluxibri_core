---
title: Fluxibri on K3s
summary: Minimal manifests and volumes for a small cluster.
updated: 2026-11-09
---

# Fluxibri on K3s

This folder contains minimal manifests to run Fluxibri with k3s. Create the cluster with `curl -sfL https://get.k3s.io | sh -` on the first node and join additional machines via the token from `/var/lib/rancher/k3s/server/node-token`.

Apply all manifests:

```bash
kubectl apply -f redis.yaml
kubectl apply -f orchestrator.yaml
kubectl apply -f worker-small.yaml
```

Images are pulled from `ghcr.io` by default. Adapt the paths if you host a private registry.

The repository contains `registries.yaml` with a mirror definition for a local
registry on port `5000`. Copy the file to `/etc/rancher/k3s/registries.yaml`
before starting K3s so containerd resolves image pulls locally:

```bash
sudo cp deploy/k3s/registries.yaml /etc/rancher/k3s/registries.yaml
sudo systemctl restart k3s
```

Set `REGISTRY_HOST` and `REGISTRY_PORT` in `.env` to match the mirror address so
build scripts push to the same location.

Restarting K3s is required whenever the registry configuration changes.

## Model cache and logs

*A tiny hummingbird settles on your storage and nudges you to share.*

Mount the model cache and log directories with `hostPath` or a
`PersistentVolume` so workers reuse models and write persistent logs.
Refer to [Samba_Share_Setup.md](../../technical/guides/Samba_Share_Setup.md) for
credentials and mounting instructions.

Example changes to `worker-small.yaml`:

```yaml
    spec:
      containers:
      - name: worker-small
        image: ghcr.io/fluxibri-worker_small:latest
        env:
        - name: REDIS_URL
          value: redis://flux-redis:6379/0
        volumeMounts:
        - mountPath: /root/fluxibri-models
          name: model-cache
        - mountPath: /app/logs
          name: logs
      volumes:
      - name: model-cache
        hostPath:
          path: /mnt/fluxshare/models
          type: DirectoryOrCreate
      - name: logs
        hostPath:
          path: /mnt/fluxshare/logs
          type: DirectoryOrCreate
```

