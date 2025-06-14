---
title: Manual Smoke Tests
summary: Quick commands to verify basic functions.
updated: 2025-06-06
---

# Manual Smoke Tests

You can run the sequence below manually or execute `scripts/run_smoke_tests.sh` to automate it. The steps verify the most important components without running the full test suite.
These checks run entirely on the host. No container images are needed because `scripts/dev_startup.sh` uses `go run` and Poetry to launch the services.
It stops with an error when either command is missing.

```bash
# 1. Prepare environment
poetry install
poetry run python scripts/gen_proto.py  # required once after cloning
# These stubs let the Python smoke tests talk to the Go-based orchestrator.

# 2. Start services with the helper script
bash scripts/dev_startup.sh

# confirm docs_index.json exists
ls -l docs_index.json

# 3. Check gRPC health (install grpcurl via brew or apt)
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# 4. Quick prompt test
poetry run python -m fluxibri.prompt_composer.cli "Hallo Welt"

# 5. Individual worker
go run ./cmd/worker_small
poetry run python -m fluxibri.llm_service.worker_big

# 6. Context Builder
poetry run python - <<'PY'
from fluxibri.context_builder.llama_index_builder import LlamaIndexBuilder
print(LlamaIndexBuilder().query("Testfrage", top_k=1))
PY

# 7. Energy manager
go run ./cmd/energy_manager

# 8. Prometheus exporter
poetry run python - <<'PY'
from fluxibri.orchestrator.prom_exporter import start_prometheus_exporter
start_prometheus_exporter(8000)
PY

curl -s http://localhost:8000/metrics
# 9. Chaos Monkey (optional)
cp infra/chaos-monkey.* /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now chaos-monkey.timer
# or add infra/chaos-monkey.cron to /etc/cron.d/
```

