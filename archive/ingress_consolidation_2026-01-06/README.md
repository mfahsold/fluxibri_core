---
title: "Ingress Consolidation Archive"
summary: "Archived duplicate ingress configurations during DRY refactoring"
updated: 2026-01-06
---

# Ingress Consolidation Archive

## Context

Archived on 2026-01-06 as part of DRY refactoring to eliminate duplicate ingress configurations.

## Files Archived

### Grafana (3 duplicate ingress files → 1 canonical)
- `ingress-grafana.yaml` - Basic Traefik ingress
- `ingress-grafana-nginx.yaml` - NGINX ingress variant
- **Kept:** `monitoring-ingress.yaml` - Consolidated Prometheus + Grafana ingress

### Open WebUI (2 duplicate files → 1 canonical)
- `open-webui-nginx-ingress.yaml` - NGINX ingress variant
- **Kept:** `ingress-openwebui.yaml` - Traefik-based canonical ingress

## Why Archived

### DRY Violations
- Multiple ingress files for the same service
- Duplicate configuration across NGINX and Traefik
- Hardcoded hostnames instead of config-global.yaml references

### KISS Principles
- Traefik is the cluster standard (not NGINX)
- Single ingress class reduces complexity
- Consolidated configurations easier to maintain

## Migration Notes

### For Grafana
Use the consolidated ingress in `deploy/k3s/core/monitoring/monitoring-ingress.yaml`:
- Includes both Grafana and Prometheus
- Uses standard Traefik configuration
- TLS enabled with wildcard certificate

### For Open WebUI
Use `deploy/k3s/apps/open-webui/ingress-openwebui.yaml`:
- Traefik-based (cluster standard)
- TLS enabled
- Standard annotations

### New Ingress Template
All new ingress configurations should use:
- Template: `deploy/k3s/base/templates.yaml` (Template 7)
- Hostname from: `config-global.yaml` → `cluster.hostnames.<service>`
- Standard labels and annotations
- Prometheus monitoring enabled

## Recovery

If you need to restore NGINX ingress support:
```bash
# Restore archived file
cp archive/ingress_consolidation_2026-01-06/open-webui/open-webui-nginx-ingress.yaml \
   deploy/k3s/apps/open-webui/

# Apply
kubectl apply -f deploy/k3s/apps/open-webui/open-webui-nginx-ingress.yaml
```

## New DRY Pattern

```yaml
# In config-global.yaml
cluster:
  hostnames:
    myservice: "myservice.fluxibri.lan"

# In kustomization.yaml
replacements:
  - source:
      kind: ConfigMap
      name: config-global
      fieldPath: data.HOSTNAME_MYSERVICE
    targets:
      - select:
          kind: Ingress
          name: myservice
        fieldPaths:
          - spec.rules.0.host
          - spec.tls.0.hosts.0
```

## References

- **DRY Guide:** `AGENTS.md` § Core Principles § DRY
- **Template:** `deploy/k3s/base/templates.yaml`
- **Config:** `deploy/k3s/config-global.yaml`
- **Changelog:** `CHANGELOG.md` [2026-01-06]
