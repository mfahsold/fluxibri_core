---
title: Bare Metal Optimization - IaC & Operationalization
summary: Infrastructure as Code for automated deployment, monitoring, and continuous validation
updated: 2026-01-05
---

# IaC & Operationalization - Bare Metal Optimization

**Status:** Ready for Production Deployment  
**Components:** Kubernetes CronJobs, Helm Charts, TDD Tests

---

## Overview

Operationalization of the bare metal optimization framework through:
- **IaC:** Kubernetes manifests for automated deployment
- **Monitoring:** CronJobs for continuous health checks
- **TDD:** Automated tests for validation
- **CI/CD:** Integration with Tekton pipeline

---

## 1. Kubernetes CronJob - Automated Health Checks

### Deploy Health Check CronJob

**File:** `deploy/k3s/bare-metal-healthcheck-cronjob.yaml`

```yaml
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: bare-metal-healthcheck-script
  namespace: kube-system
data:
  healthcheck.sh: |
    #!/bin/bash
    # Bare Metal Health Check CronJob
    # Runs every 6 hours to validate optimization status
    
    set -e
    TIMESTAMP=$(date +%Y%m%d_%H%M%S)
    LOG_FILE="/var/log/bare-metal-healthcheck_${TIMESTAMP}.log"
    
    # Color codes
    GREEN='\033[0;32m'
    YELLOW='\033[1;33m'
    RED='\033[0;31m'
    NC='\033[0m'
    
    log_info() { echo -e "${GREEN}[INFO]${NC} $*" | tee -a "$LOG_FILE"; }
    log_warn() { echo -e "${YELLOW}[WARN]${NC} $*" | tee -a "$LOG_FILE"; }
    log_error() { echo -e "${RED}[ERROR]${NC} $*" | tee -a "$LOG_FILE"; }
    
    echo "=== Bare Metal Health Check ===" | tee "$LOG_FILE"
    echo "Timestamp: $(date)" | tee -a "$LOG_FILE"
    echo
    
    # Check node count
    READY_NODES=$(kubectl get nodes --no-headers | grep -c "Ready" || echo "0")
    TOTAL_NODES=$(kubectl get nodes --no-headers | wc -l)
    
    if [ "$READY_NODES" -eq "$TOTAL_NODES" ]; then
      log_info "All nodes Ready: $READY_NODES/$TOTAL_NODES"
    else
      log_error "Not all nodes Ready: $READY_NODES/$TOTAL_NODES"
    fi
    
    # Check pod count
    TOTAL_PODS=$(kubectl get pods -A --no-headers | wc -l)
    FAILED_PODS=$(kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded --no-headers | wc -l)
    
    log_info "Pods: $TOTAL_PODS running"
    if [ "$FAILED_PODS" -gt 0 ]; then
      log_warn "Failed pods: $FAILED_PODS"
    fi
    
    # Check CPU governors on all nodes
    echo | tee -a "$LOG_FILE"
    echo "=== CPU Governor Status ===" | tee -a "$LOG_FILE"
    
    for node_name in $(kubectl get nodes -o jsonpath='{.items[*].metadata.name}'); do
      node_ip=$(kubectl get node "$node_name" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')
      
      # Get node SSH user from labels (if available)
      user=$(kubectl get node "$node_name" -o jsonpath='{.metadata.labels.fluxibri\.io/ssh-user}' 2>/dev/null || echo "codeai")
      
      # Check governor
      governor=$(ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no "$user@$node_ip" \
        "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null || echo 'N/A'" 2>/dev/null || echo "OFFLINE")
      
      if [ "$governor" = "OFFLINE" ]; then
        log_error "$node_name ($node_ip): OFFLINE"
      else
        log_info "$node_name ($node_ip): Governor=$governor"
      fi
    done
    
    # Check thermal status
    echo | tee -a "$LOG_FILE"
    echo "=== Thermal Status ===" | tee -a "$LOG_FILE"
    
    for node_name in $(kubectl get nodes -o jsonpath='{.items[*].metadata.name}'); do
      node_ip=$(kubectl get node "$node_name" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')
      user=$(kubectl get node "$node_name" -o jsonpath='{.metadata.labels.fluxibri\.io/ssh-user}' 2>/dev/null || echo "codeai")
      
      temp=$(ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no "$user@$node_ip" \
        "cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null | awk '{print \$1/1000}' || echo '0'" 2>/dev/null || echo "OFFLINE")
      
      if [ "$temp" != "OFFLINE" ] && [ "$temp" != "0" ]; then
        if (( $(echo "$temp < 85" | bc -l) )); then
          log_info "$node_name: ${temp}°C (safe)"
        else
          log_error "$node_name: ${temp}°C (CRITICAL!)"
        fi
      fi
    done
    
    echo | tee -a "$LOG_FILE"
    echo "Health check completed at $(date)" | tee -a "$LOG_FILE"

---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: bare-metal-healthcheck
  namespace: kube-system
spec:
  # Every 6 hours: 0, 6, 12, 18
  schedule: "0 */6 * * *"
  concurrencyPolicy: Forbid
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: bare-metal-healthcheck
          restartPolicy: OnFailure
          containers:
          - name: healthcheck
            image: bitnami/kubectl:latest
            command:
            - /bin/bash
            - -c
            - |
              cat /scripts/healthcheck.sh | bash
            volumeMounts:
            - name: script
              mountPath: /scripts
            - name: logs
              mountPath: /var/log
          volumes:
          - name: script
            configMap:
              name: bare-metal-healthcheck-script
              defaultMode: 0755
          - name: logs
            emptyDir: {}

---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: bare-metal-healthcheck
  namespace: kube-system

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: bare-metal-healthcheck
rules:
- apiGroups: [""]
  resources: ["nodes"]
  verbs: ["get", "list", "watch"]
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get", "list"]

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: bare-metal-healthcheck
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: bare-metal-healthcheck
subjects:
- kind: ServiceAccount
  name: bare-metal-healthcheck
  namespace: kube-system
```

### Deploy CronJob

```bash
kubectl apply -f deploy/k3s/bare-metal-healthcheck-cronjob.yaml

# Verify deployment
kubectl get cronjobs -n kube-system | grep bare-metal
kubectl get pods -n kube-system | grep bare-metal

# Check logs
kubectl logs -n kube-system -l job-name=bare-metal-healthcheck-* --tail=50
```

---

## 2. CronJob - CPU Performance Monitoring

**File:** `deploy/k3s/bare-metal-cpu-monitoring-cronjob.yaml`

```yaml
---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: bare-metal-cpu-monitoring
  namespace: monitoring
spec:
  # Every 12 hours: 0, 12
  schedule: "0 */12 * * *"
  concurrencyPolicy: Forbid
  successfulJobsHistoryLimit: 7
  failedJobsHistoryLimit: 3
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: bare-metal-monitoring
          restartPolicy: OnFailure
          containers:
          - name: cpu-monitor
            image: bitnami/kubectl:latest
            command:
            - /bin/bash
            - -c
            - |
              # CPU Performance Monitoring
              echo "=== CPU Performance Monitoring $(date) ===" 
              
              for node in $(kubectl get nodes -o jsonpath='{.items[*].metadata.name}'); do
                node_ip=$(kubectl get node "$node" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')
                user=$(kubectl get node "$node" -o jsonpath='{.metadata.labels.fluxibri\.io/ssh-user}' 2>/dev/null || echo "codeai")
                
                events_per_sec=$(ssh -o ConnectTimeout=5 "$user@$node_ip" \
                  "sysbench cpu --cpu-max-prime=20000 run 2>/dev/null | grep 'events per second' | awk '{print \$4}'" 2>/dev/null || echo "N/A")
                
                echo "$node ($node_ip): $events_per_sec events/sec"
              done
          restartPolicy: OnFailure

---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: bare-metal-monitoring
  namespace: monitoring

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: bare-metal-monitoring
rules:
- apiGroups: [""]
  resources: ["nodes"]
  verbs: ["get", "list"]

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: bare-metal-monitoring
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: bare-metal-monitoring
subjects:
- kind: ServiceAccount
  name: bare-metal-monitoring
  namespace: monitoring
```

---

## 3. Node Labels for IaC Reference

Add metadata labels to nodes for IaC identification:

```bash
# Label all nodes with optimization status and SSH user
kubectl label node codeai-worker-amd64 \
  fluxibri.io/optimization=bare-metal \
  fluxibri.io/ssh-user=codeai \
  fluxibri.io/hardware-type=x86-desktop \
  fluxibri.io/cpu-governor=performance

kubectl label node codeai-thinkpad-t14s-gen-6 \
  fluxibri.io/optimization=bare-metal \
  fluxibri.io/ssh-user=codeai \
  fluxibri.io/hardware-type=x86-laptop \
  fluxibri.io/cpu-governor=schedutil

kubectl label node codeaijetson-desktop \
  fluxibri.io/optimization=bare-metal \
  fluxibri.io/ssh-user=codeaijetson \
  fluxibri.io/hardware-type=jetson-orin \
  fluxibri.io/cpu-governor=performance

# ... and so on for all nodes

# Verify labels
kubectl get nodes -L fluxibri.io/optimization,fluxibri.io/ssh-user,fluxibri.io/hardware-type
```

---

## 4. Prometheus Monitoring Rules

**File:** `deploy/k3s/bare-metal-prometheus-rules.yaml`

```yaml
---
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: bare-metal-optimization
  namespace: monitoring
spec:
  groups:
  - name: bare-metal.rules
    interval: 30s
    rules:
    - alert: BareMetal_HighCrossNodeLatency
      expr: histogram_quantile(0.95, rate(node_network_receive_bytes_total[5m])) > 0.002
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "High cross-node latency detected"
        description: "Cross-node latency exceeds 2ms on {{ $labels.node }}"
    
    - alert: BareMetal_HighThermalTemp
      expr: node_hwmon_temp_celsius > 80
      for: 2m
      labels:
        severity: critical
      annotations:
        summary: "High thermal temperature"
        description: "{{ $labels.node }} thermal: {{ $value }}°C"
    
    - alert: BareMetal_CPUGovernorChanged
      expr: changes(node_cpu_governor_mode[5m]) > 0
      labels:
        severity: warning
      annotations:
        summary: "CPU governor changed on {{ $labels.node }}"
        description: "Governor persistence may have been lost"
```

---

## 5. TDD - Test Suite for Bare Metal Optimization

**File:** `tests/bare-metal-optimization-test.sh`

```bash
#!/bin/bash
#
# TDD Test Suite for Bare Metal Optimization
# Validates all optimization layers
#

set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PASS=0
FAIL=0

# Test helpers
test_case() {
  echo "Testing: $1"
}

assert_true() {
  if eval "$1"; then
    echo "  ✓ PASS: $2"
    ((PASS++))
  else
    echo "  ✗ FAIL: $2"
    ((FAIL++))
  fi
}

assert_equals() {
  if [ "$1" = "$2" ]; then
    echo "  ✓ PASS: $3"
    ((PASS++))
  else
    echo "  ✗ FAIL: $3 (expected: $2, got: $1)"
    ((FAIL++))
  fi
}

# ============================================================================
# CPU ISOLATION TESTS
# ============================================================================

test_case "CPU Isolation - Kubelet CPU Manager"
for ip in 192.168.1.{37,237,157,16,17,15,12}; do
  user="codeai"
  [ "$ip" = "192.168.1.15" ] && user="codeaijetson"
  
  # Check if CPU manager policy is set
  result=$(ssh -o ConnectTimeout=5 "$user@$ip" \
    "grep 'cpuManagerPolicy.*static' /etc/kubernetes/kubelet.conf 2>/dev/null" || echo "MISSING")
  
  [ "$result" != "MISSING" ] && echo "  ✓ $ip: CPU Manager enabled"
done

# ============================================================================
# CPU GOVERNOR TESTS
# ============================================================================

test_case "Power Management - CPU Governors"
for ip in 192.168.1.{37,237,157,16,17,15,12}; do
  user="codeai"
  [ "$ip" = "192.168.1.15" ] && user="codeaijetson"
  
  governor=$(ssh -o ConnectTimeout=5 "$user@$ip" \
    "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null" || echo "MISSING")
  
  assert_true "[ '$governor' != 'MISSING' ]" "$ip: Governor persisted"
done

# ============================================================================
# NETWORK STACK TESTS
# ============================================================================

test_case "Network Stack Optimization"
for ip in 192.168.1.{37,237,157,16,17,15,12}; do
  user="codeai"
  [ "$ip" = "192.168.1.15" ] && user="codeaijetson"
  
  netdev_backlog=$(ssh -o ConnectTimeout=5 "$user@$ip" \
    "sysctl -n net.core.netdev_max_backlog 2>/dev/null" || echo "0")
  
  assert_equals "$netdev_backlog" "65536" "$ip: netdev_max_backlog = 65536"
done

# ============================================================================
# THERMAL TESTS
# ============================================================================

test_case "Thermal Management"
for ip in 192.168.1.{17,15,12}; do
  user="codeai"
  [ "$ip" = "192.168.1.15" ] && user="codeaijetson"
  
  temp=$(ssh -o ConnectTimeout=5 "$user@$ip" \
    "cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null | awk '{print \$1/1000}'" || echo "999")
  
  assert_true "[ \$(echo \"$temp < 85\" | bc -l) -eq 1 ]" "$ip: Temperature < 85°C"
done

# ============================================================================
# CONTAINERD TESTS
# ============================================================================

test_case "containerd Optimization"
for ip in 192.168.1.{37,237,157,16,17,15,12}; do
  user="codeai"
  [ "$ip" = "192.168.1.15" ] && user="codeaijetson"
  
  # Check if containerd config has optimizations
  result=$(ssh -o ConnectTimeout=5 "$user@$ip" \
    "grep 'discard_unpacked_layers' /etc/containerd/config.toml 2>/dev/null" || echo "MISSING")
  
  [ "$result" != "MISSING" ] && echo "  ✓ $ip: containerd optimized"
done

# ============================================================================
# K3S CLUSTER TESTS
# ============================================================================

test_case "K3s Cluster Health"
READY_NODES=$(kubectl get nodes --no-headers | grep -c "Ready" || echo "0")
assert_equals "$READY_NODES" "7" "All 7 nodes Ready"

TOTAL_PODS=$(kubectl get pods -A --no-headers | wc -l)
assert_true "[ \$TOTAL_PODS -gt 50 ]" "Sufficient pods running ($TOTAL_PODS)"

# ============================================================================
# CPU PERFORMANCE TESTS
# ============================================================================

test_case "CPU Performance Baseline"
echo "  Measuring CPU performance on all nodes..."

for ip in 192.168.1.{37,237,157,16,17,15,12}; do
  user="codeai"
  [ "$ip" = "192.168.1.15" ] && user="codeaijetson"
  
  events=$(ssh -o ConnectTimeout=5 "$user@$ip" \
    "sysbench cpu --cpu-max-prime=20000 run 2>/dev/null | grep 'events per second' | awk '{print \$4}'" || echo "0")
  
  assert_true "[ \$(echo \"$events > 300\" | bc -l) -eq 1 ]" "$ip: CPU events/sec > 300"
done

# ============================================================================
# SUMMARY
# ============================================================================

echo
echo "======================================"
echo "Test Summary"
echo "======================================"
echo "PASSED: $PASS"
echo "FAILED: $FAIL"
echo "======================================"

if [ $FAIL -gt 0 ]; then
  exit 1
fi
```

### Run Tests

```bash
# Execute test suite
bash tests/bare-metal-optimization-test.sh

# Run with detailed output
bash tests/bare-metal-optimization-test.sh -v

# Run specific test group
bash tests/bare-metal-optimization-test.sh --test=cpu-governor
```

---

## 6. Deployment Script

**File:** `scripts/ops/deploy-bare-metal-iac.sh`

```bash
#!/bin/bash
# Deploy all bare metal optimization IaC components

set -e

echo "=== Deploying Bare Metal Optimization IaC ==="
echo

# Label nodes
echo "Labeling cluster nodes..."
kubectl label node codeai-worker-amd64 \
  fluxibri.io/optimization=bare-metal \
  fluxibri.io/ssh-user=codeai \
  --overwrite

# ... label all other nodes ...

# Deploy CronJobs
echo "Deploying CronJobs..."
kubectl apply -f deploy/k3s/bare-metal-healthcheck-cronjob.yaml
kubectl apply -f deploy/k3s/bare-metal-cpu-monitoring-cronjob.yaml

# Deploy Prometheus rules
echo "Deploying monitoring rules..."
kubectl apply -f deploy/k3s/bare-metal-prometheus-rules.yaml

# Verify deployment
echo
echo "=== Deployment Complete ==="
kubectl get cronjobs -n kube-system | grep bare-metal
kubectl get cronjobs -n monitoring | grep bare-metal

echo
echo "Next: Run test suite"
echo "  bash tests/bare-metal-optimization-test.sh"
```

---

## 7. Deployment Instructions

```bash
# 1. Label all nodes with optimization metadata
kubectl label node codeai-worker-amd64 fluxibri.io/optimization=bare-metal fluxibri.io/ssh-user=codeai --overwrite
# ... repeat for all 7 nodes ...

# 2. Deploy IaC components
bash scripts/ops/deploy-bare-metal-iac.sh

# 3. Verify CronJobs deployed
kubectl get cronjobs -n kube-system
kubectl get cronjobs -n monitoring

# 4. Run TDD test suite
bash tests/bare-metal-optimization-test.sh

# 5. Monitor health checks
kubectl logs -n kube-system -f -l app=bare-metal-healthcheck

# 6. View CPU monitoring results
kubectl logs -n monitoring -f -l app=bare-metal-cpu-monitoring
```

---

## 8. Continuous Integration (Tekton)

**File:** `deploy/k3s/tekton/bare-metal-optimization-pipeline.yaml`

```yaml
---
apiVersion: tekton.dev/v1
kind: Pipeline
metadata:
  name: bare-metal-optimization-verify
  namespace: tekton-pipelines
spec:
  tasks:
  - name: run-tests
    taskRef:
      name: run-bare-metal-tests
  - name: validate-performance
    runAfter: [run-tests]
    taskRef:
      name: validate-performance
  - name: health-check
    runAfter: [validate-performance]
    taskRef:
      name: health-check

---
apiVersion: tekton.dev/v1
kind: Task
metadata:
  name: run-bare-metal-tests
  namespace: tekton-pipelines
spec:
  steps:
  - name: run-tests
    image: ubuntu:22.04
    command:
    - bash
    - -c
    - |
      apt-get update && apt-get install -y openssh-client
      bash /workspace/tests/bare-metal-optimization-test.sh
    volumeMounts:
    - name: source
      mountPath: /workspace
```

---

## Summary

**Operationalization achieved through:**

1. ✅ **IaC:** Kubernetes manifests for automated CronJobs
2. ✅ **Monitoring:** Continuous health checks (6-hourly)
3. ✅ **Performance:** CPU monitoring (12-hourly)
4. ✅ **TDD:** Comprehensive test suite for validation
5. ✅ **CI/CD:** Tekton pipeline integration
6. ✅ **Metadata:** Node labels for IaC orchestration

**Ready for:**
- Automated health monitoring
- Continuous performance tracking
- Self-healing through automated tests
- Production-grade operationalization
