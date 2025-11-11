---
title: "Traefik Quick Reference"
summary: "Quick commands for managing Traefik ingress controller"
updated: 2025-11-11
---

## Current Configuration

- **Type**: NodePort Deployment
- **Node**: raspillm8850 (192.168.1.13)
- **Ports**:
  - HTTP: NodePort 30551
  - HTTPS: NodePort 31838
- **Access URLs**:
  - `http://fluxibri.lan:30551`
  - `http://192.168.1.13:30551`

## Common Commands

### Status Checks

```bash
# Check Traefik pod
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik -o wide

# Check service
kubectl get svc -n kube-system traefik

# Check all ingress routes
kubectl get ingress --all-namespaces

# Test connectivity
curl -I http://192.168.1.13:30551
```

### Restart/Update

```bash
# Update configuration
helm upgrade traefik traefik/traefik \
  -n kube-system \
  -f traefik-values.yaml

# Force restart pod
kubectl rollout restart deployment traefik -n kube-system

# Delete and recreate
kubectl delete pod -n kube-system -l app.kubernetes.io/name=traefik
```

### Logs and Debugging

```bash
# View logs
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik --tail=100 -f

# Check ingress status
kubectl describe ingress -n kubeai-system splash-screen

# Test backend connectivity
kubectl run test-curl --image=curlimages/curl --rm -it -- \
  curl -v http://traefik.kube-system.svc.cluster.local
```

### Configuration

```bash
# View current values
helm get values traefik -n kube-system

# Edit values file
vim traefik-values.yaml

# Apply changes
helm upgrade traefik traefik/traefik \
  -n kube-system \
  -f traefik-values.yaml
```

## Troubleshooting

### Traefik Pod Not Running

```bash
# Check events
kubectl describe pod -n kube-system -l app.kubernetes.io/name=traefik

# Check node resources
kubectl describe node raspillm8850
```

### 404 Errors

```bash
# Check if ingress exists
kubectl get ingress --all-namespaces | grep <hostname>

# Verify ingress configuration
kubectl describe ingress -n <namespace> <ingress-name>

# Check backend service
kubectl get svc -n <namespace> <service-name>
```

### Service Unreachable

```bash
# Test NodePort directly
curl -v http://192.168.1.13:30551

# Check service endpoints
kubectl get endpoints -n kube-system traefik

# Verify pod is running
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik
```

## Quick Fixes

### Traefik Stuck in Pending

```bash
# Force delete and recreate
kubectl delete pod -n kube-system -l app.kubernetes.io/name=traefik --force --grace-period=0

# Wait for new pod
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik -w
```

### Port 80 Not Working (Use NodePort)

```bash
# Access via NodePort instead
curl http://192.168.1.13:30551

# Or configure UniFi gateway port forwarding:
# External 80 → 192.168.1.13:30551
# External 443 → 192.168.1.13:31838
```

## Configuration Files

- **Helm Values**: `/home/codeai/fluxibri_core/traefik-values.yaml`
- **Documentation**: `/home/codeai/fluxibri_core/docs/infrastructure/TRAEFIK_NODEPORT_SOLUTION.md`

## Related Services

- **DNS**: UniFi UCG Gateway (192.168.1.1) - Local DNS for `*.fluxibri.lan`
- **Ingresses**: 8 routes (fluxibri.lan, openwebui.fluxibri.lan, grafana.fluxibri.lan, etc.)
- **Backend Services**: KubeAI, Open WebUI, Grafana, SearxNG, n8n, ComfyUI

## Access Pattern

```text
External Request → fluxibri.lan:30551
                      ↓
              192.168.1.13:30551 (NodePort)
                      ↓
              Traefik Pod (raspillm8850)
                      ↓
              Ingress Route Matching
                      ↓
              Backend Service
```

---

**Last Updated**: 2025-11-11
**Status**: ✅ Working
**Access**: `http://fluxibri.lan:30551`
