---
title: "Private Registry Configuration"
summary: "Canonical registry workflow for the active Fluxibri K3s cluster."
updated: 2026-03-09
---

# Private Registry Configuration

The registry contract is config-driven. Use [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml) for the canonical registry values and [CLUSTER_STATE.md](/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md) for the live node map.

Current active registry path:
- service DNS: `registry.registry.svc.cluster.local:5000`
- external push path: `192.168.1.12:30500`

## Quick Start

```bash
docker build -t my-app:v1 .
docker tag my-app:v1 registry.registry.svc.cluster.local:5000/my-app:v1
docker push registry.registry.svc.cluster.local:5000/my-app:v1
kubectl set image deployment/my-app my-app=registry.registry.svc.cluster.local:5000/my-app:v1
```

## Canonical node configuration

Do not use the old ad-hoc push script anymore.

Use:

```bash
bash scripts/ops/push-registry-config.sh
bash scripts/ops/push-registry-config.sh --check
```

That script already:
- resolves node users from `config-global.yaml`
- handles the Jetson exception `codeaijetson`
- writes drift-aware `hosts.toml`
- restarts runtimes only when needed

## Verify registry reachability

```bash
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog
kubectl get pods -n registry
```

## Check node-side config

Example control plane:

```bash
ssh codeai@192.168.1.12 "sudo cat /etc/rancher/k3s/registries.yaml"
```

Example Jetson:

```bash
ssh codeaijetson@192.168.1.105 "sudo cat /etc/rancher/k3s/registries.yaml"
```

## Disk usage and backup

```bash
ssh codeai@192.168.1.12 "du -sh /var/lib/registry"
ssh codeai@192.168.1.12 "tar czf - /var/lib/registry" > registry-backup-$(date +%Y%m%d).tar.gz
```

## Troubleshooting

If a node cannot pull images:

```bash
bash scripts/ops/push-registry-config.sh --check
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog
kubectl describe pod <pod-name>
```

If the registry service IP changes, update only the single source of truth in [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml), then rerun `push-registry-config.sh`.

