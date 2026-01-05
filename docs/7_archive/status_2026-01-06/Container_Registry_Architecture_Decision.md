---
title: "Container Registry Architecture Decision"
summary: SOTA container registry strategy for K3s clusters - comparing options and documenting our approach
updated: 2025-12-02
---

# Container Registry Architecture Decision

## TL;DR

**Empfehlung für Fluxibri-Cluster:**
1. **Embedded Spegel Mirror** (K3s built-in) für P2P Image-Sharing zwischen Nodes
2. **Zot Registry** als leichtgewichtige private Registry für eigene Images
3. **Wildcard TLS** mit selbstsigniertem CA für alle Registry-Endpunkte

## Optionen-Vergleich

### Option A: Docker Registry (registry:2) ❌

Das ist unser aktuelles Setup.

| Aspekt      | Bewertung                                    |
| ----------- | -------------------------------------------- |
| Komplexität | Mittel - manuelles TLS-Setup, PVC-Management |
| Ressourcen  | ~50-100MB RAM                                |
| Features    | Minimal - nur Push/Pull                      |
| Wartung     | Hoch - keine Garbage Collection, keine UI    |
| SOTA        | Nein - veraltet, keine aktive Entwicklung    |

**Probleme:**
- Kein Garbage Collection ohne externe Tools
- Keine Web-UI für Image-Verwaltung
- Keine Vulnerability Scanning
- Keine Image Signing/Verification

### Option B: Harbor ❌

Enterprise-grade Registry mit vielen Features.

| Aspekt      | Bewertung                                          |
| ----------- | -------------------------------------------------- |
| Komplexität | Hoch - viele Komponenten (Redis, PostgreSQL, etc.) |
| Ressourcen  | ~2-4GB RAM minimum                                 |
| Features    | Vollständig - Scanning, Replication, RBAC          |
| Wartung     | Mittel - gute Automatisierung                      |
| SOTA        | Ja - aber Overkill für kleine Cluster              |

**Probleme:**
- Zu ressourcenintensiv für Edge/Homelab
- Komplex für unser Szenario
- Viele unnötige Features

### Option C: Zot Registry ✅

OCI-native, leichtgewichtige Registry (CNCF Incubating).

| Aspekt      | Bewertung                                  |
| ----------- | ------------------------------------------ |
| Komplexität | Niedrig - Single Binary                    |
| Ressourcen  | ~20-50MB RAM                               |
| Features    | Modern - OCI Artifacts, Cosign, SBOM       |
| Wartung     | Niedrig - automatische GC, einfache Config |
| SOTA        | Ja - aktive Entwicklung, CNCF-backed       |

**Vorteile:**
- Single static binary (Go)
- Native OCI Artifacts Support
- Integriertes Vulnerability Scanning (optional)
- Automatische Garbage Collection
- Web UI (zui)
- ARM64 Support

### Option D: K3s Embedded Spegel Mirror ✅

Built-in P2P Image Distribution (GA seit Dezember 2024).

| Aspekt      | Bewertung                    |
| ----------- | ---------------------------- |
| Komplexität | Minimal - nur Flag setzen    |
| Ressourcen  | ~10MB RAM pro Node           |
| Features    | P2P Sharing, Air-gap Support |
| Wartung     | Keine - automatisch          |
| SOTA        | Ja - neueste K3s Feature     |

**Vorteile:**
- Keine zusätzliche Infrastruktur
- Automatisches Image-Sharing zwischen Nodes
- Reduziert externe Registry-Zugriffe
- Perfekt für Air-gap Szenarien

**Einschränkungen:**
- Read-only (kein `docker push`)
- Erfordert initiales Image auf mindestens einem Node

## Empfohlene Architektur (Hybrid)

```
┌─────────────────────────────────────────────────────────────────────────┐
│                           K3s Cluster                                    │
│                                                                          │
│  ┌─────────────────────────────────────────────────────────────────┐   │
│  │              Spegel P2P Mesh (embedded in K3s)                   │   │
│  │                                                                   │   │
│  │   Node A ◄────────► Node B ◄────────► Node C ◄────────► Node D  │   │
│  │   (images)          (images)          (images)          (images) │   │
│  │                                                                   │   │
│  └─────────────────────────────────────────────────────────────────┘   │
│                              ▲                                           │
│                              │ Pull cached images                        │
│                              │                                           │
│  ┌───────────────────────────┴───────────────────────────────────┐     │
│  │                    Zot Registry (optional)                      │     │
│  │                                                                  │     │
│  │  - Custom built images (montage-ai, fluxibri-*)                │     │
│  │  - OCI Artifacts (Helm Charts, SBOMs)                          │     │
│  │  - Vulnerability Scanning                                       │     │
│  │  - Web UI for management                                        │     │
│  │                                                                  │     │
│  └──────────────────────────────────────────────────────────────────┘     │
│                              ▲                                           │
│                              │ Push                                      │
└──────────────────────────────┼──────────────────────────────────────────┘
                               │
                    ┌──────────┴──────────┐
                    │   Build Pipeline     │
                    │   (Kaniko/Docker)    │
                    └─────────────────────┘
```

## Implementation Plan

### Phase 1: Enable Spegel (Minimal Effort, High Value)

Aktiviere das eingebettete P2P Registry Mirror:

```bash
# Auf dem K3s Server Node (Control Plane)
sudo vi /etc/rancher/k3s/config.yaml
```

```yaml
# /etc/rancher/k3s/config.yaml
embedded-registry: true
```

```bash
# Restart K3s Server
sudo systemctl restart k3s

# Auf allen Agent Nodes: registries.yaml erstellen
sudo tee /etc/rancher/k3s/registries.yaml << 'EOF'
mirrors:
  "*":  # Wildcard - alle Registries werden gespiegelt
  docker.io:
  ghcr.io:
  registry.k8s.io:
  quay.io:
EOF

# Restart K3s Agents
sudo systemctl restart k3s-agent
```

**Verifizierung:**
```bash
# Prüfen ob Spegel läuft
kubectl get pods -n kube-system | grep spegel

# Image auf einem Node pullen
kubectl run test --image=nginx:alpine --rm -it -- echo "works"

# Image sollte jetzt auf allen Nodes verfügbar sein
```

### Phase 2: Deploy Zot Registry (für eigene Images)

```yaml
# deploy/k3s/zot-registry/kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

namespace: registry
resources:
  - namespace.yaml
  - deployment.yaml
  - service.yaml
  - ingress.yaml
  - pvc.yaml
  - configmap.yaml

configMapGenerator:
  - name: zot-config
    files:
      - config.json
```

```yaml
# deploy/k3s/zot-registry/deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: zot
  namespace: registry
spec:
  replicas: 1
  selector:
    matchLabels:
      app: zot
  template:
    metadata:
      labels:
        app: zot
    spec:
      containers:
      - name: zot
        image: ghcr.io/project-zot/zot-linux-amd64:v2.1.11
        ports:
        - containerPort: 5000
        volumeMounts:
        - name: config
          mountPath: /etc/zot
        - name: data
          mountPath: /var/lib/registry
        resources:
          requests:
            memory: "64Mi"
            cpu: "100m"
          limits:
            memory: "256Mi"
            cpu: "500m"
        livenessProbe:
          httpGet:
            path: /v2/
            port: 5000
          initialDelaySeconds: 5
        readinessProbe:
          httpGet:
            path: /v2/
            port: 5000
      volumes:
      - name: config
        configMap:
          name: zot-config
      - name: data
        persistentVolumeClaim:
          claimName: zot-data
```

```json
// config.json für Zot
{
  "distSpecVersion": "1.1.1",
  "storage": {
    "rootDirectory": "/var/lib/registry",
    "gc": true,
    "gcDelay": "1h",
    "gcInterval": "24h"
  },
  "http": {
    "address": "0.0.0.0",
    "port": "5000"
  },
  "log": {
    "level": "info"
  },
  "extensions": {
    "ui": {
      "enable": true
    },
    "search": {
      "enable": true
    }
  }
}
```

### Phase 3: Migrate from Docker Registry to Zot

```bash
# 1. Export existing images
skopeo sync --src docker --dest dir \
  192.168.1.16:30500/montage-ai:latest \
  /tmp/registry-backup/

# 2. Import to Zot
skopeo sync --src dir --dest docker \
  /tmp/registry-backup/ \
  zot.registry.svc.cluster.local:5000/

# 3. Update Deployments to use new registry
# 4. Decommission old registry
```

## TLS Strategy (DRY)

### Single CA for All Internal Services

```bash
# Generate once, use everywhere
mkdir -p /etc/fluxibri/pki

# CA (10 year validity)
openssl req -x509 -nodes -days 3650 \
  -newkey rsa:4096 \
  -keyout /etc/fluxibri/pki/ca.key \
  -out /etc/fluxibri/pki/ca.crt \
  -subj "/CN=Fluxibri Internal CA"

# Wildcard cert for *.internal.fluxibri.local
openssl req -nodes -newkey rsa:4096 \
  -keyout /etc/fluxibri/pki/wildcard.key \
  -out /etc/fluxibri/pki/wildcard.csr \
  -subj "/CN=*.internal.fluxibri.local" \
  -addext "subjectAltName=DNS:*.internal.fluxibri.local,DNS:internal.fluxibri.local"

openssl x509 -req -days 365 \
  -in /etc/fluxibri/pki/wildcard.csr \
  -CA /etc/fluxibri/pki/ca.crt \
  -CAkey /etc/fluxibri/pki/ca.key \
  -CAcreateserial \
  -out /etc/fluxibri/pki/wildcard.crt
```

### Distribute CA via Kubernetes Secret

```bash
kubectl create secret generic fluxibri-ca \
  --from-file=ca.crt=/etc/fluxibri/pki/ca.crt \
  -n kube-system

# Make available to all namespaces via ClusterRole
```

## Configuration Files

### /etc/rancher/k3s/registries.yaml (SOTA Template)

```yaml
# K3s Registry Configuration
# DRY: Single config file for all registry access
# KISS: Minimal configuration, rely on Spegel for caching

mirrors:
  # Enable P2P mirroring for all public registries
  "*":
  docker.io:
  ghcr.io:
  registry.k8s.io:
  quay.io:
  gcr.io:
  
  # Private registry (Zot)
  "registry.internal.fluxibri.local":
    endpoint:
      - "https://zot.registry.svc.cluster.local:5000"

configs:
  # Wildcard TLS config for internal services
  "*.internal.fluxibri.local":
    tls:
      ca_file: "/etc/rancher/k3s/fluxibri-ca.crt"
  
  # Specific config for Zot registry
  "zot.registry.svc.cluster.local:5000":
    tls:
      ca_file: "/etc/rancher/k3s/fluxibri-ca.crt"
```

## Monitoring & Observability

### Prometheus Metrics

Zot exposes metrics at `/metrics`:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: zot-registry
  namespace: registry
spec:
  selector:
    matchLabels:
      app: zot
  endpoints:
  - port: http
    path: /metrics
```

### Key Metrics to Monitor

- `zot_repo_storage_bytes` - Storage per repository
- `zot_http_requests_total` - Request count by method/status
- `zot_gc_duration_seconds` - Garbage collection duration

## Security Checklist

- [ ] TLS enabled for all registry endpoints
- [ ] CA certificate distributed to all nodes
- [ ] Network policies restrict registry access
- [ ] Image signing enabled (cosign)
- [ ] Vulnerability scanning configured
- [ ] RBAC for registry access
- [ ] Audit logging enabled

## Migration Checklist

- [ ] Enable Spegel on K3s server
- [ ] Create registries.yaml on all nodes
- [ ] Deploy Zot registry
- [ ] Migrate images from Docker Registry
- [ ] Update deployment manifests
- [ ] Decommission Docker Registry
- [ ] Document final architecture

## References

- [K3s Private Registry Configuration](https://docs.k3s.io/installation/private-registry)
- [K3s Embedded Registry Mirror (Spegel)](https://docs.k3s.io/installation/registry-mirror)
- [Zot Registry Documentation](https://zotregistry.dev/)
- [Spegel Project](https://github.com/spegel-org/spegel)
- [OCI Distribution Specification](https://github.com/opencontainers/distribution-spec)
