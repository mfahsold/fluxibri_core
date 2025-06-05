# Manuelle Smoke-Tests

Die folgenden Befehle prüfen die wichtigsten Komponenten ohne komplette Test-Suite.

```bash
# 1. Umgebung vorbereiten
poetry install
poetry run build-proto

# 2. Services gemeinsam starten
poetry run llm_local dev-up

# 3. gRPC-Health pruefen (grpcurl ueber brew oder apt installieren)
grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check

# 4. Prompt kurz testen
poetry run python -m llm_local.prompt_composer.cli "Hallo Welt"

# 5. Worker einzeln
poetry run python -m llm_local.llm_service.worker_small
poetry run python -m llm_local.llm_service.worker_big

# 6. Context Builder
poetry run python - <<'PY'
from llm_local.context_builder.llama_index_builder import LlamaIndexBuilder
print(LlamaIndexBuilder().query("Testfrage", top_k=1))
PY

# 7. Energie-Manager
poetry run python - <<'PY'
from llm_local.energy.manager import get_energy_status
print(get_energy_status())
PY

# 8. Prometheus Exporter
poetry run python - <<'PY'
from llm_local.orchestrator.prom_exporter import start_prometheus_exporter
start_prometheus_exporter(8000)
PY
curl -s http://localhost:8000/metrics
```

