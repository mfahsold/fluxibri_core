---
title: Monitoring
summary: Export Prometheus metrics, load the sample Grafana dashboards and enable basic alerting.
updated: 2025-10-04
---

# Monitoring

Tiny pulses reveal the hummingbird's heartbeat. Each Fluxibri component exposes Prometheus metrics so you can watch your cluster flutter in real time.

## Exporter setup

Set `PROM_PORT` for every process. The orchestrator and all workers expose metrics with the Prometheus Go client library. When the variable is present each binary starts an HTTP server on `http://localhost:$PROM_PORT/metrics`. The API bridge and doc server now do the same so dashboards can track external requests.
Set the port to `0` for an ephemeral assignment. The exporter is idempotent, so repeated `metrics.Start(":0", nil)` calls during tests won't conflict. The `fluxibri up` helper now assigns free ports automatically, so manual configuration is only required when launching the services individually.
Call `metrics.Stop()` to gracefully shut down the exporter when your service exits or when tests finish.

## Compose stack

Spin up Prometheus, Grafana and Loki with `docker compose -f docker-compose.monitoring.yml up -d`.
The stack mounts `prometheus.yml` and the dashboard JSON files under
`infra/monitoring/`. Point your browser to `http://localhost:3000` and log in with
the default `admin`/`admin` credentials. Prometheus listens on port `9090` while
Loki exposes its API on `3100`.

```yaml
services:
  prometheus:
    image: prom/prometheus:v2.52.0
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml:ro
    ports:
      - "9090:9090"
  grafana:
    image: grafana/grafana:10.2.3
    ports:
      - "3000:3000"
    depends_on:
      - prometheus
  loki:
    image: grafana/loki:2.9.0
    command: -config.file=/etc/loki/local-config.yaml
    ports:
      - "3100:3100"
```

## Grafana dashboard

Import `infra/monitoring/fluxibri_workers_dashboard.json` for worker metrics,
`infra/monitoring/fluxibri_orchestrator_dashboard.json` for scheduling statistics
and `infra/monitoring/fluxibri_scheduler_dashboard.json` for task runtimes.
`infra/monitoring/fluxibri_health_dashboard.json` combines the `health_status`
gauge with the most common worker graphs so you can glance at node health in one
place.

## Prometheus rules

Prometheus loads alert rules via the `rule_files` option. Add the energy alert file to your configuration so sudden power spikes trigger a warning:

```yaml
rule_files:
  - infra/monitoring/energy.rules.yml
```

Reload Prometheus after saving the change to activate the `UnexpectedEnergyUsageRise` alert.

## Memvid metrics

Memvid delta compactions now emit `memvid_compactions_total`. Track this counter alongside the existing `memvid_operation_duration_seconds{operation="compact"}` histogram to spot stores that churn too often. Production dashboards plot the counter as a rate per hour so unexpected spikes flag aggressive fragment rotation or failing compactions.

Latent panel persistence also exposes fresh signals:

- `latent_panel_evicted_persist_total` counts successfully persisted panel snapshots.
- `latent_panel_persist_duration_seconds` / `latent_panel_hydrate_duration_seconds` track Redis round-trip time for persisting/hydrating panels.
- `latent_panel_hydrate_total` shows how often cold cache misses restored a session from Redis.

## Structured logging

Enable JSON output across all services when shipping logs to Loki or similar collectors:

```bash
LOG_FORMAT=json ./worker_big
```

Every binary checks `LOG_FORMAT` during startup and switches the encoder accordingly.

## Health dashboard

The collector in `pkg/healthdash` keeps tabs on all nodes. A gentle call to
`grpc.health.v1.Health/Check` every few seconds updates the `health_status`
metric for each orchestrator and worker. Import
`infra/monitoring/fluxibri_health_dashboard.json` to view these gauges alongside
the worker metrics.

## Conky and FluxiDesk

 *A tiny status bar beats in harmony with your dashboards.* Conky renders CPU and
network stats locally and writes them to `/tmp/fluxi_metrics.json`. The new
`conky_exporter` binary reads this file and exposes it via `/metrics` so
Prometheus can scrape the values directly. Set `CONKY_METRICS_FILE` if the
path differs from `/tmp/fluxi_metrics.json`. The FluxiDesk desktop client adds a
**Monitor** tab that embeds these dashboards for offline use. Adjust `GRAFANA_URL` when Grafana runs elsewhere.

---
Takeaway: use the provided dashboards to track worker throughput and orchestrator scheduling at a glance while Conky and FluxiDesk keep metrics close at hand.
