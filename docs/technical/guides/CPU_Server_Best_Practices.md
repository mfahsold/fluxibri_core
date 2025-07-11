---
title: CPU Server Best Practices
summary: Logging, monitoring and smoke testing guidelines for CPU-only nodes
updated: 2026-10-10
---

*A hummingbird hovers over quiet chips, ensuring every flutter is recorded.*

This note distills key steps when running Fluxibri on CPU-based hardware.

## Logging

Structured logs keep the flock visible even when many requests flutter at once. Fluxibri ships with a zap logger but Go's new `slog` package works as well. Recommended fields:

- `request_id` – correlates log lines across services
- `component` – `orchestrator`, `worker`, `retriever` and so on
- `duration_ms` – time spent per RPC call
- `status` – gRPC status code or HTTP status

Example using `slog`:

```go
log := slog.New(slog.NewJSONHandler(os.Stdout))
log.Info("request processed", "request_id", id, "component", "orchestrator", "duration_ms", d.Milliseconds())
```

Rotate `logs/fluxi.log` regularly or forward to Loki via `docker-compose.logging.yml`. Keep `LOG_LEVEL=INFO` for normal runs and raise to `DEBUG` only while investigating issues.

## Monitoring

Prometheus scrapes all services when `PROM_PORT` is set. Import `infra/monitoring/fluxibri_workers_dashboard.json` and `infra/monitoring/fluxibri_orchestrator_dashboard.json` in Grafana.

A tiny `HealthCollector` can expose additional metrics:

```go
// HealthCollector reports worker status once per minute.
type HealthCollector struct {
    reg *noderegistry.NodeRegistry
}
func (h *HealthCollector) Describe(ch chan<- *prometheus.Desc) {}
func (h *HealthCollector) Collect(ch chan<- prometheus.Metric) {
    count := len(h.reg.ActiveSince(time.Minute))
    ch <- prometheus.MustNewConstMetric(
        prometheus.NewDesc("fluxi_active_workers", nil, nil, nil),
        prometheus.GaugeValue, float64(count),
    )
}
```

Register the collector with Prometheus to track healthy nodes.

## Smoke Tests

Run `scripts/run_smoke_tests.sh` after each build to verify prompt flow and service health. Set `RUN_SMOKE_TESTS=1` before `fluxibri devstack` to trigger the same checks automatically. Monitor CPU load with `htop` during the tests to catch overload early.

---
Takeaway: Structured logging and lightweight monitoring keep the CPU-based flock responsive.
