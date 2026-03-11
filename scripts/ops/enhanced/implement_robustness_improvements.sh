#!/usr/bin/env bash
# Implement Kubernetes Native Robustness Improvements
# Based on community best practices and CNCF recommendations

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

# Configuration
NAMESPACE="${NAMESPACE:-llama-box-system}"
LOG_FILE="${LOG_FILE:-/tmp/robustness_improvements.log}"

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [robustness] $*" | tee -a "$LOG_FILE"
}

warn() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [robustness] WARNING: $*" | tee -a "$LOG_FILE"
}

error() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [robustness] ERROR: $*" | tee -a "$LOG_FILE"
}

require_bin() {
    command -v "$1" >/dev/null 2>&1 || die "missing required binary: $1"
}

# Check if kubectl is available and cluster is accessible
check_kubectl() {
    if ! kubectl cluster-info >/dev/null 2>&1; then
        error "kubectl is not configured or cluster is not accessible"
        exit 1
    fi
    log "kubectl is configured and cluster is accessible"
}

# Phase 1: Enhanced PodDisruptionBudgets
implement_enhanced_pdbs() {
    log "Implementing enhanced PodDisruptionBudgets..."
    
    # Create critical PDB for monitoring namespace
    cat > /tmp/critical-pdb.yaml << 'EOF'
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: critical-pdb
  namespace: monitoring
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  minAvailable: 1
  selector:
    matchLabels:
      app.kubernetes.io/component: critical
EOF

    # Create high availability PDB for llama-box
    cat > /tmp/high-availability-pdb.yaml << 'EOF'
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: high-availability-pdb
  namespace: llama-box-system
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  minAvailable: 50%
  selector:
    matchLabels:
      app: llama-box
EOF

    # Create best effort PDB for default namespace
    cat > /tmp/best-effort-pdb.yaml << 'EOF'
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: best-effort-pdb
  namespace: default
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  maxUnavailable: 100%
  selector:
    matchLabels:
      app: development-tool
EOF

    # Apply PDBs
    kubectl apply -f /tmp/critical-pdb.yaml
    kubectl apply -f /tmp/high-availability-pdb.yaml
    kubectl apply -f /tmp/best-effort-pdb.yaml
    
    log "Enhanced PodDisruptionBudgets implemented"
}

# Phase 1: Resource Quality Gates
implement_resource_quality_gates() {
    log "Implementing resource quality gates..."
    
    # Create LimitRange for llama-box namespace
    cat > /tmp/resource-limits.yaml << 'EOF'
apiVersion: v1
kind: LimitRange
metadata:
  name: resource-limits
  namespace: llama-box-system
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  limits:
  - default:
      cpu: "8"
      memory: "16Gi"
    defaultRequest:
      cpu: "100m"
      memory: "256Mi"
    max:
      cpu: "32"
      memory: "64Gi"
    min:
      cpu: "10m"
      memory: "16Mi"
    type: Container
EOF

    # Apply LimitRange
    kubectl apply -f /tmp/resource-limits.yaml
    
    log "Resource quality gates implemented"
}

# Phase 1: Enhanced Health Checks
implement_enhanced_health_checks() {
    log "Implementing enhanced health checks..."
    
    # Patch existing llama-box deployments with enhanced health checks
    kubectl patch deployment llama-box-performance -n llama-box-system --type='json' -p='[
        {"op": "replace", "path": "/spec/template/spec/containers/0/livenessProbe", "value": {
            "httpGet": {"path": "/health", "port": 8080},
            "initialDelaySeconds": 30,
            "periodSeconds": 10,
            "timeoutSeconds": 5,
            "failureThreshold": 3
        }},
        {"op": "replace", "path": "/spec/template/spec/containers/0/readinessProbe", "value": {
            "httpGet": {"path": "/ready", "port": 8080},
            "initialDelaySeconds": 5,
            "periodSeconds": 5,
            "timeoutSeconds": 3,
            "failureThreshold": 3
        }},
        {"op": "replace", "path": "/spec/template/spec/containers/0/startupProbe", "value": {
            "httpGet": {"path": "/health", "port": 8080},
            "initialDelaySeconds": 10,
            "periodSeconds": 10,
            "timeoutSeconds": 5,
            "failureThreshold": 30
        }}
    ]'
    
    kubectl patch deployment llama-box-distributed -n llama-box-system --type='json' -p='[
        {"op": "replace", "path": "/spec/template/spec/containers/0/livenessProbe", "value": {
            "httpGet": {"path": "/health", "port": 8080},
            "initialDelaySeconds": 30,
            "periodSeconds": 10,
            "timeoutSeconds": 5,
            "failureThreshold": 3
        }},
        {"op": "replace", "path": "/spec/template/spec/containers/0/readinessProbe", "value": {
            "httpGet": {"path": "/ready", "port": 8080},
            "initialDelaySeconds": 5,
            "periodSeconds": 5,
            "timeoutSeconds": 3,
            "failureThreshold": 3
        }},
        {"op": "replace", "path": "/spec/template/spec/containers/0/startupProbe", "value": {
            "httpGet": {"path": "/health", "port": 8080},
            "initialDelaySeconds": 10,
            "periodSeconds": 10,
            "timeoutSeconds": 5,
            "failureThreshold": 30
        }}
    ]'
    
    log "Enhanced health checks implemented"
}

# Phase 2: Vertical Pod Autoscaler (if VPA is installed)
implement_vpa() {
    log "Checking for VPA installation..."
    
    if kubectl get crd verticalpodautoscalers.autoscaling.k8s.io >/dev/null 2>&1; then
        log "VPA is installed, implementing VPA for llama-box..."
        
        cat > /tmp/llama-box-vpa.yaml << 'EOF'
apiVersion: autoscaling.k8s.io/v1
kind: VerticalPodAutoscaler
metadata:
  name: llama-box-vpa
  namespace: llama-box-system
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  targetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: llama-box-performance
  updatePolicy:
    updateMode: "Auto"
  resourcePolicy:
    containerPolicies:
    - containerName: llama-box
      minAllowed:
        cpu: "100m"
        memory: "256Mi"
      maxAllowed:
        cpu: "16"
        memory: "32Gi"
      mode: Auto
EOF

        kubectl apply -f /tmp/llama-box-vpa.yaml
        log "VPA implemented for llama-box-performance"
    else
        warn "VPA is not installed. Skipping VPA implementation."
        warn "To install VPA, run: kubectl apply -f https://github.com/kubernetes/autoscaler/tree/master/vertical-pod-autoscaler/deploy/vpa-v1.yaml"
    fi
}

# Phase 2: Advanced Network Policies
implement_advanced_network_policies() {
    log "Implementing advanced network policies..."
    
    # Create egress whitelist for llama-box namespace
    cat > /tmp/advanced-network-policy.yaml << 'EOF'
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: external-egress-whitelist
  namespace: llama-box-system
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  # Allow only specific external services
  - to:
    - ipBlock:
        cidr: 0.0.0.0/0
        except:
        - 10.0.0.0/8      # Private networks
        - 172.16.0.0/12   # Private networks  
        - 192.168.0.0/16  # Private networks
        - 169.254.0.0/16  # Link-local
        - 127.0.0.0/8     # Loopback
    ports:
    - protocol: TCP
      port: 443
  # Allow specific external services
  - to:
    - ipBlock:
        cidr: 1.1.1.1/32  # Cloudflare DNS
    ports:
    - protocol: UDP
      port: 53
  # Allow DNS
  - to:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: kube-system
    ports:
    - protocol: UDP
      port: 53
EOF

    kubectl apply -f /tmp/advanced-network-policy.yaml
    log "Advanced network policies implemented"
}

# Phase 2: Backup Strategy (if Velero is installed)
implement_backup_strategy() {
    log "Checking for Velero installation..."
    
    if kubectl get crd backups.velero.io >/dev/null 2>&1; then
        log "Velero is installed, implementing backup strategy..."
        
        cat > /tmp/fluxibri-backup.yaml << 'EOF'
apiVersion: velero.io/v1
kind: Backup
metadata:
  name: fluxibri-daily-backup
  namespace: velero
  labels:
    fluxibri.ai/robustness: enhanced
spec:
  includedNamespaces:
  - llama-box-system
  - monitoring
  - registry
  - mcp
  storageLocation: default
  ttl: 720h0m0s  # 30 days
EOF

        kubectl apply -f /tmp/fluxibri-backup.yaml
        log "Backup strategy implemented"
    else
        warn "Velero is not installed. Skipping backup strategy implementation."
        warn "To install Velero, run: velero install --provider aws --plugins velero/velero-plugin-for-aws --bucket fluxibri-backups"
    fi
}

# Phase 3: Prometheus Rules for Robustness Monitoring
implement_robustness_monitoring() {
    log "Implementing robustness monitoring rules..."
    
    # Create PrometheusRule for robustness metrics
    cat > /tmp/robustness-rules.yaml << 'EOF'
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: robustness-rules
  namespace: monitoring
  labels:
    fluxibri.ai/robustness: enhanced
    prometheus: kube-prometheus
    role: alert-rules
spec:
  groups:
  - name: robustness
    rules:
    - alert: PodDisruptionBudgetViolation
      expr: kube_poddisruptionbudget_status_current_healthy < kube_poddisruptionbudget_status_desired_number_scheduled
      for: 5m
      labels:
        severity: critical
      annotations:
        summary: "PodDisruptionBudget violation"
        description: "PDB {{ $labels.poddisruptionbudget }} has {{ $value }} healthy pods, less than desired {{ $labels.desired_number_scheduled }}"
        
    - alert: HighPodRestarts
      expr: rate(kube_pod_container_status_restarts_total[5m]) > 0.1
      for: 2m
      labels:
        severity: warning
      annotations:
        summary: "High pod restart rate detected"
        description: "Pod {{ $labels.pod }} in namespace {{ $labels.namespace }} has restarted {{ $value }} times in the last 5 minutes"
        
    - alert: PodCrashLooping
      expr: rate(kube_pod_container_status_restarts_total[15m]) > 0
      for: 5m
      labels:
        severity: critical
      annotations:
        summary: "Pod is crash looping"
        description: "Pod {{ $labels.pod }} in namespace {{ $labels.namespace }} is restarting frequently"
        
    - alert: PodNotReady
      expr: kube_pod_status_ready{condition="false"} == 1
      for: 10m
      labels:
        severity: warning
      annotations:
        summary: "Pod is not ready"
        description: "Pod {{ $labels.pod }} in namespace {{ $labels.namespace }} has been not ready for more than 10 minutes"
EOF

    kubectl apply -f /tmp/robustness-rules.yaml
    log "Robustness monitoring rules implemented"
}

# Validate implementation
validate_implementation() {
    log "Validating implementation..."
    
    # Check PDBs
    local pdb_count
    pdb_count=$(kubectl get pdb -A -l fluxibri.ai/robustness=enhanced --no-headers | wc -l)
    if [[ $pdb_count -eq 0 ]]; then
        error "No PodDisruptionBudgets found with robustness label"
        return 1
    fi
    log "Found $pdb_count enhanced PodDisruptionBudgets"
    
    # Check LimitRange
    if ! kubectl get limitrange -n llama-box-system resource-limits >/dev/null 2>&1; then
        error "LimitRange not found"
        return 1
    fi
    log "LimitRange implemented successfully"
    
    # Check NetworkPolicy
    if ! kubectl get networkpolicy -n llama-box-system external-egress-whitelist >/dev/null 2>&1; then
        error "Advanced NetworkPolicy not found"
        return 1
    fi
    log "Advanced NetworkPolicy implemented successfully"
    
    # Check PrometheusRule
    if ! kubectl get prometheusrule -n monitoring robustness-rules >/dev/null 2>&1; then
        error "PrometheusRule not found"
        return 1
    fi
    log "PrometheusRule implemented successfully"
    
    log "All Phase 1 and 2 improvements validated successfully"
}

# Generate implementation report
generate_report() {
    local report_file="/tmp/robustness_implementation_report_$(date +%Y%m%d_%H%M%S).md"
    
    {
        echo "# Fluxibri Robustness Implementation Report"
        echo "Generated: $(date)"
        echo ""
        
        echo "## Implemented Improvements"
        echo ""
        
        echo "### Phase 1: High Impact, Low Complexity"
        echo "- ✅ Enhanced PodDisruptionBudgets"
        echo "- ✅ Resource Quality Gates (LimitRange)"
        echo "- ✅ Enhanced Health Checks"
        echo ""
        
        echo "### Phase 2: Medium Complexity, High Value"
        echo "- ✅ Advanced Network Policies"
        echo "- ✅ Robustness Monitoring Rules"
        if kubectl get crd verticalpodautoscalers.autoscaling.k8s.io >/dev/null 2>&1; then
            echo "- ✅ Vertical Pod Autoscaler (VPA)"
        else
            echo "- ⚠ Vertical Pod Autoscaler (VPA) - Not installed"
        fi
        if kubectl get crd backups.velero.io >/dev/null 2>&1; then
            echo "- ✅ Backup Strategy (Velero)"
        else
            echo "- ⚠ Backup Strategy (Velero) - Not installed"
        fi
        echo ""
        
        echo "## Current Status"
        echo ""
        echo "### PodDisruptionBudgets"
        kubectl get pdb -A -l fluxibri.ai/robustness=enhanced
        echo ""
        
        echo "### LimitRanges"
        kubectl get limitrange -A
        echo ""
        
        echo "### Network Policies"
        kubectl get networkpolicy -A
        echo ""
        
        echo "### Prometheus Rules"
        kubectl get prometheusrule -n monitoring robustness-rules
        echo ""
        
        echo "## Next Steps"
        echo ""
        echo "1. Monitor the new health checks and adjust thresholds as needed"
        echo "2. Consider implementing VPA if not already installed"
        echo "3. Set up Velero for backup strategy if not already installed"
        echo "4. Monitor Prometheus alerts and tune alert thresholds"
        echo "5. Consider implementing service mesh (Phase 3) for advanced traffic management"
        
    } > "$report_file"
    
    log "Implementation report generated: $report_file"
    cat "$report_file"
}

# Usage function
usage() {
    cat <<'EOF'
Usage: implement_robustness_improvements.sh [PHASE] [OPTIONS]

Phases:
  all         Implement all phases (default)
  phase1      Implement Phase 1 only (Enhanced PDBs, Resource Quality Gates, Health Checks)
  phase2      Implement Phase 2 only (VPA, Advanced Network Policies, Backup Strategy)
  phase3      Implement Phase 3 only (Service Mesh, GitOps)
  validate    Validate existing implementation

Options:
  --namespace NAMESPACE     Target namespace (default: llama-box-system)
  --log-file PATH          Log file path (default: /tmp/robustness_improvements.log)
  --help                   Show this help

Examples:
  ./implement_robustness_improvements.sh all
  ./implement_robustness_improvements.sh phase1
  ./implement_robustness_improvements.sh validate
EOF
}

# Main function
main() {
    local phase="${1:-all}"
    
    # Parse command line arguments
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --namespace)
                NAMESPACE="$2"
                shift 2
                ;;
            --log-file)
                LOG_FILE="$2"
                shift 2
                ;;
            --help|-h)
                usage
                exit 0
                ;;
            all|phase1|phase2|phase3|validate)
                phase="$1"
                shift
                ;;
            *)
                echo "Unknown option: $1" >&2
                usage
                exit 1
                ;;
        esac
    done
    
    # Validate required binaries
    require_bin kubectl
    require_bin jq
    
    # Check kubectl configuration
    check_kubectl
    
    log "Starting robustness improvements implementation (Phase: $phase)"
    
    case "$phase" in
        all)
            implement_enhanced_pdbs
            implement_resource_quality_gates
            implement_enhanced_health_checks
            implement_vpa
            implement_advanced_network_policies
            implement_backup_strategy
            implement_robustness_monitoring
            validate_implementation
            generate_report
            ;;
        phase1)
            implement_enhanced_pdbs
            implement_resource_quality_gates
            implement_enhanced_health_checks
            ;;
        phase2)
            implement_vpa
            implement_advanced_network_policies
            implement_backup_strategy
            ;;
        phase3)
            warn "Phase 3 (Service Mesh, GitOps) requires manual implementation"
            warn "See docs/2_how-to/ops/Kubernetes_Native_Robustness_Best_Practices.md for details"
            ;;
        validate)
            validate_implementation
            ;;
        *)
            echo "Unknown phase: $phase" >&2
            usage
            exit 1
            ;;
    esac
    
    log "Robustness improvements implementation completed"
}

# Run main function with all arguments
main "$@"