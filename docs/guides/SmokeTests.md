---
title: Manuelle Smoke-Tests
summary: Schnelle Befehle zum Überprüfen der Grundfunktionen.
updated: 2025-06-06
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.
# Manuelle Smoke-Tests

Die folgenden Befehle prüfen die wichtigsten Komponenten ohne komplette Test-Suite.

```bash
# 1. Umgebung vorbereiten
poetry install
poetry run build-proto

# 2. Services gemeinsam starten
poetry run fluxibri dev-up

# 3. gRPC-Health pruefen (grpcurl ueber brew oder apt installieren)
grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check

# 4. Prompt kurz testen
poetry run python -m fluxibri.prompt_composer.cli "Hallo Welt"

# 5. Worker einzeln
poetry run python -m fluxibri.llm_service.worker_small
poetry run python -m fluxibri.llm_service.worker_big

# 6. Context Builder
poetry run python - <<'PY'
from fluxibri.context_builder.llama_index_builder import LlamaIndexBuilder
print(LlamaIndexBuilder().query("Testfrage", top_k=1))
PY

# 7. Energie-Manager
poetry run python - <<'PY'
from fluxibri.energy.manager import get_energy_status
print(get_energy_status())
PY

# 8. Prometheus Exporter
poetry run python - <<'PY'
from fluxibri.orchestrator.prom_exporter import start_prometheus_exporter
start_prometheus_exporter(8000)
PY
curl -s http://localhost:8000/metrics
```

