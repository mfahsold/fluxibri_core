# Monitoring Stack Deployment Report
**Date:** November 19, 2025
**Status:** SUCCESS

## 1. Deployment Summary
The `kube-prometheus-stack` has been successfully deployed to the `monitoring` namespace on the K3s cluster.

### Components
- **Prometheus:** Active (2/2 containers ready)
- **Grafana:** Active (3/3 containers ready)
- **AlertManager:** Disabled (per configuration)
- **Node Exporters:** Deployed to all nodes
- **Kube State Metrics:** Active

## 2. Fixes Applied

### A. Master Node Configuration
- **Issue:** `helm` commands failed due to stale `~/.kube/config` pointing to old IP (`.13`).
- **Fix:** Updated kubeconfig from `/etc/rancher/k3s/k3s.yaml` to point to `192.168.1.11`.

### B. Grafana Datasource Conflict
- **Issue:** Grafana failed to start with `Datasource provisioning error: ... Only one datasource per organization can be marked as default`.
- **Fix:** Modified `/tmp/prometheus-stack-values.yaml` to set `isDefault: false` for the custom datasource, allowing the chart's default to take precedence.

### C. Jetson Node Stability
- **Issue:** `svclb-traefik` pods crashing on Jetson node (`codeaijetson-desktop`) due to `iptables` incompatibility (`nf_tables` vs `legacy`).
- **Fix:**
  1. Set host alternatives to legacy: `update-alternatives --set iptables /usr/sbin/iptables-legacy`
  2. Unloaded kernel module: `modprobe -r nf_tables`
  3. Persisted fix: Created `/etc/modprobe.d/blacklist-nftables.conf`

## 3. Access Information
To access Grafana:

1. **Port Forward:**
   ```bash
   kubectl --namespace monitoring port-forward svc/monitoring-grafana 3000:80
   ```
2. **URL:** http://localhost:3000
3. **Credentials:**
   - User: `admin`
   - Password: (See `prometheus-stack-values.yaml` or retrieve from secret)

## 4. Next Steps
- Verify metrics collection from all nodes.
- Configure AlertManager if needed.
- Set up Ingress for Grafana (currently ClusterIP).
