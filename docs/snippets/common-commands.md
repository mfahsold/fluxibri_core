# Common Fluxibri Commands

*Reusable command patterns and usage examples*

# # Health and Status Commands

# ## `fluxibri monitor` - Interactive Dashboard

**Purpose**: Launch real-time system monitoring dashboard

``` bash
# Launch interactive TUI dashboard
fluxibri monitor

# Navigation:
# Tab/Shift+Tab: Switch between panels
# ↑/↓: Navigate within panels
# q: Quit dashboard
# r: Refresh data
```

**Shows**: - Service health status (orchestrator, retriever, workers) -
Real-time performance metrics - Resource utilization (CPU, memory,
GPU) - Queue depths and job processing rates - Error counts and system
alerts

# ## `fluxibri self-check` - Service Health Verification

**Purpose**: Verify all services are healthy and responsive

``` bash
# Basic health check
fluxibri self-check

# With web research validation
fluxibri self-check --web-research

# With detailed output
fluxibri self-check --verbose
```

**Checks**: - gRPC service connectivity (orchestrator:9000,
retriever:9001) - Redis connectivity and responsiveness - Worker
registration and heartbeat status - Model loading and inference
readiness - Optional: Web research service availability

**Expected Output**:

    ✅ Orchestrator: Responsive on :9000
    ✅ Redis: Connected, ping 1ms
    ✅ Micro Worker: Model loaded, 7B parameters
    ✅ Pico Worker: Model loaded, 3B parameters
    ✅ Warp-Core: Index ready, 1.2K vectors

# # Log Inspection Commands

# ## Docker Container Logs

**Standard pattern for checking service logs**:

``` bash
# Check specific service logs
docker logs <service_name>

# Follow logs in real-time
docker logs -f <service_name>

# Show last N lines
docker logs --tail 50 <service_name>

# Include timestamps
docker logs -t <service_name>
```

**Common Services**: - `orchestrator`: Main coordination service logs -
`worker_micro`: Micro worker processing logs - `worker_pico`: Pico
worker processing logs - `worker_small`: Small worker processing logs -
`retriever`: Vector retrieval service logs - `latentreasoner`: Latent
reasoning service logs

# ## Advanced Log Analysis

``` bash
# Filter logs for specific patterns
docker logs <service> 2>&1 | grep -E "(ERROR|WARN|RegisterNode|Heartbeat)"

# Monitor multiple services
docker logs -f orchestrator & docker logs -f worker_micro

# Extract performance metrics from logs
docker logs <service> | grep -o '"latency_ms":[0-9]*' | sort -n
```

# # Queue Management Commands

# ## Redis Queue Inspection

``` bash
# Check queue lengths
redis-cli LLEN job_queue:micro
redis-cli LLEN job_queue:pico
redis-cli LLEN job_queue:small

# View pending jobs
redis-cli LRANGE job_queue:micro 0 10

# Monitor queue depth over time
watch 'redis-cli LLEN job_queue:micro; redis-cli LLEN job_queue:pico'
```

# # Performance Monitoring Commands

# ## System Resource Monitoring

``` bash
# Real-time system monitoring
htop

# Docker container stats
docker stats

# Network connections
ss -tuln | grep :900

# Disk usage
df -h
```

# ## Application Metrics

``` bash
# Prometheus metrics endpoint
curl http://localhost:9090/metrics

# Filter specific metrics
curl http://localhost:9090/metrics | grep worker_jobs

# Export metrics for analysis
curl http://localhost:9090/metrics > metrics_$(date +%Y%m%d_%H%M%S).txt
```

# # Troubleshooting Commands

# ## Network Connectivity

``` bash
# Test gRPC health endpoints
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
grpcurl -plaintext localhost:9001 grpc.health.v1.Health/Check

# Check service ports
netstat -tln | grep :900
ss -tln | grep :900
```

# ## Service Dependencies

``` bash
# Verify Redis connectivity
redis-cli ping

# Check Docker network
docker network ls
docker network inspect fluxibri_net

# Verify DNS resolution
nslookup orchestrator
nslookup retriever
```

# # Development and Testing Commands

# ## Build and Test

``` bash
# Build all components
make build

# Run tests
make test

# Build with race detection
make build-race

# Clean build artifacts
make clean
```

# ## Environment Management

``` bash
# Validate environment configuration
fluxibri doctor

# Check for missing dependencies
fluxibri doctor --fix

# View environment information
fluxibri env info
```

# # Production Operations

# ## Service Management

``` bash
# Restart all services
docker compose restart

# Restart specific service
docker compose restart orchestrator

# View service status
docker compose ps

# Stop all services
docker compose down
```

# ## Backup and Recovery

``` bash
# Create system backup
fluxibri backup create --output backup_$(date +%Y%m%d).tar.gz

# Verify backup integrity
fluxibri backup verify backup_*.tar.gz

# Restore from backup
fluxibri backup restore backup_20250101.tar.gz
```

------------------------------------------------------------------------

*For service-specific commands, see individual service documentation*
