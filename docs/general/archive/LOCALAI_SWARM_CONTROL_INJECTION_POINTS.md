# 🎯 LocalAI Swarm Control - Konkrete Injection-Points

# # Übersicht

Wir injizieren Steuerung an **6 kritischen Punkten** im Orchestrator, um
LocalAI Worker zu orchestrieren:

    User Query (Port 8100)
        ↓
    [INJECTION #1] Query Complexity Analyzer
        → Bestimmt Worker-Tier (micro/small/big)
        ↓
    [INJECTION #2] Worker Scaler (LocalAI Swarm)
        → Erhöht/senkt Worker-Instanzen basierend auf Load
        ↓
    [INJECTION #3] Model Distributor
        → Verteilt Modelle auf verfügbare Worker
        ↓
    [INJECTION #4] Load Balancer (Router)
        → Routet Query zum optimalen Worker
        ↓
    [INJECTION #5] Inference Executor (HTTP Backend)
        → Führt Query auf Worker aus
        ↓
    [INJECTION #6] Confidence Scorer + Escalation
        → Bewertet Antwort, eskaliert bei Bedarf
        ↓
    Response zurück zu User

------------------------------------------------------------------------

# # 1️⃣ INJECTION POINT #1: Query Complexity Analyzer

**Location**: `pkg/orchestrator/parallel_orchestrator.go:166`
**Function**: `executeParallelOrchestration()` **Purpose**: Bestimmt
Worker-Tier basierend auf Query-Komplexität

# ## Was wird injiziert

**BEFORE** (Current):

``` go
func (s *Server) executeParallelOrchestration(ctx context.Context, query string, jobID string, topK int, latentEmbeds []float32) (*ParallelOrchestrationResult, error) {
    startTime := time.Now()
    isComplex, complexityReason, subQuestions := s.analyzeQueryComplexity(query)
    // ... rest of execution
}
```

**AFTER** (Mit Injection):

``` go
func (s *Server) executeParallelOrchestration(ctx context.Context, query string, jobID string, topK int, latentEmbeds []float32) (*ParallelOrchestrationResult, error) {
    startTime := time.Now()
    isComplex, complexityReason, subQuestions := s.analyzeQueryComplexity(query)

    // *** INJECTION POINT #1: Tier Selection ***
    selectedTier := s.selectWorkerTier(query, isComplex)
    logging.Logger.Sugar().Infow("🎯 [TIER_SELECTION] Worker tier selected for query",
        "tier", selectedTier,
        "query_length", len(query),
        "is_complex", isComplex,
        "reason", complexityReason,
    )

    // Store tier in context for later use
    ctx = context.WithValue(ctx, "selected_tier", selectedTier)
    // ... rest of execution
}
```

# ## Tier-Selektion Logik

``` go
// Neue Funktion in server.go
func (s *Server) selectWorkerTier(query string, isComplex bool) string {
    // Score zwischen 0.0 (simple) - 1.0 (complex)
    queryLength := len(query)
    wordCount := len(strings.Fields(query))

    // Scoring Heuristiken
    score := 0.0

    // Länge: > 500 chars = complex
    if queryLength > 500 {
        score += 0.3
    }

    // Wort-Anzahl: > 30 words = complex
    if wordCount > 30 {
        score += 0.3
    }

    // Analyse-Flag
    if isComplex {
        score += 0.4
    }

    // Tier Selection
    if score < 0.3 {
        return "micro"  // Ollama-Pico: schnell, energieeffizient
    } else if score < 0.6 {
        return "small"  // LocalAI-Small: balanced
    } else {
        return "big"    // LocalAI-Big: mächtig, vollständig
    }
}
```

**Tier-Charakteristiken**:

  Tier        Backend   Modell         Latenz     Kosten   Fälle
  ----------- --------- -------------- ---------- -------- -------------------
  **micro**   Ollama    qwen2.5:0.5b   \~4-5s     1x       "What is X?"
  **small**   LocalAI   mistral-7b     \~8-10s    5x       "Compare X and Y"
  **big**     LocalAI   mixtral-8x7b   \~15-20s   20x      "Analyze deep..."

------------------------------------------------------------------------

# # 2️⃣ INJECTION POINT #2: Worker Scaler (LocalAI Swarm)

**Location**: `pkg/orchestrator/server.go:800` (NEW) **Function**:
`scaleLocalAIWorkers()` **Purpose**: Erhöht/senkt LocalAI Worker
basierend auf Queue-Länge

# ## Scaler Architektur

``` go
// Neue Struktur in server.go
type LocalAISwarmController struct {
    redisClient *redis.Client
    minWorkers  int  // z.B. 2
    maxWorkers  int  // z.B. 10
    targetLoad  int  // z.B. 50 (max queries per worker)
}

// Scaler Logic (im Orchestrator nach jedem Query)
func (s *Server) scaleLocalAIWorkers(ctx context.Context, tier string) error {
    // 1. Hole aktuelle Queue-Länge
    queueKey := fmt.Sprintf("fluxibri:queue:%s", tier)
    queueLen, err := s.redis.LLen(ctx, queueKey).Result()
    if err != nil {
        return fmt.Errorf("check queue length: %w", err)
    }

    // 2. Berechne erforderliche Worker
    workerKey := fmt.Sprintf("fluxibri:workers:%s:active", tier)
    activeWorkers, err := s.redis.Exists(ctx, workerKey).Result()
    if err != nil {
        return fmt.Errorf("check active workers: %w", err)
    }

    requiredWorkers := (int(queueLen) + 49) / 50  // Ceiling division

    // 3. Skaliere up/down
    if requiredWorkers > int(activeWorkers) {
        // SCALE UP
        delta := requiredWorkers - int(activeWorkers)
        for i := 0; i < delta; i++ {
            if err := s.startLocalAIWorker(ctx, tier); err != nil {
                logging.Logger.Sugar().Warnw("Failed to scale up worker", "error", err)
            }
        }
        logging.Logger.Sugar().Infow("📈 [SCALE_UP] LocalAI workers scaled up",
            "tier", tier,
            "delta", delta,
            "new_count", requiredWorkers,
        )
    } else if requiredWorkers < int(activeWorkers) && int(activeWorkers) > 2 {
        // SCALE DOWN (min 2 workers)
        delta := int(activeWorkers) - requiredWorkers
        for i := 0; i < delta; i++ {
            if err := s.stopLocalAIWorker(ctx, tier); err != nil {
                logging.Logger.Sugar().Warnw("Failed to scale down worker", "error", err)
            }
        }
        logging.Logger.Sugar().Infow("📉 [SCALE_DOWN] LocalAI workers scaled down",
            "tier", tier,
            "delta", delta,
            "new_count", requiredWorkers,
        )
    }

    return nil
}
```

# ## Docker Compose Integration

``` yaml
# deploy/compose/docker-compose.yml

services:
  localai-small-1:
    image: localai:latest
    environment:
      LOCALAI_MODEL: "mistral"
      LOCALAI_THREADS: 2
      LOCALAI_CONTEXT_SIZE: 2048
    networks:
      - fluxibri_net

# Dynamisch gestartete Instanzen:
# localai-small-2, localai-small-3, etc.
# Werden vom Orchestrator via Docker API gesteuert
```

------------------------------------------------------------------------

# # 3️⃣ INJECTION POINT #3: Model Distributor

**Location**: `pkg/orchestrator/server.go:850` (NEW) **Function**:
`distributeModels()` **Purpose**: Verteilt Modelle auf Worker basierend
auf Verfügbarkeit

# ## Model Distribution Logik

``` go
type ModelDistribution struct {
    WorkerID  string
    ModelName string
    Status    string  // "loading", "loaded", "failed"
    LoadedAt  time.Time
}

func (s *Server) distributeModels(ctx context.Context, tier string) error {
    // 1. Bestimme gewünschte Modelle für Tier
    var targetModels []string
    switch tier {
    case "micro":
        targetModels = []string{"qwen2.5:0.5b"}
    case "small":
        targetModels = []string{"mistral-7b", "neural-chat-7b"}
    case "big":
        targetModels = []string{"mixtral-8x7b", "neural-chat-13b"}
    }

    // 2. Hole aktive Worker
    workersKey := fmt.Sprintf("fluxibri:workers:%s", tier)
    workers, err := s.redis.SMembers(ctx, workersKey).Result()
    if err != nil {
        return fmt.Errorf("get active workers: %w", err)
    }

    // 3. Verteile Modelle round-robin
    for i, modelName := range targetModels {
        targetWorker := workers[i % len(workers)]

        // Load model on worker
        if err := s.loadModelOnWorker(ctx, targetWorker, modelName); err != nil {
            logging.Logger.Sugar().Warnw("Failed to load model on worker",
                "worker", targetWorker,
                "model", modelName,
                "error", err,
            )
            continue
        }

        logging.Logger.Sugar().Infow("📦 [MODEL_DISTRIBUTION] Model loaded on worker",
            "worker", targetWorker,
            "model", modelName,
            "tier", tier,
        )
    }

    return nil
}

// Lade Modell auf Worker über HTTP
func (s *Server) loadModelOnWorker(ctx context.Context, workerID string, modelName string) error {
    // Hole Worker-Endpoint
    endpointKey := fmt.Sprintf("fluxibri:workers:%s:endpoint", workerID)
    endpoint, err := s.redis.Get(ctx, endpointKey).Result()
    if err != nil {
        return fmt.Errorf("get worker endpoint: %w", err)
    }

    // HTTP Request zum Worker
    url := fmt.Sprintf("%s/v1/models/load", endpoint)
    payload := map[string]string{"model": modelName}
    jsonData, _ := json.Marshal(payload)

    req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jsonData))
    resp, err := http.DefaultClient.Do(req)
    if err != nil {
        return fmt.Errorf("load model request failed: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != 200 {
        return fmt.Errorf("model loading failed with status %d", resp.StatusCode)
    }

    return nil
}
```

------------------------------------------------------------------------

# # 4️⃣ INJECTION POINT #4: Load Balancer (Router)

**Location**: `pkg/orchestrator/worker_cascade.go:458` **Function**:
`selectWorkerForQuery()` **Purpose**: Routet Query zum optimalen Worker

# ## Load Balancing Strategie

``` go
type WorkerLoadMetrics struct {
    WorkerID      string
    ActiveQueries int
    QueueLength   int
    AvgLatency    float64
    LoadScore     float64  // 0.0-1.0
}

func (s *Server) selectWorkerForQuery(ctx context.Context, tier string) (string, error) {
    // 1. Hole alle Worker für Tier
    workersKey := fmt.Sprintf("fluxibri:workers:%s", tier)
    workers, err := s.redis.SMembers(ctx, workersKey).Result()
    if err != nil {
        return "", fmt.Errorf("get workers: %w", err)
    }

    if len(workers) == 0 {
        return "", fmt.Errorf("no workers available for tier %s", tier)
    }

    // 2. Berechne Load-Score für jeden Worker
    var metrics []WorkerLoadMetrics
    for _, workerID := range workers {
        m, err := s.getWorkerMetrics(ctx, workerID)
        if err != nil {
            continue
        }
        metrics = append(metrics, m)
    }

    // 3. Wähle Worker mit niedrigstem Load
    bestWorker := metrics[0].WorkerID
    bestScore := metrics[0].LoadScore

    for _, m := range metrics[1:] {
        if m.LoadScore < bestScore {
            bestWorker = m.WorkerID
            bestScore = m.LoadScore
        }
    }

    logging.Logger.Sugar().Infow("🎯 [WORKER_SELECTION] Query routed to worker",
        "worker", bestWorker,
        "tier", tier,
        "load_score", bestScore,
    )

    return bestWorker, nil
}

// Berechne Load-Metriken für Worker
func (s *Server) getWorkerMetrics(ctx context.Context, workerID string) (WorkerLoadMetrics, error) {
    m := WorkerLoadMetrics{WorkerID: workerID}

    // Aktive Queries (redis hash)
    activeKey := fmt.Sprintf("fluxibri:worker:%s:active", workerID)
    active, _ := s.redis.HLen(ctx, activeKey).Result()
    m.ActiveQueries = int(active)

    // Queue-Länge
    queueKey := fmt.Sprintf("fluxibri:worker:%s:queue", workerID)
    queueLen, _ := s.redis.LLen(ctx, queueKey).Result()
    m.QueueLength = int(queueLen)

    // Durchschnittliche Latenz (letzten 100 queries)
    latencyKey := fmt.Sprintf("fluxibri:worker:%s:latencies", workerID)
    latencies, _ := s.redis.LRange(ctx, latencyKey, -100, -1).Result()
    if len(latencies) > 0 {
        var sum float64
        for _, l := range latencies {
            latency, _ := strconv.ParseFloat(l, 64)
            sum += latency
        }
        m.AvgLatency = sum / float64(len(latencies))
    }

    // Berechne Load-Score (0.0 = idle, 1.0 = overloaded)
    // Gewichtung: 50% aktive queries, 30% queue, 20% latency
    m.LoadScore = (float64(m.ActiveQueries) / 10.0) * 0.5 +
                  (float64(m.QueueLength) / 20.0) * 0.3 +
                  (m.AvgLatency / 30000.0) * 0.2  // Normalisiert auf 30s

    if m.LoadScore > 1.0 {
        m.LoadScore = 1.0
    }

    return m, nil
}
```

------------------------------------------------------------------------

# # 5️⃣ INJECTION POINT #5: Inference Executor (HTTP Backend)

**Location**: `pkg/orchestrator/worker_cascade.go:1318` **Function**:
`executeHttpBackendInference()` **Purpose**: Führt Query auf
ausgewähltem LocalAI Worker aus

# ## HTTP Backend Execution

``` go
func (s *Server) executeHttpBackendInference(ctx context.Context, workerID string, query string, model string) (string, float64, error) {
    // 1. Hole Worker-Endpoint
    endpointKey := fmt.Sprintf("fluxibri:worker:%s:endpoint", workerID)
    endpoint, err := s.redis.Get(ctx, endpointKey).Result()
    if err != nil {
        return "", 0, fmt.Errorf("get worker endpoint: %w", err)
    }

    // 2. Baue HTTP Request
    url := fmt.Sprintf("%s/v1/completions", endpoint)
    payload := map[string]interface{}{
        "model":      model,
        "prompt":     query,
        "max_tokens": 500,
        "temperature": 0.7,
    }
    jsonData, _ := json.Marshal(payload)

    // 3. Stelle Request dar (mit Timeout)
    ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel()

    req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jsonData))
    req.Header.Set("Content-Type", "application/json")

    startTime := time.Now()
    resp, err := http.DefaultClient.Do(req)
    latency := time.Since(startTime)

    if err != nil {
        return "", 0, fmt.Errorf("inference request failed: %w", err)
    }
    defer resp.Body.Close()

    // 4. Parse Response
    body, _ := ioutil.ReadAll(resp.Body)
    var result map[string]interface{}
    json.Unmarshal(body, &result)

    text := ""
    if choices, ok := result["choices"].([]interface{}); ok && len(choices) > 0 {
        if choice, ok := choices[0].(map[string]interface{}); ok {
            if t, ok := choice["text"].(string); ok {
                text = t
            }
        }
    }

    // 5. Berechne Confidence (basierend auf Token-Länge)
    confidence := 0.8  // Default
    if len(strings.Fields(text)) > 50 {
        confidence = 0.9  // Längere Antwort = höheres Vertrauen
    }

    // 6. Loggen
    logging.Logger.Sugar().Infow("✅ [INFERENCE_SUCCESS] Query executed on worker",
        "worker", workerID,
        "latency_ms", latency.Milliseconds(),
        "response_length", len(text),
        "confidence", confidence,
    )

    // 7. Speichere Latenz für Load Balancing
    latencyKey := fmt.Sprintf("fluxibri:worker:%s:latencies", workerID)
    s.redis.RPush(ctx, latencyKey, latency.Milliseconds())
    s.redis.LTrim(ctx, latencyKey, -100, -1)  // Behalte nur letzte 100

    return text, confidence, nil
}
```

------------------------------------------------------------------------

# # 6️⃣ INJECTION POINT #6: Confidence Scorer + Escalation

**Location**: `pkg/orchestrator/worker_cascade.go:1400` **Function**:
`evaluateAndEscalate()` **Purpose**: Bewertet Antwort, eskaliert bei
Bedarf zu höherem Tier

# ## Escalation Logic

``` go
func (s *Server) evaluateAndEscalate(ctx context.Context, response string, confidence float64, currentTier string) (string, string, error) {
    logging.Logger.Sugar().Infow("🔍 [CONFIDENCE_EVALUATION] Evaluating response quality",
        "current_tier", currentTier,
        "confidence", confidence,
    )

    // Eskalations-Schwelle
    if confidence >= 0.75 {
        // Antwort akzeptabel
        logging.Logger.Sugar().Infow("✅ [CONFIDENCE_PASSED] Response quality acceptable",
            "tier", currentTier,
            "confidence", confidence,
        )
        return response, currentTier, nil
    }

    // Eskalation erforderlich
    nextTier := s.getNextTier(currentTier)
    if nextTier == "" {
        // Keine höhere Tier verfügbar
        logging.Logger.Sugar().Warnw("❌ [MAX_ESCALATION] All tiers exhausted",
            "confidence", confidence,
        )
        return response, currentTier, fmt.Errorf("max escalation reached")
    }

    logging.Logger.Sugar().Infow("📈 [ESCALATING] Escalating to higher tier",
        "from_tier", currentTier,
        "to_tier", nextTier,
        "confidence", confidence,
    )

    // Retry mit höherem Tier
    workerID, err := s.selectWorkerForQuery(ctx, nextTier)
    if err != nil {
        return response, currentTier, err
    }

    nextResponse, nextConfidence, err := s.executeHttpBackendInference(ctx, workerID, "", "")
    if err == nil && nextConfidence > confidence {
        return nextResponse, nextTier, nil
    }

    return response, currentTier, nil
}

// Bestimme nächsthöhere Tier
func (s *Server) getNextTier(currentTier string) string {
    tierProgression := map[string]string{
        "micro": "small",
        "small": "big",
        "big":   "",
    }
    return tierProgression[currentTier]
}
```

------------------------------------------------------------------------

# # 🔗 Integration aller Injection Points

``` go
// Hauptausführungsfluss im Orchestrator
func (s *Server) ProcessQueryWithLocalAISwarmControl(ctx context.Context, query string) (string, error) {
    // *** INJECTION #1: Tier Selection ***
    tier := s.selectWorkerTier(query, false)
    ctx = context.WithValue(ctx, "selected_tier", tier)

    // *** INJECTION #2: Scale Workers ***
    s.scaleLocalAIWorkers(ctx, tier)

    // *** INJECTION #3: Distribute Models ***
    s.distributeModels(ctx, tier)

    // *** INJECTION #4: Select Worker ***
    workerID, err := s.selectWorkerForQuery(ctx, tier)
    if err != nil {
        return "", err
    }

    // *** INJECTION #5: Execute Query ***
    response, confidence, err := s.executeHttpBackendInference(ctx, workerID, query, "gpt-3.5-turbo")
    if err != nil {
        return "", err
    }

    // *** INJECTION #6: Evaluate + Escalate ***
    finalResponse, finalTier, _ := s.evaluateAndEscalate(ctx, response, confidence, tier)

    logging.Logger.Sugar().Infow("🎉 [QUERY_COMPLETE] Query processed successfully",
        "initial_tier", tier,
        "final_tier", finalTier,
        "worker", workerID,
        "response_length", len(finalResponse),
    )

    return finalResponse, nil
}
```

------------------------------------------------------------------------

# # 📊 Monitoring & Metrics

``` go
// Prometheus Metriken für alle Injection Points
type SwarmMetrics struct {
    TierSelections     prometheus.Counter   // #1
    ScaleUpEvents      prometheus.Counter   // #2
    ScaleDownEvents    prometheus.Counter   // #2
    ModelsDistributed  prometheus.Gauge     // #3
    WorkerSelectionsBy prometheus.Histogram // #4
    InferenceLatency   prometheus.Histogram // #5
    ConfidenceScores   prometheus.Histogram // #6
}

// Registriere Metriken
func (m *SwarmMetrics) Register() {
    prometheus.MustRegister(m.TierSelections)
    prometheus.MustRegister(m.ScaleUpEvents)
    // ... etc.
}
```

------------------------------------------------------------------------

# # 🚀 Implementierungs-Roadmap

  Phase     Injection Points                  Zeit     Status
  --------- --------------------------------- -------- -------------
  Phase 1   #1 (Tier Selection)               2 Tage   ⏳ NEXT
  Phase 2   #1, #4, #5 (Routing)              3 Tage   ⏳ AFTER #1
  Phase 3   #2, #3 (Scaling + Distribution)   5 Tage   ⏳ AFTER #2
  Phase 4   #6 (Escalation)                   3 Tage   ⏳ AFTER #3
  Phase 5   Monitoring & Optimierung          4 Tage   ⏳ FINAL

------------------------------------------------------------------------

# # ✅ Nächste Schritte

1.  **Implementiere INJECTION #1**: Tier Selection Logic
2.  **Test mit Live LocalAI**: Verifiziere Tier-Selektion
3.  **Implementiere INJECTION #4 + #5**: Worker Selection + Execution
4.  **Test End-to-End**: Query → Worker → Response
5.  **Implementiere INJECTION #2 + #3**: Scaling + Distribution
6.  **Implementiere INJECTION #6**: Escalation Logic

------------------------------------------------------------------------

**Dokumentation Erstellt**: 2025-10-22 **Status**: READY FOR
IMPLEMENTATION **Architektur**: PRODUCTION-GRADE LocalAI Swarm Control
