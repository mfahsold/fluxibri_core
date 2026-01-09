---
title: "Workload Balancing"
updated: 2026-01-09
---

# Workload Balancing

*Distribute workloads across workers for optimal performance and
resource utilization*

This guide covers strategies for balancing workloads across Fluxibri
workers to achieve optimal performance and resource utilization.

# # Quick Start

# ## 1. Assess Current Load

``` bash
# Check current worker utilization
fluxibri monitor

# View queue depths
redis-cli LLEN job_queue:micro
redis-cli LLEN job_queue:pico
redis-cli LLEN job_queue:small
```

# ## 2. Configure Load Balancing

``` bash
# Enable automatic load balancing
AUTO_LOAD_BALANCE=true

# Set queue depth thresholds
MAX_QUEUE_DEPTH=50
LOAD_BALANCE_THRESHOLD=30
```

# # Load Balancing Strategies

# ## Automatic Load Balancing

**Default Strategy** - Orchestrator automatically distributes jobs:

``` yaml
# docker-compose.yml
environment:
  AUTO_LOAD_BALANCE: "true"
  LOAD_BALANCE_ALGORITHM: "round_robin"  # or "least_loaded"
  MAX_QUEUE_DEPTH: "100"
```

**Configuration Options**: - `round_robin`: Distribute jobs evenly
across available workers - `least_loaded`: Send jobs to workers with
lowest queue depth - `resource_aware`: Consider CPU/memory usage in
addition to queue depth

# ## Manual Worker Assignment

**Override automatic balancing for specific workloads**:

``` bash
# Force specific worker tiers for different query types
FORCE_MICRO_WORKER=true
MICRO_THRESHOLD_TOKENS=1000

# Reserve workers for high-priority tasks
PRIORITY_QUEUE_ENABLED=true
```

# ## Queue Management

**Configure queue behavior**:

``` bash
# Queue depth limits
MAX_QUEUE_DEPTH_MICRO=50
MAX_QUEUE_DEPTH_PICO=30
MAX_QUEUE_DEPTH_SMALL=20

# Queue timeout settings
QUEUE_TIMEOUT_MINUTES=5
RETRY_FAILED_JOBS=true
```

# # Worker Tier Configuration

# ## Micro Worker (Light Queries)

**Best for**: Simple queries, \<1000 tokens, quick responses

``` bash
# Micro worker settings
MICRO_MODEL_REPO=user/gemma-3n-4b
MICRO_MODEL_PATH=${MODEL_CACHE}/gemma-3n-4b.gguf
MICRO_WORKER_THREADS=2
MICRO_WORKER_MEMORY_GB=4
```

# ## Pico Worker (Medium Queries)

**Best for**: Medium complexity, 1000-5000 tokens

``` bash
# Pico worker settings
PICO_MODEL_REPO=user/phi-3.5-mini
PICO_MODEL_PATH=${MODEL_CACHE}/phi-3.5-mini.gguf
PICO_WORKER_THREADS=3
PICO_WORKER_MEMORY_GB=6
```

# ## Small Worker (Heavy Queries)

**Best for**: Complex queries, \>5000 tokens, reasoning tasks

``` bash
# Small worker settings
SMALL_MODEL_REPO=user/llama-3.1-8b
SMALL_MODEL_PATH=${MODEL_CACHE}/llama-3.1-8b.gguf
SMALL_WORKER_THREADS=4
SMALL_WORKER_MEMORY_GB=12
```

# # Performance Monitoring

# ## Key Metrics to Track

  Metric                 Target   Action if Exceeded
  ---------------------- -------- ------------------------
  `queue_depth`          \< 50    Add more workers
  `avg_response_time`    \< 2s    Optimize worker config
  `worker_utilization`   70-90%   Adjust thread counts
  `error_rate`           \< 1%    Check worker health

# ## Monitoring Commands

``` bash
# Real-time worker status
fluxibri monitor

# Queue depth monitoring
watch 'redis-cli LLEN job_queue:micro; redis-cli LLEN job_queue:pico'

# Worker performance metrics
curl http://localhost:9090/metrics | grep worker
```

# # Advanced Load Balancing

# ## Priority Queues

**Configure priority-based job routing**:

``` bash
# Enable priority queues
PRIORITY_QUEUE_ENABLED=true
HIGH_PRIORITY_THRESHOLD=0.8

# Priority worker assignment
PRIORITY_WORKER_TIER=small
```

# ## Resource-Based Balancing

**Balance based on system resources**:

``` bash
# CPU-based balancing
CPU_LOAD_THRESHOLD=80
CPU_BALANCE_ENABLED=true

# Memory-based balancing
MEMORY_THRESHOLD_PERCENT=85
MEMORY_BALANCE_ENABLED=true
```

# ## Custom Routing Rules

**Define custom job routing logic**:

``` yaml
# routing_rules.yml
rules:
  - condition: "token_count < 1000"
    target_worker: "micro"
  - condition: "priority > 0.8"
    target_worker: "small"
  - condition: "default"
    target_worker: "pico"
```

# # Troubleshooting Load Balancing Issues

# ## Uneven Load Distribution

**Problem**: Some workers overloaded, others idle

**Solutions**: 1. **Check worker health**: `fluxibri self-check` 2.
**Verify queue configuration**: Check Redis queue lengths 3. **Adjust
load balancing algorithm**: Switch from `round_robin` to `least_loaded`
4. **Monitor resource usage**: Check CPU/memory per worker

# ## Poor Performance

**Problem**: High latency, low throughput

**Solutions**: 1. **Increase worker threads**: `WORKER_THREADS=6` 2.
**Add more workers**: Scale horizontally 3. **Optimize model
parameters**: Reduce context size if possible 4. **Check system
resources**: Monitor CPU/memory usage

# ## Queue Backlogs

**Problem**: Jobs waiting too long in queues

**Solutions**: 1. **Increase queue depth limits**: `MAX_QUEUE_DEPTH=100`
2. **Add more workers**: Scale worker count 3. **Optimize worker
performance**: Increase threads/memory 4. **Enable priority queues**:
Process important jobs first

# # Best Practices

# ## Regular Maintenance

**Daily**: - Monitor queue depths and worker utilization - Check for
failed jobs and retry if needed - Review performance metrics and trends

**Weekly**: - Analyze load patterns and adjust worker allocation -
Review and update load balancing configuration - Plan capacity based on
usage trends

# ## Configuration Tuning

**Start Conservative**: - Begin with default settings - Monitor
performance for 1-2 days - Adjust based on observed patterns

**Iterative Optimization**: - Make small changes (10-20% adjustments) -
Monitor impact for sufficient time - Document changes and results

# ## Resource Planning

**Capacity Planning**: - Monitor peak usage periods - Plan for 20-30%
headroom - Consider seasonal variations

**Cost Optimization**: - Right-size worker configurations - Use
appropriate worker tiers for different workloads - Monitor resource
utilization efficiency

# # Related Documentation

-   [Health Monitoring](../monitor/health-dashboard.md) - Monitor load
    balancing metrics
-   [Performance Tuning](memory-tuning.md) - Optimize individual worker
    performance
-   [System
    Architecture](../../../4_explanation/concepts/highlevelarchitecture.md) -
    Understand worker architecture
-   [Configuration
    Reference](../../3_reference/Environment_Variables_Complete.md) -
    All load balancing parameters

------------------------------------------------------------------------

*For worker-specific configuration, see [Memory
Tuning](memory-tuning.md)*
