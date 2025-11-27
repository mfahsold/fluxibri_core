---
title: "Warp-Core Observability Quick Start"
summary: Step-by-step guide to deploy Grafana dashboards, Prometheus alerts, and run benchmarks
updated: 2025-10-28
---

# Warp-Core Observability Quick Start

**Goal**: Deploy monitoring infrastructure for adaptive epsilon + PQ cache optimizations  
**Time Required**: 15-30 minutes  
**Prerequisites**: Docker Compose OR Kubernetes

---

## 📋 **Checklist**

- [ ] **Step 1**: Deploy Prometheus + Grafana (if not already running)
- [ ] **Step 2**: Import Grafana dashboard
- [ ] **Step 3**: Deploy Prometheus alert rules
- [ ] **Step 4**: Run performance benchmarks
- [ ] **Step 5**: Verify metrics are flowing

---

## 🚀 **Step 1: Deploy Prometheus + Grafana** (Optional)

**If you already have Prometheus + Grafana running, skip to Step 2.**

### **Option A: Docker Compose** (Recommended for local dev)

Add to `deploy/compose/docker-compose.yml`:

```yaml
  prometheus:
    image: prom/prometheus:latest
    container_name: fluxibri-prometheus
    ports:
      - "9090:9090"
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml
      - ./prometheus_rules:/etc/prometheus/rules
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
      - '--storage.tsdb.path=/prometheus'
      - '--web.enable-lifecycle'
    restart: unless-stopped

  grafana:
    image: grafana/grafana:latest
    container_name: fluxibri-grafana
    ports:
      - "3001:3000"  # Port 3001 on host (avoid conflict with Open WebUI on 3000)
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=admin
      - GF_AUTH_ANONYMOUS_ENABLED=true
      - GF_AUTH_ANONYMOUS_ORG_ROLE=Viewer
    volumes:
      - grafana-data:/var/lib/grafana
    restart: unless-stopped

volumes:
  grafana-data:
```

Create `deploy/compose/prometheus.yml`:

```yaml
global:
  scrape_interval: 15s
  evaluation_interval: 15s

rule_files:
  - '/etc/prometheus/rules/*.yml'

alerting:
  alertmanagers:
    - static_configs:
        - targets: []  # Add Alertmanager if needed

scrape_configs:
  - job_name: 'warp_core'
    static_configs:
      - targets:
          - 'orchestrator:9000'
          - 'retriever:9001'
    metrics_path: '/metrics'
```

**Start the stack**:

```bash
docker compose -f deploy/compose/docker-compose.yml up -d prometheus grafana
```

**Verify**:

```bash
# Prometheus
curl http://localhost:9090/-/healthy
# Expected: Prometheus is Healthy

# Grafana
curl http://localhost:3000/api/health
# Expected: {"commit":"...","database":"ok","version":"..."}
```

---

## 📊 **Step 2: Import Grafana Dashboard**

**Automated** (Recommended):

```bash
bash scripts/grafana_import_dashboard.sh
```

**Manual**:

1. Open Grafana: <http://localhost:3001> (Port 3001 to avoid conflict with Open WebUI)
2. Login: `admin` / `admin` (change password if prompted)
3. Navigate: **Dashboards** → **Import**
4. Upload file: `deploy/dashboards/warp_core_performance.json`
5. Select datasource: **Prometheus** (default)
6. Click **Import**

**Verify**:

- Dashboard should appear: <http://localhost:3001/d/warp-core-performance>
- Panels should show "No data" (normal - metrics not flowing yet)

---

## 🚨 **Step 3: Deploy Prometheus Alert Rules**

**Automated** (Recommended):

```bash
bash scripts/prometheus_deploy_alerts.sh
```

This script:
- Detects deployment method (Docker Compose vs Kubernetes)
- Copies alert rules to correct location
- Provides reload instructions

**Manual** (Docker Compose):

```bash
# Create rules directory
mkdir -p deploy/compose/prometheus_rules

# Copy alert rules
cp deploy/alerts/warp_core_alerts.yml deploy/compose/prometheus_rules/

# Reload Prometheus (hot reload without restart)
curl -X POST http://localhost:9090/-/reload

# OR: restart container
docker compose -f deploy/compose/docker-compose.yml restart prometheus
```

**Verify**:

```bash
# Check rules loaded
curl -s http://localhost:9090/api/v1/rules | \
  jq '.data.groups[] | select(.name=="warp_core_performance")'

# Expected: JSON output with 9 alert rules
```

---

## 🏃 **Step 4: Run Performance Benchmarks**

**All benchmarks** (30-60 minutes):

```bash
# PQ cache capacity sweep (tests 0, 64, 128, 256, 512, 1024)
bash scripts/benchmarks/pq_cache_sweep.sh

# Adaptive epsilon comparison (disabled vs enabled)
bash scripts/benchmarks/adaptive_epsilon_comparison.sh

# End-to-end latency (all optimization combinations)
bash scripts/benchmarks/end_to_end_latency.sh
```

**Quick test** (5 minutes):

```bash
# Test default config (PQ cache=256, adaptive enabled)
export WARP_PQ_CACHE_CAPACITY=256
export WARP_Y_INDEX_ADAPTIVE_EPSILON=true

go test -bench=. -benchtime=10s ./pkg/warpstore/...
```

**Results**:

- Benchmark results saved to `benchmark_results_*.txt` in current directory
- Review for optimal cache capacity (likely 256-512)

---

## ✅ **Step 5: Verify Metrics Are Flowing**

**Start Fluxibri stack** (to generate metrics):

```bash
./fluxibri up
```

**Check Prometheus metrics**:

```bash
# List all warp_* metrics
curl -s http://localhost:9090/api/v1/label/__name__/values | \
  jq '.data[] | select(startswith("warp_"))'

# Expected output:
# "warp_adaptive_epsilon_avg_cold_hits"
# "warp_adaptive_epsilon_avg_hot_hits"
# "warp_adaptive_epsilon_cold_ranges"
# "warp_adaptive_epsilon_hot_ranges"
# "warp_adaptive_epsilon_last_update_timestamp"
# "warp_adaptive_epsilon_total_ranges"
# "warp_pq_cache_capacity"
# "warp_pq_cache_evictions_total"
# "warp_pq_cache_hit_rate"
# "warp_pq_cache_hits_total"
# "warp_pq_cache_misses_total"
# "warp_pq_cache_size"
```

**Check Grafana dashboard**:

1. Open: <http://localhost:3001/d/warp-core-performance> (Port 3001 - Open WebUI on 3000)
2. Select store from dropdown (top of page)
3. Panels should show data:
   - **PQ Cache Hit Rate**: Should be 0-100%
   - **Hot/Cold Ranges**: Should show bar chart
   - **Cache Utilization**: Should show line graph

**Run test query** (to generate metrics):

```bash
# Send test queries to warm up cache
for i in {1..100}; do
  ./fluxibri ask "test query $i" >/dev/null 2>&1
done

# Check hit rate after warmup
curl -s http://localhost:9090/api/v1/query \
  -d 'query=warp_pq_cache_hit_rate' | jq '.data.result[0].value[1]'

# Expected: "0.7" to "0.9" (70-90% hit rate)
```

---

## 🎯 **Success Criteria**

After completing all steps, you should have:

- ✅ **Prometheus**: Running at <http://localhost:9090>
- ✅ **Grafana**: Running at <http://localhost:3001> (Port 3001 - Open WebUI on 3000)
- ✅ **Dashboard**: Imported with 8 panels showing data
- ✅ **Alerts**: 9 rules loaded in Prometheus
- ✅ **Metrics**: 12 `warp_*` metrics visible in Prometheus
- ✅ **Benchmarks**: Results files showing performance gains
- ✅ **Cache Hit Rate**: >70% after warmup (100+ queries)

---

## 🔧 **Troubleshooting**

### **Problem: Grafana returns "Method Not Allowed"**

**Cause**: Missing authentication or wrong API endpoint

**Solution**:

```bash
# Use helper script (handles auth automatically)
bash scripts/grafana_import_dashboard.sh

# OR: manual import via UI (see Step 2)
```

---

### **Problem: Prometheus alerts invalid YAML**

**Cause**: Alert file missing Kubernetes wrapper (apiVersion/kind)

**Solution**:

```bash
# Use helper script (detects deployment method)
bash scripts/prometheus_deploy_alerts.sh

# Script will either:
# - Docker Compose: Copy to prometheus_rules/ directory
# - Kubernetes: Wrap in ConfigMap and apply
```

---

### **Problem: No metrics in Prometheus**

**Cause**: Services not exposing `/metrics` endpoint or Prometheus not scraping

**Solution**:

```bash
# Check if services expose metrics
curl http://localhost:9000/metrics | grep warp_pq_cache_hit_rate
# If empty: Metrics not implemented yet (ensure using latest code)

# Check Prometheus scrape targets
curl http://localhost:9090/api/v1/targets
# Look for orchestrator:9000, retriever:9001 in "up" state
```

---

### **Problem: Benchmark scripts not found**

**Cause**: Scripts were documentation-only (now fixed!)

**Solution**:

```bash
# Scripts now exist in scripts/benchmarks/
ls -la scripts/benchmarks/
# Should show:
# - pq_cache_sweep.sh
# - adaptive_epsilon_comparison.sh
# - end_to_end_latency.sh

# Make executable (if not already)
chmod +x scripts/benchmarks/*.sh
```

---

## 📚 **Next Steps**

After observability is deployed:

1. **Monitor for 24-48 hours**:
   - Watch cache hit rate (target: >70%)
   - Check hot/cold range distribution (target: ~10% hot)
   - Review alerts (should be no firing alerts)

2. **Tune cache capacity** (if hit rate <70%):
   ```bash
   # Increase capacity
   export WARP_PQ_CACHE_CAPACITY=512
   
   # Restart stack
   ./fluxibri down && ./fluxibri up
   
   # Re-measure after 24h
   ```

3. **Validate adaptive epsilon** (if hot/cold ratio <2:1):
   - Check query distribution (should be Zipfian/power-law)
   - If uniform: Disable adaptive (`WARP_Y_INDEX_ADAPTIVE_EPSILON=false`)
   - If too many hot ranges: Tune threshold (code change needed)

4. **Create operational runbook**:
   - Document cache sizing decisions
   - Add remediation steps for alerts
   - Include escalation paths

---

## 🔗 **Related Documentation**

- **Full Dashboard Guide**: `docs/technical/guides/Warp_Core_Metrics_Dashboard_Guide.md`
- **Benchmark Suite**: `docs/technical/guides/Warp_Core_Performance_Benchmark_Suite.md`
- **Code Review**: `docs/technical/reviews/Phase_14_Code_Review_Final_Summary.md`
- **Quick Reference**: `QUICK_REFERENCE_PHASE_17_REVIEW.md`

---

**Last Updated**: 2025-10-28  
**Status**: Production-ready observability stack  
**Support**: See troubleshooting section or open issue
