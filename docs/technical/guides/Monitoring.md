---
title: Monitoring
summary: Export Prometheus metrics, load the sample Grafana dashboards and enable basic alerting.
updated: 2025-07-12
---

# Monitoring

Tiny pulses reveal the hummingbird's heartbeat. Each Fluxibri component exposes Prometheus metrics so you can watch your cluster flutter in real time.

## Exporter setup

Set `PROM_PORT` for every process. The orchestrator and all workers expose metrics with the Prometheus Go client library. When the variable is present each binary starts an HTTP server on `http://localhost:$PROM_PORT/metrics`. The API bridge and doc server now do the same so dashboards can track external requests.
The `fluxibri dev-up` helper now assigns free ports automatically, so manual configuration is only required when launching the services individually.

## Compose stack

Spin up Prometheus and Grafana with `docker compose -f docker-compose.monitoring.yml up -d`.
The stack mounts `prometheus.yml` and the dashboard JSON files under
`infra/monitoring/`. Point your browser to `http://localhost:3000` and log in with
the default `admin`/`admin` credentials. Prometheus listens on port `9090`.

## Grafana dashboard

Import `infra/monitoring/fluxibri_workers_dashboard.json` for worker metrics,
`infra/monitoring/fluxibri_orchestrator_dashboard.json` for scheduling statistics
and `infra/monitoring/fluxibri_scheduler_dashboard.json` for task runtimes.

## Prometheus rules

Prometheus loads alert rules via the `rule_files` option. Add the energy alert file to your configuration so sudden power spikes trigger a warning:

```yaml
rule_files:
  - infra/monitoring/energy.rules.yml
```

Reload Prometheus after saving the change to activate the `UnexpectedEnergyUsageRise` alert.

## Conky and FluxiDesk

*A tiny status bar beats in harmony with your dashboards.* Conky renders CPU and
network stats locally and writes them to `/tmp/fluxi_metrics.json`. Point the
Prometheus textfile collector at this path so Grafana can display the same
numbers. The FluxiDesk desktop client adds a **Monitor** tab that embeds these
dashboards for offline use.

---
Takeaway: use the provided dashboards to track worker throughput and orchestrator scheduling at a glance while Conky and FluxiDesk keep metrics close at hand.
