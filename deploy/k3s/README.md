# Fluxibri on K3s

This folder contains minimal manifests to run Fluxibri with k3s. Create the cluster with `curl -sfL https://get.k3s.io | sh -` on the first node and join additional machines via the token from `/var/lib/rancher/k3s/server/node-token`.

Apply all manifests:

```bash
kubectl apply -f redis.yaml
kubectl apply -f orchestrator.yaml
kubectl apply -f worker-small.yaml
```

Images are pulled from `ghcr.io` by default. Adapt the paths if you host a private registry.
