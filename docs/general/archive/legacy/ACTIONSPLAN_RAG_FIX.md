# Actionsplan: RAG Pipeline Stabilisierung

# # Status Update (19:26 Uhr)

# ## ✅ ERFOLGE

1.  **Backend CGO korrekt initialisiert**: Worker laden llama.cpp via
    CGO-Bindings
2.  **Token-Generation funktioniert**: Worker generieren korrekte
    Antworten (bestätigt via Logs)
3.  **Redis-Speicherung funktioniert**: Vollständige Antworten werden in
    Redis gespeichert

# ## 🔴 HAUPTPROBLEM IDENTIFIZIERT

**Root Cause**: **TIMEOUT-Mismatch zwischen Orchestrator und Worker**

**Evidence**:

    Worker Start:    17:25:45 (generation started)
    First Token:     17:25:57 (12 Sekunden Latenz)
    Orchestrator:    17:25:49 (Timeout nach 5 Sekunden!)

**Was passiert**: 1. Orchestrator sendet Job an Worker (`awaitJobResult`
mit 5s Timeout) 2. Worker initialisiert llama.cpp Model (kalt, braucht
Zeit) 3. Worker beginnt Token-Generation nach 12 Sekunden 4.
**Orchestrator gibt auf nach 5 Sekunden** → "unable to derive" 5. Worker
schreibt Antwort in Redis (zu spät für Orchestrator)

# ## 🎯 KRITISCHE PROBLEME

# ### Problem 1: Orchestrator Timeout zu kurz ⏱️

**Datei**: `pkg/orchestrator/worker_cascade.go` Zeile \~311

``` go
attemptCtx, attemptCancel := context.WithTimeout(ctx, time.Duration(complexity.TimeoutSeconds())*time.Second)
```

**Aktueller Wert**: `complexity.TimeoutSeconds()` gibt 5-10 Sekunden
zurück **Benötigt**: Mindestens 60 Sekunden für kalten Worker-Start

**Fix**:

``` go
// BEFORE
timeout := time.Duration(complexity.TimeoutSeconds())*time.Second

// AFTER
baseTimeout := time.Duration(complexity.TimeoutSeconds())*time.Second
// Add cold-start buffer for llama.cpp CGO initialization
coldStartBuffer := 30 * time.Second
timeout := baseTimeout + coldStartBuffer

attemptCtx, attemptCancel := context.WithTimeout(ctx, timeout)
```

# ### Problem 2: Backend-Configuration in .env.runtime ⚙️

**Datei**: `deploy/compose/.env.runtime`

**FIXED** ✅: Changed `FLUXIBRI_BACKEND=vllm` →
`FLUXIBRI_BACKEND=llama.cpp`

**Aber**: `.env.runtime` wird bei jedem `./fluxibri up --quick` neu
generiert!

**TODO**: Finde wo `.env.runtime` erzeugt wird und fixe den Generator

# ### Problem 3: Flag-Chaos & Redundanz 🚩

**User Observation**: "fluxibri hat viel zu viele gleichartige flags und
kommandos"

**Beispiele**: - `./fluxibri up` vs `./fluxibri dev-up` vs
`./fluxibri devstack` - `./fluxibri ask` vs `./fluxibri prompt` -
`./fluxibri --quick` (❌ existiert nicht!) vs `./fluxibri up --quick`
(✅ funktioniert)

**Notwendig**: CLI-Kommando-Audit und Konsolidierung

# # Nächste Schritte (Priorität)

# ## SOFORT (15 Minuten)

# ### 1. Fix Orchestrator Timeout ⏱️

**Ziel**: Orchestrator wartet lang genug für Worker cold-start

**Änderungen**:

``` bash
# Datei: pkg/orchestrator/worker_cascade.go
# Zeile: ~311 (suche nach "WithTimeout")

# ADD cold-start buffer logic
coldStartBufferSec := viper.GetInt("WORKER_COLD_START_BUFFER_SEC")
if coldStartBufferSec == 0 {
    coldStartBufferSec = 30 // default: 30 seconds extra for CGO init
}

baseTimeout := time.Duration(complexity.TimeoutSeconds()) * time.Second
timeout := baseTimeout + time.Duration(coldStartBufferSec)*time.Second

logging.Logger.Sugar().Infow("⏱️ TIMEOUT_CALCULATION",
    "base_timeout_sec", complexity.TimeoutSeconds(),
    "cold_start_buffer_sec", coldStartBufferSec,
    "total_timeout_sec", timeout.Seconds(),
    "job_id", j.JobID,
)

attemptCtx, attemptCancel := context.WithTimeout(ctx, timeout)
```

**Test**:

``` bash
# Rebuild orchestrator
docker compose -f deploy/compose/docker-compose.yml build --no-cache orchestrator

# Restart
docker compose -p compose restart orchestrator

# Test
./fluxibri ask "What is 2+2?"
```

**Expected**: Answer "4" or "The result is 4" (nicht "unable to derive")

# ### 2. Fix .env.runtime Generation 🔧

**Ziel**: `.env.runtime` sollte `FLUXIBRI_BACKEND=llama.cpp` setzen

**Investigation**:

``` bash
# Finde wo .env.runtime generiert wird
grep -r "env.runtime" scripts/
grep -r "FLUXIBRI_BACKEND" scripts/ | grep -v ".pyc"
```

**Verdächtige Files**: - `scripts/quickstart.sh` -
`scripts/bootstrap/prepare_env.sh` - `cmd/fluxibri/main.go` (TUI up
command)

**Fix Option A - Hardcode**:

``` bash
# In der Datei die .env.runtime erzeugt, add:
echo "FLUXIBRI_BACKEND=llama.cpp" >> deploy/compose/.env.runtime
```

**Fix Option B - Smart Detection**:

``` go
// Auto-detect available backends und wähle llama.cpp wenn vLLM nicht verfügbar
if _, err := http.Get("http://localhost:8000/health"); err != nil {
    // vLLM not available, fallback to llama.cpp
    backend = "llama.cpp"
}
```

# ## KURZ (30 Minuten)

# ### 3. Orchestrator Result-Validation verbessern 📊

**Datei**: `pkg/orchestrator/worker_cascade.go` Zeile \~375+

**Problem**: Orchestrator rejected leere output, aber Worker schreibt
später valide Antwort

**Fix**:

``` go
// AFTER unmarshaling result
logging.Logger.Sugar().Infow("🔍 UNMARSHALED_RESULT",
    "job_id", j.JobID,
    "output_length", len(result.Output),
    "output_preview", truncateString(result.Output, 200),
    "error", result.Error, // ← ADD THIS
)

// NEW: Check for worker errors first
if result.Error != "" {
    logging.Logger.Sugar().Warnw("❌ WORKER_ERROR_RETURNED",
        "job_id", j.JobID,
        "error", result.Error,
    )

    // If HTTP connection error, escalate immediately
    if strings.Contains(result.Error, "connection refused") ||
       strings.Contains(result.Error, "dial tcp") {
        logging.Logger.Sugar().Errorw("🔴 BACKEND_UNAVAILABLE",
            "job_id", j.JobID,
            "error", result.Error,
            "action", "escalating_to_next_tier",
        )

        if currentTier != "big" {
            currentTier = s.escalateTier(currentTier)
            escalated = true
            continue
        }
    }
}

// Then check output
if len(result.Output) == 0 {
    // ... existing logic ...
}
```

# ### 4. Worker Service Cache Problem 🔄

**Problem**: Worker könnte alte HTTP-Service-Instanz cachen

**Investigation**:

``` bash
# Check simpleworker.go getService() caching logic
grep -A 20 "getService.*cache" cmd/simpleworker/simpleworker.go
```

**Possible Fix**:

``` go
// In simpleworker.go getService()
// ADD: Force refresh on backend change
if currentBackend != lastBackend {
    cachedService = nil
    lastBackend = currentBackend
}
```

# ## MITTEL (1-2 Stunden)

# ### 5. CLI Command Cleanup 🧹

**Ziel**: Redundante/verwirrende Commands entfernen

**Audit**:

``` bash
./fluxibri --help | grep -E "^\s+\w+" > commands.txt
# Review und markiere duplicates
```

**Candidates für Removal/Merge**: - `dev-up` + `dev-down` → merge into
`up` with `--dev` flag? - `devstack` → alias für `up --dev`? - `prompt`
→ remove, use only `ask`? - `env` + `env-info` → merge?

**Breaking Changes**: Dokumentiere deprecated commands in CHANGELOG

# ### 6. Model Warm-Up Strategy 🔥

**Ziel**: Reduziere cold-start latency

**Options**:

**A) Preload on Worker Start**:

``` go
// In worker main()
func init() {
    // Preload model during container startup
    logging.Logger.Info("🔥 Warming up model...")
    svc, _ := llm_service.NewFromEnv(modelPath)
    svc.Generate(&GenerateRequest{
        Prompt: "warmup",
        MaxTokens: 1,
    })
    logging.Logger.Info("✅ Model warm")
}
```

**B) Keep-Alive Generation**:

``` go
// Background goroutine
go func() {
    ticker := time.NewTicker(5 * time.Minute)
    for range ticker.C {
        svc.Generate(&GenerateRequest{Prompt: "ping", MaxTokens: 1})
    }
}()
```

**C) Configuration**:

``` bash
# .env
WORKER_WARMUP_ON_START=1
WORKER_KEEPALIVE_INTERVAL_SEC=300
```

# # Erfolgs-Kriterien

# ## Phase 1: Core Fix (SOFORT)

-   [ ] `./fluxibri ask "What is 2+2?"` returns "4" (nicht "unable to
    derive")
-   [ ] Orchestrator logs show `✅ RECEIVED_VALID_OUTPUT` (nicht
    timeout)
-   [ ] Worker logs show CGO initialization (`✅ CGO_LLAMA_INITIALIZED`)
-   [ ] No HTTP connection errors in logs

# ## Phase 2: Stability (KURZ)

-   [ ] 10 consecutive queries succeed ohne timeouts
-   [ ] Average response time \< 15s for simple queries
-   [ ] Worker error rate \< 5%
-   [ ] Orchestrator confidence \> 0.5 for arithmetic questions

# ## Phase 3: Performance (MITTEL)

-   [ ] Cold-start latency \< 15s (first query after restart)
-   [ ] Warm latency \< 5s (subsequent queries)
-   [ ] Model stays loaded (no repeated CGO init)
-   [ ] CLI commands consolidated (\< 20 top-level commands)

# # Debugging Commands

# ## Check Backend Selection:

``` bash
docker logs compose-worker_small-1 2>&1 | grep "BACKEND_SELECTION" | tail -1
```

# ## Check Worker Generation:

``` bash
docker logs compose-worker_small-1 2>&1 | grep "token stream" | tail -20
```

# ## Check Orchestrator Timeout:

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -E "TIMEOUT|timed out" | tail -10
```

# ## Check Redis Result:

``` bash
docker exec compose-redis-1 redis-cli LRANGE "result:<JOB_ID>" 0 0
```

# ## Test Simple Query:

``` bash
time ./fluxibri ask "What is 2+2?"
# Should complete in < 20s with actual answer
```

# # Rollback Plan

Falls Timeout-Änderung Probleme verursacht:

``` bash
# 1. Revert code changes
git checkout pkg/orchestrator/worker_cascade.go

# 2. Rebuild
docker compose -f deploy/compose/docker-compose.yml build orchestrator

# 3. Restart
docker compose -p compose restart orchestrator

# 4. Verify rollback
docker logs compose-orchestrator-1 2>&1 | tail -20
```

# # Nächste Session

# ## Vorbereitung:

1.  Commit current changes (backend fix in .env.runtime)
2.  Create feature branch: `git checkout -b fix/orchestrator-timeout`
3.  Document timeout issue in CHANGELOG unter \[Unreleased\]

# ## Start:

1.  Implement timeout fix in worker_cascade.go
2.  Test with simple query
3.  If successful, proceed to .env.runtime generation fix
4.  Then CLI cleanup audit

------------------------------------------------------------------------

**Status**: Ready for Implementation **Confidence**: 90% (timeout ist
definitiv das Problem) **Risk**: Low (Timeout-Erhöhung hat keine
Breaking Changes)
