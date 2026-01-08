---
title: "Phase 3: Production Hardening Roadmap (Jan 15 - Feb 15)"
summary: "4-week implementation plan for cluster stabilization, monitoring, backup, and security hardening"
updated: 2026-01-08
---

# Phase 3 Production Hardening Roadmap

**Timeline:** January 15 - February 15, 2026 (4 weeks)  
**Predecessor:** Phase 2b (vLLM multi-arch deployment)  
**Deliverables:** Production-grade K3s cluster with monitoring, backup, disaster recovery

---

## 📅 Week 1 (Jan 15-22): Observability Foundation

### Objectives
- Deploy Prometheus + Grafana
- Enable health check visualization
- Configure alerting rules
- Verify metrics collection from all services

### Tasks

#### 1.1 Deploy Prometheus Stack

**Files to create:**
```
deploy/k3s/core/monitoring/
├── namespace.yaml
├── prometheus-deployment.yaml
├── prometheus-configmap.yaml
├── prometheus-service.yaml
├── grafana-deployment.yaml
├── grafana-datasource-configmap.yaml
├── grafana-dashboards-configmap.yaml
└── kustomization.yaml
```

**Key configuration (Prometheus):**
```yaml
global:
  scrape_interval: 30s      # Shorter = more data, higher resource usage
  evaluation_interval: 30s
  external_labels:
    cluster: 'fluxibri'
    environment: 'production'

scrape_configs:
- job_name: 'kubernetes-apiservers'
  kubernetes_sd_configs:
  - role: endpoints
  scheme: https
  tls_config:
    ca_file: /var/run/secrets/kubernetes.io/serviceaccount/ca.crt

- job_name: 'kubernetes-nodes'
  kubernetes_sd_configs:
  - role: node
  scheme: https
  tls_config:
    ca_file: /var/run/secrets/kubernetes.io/serviceaccount/ca.crt

- job_name: 'kubernetes-pods'
  kubernetes_sd_configs:
  - role: pod
  relabel_configs:
  - source_labels: [__meta_kubernetes_pod_annotation_prometheus_io_scrape]
    action: keep
    regex: true
  - source_labels: [__meta_kubernetes_pod_annotation_prometheus_io_path]
    action: replace
    target_label: __metrics_path__
    regex: (.+)
  - source_labels: [__address__, __meta_kubernetes_pod_annotation_prometheus_io_port]
    action: replace
    regex: ([^:]+)(?::\d+)?;(\d+)
    replacement: $1:$2
    target_label: __address__
```

**Grafana dashboards to create:**
- Kubernetes cluster overview (nodes, pods, capacity)
- vLLM inference metrics (model loading time, inference latency, throughput)
- Resource utilization (CPU, memory, disk per node)
- Network metrics (bandwidth, packets, errors)

**Deployment command:**
```bash
kubectl apply -k deploy/k3s/core/monitoring/
```

**Verification:**
```bash
# Prometheus UI (port 9090)
kubectl port-forward -n monitoring svc/prometheus 9090:9090

# Grafana UI (port 3000)
kubectl port-forward -n monitoring svc/grafana 3000:3000
# Default credentials: admin/admin
```

#### 1.2 Configure AlertManager

**File:** `deploy/k3s/core/monitoring/alertmanager-configmap.yaml`

```yaml
global:
  resolve_timeout: 5m
  slack_api_url: "https://hooks.slack.com/services/YOUR/WEBHOOK/URL"

route:
  receiver: 'slack-default'
  group_by: ['alertname', 'cluster']
  group_wait: 10s
  group_interval: 10s
  repeat_interval: 24h
  
  routes:
  - match:
      severity: critical
    receiver: 'slack-critical'
    continue: true
  
  - match:
      severity: warning
    receiver: 'slack-default'

receivers:
- name: 'slack-default'
  slack_configs:
  - channel: '#fluxibri-alerts'
    title: 'Warning: {{ .GroupLabels.alertname }}'
    text: '{{ range .Alerts }}{{ .Annotations.description }}{{ end }}'

- name: 'slack-critical'
  slack_configs:
  - channel: '#fluxibri-critical'
    title: 'CRITICAL: {{ .GroupLabels.alertname }}'
    text: '@channel {{ range .Alerts }}{{ .Annotations.description }}{{ end }}'
```

#### 1.3 Create Alert Rules

**File:** `deploy/k3s/core/monitoring/prometheus-rules.yaml`

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: fluxibri-alerts
spec:
  groups:
  - name: kubernetes.rules
    interval: 30s
    rules:
    
    # Critical: Node not ready
    - alert: NodeNotReady
      expr: kube_node_status_condition{condition="Ready",status="true"} == 0
      for: 5m
      annotations:
        summary: "Node {{ $labels.node }} not ready"
        runbook_url: "https://wiki.fluxibri.ai/runbooks/node-not-ready"
    
    # Warning: High memory usage
    - alert: HighMemoryUsage
      expr: |
        (1 - (node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)) * 100 > 80
      for: 10m
      annotations:
        summary: "High memory usage on {{ $labels.node }}: {{ $value }}%"
    
    # Warning: High disk usage
    - alert: HighDiskUsage
      expr: |
        (1 - (node_filesystem_avail_bytes / node_filesystem_size_bytes)) * 100 > 70
      for: 10m
      annotations:
        summary: "High disk usage on {{ $labels.device }}: {{ $value }}%"
    
    # Critical: Pod restart loop
    - alert: PodRestartingTooOften
      expr: |
        rate(kube_pod_container_status_restarts_total[1h]) > 0.5
      for: 5m
      annotations:
        summary: "Pod {{ $labels.pod }} restarting frequently"
        description: "Pod {{ $labels.namespace }}/{{ $labels.pod }} restarted {{ $value }} times in the last hour"
    
    # Warning: vLLM inference latency high
    - alert: VLLMInferenceLatencyHigh
      expr: |
        histogram_quantile(0.95, rate(vllm_request_duration_seconds_bucket[5m])) > 10
      for: 5m
      annotations:
        summary: "vLLM 95th percentile latency > 10s"
        description: "Inference may be slow, check GPU utilization"
    
    # Critical: vLLM pod error rate high
    - alert: VLLMErrorRateHigh
      expr: |
        rate(vllm_request_errors_total[5m]) / rate(vllm_request_total[5m]) > 0.05
      for: 5m
      annotations:
        summary: "vLLM error rate > 5%"
        description: "Check logs: kubectl logs -n exo-system <pod-name>"
```

#### 1.4 Deploy Kepler (Energy Monitoring)

**File:** `deploy/k3s/core/monitoring/kepler-deployment.yaml`

Kepler provides per-pod energy consumption tracking across heterogeneous architectures:
- AMD64 RAPL (Reading Architecture-Level Performance): CPU power via MSR
- ARM64: ACPI power estimation
- GPU: NVIDIA/AMD power telemetry

**Deployment:**
```bash
kubectl apply -f deploy/k3s/core/monitoring/kepler-deployment.yaml
```

**Verification:**
```bash
# Check Kepler metrics
kubectl logs -n monitoring kepler-0 | grep "^kepler"

# Query energy usage per architecture
curl -s http://prometheus:9090/api/v1/query?query='kepler_pod_energy_total{cpu_architecture="amd64"}' | jq
curl -s http://prometheus:9090/api/v1/query?query='kepler_pod_energy_total{cpu_architecture="arm64"}' | jq
```

### Verification Checklist (Week 1 EOW)

- [ ] Prometheus running and scraping metrics
- [ ] At least 1000 time series in Prometheus
- [ ] Grafana dashboards displaying data
- [ ] AlertManager configured and testing Slack integration
- [ ] Kepler metrics visible in Prometheus
- [ ] 30+ day retention configured (storage: 50Gi PVC)

---

## 📅 Week 2 (Jan 22-29): Backup & Recovery

### Objectives
- Deploy automated backup system
- Test disaster recovery procedures
- Configure backup retention and rotation
- Document runbooks for recovery

### Tasks

#### 2.1 Deploy Backup Automation

**Files to create:**
```
deploy/k3s/core/backup/
├── namespace.yaml
├── backup-cronjob-etcd.yaml       # Daily etcd backup
├── backup-cronjob-prometheus.yaml # Daily Prometheus snapshot
├── backup-cronjob-grafana.yaml    # Daily Grafana dashboard export
├── backup-pvc.yaml                # Backup storage
└── kustomization.yaml
```

**etcd backup (CronJob):**
```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: backup-etcd
  namespace: backup
spec:
  schedule: "2 * * * *"  # 02:xx UTC daily
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: backup-sa
          containers:
          - name: backup
            image: bitnami/etcd:3.5
            command:
            - /bin/sh
            - -c
            - |
              ETCDCTL_API=3 etcdctl \
                --endpoints=https://127.0.0.1:2379 \
                --cert=/etc/kubernetes/pki/etcd/server.crt \
                --key=/etc/kubernetes/pki/etcd/server.key \
                --cacert=/etc/kubernetes/pki/etcd/ca.crt \
                snapshot save /backup/etcd-$(date +%Y%m%d-%H%M%S).db
              # Keep only last 30 backups
              cd /backup && ls -t etcd-*.db | tail -n +31 | xargs rm -f
            volumeMounts:
            - name: backup-storage
              mountPath: /backup
            - name: etcd-certs
              mountPath: /etc/kubernetes/pki/etcd
              readOnly: true
          volumes:
          - name: backup-storage
            persistentVolumeClaim:
              claimName: backup-pvc
          - name: etcd-certs
            hostPath:
              path: /etc/kubernetes/pki/etcd
              type: Directory
          restartPolicy: OnFailure
```

**Prometheus backup:**
```yaml
# Backup via API + tar compression
script: |
  curl -s http://prometheus:9090/api/v1/admin/tsdb/snapshot | jq -r '.data.name' > /tmp/snapshot_name.txt
  SNAPSHOT_NAME=$(cat /tmp/snapshot_name.txt)
  cd /prometheus/snapshots
  tar czf /backup/prometheus-${SNAPSHOT_NAME}.tar.gz "${SNAPSHOT_NAME}"
  rm -rf "${SNAPSHOT_NAME}"
```

**Verification:**
```bash
# Check backup success
kubectl get cronjobs -n backup
kubectl get pods -n backup  # Should complete with status Success

# List backups
kubectl exec -it -n backup backup-pvc -- ls -lh /backup/
```

#### 2.2 Test Disaster Recovery

**Procedure 1: Restore etcd from backup**

```bash
# 1. Stop K3s control plane
ssh codeai@192.168.1.12 "sudo systemctl stop k3s"

# 2. Backup current data directory
ssh codeai@192.168.1.12 "sudo cp -r /var/lib/rancher/k3s/server /var/lib/rancher/k3s/server.bak"

# 3. Restore from backup
ssh codeai@192.168.1.12 "
  ETCDCTL_API=3 etcdctl snapshot restore \
    /backup/etcd-20260122-020000.db \
    --data-dir=/var/lib/rancher/k3s/server/db/etcd \
    --skip-hash-check
"

# 4. Restart K3s
ssh codeai@192.168.1.12 "sudo systemctl start k3s"

# 5. Verify cluster
kubectl get nodes  # Should show 7 nodes Ready
```

**Procedure 2: Verify Prometheus data retention**

```bash
# 1. Check backup completeness
kubectl logs -n backup <backup-prometheus-pod>
# Should show successful snapshot creation

# 2. Verify backup file integrity
kubectl exec -it -n backup backup-pvc -- tar tzf /backup/prometheus-20260122.tar.gz | head
# Should list prometheus data files
```

**Procedure 3: Monthly recovery test**

Schedule this in calendar (monthly task):
```bash
# 1. Backup current cluster (for rollback)
kubectl cp -n monitoring prometheus-0:/prometheus /tmp/prometheus-prod-backup

# 2. Restore to test environment (separate K3s cluster or namespace)
# [Implementation: depends on test environment setup]

# 3. Verify all data present
kubectl exec -it prometheus-test-0 -- promtool query instant 'up'
# Should return all 7 nodes Up

# 4. Cleanup test environment
kubectl delete -f deploy/k3s/test/
```

#### 2.3 Create Recovery Runbooks

**File:** `docs/5_development/DISASTER_RECOVERY_RUNBOOKS.md`

```markdown
# Disaster Recovery Runbooks

## RB-001: Restore Full Cluster from etcd Backup
**Time to recover:** 5-10 minutes
**Data loss:** None (assuming backup <1 day old)
**Procedure:**
1. [Step-by-step instructions]
2. [Verification steps]
3. [Rollback procedure if restore fails]

## RB-002: Restore Single Namespace
**Time to recover:** 2-5 minutes
**Procedure:** kubectl api-resources, kubectl get all -n <ns>, restore from YAML

## RB-003: Restore PersistentVolume from Backup
**Time to recover:** 10-30 minutes (depends on volume size)
**Procedure:** Restore volume snapshot, mount, verify data integrity

## RB-004: Restore Prometheus Metrics
**Time to recover:** 5-10 minutes
**Procedure:** Extract prometheus-*.tar.gz to /prometheus volume

## RB-005: Rebuild Node from Scratch
**Time to recover:** 30-60 minutes (K3s installation + node join)
**Procedure:** [Detailed node rebuild steps]
```

### Verification Checklist (Week 2 EOW)

- [ ] Backup CronJobs running successfully
- [ ] etcd backup files present and time-stamped
- [ ] Prometheus snapshots created daily
- [ ] Backup retention policy working (old backups deleted)
- [ ] Test restore procedure completed successfully
- [ ] Runbooks written and verified
- [ ] Monitoring alerts for backup failures configured

---

## 📅 Week 3 (Jan 29-Feb 5): Network Resilience & Security

### Objectives
- Configure CoreDNS resilience
- Deploy Network Policies (zero-trust)
- Enable RBAC enforcement
- Configure secrets encryption at rest

### Tasks

#### 3.1 CoreDNS Resilience

**Current setup:** K3s includes CoreDNS (coredns pod in kube-system)

**Enhancements:**
```yaml
# 1. NodeLocal DNSCache (cache DNS queries locally on each node)
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: node-local-dns
  namespace: kube-system
spec:
  # Caches DNS queries, reduces load on CoreDNS
  # Falls back to CoreDNS if local cache fails
  
# 2. External DNS upstreams (fallback to 8.8.8.8, 1.1.1.1)
# In CoreDNS ConfigMap:
upstream 8.8.8.8:53 1.1.1.1:53

# 3. CoreDNS monitoring
# Add Prometheus scrape config for coredns:9153/metrics
```

**Deployment:**
```bash
kubectl apply -f deploy/k3s/core/networking/node-local-dns.yaml
kubectl apply -f deploy/k3s/core/networking/coredns-config.yaml
```

**Verification:**
```bash
# Test DNS from pod
kubectl run -it --rm debug --image=busybox --restart=Never -- nslookup kubernetes.default

# Check CoreDNS metrics
curl -s http://coredns:9153/metrics | grep coredns_dns_request_count_total
```

#### 3.2 Network Policies (Zero-Trust)

**Strategy:** Default deny all, explicit allow required

**Files:**
```
deploy/k3s/core/networking/network-policies/
├── 00-default-deny-all.yaml
├── 10-allow-kube-system.yaml
├── 20-allow-monitoring.yaml
├── 30-allow-exo-vllm.yaml
├── 40-allow-external-ingress.yaml
└── kustomization.yaml
```

**Example: Default deny**
```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
spec:
  podSelector: {}  # Applies to all pods
  policyTypes:
  - Ingress
  - Egress
```

**Example: Allow DNS (required)**
```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dns-access
spec:
  podSelector:
    matchExpressions:
    - key: k8s-app
      operator: NotIn
      values:
      - kube-dns
  policyTypes:
  - Egress
  egress:
  - to:
    - namespaceSelector:
        matchLabels:
          name: kube-system
    - podSelector:
        matchLabels:
          k8s-app: kube-dns
    ports:
    - protocol: UDP
      port: 53
```

**Deployment progression:**
1. Week 3: Deploy with `policyTypes: []` (observational, no enforcement)
2. Week 4: Deploy with `policyTypes: [Ingress]` (inbound only)
3. Week 5: Deploy with `policyTypes: [Ingress, Egress]` (full zero-trust)

**Verification:**
```bash
# Check policies deployed
kubectl get networkpolicies -A

# Test connectivity (should fail without explicit allow)
kubectl run -it --rm debug --image=busybox --restart=Never -- wget -O- http://exo-vllm:8000
# Expected: Connection refused (blocked by policy)

# Test allowed traffic
# [Depends on specific policy configuration]
```

#### 3.3 RBAC Configuration

**Current state:** Minimal RBAC (K3s default)

**Hardening:**

1. **Default deny all permissions**
```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: empty
rules: []
```

2. **Create minimal roles per service**
```yaml
# Example: vLLM StatefulSet RBAC
apiVersion: v1
kind: ServiceAccount
metadata:
  name: exo-vllm
  namespace: exo-system

---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: exo-vllm
  namespace: exo-system
rules:
- apiGroups: [""]
  resources: ["configmaps", "secrets"]
  verbs: ["get", "list", "watch"]
  resourceNames: ["exo-vllm-config", "exo-vllm-secrets"]

---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: exo-vllm
  namespace: exo-system
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: exo-vllm
subjects:
- kind: ServiceAccount
  name: exo-vllm
  namespace: exo-system
```

3. **Audit RBAC (find overly permissive roles)**
```bash
# Find ClusterRole with wildcard (*) verbs
kubectl get clusterroles -o json | \
  jq '.items[] | select(.rules[].verbs[] | select(. == "*"))'

# Find bindings to default service account
kubectl get rolebindings -A -o json | \
  jq '.items[] | select(.subjects[].name == "default")'
```

#### 3.4 Secrets Encryption at Rest

**Enable on K3s:**

```bash
# 1. Create encryption key
openssl rand -base64 32 > /var/lib/rancher/k3s/server/cred/encryption.key
sudo chmod 600 /var/lib/rancher/k3s/server/cred/encryption.key

# 2. Create encryption provider config
sudo tee /var/lib/rancher/k3s/server/cred/encryption-config.yaml > /dev/null <<'EOF'
apiVersion: apiserver.config.k8s.io/v1
kind: EncryptionConfiguration
resources:
- resources:
  - secrets
  providers:
  - aescbc:
      keys:
      - name: key1
        secret: $(cat /var/lib/rancher/k3s/server/cred/encryption.key | base64 -w0)
  - identity: {}
EOF

# 3. Configure K3s to use encryption
echo 'KUBE_API_ARGS="--encryption-provider-config=/var/lib/rancher/k3s/server/cred/encryption-config.yaml"' | \
  sudo tee -a /etc/default/k3s

# 4. Restart K3s
sudo systemctl restart k3s

# 5. Rotate secrets (re-encrypt with new provider)
kubectl get secrets -A -o json | kubectl apply -f -
```

**Verification:**
```bash
# Check etcd directly (secrets should be encrypted)
ssh codeai@192.168.1.12 "
  ETCDCTL_API=3 etcdctl \
    --endpoints=https://127.0.0.1:2379 \
    --cacert=/etc/kubernetes/pki/etcd/ca.crt \
    --cert=/etc/kubernetes/pki/etcd/server.crt \
    --key=/etc/kubernetes/pki/etcd/server.key \
    get /registry/secrets/default/my-secret | head
"
# Should show binary/encrypted data, not plain text
```

### Verification Checklist (Week 3 EOW)

- [ ] CoreDNS resilience configured
- [ ] NodeLocal DNSCache deployed
- [ ] Network Policies deployed (observational phase)
- [ ] RBAC audit completed
- [ ] Service accounts created per app
- [ ] Secrets encryption enabled
- [ ] All nodes can encrypt/decrypt secrets

---

## 📅 Week 4 (Feb 5-15): Hardening & Documentation

### Objectives
- Complete security hardening
- Write operational runbooks
- Performance load testing
- Final production readiness review

### Tasks

#### 4.1 Security Hardening Checklist

```bash
# 1. Pod Security Standards (enabled on all namespaces)
kubectl label namespace default \
  pod-security.kubernetes.io/enforce=restricted \
  pod-security.kubernetes.io/audit=restricted

# 2. kube-bench (security audit tool)
kubectl apply -f https://raw.githubusercontent.com/aquasecurity/kube-bench/main/job-gke.yaml
kubectl logs -f job/kube-bench
# Review recommendations and remediate

# 3. kubesec (static YAML analysis)
kubesec scan deploy/k3s/**/*.yaml
# Fix any HIGH/CRITICAL issues

# 4. Verify TLS certificates validity
kubectl get certificates -A
for cert in $(kubectl get certificates -A -o name); do
  kubectl describe $cert | grep -A 2 "Valid"
done
```

#### 4.2 Operational Runbooks

**Create:**
- `docs/5_development/INCIDENT_RESPONSE_RUNBOOKS.md`
- `docs/5_development/SCALING_AND_CAPACITY_RUNBOOKS.md`
- `docs/5_development/UPGRADE_RUNBOOKS.md`
- `docs/5_development/TROUBLESHOOTING_GUIDE.md`

**Example structure:**
```markdown
# Incident Response Runbooks

## INC-001: High CPU Usage
**Detection:** AlertManager fires `HighCPUUsage` alert
**Investigation:**
1. Identify pod: `kubectl top pods -A --sort-by=cpu`
2. Check logs: `kubectl logs <pod>`
3. Profile (if Go app): Enable pprof, analyze heap
**Resolution:**
1. If OOMKill likely: Increase memory limit
2. If runaway loop: Patch code and redeploy
3. If legitimate load: Scale horizontally
**Prevention:**
- Set resource limits
- Enable HPA for auto-scaling
- Monitor trends (weekly review)

## INC-002: Persistent Volume Full
**Detection:** Alert `HighDiskUsage` or pod can't write
**Investigation:**
1. Check usage: `kubectl exec <pod> -- df -h`
2. Identify large files: `kubectl exec <pod> -- du -sh /<path>/*`
**Resolution:**
1. If logs: Enable log rotation or cleanup old logs
2. If cache: Flush cache and trigger cleanup CronJob
3. If data: Expand PVC or migrate to larger storage
**Prevention:**
- Set quota on PVC
- Deploy cleanup CronJob (weekly)
- Monitor disk growth trends
```

#### 4.3 Load Testing

**Objective:** Determine cluster maximum capacity

**Test 1: vLLM inference throughput**
```bash
# Generate 100 concurrent inference requests
for i in {1..100}; do
  curl -X POST http://localhost:8000/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{"model": "TinyLlama-1.1B-Chat-v1.0", "messages": [{"role": "user", "content": "Hello"}], "max_tokens": 10}' \
    &
done
wait

# Measure:
# - Response time (p50, p95, p99)
# - Error rate
# - GPU memory usage
# - Node CPU usage
```

**Test 2: Cluster scaling**
```bash
# Deploy load generator
kubectl apply -f tests/load-generator-deployment.yaml

# Monitor scaling
kubectl get hpa -w

# Expected: Pods scale from 3 to 10+ as load increases
```

**Test 3: High availability**
```bash
# Kill a pod mid-request
kubectl delete pod -n exo-system exo-vllm-0

# Verify:
# - Requests fail over to remaining pods
# - New pod created within 30 seconds
# - Zero downtime recovery
```

#### 4.4 Production Readiness Review

**Checklist:**

**Availability:**
- [ ] Min 3 replicas for critical services
- [ ] Pod disruption budgets configured
- [ ] Liveness + readiness probes passing
- [ ] Zero-downtime rolling update tested
- [ ] Multi-node failover tested

**Observability:**
- [ ] Prometheus metrics collected (>5000 time series)
- [ ] Grafana dashboards created (cluster, vLLM, infrastructure)
- [ ] Alerting rules active (10+ alerts configured)
- [ ] Log aggregation working (if enabled)

**Backup & Recovery:**
- [ ] etcd backup running daily
- [ ] Prometheus backup running daily
- [ ] Restore tested monthly
- [ ] RTO/RPO defined and met
  * RTO (Recovery Time Objective): <10 minutes
  * RPO (Recovery Point Objective): <1 hour

**Security:**
- [ ] Pod Security Standards enforced
- [ ] Network Policies active (phase 3 or full)
- [ ] RBAC configured (no overly permissive roles)
- [ ] Secrets encryption enabled
- [ ] TLS for all external traffic
- [ ] No hardcoded credentials in YAML

**Performance:**
- [ ] Resource requests/limits set for all pods
- [ ] HPA configured for auto-scaling
- [ ] Load testing completed
- [ ] Baseline metrics documented
- [ ] Bottlenecks identified and mitigated

**Operations:**
- [ ] Runbooks written (incident, scaling, upgrade, troubleshooting)
- [ ] On-call rotation established
- [ ] Documentation up-to-date
- [ ] Deployment automation tested

### Verification Checklist (Week 4 EOW)

- [ ] Security audit completed (kube-bench, kubesec)
- [ ] All runbooks written and tested
- [ ] Load testing completed
- [ ] Capacity planning documented
- [ ] All alerts tested
- [ ] Restore procedure validated
- [ ] Production readiness review signed off

---

## 🎯 Success Criteria

**By Feb 15, 2026:**

✅ **Observability:** Real-time monitoring of all cluster components, custom dashboards for vLLM  
✅ **Reliability:** 99.9% uptime, automated failover, zero-downtime updates  
✅ **Backup:** Daily automated backups, <10 min restore, monthly test passed  
✅ **Security:** Pod Security Standards, Network Policies (at least ingress), RBAC, encrypted secrets  
✅ **Documentation:** Runbooks for incident response, scaling, upgrades, troubleshooting  
✅ **Performance:** Measured baselines, bottlenecks identified, capacity plan created  

**Outcome:** Production-grade K3s cluster ready for enterprise workloads

---

## 📊 Resource Requirements (Weekly)

| Week | Operator Time | Disk Space | Memory | CPU |
|------|---------------|-----------|--------|-----|
| 1 | 20 hours | +50Gi (Prometheus, Grafana) | +2Gi | +2 cores |
| 2 | 15 hours | +100Gi (backups) | +1Gi | +1 core |
| 3 | 15 hours | 0 (network policies) | 0 | 0 |
| 4 | 10 hours | 0 | 0 | 0 |
| **Total** | **60 hours** | **150Gi** | **3Gi** | **3 cores** |

---

## 📝 Deliverables Checklist

- [ ] `deploy/k3s/core/monitoring/` (Prometheus + Grafana + Kepler)
- [ ] `deploy/k3s/core/backup/` (etcd, Prometheus, Grafana backups)
- [ ] `deploy/k3s/core/networking/` (CoreDNS, NodeLocal DNS, Network Policies)
- [ ] `docs/5_development/DISASTER_RECOVERY_RUNBOOKS.md`
- [ ] `docs/5_development/INCIDENT_RESPONSE_RUNBOOKS.md`
- [ ] `docs/5_development/SCALING_AND_CAPACITY_RUNBOOKS.md`
- [ ] `docs/5_development/UPGRADE_RUNBOOKS.md`
- [ ] `docs/5_development/PRODUCTION_READINESS_CHECKLIST.md`
- [ ] `tests/load-testing/` (load generator, performance test suite)
- [ ] Git commit: "feat: Phase 3 production hardening complete (observability, backup, network resilience, security)"

---

**Next Phase (Phase 4):** Advanced topics (Istio service mesh, Tekton CI/CD, multi-cluster federation)

