# Current System Status

**Date:** November 22, 2025
**Status:** Operational

## 1. Monitoring Stack
The monitoring stack (Prometheus, Grafana, AlertManager) is fully deployed and operational.

### Access URLs (Verified Network-Wide)
The following URLs are verified to work on your network (DNS is configured):

*   **Grafana:** [https://grafana.fluxibri.lan](https://grafana.fluxibri.lan)
    *   **User:** `admin`
    *   **Password:** `538d4bddc3e1f80a16ef227cd3ff1d0c`
*   **Prometheus:** [https://prometheus.fluxibri.lan](https://prometheus.fluxibri.lan)
*   **KubeAI API:** [https://kubeai.fluxibri.lan](https://kubeai.fluxibri.lan)

> **Note:** `alertmanager.fluxibri.lan` is currently not resolving. If needed, add it to your router's DNS settings pointing to `192.168.1.16`.

### Zero-Config Fallback (Magic DNS)
If you are on a guest network or device without the router's DNS settings, use these:
*   **Grafana:** [https://grafana.192.168.1.16.nip.io](https://grafana.192.168.1.16.nip.io)
*   **Prometheus:** [https://prometheus.192.168.1.16.nip.io](https://prometheus.192.168.1.16.nip.io)

## 2. Known Issues & Fixes
*   **Grafana:** [https://grafana.fluxibri.lan](https://grafana.fluxibri.lan)

## 2. Known Issues & Fixes

### Resolved: Ingress 404 Error
*   **Issue:** Users received a 404 error when accessing Grafana via HTTPS.
*   **Cause:** A misconfigured `redirect-https` middleware reference (cross-namespace issue) prevented the Ingress rules from loading correctly in Traefik.
*   **Fix:** The middleware reference was removed from the Ingress annotation, allowing both HTTP and HTTPS traffic to flow correctly.

### Active: Node Disk Pressure
*   **Node:** `codeai-worker-amd64` (192.168.1.37)
*   **Status:** Disk Pressure (98% full).
*   **Impact:** `node-exporter` pod is Evicted on this node.
*   **Action Required:** Free up disk space on 192.168.1.37 (e.g., `docker system prune`).

## 3. Infrastructure Details
*   **Ingress Controller:** Traefik (K3s default)
*   **TLS:** Self-Signed (via cert-manager `selfsigned-issuer`)
*   **DNS:** CoreDNS (internal) + nip.io (external/magic)
