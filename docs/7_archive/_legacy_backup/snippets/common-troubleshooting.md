# Common Troubleshooting Patterns

*Reusable troubleshooting procedures and diagnostic patterns*

# # Service Health Issues

# ## Services Not Starting

**Pattern**: Check service logs and dependencies

``` bash
# 1. Check if service containers are running
docker ps | grep <service_name>

# 2. Check service logs for errors
docker logs <service_name>

# 3. Verify dependencies are healthy
fluxibri self-check

# 4. Check resource constraints
docker stats <service_name>
```

**Common Solutions**: - Restart the service:
`docker compose restart <service_name>` - Check environment variables:
`fluxibri doctor` - Verify network connectivity:
`docker network inspect fluxibri_net`

# ## gRPC Connection Failures

**Pattern**: Test gRPC health endpoints

``` bash
# Test orchestrator connectivity
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# Test retriever connectivity
grpcurl -plaintext localhost:9001 grpc.health.v1.Health/Check

# Check service ports
netstat -tln | grep :900
```

**Common Issues**: - Port conflicts: Change ports in `.env` file - TLS
configuration: Set `*_INSECURE=1` for development - Network issues:
Check Docker network configuration

# # Performance Issues

# ## High Latency

**Pattern**: Monitor queue depths and worker utilization

``` bash
# Check Redis queue lengths
redis-cli LLEN job_queue:micro
redis-cli LLEN job_queue:pico
redis-cli LLEN job_queue:small

# Monitor worker status
fluxibri monitor

# Check system resources
htop
docker stats
```

**Common Solutions**: - Scale worker instances: Add more workers of
appropriate tiers - Optimize worker configuration: Adjust thread counts
and memory limits - Check for resource contention: Monitor CPU/memory
usage

# ## Memory Issues

**Pattern**: Monitor memory usage and garbage collection

``` bash
# Check container memory usage
docker stats --no-stream | grep MB

# Monitor garbage collection
curl http://localhost:9090/metrics | grep gc_duration

# Check for memory leaks
fluxibri monitor  # Look for memory panel
```

**Common Solutions**: - Increase memory limits: Adjust `*_MEMORY_GB`
settings - Optimize model parameters: Reduce context size if possible -
Restart services: Clear accumulated memory usage

# ## Queue Backlogs

**Pattern**: Monitor job queue depths and processing rates

``` bash
# Monitor queue lengths in real-time
watch 'redis-cli LLEN job_queue:micro; redis-cli LLEN job_queue:pico'

# Check worker processing rates
docker logs worker_micro 2>&1 | grep -c "job completed"

# Monitor orchestrator job distribution
docker logs orchestrator 2>&1 | grep "selected worker"
```

**Common Solutions**: - Add more workers: Scale horizontally - Optimize
worker performance: Increase thread counts - Check for stuck jobs:
Monitor for failed job patterns

# # Log Analysis Patterns

# ## Error Pattern Detection

``` bash
# Find recent errors across all services
docker ps -q | xargs -I {} docker logs {} 2>&1 | grep -E "(ERROR|WARN|FATAL)" | tail -20

# Monitor specific error types
docker logs <service> 2>&1 | grep -i "connection refused"
docker logs <service> 2>&1 | grep -i "timeout"
docker logs <service> 2>&1 | grep -i "out of memory"
```

# ## Performance Log Analysis

``` bash
# Extract latency metrics from logs
docker logs <service> | grep -o '"latency_ms":[0-9]*' | sort -n

# Monitor job completion rates
docker logs worker_micro | grep "job completed" | wc -l

# Track error rates over time
docker logs <service> 2>&1 | grep ERROR | cut -d' ' -f1-3
```

# # Network and Connectivity Issues

# ## Host-to-Docker Connectivity Issues

**Pattern**: Host tools fail to connect to services running in Docker

**Symptom**: `./fluxibri up` hangs at "Waiting for Warp-Core index" or
logs show:

    dial tcp 127.0.0.1:8125: connect: connection refused
    warp build skipped (embedding service unavailable)

**Root Cause**: Host tools (like context_builder, CLI) tried to connect
using Docker service names (e.g., `embed_server:8125`) instead of
`localhost` with port mappings.

**Solution**:

``` bash
# 1. Identify which tool is failing (check logs)
ls -lt logs/context_ingest_*.log | head -1

# 2. Add to .env.local (for host tools):
cat >> .env.local << 'EOF'
# Host tools must use localhost, not Docker service names
EMBED_GRPC_ADDR=localhost:8125
EMBED_INSECURE=1
EOF

# 3. Verify port mapping exists
docker ps | grep embed_server | grep "0.0.0.0:8125->8125"

# 4. Test connection
nc -zv localhost 8125

# 5. Rebuild and restart
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri up
```

**Verification**: Check `logs/context_ingest_*.log` for:

``` json
{"msg":"✅ gRPC connection established to localhost:8125"}
{"msg":"warp index written to context_builder/llama_index.warp.gob"}
```

**Key Pattern**: - **Host tools** (.env.local): Use `localhost:<port>`
(e.g., `localhost:8125`, `localhost:6379`) - **Docker containers**
(docker-compose.yml): Use `<service>:<port>` (e.g., `embed_server:8125`,
`redis:6379`)

**See Also**: - `.env.example` EMBED_GRPC_ADDR section - `AGENTS.md` →
Docker Service Networking (CRITICAL) - Similar pattern for Redis:
`REDIS_URL=redis://localhost:6379/0` (host) vs `redis://redis:6379/0`
(container)

# ## DNS Resolution Problems

``` bash
# Test DNS resolution
nslookup orchestrator
nslookup retriever
nslookup redis

# Check Docker DNS
docker exec <container> nslookup orchestrator

# Verify /etc/hosts
docker exec <container> cat /etc/hosts
```

# ## Port Conflicts

``` bash
# Check port usage
netstat -tln | grep :900
ss -tln | grep :900

# Find processes using ports
lsof -i :9000
lsof -i :9001

# Common port conflict solutions
# - Change ORCHESTRATOR_GRPC_PORT in .env
# - Stop conflicting services
# - Use different ports for different environments
```

# # Configuration Issues

# ## Environment Variable Problems

``` bash
# Validate environment configuration
fluxibri doctor

# Check for missing required variables
fluxibri env info

# Verify variable substitution
env | grep FLUXIBRI
env | grep REDIS
```

# ## File Permission Issues

``` bash
# Check file permissions
ls -la .env*
ls -la models/
ls -la logs/

# Fix common permission issues
chmod 644 .env*
chmod 755 scripts/
mkdir -p logs/ models/
```

# # Database and Storage Issues

# ## Redis Connection Problems

``` bash
# Test Redis connectivity
redis-cli ping

# Check Redis logs
docker logs redis

# Verify Redis configuration
redis-cli INFO server
```

# ## Storage Space Issues

``` bash
# Check disk usage
df -h

# Monitor Docker storage
docker system df

# Clean up unused resources
docker system prune
docker volume prune
```

# # Development and Testing Issues

# ## Build Failures

``` bash
# Check build logs
tail -f logs/fluxi.log | grep -i error

# Verify dependencies
fluxibri doctor --fix

# Check Go environment
go version
go env GOPATH GOROOT
```

# ## Test Failures

``` bash
# Run specific test categories
make test-unit
make test-integration

# Debug failing tests
go test -v ./pkg/<package> -run TestSpecific

# Check test environment
fluxibri env info
```

# # Common Error Messages and Solutions

# ## "Connection refused"

**Causes**: - Service not running: `docker ps | grep <service>` - Wrong
port: Check `.env` file settings - Network issues:
`docker network inspect fluxibri_net` - **Host-to-Docker mismatch**:
Host tool using Docker service name instead of `localhost` (COMMON)

**Solutions**: - Start required services:
`docker compose up -d <service>` - Check port configuration: Verify
`*_PORT` variables - Test connectivity: `telnet localhost <port>` -
**For host tools**: Add to `.env.local`: -
`EMBED_GRPC_ADDR=localhost:8125` (not `embed_server:8125`) -
`REDIS_URL=redis://localhost:6379/0` (not `redis://redis:6379/0`) - See
"Host-to-Docker Connectivity Issues" section above for complete guide

# ## "Out of memory"

**Causes**: - Insufficient memory limits: Check `*_MEMORY_GB` settings -
Memory leaks: Monitor garbage collection - Resource contention: Check
`docker stats`

**Solutions**: - Increase memory limits: Adjust `*_MEMORY_GB` in
`.env` - Restart services: Clear accumulated memory - Optimize
configuration: Reduce thread counts if needed

# ## "Model loading failed"

**Causes**: - Missing model files: Check `models/` directory - Wrong
model path: Verify `*_MODEL_PATH` settings - Insufficient disk space:
Check `df -h`

**Solutions**: - Download required models: `fluxibri download-models` -
Check model paths: Verify `*_MODEL_PATH` in `.env` - Free up disk space:
Clean unused Docker resources

# # Emergency Procedures

# ## Service Recovery

``` bash
# 1. Stop all services
docker compose down

# 2. Clean up resources
docker system prune -f

# 3. Restart core services
docker compose up -d redis orchestrator

# 4. Verify health
fluxibri self-check

# 5. Start remaining services
docker compose up -d
```

# ## Data Recovery

``` bash
# 1. Backup current state
cp -r redis_data redis_data_backup_$(date +%Y%m%d_%H%M%S)

# 2. Restore from backup
# Stop services
docker compose down

# Restore data
rm -rf redis_data
cp -r redis_data_backup_<timestamp> redis_data

# Restart services
docker compose up -d
```

# # Prevention Best Practices

# ## Regular Health Checks

``` bash
# Daily health monitoring
*/15 * * * * /path/to/fluxibri self-check

# Weekly full system check
0 2 * * 0 /path/to/fluxibri doctor --fix

# Monthly cleanup
0 3 1 * * docker system prune -f
```

# ## Log Rotation and Monitoring

``` bash
# Configure log rotation
docker logs <service> --tail 1000 > logs/<service>_recent.log

# Set up log monitoring
tail -f logs/fluxi.log | grep -E "(ERROR|WARN)"
```

# ## Resource Monitoring

``` bash
# Monitor resource usage
docker stats --no-stream > resource_usage_$(date +%Y%m%d_%H%M).txt

# Set up alerts for high resource usage
curl http://localhost:9090/metrics | grep -q "cpu_usage_percent.*[8-9][0-9]" && echo "High CPU usage detected"
```

------------------------------------------------------------------------

*For service-specific troubleshooting, see individual service
documentation*
