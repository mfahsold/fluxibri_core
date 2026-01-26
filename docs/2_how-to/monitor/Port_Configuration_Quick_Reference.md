---
title: "Port Configuration - Quick Reference"
summary: Port assignments to avoid conflicts (Open WebUI on 3000, LiteLLM on 4000)
updated: 2026-01-26
---

# Port Configuration - Quick Reference

This reference lists the standardized port assignments for the Fluxibri cluster and local development environments.

---

## 📋 **Cluster Port Assignments (In-Cluster DNS)**

| Service          | Port  | URL (Cluster DNS)                               | Notes               |
| ---------------- | ----- | ----------------------------------------------- | ------------------- |
| **LiteLLM**      | 4000  | `litellm.llama-box-system.svc.cluster.local`    | **Main AI Entry**   |
| **llama-box**    | 8080  | `llama-box-api-distributed.llama-box-system`    | Tiered LLM Backend  |
| **Open WebUI**   | 8080  | `open-webui.pxltshirt.svc.cluster.local`        | Internal Port       |
| **Grafana**      | 3000  | `grafana.monitoring.svc.cluster.local`          | Container Port      |
| **Prometheus**   | 9090  | `prometheus.monitoring.svc.cluster.local`       | Metrics backend     |
| **Registry**     | 5000  | `registry.registry.svc.cluster.local`           | Internal Registry   |

---

## 🌐 **External Access (NodePort / Ingress)**

| Service          | NodePort | Port | Canonical URL                      |
| ---------------- | -------- | ---- | ---------------------------------- |
| **LiteLLM**      | 34000    | 4000 | <http://litellm.fluxibri.lan>      |
| **Grafana**      | 30001    | 3001 | <http://grafana.fluxibri.lan>      |
| **Registry**     | 30500    | 5000 | <http://registry.fluxibri.lan:5000>|
| **Open WebUI**   | 30080    | 80   | <http://openwebui.fluxibri.lan>    |

---

## 💻 **Local Development (localhost)**

| Service          | Port  | URL                      | Notes             |
| ---------------- | ----- | ------------------------ | ----------------- |
| **Open WebUI**   | 3000  | <http://localhost:3000>  | Development Port  |
| **LiteLLM**      | 4000  | <http://localhost:4000>  | Local Proxy       |
| **llama-box**    | 8080  | <http://localhost:8080>  | Local LLM         |
| **Grafana**      | 3001  | <http://localhost:3001>  | Avoids 3000 clash |
| **SearXNG**      | 8888  | <http://localhost:8888>  | Search UI         |

---

## ✅ **Verification**

```bash
# Check local port usage
sudo ss -tlnp | grep -E ':(3000|4000|8080|3001)'
```

```bash
# Use different port (e.g., 3002)
export GRAFANA_URL=http://localhost:3002

# Update docker-compose.yml
ports:
  - "3002:3000"  # Custom port
```

---

### **Problem: Cannot reach Grafana after import script**

**Cause**: Grafana not started yet

**Solution**:

```bash
# Start Grafana container
docker compose -f deploy/compose/docker-compose.yml up -d grafana

# Wait for startup (5-10 seconds)
sleep 10

# Verify
curl http://localhost:3001/api/health
# Expected: {"commit":"...","database":"ok","version":"..."}

# Then retry import
bash scripts/grafana_import_dashboard.sh
```

---

## 📚 **Related Documentation**

- **Full Observability Guide**: `docs/2_how-to/monitor/Warp_Core_Observability_Quick_Start.md`
- **Dashboard Guide**: `docs/2_how-to/guides/Warp_Core_Metrics_Dashboard_Guide.md`

---

**Last Updated**: 2025-10-28
**Port Configuration**: Grafana on 3001 (Open WebUI on 3000)
