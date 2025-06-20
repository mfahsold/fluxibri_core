---
title: Monitoring
summary: Export Prometheus metrics and load the sample Grafana dashboards.
updated: 2025-09-05
---

# Monitoring

Tiny pulses reveal the hummingbird's heartbeat. Each Fluxibri component exposes Prometheus metrics so you can watch your cluster flutter in real time.

## Exporter setup

Set `PROM_PORT` for every process. The orchestrator and all workers expose metrics with the Prometheus Go client library. When the variable is present each binary starts an HTTP server on `http://localhost:$PROM_PORT/metrics`. Pick different ports when running multiple services on the same host.

## Grafana dashboard

Import `infra/monitoring/fluxibri_workers_dashboard.json` for worker metrics and `infra/monitoring/fluxibri_orchestrator_dashboard.json` for scheduling statistics.

---
Takeaway: use the provided dashboards to track worker throughput and orchestrator scheduling at a glance.
