---
title: "Health Monitoring Dashboard"
updated: 2026-01-09
---

# Health Monitoring Dashboard

*Monitor Fluxibri system health, performance metrics, and service status
in real-time*

The Fluxibri health monitoring system provides comprehensive
observability for all services, workers, and system resources. This
guide covers the main monitoring interfaces and how to interpret the
metrics.

# # Quick Start

# ## 1. Launch Health Dashboard

``` bash
# Launch the interactive TUI dashboard
fluxibri monitor

# Or use the web dashboard (if enabled)
open http://localhost:9090
```

# ## 2. Check Service Health

``` bash
# Quick health check for all services
fluxibri self-check

# Detailed health status with metrics
fluxibri status
```

# # Monitoring Interfaces

# ## TUI Dashboard (`fluxibri monitor`)

**Most Common Interface** - Interactive terminal dashboard showing:

-   **Service Status**: Real-time health of all gRPC services
-   **Worker Metrics**: Active workers, queue depths, processing rates
-   **Resource Usage**: CPU, memory, GPU utilization
-   **Performance Counters**: Request rates, error counts, latency
    percentiles
-   **Energy Metrics**: Power consumption, efficiency scores

**Navigation**: - `Tab` / `Shift+Tab`: Switch between panels - `↑` /
`↓`: Navigate within panels - `q`: Quit dashboard - `r`: Refresh data

# ## Prometheus Metrics

**Production Monitoring** - Standard metrics endpoint:

``` bash
# View raw metrics
curl http://localhost:9090/metrics

# Common useful metrics:
# - fluxibri_orchestrator_requests_total
# - fluxibri_worker_jobs_completed_total
# - fluxibri_system_cpu_usage_percent
# - fluxibri_warp_core_index_size
```

# ## Grafana Dashboards

**Advanced Visualization** - Pre-built dashboards for:

-   **Service Overview**: All service health in one view
-   **Performance Trends**: Historical performance data
-   **Resource Utilization**: CPU, memory, disk, network
-   **Error Tracking**: Error rates and patterns
-   **Business Metrics**: Query volumes, response times

# # Key Metrics to Monitor

# ## Service Health

  ------------------------------------------------------------------------------------------------
  Metric                                   Description               Healthy Range
  ---------------------------------------- ------------------------- -----------------------------
  `uptime_seconds`                         Service uptime            \> 300s

  `grpc_server_requests_total`             Total gRPC requests       Increasing

  `grpc_server_request_duration_seconds`   Request latency           \< 100ms (p95)
  ------------------------------------------------------------------------------------------------

# ## Worker Performance

  Metric                       Description                 Target
  ---------------------------- --------------------------- ------------------
  `worker_jobs_active`         Currently processing jobs   \< 10 per worker
  `worker_queue_depth`         Jobs waiting in queue       \< 50
  `worker_tokens_per_second`   Processing speed            \> 10 tok/s
  `worker_memory_usage_mb`     Memory consumption          \< 80% of limit

# ## System Resources

  Metric                          Description          Warning Threshold
  ------------------------------- -------------------- -------------------
  `system_cpu_usage_percent`      CPU utilization      \> 80%
  `system_memory_usage_percent`   Memory utilization   \> 85%
  `system_disk_usage_percent`     Disk utilization     \> 90%
  `system_network_bytes_total`    Network traffic      Monitor trends

# ## Warp-Core Metrics

  Metric                               Description          Performance Indicator
  ------------------------------------ -------------------- -----------------------
  `warp_core_index_size`               Vector index size    Growing with data
  `warp_core_query_duration_seconds`   Query latency        \< 50ms (p95)
  `warp_core_recall_rate`              Retrieval accuracy   \> 0.95
  `warp_core_index_memory_mb`          Index memory usage   \< 4GB

# # Alert Configuration

# ## Critical Alerts

**Immediate Action Required**:

``` yaml
# Service Down
ALERT ServiceDown
IF up == 0
FOR 30s
LABELS { severity = "critical" }

# High Error Rate
ALERT HighErrorRate
IF rate(grpc_server_errors_total[5m]) > 0.1
FOR 2m
LABELS { severity = "critical" }
```

# ## Warning Alerts

**Monitor Closely**:

``` yaml
# High Resource Usage
ALERT HighResourceUsage
IF system_cpu_usage_percent > 80
FOR 5m
LABELS { severity = "warning" }

# Worker Queue Backlog
ALERT WorkerQueueBacklog
IF worker_queue_depth > 100
FOR 10m
LABELS { severity = "warning" }
```

# # Troubleshooting Common Issues

# ## Service Not Responding

1.  **Check service logs**:

    ``` bash
    docker logs orchestrator
    docker logs worker_micro
    ```

2.  **Verify network connectivity**:

    ``` bash
    grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
    ```

3.  **Check resource constraints**:

    ``` bash
    docker stats
    ```

# ## High Latency

1.  **Check worker utilization**:

    ``` bash
    fluxibri status
    ```

2.  **Monitor queue depths**:

    ``` bash
# Check Redis queue lengths
    redis-cli LLEN job_queue:micro
    ```

3.  **Review system resources**:

    ``` bash
    htop
    ```

# ## Memory Issues

1.  **Check memory usage**:

    ``` bash
    fluxibri monitor  # Look for memory panel
    ```

2.  **Identify memory leaks**:

    ``` bash
    docker stats --no-stream | grep MB
    ```

3.  **Review garbage collection**:

    ``` bash
    curl http://localhost:9090/metrics | grep gc_duration
    ```

# # Performance Tuning

# ## Memory Optimization

``` bash
# Reduce worker memory if system is constrained
WORKER_MEMORY_GB=4
WORKER_THREADS=2

# Adjust Warp-Core cache sizes
WARP_CACHE_SIZE_MB=512
WARP_MAX_VECTORS=1000000
```

# ## CPU Optimization

``` bash
# Limit concurrent jobs if CPU bound
MAX_CONCURRENT_JOBS=3

# Adjust thread counts
WORKER_THREADS=4
ORCHESTRATOR_THREADS=2
```

# ## Storage Optimization

``` bash
# Configure Redis memory limits
REDIS_MAX_MEMORY=1gb
REDIS_MAX_MEMORY_POLICY=allkeys-lru

# Set Warp-Core persistence intervals
WARP_PERSIST_INTERVAL=300
```

# # Integration with External Monitoring

# ## Prometheus Setup

``` yaml
# prometheus.yml
scrape_configs:
  - job_name: 'fluxibri'
    static_configs:
      - targets: ['localhost:9090']
    scrape_interval: 15s
```

# ## Grafana Setup

1.  **Add Prometheus data source**
2.  **Import dashboard** from
    `deploy/monitoring/fluxibri-dashboard.json`
3.  **Configure alerts** using the provided alerting rules

# ## Log Aggregation

``` yaml
# filebeat.yml
filebeat.inputs:
  - type: log
    paths:
      - /var/lib/docker/containers/*/*-json.log
    json.keys_under_root: true
    json.overwrite_keys: true
```

# # Best Practices

# ## Regular Monitoring Tasks

**Daily**: - Review error rates and latencies - Check resource
utilization trends - Verify all services are healthy

**Weekly**: - Review performance trends - Check for resource leaks -
Update monitoring configurations

**Monthly**: - Review and update alert thresholds - Archive old metrics
data - Update Grafana dashboards

# ## Alert Response Procedures

1.  **Acknowledge alert** in monitoring system
2.  **Investigate cause** using troubleshooting guides
3.  **Apply fix** following relevant how-to guide
4.  **Verify resolution** with health checks
5.  **Document incident** for future reference

# # Related Documentation

-   [Problem Diagnosis](../troubleshooting/problem-diagnosis.md)
-   [Performance Tuning](../scale/workload-balancing.md)
-   [System
    Architecture](../../../4_explanation/concepts/highlevelarchitecture.md)
-   [Configuration
    Reference](../../3_reference/Environment_Variables_Complete.md)

------------------------------------------------------------------------

*For service-specific troubleshooting, see the [Troubleshooting
Guide](../troubleshooting/problem-diagnosis.md)*
