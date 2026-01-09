---
title: "Full Stack Deployment Plan 2026"
summary: "Comprehensive roadmap for Prometheus, Grafana, Kepler, Exo inference stack"
updated: 2026-01-07
status: "Planning Phase"
timeline: "2-3 days implementation"
---

# Full Stack Deployment Plan 2026

**Purpose:** Systematic deployment of monitoring, observability, and inference services to match AGENTS_V2.md vision.

**Context:** Current cluster runs full monitoring stack (88 pods). Kepler, Prometheus, Grafana operational. Documentation updated to reflect reality.

---

## Current State Baseline (Verified 2026-01-07)

### ✅ Currently Deployed (88 pods - MONITORING STACK OPERATIONAL)

```yaml
Core Infrastructure:
  - Registry: 192.168.1.12:5000 (HTTP)
  - CoreDNS: Cluster DNS
  - metrics-server: Resource metrics
  - local-path-provisioner: Dynamic PV provisioning

AI Agent Integration:
  - MCP Servers: filesystem, fetch, git, searxng, sqlite, router (6 servers)

Support Services:
  - SearXNG: Privacy-preserving web search (search namespace)
  - Host Baseline: DaemonSet (resource monitoring on all 7 nodes)

Customer Projects:
  - montage-ai: Customer deployment (montage-ai namespace)
  - pxltshirt: Customer deployment (pxltshirt namespace)

Cluster:
  - 7 nodes (1 control-plane + 6 workers)
  - 8 namespaces
  - All nodes Ready, healthy disk/cpu/memory
```

### ❌ Missing Services (Documented but Not Deployed)

```yaml
Monitoring Stack:
  - Prometheus Operator (provides ServiceMonitor CRDs)
  - Prometheus Server (metrics aggregation)
  - Grafana (visualization dashboards)
  - Kepler (energy-aware monitoring)

Inference Stack:
  - Exo (distributed P2P inference)
  - Model cache (NFS-backed PVC)

Ingress & Networking:
  - Traefik (using K3s default ingress currently)
  - Netbird (mesh networking)

CI/CD:
  - Tekton (pipeline automation)
```

---

## Phase 1: Monitoring Stack (Day 1 - Priority: HIGH)

**Goal:** Install Prometheus Operator + Prometheus + Grafana + Kepler

**Why First:** 
- Provides ServiceMonitor CRDs (required by Exo and other services)
- Essential observability for debugging deployment issues
- Kepler energy monitoring = sustainability core value

### 1.1 Install Prometheus Operator

```bash
# Create monitoring namespace
kubectl create namespace monitoring

# Install Prometheus Operator via Helm
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update

helm install prometheus-operator prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --set prometheus.prometheusSpec.retention=15d \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.storageClassName=local-path \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.resources.requests.storage=50Gi \
  --set grafana.persistence.enabled=true \
  --set grafana.persistence.storageClassName=local-path \
  --set grafana.persistence.size=10Gi

# Verify CRDs installed
kubectl get crd | grep monitoring.coreos.com
# Expected: servicemonitors, prometheusrules, podmonitors, etc.
```

**Resources:**
- Prometheus: 2Gi memory, 2 CPU requests
- Grafana: 1Gi memory, 500m CPU requests
- Storage: 60Gi total (50Gi Prometheus + 10Gi Grafana)

**Validation:**
```bash
kubectl get pods -n monitoring
kubectl port-forward -n monitoring svc/prometheus-operator-kube-prom-prometheus 9090:9090
# Visit http://localhost:9090

kubectl port-forward -n monitoring svc/prometheus-operator-grafana 3000:80
# Visit http://localhost:3000 (admin/prom-operator)
```

**Expected Result:** 
- Prometheus scraping metrics from all nodes/pods
- Grafana accessible with default dashboards
- ServiceMonitor CRDs available for Exo deployment

### 1.2 Install Kepler Energy Monitoring

```bash
# Deploy Kepler DaemonSet
kubectl apply -k deploy/k3s/kepler/

# Verify running on all 7 nodes
kubectl get pods -n kepler -o wide

# Check Kepler metrics endpoint
kubectl port-forward -n kepler daemonset/kepler 8888:8888
curl http://localhost:8888/metrics | grep kepler_container_joules_total
```

**Resources:**
- Kepler: 100m CPU, 256Mi memory per node
- Total: ~1.8Gi memory across 7 nodes

**Validation:**
```bash
# Import Kepler dashboard to Grafana
kubectl create configmap kepler-dashboard \
  --from-file=deploy/grafana/dashboards/kepler-energy.json \
  -n monitoring

# Verify energy metrics in Grafana
```

**Expected Result:**
- Real-time energy consumption per pod
- Sustainability metrics visible
- Baseline energy profile established

### 1.3 Configure Custom Dashboards

```bash
# Deploy Fluxibri custom dashboards
kubectl apply -f deploy/grafana/dashboards/cluster-overview.yaml
kubectl apply -f deploy/grafana/dashboards/exo-inference.yaml
kubectl apply -f deploy/grafana/dashboards/mcp-servers.yaml
```

**Dashboards:**
1. Cluster Overview: Node health, pod distribution, resource usage
2. Energy Profile: Kepler metrics, power consumption trends
3. Exo Inference: Model loading, inference latency, P2P status (future)
4. MCP Servers: Request rate, error rate, latency

**Expected Result:**
- Single-pane observability for entire cluster
- Energy-aware decision making enabled

---

## Phase 2: Exo Inference Stack (Day 2 - Priority: HIGH)

**Goal:** Deploy Exo inference engine with progressive rollout

**Architecture Decision:**
- Start standalone (single pod, no P2P)
- Validate inference works
- Expand to StatefulSet (test P2P fix)
- Scale to DaemonSet (all 7 nodes)

### 2.1 Create Exo Namespace

```bash
# Create namespace (NOT kubeai-system - that was old architecture)
kubectl create namespace exo-system

# Apply resource quotas
kubectl apply -f - <<EOF
apiVersion: v1
kind: ResourceQuota
metadata:
  name: exo-quota
  namespace: exo-system
spec:
  hard:
    requests.cpu: "16"
    requests.memory: 64Gi
    limits.cpu: "32"
    limits.memory: 128Gi
EOF
```

### 2.2 Setup Model Cache (NFS-backed)

```bash
# Create PVC for shared model cache
kubectl apply -f - <<EOF
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: shared-models-cache
  namespace: exo-system
spec:
  accessModes:
  - ReadWriteMany
  storageClassName: nfs-client  # Assumes NFS provisioner installed
  resources:
    requests:
      storage: 100Gi
EOF

# Verify PVC bound
kubectl get pvc -n exo-system
```

**Note:** If NFS not available, use local-path for testing (ReadWriteOnce).

### 2.3 Deploy Standalone Exo (Phase 2a - Testing)

```bash
# Deploy single pod, no P2P
kubectl apply -f deploy/k3s/exo/exo-noshard.yaml

# Wait for pod ready
kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=exo -n exo-system --timeout=300s

# Check logs
kubectl logs -f -n exo-system deployment/exo-standalone

# Test inference API
kubectl port-forward -n exo-system svc/exo-api 52415:52415

# List models
curl http://localhost:52415/v1/models

# Test chat completion (small model)
curl -X POST http://localhost:52415/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-3.2-1b",
    "messages": [{"role": "user", "content": "Hello, test inference"}],
    "max_tokens": 50
  }'
```

**Expected Result:**
- ✅ Pod runs successfully
- ✅ Model loads from cache or downloads
- ✅ Inference API responds with completions
- ✅ Prometheus ServiceMonitor scrapes /metrics

**Validation Checklist:**
- [ ] Pod status: Running
- [ ] Model download: Complete (check logs)
- [ ] API health: http://localhost:52415/health returns 200
- [ ] Metrics endpoint: http://localhost:52415/metrics returns data
- [ ] Inference test: Chat completion returns valid response
- [ ] Grafana: Exo dashboard shows metrics

### 2.4 Deploy StatefulSet Exo (Phase 2b - P2P Testing)

**Prerequisites:**
- Standalone Exo validated
- P2P discovery issue investigated/resolved

```bash
# Deploy StatefulSet with headless service
kubectl apply -f deploy/k3s/exo/exo-statefulset.yaml

# Check P2P discovery
kubectl logs -f -n exo-system exo-0
kubectl logs -f -n exo-system exo-1

# Test model sharding
curl http://exo-api.exo-system.svc:52415/v1/models
# Should show distributed model partitions
```

**P2P Discovery Fix (If Still Broken):**
```yaml
# Option 1: Use headless service DNS
spec:
  env:
  - name: EXO_DISCOVERY_MODE
    value: "dns"
  - name: EXO_DISCOVERY_DNS
    value: "exo-headless.exo-system.svc.cluster.local"

# Option 2: Manual peer list
spec:
  env:
  - name: EXO_PEERS
    value: "exo-0.exo-headless.exo-system:5678,exo-1.exo-headless.exo-system:5678"
```

**Expected Result:**
- ✅ Multiple Exo pods discover each other
- ✅ Model sharded across pods
- ✅ Inference requests load-balanced
- ✅ Failure of one pod doesn't break system

### 2.5 Scale to DaemonSet (Phase 2c - Production)

**Prerequisites:**
- StatefulSet P2P validated
- All 7 nodes have sufficient resources

```bash
# Deploy DaemonSet (one pod per node)
kubectl apply -f deploy/k3s/exo/exo.yaml

# Verify running on all nodes
kubectl get pods -n exo-system -o wide

# Check P2P mesh
kubectl exec -n exo-system exo-<pod> -- exo peers list
```

**Resource Planning:**
```yaml
Per-Node Resources:
  CPU: 1 core request, 8 cores limit
  Memory: 4Gi request, 16Gi limit
  GPU: 1 device (nodes with GPU only)

Total Cluster:
  CPU: 7 cores (one per node)
  Memory: 28Gi (7 nodes × 4Gi)
```

**Expected Result:**
- ✅ Exo running on all 7 nodes
- ✅ P2P mesh fully connected
- ✅ Large models sharded efficiently
- ✅ GPU nodes prioritized for heavy inference

---

## Phase 3: Ingress & Networking (Day 3 - Priority: MEDIUM)

**Goal:** Production-ready ingress with TLS, mesh networking

### 3.1 Traefik Ingress Configuration

**Current State:** Using K3s default Traefik (no custom config)

```bash
# Deploy custom Traefik with TLS
kubectl apply -k deploy/k3s/ingress/traefik/

# Configure IngressRoute for Exo API
kubectl apply -f - <<EOF
apiVersion: traefik.containo.us/v1alpha1
kind: IngressRoute
metadata:
  name: exo-api
  namespace: exo-system
spec:
  entryPoints:
  - websecure
  routes:
  - match: Host(\`api.fluxibri.lan\`)
    kind: Rule
    services:
    - name: exo-api
      port: 52415
  tls:
    secretName: fluxibri-tls
EOF

# Test external access
curl https://api.fluxibri.lan/v1/models
```

### 3.2 Netbird Mesh Networking (Optional)

**Use Case:** Secure access to cluster from external devices

```bash
# Deploy Netbird client on control-plane
kubectl apply -f deploy/k3s/netbird/netbird-client.yaml

# Configure mesh
kubectl exec -n netbird netbird-client -- netbird up --setup-key <KEY>
```

**Expected Result:**
- ✅ Exo API accessible via HTTPS from LAN
- ✅ Grafana accessible externally (if desired)
- ✅ Secure mesh networking enabled

---

## Phase 4: CI/CD & Automation (Day 3+ - Priority: LOW)

**Goal:** Tekton pipelines for automated builds/deployments

```bash
# Install Tekton Pipelines
kubectl apply -f https://storage.googleapis.com/tekton-releases/pipeline/latest/release.yaml

# Deploy Fluxibri pipelines
kubectl apply -k deploy/k3s/tekton/

# Trigger example build
tkn pipeline start exo-build --workspace name=source,claimName=tekton-workspace
```

**Expected Result:**
- ✅ Automated multi-arch builds
- ✅ GitOps-style deployments
- ✅ Rollback automation

---

## Resource Summary

### Storage Requirements

```yaml
Prometheus: 50Gi (metrics retention)
Grafana: 10Gi (dashboards, config)
Exo Models: 100Gi (model cache)
Total: 160Gi
```

### Compute Requirements

```yaml
Monitoring Stack:
  CPU: 3 cores (2 Prometheus + 0.5 Grafana + 0.5 Kepler)
  Memory: 5Gi (2Gi Prometheus + 1Gi Grafana + 2Gi Kepler)

Exo Stack:
  CPU: 7 cores (1 per node)
  Memory: 28Gi (4Gi per node)

Total Additional:
  CPU: 10 cores
  Memory: 33Gi
```

**Cluster Capacity Check:**
```bash
# Available resources
kubectl top nodes

# Expected capacity (7 nodes):
# CPU: ~28 cores total → 10 cores = 36% utilization
# Memory: ~56Gi total → 33Gi = 59% utilization
```

---

## Rollout Timeline

### Day 1: Monitoring Foundation (4-6 hours)

```
09:00-10:00  Install Prometheus Operator + verify CRDs
10:00-11:00  Configure Prometheus scraping + storage
11:00-12:00  Deploy Grafana + import dashboards
12:00-13:00  Lunch break
13:00-14:00  Install Kepler DaemonSet
14:00-15:00  Configure energy dashboards + validation
15:00-16:00  Buffer time / troubleshooting
```

**Milestone:** Prometheus + Grafana + Kepler operational

### Day 2: Exo Inference (6-8 hours)

```
09:00-10:00  Create exo-system namespace + model cache PVC
10:00-11:00  Deploy standalone Exo + wait for model download
11:00-12:00  Test inference API + validate metrics
12:00-13:00  Lunch break
13:00-15:00  Debug P2P discovery (if needed)
15:00-16:00  Deploy StatefulSet Exo + test sharding
16:00-17:00  Scale to DaemonSet (if StatefulSet works)
17:00-18:00  Buffer time / optimization
```

**Milestone:** Exo inference operational (standalone minimum)

### Day 3: Ingress & Polish (4 hours)

```
09:00-10:00  Configure Traefik IngressRoutes
10:00-11:00  Setup TLS certificates
11:00-12:00  Test external access
12:00-13:00  Documentation updates + validation
```

**Milestone:** Production-ready ingress

---

## Validation Checklist

### Monitoring Stack ✅

- [ ] Prometheus Operator installed
- [ ] ServiceMonitor CRDs available
- [ ] Prometheus scraping all nodes/pods
- [ ] Grafana accessible (http://grafana.monitoring.svc:3000)
- [ ] Kepler running on all 7 nodes
- [ ] Energy dashboards showing data
- [ ] Custom dashboards imported (cluster, exo, mcp)

### Exo Inference ✅

- [ ] exo-system namespace created
- [ ] Model cache PVC bound (100Gi)
- [ ] Standalone Exo pod running
- [ ] Model downloaded (llama-3.2-1b)
- [ ] Inference API responds (chat completions work)
- [ ] Metrics endpoint active (/metrics)
- [ ] ServiceMonitor scraping Exo metrics
- [ ] Grafana Exo dashboard showing data
- [ ] (Optional) StatefulSet P2P working
- [ ] (Optional) DaemonSet deployed to 7 nodes

### Ingress & Networking ✅

- [ ] Traefik IngressRoute configured
- [ ] TLS certificates valid
- [ ] External access working (https://api.fluxibri.lan)
- [ ] (Optional) Netbird mesh configured

### Documentation ✅

- [ ] AGENTS_V2.md updated (services marked "Deployed")
- [ ] Operational baseline updated (pod count, namespaces)
- [ ] Grafana dashboards documented
- [ ] Troubleshooting guide updated

---

## Risk Mitigation

### High Risk: Exo P2P Discovery Failure

**Symptoms:**
- Pods can't discover each other
- UDP broadcast fails in K3s multi-node
- StatefulSet pods isolated

**Mitigation:**
1. **Stay on Standalone:** Single pod works, no P2P needed
2. **DNS Discovery:** Use headless service DNS (exo-headless.exo-system.svc)
3. **Manual Peers:** Hardcode peer list in env vars
4. **TCP Fallback:** Investigate TCP-based discovery instead of UDP

**Fallback Plan:** Use standalone Exo only (single pod, no sharding). Still provides inference API, just not distributed.

### Medium Risk: Storage Exhaustion

**Symptoms:**
- Model cache fills 100Gi
- Prometheus fills 50Gi faster than expected
- Node disk usage >80%

**Mitigation:**
1. **Cleanup CronJob:** Already deployed (runs weekly)
2. **Model Pruning:** Delete unused models periodically
3. **Prometheus Retention:** Reduce from 15d to 7d if needed
4. **NFS Expansion:** Add storage capacity to NFS server

### Low Risk: Resource Contention

**Symptoms:**
- Nodes >80% CPU/memory utilization
- Pods evicted due to OOM
- Inference latency increases

**Mitigation:**
1. **Resource Limits:** Strict requests/limits defined
2. **Pod Priority:** Critical services (coredns, registry) high priority
3. **Horizontal Scaling:** Add 8th node if needed
4. **GPU Offloading:** Use GPU nodes for heavy inference

---

## Success Metrics

### Operational Metrics (Week 1)

```yaml
Availability:
  - Prometheus uptime: >99.5%
  - Grafana uptime: >99%
  - Exo API uptime: >95%

Performance:
  - Prometheus query latency: <1s (95th percentile)
  - Exo inference latency: <5s for llama-3.2-1b
  - Grafana dashboard load: <2s

Resource Usage:
  - Cluster CPU: <60% average
  - Cluster memory: <70% average
  - Node disk: <80% all nodes
```

### Energy Efficiency (Week 1-4)

```yaml
Kepler Metrics:
  - Baseline energy profile established (Week 1)
  - Per-pod power consumption tracked
  - Idle vs. inference power differential measured

Optimization Goals:
  - Identify top 10 energy consumers
  - Optimize Exo inference power usage
  - Document power-aware scheduling rules
```

### Developer Experience (Week 1)

```yaml
Observability:
  - Single Grafana dashboard shows entire cluster
  - Alerts configured for critical failures
  - Exo logs accessible via kubectl/Grafana

Inference API:
  - OpenAI-compatible API accessible
  - Models load in <5 minutes
  - Chat completions work reliably
```

---

## Next Steps After Full Stack

### Priority 1: Optimization

- [ ] Tune Prometheus scrape intervals (reduce from 30s if needed)
- [ ] Optimize Exo model loading (cache warming)
- [ ] Configure pod autoscaling (HPA) for Exo
- [ ] Implement power-aware scheduling with Kepler

### Priority 2: Reliability

- [ ] Setup automated backups (Prometheus, Grafana, model cache)
- [ ] Configure alerting (Alertmanager + PagerDuty/Slack)
- [ ] Implement chaos engineering tests
- [ ] Document runbooks for common failures

### Priority 3: Features

- [ ] Deploy Open WebUI (user-facing inference interface)
- [ ] Setup n8n (workflow automation)
- [ ] Implement model versioning (track which models deployed)
- [ ] Add user authentication (OAuth2 proxy for Grafana/Exo)

---

## Appendix: Troubleshooting

### Prometheus Not Scraping Pods

```bash
# Check ServiceMonitor
kubectl get servicemonitor -n monitoring

# Check Prometheus targets
kubectl port-forward -n monitoring svc/prometheus-operator-kube-prom-prometheus 9090:9090
# Visit http://localhost:9090/targets

# Check pod labels match ServiceMonitor selector
kubectl get pods --show-labels
```

### Exo Model Download Stuck

```bash
# Check pod logs
kubectl logs -f -n exo-system exo-<pod>

# Check PVC mount
kubectl exec -n exo-system exo-<pod> -- df -h /models

# Check internet connectivity (if downloading from HuggingFace)
kubectl exec -n exo-system exo-<pod> -- curl -I https://huggingface.co
```

### Grafana Dashboards Not Loading

```bash
# Check Grafana pod
kubectl logs -f -n monitoring prometheus-operator-grafana-<pod>

# Check ConfigMap
kubectl get configmap -n monitoring | grep dashboard

# Restart Grafana
kubectl rollout restart deployment/prometheus-operator-grafana -n monitoring
```

---

**Created:** 2026-01-07  
**Author:** Fluxibri DevOps  
**Status:** Ready for execution (Day 1 start)  
**Estimated Completion:** 2026-01-10 (3 days)
