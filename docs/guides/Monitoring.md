---
title: Monitoring
summary: Export Prometheus metrics and load the sample Grafana dashboard.
updated: 2025-09-01
---

# Monitoring

Tiny pulses reveal the hummingbird's heartbeat. Each Fluxibri component exposes Prometheus metrics so you can watch your cluster flutter in real time.

## Exporter setup

Set `PROM_PORT` for every process. The orchestrator and all workers start an HTTP server on `http://localhost:$PROM_PORT/metrics` using the Prometheus Go client. Pick different ports when running multiple services on the same host.

## Grafana dashboard

Import `infra/monitoring/fluxibri_workers_dashboard.json` in Grafana to get a quick overview of processed jobs and average job duration per worker.

---
Takeaway: use the provided dashboard to track worker throughput and spot slow jobs at a glance.
