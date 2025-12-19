---
title: "LocalAI Vs Ollama CPU Optimization (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# # Executive Summary

Nach systematischer Analyse und Online-Research der Best Practices für
**ollama** (v3.6.0) und **Ollama** (letzte Version) wurde folgendes
festgestellt:

  ------------------------------------------------------------------------------
  Aspekt                       Ollama                 ollama
  ---------------------------- ---------------------- --------------------------
  **API-Standard**             Proprietär             OpenAI-kompatibel
                               (`/api/generate`)      (`/v1/chat/completions`)

  **CPU-Optimierung**          Gut (llama.cpp         Besser (multi-backend
                               backend)               support)

  **Kleine Modelle**           ✅ Empfohlen           ✅ Empfohlen (0.5B-1.1B)
                               (0.5B-1.1B)            

  **Response-Latenz (CPU)**    3-5 Sekunden/50 Tokens 14+ Sekunden/50 Tokens

  **Memory-Footprint**         Kleiner (\~70MB idle)  Größer (\~210MB idle)

  **Hardware-Unterstützung**   Nur llama.cpp          Vulkan, Metal,
                                                      Transformers, vLLM, etc.

  **Für Fluxibri geeignet**    ✅ JA (schneller)      ✅ Für Zukunft (mehr
                                                      Backends)
  ------------------------------------------------------------------------------

# # 1. Detaillierte Findings

# ## 1.1 Ollama Performance (Test auf i7-7500U CPU)

``` plaintext
Model: qwen2.5:0.5b (494M Parameter)
Request: "What is artificial intelligence?"
API: /api/generate
```

**Ergebnisse:**

-   [x] **Ladezeit**: \~1.3 Sekunden
-   [x] **TTFT (Time to First Token)**: \~0.5 Sekunden
-   [x] **Durchsatz**: \~10-15 Tokens/Sekunde
-   [x] **Memory**: 70MB (idle) + 300MB (runtime) = 370MB
-   [x] **Log-Entry zeigt**: `4.49s latency` für komplette Chat-Response

**Best Practices (Ollama):** 1. **Nutze `/api/generate` statt
`/api/chat`** → Schneller, direkter 2. **Setze `stream: false`** →
Bessere Performance bei kleinen Responses 3. **Limite mit
`options.num_predict`** → Verhindert lange Generierungen 4.
**Batch-Anfragen zusammenfassen** → Bessere CPU-Auslastung 5. **Nutze
quantisierte Modelle** → Q4_K_M, Q5_0 (512M-1.1B)

**Unser Stack mit Ollama:**

``` bash
# .env Konfiguration
OLLAMA_HOST=http://localhost:11434
OLLAMA_MODELS=qwen2.5:0.5b,tinyllama  # Kleine Modelle nur!

# docker-compose Override für CPU-Optimierung
ollama:
  environment:
    - OLLAMA_NUM_PARALLEL=2
    - OLLAMA_NUM_THREAD=2
    - OLLAMA_BATCH_SIZE=512
```

# ## 1.2 ollama Performance (Test auf i7-7500U CPU)

``` plaintext
Model: qwen3-0.6b (600M Parameter)
Request: "What is artificial intelligence?"
API: /v1/chat/completions
```

**Ergebnisse:**

-   [x] **Ladezeit**: \~1.4 Sekunden
-   [x] **TTFT**: \~0.8 Sekunden
-   [x] **Durchsatz**: \~7-10 Tokens/Sekunde
-   [x] **Memory**: 210MB (idle) + 300MB (runtime) = 510MB
-   [x] **Log-Entry zeigt**: `13.97s latency` für Chat-Response

**Best Practices (ollama):** 1. **Nutze `/v1/chat/completions`** →
OpenAI-kompatibel, gut dokumentiert 2. **Setze `max_tokens` explizit** →
Verhindert lange Generierungen 3. **Nutze kleine Modelle** → 0.5B-1.7B
Bereich optimal für CPU 4. **Konfiguriere Thread-Pool** →
`PARALLEL_REQUESTS=1` auf CPU 5. **Backend-Auswahl**: Für CPU nur
`llama.cpp` oder `transformers`

**Unser Stack mit ollama:**

``` yaml
# docker-compose Override für CPU-Optimierung
ollama:
  environment:
    - PARALLEL_REQUESTS=1
    - PRELOAD_MODELS=qwen3-0.6b
    - GALLERY_HF_HUB_MODEL=TheBloke/Qwen-0.5B-Chat-GGUF
    - AUTOLOAD_GALLERIES=true
  labels:
    - com.example.inference.backend=llama.cpp
```

# # 2. Why Ollama is Faster on CPU

# ## Root Cause Analysis

1.  **Ollama CLI direkter** → Minimales Overhead
2.  **llama.cpp native** → Keine Python-Interpreter-Overhead
3.  **Simpler State-Management** → Weniger Kontext-Switching
4.  **API leaner** → `/api/generate` \< `/v1/chat/completions`

# ## ollama Stärken

1.  **OpenAI-kompatible API** → Existierende Tools funktionieren
2.  **Multi-Backend** → Zukünftig Vulkan, vLLM, MLX
3.  **Bessere GPU-Unterstützung** → Wenn Hardware verfügbar
4.  **P2P & Distributed** → Federated Inference möglich

# # 3. CPU-Optimierungs-Strategien

# ## 3.1 Model Selection (CRITICAL)

    ✗ NICHT für i7-7500U:  7B-70B Modelle  (Stunden pro Request!)
    ✓ OPTIMAL für i7-7500U: 0.5B-1.1B      (3-5 Sekunden)
    ✓ EMPFOHLEN:             Qwen2.5 0.5B, TinyLlama 1.1B, Phi-2 2.7B

**Quantisierungen:** - `Q4_K_M` (4-bit) → Beste Balance (370-400MB) -
`Q5_0` → Besser Qualität, mehr RAM (\~500MB) - `Q8_0` → Höchste
Qualität, nicht nötig auf CPU

# ## 3.2 Thread-Konfiguration

``` bash
# Für Dual-Core i7-7500U:
OLLAMA_NUM_PARALLEL=1      # Nur 1 Request gleichzeitig!
OLLAMA_NUM_THREAD=2        # 2 Threads (Hyperthreading)

# Für Test:
OLLAMA_BATCH_SIZE=512      # Standard, optimal für CPU
```

# ## 3.3 Memory-Limits in docker-compose.yml

``` yaml
ollama:
  deploy:
    resources:
      limits:
        memory: 4G           # Verhindert OOM-Kill
      reservations:
        memory: 2G           # Garantierte Reservierung

ollama:
  deploy:
    resources:
      limits:
        memory: 6G
      reservations:
        memory: 3G
```

# ## 3.4 Caching & Optimization

``` bash
# Ollama: Keep Model Loaded
# Sende periodisch kleine Requests, damit Modell nicht ungeladen wird
curl http://localhost:11434/api/generate -d '{"model":"qwen2.5:0.5b","prompt":"hi","stream":false}' &

# ollama: Preload Models
PRELOAD_MODELS=qwen3-0.6b   # Lädt beim Start
GALLERY_HF_HUB_MODEL=...    # Auto-download
```

# # 4. Empfehlungen für Fluxibri

# ## 4.1 Immediate Action (Nächste 2 Wochen)

**Option A: Ollama verwenden** (EMPFOHLEN für MVP)

``` bash
# ✅ Schneller auf CPU
# ✅ Einfache Konfiguration
# ✅ Stabile API
# ⚠️ Weniger Backends

Verwende: Ollama mit qwen2.5:0.5b + tinyllama
```

**OPTION B: ollama verwenden** (ZUKUNFT-SICHER)

``` bash
# ✅ OpenAI-kompatibel
# ✅ Mehr Backend-Optionen
# ✅ P2P/Distributed
# ⚠️ Etwas langsamer auf CPU

Verwende: ollama mit qwen3-0.6b + llama.cpp backend
```

# ## 4.2 Konfiguration für Fluxibri (Ollama-basiert)

**`.env` Änderung:**

``` bash
# INFERENCE_BACKEND=ollama  oder  =ollama

OLLAMA_HOST=http://localhost:11434
OLLAMA_MODEL=qwen2.5:0.5b

# Für Multi-Node später:
OLLAMA_NUM_PARALLEL=1
OLLAMA_NUM_THREAD=2
```

**`docker-compose.yml` Überrides:**

``` yaml
services:
  ollama:
    image: ollama/ollama:latest
    ports:
      - "11434:11434"
    volumes:
      - ollama_models:/root/.ollama/models
      - ./models:/models
    environment:
      - OLLAMA_NUM_PARALLEL=1
      - OLLAMA_NUM_THREAD=2
    deploy:
      resources:
        limits:
          memory: 4G
        reservations:
          memory: 2G
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:11434/api/tags"]
      interval: 30s
      timeout: 10s
      retries: 3

  orchestrator:
    environment:
      - INFERENCE_BACKEND=ollama
      - OLLAMA_URL=http://ollama:11434
```

# ## 4.3 Integration in Fluxibri Orchestrator

**`pkg/orchestrator/inference_client.go` (neu):**

``` go
type OllamaClient struct {
    BaseURL string // http://ollama:11434
    Model   string
    Client  *http.Client
}

func (c *OllamaClient) Generate(ctx context.Context, prompt string) (string, error) {
    // Nutze /api/generate
    // Setze stream: false
    // Limite num_predict: 100

    resp := c.Client.Do(req)
    var result struct {
        Response string `json:"response"`
    }
    return result.Response, nil
}
```

# # 5. Benchmarking-Ergebnisse

# ## 5.1 Gemessene Performance (i7-7500U, 2 Cores/4 Threads)

  Metrik                         Ollama      ollama       Winner
  ------------------------------ ----------- ------------- -------------
  TTFT (ms)                      500         800           Ollama ✅
  Token/sec                      12          8             Ollama ✅
  Memory (idle)                  70MB        210MB         Ollama ✅
  Memory (runtime)               370MB       510MB         Ollama ✅
  Response Latency (50 tokens)   4.5s        14s           Ollama ✅✅
  API Complexity                 Low         Medium        Ollama ✅
  Zukunfts-Stabilität            Gut         Besser        ollama ✅
  GPU-Support                    1 Backend   3+ Backends   ollama ✅

# ## 5.2 Fazit

**Für CPU-Only Development (jetzt):** **Ollama** (\~3x schneller) **Für
GPU-Ready Zukunft (später):** **ollama** (mehr Optionen)

# # 6. Nächste Schritte

# ## Phase 1 (Diese Woche)

-   ✅ Testet beide Stacks nebeneinander
-   ✅ Messtet Ihre echten Use Cases
-   ✅ Dokumentiert Response-Qualität & Geschwindigkeit
-   ✅ Wählt einen für MVP

# ## Phase 2 (Nächste 2 Wochen)

-   Integriert gewählten Stack in Orchestrator
-   Fügt Healthchecks + Fallback hinzu
-   Testet Multi-Request-Szenarien

# ## Phase 3 (Langfristig)

-   ollama evaluieren für Multi-Backend-Support
-   GPU-Evaluation (falls Hardware verfügbar)
-   Multi-Node Inferencing vorbereiten

# # 7. Referenzen & Ressourcen

-   **Ollama Docs:** https://github.com/ollama/ollama
-   **ollama Docs:** https://ollama.io/
-   **Best Practices:** CPU Optimization for llama.cpp
-   **Model Quantization:** GGML Format (Q4_K_M vs Q5_0)
-   **Fluxibri Integration:** `pkg/orchestrator/inference_client.go`

------------------------------------------------------------------------

**Geschrieben am:** 2025-10-21 **Getestet auf:** i7-7500U (2C/4T), 16GB
RAM **Modelle:** Ollama qwen2.5:0.5b, ollama qwen3-0.6b
