---
title: "Deployment Configuration Files"
summary: Centralized configuration for Redis, Prometheus, and Promtail services
updated: 2025-10-01
---

# Deployment Configuration Files

This directory contains service configuration files used by the Fluxibri deployment stack.

## Files

### `redis.conf`
**Purpose:** Redis configuration for both Docker Compose and bare-metal deployments.

**Used by:**
- `deploy/compose/docker-compose.yml` (Redis service, profiles: controller, single)
- `fluxibri up` command (bare-metal Redis container)

**Key settings:**
```conf
# Data persistence
dir /data
appendonly yes
save 900 1
save 300 10
save 60 10000

# Memory management
maxmemory 2gb
maxmemory-policy allkeys-lru

# Security (password set via REDIS_PASSWORD env var)
# requirepass <password>  # Added dynamically by compose

# Performance
tcp-backlog 511
timeout 0
```

**Customization:**
- Set `REDIS_CONF=/path/to/custom.conf` to override
- Must use absolute path or prefix with `./` for Docker volume mounts
- See [Redis Configuration Guide](../../docs/technical/guides/Redis_Configuration.md)

---

### `prometheus.yml`
**Purpose:** Prometheus monitoring configuration.

**Used by:**
- `deploy/compose/docker-compose.yml` (Prometheus service, profile: monitoring)

**Key features:**
- Scrapes Fluxibri services (orchestrator, workers, retriever)
- 15s scrape interval
- 30-day data retention (configured in compose command args)
- Load recording/alerting rules from `infra/monitoring/`

**Monitored endpoints:**
```yaml
scrape_configs:
  - job_name: 'orchestrator'
    static_configs:
      - targets: ['orchestrator:9090']
  - job_name: 'worker_small'
    static_configs:
      - targets: ['worker_small:9091']
  - job_name: 'retriever'
    static_configs:
      - targets: ['retriever:9092']
```

**Customization:**
- Edit scrape configs to add new services
- Adjust `scrape_interval` and `evaluation_interval` for performance
- Add recording/alerting rules in `infra/monitoring/*.yml`
- See [Monitoring Guide](../../docs/technical/guides/Monitoring.md)

---

### `promtail-config.yml`
**Purpose:** Promtail log aggregation configuration for Loki.

**Used by:**
- `deploy/compose/docker-compose.yml` (Promtail service, profile: logging)

**Key features:**
- Scrapes logs from `logs/` directory
- Forwards to Loki on port 3100
- Extracts labels from log paths

**Log paths:**
```yaml
scrape_configs:
  - job_name: 'fluxibri'
    static_configs:
      - targets: ['localhost']
        labels:
          job: 'fluxibri'
          __path__: '/var/log/fluxibri/*.log'
```

**Customization:**
- Update `__path__` pattern to match your log locations
- Add additional scrape configs for new services
- Configure log filtering/parsing pipelines
- See [Logging Guide](../../docs/technical/guides/Logging.md)

---

## Usage

### Docker Compose

All configs are automatically mounted when using profiles:

```bash
cd deploy/compose

# Start with monitoring
docker compose --profile monitoring up -d

# Start with logging
docker compose --profile logging up -d

# Full stack with observability
docker compose --profile single --profile monitoring --profile logging up -d
```

### Bare-Metal

The `fluxibri up` command uses these configs by default:

```bash
# Uses deploy/configs/redis.conf
./fluxibri up

# Override with custom config
REDIS_CONF=./my-redis.conf ./fluxibri up
```

### Configuration Overrides

Use environment variables to customize without editing files:

```bash
# Prometheus port
PROMETHEUS_PORT=9091 docker compose --profile monitoring up -d

# Grafana admin password
GRAFANA_ADMIN_PASSWORD=secure123 docker compose --profile monitoring up -d

# Loki port
LOKI_PORT=3101 docker compose --profile logging up -d
```

## File Organization History

**Phase 2C (2025-10-01):** Moved configs from project root to `deploy/configs/` for better organization:
- `redis.conf` → `deploy/configs/redis.conf`
- `prometheus.yml` → `deploy/configs/prometheus.yml`
- `promtail-config.yml` → `deploy/configs/promtail-config.yml`

Volume mount paths in `deploy/compose/docker-compose.yml` updated accordingly.

## Related Documentation

- [Docker Compose Migration Guide](../../docs/technical/guides/Docker_Compose_Migration.md)
- [Redis Configuration](../../docs/technical/guides/Redis_Configuration.md)
- [Monitoring Guide](../../docs/technical/guides/Monitoring.md)
- [Logging Guide](../../docs/technical/guides/Logging.md)
- [Common Commands](../../docs/technical/guides/CommonCommands.md)

## See Also

- `infra/monitoring/` - Prometheus recording/alerting rules
- `deploy/compose/docker-compose.yml` - Main stack configuration
- `logs/` - Application log directory (mounted by Promtail)
