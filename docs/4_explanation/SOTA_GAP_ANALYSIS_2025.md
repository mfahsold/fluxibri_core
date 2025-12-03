---
title: "SOTA Gap Analysis: KI-Lab Semi-Dev Cluster"
summary: Comprehensive analysis comparing Fluxibri implementation against 2024-2025 best practices for AI/ML Kubernetes clusters
updated: 2025-12-03
---

# SOTA Gap Analysis: KI-Lab Semi-Dev Cluster (2025)

## Executive Summary

This document analyzes the Fluxibri KI-Lab cluster deployment against State-of-the-Art (SOTA) practices for AI/ML Kubernetes clusters in 2024-2025. The analysis covers KubeAI model serving, Open WebUI, n8n workflow automation, ComfyUI image generation, and supporting infrastructure.

**Overall Assessment**: ⭐⭐⭐⭐☆ (4/5 - Strong Foundation with Specific Gaps)

**Key Strengths**:
- ✅ Heterogeneous hardware support (ARM64/AMD64, GPUs, NPUs)
- ✅ DNS-first networking pattern with wildcard ingress
- ✅ Shared model cache (500Gi NFS) preventing duplication
- ✅ KubeAI operator for unified model management
- ✅ Production-ready monitoring (Prometheus + Grafana)

**Critical Gaps**:
- 🔴 **HIGH**: Cross-node CNI networking broken (Flannel VXLAN)
- 🟡 **MEDIUM**: No autoscaling for AI workloads (missing KEDA)
- 🟡 **MEDIUM**: Missing NetworkPolicies (security risk)
- 🟡 **MEDIUM**: TLS not configured for all ingresses
- 🟡 **MEDIUM**: No Open WebUI ↔ n8n webhook integration

---

## 1. KubeAI Model Serving

### Current Implementation
- **Operator**: KubeAI installed in `kubeai-system` namespace
- **Models**: 10+ model CRDs (Qwen2.5, Llama-3, TinyLlama variants)
- **Backends**: Ollama (ARM64/CPU), vLLM (planned for GPU)
- **Hardware**: Pi 5 (16GB), AMD RX 7900 XTX, Jetson Orin Nano, Axera NPU
- **API**: OpenAI-compatible at `https://kubeai.fluxibri.lan/openai/v1`
- **Storage**: Shared model cache (500Gi NFS PVC)

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **OpenAI API Compatibility**: Enables ecosystem tool integration
2. **Unified Model Management**: Single operator for multiple backends
3. **Shared Model Cache**: Prevents duplicate downloads (saves 100+ GB)
4. **Hardware Abstraction**: Models deployed to appropriate nodes (GPU/NPU labels)
5. **Model Versioning**: CRD-based declarative management

#### 🟡 Partially Implemented
6. **Prefix-Aware Load Balancing**: KubeAI supports this, but needs explicit configuration
   - **Gap**: Not using KubeAI's cache-aware routing
   - **Impact**: Suboptimal throughput for multi-replica models
   - **Fix**: Enable prefix caching in Model CRDs:
     ```yaml
     apiVersion: kubeai.org/v1
     kind: Model
     spec:
       engine: vLLM
       args:
         - --enable-prefix-caching
         - --max-num-batched-tokens=4096
     ```

7. **Dynamic LoRA Adapters**: KubeAI supports LoRA, not configured
   - **Gap**: No adapter hot-swapping for fine-tuned models
   - **Impact**: Cannot serve customer-specific model variants efficiently
   - **Fix**: Define adapters in Model CRD, use HTTP headers to select

#### ❌ Missing
8. **Intelligent Autoscaling (KEDA)**:
   - **Gap**: No KEDA integration for scale-to-zero
   - **Impact**: GPU nodes idle overnight, wasting energy
   - **SOTA**: KEDA ScaledObject watching queue depth or GPU utilization
   - **Fix**: Install KEDA, configure scalers (see ComfyUI section below)

9. **GPU Fractional Scheduling**:
   - **Gap**: AMD RX 7900 XTX assigned to single workload
   - **Impact**: Underutilized 24GB VRAM (could run 3-4 small models)
   - **SOTA**: NVIDIA device plugin time-slicing, AMD MxGPU, or vLLM tensor parallelism
   - **Fix**: Investigate AMD ROCm multi-instance GPU (MIG) support

10. **Canary Deployments**:
    - **Gap**: No staged rollouts for model updates
    - **Impact**: Risk of serving broken models to all users
    - **SOTA**: Argo Rollouts or Flagger for progressive delivery
    - **Fix**: Add `strategy: Canary` to Model CRD when supported

### Recommendations

**Priority 1 (Immediate)**:
1. **Enable prefix caching** for vLLM models (3-5× throughput boost)
2. **Add liveness/readiness probes** to model pods (detect frozen inference)
3. **Document model loading times** (benchmark cold start for each hardware type)

**Priority 2 (1-2 weeks)**:
4. **Install KEDA** and configure GPU-based autoscaling (save 70% compute cost)
5. **Implement LoRA adapters** for customer-specific fine-tuning
6. **Add Prometheus metrics** for model-level latency/throughput (use KubeAI built-in metrics)

**Priority 3 (1-2 months)**:
7. **Investigate GPU time-slicing** for AMD RX 7900 XTX
8. **Deploy Kueue** for fair resource allocation across teams/projects
9. **Set up canary deployments** for model updates

---

## 2. Open WebUI

### Current Implementation
- **Deployment**: Via KubeAI Helm chart
- **Ingress**: `https://openwebui.fluxibri.lan`
- **Backend**: KubeAI OpenAI-compatible API
- **Storage**: 5Gi PVC for chat history (SQLite)
- **Features**: Multi-model support, RAG (via SearxNG), voice input

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **OpenAI API Integration**: Direct connection to KubeAI gateway
2. **Privacy-First Deployment**: All data stays on-premise
3. **Voice Input**: Enabled for accessibility
4. **Multi-Model Access**: Users can switch between tiers (micro/small/big)

#### 🟡 Partially Implemented
5. **RAG Configuration**:
   - **Gap**: SearxNG integration listed as "⚠️ Service missing" in BASE_SERVICES_STATUS.md
   - **Impact**: Web search in RAG workflows broken
   - **Fix**: Deploy SearxNG manifests in `deploy/k3s/apps/searxng/`

6. **Conversation Memory**:
   - **Gap**: Using SQLite (single replica, no backup)
   - **SOTA**: PostgreSQL with WAL-G or pgBackRest for HA
   - **Fix**: Migrate to Postgres (already deployed for n8n, can share)

#### ❌ Missing
7. **Open WebUI ↔ n8n Integration**:
   - **Gap**: No webhook-based automation triggers
   - **Impact**: Cannot automate business workflows from chat
   - **SOTA**: Open WebUI Functions calling n8n webhooks
   - **Example Use Case**: "Create Jira ticket for this bug report"
   - **Fix**: Create Open WebUI Function:
     ```python
     # /functions/n8n_create_ticket.py
     import requests
     
     def pipe(body):
         webhook_url = "https://n8n.fluxibri.lan/webhook/create-ticket"
         response = requests.post(webhook_url, json=body)
         return {"status": "created", "ticket_id": response.json()["id"]}
     ```

8. **Authentication/SSO**:
   - **Gap**: No SSO integration (local accounts only)
   - **Impact**: User management burden, no audit trail
   - **SOTA**: OAuth2/OIDC with Keycloak or Authentik
   - **Fix**: Configure OPENWEBUI_OAUTH_CLIENT_ID in Helm values

9. **Metrics & Monitoring**:
   - **Gap**: No Prometheus metrics for Open WebUI
   - **Impact**: Cannot track user engagement, model performance
   - **Fix**: Enable metrics endpoint, add ServiceMonitor

### Recommendations

**Priority 1 (Immediate)**:
1. **Deploy SearxNG** to enable RAG web search (1 hour fix)
2. **Migrate to PostgreSQL** for chat history (HA + backup)
3. **Add backup automation** for user data (Velero or Longhorn snapshots)

**Priority 2 (1-2 weeks)**:
4. **Create n8n webhook Functions** for top 5 automation use cases
5. **Configure OAuth2** with existing identity provider
6. **Add Prometheus metrics** and Grafana dashboard

**Priority 3 (1-2 months)**:
7. **Implement multi-tenancy** (team/project isolation)
8. **Add usage quotas** per user/team (prevent abuse)
9. **Deploy Open WebUI Pipelines** for custom pre/post-processing

---

## 3. n8n Workflow Automation

### Current Implementation
- **Deployment**: StatefulSet with PostgreSQL backend
- **Ingress**: `https://n8n.fluxibri.lan`
- **Storage**: 5Gi PVC for workflows (PostgreSQL)
- **Status**: "⚠️ Manifests exist, Service missing" per STRATEGY.md

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **PostgreSQL Backend**: Enables multi-replica (when scaled)
2. **Declarative Workflows**: Version-controlled in `infra/n8n/workflows/`
3. **KubeAI Integration**: Can call OpenAI API for LLM automation

#### 🟡 Partially Implemented
4. **High Availability**:
   - **Gap**: Single replica (StatefulSet)
   - **Impact**: Downtime during restarts/upgrades
   - **SOTA**: 2-3 replicas with shared PostgreSQL
   - **Fix**: Convert to Deployment, add readiness probe, scale to 2

5. **Workflow CI/CD**:
   - **Gap**: Manual export/import of workflows
   - **Impact**: Risk of losing custom workflows
   - **SOTA**: Automated backup to Git on every save
   - **Fix**: Use n8n's webhook trigger to commit to Git

#### ❌ Missing
6. **Open WebUI Integration**:
   - **Gap**: No incoming webhooks from Open WebUI
   - **Impact**: Cannot trigger workflows from chat
   - **Fix**: Create webhook endpoints in n8n, expose via Functions in Open WebUI

7. **Smart Router Workflow**:
   - **Gap**: Hardcoded model selection, no complexity-based routing
   - **Impact**: Wasting GPU on simple queries
   - **SOTA**: LLM-based query classifier routing to appropriate tier
   - **Fix**: Implement router workflow (see `scripts/benchmarks/benchmark_n8n_router.sh` for inspiration)

8. **Monitoring & Alerting**:
   - **Gap**: No Prometheus metrics for n8n
   - **Impact**: Cannot detect failing workflows
   - **Fix**: Add Prometheus exporter sidecar, configure alerts

9. **Secrets Management**:
   - **Gap**: Credentials stored in PostgreSQL (encrypted but risky)
   - **SOTA**: External secrets via Vault or K8s External Secrets Operator
   - **Fix**: Deploy External Secrets Operator, migrate credentials

### Recommendations

**Priority 1 (Immediate)**:
1. **Fix missing Service** (kubectl apply -f deploy/k3s/_misc/bases/n8n/)
2. **Scale to 2 replicas** for HA
3. **Add automated workflow backup** to Git

**Priority 2 (1-2 weeks)**:
4. **Create Open WebUI webhook Functions** (top 5 automations)
5. **Implement smart router workflow** (complexity-based model selection)
6. **Add Prometheus metrics** and alerts for critical workflows

**Priority 3 (1-2 months)**:
7. **Deploy External Secrets Operator** for credential management
8. **Add workflow templates** for common use cases (tickets, reports, data sync)
9. **Implement approval workflows** for sensitive actions

---

## 4. ComfyUI Image Generation

### Current Implementation
- **Deployment**: Custom Deployment with GPU support
- **Ingress**: `https://comfyui.fluxibri.lan`
- **GPU**: AMD RX 7900 XTX (24GB VRAM)
- **Scaling**: "⚠️ Pending Verification" per STRATEGY.md
- **Storage**: 20Gi PVC for models/outputs

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **GPU Scheduling**: Correctly requests NVIDIA/AMD GPU resources
2. **Model Storage**: Persistent volume prevents re-downloads
3. **Ingress with Authentication**: Traefik handles SSL/TLS

#### ❌ Missing
4. **KEDA Autoscaling**:
   - **Gap**: No scale-to-zero configuration
   - **Impact**: GPU idle overnight (80% of time, wasting energy)
   - **SOTA**: KEDA ScaledObject scaling based on HTTP queue or cron
   - **Example**:
     ```yaml
     apiVersion: keda.sh/v1alpha1
     kind: ScaledObject
     metadata:
       name: comfyui-autoscaler
       namespace: kubeai-system
     spec:
       scaleTargetRef:
         name: comfyui
       minReplicaCount: 0  # Scale to zero when idle
       maxReplicaCount: 2  # Max 2 GPUs
       triggers:
         - type: prometheus
           metadata:
             serverAddress: http://prometheus:9090
             metricName: comfyui_queue_depth
             threshold: '1'  # Scale up if >1 job in queue
             query: sum(comfyui_jobs_pending)
         - type: cron
           metadata:
             timezone: Europe/Berlin
             start: 0 8 * * *   # Scale up at 8 AM
             end: 0 22 * * *     # Scale down at 10 PM
             desiredReplicas: '1'
     ```

5. **GPU Metrics Exporter**:
   - **Gap**: No DCGM or ROCm metrics for AMD GPU
   - **Impact**: Cannot track GPU utilization, VRAM usage
   - **SOTA**: AMD SMI exporter + Prometheus scraping
   - **Fix**: Deploy ROCm SMI exporter as DaemonSet

6. **Workflow Queue System**:
   - **Gap**: Direct HTTP requests (no queue buffering)
   - **Impact**: Requests timeout during cold start (30s+ to load models)
   - **SOTA**: Redis/RabbitMQ queue with webhook callback
   - **Fix**: Add ComfyUI Queue plugin, integrate with n8n

7. **Model Hot-Swapping**:
   - **Gap**: All models loaded into VRAM at startup
   - **Impact**: Wasting VRAM (24GB limit = 3-4 models max)
   - **SOTA**: Load models on-demand, cache recent models
   - **Fix**: Configure ComfyUI to lazy-load models

### Recommendations

**Priority 1 (Immediate)**:
1. **Install KEDA** (Helm chart, 5 min setup)
2. **Create ScaledObject** for ComfyUI (scale-to-zero with cron fallback)
3. **Deploy AMD SMI exporter** for GPU metrics

**Priority 2 (1-2 weeks)**:
4. **Add workflow queue system** (Redis + webhook callback)
5. **Configure model lazy-loading** (save 16GB VRAM)
6. **Add Grafana dashboard** for ComfyUI metrics (queue depth, GPU util, job latency)

**Priority 3 (1-2 months)**:
7. **Implement job prioritization** (premium users skip queue)
8. **Add multi-GPU support** (distribute workflows across Jetson + AMD)
9. **Deploy ComfyUI Manager** for custom node installation

---

## 5. Networking & CNI

### Current Implementation
- **CNI**: Flannel (default K3s)
- **Backend**: VXLAN (UDP 8472)
- **Ingress**: Traefik with wildcard DNS (`*.fluxibri.lan`)
- **DNS**: dnsmasq for `.lan` resolution
- **Status**: 🔴 **CRITICAL** - Cross-node pod communication broken

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **Wildcard DNS**: `*.fluxibri.lan` pattern simplifies service discovery
2. **Traefik Ingress**: Automatic SSL/TLS, HTTP routing
3. **Service Mesh-Ready**: Can add Linkerd/Istio later

#### 🔴 **Critical Issue: Cross-Node CNI Broken**

**Symptoms** (per BASE_SERVICES_STATUS.md):
- Traefik (on codeai-fluxibriserver) can reach pods on same node ✅
- Traefik cannot reach pods on other nodes ❌
- Service ClusterIPs don't work across nodes ❌

**Root Cause Analysis**:
1. **Flannel VXLAN Issue**: UDP 8472 blocked or MTU mismatch
2. **Possible Causes**:
   - Firewall blocking VXLAN traffic
   - Missing `net.ipv4.ip_forward=1` on nodes
   - MTU mismatch (common with VXLAN: 1450 vs 1500)
   - Flannel state corruption

**SOTA Fix Options**:

**Option A: Switch to WireGuard-Native (RECOMMENDED)**:
```bash
# On control plane, edit /etc/rancher/k3s/config.yaml:
flannel-backend: wireguard-native

# Restart K3s:
sudo systemctl restart k3s  # On master
sudo systemctl restart k3s-agent  # On workers
```

**Benefits**:
- Encrypted by default (security bonus)
- More reliable than VXLAN
- Lower overhead (kernel-native)
- Auto-recovery from network issues

**Drawbacks**:
- Requires WireGuard kernel module (check with `lsmod | grep wireguard`)
- Short downtime during migration

**Option B: Fix VXLAN (If WireGuard unavailable)**:
```bash
# 1. Check IP forwarding on all nodes:
sudo sysctl net.ipv4.ip_forward
# Should return: net.ipv4.ip_forward = 1

# 2. Open VXLAN port (UDP 8472) on all nodes:
sudo firewall-cmd --permanent --add-port=8472/udp  # firewalld
sudo ufw allow 8472/udp  # ufw
sudo iptables -A INPUT -p udp --dport 8472 -j ACCEPT  # iptables

# 3. Check MTU on flannel.1 interface:
ip addr show flannel.1
# Should be 1450 (50 bytes less than eth0's 1500 for VXLAN overhead)

# 4. Restart Flannel pods:
kubectl rollout restart daemonset/kube-flannel -n kube-flannel
```

**Option C: Switch to Host-Gateway (For Local Networks)**:
```yaml
# /etc/rancher/k3s/config.yaml
flannel-backend: host-gw
```

**Benefits**:
- No encapsulation overhead (fastest)
- Simpler troubleshooting

**Drawbacks**:
- Requires Layer 2 connectivity (all nodes on same VLAN)
- Doesn't work across subnets

#### ❌ Missing

4. **NetworkPolicies**:
   - **Gap**: Most namespaces have no policies (security risk)
   - **Impact**: Any pod can talk to any other pod
   - **SOTA**: Default-deny + explicit allow rules
   - **Fix**: Add template NetworkPolicy to all namespaces:
     ```yaml
     apiVersion: networking.k8s.io/v1
     kind: NetworkPolicy
     metadata:
       name: allow-traefik-ingress
     spec:
       podSelector: {}
       policyTypes:
       - Ingress
       ingress:
       - from:
         - namespaceSelector:
             matchLabels:
               kubernetes.io/metadata.name: kube-system
           podSelector:
             matchLabels:
               app.kubernetes.io/name: traefik
     ```

5. **TLS for All Ingresses**:
   - **Gap**: 7 ingresses missing TLS configuration
   - **Impact**: Unencrypted traffic over LAN
   - **SOTA**: Wildcard cert for `*.fluxibri.lan`
   - **Fix**: Create wildcard certificate Secret, reference in all Ingresses

6. **Service Mesh** (Optional):
   - **Gap**: No mTLS between services
   - **Impact**: Eavesdropping possible on pod-to-pod traffic
   - **SOTA**: Linkerd for lightweight mTLS (Istio overkill for edge)
   - **Fix**: Install Linkerd2 (5 min), annotate namespaces

### Recommendations

**Priority 1 (CRITICAL - Immediate)**:
1. **Fix CNI networking** using WireGuard-native backend (1 hour downtime)
2. **Test cross-node communication** (kubectl exec pod ping other-pod)
3. **Document firewall rules** in `docs/2_how-to/ops/Firewall_Requirements.md`

**Priority 2 (1 week)**:
4. **Add NetworkPolicies** to all namespaces (default-deny + Traefik ingress)
5. **Generate wildcard TLS cert** and apply to all ingresses
6. **Set up monitoring** for Flannel (packet drops, latency)

**Priority 3 (1-2 months)**:
7. **Evaluate Linkerd** for mTLS (security enhancement)
8. **Implement NetworkPolicy for n8n** (only Open WebUI can call webhooks)
9. **Add ingress rate limiting** (prevent DoS)

---

## 6. Storage & Persistence

### Current Implementation
- **Provisioner**: `rancher.io/local-path` (K3s default)
- **NFS**: 500Gi shared model cache
- **PVCs**: 8 active (models, databases, outputs)
- **Backup**: ❌ No automated backup system

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **Shared Model Cache**: Prevents duplicate downloads (savings: 100+ GB)
2. **Persistent PostgreSQL**: n8n workflows survive restarts
3. **Separated Storage Classes**: Models vs. databases vs. outputs

#### ❌ Missing

4. **Automated Backups**:
   - **Gap**: No Velero or Longhorn snapshots
   - **Impact**: Data loss if node fails
   - **SOTA**: Velero with S3 backend (daily snapshots)
   - **Fix**:
     ```bash
     # Install Velero
     helm install velero vmware-tanzu/velero \
       --set configuration.backupStorageLocation[0].bucket=fluxibri-backups \
       --set configuration.backupStorageLocation[0].provider=aws \
       --set credentials.secretContents.cloud="[default]\naws_access_key_id=...\naws_secret_access_key=..."
     
     # Schedule daily backups
     velero schedule create daily --schedule="@daily" --ttl 168h
     ```

5. **Storage Quotas**:
   - **Gap**: No ResourceQuotas on namespaces
   - **Impact**: Runaway jobs can fill disks
   - **SOTA**: Per-namespace storage quotas
   - **Fix**: Add LimitRange + ResourceQuota to each namespace

6. **Monitoring & Alerts**:
   - **Gap**: No alerts for disk usage >80%
   - **Impact**: Silent failures when disk fills
   - **Fix**: Prometheus alerts + Grafana dashboard for PVC usage

### Recommendations

**Priority 1 (Immediate)**:
1. **Deploy Velero** with S3-compatible backend (MinIO on cluster?)
2. **Create backup schedule** (daily full, hourly incremental)
3. **Test restore procedure** (document in runbook)

**Priority 2 (1-2 weeks)**:
4. **Add storage quotas** to all namespaces
5. **Set up disk usage alerts** (Prometheus + Alertmanager)
6. **Document storage architecture** in `docs/4_explanation/Storage_Architecture.md`

**Priority 3 (1-2 months)**:
7. **Evaluate Longhorn** (replicated storage for HA)
8. **Implement snapshot-based DR** (disaster recovery plan)
9. **Add storage tiering** (fast SSDs for models, slow HDDs for logs)

---

## 7. Monitoring & Observability

### Current Implementation
- **Prometheus**: Deployed in `monitoring` namespace
- **Grafana**: Accessible at `https://grafana.fluxibri.lan`
- **Metrics**: Node metrics, K3s control plane, some application metrics
- **Alerting**: ❓ Unknown (not documented)

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **Prometheus Stack**: Industry-standard metrics collection
2. **Grafana Dashboards**: Pre-built K3s dashboards
3. **Long-term Storage**: 15d retention configured

#### 🟡 Partially Implemented

4. **Application Metrics**:
   - **Gap**: No metrics for Open WebUI, n8n, ComfyUI
   - **Impact**: Cannot track user experience, job latency
   - **Fix**: Add ServiceMonitors for each application

5. **GPU Metrics**:
   - **Gap**: AMD GPU not monitored
   - **Impact**: Cannot detect GPU bottlenecks
   - **Fix**: Deploy AMD SMI exporter

#### ❌ Missing

6. **Alerting Rules**:
   - **Gap**: No Prometheus alerts configured
   - **Impact**: No notification for critical issues
   - **SOTA**: Alert on pod crashes, high latency, disk full
   - **Fix**: Create PrometheusRule CRDs:
     ```yaml
     apiVersion: monitoring.coreos.com/v1
     kind: PrometheusRule
     metadata:
       name: ai-workload-alerts
     spec:
       groups:
       - name: ai-workloads
         interval: 30s
         rules:
         - alert: HighInferenceLatency
           expr: histogram_quantile(0.95, kubeai_inference_latency_seconds_bucket) > 5
           for: 5m
           annotations:
             summary: "95th percentile inference latency >5s"
         - alert: GPUOutOfMemory
           expr: amd_smi_vram_used_mb / amd_smi_vram_total_mb > 0.95
           for: 2m
           annotations:
             summary: "GPU VRAM usage >95%"
     ```

7. **Distributed Tracing**:
   - **Gap**: No Jaeger or Tempo for tracing
   - **Impact**: Cannot debug slow multi-service requests
   - **SOTA**: OpenTelemetry + Tempo
   - **Fix**: Deploy Tempo, instrument applications with OTEL SDK

8. **Log Aggregation**:
   - **Gap**: No Loki or ELK stack
   - **Impact**: Hard to search logs across pods
   - **SOTA**: Loki (lightweight) or EFK (full-featured)
   - **Fix**: Deploy Loki with Promtail agents

### Recommendations

**Priority 1 (Immediate)**:
1. **Add ServiceMonitors** for Open WebUI, n8n, ComfyUI
2. **Deploy AMD SMI exporter** for GPU metrics
3. **Create critical alerts** (pod down, disk full, high latency)

**Priority 2 (1-2 weeks)**:
4. **Deploy Loki** for log aggregation
5. **Add Alertmanager** with Slack/email notifications
6. **Create Grafana dashboards** for AI workloads (inference latency, GPU util, queue depth)

**Priority 3 (1-2 months)**:
7. **Deploy Tempo** for distributed tracing
8. **Implement SLO tracking** (99% inference success, p95 latency <5s)
9. **Add cost tracking** (GPU hours, energy consumption)

---

## 8. Security & Compliance

### Current Implementation
- **RBAC**: K3s default
- **TLS**: Traefik with self-signed certs
- **NetworkPolicies**: ❌ Missing
- **Pod Security**: K3s defaults (permissive)

### SOTA Best Practices (2024-2025)

#### ✅ Implemented
1. **TLS Ingress**: Traefik handles SSL termination
2. **Private Deployment**: All services on-premise

#### ❌ Missing

3. **Pod Security Standards (PSS)**:
   - **Gap**: No Pod Security Standards enforced
   - **Impact**: Pods can run as root, mount host paths
   - **SOTA**: Enforce "restricted" PSS on most namespaces
   - **Fix**: Add namespace labels:
     ```yaml
     apiVersion: v1
     kind: Namespace
     metadata:
       name: kubeai-system
       labels:
         pod-security.kubernetes.io/enforce: restricted
         pod-security.kubernetes.io/audit: restricted
         pod-security.kubernetes.io/warn: restricted
     ```

4. **Image Scanning**:
   - **Gap**: No Trivy or Grype scanning
   - **Impact**: Vulnerable images deployed
   - **SOTA**: Pre-admission scanning (Kyverno + Trivy)
   - **Fix**: Deploy Trivy Operator, reject HIGH/CRITICAL CVEs

5. **Secrets Management**:
   - **Gap**: Secrets in K8s etcd (base64 encoded)
   - **Impact**: Exposed if etcd backup leaked
   - **SOTA**: External Secrets Operator + Vault
   - **Fix**: Deploy ESO, migrate credentials to Vault

6. **Audit Logging**:
   - **Gap**: No K8s audit logs enabled
   - **Impact**: Cannot track who changed what
   - **SOTA**: Audit logs → Loki/Elasticsearch
   - **Fix**: Enable audit logging in K3s config, ship to Loki

### Recommendations

**Priority 1 (Immediate)**:
1. **Enforce Pod Security Standards** (restricted for non-system namespaces)
2. **Deploy Trivy Operator** for vulnerability scanning
3. **Enable K8s audit logging**

**Priority 2 (1-2 weeks)**:
4. **Deploy External Secrets Operator** and Vault
5. **Rotate all secrets** (n8n encryption key, DB passwords)
6. **Add NetworkPolicies** (default-deny)

**Priority 3 (1-2 months)**:
7. **Implement SSO** (OAuth2 with Keycloak)
8. **Add admission controller** (Kyverno for policy enforcement)
9. **Conduct security audit** (penetration testing)

---

## 9. Quick Wins (Low-Hanging Fruit)

These can be implemented in <1 hour each with immediate impact:

### 1. Deploy SearxNG (15 min)
```bash
kubectl apply -f deploy/k3s/apps/searxng/
```
**Impact**: Enables web search in Open WebUI RAG

### 2. Fix n8n Missing Service (5 min)
```bash
kubectl apply -f deploy/k3s/_misc/bases/n8n/n8n.yaml
```
**Impact**: Unblocks workflow automation

### 3. Add Prefix Caching to vLLM Models (10 min)
```yaml
# Edit deploy/k3s/kubeai/models/qwen2-5-coder-14b-amd.yaml
spec:
  args:
    - --enable-prefix-caching
```
**Impact**: 3-5× throughput for repeated queries

### 4. Install KEDA (15 min)
```bash
helm repo add kedacore https://kedacore.github.io/charts
helm install keda kedacore/keda --namespace keda --create-namespace
```
**Impact**: Enables autoscaling for all AI workloads

### 5. Add Critical Prometheus Alerts (30 min)
```bash
kubectl apply -f deploy/k3s/core/monitoring/alerts/critical.yaml
```
**Impact**: Get notified before cluster crashes

### 6. Deploy AMD SMI Exporter (20 min)
```bash
# Create DaemonSet with AMD SMI exporter
kubectl apply -f deploy/k3s/core/monitoring/exporters/amd-smi.yaml
```
**Impact**: Monitor GPU utilization, prevent overload

### 7. Add NetworkPolicy for Traefik Ingress (10 min per namespace)
```bash
kubectl apply -f deploy/k3s/core/networking/network-policies/allow-traefik.yaml
```
**Impact**: Improves security posture

### 8. Generate Wildcard TLS Cert (15 min)
```bash
# Using cert-manager
kubectl apply -f deploy/k3s/core/networking/certificates/wildcard-fluxibri-lan.yaml
```
**Impact**: HTTPS for all services

### 9. Enable Velero Backups (30 min)
```bash
helm install velero vmware-tanzu/velero --set configuration.backupStorageLocation[0].bucket=backups
velero schedule create daily --schedule="@daily"
```
**Impact**: Disaster recovery capability

### 10. Document Firewall Rules (20 min)
```bash
# Create docs/2_how-to/ops/Firewall_Requirements.md
# List UDP 8472 (VXLAN), UDP 51820 (WireGuard), etc.
```
**Impact**: Prevents future CNI issues

---

## 10. Long-Term Roadmap (3-6 months)

### Phase 1: Stabilization (Month 1)
- Fix CNI networking (WireGuard migration)
- Deploy KEDA for autoscaling
- Add NetworkPolicies and TLS
- Set up automated backups

### Phase 2: Integration (Month 2-3)
- Open WebUI ↔ n8n webhook integration
- Smart router workflow (complexity-based model selection)
- GPU fractional scheduling
- LoRA adapter support

### Phase 3: Optimization (Month 4-5)
- Distributed tracing (Tempo)
- Cost tracking and optimization
- Canary deployments for models
- Multi-tenancy (team/project isolation)

### Phase 4: Advanced Features (Month 6+)
- Service mesh (Linkerd for mTLS)
- GPU time-slicing (AMD MIG)
- Edge inference (K3s on edge devices)
- Federated learning experiments

---

## Summary: Priority Matrix

| Issue | Impact | Effort | Priority | Fix Time |
|-------|--------|--------|----------|----------|
| **Cross-node CNI broken** | 🔴 Critical | High | P0 | 2-4 hours |
| **Deploy SearxNG** | 🟡 Medium | Low | P1 | 15 min |
| **Fix n8n Service** | 🟡 Medium | Low | P1 | 5 min |
| **Install KEDA** | 🟡 Medium | Low | P1 | 15 min |
| **Add prefix caching** | 🟢 Low | Low | P1 | 10 min |
| **Deploy Velero backups** | 🟡 Medium | Medium | P1 | 30 min |
| **Add critical alerts** | 🟡 Medium | Low | P1 | 30 min |
| **NetworkPolicies** | 🟡 Medium | Medium | P2 | 1-2 hours |
| **TLS for all ingresses** | 🟢 Low | Medium | P2 | 1 hour |
| **Open WebUI ↔ n8n integration** | 🟡 Medium | High | P2 | 1 day |
| **GPU metrics exporter** | 🟢 Low | Medium | P2 | 1 hour |
| **Smart router workflow** | 🟡 Medium | High | P2 | 2 days |
| **Pod Security Standards** | 🟡 Medium | Medium | P3 | 2 hours |
| **Distributed tracing** | 🟢 Low | High | P3 | 1 week |
| **Service mesh (Linkerd)** | 🟢 Low | High | P3 | 1 week |

**Legend**: 🔴 Critical | 🟡 Medium | 🟢 Low

---

## Conclusion

The Fluxibri KI-Lab cluster has a **strong foundation** with heterogeneous hardware support, KubeAI integration, and production-ready monitoring. However, there are **critical gaps** in networking (CNI), autoscaling (KEDA), and security (NetworkPolicies, TLS).

**Immediate Next Steps** (Week 1):
1. **Fix CNI networking** (switch to WireGuard-native)
2. **Deploy quick wins** (SearxNG, KEDA, critical alerts)
3. **Add basic security** (NetworkPolicies, TLS)

**Strategic Focus** (Months 2-3):
- Open WebUI ↔ n8n integration for workflow automation
- KEDA-based autoscaling for cost optimization
- GPU metrics and utilization tracking

With these improvements, the cluster will be **production-ready** for enterprise AI workloads while maintaining the edge/semi-dev flexibility.

---

## References

1. [KubeAI Documentation](https://www.kubeai.org/)
2. [KEDA Scalers](https://keda.sh/docs/2.18/scalers/)
3. [Flannel Troubleshooting](https://github.com/flannel-io/flannel/blob/master/Documentation/troubleshooting.md)
4. [K3s Networking Options](https://docs.k3s.io/networking/basic-network-options)
5. [Open WebUI + n8n Integration](https://www.pondhouse-data.com/blog/integrating-n8n-with-open-webui)
6. [ComfyUI on Kubernetes with GPU](https://github.com/GoingOffRoading/ComfyUI-on-Kubernetes-w-Nvidia-GPU)
7. [GPU Autoscaling with KEDA](https://developers.redhat.com/articles/2025/08/26/optimize-gpu-utilization-kueue-and-keda)
8. [Kubernetes AI/ML Best Practices 2025](https://collabnix.com/kubernetes-and-ai-the-ultimate-guide-to-orchestrating-machine-learning-workloads-in-2025/)
