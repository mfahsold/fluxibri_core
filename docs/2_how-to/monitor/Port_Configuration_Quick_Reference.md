---
title: "Port Configuration - Quick Reference"
summary: Port assignments to avoid conflicts (Open WebUI on 3000, Grafana on 3001)
updated: 2025-10-28
---

# Port Configuration - Quick Reference

**Issue**: Open WebUI already running on port 3000  
**Solution**: Grafana runs on port 3001 instead

---

## 📋 **Port Assignments**

| Service          | Port  | URL                      | Notes             |
| ---------------- | ----- | ------------------------ | ----------------- |
| **Open WebUI**   | 3000  | <http://localhost:3000>  | Already running   |
| **Grafana**      | 3001  | <http://localhost:3001>  | Warp-Core metrics |
| **Prometheus**   | 9090  | <http://localhost:9090>  | Metrics backend   |
| **Orchestrator** | 9000  | -                        | gRPC (no web UI)  |
| **Retriever**    | 9001  | -                        | gRPC (no web UI)  |
| **API Server**   | 8100  | <http://localhost:8100>  | Fluxibri REST API |
| **ollama**       | 8080  | <http://localhost:8080>  | LLM backend       |
| **Ollama**       | 11434 | <http://localhost:11434> | LLM backend       |
| **Redis**        | 6379  | -                        | Cache/queue       |
| **Embed Server** | 8125  | -                        | Embedding service |
| **Registry**     | 5000  | <http://localhost:5000>  | Docker registry   |

---

## 🚀 **Updated Commands**

### **Grafana Dashboard Import**

```bash
# Script now uses port 3001 by default
bash scripts/grafana_import_dashboard.sh

# Or set custom port
export GRAFANA_URL=http://localhost:3001
bash scripts/grafana_import_dashboard.sh
```

### **Access Grafana**

```bash
# Open in browser
xdg-open http://localhost:3001

# Or manually: http://localhost:3001
# Login: admin / admin
```

### **Docker Compose Configuration**

Add to `deploy/compose/docker-compose.yml`:

```yaml
  grafana:
    image: grafana/grafana:latest
    container_name: fluxibri-grafana
    ports:
      - "3001:3000"  # Host:Container (3001 to avoid Open WebUI on 3000)
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=admin
    volumes:
      - grafana-data:/var/lib/grafana
    restart: unless-stopped
```

---

## ✅ **Verification**

```bash
# Check which services are running
sudo netstat -tlnp | grep -E ':(3000|3001|9090|8100)'

# Expected output:
# tcp  0.0.0.0:3000  0.0.0.0:*  LISTEN  <pid>/open-webui
# tcp  0.0.0.0:3001  0.0.0.0:*  LISTEN  <pid>/grafana
# tcp  0.0.0.0:9090  0.0.0.0:*  LISTEN  <pid>/prometheus
# tcp  0.0.0.0:8100  0.0.0.0:*  LISTEN  <pid>/api_server
```

---

## 🔧 **Troubleshooting**

### **Problem: Port 3001 also in use**

**Check**:

```bash
sudo lsof -i :3001
```

**Solution**:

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
