---
title: Manual Smoke Tests
summary: Quick commands to verify basic functions.
updated: 2025-06-06
---

# Manual Smoke Tests

You can run the sequence below manually or execute `scripts/run_smoke_tests.sh` to automate it. The steps verify the most important components without running the full test suite.
These checks run entirely on the host. No container images are needed because `scripts/dev_startup.sh` uses `go run` to launch the services.

```bash
# 1. Start services with the helper script
bash scripts/dev_startup.sh

# confirm docs_index.json exists
ls -l docs_index.json

# 3. Check gRPC health (install grpcurl via brew or apt)
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# 4. Quick prompt test
go run ./cmd/fluxibri prompt "Hallo Welt"

# 5. Individual worker
go run ./cmd/worker_small
go run ./cmd/worker_big

# 6. Context Builder
go run ./cmd/context_builder --query "Testfrage" --top-k 1

# 7. Energy manager
go run ./cmd/energy_manager

# 8. Prometheus exporter
go run ./cmd/fluxibri prom-exporter --port 8000

curl -s http://localhost:8000/metrics
# 9. Chaos Monkey (optional)
cp infra/chaos-monkey.* /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now chaos-monkey.timer
# or add infra/chaos-monkey.cron to /etc/cron.d/
```

