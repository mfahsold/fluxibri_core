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

This uses **ClusterIP** (10.43.173.243:5000) and is pushed to all nodes via:
```bash
./scripts/ops/push-registries.sh [--restart]
```

## When to Use Templates

Use these templates only when a specific node cannot reach the ClusterIP:

1. **Test ClusterIP connectivity** from the node:
   ```bash
   curl -s http://10.43.173.243:5000/v2/_catalog
   ```

2. **If ClusterIP fails**, use NodePort template:
   ```bash
   # Copy template to node
   scp deploy/k3s/templates/containerd/registries-nodeport.yaml codeai@<node-ip>:/tmp/registries.yaml
   ssh codeai@<node-ip> 'sudo mv /tmp/registries.yaml /etc/rancher/k3s/registries.yaml && sudo systemctl restart k3s-agent'
   ```

## Current Cluster State

```
Namespace: registry
Service: registry
ClusterIP: 10.43.173.243
NodePort: 30500
DNS: registry.registry.svc.cluster.local:5000
```

## Updating IPs

If the registry Service is recreated, update the ClusterIP in:
1. `deploy/k3s/core/system/registries.yaml` (canonical)
2. Templates if needed

Get current ClusterIP:
```bash
kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}'
```

## Related Documentation

- [Service Endpoints Reference](../../../docs/3_reference/Service_Endpoints.md)
- [Local CI/CD Architecture](../../../docs/4_explanation/Local_CI_Registry_Concept.md)
