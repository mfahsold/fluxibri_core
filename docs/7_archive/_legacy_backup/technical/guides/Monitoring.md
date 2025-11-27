---
title: "Monitoring"
summary: Prometheus exporters, Grafana provisioning, and dashboards for the Fluxibri stack
updated: 2025-11-04
---

Fluxibri ships first-class observability: every service exposes a Prometheus endpoint, the Docker stack includes Prometheus, Grafana, and exporters, and dashboards are provisioned automatically. Follow the steps below to keep the control plane, inference services, and infrastructure in view.

## Exporter Setup

- Set `PROM_PORT` per process. Each binary calls `metrics.Start(":"+config.PrometheusPort(), nil)` and binds the HTTP exporter to that port. The Docker Compose file assigns dedicated ports (`orchestrator:9600`, `api_server:9601`, `retriever:9602`, `latentreasoner:9603`, `embed_server:9604`, `status_api:9605`, `mcp_gateway:9606`).  
- Leave tests at `PROM_PORT=0` to request an ephemeral port; the exporter is idempotent so repeated calls do not collide.  
- On shutdown, every service invokes `metrics.Stop()` to drain the HTTP server gracefully. This keeps Prometheus from reporting stale series during restarts.

## Docker Compose Profile

Enable the monitoring stack with the dedicated profile:

```bash
docker compose --profile monitoring up -d prometheus grafana redis-exporter
```

The `prometheus` service mounts `deploy/configs/prometheus.yml` and the energy alert rules. `redis-exporter` publishes Redis health, while Grafana runs on `${GRAFANA_HOST_PORT:-3001}`. Tune credentials through `.env` (`GRAFANA_ADMIN_USER`, `GRAFANA_ADMIN_PASSWORD`) so the first login does not rely on defaults.

## Grafana Provisioning

Grafana best practices (see Grafana Docs → Administration → Provisioning, November 2025) recommend provisioning data sources and dashboards via `/etc/grafana/provisioning`. We follow that guidance:

- `deploy/grafana/provisioning/datasources/prometheus.yaml` defines a default Prometheus data source (`uid: fluxibri-prom`).  
- `deploy/grafana/provisioning/dashboards/fluxibri.yaml` watches `/var/lib/grafana/dashboards` and refreshes every 30 seconds.  
- Dashboards are stored in `deploy/dashboards/`. Grafana loads them automatically when the container starts.

## Cluster Dashboard

`deploy/dashboards/fluxibri_cluster_overview.json` is the canonical “single pane” for all services. It includes:

- Service availability (`up` metric) with one line per service.  
- CPU seconds, RSS memory, and goroutine counts filtered by the `$service` template variable.  
- Orchestrator job throughput and Redis exporter health.  
- A refresh interval of 30 seconds to balance latency vs. load.

After `docker compose --profile monitoring up`, open `http://localhost:${GRAFANA_HOST_PORT:-3001}` and log in with your configured admin credentials. The dashboard appears under the **Fluxibri** folder.

## Prometheus Configuration

`deploy/configs/prometheus.yml` scrapes every service with explicit `service` labels so dashboards and alerts can group by role:

```yaml
scrape_configs:
  - job_name: "orchestrator"
    static_configs:
      - targets: ["orchestrator:9600"]
        labels:
          service: "orchestrator"
          component: "control-plane"
```

The configuration also scrapes `redis-exporter:9121` and `prometheus:9090`. Alert rules live in `/etc/prometheus/rules/energy.rules.yml`, mounted from `infra/monitoring/energy.rules.yml`.

## Legacy Dashboards

Older dashboards in `infra/monitoring/*.json` are kept for reference but considered archived. The new Grafana provisioning path replaces manual imports of `fluxibri_workers_dashboard.json`, `fluxibri_orchestrator_dashboard.json`, and `fluxibri_health_dashboard.json`.

## Advanced Metrics

- `memvid_compactions_total` and `memvid_operation_duration_seconds{operation="compact"}` continue to highlight vector-store churn. Review them when troubleshooting retrieval skew.  
- Latent reasoning emits panel persistence metrics (`latent_panel_persist_duration_seconds`, `latent_panel_hydrate_total`) for debugging Warp-Core integration.  
- Structured logging can still ship to Loki: set `LOG_FORMAT=json` for services where log aggregation matters.

## Desktop & Auxiliary Views

The Conky exporter (`cmd/conky_exporter`) exposes `/metrics` for lightweight host monitoring. FluxiDesk embeds the Grafana dashboards; set `GRAFANA_URL` in the desktop client if Grafana runs on a remote host.
