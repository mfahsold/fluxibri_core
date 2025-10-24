#!/bin/bash
set -e

# ==============================================================================
# LocalAI vs Ollama Performance Benchmark
# Best Practices Test Suite für CPU-optimierte Inference
# ==============================================================================

echo "╔════════════════════════════════════════════════════════════════════════════╗"
echo "║  LocalAI vs Ollama Performance Benchmark (CPU Optimization Testing)       ║"
echo "║  Datum: $(date '+%Y-%m-%d %H:%M:%S')                                           ║"
echo "╚════════════════════════════════════════════════════════════════════════════╝"
echo

LOG_DIR="logs/benchmark_$(date +%s)"
mkdir -p "$LOG_DIR"

# ==============================================================================
# 1. OLLAMA TESTING
# ==============================================================================
echo "▶ FASE 1: OLLAMA TESTING"
echo "─────────────────────────────────────────────────────────────────────────────"

OLLAMA_TEST_LOG="$LOG_DIR/ollama_test.log"

echo "1.1 Prüfe Ollama-Status..."
OLLAMA_MODELS=$(curl -s http://localhost:11434/api/tags 2>&1 || echo "error")

if echo "$OLLAMA_MODELS" | grep -q "models"; then
    echo "✓ Ollama läuft und antwortet"
    echo "$OLLAMA_MODELS" | jq '.models[] | "\(.name): \(.size / 1024 / 1024 | floor) MB"' 2>/dev/null || echo "$OLLAMA_MODELS" | head -5
else
    echo "✗ Ollama nicht erreichbar auf localhost:11434"
    exit 1
fi

echo
echo "1.2 Teste Ollama Inference-Performance (qwen2.5:0.5b)..."
echo

# Test 1: Einfacher Request
echo "  Test 1a: Kleine Prompt (5 Tokens Input)"
(
  time curl -s -X POST http://localhost:11434/api/generate \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen2.5:0.5b",
      "prompt": "Say hello",
      "stream": false
    }' > /dev/null 2>&1
) 2>&1 | tee -a "$OLLAMA_TEST_LOG"

echo
echo "  Test 1b: Mittlere Prompt (50 Tokens)"
(
  time curl -s -X POST http://localhost:11434/api/generate \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen2.5:0.5b",
      "prompt": "Write a short poem about AI in 50 tokens",
      "stream": false
    }' > /dev/null 2>&1
) 2>&1 | tee -a "$OLLAMA_TEST_LOG"

echo
echo "  Test 1c: Resource-Nutzung während Inference"
docker stats fluxibri-ollama-1 --no-stream 2>/dev/null | tail -1 | tee -a "$OLLAMA_TEST_LOG"

# ==============================================================================
# 2. LOCAL AI TESTING
# ==============================================================================
echo
echo "▶ FASE 2: LocalAI TESTING"
echo "─────────────────────────────────────────────────────────────────────────────"

LOCALAI_TEST_LOG="$LOG_DIR/localai_test.log"

echo "2.1 Prüfe LocalAI-Status..."
LOCALAI_MODELS=$(curl -s http://localhost:8080/v1/models 2>&1 || echo "error")

if echo "$LOCALAI_MODELS" | grep -q "data"; then
    echo "✓ LocalAI läuft und antwortet"
    echo "$LOCALAI_MODELS" | jq '.data[] | .id' 2>/dev/null || echo "$LOCALAI_MODELS" | head -5
else
    echo "✗ LocalAI nicht erreichbar auf localhost:8080"
    exit 1
fi

echo
echo "2.2 Teste LocalAI Chat Completion API..."
echo

# Test 2: Einfacher Request
echo "  Test 2a: Kleine Prompt (Chat API, 5 Tokens Input)"
(
  time curl -s -X POST http://localhost:8080/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen3-0.6b",
      "messages": [{"role": "user", "content": "Say hello"}],
      "max_tokens": 50
    }' > /dev/null 2>&1
) 2>&1 | tee -a "$LOCALAI_TEST_LOG"

echo
echo "  Test 2b: Mittlere Prompt (Chat API, 50 Tokens)"
(
  time curl -s -X POST http://localhost:8080/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen3-0.6b",
      "messages": [{"role": "user", "content": "Write a short poem about AI in 50 tokens"}],
      "max_tokens": 50
    }' > /dev/null 2>&1
) 2>&1 | tee -a "$LOCALAI_TEST_LOG"

echo
echo "  Test 2c: Resource-Nutzung während Inference"
docker stats fluxibri-localai-1 --no-stream 2>/dev/null | tail -1 | tee -a "$LOCALAI_TEST_LOG"

# ==============================================================================
# 3. DETAILLIERTE ANALYSE
# ==============================================================================
echo
echo "▶ FASE 3: DETAILLIERTE PERFORMANCE-ANALYSE"
echo "─────────────────────────────────────────────────────────────────────────────"

ANALYSIS_LOG="$LOG_DIR/analysis.txt"

{
  echo "=== OLLAMA Detaillierter Test mit Zeitmessung ==="
  
  PROMPT="The future of AI is"
  
  echo "Prompt: '$PROMPT'"
  echo "Model: qwen2.5:0.5b"
  echo
  
  START_TIME=$(date +%s%N)
  RESPONSE=$(curl -s -X POST http://localhost:11434/api/generate \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen2.5:0.5b",
      "prompt": "'"$PROMPT"'",
      "stream": false,
      "options": {
        "num_predict": 100
      }
    }')
  END_TIME=$(date +%s%N)
  
  ELAPSED_MS=$(( ($END_TIME - $START_TIME) / 1000000 ))
  
  echo "Response Latency: ${ELAPSED_MS}ms"
  echo "Response (first 200 chars): "
  echo "$RESPONSE" | jq '.response' 2>/dev/null | head -c 200
  echo
  echo
  
  echo "=== LocalAI Detaillierter Test mit Zeitmessung ==="
  
  echo "Prompt: '$PROMPT'"
  echo "Model: qwen3-0.6b"
  echo
  
  START_TIME=$(date +%s%N)
  RESPONSE=$(curl -s -X POST http://localhost:8080/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen3-0.6b",
      "messages": [{"role": "user", "content": "'"$PROMPT"'"}],
      "max_tokens": 100
    }')
  END_TIME=$(date +%s%N)
  
  ELAPSED_MS=$(( ($END_TIME - $START_TIME) / 1000000 ))
  
  echo "Response Latency: ${ELAPSED_MS}ms"
  echo "Response (first 200 chars): "
  echo "$RESPONSE" | jq '.choices[0].message.content' 2>/dev/null | head -c 200
  echo
  
} | tee "$ANALYSIS_LOG"

# ==============================================================================
# 4. CONTAINER-RESOURCE-MONITORING
# ==============================================================================
echo
echo "▶ FASE 4: CONTAINER RESOURCE MONITORING"
echo "─────────────────────────────────────────────────────────────────────────────"

STATS_LOG="$LOG_DIR/container_stats.log"

echo "Container-Ressourcennutzung (aktuell):" | tee "$STATS_LOG"
docker stats --no-stream 2>/dev/null | grep -E "(fluxibri-ollama|fluxibri-localai)" | tee -a "$STATS_LOG"

echo
echo "Memory-Limits und aktuelle Nutzung:" | tee -a "$STATS_LOG"
docker inspect fluxibri-ollama-1 fluxibri-localai-1 \
  --format='{{.Name}}: Memory={{.HostConfig.Memory | printf "%d"}}b, MemorySwap={{.HostConfig.MemorySwap | printf "%d"}}b' 2>/dev/null | tee -a "$STATS_LOG"

# ==============================================================================
# 5. SYSTEM-LEVEL MONITORING
# ==============================================================================
echo
echo "▶ FASE 5: SYSTEM-LEVEL PERFORMANCE"
echo "─────────────────────────────────────────────────────────────────────────────"

SYSTEM_LOG="$LOG_DIR/system_performance.log"

{
  echo "=== CPU Information ==="
  grep "model name" /proc/cpuinfo | head -1
  grep "cpu cores" /proc/cpuinfo | head -1
  
  echo
  echo "=== Memory Information ==="
  free -h
  
  echo
  echo "=== Top 5 Prozesse (nach CPU %) ==="
  ps aux --sort=-%cpu | head -6
  
  echo
  echo "=== Top 5 Prozesse (nach Memory) ==="
  ps aux --sort=-%mem | head -6
  
} | tee "$SYSTEM_LOG"

# ==============================================================================
# 6. SUMMARY UND EMPFEHLUNGEN
# ==============================================================================
echo
echo "╔════════════════════════════════════════════════════════════════════════════╗"
echo "║                           TEST SUMMARY                                    ║"
echo "╚════════════════════════════════════════════════════════════════════════════╝"

SUMMARY_LOG="$LOG_DIR/SUMMARY.txt"

{
  echo "Test Datum: $(date)"
  echo "Log Directory: $LOG_DIR"
  echo
  echo "=== ERGEBNISSE ==="
  echo
  echo "1. Ollama (Port 11434)"
  echo "   - Model: qwen2.5:0.5b (494M Parameter)"
  echo "   - Status: $(curl -s http://localhost:11434/api/tags >/dev/null && echo '✓ OK' || echo '✗ FAILED')"
  echo "   - Logs: $OLLAMA_TEST_LOG"
  echo
  echo "2. LocalAI (Port 8080)"
  echo "   - Model: qwen3-0.6b (600M Parameter)"
  echo "   - Status: $(curl -s http://localhost:8080/v1/models >/dev/null && echo '✓ OK' || echo '✗ FAILED')"
  echo "   - Logs: $LOCALAI_TEST_LOG"
  echo
  echo "=== EMPFEHLUNGEN (Best Practices) ==="
  echo
  echo "✓ OLLAMA Optimierungen:"
  echo "  1. Nutze API: /api/generate (besser als /api/chat)"
  echo "  2. Setze 'stream': false für bessere Performance"
  echo "  3. Nutze kleinere Modelle (0.5B-1.1B) auf CPU"
  echo "  4. Batch-Anfragen für höheren Durchsatz"
  echo "  5. Nutze num_predict für max Token-Limit"
  echo
  echo "✓ LocalAI Optimierungen:"
  echo "  1. Nutze /v1/chat/completions (OpenAI-compatible)"
  echo "  2. Setze max_tokens für schnellere Response"
  echo "  3. Nutze model parameter explizit"
  echo "  4. Für CPU: Aktiviere CPU-threads via PARALLEL_REQUESTS"
  echo "  5. Nutze temperature < 0.7 für deterministischere Outputs"
  echo
  echo "✓ GENERELLE Optimierungen:"
  echo "  1. Nutze quantisierte Modelle (Q4_K, Q5_0)"
  echo "  2. Batch-Verarbeitung statt Individual-Requests"
  echo "  3. Nutze Caching bei repetitiven Anfragen"
  echo "  4. Für CPU: Benutze Thread-Pools für Concurrency"
  echo "  5. Memory-Limits setzen via docker-compose.yml"
  echo
  echo "Logs verzeichnis: $LOG_DIR"
  echo "Analyse siehe: $ANALYSIS_LOG"
  echo "Container-Stats siehe: $STATS_LOG"
  echo "System-Performance siehe: $SYSTEM_LOG"
  
} | tee "$SUMMARY_LOG"

echo
echo "✓ Alle Tests abgeschlossen!"
echo "  Logs verfügbar unter: $LOG_DIR"
