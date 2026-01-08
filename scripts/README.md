---
title: "Cluster Operations Scripts"
summary: "Bootstrap, audit, and maintenance tools for Fluxibri cluster"
updated: 2026-01-05
---

# Cluster Operations Scripts

This directory contains essential automation scripts for Fluxibri cluster operations.

## 📋 Available Scripts

### 1. `bootstrap-node.sh` - Node Baseline Setup

Establishes consistent baseline configuration across all K3s nodes.

**Features:**
- User account setup (codeai, UID 1000)
- SSH key synchronization
- Essential package installation
- K3s registry configuration validation
- Security hardening (firewall, service disable)
- Comprehensive validation

**Usage:**
```bash
# Local setup (run on the node itself)
sudo bash scripts/bootstrap-node.sh

# Remote setup (from workstation)
bash scripts/bootstrap-node.sh --node-ip 192.168.1.37 --node-name worker-amd64

# With custom config
CLUSTER_NAME=myc cluster \
CONTROL_PLANE=192.168.1.10 \
REGISTRY_URL=registry.mycompany.lan:5000 \
sudo bash scripts/bootstrap-node.sh
```

**What it does:**
1. ✅ Creates standard user account (codeai)
2. ✅ Configures SSH access and keys
3. ✅ Installs baseline packages (curl, git, htop, jq, etc.)
4. ✅ Validates K3s registry TLS configuration
5. ✅ Applies basic security hardening
6. ✅ Runs validation checks

**When to use:**
- Setting up a new node before joining K3s cluster
- Restoring node to baseline after issues
- Standardizing heterogeneous nodes

---

### 2. `audit-cluster-consistency.sh` - Cluster Health Audit

Comprehensive audit of all nodes for baseline compliance.

**Features:**
- Node availability checks (SSH connectivity)
- User account consistency validation
- K3s status and version checks
- Registry TLS configuration verification
- Essential package presence validation
- Network connectivity tests
- Disk space monitoring

**Usage:**
```bash
# Read-only audit (check mode)
bash scripts/audit-cluster-consistency.sh

# With automatic remediation
sudo bash scripts/audit-cluster-consistency.sh --fix
```

**Output:**
```
╔════════════════════════════════════════════════════════════════╗
║  Fluxibri Cluster Audit v1.0.0                                 ║
╚════════════════════════════════════════════════════════════════╝

[INFO] Phase 1: Checking node availability...
[✓] 192.168.1.12: SSH accessible
[✓] 192.168.1.15: SSH accessible
[✓] 192.168.1.16: SSH accessible
...

Audit Summary:
Total Checks:   147
Passed:         145 (98%)
Failed:         2
Warnings:       3

✅ Cluster audit PASSED
```

**What it checks:**
1. Node SSH accessibility
2. User accounts (codeai, UID 1000)
3. K3s service status (k3s / k3s-agent)
4. K3s version consistency
5. Registry TLS certificates
6. Essential packages (curl, git, docker)
7. Network connectivity (control plane, registry)
8. Disk space usage

**When to use:**
- Daily scheduled audits (automated)
- After node bootstrapping
- Before major cluster operations
- Troubleshooting inconsistencies
- Compliance verification

---

### 3. Daily Automated Audits

**Setup:**
```bash
# Install cron job (runs daily at 2 AM)
sudo crontab -e

# Add this line:
0 2 * * * /home/codeai/fluxibri_core/scripts/audit-cluster-consistency.sh >> /var/log/fluxibri-audit.log 2>&1

# Or use the provided cron file:
sudo cp infra/cron/daily-cluster-audit.cron /etc/cron.d/fluxibri-audit
```

**View audit logs:**
```bash
# Today's audit
tail -100 /var/log/fluxibri-audit.log

# Filter for errors
grep '\[✗\]' /var/log/fluxibri-audit.log

# Summary only
grep 'Audit Summary' -A 10 /var/log/fluxibri-audit.log | tail -20
```

---

## 🔧 Integration with CI/CD

### GitHub Actions Example

```yaml
name: Cluster Audit

on:
  schedule:
    - cron: '0 6 * * *'  # Daily at 6 AM
  workflow_dispatch:

jobs:
  audit:
    runs-on: self-hosted
    steps:
      - uses: actions/checkout@v4
      - name: Run cluster audit
        run: bash scripts/audit-cluster-consistency.sh
      - name: Upload audit report
        if: failure()
        uses: actions/upload-artifact@v3
        with:
          name: audit-report
          path: /var/log/fluxibri-audit.log
```

---

## 📊 Monitoring & Alerting

### Prometheus Integration

The audit script can be instrumented to expose metrics:

```bash
# Add to audit script (future enhancement)
# Expose metrics in Prometheus format
cat <<EOF > /var/lib/node_exporter/textfile_collector/fluxibri_audit.prom
# HELP fluxibri_audit_checks_total Total number of audit checks
# TYPE fluxibri_audit_checks_total gauge
fluxibri_audit_checks_total $TOTAL_CHECKS

# HELP fluxibri_audit_checks_passed Number of passed checks
# TYPE fluxibri_audit_checks_passed gauge
fluxibri_audit_checks_passed $PASSED_CHECKS

# HELP fluxibri_audit_checks_failed Number of failed checks
# TYPE fluxibri_audit_checks_failed gauge
fluxibri_audit_checks_failed $FAILED_CHECKS
EOF
```

### Grafana Dashboard

Import dashboard ID `fluxibri-cluster-audit` (to be created) for visualization.

---

## Scripts Index (Curated)

This section provides a categorized index of shell scripts to aid cleanup and discovery. Counts reflect current repository state.

## Categories (counts)

- Ops (75): operations, audits, backups, power scripts
- Setup (21): environment, GPU, toolchain installers
- Deploy (9): service/app deployment helpers
- Fix (4): targeted fixes (power, bluetooth, stack)
- System (7): low-level node utilities (swap, NFS, net)
- Utils (40): helpers (dashboards, timing, datasets, GPU probes)
- Validate (2): environment and prerequisites checks
- Monitor (6): Grafana/Prometheus workflows, benchmark monitors
- Cluster (9): cluster-level actions (join/apply/configure)
- K3s (10): K3s install/config, secrets, model prefetch

## Highlights

- Power management:
  - scripts/ops/cluster-power-down.sh – drain workers, optional scale-down
  - scripts/ops/cluster-power-up.sh – wait Ready, uncordon, optional scale-up
- Build & registry:
  - scripts/setup/setup_buildx_builder.sh – buildx builder setup
  - scripts/setup-distributed-buildkit.sh – distributed buildkit initialization
  - scripts/generate_registry_certs.sh – registry TLS cert management
- Monitoring:
  - scripts/monitor/import_grafana_dashboards.sh – import dashboards
  - scripts/utils/prometheus_deploy_alerts.sh – alerts provisioning

## Cleanup Plan (proposed)

- Phase 1 – Index & Status (this file):
  - Tag scripts at top with `# STATUS: PROD|LEGACY|EXPERIMENTAL` (non-invasive)
  - Create `scripts/STATUS_GUIDE.md` with tagging criteria
- Phase 2 – Consolidate & Archive:
  - Merge duplicate helpers; move superseded to `scripts/archive/`
  - Keep only one canonical path per operation (DRY)
- Phase 3 – CI & Docs Integration:
  - Reference canonical scripts from docs and Makefile targets
  - Add minimal smoke tests for critical scripts (ops, k3s)

## Next Actions

- Inventory complete; ready to add status headers and `STATUS_GUIDE.md`.
- Suggest starting with `ops/`, `setup/`, and `utils/` (largest impact areas).


---

## 🛠️ Troubleshooting

### Common Issues

**Issue: SSH connection refused**
```bash
# Check SSH service on node
ssh codeai@192.168.1.37 'systemctl status sshd'

# Verify SSH keys
ssh-copy-id codeai@192.168.1.37
```

**Issue: User codeai not found**
```bash
# Bootstrap the node
sudo bash scripts/bootstrap-node.sh --node-ip 192.168.1.37
```

**Issue: Registry TLS failures**
```bash
# Re-deploy registry TLS config
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh

# Verify from node
ssh codeai@192.168.1.37 'curl -k https://registry.fluxibri.lan:5000/v2/'
```

**Issue: Disk space warnings**
```bash
# Clean up on specific node
ssh codeai@192.168.1.37 'sudo k3s crictl rmi --prune'
ssh codeai@192.168.1.37 'sudo docker system prune -a --volumes -f'
```

---

## 📚 Related Documentation

- **Node Baseline Guide**: `docs/2_how-to/setup/Node_Baseline_Consistency.md`
- **Bootstrap Process**: `docs/2_how-to/deploy/Add_New_Node_to_Cluster.md`
- **Audit Reports**: `docs/3_reference/Audit_Reports/`
- **Main Operations Guide**: `docs/2_how-to/operate/Daily_Operations.md`

---

## 🔄 Version History

### v1.0.0 (2026-01-05)
- Initial release
- Bootstrap script with user, packages, K3s validation
- Comprehensive audit script (7 phases, 140+ checks)
- Cron job for daily automated audits

---

## 🤝 Contributing

To add new checks to the audit script:

1. Edit `scripts/audit-cluster-consistency.sh`
2. Add check in appropriate phase
3. Use `check()` for critical checks (fail on error)
4. Use `check_warn()` for informational checks
5. Update `TOTAL_CHECKS` counter
6. Test on all 7 nodes
7. Document in this README

Example:
```bash
# Add to Phase 5: Essential Packages
check "$node" "Python3 installed" "python3 --version && echo OK" "OK"
```

---

**Last Updated**: 2026-01-05  
**Maintainer**: Fluxibri Operations Team  
**Status**: Production Ready  
**Tested On**: 7 nodes (ARM64, AMD64, various Ubuntu/Debian versions)
