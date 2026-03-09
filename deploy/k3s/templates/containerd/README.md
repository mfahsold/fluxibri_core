# Containerd Registry Configuration Templates

These are K3s containerd registry configurations for different node scenarios.

## Files

| File | Use Case | NodePort |
|------|----------|----------|
| `registries-nodeport.yaml` | Nodes with flannel VXLAN issues | 30500 |
| `registries-nodeport-30501.yaml` | Nodes where port 30500 has issues | 30501 |

## Canonical Configuration

The **canonical** registry config is at:
```
deploy/k3s/core/system/registries.yaml
```

This uses the current registry **ClusterIP** on port `5000` and is pushed to all nodes via:
```bash
bash scripts/ops/push-registry-config.sh
```

## When to Use Templates

Use these templates only when a specific node cannot reach the ClusterIP:

1. **Test ClusterIP connectivity** from the node:
   ```bash
   curl -s "http://$(kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}'):5000/v2/_catalog"
   ```

2. **If ClusterIP fails**, use a template only as a temporary debugging fallback:
   ```bash
   # Prefer fixing config-global.yaml + push-registry-config.sh first.
   # Only hand-apply a template if you are isolating a single broken node path.
   ```

## Current Cluster State

```
Namespace: registry
Service: registry
ClusterIP: query live via kubectl
NodePort: 30500
DNS: registry.registry.svc.cluster.local:5000
```

## Updating IPs

If the registry Service is recreated, update the single source of truth in `deploy/k3s/config-global.yaml`, then rerun `bash scripts/ops/push-registry-config.sh`.

Get current ClusterIP:
```bash
kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}'
```

## Related Documentation

- [Service Endpoints Reference](../../../docs/3_reference/Service_Endpoints.md)
- [Local CI/CD Architecture](../../../docs/4_explanation/Local_CI_Registry_Concept.md)
