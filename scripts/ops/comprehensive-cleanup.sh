#!/bin/bash
#
# Comprehensive Kubernetes & Filesystem Cleanup
# Finds and removes orphaned resources, old pods, unused volumes, etc.
#

set -euo pipefail

# Logging functions
log_info() { echo "[INFO] $*"; }
log_action() { echo "[ACTION] $*"; }
log_success() { echo "[✓] $*"; }
log_warn() { echo "[⚠] $*"; }
log_error() { echo "[✗] $*"; }

DRY_RUN=${DRY_RUN:-false}

echo "╔══════════════════════════════════════════════════════════╗"
echo "║  Comprehensive Cluster Cleanup"
echo "║  Finding orphaned resources and old artifacts"
echo "╚══════════════════════════════════════════════════════════╝"
echo

if [ "$DRY_RUN" = "true" ]; then
  log_warn "DRY RUN MODE - No changes will be made"
  echo
fi

# ============================================================================
# PHASE 1: Pod Cleanup
# ============================================================================

echo "[PHASE 1] Pod Cleanup"
echo "────────────────────────────────────────────────────────────"

# Find and delete failed pods
log_action "Finding failed pods..."
kubectl get pods -A --field-selector status.phase=Failed -o json | \
  jq -r '.items[] | "\(.metadata.namespace)/\(.metadata.name)"' | while read pod; do
  log_info "Failed: $pod"
  if [ "$DRY_RUN" = "false" ]; then
    kubectl delete pod -n $(echo $pod | cut -d/ -f1) $(echo $pod | cut -d/ -f2) 2>/dev/null || true
  fi
done

# Find pods in Unknown state
log_action "Finding pods in Unknown state..."
kubectl get pods -A -o json | \
  jq -r '.items[] | select(.status.phase=="Unknown") | "\(.metadata.namespace)/\(.metadata.name)"' | while read pod; do
  log_warn "Unknown: $pod"
  if [ "$DRY_RUN" = "false" ]; then
    kubectl delete pod -n $(echo $pod | cut -d/ -f1) $(echo $pod | cut -d/ -f2) --force --grace-period=0 2>/dev/null || true
  fi
done

# Find evicted pods
log_action "Finding evicted pods..."
kubectl get pods -A -o json | \
  jq -r '.items[] | select(.status.reason=="Evicted") | "\(.metadata.namespace)/\(.metadata.name)"' | while read pod; do
  log_info "Evicted: $pod"
  if [ "$DRY_RUN" = "false" ]; then
    kubectl delete pod -n $(echo $pod | cut -d/ -f1) $(echo $pod | cut -d/ -f2) 2>/dev/null || true
  fi
done

# Find old completed pods (>7 days)
log_action "Finding old completed pods (>7 days)..."
kubectl get pods -A -o json | \
  jq -r '.items[] | select(.status.phase=="Succeeded") | 
    select(.status.startTime != null) | 
    select(now - (.status.startTime | fromdateiso8601) > 604800) | 
    "\(.metadata.namespace)/\(.metadata.name)"' | while read pod; do
  log_info "Old completed: $pod"
  if [ "$DRY_RUN" = "false" ]; then
    kubectl delete pod -n $(echo $pod | cut -d/ -f1) $(echo $pod | cut -d/ -f2) 2>/dev/null || true
  fi
done

echo

# ============================================================================
# PHASE 2: Job & CronJob Cleanup
# ============================================================================

echo "[PHASE 2] Job & CronJob Cleanup"
echo "────────────────────────────────────────────────────────────"

# Find completed jobs
log_action "Finding completed jobs..."
kubectl get jobs -A -o json | \
  jq -r '.items[] | select(.status.succeeded==1) | "\(.metadata.namespace)/\(.metadata.name)"' | while read job; do
  log_info "Completed job: $job"
  if [ "$DRY_RUN" = "false" ]; then
    kubectl delete job -n $(echo $job | cut -d/ -f1) $(echo $job | cut -d/ -f2) 2>/dev/null || true
  fi
done

# Find failed jobs (older than 1 day)
log_action "Finding failed jobs (>1 day)..."
kubectl get jobs -A -o json | \
  jq -r '.items[] | select(.status.failed != null) | 
    select(.status.startTime != null) | 
    select(now - (.status.startTime | fromdateiso8601) > 86400) | 
    "\(.metadata.namespace)/\(.metadata.name)"' | while read job; do
  log_warn "Failed job: $job"
  if [ "$DRY_RUN" = "false" ]; then
    kubectl delete job -n $(echo $job | cut -d/ -f1) $(echo $job | cut -d/ -f2) 2>/dev/null || true
  fi
done

echo

# ============================================================================
# PHASE 3: Orphaned PVC Detection
# ============================================================================

echo "[PHASE 3] Orphaned PVC Detection"
echo "────────────────────────────────────────────────────────────"

log_action "Finding PVCs not mounted by any pod..."
kubectl get pvc -A -o json | jq -r '.items[] | "\(.metadata.namespace)/\(.metadata.name)"' | while read pvc; do
  ns=$(echo $pvc | cut -d/ -f1)
  name=$(echo $pvc | cut -d/ -f2)
  
  # Check if any pod uses this PVC
  used=$(kubectl get pods -n $ns -o json 2>/dev/null | \
    jq -r --arg pvc "$name" '.items[].spec.volumes[]?.persistentVolumeClaim.claimName | select(. == $pvc)' | wc -l)
  
  if [ "$used" -eq 0 ]; then
    size=$(kubectl get pvc -n $ns $name -o jsonpath='{.spec.resources.requests.storage}' 2>/dev/null)
    log_warn "Orphaned PVC: $pvc (${size})"
    
    # Don't auto-delete PVCs - too risky
    if [ "$DRY_RUN" = "false" ]; then
      log_info "  → Skipping (manual review required)"
    fi
  fi
done

echo

# ============================================================================
# PHASE 4: Unused ConfigMaps & Secrets
# ============================================================================

echo "[PHASE 4] Unused ConfigMaps & Secrets"
echo "────────────────────────────────────────────────────────────"

log_action "Finding unused ConfigMaps..."
kubectl get cm -A -o json | \
  jq -r '.items[] | select(.metadata.name != "kube-root-ca.crt") | "\(.metadata.namespace)/\(.metadata.name)"' | \
  while read cm; do
    ns=$(echo $cm | cut -d/ -f1)
    name=$(echo $cm | cut -d/ -f2)
    
    # Check if used by pods
    used=$(kubectl get pods -n $ns -o json 2>/dev/null | \
      jq -r --arg cm "$name" '
        .items[] | 
        select(
          (.spec.volumes[]?.configMap.name == $cm) or
          (.spec.containers[].env[]?.valueFrom.configMapKeyRef.name == $cm) or
          (.spec.containers[].envFrom[]?.configMapRef.name == $cm)
        ) | .metadata.name' | wc -l)
    
    if [ "$used" -eq 0 ]; then
      # Check age
      age=$(kubectl get cm -n $ns $name -o jsonpath='{.metadata.creationTimestamp}' 2>/dev/null)
      log_info "Unused ConfigMap: $cm (created: $age)"
    fi
  done

echo

# ============================================================================
# PHASE 5: Container Runtime Cleanup (per node)
# ============================================================================

echo "[PHASE 5] Container Runtime Cleanup"
echo "────────────────────────────────────────────────────────────"

# Get all nodes
nodes=$(kubectl get nodes -o jsonpath='{.items[*].status.addresses[?(@.type=="InternalIP")].address}')

for node in $nodes; do
  log_action "Checking node $node..."
  
  # Find node username
  node_name=$(kubectl get nodes -o json | jq -r --arg ip "$node" '.items[] | select(.status.addresses[].address==$ip) | .metadata.name')
  user="codeai"
  if [[ "$node_name" == *"jetson"* ]]; then
    user="codeaijetson"
  fi
  
  # Count unused images
  unused=$(ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no "$user@$node" \
    "sudo crictl images -q 2>/dev/null | wc -l" 2>/dev/null || echo "0")
  log_info "  → $node: $unused container images"
  
  # Count unused volumes
  volumes=$(ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no "$user@$node" \
    "sudo find /var/lib/kubelet/pods -maxdepth 1 -type d 2>/dev/null | wc -l" 2>/dev/null || echo "0")
  log_info "  → $node: $volumes pod directories"
  
  if [ "$DRY_RUN" = "false" ]; then
    # Prune unused images
    log_action "  → Pruning images on $node..."
    ssh -o ConnectTimeout=5 "$user@$node" \
      "sudo crictl rmi --prune 2>/dev/null || true" 2>/dev/null || true
  fi
done

echo

# ============================================================================
# PHASE 6: Orphaned Pod Directories
# ============================================================================

echo "[PHASE 6] Orphaned Pod Directories"
echo "────────────────────────────────────────────────────────────"

log_action "Finding orphaned pod directories on nodes..."

# Get current pod UIDs
current_pods=$(kubectl get pods -A -o jsonpath='{.items[*].metadata.uid}' | tr ' ' '\n' | sort -u)

for node in $nodes; do
  node_name=$(kubectl get nodes -o json | jq -r --arg ip "$node" '.items[] | select(.status.addresses[].address==$ip) | .metadata.name')
  user="codeai"
  if [[ "$node_name" == *"jetson"* ]]; then
    user="codeaijetson"
  fi
  
  log_action "Checking $node..."
  
  # Get pod directories on node
  pod_dirs=$(ssh -o ConnectTimeout=5 "$user@$node" \
    "sudo find /var/lib/kubelet/pods -maxdepth 1 -type d -name '[0-9a-f]*-*' 2>/dev/null | xargs -I {} basename {}" 2>/dev/null || true)
  
  orphaned=0
  while IFS= read -r uid; do
    if ! echo "$current_pods" | grep -q "$uid"; then
      orphaned=$((orphaned + 1))
      log_info "  Orphaned: /var/lib/kubelet/pods/$uid"
      
      if [ "$DRY_RUN" = "false" ]; then
        ssh -o ConnectTimeout=5 "$user@$node" \
          "sudo rm -rf /var/lib/kubelet/pods/$uid 2>/dev/null" 2>/dev/null || true
      fi
    fi
  done <<< "$pod_dirs"
  
  if [ $orphaned -gt 0 ]; then
    log_warn "  → Found $orphaned orphaned directories on $node"
  else
    log_success "  → No orphaned directories on $node"
  fi
done

echo

# ============================================================================
# PHASE 7: Dangling Volumes
# ============================================================================

echo "[PHASE 7] Dangling Volume Mounts"
echo "────────────────────────────────────────────────────────────"

for node in $nodes; do
  node_name=$(kubectl get nodes -o json | jq -r --arg ip "$node" '.items[] | select(.status.addresses[].address==$ip) | .metadata.name')
  user="codeai"
  if [[ "$node_name" == *"jetson"* ]]; then
    user="codeaijetson"
  fi
  
  log_action "Checking dangling mounts on $node..."
  
  # Find volume mounts not attached to running containers
  dangling=$(ssh -o ConnectTimeout=5 "$user@$node" \
    "sudo find /var/lib/kubelet/pods/*/volumes -type d -empty 2>/dev/null | wc -l" 2>/dev/null || echo "0")
  
  if [ "$dangling" -gt 0 ]; then
    log_warn "  → Found $dangling empty volume directories"
    
    if [ "$DRY_RUN" = "false" ]; then
      ssh -o ConnectTimeout=5 "$user@$node" \
        "sudo find /var/lib/kubelet/pods/*/volumes -type d -empty -delete 2>/dev/null" 2>/dev/null || true
    fi
  fi
done

echo

# ============================================================================
# SUMMARY
# ============================================================================

echo "╔══════════════════════════════════════════════════════════╗"
echo "║  Cleanup Summary"
echo "╚══════════════════════════════════════════════════════════╝"
echo

# Current cluster state
log_info "Current cluster state:"
echo "  Pods:"
kubectl get pods -A --no-headers | awk '{print "    " $3}' | sort | uniq -c
echo "  PVCs:"
kubectl get pvc -A --no-headers | wc -l | xargs echo "    Total:"
echo "  Jobs:"
kubectl get jobs -A --no-headers | wc -l | xargs echo "    Total:"

echo
log_success "Cleanup scan complete!"

if [ "$DRY_RUN" = "true" ]; then
  echo
  log_info "To execute cleanup, run:"
  log_info "  DRY_RUN=false bash $0"
fi
