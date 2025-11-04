---
title: "Deployment Configuration Files"
summary: Centralized configuration for Redis, Prometheus, and Promtail services
updated: 2025-11-04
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
**Purpose:** Prometheus monitoring configuration (monitoring profile).

**Key features:**
- Scrapes every Fluxibri service via static configs that label each target (e.g., `service=orchestrator`, `service=api_server`).
- Default cadence: `scrape_interval` and `evaluation_interval` set to 15 seconds.
- Includes infrastructure exporters (`redis-exporter:9121`) and Prometheus self-scrape.
- Alert rules are loaded from `/etc/prometheus/rules/energy.rules.yml` (mounted from `infra/monitoring/energy.rules.yml`).

**Example snippet:**
```yaml
- job_name: "api_server"
  static_configs:
    - targets: ["api_server:9601"]
      labels:
        service: "api_server"
        component: "ingress"
```

**Customization:**
- Add new services by extending the `static_configs` list with the service name and metrics port.
- Adjust retention (`PROMETHEUS_RETENTION`) or host port (`PROMETHEUS_HOST_PORT`) via environment variables before launching the monitoring profile.
- See the [Monitoring Guide](../../docs/technical/guides/Monitoring.md) for dashboard integration.

### Grafana provisioning
Provisioning files live under `deploy/grafana/provisioning/`:

- `datasources/prometheus.yaml` registers the Prometheus data source (`uid: fluxibri-prom`).
- `dashboards/fluxibri.yaml` watches `/var/lib/grafana/dashboards` and refreshes every 30 seconds.

The Docker Compose monitoring profile mounts both directories so dashboards such as `deploy/dashboards/fluxibri_cluster_overview.json` load automatically on startup.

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

# Automation (n8n + Postgres)
docker compose --profile automation up -d n8n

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
