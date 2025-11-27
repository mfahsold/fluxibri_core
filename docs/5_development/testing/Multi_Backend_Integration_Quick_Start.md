# 🧪 Multi-Backend Integration Tests - Quick Start

# # TL;DR

``` bash
# 1. Start stack
./fluxibri up --quick

# 2. Run automated tests
./scripts/tests/run_multibackend_integration.sh

# 3. Check results
less logs/multibackend_integration_*.log
```

# # Was wird getestet?

# ## ✅ Test 1: Backend Selection Heuristics

Validiert die Komplexitätslogik: - ✓ Kurze Queries → CPU - ✓
"Explain/Analyze" Keywords → GPU - ✓ Lange Queries (\>500 Zeichen) → GPU

**Beispiel-Output:**

    Query: Explain how quantum computing works
    Selected: vllm_gpu (CUDA)
    ✅ PASSED

# ## ✅ Test 2: Streaming Generation

Testet SSE-Streaming: - ✓ llama.cpp: Baseline CPU streaming - ✓ vLLM:
GPU-accelerated streaming

**Beispiel-Output:**

    🌊 Testing streaming with backend: vllm_gpu
    📋 Query: Count from 1 to 10.
    📡 Streaming chunks:
       Chunk 1: "1" (done=false)
       Chunk 2: ", 2" (done=false)
       ...
    ✅ Streaming completed: 10 chunks in 1.2s

# ## ✅ Test 3: Full Integration

4 End-to-End Szenarien mit Output-Validierung:

1.  **Simple factual**: "What is 2+2?" → CPU, validiert "4" im Output
2.  **Medium enumeration**: "List 3 benefits..." → CPU, validiert Liste
3.  **Complex reasoning**: "Explain architectural differences..." → GPU,
    validiert \>200 chars
4.  **Code generation**: "Write Python quicksort..." → GPU, validiert
    Code

**Beispiel-Output:**

    ================================================================================
    🧪 Test: Complex reasoning query → GPU backend
    ================================================================================

    🔀 Step 1: Backend Selection
    ✅ Selected backend: vllm_gpu (CUDA)

    ⚡ Step 5: Synchronous Generation
    ✅ Generation completed in 4.2s
       Tokens: 127
       Throughput: 30.24 tokens/sec

    ✅ Step 6: Output Validation
    📝 Complex query output: Monolithic systems integrate all components into...
       ✓ Contains architectural patterns
       ✓ Discusses trade-offs
       ✓ Response length > 200 chars

    ================================================================================
    ✅ Test PASSED
    ================================================================================

# # Erwartete Performance

  Backend         Throughput   Latency P50   Notes
  --------------- ------------ ------------- ------------------
  llama.cpp CPU   2-5 t/s      200-400ms     Baseline
  vLLM GPU        20-40 t/s    80-150ms      29-69% schneller

# # Troubleshooting

# ## ❌ "No backend services available"

``` bash
# Stack starten
./fluxibri up --quick

# Für vLLM (benötigt GPU):
docker compose --profile vllm up -d vllm_server
```

# ## ❌ "Backend registry not loaded"

``` bash
# Prüfen ob backends.yaml existiert
ls -la deploy/config/backends.yaml

# In .env setzen
echo "BACKEND_CONFIG_PATH=deploy/config/backends.yaml" >> .env
```

# ## ❌ "Health check failed"

``` bash
# Backend-Health prüfen
curl http://localhost:8081/health  # llama.cpp
curl http://localhost:8000/health  # vLLM

# Logs checken
docker logs llama_server
docker logs vllm_server
```

# # Nächste Schritte

1.  ✅ Tests ausführen:
    `./scripts/tests/run_multibackend_integration.sh`
2.  📊 Performance benchmarken:
    `RUN_FULL=1 ./scripts/tests/run_multibackend_integration.sh`
3.  🔧 Worker modifizieren: Adapter in cmd/worker\_\*/main.go
    integrieren

# # Logs

Alle Test-Runs generieren detaillierte Logs:

``` bash
# Neuesten Log ansehen
less logs/multibackend_integration_$(ls -t logs/multibackend_integration_*.log | head -1)

# Nach Fehlern suchen
grep -i "fail\|error" logs/multibackend_integration_*.log

# Performance-Metriken extrahieren
grep "Throughput:" logs/multibackend_integration_*.log
```

# # Vollständige Dokumentation

Siehe `tests/integration/README.md` für: - Detaillierte Test-Szenarien -
Erweiterte Konfiguration - Performance-Benchmarks - CI-Integration

# # Referenzen

-   Architecture:
    `docs/4_explanation/architecture/Multi_Backend_Strategy.md`
-   Backend Adapter: `pkg/worker/backend_adapter/interface.go`
-   Backend Selector: `pkg/backendselector/selector.go`
