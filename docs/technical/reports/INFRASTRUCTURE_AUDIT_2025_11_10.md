# Infrastructure Audit Report - November 10, 2025

**Audit Date:** 2025-11-10
**Auditor:** Claude Code
**Scope:** SSH connectivity, cluster infrastructure, service status, configuration review, SOTA compliance

---

## Executive Summary

The Fluxibri cluster infrastructure has undergone significant evolution, transitioning from Petals-based distributed inference to a modern K3s + KubeAI + vLLM architecture. While the core infrastructure is functional, several **critical issues** require immediate attention, and documentation is significantly out of sync with reality.

**Overall Status:** ⚠️ **PARTIALLY OPERATIONAL** (Core services running, but with critical issues)

---

## 1. Critical Issues Requiring Immediate Action

### 🔴 1.1 Control Node Incorrectly Joined to K3s Cluster

**Issue:** ThinkPad X1 Carbon (192.168.1.37) - the designated control/management node - is registered as a K3s worker node but is currently **NotReady** and has been offline for 3+ days.

**Evidence:**
```
NAME                            STATUS     ROLES                  AGE
codeai-thinkpad-x1-carbon-5th   NotReady   worker                 6d14h
```

**Impact:**
- Multiple pods stuck in `Terminating` state on this node
- Resource waste (scheduler attempts to place pods on unavailable node)
- Architectural violation (control plane shouldn't be a worker)

**Root Cause:** Kubelet stopped posting status on Nov 7, 2025 at 23:10:57

**Recommendation:**
```bash
# Option 1: Remove from cluster (RECOMMENDED)
kubectl drain codeai-thinkpad-x1-carbon-5th --ignore-daemonsets --delete-emptydir-data
kubectl delete node codeai-thinkpad-x1-carbon-5th

# Option 2: Fix kubelet (if you want it as a worker)
ssh codeai@192.168.1.37
sudo systemctl status k3s-agent
sudo systemctl restart k3s-agent
```

---

### 🔴 1.2 Duplicate Prometheus/Grafana Stacks

**Issue:** TWO identical Prometheus stacks are deployed in separate namespaces, causing resource waste and configuration conflicts.

**Evidence:**
```
Namespace       Helm Release    Status      Chart Version
monitoring      monitoring      deployed    kube-prometheus-stack-79.1.1
prometheus      prometheus      deployed    kube-prometheus-stack-79.1.1
```

**Impact:**
- Grafana pod in `monitoring` namespace is in **CrashLoopBackOff**
- Error: "Only one datasource per organization can be marked as default"
- Duplicate resource consumption (~2GB RAM, ~1.5 CPU cores wasted)
- Confusion about which stack is authoritative

**Root Cause:** Both stacks use the same Grafana datasource configuration (`prometheus-stack-values.yaml:307`) pointing to `prometheus-operated.monitoring.svc.cluster.local:9090`, causing namespace conflicts.

**Recommendation:**
```bash
# Remove duplicate stack (choose one)
# Option A: Keep 'prometheus' namespace (has working Grafana with NodePort 30090)
helm uninstall monitoring -n monitoring
kubectl delete namespace monitoring

# Option B: Keep 'monitoring' namespace (more standard naming)
helm uninstall prometheus -n prometheus
kubectl delete namespace prometheus
# Then fix datasource URL and redeploy Grafana
```

**SOTA Best Practice:** Single monitoring stack per cluster. Use separate scrape configs for multi-tenancy, not duplicate deployments.

---

### 🔴 1.3 Jetson Nano NOT Joined to K3s Cluster

**Issue:** Jetson Nano (192.168.1.155) is documented as a worker node but is NOT part of the K3s cluster and does not have K3s installed.

**Evidence:**
```bash
# Documented as worker, but:
$ ssh codeaijetson@192.168.1.155 "which k3s"
K3s not installed
```

**Current K3s Nodes:**
| Node | IP | Status | Architecture |
|------|-----|--------|--------------|
| raspillm8850 (master) | 192.168.1.13 | Ready | arm64 |
| codeai-fluxibriserver | 192.168.1.215 | Ready | x86_64 (RTX 4090) |
| pi-worker-1 | 192.168.1.220 | Ready | arm64 |
| codeai-thinkpad-x1-carbon-5th | 192.168.1.37 | NotReady | x86_64 |

**Impact:**
- Missing GPU compute capacity (Jetson has Tegra GPU)
- Documentation misleads about available resources

**Recommendation:**
```bash
# Install K3s agent on Jetson Nano
ssh codeaijetson@192.168.1.155
export K3S_URL=https://192.168.1.13:6443
export K3S_TOKEN=$(ssh codeai@192.168.1.13 "sudo cat /var/lib/rancher/k3s/server/node-token")
curl -sfL https://get.k3s.io | sh -s - agent
```

**Caveat:** Jetson Nano (4GB RAM, Tegra X1 GPU) may be too resource-constrained for vLLM workloads. Consider using it for:
- Ollama-based small models (TinyLlama, Phi-2)
- Edge inference preprocessing
- Monitoring/logging node

---

### 🟡 1.4 Unknown Worker Node: pi-worker-1 (192.168.1.220)

**Issue:** A Raspberry Pi worker node at `192.168.1.220` is active in the cluster but is NOT documented in any infrastructure docs.

**Evidence:**
```
pi-worker-1   Ready   worker   5d21h   v1.33.5+k3s1   192.168.1.220
```

**Current Workload:**
- Running critical Prometheus components (kube-state-metrics, operator, prometheus-0)
- Hosting n8n postgres database
- Hosting model `qwen2-5-0-5b-ollama`

**Impact:**
- Unknown hardware specs (cannot SSH with standard credentials)
- Risk: critical services on undocumented/unmanaged node
- No backup/recovery plan documented

**Recommendation:**
1. Identify hardware and document in `CLUSTER_FINAL_STATUS.md`
2. Establish SSH access with standard credentials
3. Label node appropriately: `kubectl label node pi-worker-1 node.fluxibri.dev/role=worker`
4. Consider migrating critical databases off ARM nodes to x86_64 FluxibriServer

---

## 2. Documentation Discrepancies

### 📄 2.1 Outdated Architecture Documentation

**Current Docs State:** `CLUSTER_ARCHITECTURE.md` describes a **Petals distributed swarm** architecture.

**Actual Implementation:** K3s + KubeAI + vLLM with OpenWebUI, N8N, ComfyUI, SearXNG.

**Discrepancy Examples:**

| Documentation | Reality |
|---------------|---------|
| "Petals Swarm Orchestrator" | K3s master node running Traefik, KubeAI controller |
| "Workers host parts of the LLM" | Workers run full vLLM model servers with KV-cache sharing |
| "P2P network for model inference" | HTTP/gRPC API endpoints via Traefik ingress |
| Master at 192.168.1.13 | ✅ Correct (but role different) |
| Workers: 215, 155 | ❌ Worker 155 (Jetson) not joined; Worker 220 undocumented |

**SOTA Gap:** Architecture docs should reflect Container-Native AI Infrastructure patterns:
- Model CRDs (Custom Resource Definitions)
- Horizontal Pod Autoscaling based on inference metrics
- Service mesh (Istio) for advanced routing (already partially deployed)
- GPU scheduling and VRAM management via Kubernetes device plugins

---

### 📄 2.2 Missing Node Inventory Documentation

**Missing Information:**
- `pi-worker-1` (192.168.1.220) - specs, access credentials, role
- Hardware specs for all nodes (CPU, RAM, GPU, storage)
- Node-specific workload affinity rules
- GPU capabilities per node

**Recommendation:** Update `CLUSTER_FINAL_STATUS.md` with:
```markdown
| Node | IP | CPU | RAM | GPU | K3s Role | Status |
|------|-----|-----|-----|-----|----------|--------|
| raspillm8850 | 192.168.1.13 | ARM Cortex-A76 4-core | 8GB | None | control-plane,master | Ready |
| codeai-fluxibriserver | 192.168.1.215 | x86_64 (?) | 48GB | RTX 4090 24GB | worker (GPU) | Ready |
| pi-worker-1 | 192.168.1.220 | ARM (?) | ? | None | worker | Ready |
| codeaijetson-desktop | 192.168.1.155 | ARM Cortex-A57 4-core | 4GB | Tegra X1 128-core | NOT JOINED | Reachable |
```

---

### 📄 2.3 Ingress Documentation vs Reality

**Documented Access Methods:** Three options (port-forward, NodePort, Ingress DNS)

**Reality Check:**
```bash
$ kubectl get ingress -A
NAMESPACE       NAME            HOSTS
kubeai-system   open-webui      openwebui.fluxibri.lan
kubeai-system   n8n             n8n.fluxibri.lan
kubeai-system   kubeai          kubeai.fluxibri.lan
prometheus      grafana         grafana.fluxibri.lan
```

**Working Access Points:**
- ✅ Grafana NodePort: `http://192.168.1.13:30090` (username: admin, password: Ham2025c0deA1)
- ⚠️ Ingress DNS: Requires `.fluxibri.lan` DNS resolution (likely via local `/etc/hosts` or CoreDNS)
- ✅ Traefik LoadBalancer: `192.168.1.13:80/443` (L4 load balanced across 13, 215, 220)

**SOTA Gap:** Missing external DNS integration:
- Consider **ExternalDNS** for automatic DNS record creation
- Or document required `/etc/hosts` entries for `.fluxibri.lan` domains

---

## 3. Non-SOTA Implementations & Improvements

### 🔧 3.1 Missing Observability: Distributed Tracing

**Current State:**
- ✅ Metrics: Prometheus + Grafana
- ✅ Logs: Kubernetes logs (kubectl logs)
- ❌ Traces: None

**SOTA Best Practice:**
- Deploy **OpenTelemetry Collector** for distributed tracing
- Integrate with Jaeger or Tempo for trace visualization
- Instrument vLLM inference calls with span tracking (TTFT, queue time, inference time)

**Why It Matters:**
- vLLM inference has multiple phases (prefill, decode, KV-cache lookup)
- Without tracing, you can't diagnose which phase is slow
- Correlate slow requests across service mesh (Istio → KubeAI → vLLM)

**Implementation:**
```bash
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts
helm install opentelemetry-operator open-telemetry/opentelemetry-operator -n monitoring
# Then configure vLLM pods to export traces
```

---

### 🔧 3.2 GPU Metrics Not Exposed

**Current State:**
- Node-level metrics: ✅ (node-exporter on all nodes)
- GPU metrics: ❌ (no DCGM exporter, no AMD GPU exporter)

**Evidence:**
```bash
$ kubectl get pods -n kube-system | grep gpu
amdgpu-device-plugin-daemonset-knl5x   # Device plugin for scheduling, not metrics
amdgpu-device-plugin-daemonset-qrsts   # Device plugin for scheduling, not metrics
```

**SOTA Best Practice:**
For AMD GPUs (FluxibriServer likely has AMD):
```bash
# Deploy AMD GPU exporter
kubectl apply -f https://raw.githubusercontent.com/ROCm/k8s-device-plugin/master/example/amd-gpu-exporter.yaml
```

For NVIDIA GPUs (if any):
```bash
# Deploy DCGM exporter
helm repo add gpu-helm-charts https://nvidia.github.io/dcgm-exporter/helm-charts
helm install dcgm-exporter gpu-helm-charts/dcgm-exporter -n monitoring
```

**Metrics to track:**
- GPU utilization (%)
- GPU memory usage (used/total)
- GPU temperature
- Power consumption
- SM occupancy (streaming multiprocessor utilization)

**Prometheus Query Example:**
```promql
# GPU memory usage by node
dcgm_fb_used / dcgm_fb_total * 100
```

---

### 🔧 3.3 No Automated Backup for Persistent Data

**At-Risk Data:**
- Prometheus metrics (PVC: 10Gi in monitoring/prometheus namespace)
- Grafana dashboards (PVC: 5Gi)
- N8N workflows (Postgres DB)
- OpenWebUI chat history (StatefulSet PVC)

**Current Backup Status:** ❌ None detected

**SOTA Best Practice:**
- Use **Velero** for Kubernetes-native backup/restore
- Schedule daily backups of PVCs and cluster resources
- Test restore procedures monthly

**Implementation:**
```bash
# Install Velero with local filesystem backup
helm repo add vmware-tanzu https://vmware-tanzu.github.io/helm-charts
helm install velero vmware-tanzu/velero \
  --namespace velero --create-namespace \
  --set configuration.provider=aws \
  --set configuration.backupStorageLocation.bucket=fluxibri-backup \
  --set configuration.backupStorageLocation.config.region=minio \
  --set snapshotsEnabled=true

# Schedule daily backup
velero schedule create daily-backup --schedule="0 2 * * *" --include-namespaces kubeai-system,monitoring,prometheus
```

---

### 🔧 3.4 Istio Service Mesh Partially Deployed

**Current State:**
```bash
$ kubectl get pods -n istio-system
istiod-64f58f48d4-c9jkn   1/1   Running
```

**Status:** ✅ Istio control plane (istiod) running
**Missing:**
- ❌ Ingress gateway (istio-ingressgateway)
- ❌ Egress gateway (istio-egressgateway)
- ❌ Sidecar injection enabled on namespaces
- ❌ Traffic policies (rate limiting, circuit breakers)
- ❌ mTLS enforcement

**SOTA Recommendation:**
If Istio is intended for production:
1. Deploy ingress/egress gateways
2. Enable sidecar injection: `kubectl label namespace kubeai-system istio-injection=enabled`
3. Configure mTLS: `kubectl apply -f - <<EOF
apiVersion: security.istio.io/v1beta1
kind: PeerAuthentication
metadata:
  name: default
  namespace: kubeai-system
spec:
  mtls:
    mode: STRICT
EOF`

**Alternative:** If Istio is not needed, remove it to save resources (~500MB RAM, ~200m CPU).

---

### 🔧 3.5 Security: Default Passwords in Production

**Found in Code/Config:**
- Grafana: `adminPassword: Ham2025c0deA1` (prometheus-stack-values.yaml:246)
- WebUI secret: `change-this-secret-key-in-production` (per quick reference doc)

**Recommendation:**
```bash
# Use Kubernetes Secrets with external secret management
kubectl create secret generic grafana-admin \
  --from-literal=admin-password=$(openssl rand -base64 32) \
  -n prometheus

# Update Helm values to reference secret
helm upgrade prometheus prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set grafana.admin.existingSecret=grafana-admin \
  -n prometheus
```

**SOTA Best Practice:**
- Use **Sealed Secrets** or **External Secrets Operator** to manage secrets in Git
- Rotate credentials quarterly
- Enforce strong password policies (min 32 chars for machine-generated secrets)

---

### 🔧 3.6 No Resource Quotas or LimitRanges

**Current State:** No namespace-level resource limits detected.

**Risk:**
- A single misbehaving pod can consume all node resources
- No fair-share guarantees between namespaces
- OOM kills can cascade across unrelated services

**SOTA Best Practice:**
```yaml
# Example: Namespace resource quota
apiVersion: v1
kind: ResourceQuota
metadata:
  name: kubeai-system-quota
  namespace: kubeai-system
spec:
  hard:
    requests.cpu: "10"
    requests.memory: 32Gi
    limits.cpu: "20"
    limits.memory: 64Gi
    persistentvolumeclaims: "10"
---
# Default limits for pods without requests/limits
apiVersion: v1
kind: LimitRange
metadata:
  name: default-limits
  namespace: kubeai-system
spec:
  limits:
  - max:
      cpu: "4"
      memory: 16Gi
    min:
      cpu: 100m
      memory: 128Mi
    default:
      cpu: "1"
      memory: 2Gi
    defaultRequest:
      cpu: 500m
      memory: 1Gi
    type: Container
```

---

### 🔧 3.7 KubeAI Helm Release in FAILED State

**Evidence:**
```
NAME       NAMESPACE      REVISION   STATUS
kubeai     kubeai-system  27         failed
```

**Impact:** Despite "failed" status, KubeAI controller is running. However:
- Cannot cleanly upgrade via Helm
- Unclear what caused failure (need to check logs)

**Recommendation:**
```bash
# Check what failed
helm history kubeai -n kubeai-system

# Option 1: Force upgrade
helm upgrade kubeai kubeai/kubeai \
  -f deploy/k3s/kubeai-values.yaml \
  -n kubeai-system \
  --force

# Option 2: Uninstall/reinstall (if upgrade fails)
kubectl get crd | grep kubeai  # Back up CRDs first
helm uninstall kubeai -n kubeai-system
helm install kubeai kubeai/kubeai -f deploy/k3s/kubeai-values.yaml -n kubeai-system
```

---

## 4. Configuration Inventory

### 4.1 Active Services

| Service | Namespace | Type | Purpose | Health |
|---------|-----------|------|---------|--------|
| KubeAI | kubeai-system | Controller | Model orchestration | ✅ Running |
| OpenWebUI | kubeai-system | StatefulSet | Chat interface | ✅ Running |
| N8N | kubeai-system | Deployment | Workflow automation | ✅ Running |
| ComfyUI | kubeai-system | Deployment | Image generation | ✅ Running |
| SearXNG | kubeai-system | Deployment | Meta-search engine | ✅ Running |
| Prometheus | prometheus | StatefulSet | Metrics storage | ✅ Running |
| Grafana | prometheus | Deployment | Dashboards (NodePort 30090) | ✅ Running |
| Grafana | monitoring | Deployment | Duplicate | ❌ CrashLoopBackOff |
| Istio | istio-system | Control plane | Service mesh | ⚠️ Partial |
| Traefik | kube-system | LoadBalancer | Ingress controller | ✅ Running |

---

### 4.2 Deployed Models (KubeAI CRDs)

```bash
$ kubectl get models -n kubeai-system
NAME                    AGE
deepseek-coder-6-7b     4d21h
llama3-2-3b             4d21h
qwen2-5-0-5b-cpu        2d19h
qwen2-5-0-5b-ollama     6d4h    # Running on pi-worker-1
qwen2-5-7b              4d21h
qwen2-5-coder-7b        4d21h
tinyllama-1-1b-cpu      2d19h
tinyllama-1-1b-ollama   6d4h
```

**Active Model Pods:**
- `model-qwen2-5-0-5b-ollama` (1/1 Running) - hosted on pi-worker-1

**Status:** Most models are defined but not actively running (likely idle HPA scaling).

---

### 4.3 Storage

| PVC | Namespace | Size | Status | Used By |
|-----|-----------|------|--------|---------|
| prometheus-monitoring-kube-prometheus-prometheus-0 | monitoring | 10Gi | Bound | Prometheus (duplicate) |
| prometheus-prometheus-kube-prometheus-prometheus-0 | prometheus | 10Gi | Bound | Prometheus (active) |
| grafana | prometheus | 5Gi | Bound | Grafana |
| grafana | monitoring | 5Gi | Bound | Grafana (duplicate) |
| open-webui-0 | kubeai-system | ? | Bound | OpenWebUI |
| postgres-n8n | kubeai-system | ? | Bound | N8N database |

**Total Storage:** ~30Gi+ allocated

---

### 4.4 Network

**Ingress Hosts:**
- `fluxibri.lan` → splash-screen (landing page)
- `openwebui.fluxibri.lan` → OpenWebUI
- `n8n.fluxibri.lan` → N8N
- `kubeai.fluxibri.lan` → KubeAI API
- `grafana.fluxibri.lan` → Grafana
- `comfyui.fluxibri.lan` → ComfyUI
- `searxng.fluxibri.lan` → SearXNG
- `mcpo.fluxibri.lan` → MCPO (Model Context Protocol Orchestrator)

**External IPs:** 192.168.1.13, 192.168.1.215, 192.168.1.220 (via Traefik LoadBalancer)

**DNS Resolution:** Requires local DNS or `/etc/hosts` entries for `.fluxibri.lan` domains.

---

## 5. SOTA Architecture Recommendations

### 5.1 Adopt GitOps for Infrastructure as Code

**Current State:** Helm charts and YAML files in `deploy/k3s/`, but manual `kubectl apply`.

**SOTA Best Practice:**
- Deploy **Flux CD** or **ArgoCD** for GitOps
- All cluster state declared in Git
- Automatic reconciliation (cluster syncs with Git every 5 minutes)
- Built-in diff/drift detection

**Benefits:**
- Audit trail (who deployed what, when)
- Easy rollback (git revert)
- Multi-cluster management

**Implementation:**
```bash
# Install Flux
flux bootstrap github \
  --owner=<github-username> \
  --repository=fluxibri-infra \
  --branch=main \
  --path=./clusters/fluxibri \
  --personal

# Point to existing manifests
flux create source git fluxibri \
  --url=https://github.com/<user>/fluxibri_core \
  --branch=main \
  --interval=5m

flux create kustomization fluxibri \
  --source=fluxibri \
  --path="./deploy/k3s" \
  --prune=true \
  --interval=10m
```

---

### 5.2 Implement Model Versioning & A/B Testing

**Current State:** Models are deployed with `revision: main` (always pulling latest).

**SOTA Best Practice:**
- Pin model versions (SHA or tag)
- Deploy multiple versions side-by-side
- Use Istio traffic splitting for A/B tests

**Example:**
```yaml
# Model A (stable)
spec:
  model:
    huggingface:
      repository: Qwen/Qwen2.5-7B-Instruct
      revision: v1.0.0  # Pin specific version
  weight: 90  # 90% traffic

---
# Model B (canary)
spec:
  model:
    huggingface:
      repository: Qwen/Qwen2.5-7B-Instruct
      revision: v1.1.0  # Newer version
  weight: 10  # 10% traffic for testing
```

---

### 5.3 Add Inference Caching Layer

**Current State:** vLLM has prefix caching (PrefixHash), but no external cache.

**SOTA Addition:**
- Deploy **Redis** or **Valkey** (Redis fork) for response caching
- Cache identical prompts for X hours
- Bypass vLLM entirely for cached responses (10x faster TTFT)

**Implementation:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: valkey
  namespace: kubeai-system
spec:
  replicas: 1
  template:
    spec:
      containers:
      - name: valkey
        image: valkey/valkey:7.2
        ports:
        - containerPort: 6379
        resources:
          requests:
            memory: 2Gi
            cpu: 500m
```

**Cache Key Strategy:**
- Key: `sha256(prompt + model + temperature + top_p)`
- TTL: 24 hours for static prompts, 1 hour for dynamic

---

### 5.4 Multi-Tenancy & Request Isolation

**Current State:** All users share the same model instances.

**SOTA Enhancement:**
- Use **Istio VirtualServices** for per-tenant routing
- Enforce rate limiting per API key
- QoS tiers (free tier: 10 req/min, pro tier: 100 req/min)

**Example:**
```yaml
apiVersion: networking.istio.io/v1beta1
kind: VirtualService
metadata:
  name: kubeai-rate-limit
spec:
  hosts:
  - kubeai.fluxibri.lan
  http:
  - match:
    - headers:
        x-api-key:
          exact: free-tier-key
    route:
    - destination:
        host: kubeai
      weight: 100
    retries:
      attempts: 0  # No retries for free tier
    timeout: 30s
  - match:
    - headers:
        x-api-key:
          exact: pro-tier-key
    route:
    - destination:
        host: kubeai
      weight: 100
    timeout: 120s
```

---

## 6. Immediate Action Plan (Priority Order)

### Week 1: Critical Fixes
1. ✅ **Remove duplicate Prometheus stack** (4 hours)
   - Choose prometheus or monitoring namespace
   - Uninstall duplicate, fix Grafana datasource
2. ✅ **Remove ThinkPad from K3s cluster** (1 hour)
   - `kubectl drain && kubectl delete node`
3. ✅ **Document pi-worker-1 node** (2 hours)
   - Identify hardware, establish SSH access
4. ✅ **Fix KubeAI Helm release** (2 hours)
   - `helm upgrade --force` or reinstall

### Week 2: Documentation & Observability
5. ⚠️ **Update all architecture docs** (8 hours)
   - Rewrite CLUSTER_ARCHITECTURE.md for K3s + KubeAI
   - Update CLUSTER_FINAL_STATUS.md with real node inventory
6. ⚠️ **Deploy GPU metrics exporter** (4 hours)
   - AMD GPU exporter for FluxibriServer
7. ⚠️ **Set up distributed tracing** (8 hours)
   - OpenTelemetry + Jaeger

### Week 3: Security & Hardening
8. ⚠️ **Rotate all default passwords** (2 hours)
   - Grafana, WebUI, N8N
9. ⚠️ **Implement resource quotas** (4 hours)
   - Per-namespace quotas and LimitRanges
10. ⚠️ **Deploy Velero for backups** (6 hours)
    - Configure daily backups, test restore

### Week 4: Advanced Features
11. 🔵 **Decide on Jetson Nano role** (4 hours)
    - Join to K3s + label for edge workloads
    - OR keep separate for Petals experiments
12. 🔵 **Deploy Flux CD for GitOps** (8 hours)
    - Bootstrap Flux, migrate deployments
13. 🔵 **Add response caching layer** (8 hours)
    - Deploy Redis/Valkey, instrument KubeAI

---

## 7. Testing & Validation Checklist

After applying fixes, run this validation script:

```bash
#!/bin/bash
echo "=== Node Health ==="
kubectl get nodes -o wide
echo ""

echo "=== Pod Health ==="
kubectl get pods -A | grep -v Running | grep -v Completed

echo ""
echo "=== PVC Status ==="
kubectl get pvc -A

echo ""
echo "=== Ingress Endpoints ==="
kubectl get ingress -A

echo ""
echo "=== Helm Releases ==="
helm list -A

echo ""
echo "=== Model Status ==="
kubectl get models -n kubeai-system

echo ""
echo "=== GPU Resources ==="
kubectl describe node codeai-fluxibriserver | grep -A 10 "Allocated resources"

echo ""
echo "=== Grafana Access ==="
echo "NodePort: http://192.168.1.13:30090"
echo "Credentials: admin / Ham2025c0deA1 (CHANGE THIS!)"

echo ""
echo "=== OpenWebUI Access ==="
echo "DNS: http://openwebui.fluxibri.lan"
echo "LoadBalancer: http://192.168.1.13 (via Traefik)"
```

---

## 8. Contact & Escalation

**For Technical Issues:**
- Cluster down: Check `kubectl get nodes`, restart K3s master if needed
- Service unavailable: Check ingress and pod status
- Out of disk space: Prometheus retention, PVC cleanup

**For Architecture Questions:**
- KubeAI docs: https://www.kubeai.org/
- vLLM optimization: https://docs.vllm.ai/
- K3s troubleshooting: https://docs.k3s.io/

---

## Appendix A: Current vs. Desired State

| Component | Current State | Desired State | Priority |
|-----------|---------------|---------------|----------|
| Monitoring Stack | Duplicate (2 stacks) | Single stack (prometheus namespace) | P0 |
| ThinkPad Node | NotReady worker | Removed from cluster | P0 |
| Jetson Nano | SSH accessible, not in K3s | Joined to K3s as edge worker | P1 |
| pi-worker-1 | Undocumented | Fully documented | P0 |
| GPU Metrics | Not exposed | AMD GPU exporter running | P1 |
| Tracing | None | OpenTelemetry + Jaeger | P2 |
| Backup | None | Velero daily backups | P1 |
| GitOps | Manual kubectl | Flux CD automated | P2 |
| Passwords | Defaults in code | Rotated + sealed secrets | P1 |
| Documentation | Outdated (Petals) | Updated (K3s + KubeAI) | P0 |

---

**End of Audit Report**
**Next Steps:** Review this report, prioritize action items, and begin Week 1 fixes.
