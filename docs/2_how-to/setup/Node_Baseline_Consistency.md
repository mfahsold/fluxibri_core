---
title: "Node Baseline & Consistency Framework"
summary: "DRY/KISS approach to maintaining uniform user accounts, tools, and configurations across all 7 cluster nodes"
updated: 2026-01-05
---

# Node Baseline & Cluster Consistency

## Philosophy: DRY + KISS

**Problem:** 7 heterogeneous nodes (ARM/AMD/GPU/x86) with different:
- User accounts (cpu-worker, jetson-user, root)
- Installed packages (missing tools, version drift)
- Configuration (inconsistent K3s settings, different versions)
- Baseline software (some have docker, some don't)

**Solution:** Establish **single source of truth** for cluster baseline.

## 1. Standard User Account Policy

### Standard Accounts (All Nodes)

| Account | UID | Purpose | Shell | Sudo |
|---------|-----|---------|-------|------|
| `cpu-worker` | 1000 | Primary admin/developer | `/bin/bash` | Yes (NOPASSWD) |
| `fluxibri-svc` | 2000 | Service account (future) | `/usr/sbin/nologin` | Limited |
| `root` | 0 | System admin | `/bin/bash` | N/A |

### Exceptions (Document Clearly)

| Node | IP | Account | Reason |
|------|----|---------|----|
| Jetson (GPU) | <JETSON_NODE_IP> | `jetson-user` | Ubuntu ARM image default |

**Decision:** Create `cpu-worker` on Jetson, migrate primary work to `cpu-worker`.

### SSH Key Management

```bash
# Generate cluster-wide SSH key pair (once)
ssh-keygen -t ed25519 -f ~/.ssh/fluxibri-cluster \
  -C "fluxibri-cluster@$(date +%Y-%m-%d)" -N ""

# Distribute public key to all nodes
for node in <CONTROL_PLANE_IP> <JETSON_NODE_IP> <NFS_SERVER_IP> <WORKER_NODE_IPS>; do
  ssh-copy-id -i ~/.ssh/fluxibri-cluster.pub <user>@$node
done

# Or via script (create next)
```

## 2. Baseline Software Package List

### Core Packages (All Nodes)

```yaml
System Utilities:
  - curl wget git
  - htop iotop nethogs
  - vim nano jq
  - tmux screen
  - openssh-server openssh-client
  - sudo
  - ca-certificates

Kubernetes/Container:
  - kubectl (via K3s)
  - docker.io (for local builds)
  - containerd (via K3s)

Cluster Monitoring:
  - prometheus-client (instrumentation)
  - node-exporter (hardware metrics)

GPU-Specific (Selective Nodes):
  - nvidia-cuda-toolkit (GPU nodes only)
  - rocm (AMD nodes only)
```

### Installation Pattern (DRY)

**Never:** Individual per-node commands
```bash
# ❌ WRONG
ssh <CONTROL_PLANE_IP> sudo apt install -y curl
ssh <JETSON_NODE_IP> sudo apt install -y curl
ssh <NFS_SERVER_IP> sudo apt install -y curl
```

**Instead:** Configuration-driven approach
```yaml
# deploy/k3s/node-baseline/packages.yaml
packages:
  all:  # Install on all nodes
    - curl wget git htop jq
  gpu:  # Install only on GPU nodes (selector)
    - nvidia-cuda-toolkit
  arm:  # Install only on ARM nodes
    - libraspberrypi-bin
```

## 3. Baseline Configuration Management

### DRY Configuration Files

**Single Source of Truth:** `deploy/k3s/node-baseline/config-baseline.yaml`

```yaml
# Cluster-wide baseline configuration
cluster:
  domain: fluxibri.lan
  registry: registry.fluxibri.lan:5000

node:
  timezone: Europe/Berlin
  ntp_servers:
    - 0.debian.pool.ntp.org
    - 1.debian.pool.ntp.org

users:
  primary:
    name: cpu-worker
    uid: 1000
    home: /home/<user>
    groups: [sudo, docker, k3s]
    sudoers_rule: "%sudo ALL=(ALL) NOPASSWD:ALL"

directories:
  cluster_config: /etc/rancher/k3s
  logs: /var/log/cluster
  data: /data/cluster

software:
  versions:
    k3s: v1.34.3+k3s1
    docker: latest
    kubectl: latest (from k3s)
```

### Configuration Validation

Script to verify all nodes match baseline:

```bash
deploy/k3s/node-baseline/validate-node-baseline.sh

# Output:
# ✅ Node <CONTROL_PLANE_IP>:  cpu-worker user exists, docker installed, K3s v1.34.3
# ⚠️  Node <JETSON_NODE_IP>:  jetson-user account (expected), timezone differs
# ❌ Node <NFS_SERVER_IP>:   jq missing, docker version old
```

## 4. Node Onboarding Automation (Bootstrap)

The canonical onboarding workflow now lives in:

- `docs/2_how-to/setup/Multi_Node_Setup.md`
- `scripts/ops/onboard-k3s-worker.sh`

Use that script-first path to avoid duplicated onboarding logic and stale placeholder values in multiple documents.

Minimal workflow:

```bash
# Script-first onboarding
bash scripts/ops/onboard-k3s-worker.sh --node <name-or-ip>

# Optional Make shortcut
make -C deploy/k3s onboard-node NODE=<name-or-ip>
```

## 5. Consistency Audit & Monitoring

### Daily Consistency Check

**File:** `scripts/audit-cluster-consistency.sh`

```bash
#!/bin/bash
# Audit cluster consistency against baseline

declare -A RESULTS

check_user_account() {
  local node=$1
  if id cpu-worker &>/dev/null; then
    RESULTS[$node]="✅ cpu-worker"
  else
    RESULTS[$node]="❌ cpu-worker missing"
  fi
}

check_docker() {
  local node=$1
  if command -v docker &>/dev/null; then
    local version=$(docker --version | cut -d' ' -f3)
    RESULTS[$node]="${RESULTS[$node]} | ✅ docker $version"
  else
    RESULTS[$node]="${RESULTS[$node]} | ❌ docker missing"
  fi
}

for node in <CONTROL_PLANE_IP> <JETSON_NODE_IP> <NFS_SERVER_IP> <WORKER_NODE_IPS>; do
  ssh <user>@$node "$(declare -f check_user_account check_docker); check_user_account $node; check_docker $node" 2>/dev/null
done

# Output results
for node in "${!RESULTS[@]}"; do
  echo "$node: ${RESULTS[$node]}"
done
```

### Automatic Correction (GitOps-style)

**Future Phase:** Use Kubernetes operators to ensure node baseline:

```yaml
# Deploy node-baseline operator
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: node-baseline-enforcer
  namespace: kube-system
spec:
  template:
    spec:
      containers:
      - name: enforcer
        image: registry.fluxibri.lan:5000/node-baseline-enforcer:latest
        env:
        - name: BASELINE_CONFIG
          valueFrom:
            configMapKeyRef:
              name: node-baseline-config
              key: baseline.yaml
```

## 6. Integration with IaC

### Kustomize Structure

```
deploy/k3s/
├── core/
├── apps/
├── node-baseline/          ← NEW
│   ├── kustomization.yaml
│   ├── packages.yaml       (ConfigMap: packages to install)
│   ├── config-baseline.yaml (ConfigMap: cluster config)
│   └── bootstrap-daemonset.yaml (Optional: automatic baseline on new nodes)
└── Makefile
```

### Make Targets (Cluster Initialization)

```makefile
# deploy/k3s/Makefile

init-baseline:          # Initialize baseline on all nodes
	@for node in $(NODES); do \
		echo "Bootstrapping $$node..."; \
		bash scripts/bootstrap-node.sh $$node cpu-worker; \
	done

validate-baseline:      # Audit consistency
	bash scripts/audit-cluster-consistency.sh

add-node:              # Add new node to cluster
	@echo "Usage: make add-node NODE_IP=<SUBNET>.X"
	bash scripts/bootstrap-node.sh $(NODE_IP) cpu-worker

status:                # Show cluster status + baseline compliance
	kubectl get nodes -o wide
	bash scripts/audit-cluster-consistency.sh | grep -E "(❌|⚠️)"
```

## 7. Package Management Strategy

### Per-Node Requirements

**Baseline:** All nodes get core packages

**Role-specific:**
- **GPU nodes** (Jetson, AMD): CUDA/ROCm toolkits, GPU monitoring
- **Build nodes** (any with docker): buildx, multiarch support
- **Storage nodes** (future): NFS, Ceph client
- **Monitoring nodes** (future): Prometheus, Grafana agents

### Automated Installation

**File:** `scripts/install-packages-by-role.sh`

```bash
#!/bin/bash
# Install packages based on node role

detect_gpu() {
  if [ -d /sys/class/kfd ]; then
    echo "amd"
  elif command -v nvidia-smi &>/dev/null; then
    echo "nvidia"
  else
    echo "none"
  fi
}

GPU_TYPE=$(detect_gpu)

case $GPU_TYPE in
  nvidia)
    echo "Installing NVIDIA CUDA..."
    apt-get install -y nvidia-cuda-toolkit nvidia-utils
    ;;
  amd)
    echo "Installing AMD ROCm..."
    apt-get install -y rocm-hip-dev rocm-utils
    ;;
  *)
    echo "No GPU detected, skipping GPU packages"
    ;;
esac
```

## 8. Best Practices (Implemented)

✅ **Single Source of Truth**
- One baseline config file
- All nodes derived from it
- No manual per-node customization

✅ **DRY Principle**
- Configuration as code
- Automated deployment (no manual SSH)
- Idempotent scripts (safe to re-run)

✅ **Consistency Validation**
- Audit script runs daily
- Reports drift from baseline
- Can automatically correct

✅ **User Account Uniformity**
- Standard accounts on all nodes
- Exception documented (Jetson)
- SSH key management centralized

✅ **Scalability**
- Bootstrap script handles new nodes
- Package management role-based
- Grows to 10, 50, 100 nodes seamlessly

## 9. CHANGELOG Entries

### Phase 1: Node Baseline Foundation (TODAY)

```
## [Unreleased]

### Added
- Node Baseline Framework: Consistent user accounts, packages across all 7 nodes
- Bootstrap automation: setup-node.sh for new node onboarding
- Consistency audit: audit-cluster-consistency.sh for drift detection
- Node baseline configuration: deploy/k3s/node-baseline/
- Documentation: Node Baseline & Consistency Framework

### Changed
- K3s node initialization: Now driven by baseline config (DRY)
- User account management: cpu-worker standard on all nodes (except Jetson: jetson-user)

### Improved
- Developer experience: Uniform environment across cluster
- Cluster maintainability: Baseline config as source of truth
```

## Quick Start

### For Existing 7-Node Cluster

```bash
# 1. Validate current state
make -C deploy/k3s validate-baseline

# 2. Apply baseline to any non-compliant nodes
make -C deploy/k3s init-baseline

# 3. Daily audit (add to cron)
0 6 * * * /path/to/audit-cluster-consistency.sh > /var/log/cluster-audit.log
```

### For New Node Addition

```bash
# Single command
make -C deploy/k3s add-node NODE_IP=<IP>

# Or manual
bash scripts/bootstrap-node.sh <IP> cpu-worker
```

---

## Next: Open Source MCP Integration

With consistent node baseline, we can now:
1. ✅ Registry with proper TLS
2. ✅ Uniform node environment
3. ➡️ Deploy official Anthropic MCP servers
4. ➡️ Unified MCP gateway

See: MCP Server Deployment (refer to AGENTS.md for current MCP setup)
