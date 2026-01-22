---
title: "Operations Master Index"
summary: "Master runbook index for all cluster operations - find your issue and fix it fast"
updated: 2026-01-08
---

# Operations Master Index

**Your cluster is broken. Find the problem and fix it here.**

---

## 🚨 Emergency Procedures (Cluster Isn't Working)

### "My cluster is completely down / nodes not responding"
→ [Cluster Power Cycle Runbook](Cluster_Power_Cycle_Runbook.md)

### "Specific pod/service isn't responding"
→ [Service Troubleshooting Quick Start](Service_Troubleshooting_Quick_Start.md)

### "DNS not resolving (can't reach services)"
→ [DNS Resilience Runbook](DNS_Based_Configuration.md)

### "I can't SSH into a node"
→ [SSH Troubleshooting Quick Reference](SSH_Troubleshooting_Quick_Reference.md) ⭐ START HERE

### "I need to power down nodes gracefully"
→ [Cluster Shutdown Procedure](Cluster_Shutdown_Procedure.md)

---

## ✅ Health Checks & Validation

### "Is my cluster healthy?"
→ [HEALTH_CHECK_GUIDE.md](HEALTH_CHECK_GUIDE.md) - Manual & Automated checks

### "Are all nodes ready?"
```bash
kubectl get nodes
kubectl top nodes
```

### "Are critical services running?"
```bash
kubectl get pods -A | grep -E "coredns|traefik|registry"
kubectl get pods --all-namespaces --field-selector=status.phase!=Running
```

### "Check disk space"
```bash
df -h
kubectl get pv
```

---

## 🔧 Setup & Configuration

### "Configure container registry authentication"
→ [Private Registry Configuration](../setup/Private_Registry_Configuration.md)

### "Setup DNS (UniFi or local)"
→ [DNS Configuration Guide](../setup/DNS_Configuration_Guide.md)

### "Generate/manage TLS certificates"
→ [TLS Certificate Management](../setup/TLS_Certificate_Management.md)

### "Configure NFS storage"
→ [NFS Provisioner Setup](NFS_Provisioner_Setup.md)

### "Setup resource limits and quotas"
→ [Resource Limits and Quotas](Resource_Limits_and_Quotas.md)

---

## ⚡ Energy & Sustainability

### "Setup solar power monitoring (PV + battery)"
→ [PV Energy Integration Rollout](PV_Energy_Integration_Rollout.md) ⭐ Complete setup guide

### "Monitor per-pod energy consumption"
→ [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md)

### "Generate energy reports and dashboards"
→ [Energy Reports and Dashboards](Energy_Reports_and_Dashboards.md)

### "Check current power usage"
```bash
kubectl exec -n default deployment/kepler -- curl http://localhost:8888/metrics | grep kepler_
```

---

## 🚀 Optimization & Performance

**Ziel:** Maximale Performance und minimaler Stromverbrauch durch 6-schichtige Bare Metal Optimierung.

### "Run the automated optimization suite"

```bash
bash scripts/ops/bare-metal-optimization.sh
```

### "How do I optimize for Bare Metal?"

→ [Bare Metal Optimization Quick Start](Bare_Metal_Optimization_Quick_Start.md) ⭐ START HERE

### "What are the technical details of the optimization?"

→ [Bare Metal Optimization Guide](../../3_reference/Bare_Metal_Optimization_Guide.md) - Deep dive

---

## �📊 Monitoring & Observability

### "Setup Prometheus + Grafana"
→ [Metrics Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md)

### "View cluster metrics in real-time"
```bash
kubectl top nodes
kubectl top pods -A --sort-by=memory
```

### "Check service health and uptime"
```bash
kubectl get endpoints -A
kubectl describe svc <service-name>
```

### "View logs for a service"
```bash
kubectl logs -f deployment/<service-name>
kubectl logs -f <pod-name> --tail=100
```

---

## 🐳 Container & Image Management

### "Build and push a Docker image"
→ [Container Registry Configuration](../setup/Private_Registry_Configuration.md)

### "Deploy a new version of a service"
→ [Kubernetes Deployment Workflow](Kubernetes_Deployment_Workflow.md)

### "Restart a service (rolling update)"
```bash
kubectl rollout restart deployment/<service-name>
kubectl rollout status deployment/<service-name>
```

### "Check image versions running in cluster"
```bash
kubectl get pods -A -o jsonpath='{.items[*].spec.containers[*].image}' | tr ' ' '\n' | sort | uniq
```

---

## 🔗 Networking & Ingress

### "Expose a service publicly (Traefik ingress)"
→ [Traefik Ingress Quick Start](../networking/Traefik_Ingress_Quick_Start.md)

### "Check Ingress status"
```bash
kubectl get ingress -A
kubectl describe ingress <name>
```

### "Verify Traefik is running"
```bash
kubectl get pods -n kube-system | grep traefik
curl http://localhost/health
```

---

## 🛡️ Security & Access Control

### "Manage RBAC (who can do what)"
→ [RBAC Configuration Guide](RBAC_Configuration_Guide.md)

### "Create/manage secrets"
```bash
kubectl create secret generic <secret-name> --from-literal=key=value
kubectl get secrets -A
```

### "Audit access and permissions"
```bash
kubectl auth can-i get pods --as=system:serviceaccount:default:sa-name
```

---

## 📈 Scaling & Performance

### "Scale a deployment up/down"
```bash
kubectl scale deployment/<name> --replicas=<count>
```

### "Check resource utilization"
→ [Metrics Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md)

### "Optimize resource limits for performance"
→ [Resource Limits and Quotas](Resource_Limits_and_Quotas.md)

### "Check for resource bottlenecks"
```bash
kubectl describe node <node-name>  # Check allocatable resources
kubectl get resourcequota -A        # Check quotas
```

---

## 🔄 Backup & Disaster Recovery

### "Backup cluster configuration"
→ [Cluster Backup Procedure](Cluster_Backup_Procedure.md)

### "Restore from backup"
→ [Cluster Restore Procedure](Cluster_Restore_Procedure.md)

### "Backup persistent data"
```bash
kubectl exec <pod> -- tar czf - /path/to/data | tar xzf - -C /backup/
```

---

## 🧪 Testing & Validation

### "Test connectivity between services"
```bash
kubectl run -it --image=busybox --restart=Never -- sh
# Inside pod: wget http://service-name:port
```

### "Test DNS resolution"
```bash
kubectl run -it --image=busybox --restart=Never -- nslookup kubernetes.default
```

### "Validate YAML manifests"
```bash
kubectl apply --dry-run=client -f manifest.yaml
kubectl api-resources  # List all resource types
```

---

## 🤖 Inference & AI Workloads

### "Choose between vLLM and Exo for inference"
→ **[LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)** ⭐ Decision matrix + architecture

### "Deploy production inference (vLLM)"
→ [vLLM Distributed Sharding Deployment](../exo/vLLM_Distributed_Sharding_Deployment.md)

### "Deploy experimental inference (Exo)"
→ [Exo Quick Reference](../deploy/Exo_Quick_Reference.md)

### "Check inference performance"
```bash
kubectl logs -f deployment/vllm-ray-head  # vLLM logs
kubectl logs -f daemonset/exo  # Exo logs
```

---

## 📋 By Use Case

### "I'm Setting Up a New Cluster"
1. [CHECK_K3S_STACK.md](CHECK_K3S_STACK.md) - Verify base setup
2. [DNS Configuration Guide](../setup/DNS_Configuration_Guide.md) - Setup DNS
3. [Private Registry Configuration](../setup/Private_Registry_Configuration.md) - Configure registry
4. [Traefik Ingress Quick Start](../networking/Traefik_Ingress_Quick_Start.md) - Expose services

### "I'm Deploying a New Service"
1. [Traefik Ingress Quick Start](../networking/Traefik_Ingress_Quick_Start.md) - Understand ingress
2. [Private Registry Configuration](../setup/Private_Registry_Configuration.md) - Build image
3. [Kubernetes Deployment Workflow](Kubernetes_Deployment_Workflow.md) - Deploy
4. [Service Troubleshooting Quick Start](Service_Troubleshooting_Quick_Start.md) - Verify

### "I'm Deploying Inference Workloads"
1. **[LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)** - Choose vLLM vs. Exo
2. [vLLM Quick Start](../exo/Phase_2b_vLLM_Sharding_Ready.md) - Production deployment
3. [Exo Deployment Guide](../deploy/Exo_Deployment_Guide.md) - Experimental deployment
4. Monitor with [Kepler Energy Monitoring](Kepler_Energy_Monitoring_Guide.md)

### "I'm Monitoring & Scaling"
1. [Metrics Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md) - Setup monitoring
2. [Resource Limits and Quotas](Resource_Limits_and_Quotas.md) - Set resource caps
3. [PV Energy Integration Rollout](PV_Energy_Integration_Rollout.md) - Monitor power

### "I'm Troubleshooting an Issue"
1. [CHECK_K3S_STACK.md](CHECK_K3S_STACK.md) - Start with health check
2. [SSH Troubleshooting Quick Reference](SSH_Troubleshooting_Quick_Reference.md) - Access nodes
3. [Service Troubleshooting Quick Start](Service_Troubleshooting_Quick_Start.md) - Debug service
4. [Cluster Power Cycle Runbook](Cluster_Power_Cycle_Runbook.md) - Last resort

### "I'm Managing Energy/Sustainability"
1. [PV Energy Integration Rollout](PV_Energy_Integration_Rollout.md) - Setup solar
2. [Kepler Energy Monitoring Guide](Kepler_Energy_Monitoring_Guide.md) - Monitor usage
3. [Energy Reports and Dashboards](Energy_Reports_and_Dashboards.md) - Visualize

---

## 🎯 Quick Command Reference

| Task | Command |
| ---- | ------- |
| Check cluster health | `kubectl cluster-info; kubectl get nodes` |
| Get pod status | `kubectl get pods -A` |
| View logs | `kubectl logs -f deployment/<name>` |
| Scale service | `kubectl scale deployment/<name> --replicas=3` |
| Restart service | `kubectl rollout restart deployment/<name>` |
| Forward port | `kubectl port-forward svc/<name> 8080:8000` |
| Execute in pod | `kubectl exec -it <pod> -- /bin/bash` |
| Check resources | `kubectl top nodes; kubectl top pods -A` |
| Update deployment | `kubectl set image deployment/<name> <container>=<image:tag>` |
| Check events | `kubectl get events --sort-by='.lastTimestamp'` |

---

## 📞 Common Links

- **Status Dashboard:** [K3s Health Check](CHECK_K3S_STACK.md)
- **Main Navigation:** [Documentation Hub](../../README.md)
- **Quick Reference:** [DX Guide](../dev/DX_Quick_Reference.md)
- **Architecture:** [Fluxibri Architecture](../../ARCHITECTURE.md)

---

**Last updated:** 2026-01-08
**Master index for all operations** - If something's missing, [file an issue](https://github.com/mfahsold/fluxibri_core/issues/new)!
**Quick Navigation Index for K3s cluster operations, monitoring, and incident response.**

---

## 🚀 Quick Start (First Time?)

**New to Fluxibri cluster operations?** Start here:

1. [Canonical Developer Experience (DX)](dev/DX_Quick_Reference.md) - `kubectl` access, deploy patterns
2. [Cluster Architecture Overview](../ARCHITECTURE.md) - Understand what you're managing
3. [Monitoring & Health Checks](#-health-checks--monitoring) (section below) - Know what healthy looks like

**For onboarding:** See [Environment Setup Guide](dev/Environment_Setup.md)

---

## 📋 Operations by Task

### 🏥 Health Checks & Monitoring

| Task | Reference | Time | Frequency |
|------|-----------|------|-----------|
| Check cluster health | [Cluster Health Status](#cluster-health-verification) | 2 min | Every shift |
| Monitor resource usage | [Resource Monitoring](#resource-usage) | 5 min | Hourly |
| Review energy metrics | [Kepler Energy Dashboard](#kepler-energy-monitoring) | 10 min | Daily |
| Disk space alerts | [Disk Space Management](#disk-space-management) | 5 min | Daily |
| Network diagnostics | [Network Troubleshooting](#network-troubleshooting) | 10 min | As needed |

### 🔧 Common Operations

| Task | Reference | Time | When |
|------|-----------|------|------|
| Deploy/update service | [Deployment Patterns](../DX_Quick_Reference.md#2-deploy-to-cluster-declarative) | 5-30 min | Feature release |
| Restart stuck pod | [Pod Restart Procedures](#pod-restart) | 5 min | Troubleshooting |
| Update node config | [Node Configuration](#node-configuration) | 15-30 min | Maintenance window |
| Backup cluster | [Backup Procedures](#backup-procedures) | 30 min | Weekly |
| Update K3s version | [K3s Upgrades](#k3s-upgrades) | 1-2 hours | Quarterly |

### 🚨 Incident Response

| Symptom | Reference | Time to resolve | Severity |
|---------|-----------|-----------------|----------|
| Pod stuck in Pending | [Pending Pod Diagnosis](#pending-pod-diagnosis) | 5-15 min | 🟡 Medium |
| CrashLoopBackOff | [Pod Crash Loop](#pod-crash-loop) | 10-30 min | 🔴 High |
| Cluster unresponsive | [Cluster Unresponsive](#cluster-unresponsive) | 15-45 min | 🔴 High |
| High CPU/Memory | [Resource Exhaustion](#resource-exhaustion) | 10-30 min | 🟡 Medium |
| Disk full | [Disk Space Recovery](#disk-space-recovery) | 15-45 min | 🔴 High |
| Network down | [Network Recovery](#network-recovery) | 10-30 min | 🔴 High |

---

## 🔍 Detailed Procedures

### Cluster Health Verification

**Goal:** Verify all nodes and core services are operational.

```bash
# 1. Check node status
kubectl get nodes -o wide

# Expected: 8 nodes, all Ready, ages <7 days
# OUTPUT: raspillm8850 (control-plane), 6 workers, 1 Jetson

# 2. Check pod distribution
kubectl get pods -A --no-headers | wc -l

# Expected: 70-80 pods running
# If < 50: check failed pods and events

# 3. Quick service check
kubectl get pods -l fluxibri.ai/component=mcp

# Expected: 6 MCP servers, all Running (1/1 or 2/2 Ready)
# - mcp-filesystem 2/2
# - mcp-fetch 3/3
# - mcp-git 2/2
# - mcp-router 2/2
# - mcp-sqlite 1/1
# - mcp-searxng 2/2 (search namespace) + 1/2 (default)

# 4. Critical services
kubectl get deployment -n monitoring prometheus-operator-kube-prometheus -o wide
kubectl get deployment -n monitoring prometheus-operator-grafana -o wide
kubectl get daemonset -n kepler-system kepler -o wide

# 5. Check for failed pods
kubectl get pods -A --field-selector=status.phase!=Running

# Expected: EMPTY (no failed pods)
```

**If something is wrong:** Proceed to relevant troubleshooting section below.

### Resource Usage

**Goal:** Identify resource bottlenecks before they become critical.

```bash
# 1. CPU & Memory per node
kubectl top nodes

# Expected baseline (Jan 2026):
# - CPU: 3-5% average, <30% peak
# - Memory: 25-35% average, <50% peak
# - Watch for trending upward

# 2. CPU & Memory per pod (top 10)
kubectl top pods -A --sort-by=memory | head -15

# Expected largest consumers:
# - Grafana ~900-1000Mi
# - Prometheus ~800-900Mi
# - Exo pods ~300-400Mi each

# 3. Check resource requests/limits
kubectl get pods -A -o json | jq '.items[] | select(.spec.containers[0].resources.limits != null) | .metadata.name' | wc -l

# Expected: Most pods have limits defined (>90%)

# 4. Eviction risk check
kubectl describe nodes | grep -A 5 "Allocated resources"

# Watch: If any node >80% allocated, plan scaling
```

**If resource usage is high:**
- See [Resource Exhaustion](#resource-exhaustion) for remediation
- Check for new workloads that weren't there yesterday
- Review [Performance Baseline & Capacity Planning](../3_reference/PERFORMANCE_BASELINE.md)

### Kepler Energy Monitoring

**Goal:** Track energy consumption and carbon footprint.

**Dashboard:** Grafana → Kepler Exporter Dashboard (ID: 18714)

```bash
# 1. Check Kepler is running
kubectl get pod -n kepler-system

# Expected: kepler-<nodeid> pods (one per AMD64 node)
# Jetson/ARM64: Excluded due to kernel eBPF limitations

# 2. Check metrics are being collected
kubectl logs -n kepler-system -l app=kepler | tail -20

# Expected: No errors, metrics endpoint active

# 3. Prometheus scrape status
# -> Go to Prometheus UI: http://prometheus.default.svc.cluster.local:9090
# -> Status → Targets → Search "kepler"
# -> Expected: All kepler endpoints "UP" (green)

# 4. Query energy consumption (Prometheus)
# Metric: kepler_container_joules_total (Joules per pod)
# Example: top 5 energy consumers in last hour
```

**If Kepler is down:**
- Check if metrics-server is running (dependency): `kubectl get deployment -n kube-system metrics-server`
- Check Kepler logs: `kubectl logs -n kepler-system -l app=kepler --tail=50`
- Redeploy: `kubectl rollout restart daemonset/kepler -n kepler-system`

### Disk Space Management

**Goal:** Prevent "disk full" incidents that crash nodes.

```bash
# 1. Current disk usage per node
kubectl get nodes -o json | jq '.items[] | {node: .metadata.name, allocatable: .status.allocatable.ephemeralStorage}' | grep -A 1 'node'

# Actual usage (via df on nodes):
# SSH to control-plane and check:
ssh codeai@192.168.1.12 'df -h /'

# Expected baseline (Jan 2026):
# raspillm8850:     56% (SSD migrated)
# codeaijetson:     22% (NVMe migrated)
# Others:           <30%

# 2. Container storage usage
docker exec -it k3s crictl images

# If large: cleanup old images
crictl rmi --prune

# 3. BuildKit cache size
docker builder du

# If large (>10GB): prune
docker builder prune -af

# 4. Journal size
sudo journalctl --vacuum-size=500M
```

**If disk is >80% full:**
- See [Disk Space Recovery](#disk-space-recovery) for emergency cleanup
- Run cluster cleanup script: `/home/codeai/fluxibri_core/scripts/ops/cluster-disk-cleanup.sh`

### Pod Restart

**Goal:** Safely restart a failing pod without disrupting service.

```bash
# Option 1: Rolling restart (preferred, zero downtime)
kubectl rollout restart deployment/<deployment-name>

# Option 2: Delete single pod (will auto-recreate)
kubectl delete pod <pod-name>
# Only use if pod is not part of a deployment!

# Option 3: Force restart with environment variable change
kubectl set env deployment/<name> RESTART="$(date +%s)" --record

# Example: Restart mcp-filesystem
kubectl rollout restart deployment/mcp-filesystem
kubectl rollout status deployment/mcp-filesystem  # Watch progress
```

**Tips:**
- Always use `rollout restart` for deployments (respects replicas)
- Check pod readiness probes before declaring it "fixed"
- Verify pods actually came back: `kubectl get pods -l app=<name>`

### Pending Pod Diagnosis

**Goal:** Identify why a pod is stuck in Pending state.

```bash
# 1. Get pod details
kubectl describe pod <pod-name>

# Look for "Events" section at bottom
# Common causes:
# - "FailedScheduling: 0/8 nodes are available. 4 nodes don't match..."
#   → Node selectors or taints incompatibility
# - "FailedScheduling: Insufficient memory/cpu"
#   → Cluster oversubscribed, need to scale or reduce demand
# - "FailedScheduling: PersistentVolumeClaim pending"
#   → Storage not available

# 2. Check node taints (cause of many Pending pods)
kubectl get nodes -o json | jq '.items[] | {node: .metadata.name, taints: .spec.taints}'

# If pod has no tolerations for these taints → Pending forever
# Solution: Add tolerations to pod spec

# 3. Check resource availability
kubectl describe node <nodename> | grep -A 10 "Allocated resources"

# If any resource is 100% allocated → Pending pods will wait

# 4. Check persistent volume status
kubectl get pvc -A

# If PVC "Pending" → PV not available, check storage class
kubectl get storageclass
```

**Common Fixes:**
- Add GPU tolerations: See [Node Configuration](#node-configuration)
- Scale down other pods to free resources
- Wait for resources to be released
- Check if PVC is in wrong namespace

### Pod Crash Loop

**Goal:** Fix a pod that crashes and restarts repeatedly.

```bash
# 1. Get pod restart count
kubectl get pods | grep <pod-name>

# If "Restart" column > 0 → It's crashing

# 2. Get logs (useful messages usually in last restart)
kubectl logs <pod-name> --previous --tail=50

# 3. Full pod events
kubectl describe pod <pod-name>

# Look for "ExitCode" in Events section
# Common codes:
# - ExitCode 1: Application error (check logs)
# - ExitCode 137: OOMKilled (out of memory)
# - ExitCode 124: Timeout (liveness/startup probe too aggressive)
# - ExitCode 0: Unexpected exit (check application logs)

# 4. Check liveness/readiness probes
kubectl get pod <pod-name> -o yaml | grep -A 10 "livenessProbe\|readinessProbe"

# If probes too aggressive (low initialDelaySeconds), increase timeout
```

**Fixes:**
- Update resource limits if OOMKilled
- Check application logs for actual errors
- Increase probe timeouts if false-positive crashes
- Redeploy with debugging enabled

### Cluster Unresponsive

**Goal:** Recover cluster when kubectl stops responding.

```bash
# 1. Check kubeconfig is valid
echo $KUBECONFIG
cat ~/.kube/config | head

# If kubeconfig is old (cert expired):
# Refresh it:
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# 2. Check control-plane is alive
ssh codeai@192.168.1.12 'sudo systemctl status k3s'

# If not running:
ssh codeai@192.168.1.12 'sudo systemctl restart k3s'

# 3. Check CoreDNS (handles pod-to-pod DNS)
kubectl get pod -n kube-system -l k8s-app=kube-dns

# If down:
kubectl rollout restart deployment/coredns -n kube-system

# 4. Check API server logs
ssh codeai@192.168.1.12 'sudo journalctl -u k3s -n 50 --no-pager'

# Look for errors in the last 50 lines
```

**Recovery timeline:**
- kubeconfig refresh: ~30 seconds
- k3s restart: ~1-2 minutes
- CoreDNS restart: ~30 seconds
- Control-plane restart: ~2-5 minutes

### Resource Exhaustion

**Goal:** Free up resources when cluster is nearly full.

```bash
# 1. Identify resource type that's full
kubectl describe nodes | grep -A 5 "Allocated resources"

# Usually either CPU or Memory

# 2. Find top consumers
kubectl top pods -A --sort-by=memory | head -20
# or
kubectl top pods -A --sort-by=cpu | head -20

# 3. Options to free resources:
# Option A: Scale down non-critical deployments
kubectl scale deployment <name> --replicas=1

# Option B: Delete unused pods/jobs
kubectl delete job <completed-job-name> -n <namespace>

# Option C: Increase resource limits (if running on larger nodes)
# See node upgrade procedures

# Option D: Check for resource leaks
# Run the same pod with `--limits` to catch mem leaks
```

**Prevention:**
- Set resource requests/limits on all deployments
- Use HorizontalPodAutoscaler (HPA) for dynamic scaling
- Monitor trends over time (Grafana)
- Plan capacity for 70% utilization max

### Disk Space Recovery

**Goal:** Safely free disk space without losing data.

```bash
# 1. Run automated cleanup script (safest)
bash /home/codeai/fluxibri_core/scripts/ops/cluster-disk-cleanup.sh

# This safely:
# - Prunes unused container images (crictl rmi --prune)
# - Cleans BuildKit cache (docker builder prune)
# - Vacuums journal logs (journalctl --vacuum-size)
# - Does NOT delete data

# 2. Manual cleanup (if script not available):

# A. Cleanup container images
docker image prune -af --filter "until=168h"  # Images older than 7 days

# B. Cleanup BuildKit cache
docker builder prune -af

# C. Cleanup journal
sudo journalctl --vacuum-size=500M  # Keep max 500MB

# D. Remove old backups
rm -rf /var/backups/k3s-* 2>/dev/null

# 3. Verify freed space
df -h /

# Expected: Should free 5-20GB depending on activity
```

**Emergency options (last resort):**
- Delete old Prometheus data: `kubectl delete pvc -n monitoring prometheus-operator-kube-prometheus-prom-db`
- Delete old Grafana backups: `rm -rf /var/lib/rancher/k3s/data/grafana/backup/*`
- Trigger aggressive node cleanup: `kubectl delete pod --all --all-namespaces --grace-period=0 --force`

### Network Troubleshooting

**Goal:** Diagnose and fix network connectivity issues.

```bash
# 1. Check CoreDNS (DNS resolution)
kubectl get pod -n kube-system -l k8s-app=kube-dns
kubectl logs -n kube-system -l k8s-app=kube-dns | tail -20

# 2. Test pod-to-pod connectivity
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  nslookup kubernetes.default.svc.cluster.local

# Expected: Should resolve to cluster IP

# 3. Test external connectivity
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  wget -O- http://google.com

# 4. Check node network status
kubectl get nodes -o wide

# All nodes should have STATUS="Ready" and INTERNAL-IP populated

# 5. Check ingress (if using)
kubectl get ingress -A
kubectl describe ingress <name>

# If ENDPOINTS is empty → backend pods not found
# If STATUS shows ERROR → check ingress controller logs
```

**Common fixes:**
- Restart CoreDNS: `kubectl rollout restart deployment/coredns -n kube-system`
- Check NetworkPolicies blocking traffic: `kubectl get networkpolicies -A`
- Verify pod network overlay (Flannel): `kubectl get daemonset -n kube-flannel`

---

## 🛠️ Node Configuration

### Node-Level Operations

```bash
# 1. Drain node for maintenance (evicts pods gracefully)
kubectl drain <nodename> --ignore-daemonsets --delete-emptydir-data

# 2. Cordon node (prevents new pods)
kubectl cordon <nodename>

# 3. Uncordon node (resumes accepting pods)
kubectl uncordon <nodename>

# 4. SSH to node
ssh codeai@192.168.1.12  # Control-plane
ssh codeai@192.168.1.16  # Worker
ssh codeaijetson@192.168.1.15  # Jetson

# 5. Check node logs
ssh codeai@192.168.1.12 'sudo journalctl -u k3s -n 100 --no-pager'
```

### GPU Node Taints & Tolerations

```bash
# Check which nodes have GPU taints
kubectl get nodes -o json | jq '.items[] | {node: .metadata.name, taints: .spec.taints}'

# Expected GPU nodes:
# - codeaijetson-desktop: gpu=true:NoSchedule
# - codeai-esprimo-q958: gpu=amd:NoSchedule
# - codeai-thinkpad-t14s-gen-6: gpu=qualcomm:NoSchedule

# Non-GPU services must have tolerations:
spec:
  template:
    spec:
      tolerations:
      - key: "gpu"
        operator: "Exists"
        effect: "NoSchedule"
```

---

## 💾 Backup Procedures

**Goal:** Maintain recoverable snapshots of cluster state.

```bash
# 1. Backup etcd (K3s state database)
ssh codeai@192.168.1.12 'sudo /var/lib/rancher/k3s/data/current/bin/etcdctl snapshot save /tmp/etcd-backup-$(date +%Y%m%d).db'

# 2. Backup cluster manifests
kubectl get all -A -o yaml > k3s-manifests-$(date +%Y%m%d).yaml

# 3. Backup Prometheus data (optional, expensive)
# Usually handled by retention policy (30 days)

# 4. Backup Grafana dashboards
kubectl get configmap -n monitoring grafana-dashboards -o yaml > grafana-dashboards-$(date +%Y%m%d).yaml
```

**Retention:**
- etcd backups: Keep 4 weeks (weekly)
- Manifests: Keep 2 weeks (daily)
- Prometheus: Automatic (30-day retention)

---

## 🔄 K3s Upgrades

**Goal:** Safely upgrade K3s version with zero downtime.

```bash
# 1. Check current version
kubectl version --short

# 2. Plan upgrade window (should take 5-15 minutes)

# 3. Upgrade control-plane (on control-plane node)
ssh codeai@192.168.1.12
curl -sfL https://get.k3s.io | sh -

# 4. Verify control-plane is healthy
sudo systemctl status k3s
kubectl get nodes

# 5. Upgrade workers (can do one at a time)
ssh codeai@192.168.1.16
sudo systemctl restart k3s-agent

# 6. Verify all nodes Ready
kubectl get nodes

# Expected: All nodes return STATUS="Ready"
```

**Timing:**
- Control-plane: ~5 minutes downtime (pods pause, resume after)
- Workers: ~30-60 seconds per node
- Total: ~30 minutes for 8-node cluster

---

## 📚 Related Documentation

| Topic | Document |
|-------|----------|
| Quick reference commands | [DX Quick Reference](../dev/DX_Quick_Reference.md) |
| Architecture overview | [AGENTS.md](../../AGENTS.md) |
| Monitoring setup | [Prometheus & Grafana](ops/Metrics_Monitoring_Quick_Start.md) |
| Energy monitoring | [Kepler Energy Guide](../4_explanation/Energy_Efficiency_Design.md) |
| Build & deploy | [Build Guide](../3_reference/Multi_Arch_Build_Complete_Reference.md) |
| Troubleshooting | [Troubleshooting Guide](ops/Service_Troubleshooting_Quick_Start.md) |
| Cluster state | [CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) |

---

## 🆘 Emergency Contacts

**For 24/7 support:**
- Project Lead: Marko Fahsold (@mfahsold)
- GitHub Issues: https://github.com/mfahsold/fluxibri_core/issues
- Cluster Control Plane: 192.168.1.12 (raspillm8850)

---

**Last Updated:** 2026-01-09
**Cluster Version:** K3s v1.34.3+k3s1
**Nodes:** 8 (1 control-plane, 7 workers)
**Status:** ✅ Production Ready
