# Current System Status

**Date:** November 22, 2025
**Status:** Operational

## 1. Monitoring Stack
The monitoring stack (Prometheus, Grafana, AlertManager) is fully deployed and operational.

### Access URLs (No Configuration Required)
We have enabled `nip.io` magic DNS to allow access without modifying your `/etc/hosts` file. You can use any of the following URLs (pointing to worker nodes):

*   **Grafana:** [https://grafana.192.168.1.16.nip.io](https://grafana.192.168.1.16.nip.io)
    *   **Login:** `admin` / `prom-operator`
*   **Prometheus:** [https://prometheus.192.168.1.16.nip.io](https://prometheus.192.168.1.16.nip.io)
*   **AlertManager:** [https://alertmanager.192.168.1.16.nip.io](https://alertmanager.192.168.1.16.nip.io)

> **Note:** You will see a "Not Secure" / "Self-Signed Certificate" warning in your browser. This is expected for local development. Please accept the risk to proceed.

### Alternative Access (Local DNS / Hosts File)
If you prefer to use the `.lan` domains, add the following to your `/etc/hosts` file:
```text
192.168.1.16 grafana.fluxibri.lan prometheus.fluxibri.lan alertmanager.fluxibri.lan
```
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
