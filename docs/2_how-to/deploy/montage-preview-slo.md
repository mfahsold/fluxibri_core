---
title: "Montage-AI Preview SLO Guide"
summary: "Guide for deploying, monitoring, and verifying Montage-AI preview fast-path SLOs"
updated: 2026-01-21
---

# Montage-AI Preview SLO Guide

This guide covers the deployment, monitoring, and SLO verification for the Montage-AI preview fast-path feature (commit 7ebbcbf).

## Overview

The preview fast-path feature provides optimized video preview generation with the following SLO targets:

- **p50 latency:** < 1.5 seconds (1500ms)
- **p95 latency:** < 2.5 seconds (2500ms)
- **Success rate:** > 99%

## Architecture

The DEV overlay includes:

1. **Image tag:** `montage-ai:main-7ebbcbf` (commit 7ebbcbf from upstream)
2. **FFMPEG_HWACCEL:** Set to `none` for deterministic CI benchmarks
3. **ServiceMonitor:** Enables Prometheus scraping of `/metrics` endpoint
4. **Grafana Dashboard:** Real-time SLO tracking and visualization

## Deployment

### Prerequisites

- K3s cluster with Prometheus Operator installed
- Montage-AI namespace exists (`kubectl create namespace montage-ai`)
- Image `montage-ai:main-7ebbcbf` built and pushed to registry

### Building the Image

Use the Tekton PipelineRun to build and push the image:

```bash
# Create the PipelineRun
kubectl create -f deploy/ci/tekton/pipelineruns/montage-ai-preview-pipelinerun.yaml

# Monitor the build
tkn pipelinerun logs -f -n cicd $(tkn pipelinerun list -n cicd | grep montage-ai-preview | head -1 | awk '{print $1}')

# Verify image exists
curl http://registry.registry.svc.cluster.local:5000/v2/montage-ai/tags/list
```

### Deploying to DEV

Apply the DEV overlay:

```bash
# Apply the DEV overlay
kubectl apply -k deploy/k3s/overlays/dev/

# Wait for rollout to complete
kubectl -n montage-ai rollout status deploy/montage-ai-web -w

# Verify pod is running
kubectl -n montage-ai get pods -l app.kubernetes.io/name=montage-ai
```

### Verifying Deployment

Check that the service is accessible and metrics are exposed:

```bash
# Check service status
kubectl -n montage-ai get svc montage-ai-web

# Port-forward to access locally (if needed)
kubectl -n montage-ai port-forward svc/montage-ai-web 8080:80

# Verify /metrics endpoint
curl http://localhost:8080/metrics

# Check ServiceMonitor is active
kubectl -n montage-ai get servicemonitor
```

## Monitoring

### Grafana Dashboard

Access the Grafana dashboard:

1. Navigate to Grafana: `http://grafana.fluxibri.lan` (or port-forward)
2. Search for "Montage-AI Preview SLO Dashboard (DEV)"
3. Dashboard UID: `montage-preview-slo-dev`

The dashboard displays:

- **Preview Generation Latency:** Time-series of preview generation times
- **p50 Latency Gauge:** Current p50 with SLO threshold (1500ms)
- **p95 Latency Gauge:** Current p95 with SLO threshold (2500ms)
- **Request Rate:** Requests per second over time
- **Success Rate:** Percentage of successful preview generations

### PromQL Queries

Useful queries for SLO verification:

```promql
# Average preview generation time
avg(montage_preview_generation_seconds{job="montage-ai-web"}) * 1000

# p50 latency (if histogram is available)
histogram_quantile(0.50, montage_preview_generation_seconds_bucket) * 1000

# p95 latency (if histogram is available)
histogram_quantile(0.95, montage_preview_generation_seconds_bucket) * 1000

# Request rate
rate(montage_preview_requests_total{job="montage-ai-web"}[5m])

# Success rate
rate(montage_preview_requests_total{job="montage-ai-web",status="success"}[5m]) 
  / rate(montage_preview_requests_total{job="montage-ai-web"}[5m])
```

## Running Benchmarks

### Manual CI Workflow (Recommended)

Use the GitHub Actions workflow for automated benchmarking:

1. Go to GitHub Actions: `https://github.com/mfahsold/fluxibri_core/actions`
2. Select "Montage-AI Preview Benchmark" workflow
3. Click "Run workflow"
4. Configure parameters:
   - **Base URL:** `http://montage-ai.fluxibri.lan` (or DEV host)
   - **Num runs:** `10` (or more for statistical significance)
   - **FFMPEG_HWACCEL:** `none` (for deterministic results)
5. Click "Run workflow" button
6. Wait for completion and download artifacts

### Local Benchmark Script

Run the benchmark script locally:

```bash
# Set environment variables
export BASE_URL="http://montage-ai.fluxibri.lan"
export NUM_RUNS=10
export FFMPEG_HWACCEL="none"

# Run benchmark
bash scripts/ci/preview-benchmark.sh

# View results
cat benchmark-summary.txt
cat benchmark-results.json | jq .
```

### Interpreting Results

The benchmark generates three output files:

1. **benchmark-results.json:** Raw benchmark data (JSON array)
2. **benchmark-summary.txt:** Human-readable summary with statistics
3. **metrics-snapshot.txt:** Snapshot of `/metrics` endpoint

Example summary output:

```
Montage-AI Preview Benchmark Summary
=====================================

Configuration:
  Base URL: http://montage-ai.fluxibri.lan
  Runs: 10
  FFMPEG_HWACCEL: none

Results:
  Success: 10
  Failures: 0
  Success Rate: 100.00%

Performance:
  Average: 1.234s
  Min: 1.100s
  Max: 1.450s
  p50 (median): 1.230s
  p95: 1.420s

SLO Targets (for reference):
  p50 < 1.5s (1500ms)
  p95 < 2.5s (2500ms)
  Success Rate > 99%

Status: PASS
```

## FFMPEG_HWACCEL Configuration

The `FFMPEG_HWACCEL` environment variable controls hardware acceleration:

- **`none`:** Software encoding only (deterministic, reproducible)
- **`qsv`:** Intel Quick Sync Video (faster, hardware-dependent)
- **`auto`:** Auto-detect and use available hardware acceleration

### When to Use Each Mode

| Mode | Use Case | Pros | Cons |
|------|----------|------|------|
| `none` | CI benchmarks, reproducibility | Deterministic results | Slower |
| `qsv` | Production (Intel x86) | Fast, efficient | Requires Intel GPU |
| `auto` | General production | Adaptive | Non-deterministic |

### Setting FFMPEG_HWACCEL

**DEV Overlay (CI/benchmarks):**
```yaml
# deploy/k3s/overlays/dev/patch-ffmpeg-hwaccel.yaml
env:
- name: FFMPEG_HWACCEL
  value: "none"
```

**Production (QSV-enabled):**
```yaml
# deploy/k3s/montage-ai/deployment.yaml
env:
- name: FFMPEG_HWACCEL
  value: "qsv"  # or "auto"
```

## Troubleshooting

### ServiceMonitor Not Scraping

Check ServiceMonitor status:

```bash
# Verify ServiceMonitor exists
kubectl -n montage-ai get servicemonitor montage-ai-preview

# Check Prometheus targets
kubectl -n monitoring port-forward svc/prometheus-operated 9090:9090
# Open http://localhost:9090/targets and search for "montage-ai"
```

If targets are missing:

1. Verify service labels match ServiceMonitor selector
2. Check namespace selector in ServiceMonitor
3. Verify Prometheus Operator is running: `kubectl -n monitoring get pods`

### Metrics Not Available

Check if `/metrics` endpoint is working:

```bash
# Port-forward to service
kubectl -n montage-ai port-forward svc/montage-ai-web 8080:80

# Fetch metrics
curl http://localhost:8080/metrics

# Should see Prometheus-format metrics like:
# montage_preview_generation_seconds 1.234
# montage_preview_requests_total{status="success"} 10
```

If metrics are empty or missing:

1. Verify application is running: `kubectl -n montage-ai logs -l app.kubernetes.io/name=montage-ai`
2. Check that preview requests have been made (metrics are only exposed after first request)
3. Verify upstream commit includes `/metrics` endpoint support

### Benchmark Failures

If benchmarks fail or show poor performance:

1. **Check pod logs:**
   ```bash
   kubectl -n montage-ai logs -l app.kubernetes.io/name=montage-ai --tail=100
   ```

2. **Verify FFMPEG_HWACCEL setting:**
   ```bash
   kubectl -n montage-ai get deploy montage-ai-web -o yaml | grep FFMPEG_HWACCEL
   ```

3. **Check resource utilization:**
   ```bash
   kubectl top pods -n montage-ai
   kubectl top nodes
   ```

4. **Review error logs:**
   ```bash
   cat benchmark-error.log
   ```

## Next Steps

After successful DEV verification:

1. **Review SLO metrics:** Ensure p50/p95 are within targets
2. **Attach artifacts:** Add benchmark results and metrics snapshot to PR
3. **Close issue:** Close issue #3308 with summary of results
4. **Staging rollout:** Plan staging deployment with production config
5. **Production promotion:** Gradually roll out to production

## References

- **Upstream commit:** [mfahsold/montage-ai@7ebbcbf](https://github.com/mfahsold/montage-ai/commit/7ebbcbf)
- **Issue:** [#3308 - Preview fast-path verification](https://github.com/mfahsold/fluxibri_core/issues/3308)
- **Grafana Dashboard:** `montage-preview-slo-dev`
- **ServiceMonitor:** `deploy/k3s/montage-ai/monitoring-servicemonitor.yaml`
