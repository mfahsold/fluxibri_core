# 🚀 Fluxibri v2.0 Implementation - Action Plan Woche 1

# # Status: STARTING MONDAY

**Ziel dieser Woche:** Foundations vollständig, OpenAI API Types
definiert, HTTP Server läuft **Deliverable:** Funktionsfähiger API
Server auf Port 8080 mit Health Check **Aufwand:** \~40-50 Stunden (1
Vollzeit-Entwickler)

------------------------------------------------------------------------

# # 📋 Tagesplan (Tag 1-5)

# ## TAG 1 (Monday) - Setup & Planung

# ### 9:00 - 9:30 Uhr \| STANDUP

**Ziele des Tages:** - Repository-Struktur vorbereiten - Go Modules
aktualisieren - Config System verstehen

**Risiken:** - Alte Dependencies blocken? - Viper Config-Struktur
unklar?

------------------------------------------------------------------------

# ### 9:30 - 10:30 Uhr \| TASK 1.1: Repository-Struktur vorbereiten

**Aktivität:** Neue Verzeichnisse erstellen

``` bash
cd /home/codeai/fluxibri_core

# Neue Verzeichnisse für v2.0
mkdir -p pkg/api/v1
mkdir -p pkg/discovery/mdns
mkdir -p cmd/admin
mkdir -p web/admin/{templates,static,js}
mkdir -p deploy/v2
mkdir -p helm/fluxibri/templates
mkdir -p tests/integration

# Bestehendes auflisten (NICHT LÖSCHEN!)
ls -la pkg/orchestrator/
ls -la pkg/scheduler/
ls -la pkg/workerregistry/

echo "✅ Verzeichnisse vorbereitet"
```

**Deliverable:** Saubere Verzeichnis-Struktur **Zeit:** 15 Minuten

------------------------------------------------------------------------

# ### 10:30 - 11:30 Uhr \| TASK 1.2: Go Dependencies aktualisieren

**Aktivität:** Neue Libraries installieren

``` bash
# Neue Dependencies für v2.0
go get github.com/grandcat/zeroconf@v0.0.0-20240527201149-e86882cb7151
go get github.com/google/uuid@v1.6.0

# Ggf. bereits vorhanden
go list -m all | grep -i "gorilla\|mux" || echo "Mux nicht installiert"

# go mod tidy
go mod tidy

# Verify
go mod verify

echo "✅ Dependencies aktualisiert"
```

**Deliverable:** `go.mod` aktualisiert **Zeit:** 30 Minuten

------------------------------------------------------------------------

# ### 11:30 - 12:30 Uhr \| TASK 1.3: Config System analysieren

**Aktivität:** Viper-Integration verstehen

``` bash
# Config-System analysieren
cat pkg/config/config.go | head -50

# Existing Viper usage
grep -r "viper.Get" pkg/ | head -10
grep -r "viper.Set" pkg/ | head -10

# Env vars currently used
grep -r "os.Getenv" pkg/ | head -20
```

**Deliverable:** Verständnis für Config-Hierarchie **Zeit:** 30 Minuten

------------------------------------------------------------------------

# ### 12:30 - 13:30 Uhr \| LUNCH

------------------------------------------------------------------------

# ### 13:30 - 14:30 Uhr \| TASK 1.4: Orchestrator API analysieren

**Aktivität:** Bestehende Orchestrator-Methoden verstehen

``` bash
# Orchestrator-Struktur analysieren
cat pkg/orchestrator/orchestrator.go | head -100

# Wichtige Methoden finden
grep -r "func (o \*Orchestrator)" pkg/orchestrator/ | head -20

# Worker Registry
cat pkg/workerregistry/*.go | head -100

# Energy Manager
grep -r "EnergyStatus\|EnergyManager" pkg/ | head -20
```

**Frage:** - Wie erhält man aktuelle Energie-Status? - Wie wird Task
gescheduled? - Wie lädt man Worker?

**Deliverable:** Dokumentation der bestehenden APIs **Zeit:** 60 Minuten

------------------------------------------------------------------------

# ### 14:30 - 15:30 Uhr \| TASK 1.5: HTTP Server Skeleton bauen

**Aktivität:** Neuer HTTP Server für v2.0 API

``` go
// cmd/orchestrator/http.go (NEU)

package main

import (
    "log/slog"
    "net/http"
    "os"
)

// StartAPIServer startet den HTTP API Server für v2.0
func StartAPIServer(orch *Orchestrator, logger *slog.Logger) error {
    mux := http.NewServeMux()

    // Health Check (Priorität 1)
    mux.HandleFunc("GET /health", handleHealth(logger))

    // OpenAI API Stubs (implementieren wir morgen)
    mux.HandleFunc("POST /v1/chat/completions", handleChatCompletionStub(logger))
    mux.HandleFunc("GET /v1/models", handleModelsStub(logger))

    logger.Info("API server starting", "port", 8080)

    return http.ListenAndServe(":8080", mux)
}

func handleHealth(logger *slog.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusOK)
        w.Write([]byte(`{"status":"ok"}`))
    }
}

func handleChatCompletionStub(logger *slog.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusNotImplemented)
        w.Write([]byte(`{"error":"not implemented"}`))
    }
}

func handleModelsStub(logger *slog.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        w.Write([]byte(`{"object":"list","data":[]}`))
    }
}
```

**In main() aufrufen:**

``` go
// cmd/orchestrator/main.go - hinzufügen
go func() {
    if err := StartAPIServer(orch, logger); err != nil {
        logger.Error("api server failed", "error", err)
    }
}()
```

**Test:**

``` bash
# Nach Build/Start
curl http://localhost:8080/health
# Erwartet: {"status":"ok"}
```

**Deliverable:** HTTP Server läuft auf Port 8080 **Zeit:** 45 Minuten

------------------------------------------------------------------------

# ### 15:30 - 16:30 Uhr \| TASK 1.6: Build & Test

**Aktivität:** Alles zusammen bauen und testen

``` bash
# Build
go build -o orchestrator_bin ./cmd/orchestrator

# Starten
export LOG_LEVEL=debug
./orchestrator_bin

# In separatem Terminal testen
curl http://localhost:8080/health
# Erwartet: {"status":"ok"}
```

**Deliverable:** Skeleton läuft **Zeit:** 45 Minuten

------------------------------------------------------------------------

# ### 16:30 - 17:00 Uhr \| DAILY STANDUP (Ende)

**Was wir erreicht haben:** - ✅ Verzeichnis-Struktur vorbereitet - ✅
Dependencies aktualisiert - ✅ Config System verstanden - ✅
Orchestrator API analysiert - ✅ HTTP Server Skeleton läuft

**Morgen: OpenAI API Types definieren**

------------------------------------------------------------------------

# ## TAG 2 (Tuesday) - OpenAI API Types

# ### 9:00 - 9:30 Uhr \| STANDUP & REVIEW

**Review von Tag 1:** - HTTP Server läuft ✅ - Health Check funktioniert
✅ - Bereit für API Implementation

------------------------------------------------------------------------

# ### 9:30 - 11:30 Uhr \| TASK 2.1: OpenAI API Types definieren

**Aktivität:** Vollständige Type-Definitionen

``` go
// pkg/api/v1/types.go (NEU)

package v1

import "time"

// ChatCompletionRequest - OpenAI format
type ChatCompletionRequest struct {
    Model            string           `json:"model" binding:"required"`
    Messages         []Message        `json:"messages" binding:"required"`
    Temperature      *float64         `json:"temperature"`
    MaxTokens        *int             `json:"max_tokens"`
    TopP             *float64         `json:"top_p"`
    N                *int             `json:"n"`
    Stream           bool             `json:"stream"`
    FluxibriOptions  *FluxibriOptions `json:"fluxibri_options,omitempty"`
}

type FluxibriOptions struct {
    EnergyPreference string `json:"energy_preference,omitempty"` // renewable_only, balanced, cost_optimized
    MaxWaitTime      int    `json:"max_wait_time,omitempty"`     // seconds
    Priority         string `json:"priority,omitempty"`          // low, normal, high
}

type Message struct {
    Role    string `json:"role"`    // system, user, assistant
    Content string `json:"content"`
    Name    string `json:"name,omitempty"`
}

type ChatCompletionResponse struct {
    ID               string             `json:"id"`
    Object           string             `json:"object"` // chat.completion
    Created          int64              `json:"created"`
    Model            string             `json:"model"`
    Choices          []Choice           `json:"choices"`
    Usage            Usage              `json:"usage"`
    FluxibriMetadata *FluxibriMetadata  `json:"fluxibri_metadata,omitempty"`
}

type Choice struct {
    Index        int     `json:"index"`
    Message      Message `json:"message"`
    FinishReason string  `json:"finish_reason"` // stop, length, content_filter
    LogProbs     *struct{} `json:"logprobs,omitempty"`
}

type Usage struct {
    PromptTokens     int `json:"prompt_tokens"`
    CompletionTokens int `json:"completion_tokens"`
    TotalTokens      int `json:"total_tokens"`
}

type FluxibriMetadata struct {
    EnergyUsed       float64 `json:"energy_used_wh"`
    WorkerID         string  `json:"worker_id"`
    BatteryLevelPre  float64 `json:"battery_level_pre"`
    BatteryLevelPost float64 `json:"battery_level_post"`
    SolarProduction  float64 `json:"solar_production_w"`
    ProcessingTime   int64   `json:"processing_time_ms"`
    RenewablePercent float64 `json:"renewable_percent"`
}

// Models API types
type ListModelsResponse struct {
    Object string  `json:"object"` // list
    Data   []Model `json:"data"`
}

type Model struct {
    ID         string   `json:"id"`
    Object     string   `json:"object"` // model
    Created    int64    `json:"created"`
    OwnedBy    string   `json:"owned_by"`
    Backends   []string `json:"backends,omitempty"`
    Workers    []string `json:"workers,omitempty"`
    SizeGB     float64  `json:"size_gb,omitempty"`
    Parameters string   `json:"parameters,omitempty"`
}

// Error response
type ErrorResponse struct {
    Error struct {
        Message string `json:"message"`
        Type    string `json:"type"`
        Param   string `json:"param"`
        Code    string `json:"code"`
    } `json:"error"`
}
```

**Test:**

``` bash
# Compile check
go build -v ./pkg/api/v1

# Types sollten compilieren
```

**Deliverable:** Alle OpenAI Types definiert **Zeit:** 2 Stunden

------------------------------------------------------------------------

# ### 11:30 - 12:30 Uhr \| TASK 2.2: Chat Handler Stub

**Aktivität:** Chat Handler Struktur

``` go
// pkg/api/v1/chat.go (NEU)

package v1

import (
    "encoding/json"
    "log/slog"
    "net/http"
    "time"

    "github.com/google/uuid"
    orch "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

type ChatHandler struct {
    orchestrator *orch.Orchestrator
    logger       *slog.Logger
}

func NewChatHandler(o *orch.Orchestrator, logger *slog.Logger) *ChatHandler {
    return &ChatHandler{
        orchestrator: o,
        logger:       logger,
    }
}

func (h *ChatHandler) HandleChat(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    // Parse request
    var req ChatCompletionRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeErrorResponse(w, 400, "Invalid request: "+err.Error())
        return
    }

    h.logger.Info("chat completion request", "model", req.Model)

    // Validate
    if len(req.Messages) == 0 {
        writeErrorResponse(w, 400, "messages required")
        return
    }

    // TODO: Implementierung morgen

    // Placeholder response
    response := ChatCompletionResponse{
        ID:      "chatcmpl-" + uuid.New().String(),
        Object:  "chat.completion",
        Created: time.Now().Unix(),
        Model:   req.Model,
        Choices: []Choice{
            {
                Index: 0,
                Message: Message{
                    Role:    "assistant",
                    Content: "This is a placeholder response. Full implementation coming soon.",
                },
                FinishReason: "stop",
            },
        },
        Usage: Usage{
            PromptTokens:     10,
            CompletionTokens: 20,
            TotalTokens:      30,
        },
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(response)
}

func writeErrorResponse(w http.ResponseWriter, code int, message string) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(code)

    errResp := ErrorResponse{}
    errResp.Error.Message = message
    errResp.Error.Type = "invalid_request_error"

    json.NewEncoder(w).Encode(errResp)
}
```

**Deliverable:** Chat Handler mit Placeholder **Zeit:** 45 Minuten

------------------------------------------------------------------------

# ### 12:30 - 13:30 Uhr \| LUNCH

------------------------------------------------------------------------

# ### 13:30 - 14:30 Uhr \| TASK 2.3: Models Handler

**Aktivität:** Models API implementieren

``` go
// pkg/api/v1/models.go (NEU)

package v1

import (
    "encoding/json"
    "log/slog"
    "net/http"
    "time"

    orch "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

type ModelsHandler struct {
    orchestrator *orch.Orchestrator
    logger       *slog.Logger
}

func NewModelsHandler(o *orch.Orchestrator, logger *slog.Logger) *ModelsHandler {
    return &ModelsHandler{
        orchestrator: o,
        logger:       logger,
    }
}

func (h *ModelsHandler) HandleModels(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    ctx := r.Context()

    h.logger.Info("models request")

    // TODO: Get all workers and aggregate models
    // For now: return empty list (will add real logic when Worker Registry ready)

    response := ListModelsResponse{
        Object: "list",
        Data:   make([]Model, 0),
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(response)
}
```

**Deliverable:** Models Handler mit Placeholder **Zeit:** 45 Minuten

------------------------------------------------------------------------

# ### 14:30 - 15:30 Uhr \| TASK 2.4: HTTP Routes registrieren

**Aktivität:** API Endpoints im HTTP Server anmelden

``` go
// cmd/orchestrator/http.go - Update

package main

import (
    "log/slog"
    "net/http"

    api "github.com/mfahsold/fluxibri_core/pkg/api/v1"
)

func StartAPIServer(orch *Orchestrator, logger *slog.Logger) error {
    mux := http.NewServeMux()

    // Health
    mux.HandleFunc("GET /health", api.NewHealthHandler(orch, logger).HandleHealth)

    // Chat Completions (Priority 1)
    chatHandler := api.NewChatHandler(orch, logger)
    mux.HandleFunc("POST /v1/chat/completions", chatHandler.HandleChat)

    // Models (Priority 1)
    modelsHandler := api.NewModelsHandler(orch, logger)
    mux.HandleFunc("GET /v1/models", modelsHandler.HandleModels)

    logger.Info("API server starting", "port", 8080)

    return http.ListenAndServe(":8080", mux)
}
```

**Deliverable:** Alle Routes registriert **Zeit:** 30 Minuten

------------------------------------------------------------------------

# ### 15:30 - 16:30 Uhr \| TASK 2.5: Testing & Validation

**Aktivität:** API testen

``` bash
# Build
go build -o orchestrator_bin ./cmd/orchestrator

# Run
export LOG_LEVEL=debug
./orchestrator_bin &

# Wait for startup
sleep 2

# Test Health
curl http://localhost:8080/health
# Expected: {"status":"ok"}

# Test Models
curl http://localhost:8080/v1/models
# Expected: {"object":"list","data":[]}

# Test Chat (will be placeholder)
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama2-7b",
    "messages": [{"role": "user", "content": "test"}]
  }'
# Expected: {"id":"chatcmpl-xxx","choices":[{"message":{"content":"placeholder"}}]}

# Cleanup
pkill orchestrator_bin
```

**Deliverable:** API antwortet korrekt **Zeit:** 45 Minuten

------------------------------------------------------------------------

# ### 16:30 - 17:00 Uhr \| DAILY STANDUP (Ende)

**Was wir erreicht haben:** - ✅ OpenAI API Types vollständig
definiert - ✅ Chat Handler Struktur - ✅ Models Handler - ✅ Health
Check - ✅ API antwortet korrekt (mit Placeholder-Logik)

**Status:** Checkpoint 1 zu 50% abgeschlossen **Morgen:** Chat Handler
mit echter Orchestrator-Integration

------------------------------------------------------------------------

# ## TAG 3-5: Weitere Implementierung

**TAG 3 (Wednesday):** - Chat Handler vollständig implementieren -
Orchestrator-Integration - Task Scheduling - Checkpoint 1 validieren

**TAG 4 (Thursday):** - Docker Compose Setup - Integration Testing -
Open Web UI Test

**TAG 5 (Friday):** - Buffer für unerwartete Issues - v2.0
Dokumentation - Phase 1 Abschluss

------------------------------------------------------------------------

# # ✅ Checkpoint 1: OpenAI API Ready

**Erfolgs-Kriterien (Freitag Abend):**

-   ✅ POST /v1/chat/completions funktioniert
-   ✅ GET /v1/models gibt Worker-Modelle zurück
-   ✅ GET /health antwortet
-   ✅ Response enthält fluxibri_metadata
-   ✅ Open Web UI kann Backend nutzen

**Validation Script:**

``` bash
# !/bin/bash
# tests/validate_phase1.sh

echo "🔍 Validating Phase 1: OpenAI API"

# 1. Health
echo "✓ Testing /health..."
curl -s http://localhost:8080/health | jq .

# 2. Models
echo "✓ Testing /v1/models..."
curl -s http://localhost:8080/v1/models | jq '.data | length'

# 3. Chat Completions
echo "✓ Testing /v1/chat/completions..."
curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama2-7b",
    "messages": [{"role": "user", "content": "test"}]
  }' | jq '.choices[0].message.content'

# 4. Metadata
echo "✓ Checking fluxibri_metadata..."
curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama2-7b",
    "messages": [{"role": "user", "content": "test"}]
  }' | jq '.fluxibri_metadata'

echo "✅ Phase 1 Validation Complete!"
```

------------------------------------------------------------------------

# # 📚 Ressourcen

**OpenAI API Spec:** -
https://platform.openai.com/docs/api-reference/chat/create -
https://platform.openai.com/docs/api-reference/models/list

**Go HTTP Best Practices:** - https://pkg.go.dev/net/http

**Fluxibri Existing:** - pkg/orchestrator/orchestrator.go -
pkg/workerregistry/ - pkg/config/

------------------------------------------------------------------------

# # 🎯 Nächste Woche

Nach Phase 1 Abschluss (Freitag):

**Woche 2 (Phase 2):** - mDNS Discovery implementieren - Worker
Auto-Registration - Checkpoint 2 validieren

**Woche 3-4 (Phase 3):** - Admin Dashboard - Go Templates - Checkpoint 3
validieren

**Woche 5+ (Phase 4+):** - Docker Compose Production - Kubernetes Helm
Chart - Full Testing Suite

------------------------------------------------------------------------

# # 🆘 Troubleshooting

**"Port 8080 already in use?"**

``` bash
lsof -i :8080
kill -9 <PID>
```

**"Import errors?"**

``` bash
go mod tidy
go mod verify
```

**"Build failures?"**

``` bash
go clean -cache
go build -v ./pkg/api/v1
```

------------------------------------------------------------------------

**Viel Erfolg! 🚀**

*Dieser Plan ist für 1 Vollzeit-Entwickler ausgelegt. Bei 2 Entwicklern
kann parallel an Discovery/Admin gearbeitet werden.*
