# Fluxibri v2.0 Migration Strategy

# # 🎯 Executive Summary

**Vom Standalone Platform zu Backend-Provider:** - ❌ Entfernen: Eigenes
Web UI, User-facing CLI, User Management - ✅ Behalten: Energy Manager,
Scheduler, Worker Registry, Orchestrator Core - ✅ Hinzufügen: OpenAI
API Compatibility Layer, mDNS Discovery, Admin Dashboard

**Geschätzter Aufwand:** 550-850 Entwicklerstunden **Timeline:** 3-5
Monate mit 1 Entwickler (oder 6-10 Wochen mit 2 Entwicklern)

------------------------------------------------------------------------

# # 1. Bestandsaufnahme: Was existiert bereits

# ## 1.1 Vorhandene Komponenten (Zu Behalten)

  -------------------------------------------------------------------------------------------------------
  Komponente               Pfad                                   Status           Für v2.0
  ------------------------ -------------------------------------- ---------------- ----------------------
  **Orchestrator Core**    `pkg/orchestrator/`                    ✅ Existiert     Wird umhüllt von
                                                                                   OpenAI API

  **Energy Manager**       `pkg/orchestrator/energy_manager.go`   ✅ Existiert     Direkt genutzt

  **Scheduler**            `pkg/scheduler/`                       ✅ Existiert     Keine Änderung

  **Worker Registry**      `pkg/workerregistry/`                  ✅ Existiert     Mit mDNS erweitern

  **Discovery**            `pkg/discovery/`                       ⚠️ Teilweise     Für mDNS erweitern

  **gRPC Utils**           `pkg/grpcutil/`                        ✅ Existiert     Für
                                                                                   Worker-Kommunikation

  **Config System**        `pkg/config/`                          ✅ Existiert     Viper-basiert (gut!)

  **Metrics**              `pkg/metrics/`                         ✅ Existiert     Auf v2.0 anpassen

  **Logging**              `pkg/logging/`                         ✅ Existiert     Zu strukturiellem
                                                                                   Format

  **Redis Integration**    `pkg/redis/`, `pkg/redisstream/`       ✅ Existiert     Für Job-Queue
  -------------------------------------------------------------------------------------------------------

# ## 1.2 Zu Entfernen / Minimieren

  Komponente              Pfad                     Grund
  ----------------------- ------------------------ -------------------------
  Web UI (Svelte)         `web/`, `cmd/ui/`        v2.0 nutzt Open Web UI
  CLI User Tool           `cmd/ask/`               v2.0 = Backend-only
  User Management         `pkg/auth/`, User-APIs   Nicht mehr nötig
  Session Management      `pkg/session/`           Open Web UI handled das
  Custom Chat Interface   Verschiedene             Open Web UI handles

# ## 1.3 Neue Komponenten (Zu Bauen)

  -------------------------------------------------------------------------------------------
  Komponente             Pfad                           Priorität            Aufwand
  ---------------------- ------------------------------ -------------------- ----------------
  **OpenAI API Layer**   `pkg/api/v1/`                  P1                   80-120h

  **mDNS Worker          `pkg/discovery/mdns.go`        P1                   40-60h
  Discovery**                                                                

  **Admin Dashboard**    `cmd/admin/`, `web/admin/`     P1                   60-80h

  **Energy Source        `pkg/energy/` (erweitern)      P1                   80-120h
  Integration**                                                              

  **OpenAI Models API**  `pkg/api/v1/models.go`         P1                   20-30h

  **Open Web UI Plugin** `plugins/fluxibri-energy.js`   P2                   30-40h

  **Kubernetes Helm      `helm/fluxibri/`               P2                   40-60h
  Chart**                                                                    

  **Docker Compose       `deploy/compose/v2/`           P1                   20-30h
  (v2.0)**                                                                   
  -------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 2. Detaillierter Migrations-Fahrplan

# ## Phase 1: Foundations (Woche 1-2)

# ### 1.1 Repository-Struktur vorbereiten

``` bash
# Neue Verzeichnisse erstellen
mkdir -p pkg/api/v1
mkdir -p pkg/discovery/mdns
mkdir -p cmd/admin
mkdir -p web/admin/templates
mkdir -p web/admin/static
mkdir -p deploy/v2
mkdir -p helm/fluxibri

# Bestehende Struktur
# pkg/orchestrator/        → Bleibt unverändert
# pkg/scheduler/           → Bleibt unverändert
# pkg/workerregistry/      → Wird erweitert
# pkg/energy/              → Wird erweitert für v2.0 APIs
```

**Deliverable:** Saubere Verzeichnis-Hierarchie für v2.0

# ### 1.2 Go Modules & Dependencies

``` bash
# Neue Dependencies für v2.0 (zu go.mod hinzufügen)
go get github.com/grandcat/zeroconf              # mDNS
go get github.com/gorilla/mux                    # HTTP Router (alt: std library)
go get github.com/google/uuid                    # UUID generation
go get github.com/grpc-ecosystem/go-grpc-middleware  # gRPC Middleware

# Ggf. entfernen (alte Web UI):
# go mod tidy  # Entfernt ungenutzten Code
```

**Deliverable:** `go.mod` aktualisiert für v2.0 Dependencies

# ### 1.3 Config System erweitern

``` go
// pkg/config/config.go - v2.0 Config hinzufügen

type ConfigV2 struct {
    // API Layer
    APIPort           int    `default:"8080"`
    AdminPort         int    `default:"8081"`
    AdminUsername     string `default:"admin"`
    AdminPassword     string `envvar:"ADMIN_PASSWORD"` // Kein Default!

    // mDNS Discovery
    MDNSEnabled       bool   `default:"true"`
    MDNSDomain        string `default:"local."`
    MDNSScanInterval  time.Duration `default:"30s"`

    // Energy Sources
    EnergySourceURL   string `default:"http://localhost:9000"` // OpenEMS, etc.

    // Worker gRPC
    WorkerGRPCPort    int    `default:"9090"`

    // Database
    DBHost            string `default:"localhost"`
    DBPort            int    `default:"5432"`
    DBName            string `default:"fluxibri"`
    DBUser            string `default:"fluxibri"`
    DBPassword        string `envvar:"DB_PASSWORD"` // Kein Default!
}

// In main:
// config.LoadAll()  // Bestehende Viper-Integration nutzen
// cfg := &ConfigV2{}
// viper.Unmarshal(cfg)  // In v2.0 Config-Struktur
```

**Deliverable:** Config-System für v2.0 ready

# ### 1.4 HTTP Server Setup (Basis)

``` go
// cmd/orchestrator/main.go - v2.0 Anpassung

package main

import (
    "net/http"
    "github.com/mfahsold/fluxibri_core/pkg/api/v1"
)

func main() {
    // Bestehende Orchestrator-Logik
    orch := setupOrchestrator()

    // NEW: v2.0 HTTP API
    apiRouter := http.NewServeMux()

    // OpenAI API Endpoints (Priorität 1)
    apiRouter.HandleFunc("POST /v1/chat/completions",
        v1.NewChatHandler(orch).Handle)
    apiRouter.HandleFunc("GET /v1/models",
        v1.NewModelsHandler(orch).Handle)

    // Health check
    apiRouter.HandleFunc("GET /health",
        v1.NewHealthHandler(orch).Handle)

    // Admin Dashboard
    adminRouter := http.NewServeMux()
    adminRouter.HandleFunc("GET /admin",
        admin.NewDashboardHandler(orch).Handle)

    // Start beide Server
    go http.ListenAndServe(":8080", apiRouter)
    go http.ListenAndServe(":8081", adminRouter)

    // Warte indefinit
    select {}
}
```

**Deliverable:** Grundgerüst für HTTP Server mit v2.0 Endpoints

------------------------------------------------------------------------

# ## Phase 2: OpenAI API Compatibility Layer (Woche 3-4)

# ### 2.1 OpenAI Request/Response Types

``` go
// pkg/api/v1/types.go

package v1

import "time"

// OpenAI API Types
type ChatCompletionRequest struct {
    Model       string      `json:"model" binding:"required"`
    Messages    []Message   `json:"messages" binding:"required"`
    Temperature *float64    `json:"temperature"`
    MaxTokens   *int        `json:"max_tokens"`
    TopP        *float64    `json:"top_p"`
    N           *int        `json:"n"`
    Stream      bool        `json:"stream"`

    // v2.0 Extensions
    FluxibriOptions *FluxibriOptions `json:"fluxibri_options,omitempty"`
}

type FluxibriOptions struct {
    EnergyPreference string `json:"energy_preference,omitempty"` // "renewable_only", "balanced", "cost_optimized"
    MaxWaitTime      int    `json:"max_wait_time,omitempty"`     // Sekunden
    Priority         string `json:"priority,omitempty"`          // "low", "normal", "high"
}

type Message struct {
    Role    string `json:"role"`
    Content string `json:"content"`
    Name    string `json:"name,omitempty"`
}

type ChatCompletionResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"` // "chat.completion"
    Created int64    `json:"created"`
    Model   string   `json:"model"`
    Choices []Choice `json:"choices"`
    Usage   Usage    `json:"usage"`

    // v2.0 Metadata
    FluxibriMetadata *FluxibriMetadata `json:"fluxibri_metadata,omitempty"`
}

type Choice struct {
    Index        int     `json:"index"`
    Message      Message `json:"message"`
    FinishReason string  `json:"finish_reason"` // "stop", "length", "content_filter"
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

// Models API
type ListModelsResponse struct {
    Object string  `json:"object"` // "list"
    Data   []Model `json:"data"`
}

type Model struct {
    ID         string   `json:"id"`
    Object     string   `json:"object"` // "model"
    Created    int64    `json:"created"`
    OwnedBy    string   `json:"owned_by"`
    Backends   []string `json:"backends,omitempty"`
    Workers    []string `json:"workers,omitempty"`
    SizeGB     float64  `json:"size_gb,omitempty"`
    Parameters string   `json:"parameters,omitempty"`
}
```

**Deliverable:** Vollständige OpenAI API Types für v2.0

# ### 2.2 Chat Completions Handler

``` go
// pkg/api/v1/chat.go

package v1

import (
    "context"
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

func (h *ChatHandler) Handle(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    // 1. Parse Request
    var req ChatCompletionRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "Invalid request: "+err.Error(), http.StatusBadRequest)
        return
    }

    h.logger.Info("chat completion request",
        "model", req.Model,
        "messages", len(req.Messages),
        "stream", req.Stream,
    )

    // 2. Validate
    if len(req.Messages) == 0 {
        http.Error(w, "messages required", http.StatusBadRequest)
        return
    }

    ctx := r.Context()

    // 3. Extract prompt
    prompt := extractPrompt(req.Messages)

    // 4. Get energy status
    energyStatus, err := h.orchestrator.GetEnergyStatus(ctx)
    if err != nil {
        h.logger.Error("failed to get energy status", "error", err)
        http.Error(w, "Energy manager unavailable", http.StatusServiceUnavailable)
        return
    }

    // 5. Find suitable worker
    workers, err := h.orchestrator.GetAvailableWorkers(ctx, req.Model)
    if err != nil || len(workers) == 0 {
        h.logger.Warn("no available workers", "model", req.Model)
        http.Error(w, "No workers available for model", http.StatusServiceUnavailable)
        return
    }

    // 6. Schedule task (energy-aware)
    task := &orch.Task{
        Type:     orch.TaskTypeInference,
        ModelID:  req.Model,
        Prompt:   prompt,
        Created:  time.Now(),
    }

    // Apply Fluxibri options if provided
    if req.FluxibriOptions != nil {
        task.EnergyPreference = req.FluxibriOptions.EnergyPreference
        task.Priority = req.FluxibriOptions.Priority
    }

    schedulingDecision, err := h.orchestrator.ScheduleTask(ctx, task, workers, energyStatus)
    if err != nil {
        h.logger.Error("scheduling failed", "error", err)
        http.Error(w, "Scheduling failed", http.StatusInternalServerError)
        return
    }

    // 7. Execute on worker
    result, err := h.orchestrator.ExecuteOnWorker(ctx, schedulingDecision.WorkerID, task)
    if err != nil {
        h.logger.Error("execution failed",
            "worker", schedulingDecision.WorkerID,
            "error", err,
        )
        http.Error(w, "Execution failed", http.StatusInternalServerError)
        return
    }

    // 8. Get updated energy status
    energyStatusPost, _ := h.orchestrator.GetEnergyStatus(ctx)

    // 9. Build response
    response := &ChatCompletionResponse{
        ID:      "chatcmpl-" + uuid.New().String(),
        Object:  "chat.completion",
        Created: time.Now().Unix(),
        Model:   req.Model,
        Choices: []Choice{
            {
                Index: 0,
                Message: Message{
                    Role:    "assistant",
                    Content: result.Content,
                },
                FinishReason: "stop",
            },
        },
        Usage: Usage{
            PromptTokens:     result.PromptTokens,
            CompletionTokens: result.CompletionTokens,
            TotalTokens:      result.TotalTokens,
        },
        FluxibriMetadata: &FluxibriMetadata{
            EnergyUsed:       result.EnergyUsed,
            WorkerID:         schedulingDecision.WorkerID,
            BatteryLevelPre:  energyStatus.BatteryLevel,
            BatteryLevelPost: energyStatusPost.BatteryLevel,
            SolarProduction:  energyStatus.SolarProduction,
            ProcessingTime:   result.Duration.Milliseconds(),
            RenewablePercent: calculateRenewablePercent(result),
        },
    }

    // 10. Send response
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(response)
}

func extractPrompt(messages []Message) string {
    // Extract last user message as prompt
    for i := len(messages) - 1; i >= 0; i-- {
        if messages[i].Role == "user" {
            return messages[i].Content
        }
    }
    return ""
}

func calculateRenewablePercent(result *orch.ExecutionResult) float64 {
    if result.EnergySource == "solar" {
        return 100.0
    }
    if result.EnergySource == "battery" {
        return 50.0 // Heuristic
    }
    return 0.0
}
```

**Deliverable:** Funktionsfähiger Chat Completions Handler

# ### 2.3 Models Handler

``` go
// pkg/api/v1/models.go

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

func (h *ModelsHandler) Handle(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    ctx := r.Context()

    // Get all workers
    workers, err := h.orchestrator.GetAllWorkers(ctx)
    if err != nil {
        h.logger.Error("failed to get workers", "error", err)
        http.Error(w, "Internal server error", http.StatusInternalServerError)
        return
    }

    // Aggregate models from all workers
    modelMap := make(map[string]*Model)

    for _, worker := range workers {
        for _, model := range worker.AvailableModels {
            if existing, ok := modelMap[model.ID]; ok {
                // Merge: add worker to list
                existing.Workers = append(existing.Workers, worker.ID)
            } else {
                modelMap[model.ID] = &Model{
                    ID:         model.ID,
                    Object:     "model",
                    Created:    time.Now().Unix(),
                    OwnedBy:    "fluxibri",
                    Backends:   []string{worker.Backend},
                    Workers:    []string{worker.ID},
                    SizeGB:     model.SizeGB,
                    Parameters: model.Parameters,
                }
            }
        }
    }

    // Convert to slice
    models := make([]Model, 0, len(modelMap))
    for _, model := range modelMap {
        models = append(models, *model)
    }

    response := ListModelsResponse{
        Object: "list",
        Data:   models,
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(response)
}
```

**Deliverable:** Vollständiger Models Handler

# ### 2.4 Health Check Handler

``` go
// pkg/api/v1/health.go

package v1

import (
    "encoding/json"
    "net/http"
    "time"

    orch "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

type HealthHandler struct {
    orchestrator *orch.Orchestrator
}

func NewHealthHandler(o *orch.Orchestrator) *HealthHandler {
    return &HealthHandler{orchestrator: o}
}

type HealthResponse struct {
    Status    string    `json:"status"` // "ok", "degraded", "unhealthy"
    Timestamp int64     `json:"timestamp"`
    Workers   int       `json:"workers"`
    Models    int       `json:"models"`
    QueueSize int       `json:"queue_size"`
    Details   map[string]string `json:"details,omitempty"`
}

func (h *HealthHandler) Handle(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context()

    workers, _ := h.orchestrator.GetAllWorkers(ctx)
    status := "ok"

    if len(workers) == 0 {
        status = "unhealthy"
    } else if len(workers) < 2 {
        status = "degraded"
    }

    response := HealthResponse{
        Status:    status,
        Timestamp: time.Now().Unix(),
        Workers:   len(workers),
        QueueSize: h.orchestrator.GetQueueSize(),
    }

    w.Header().Set("Content-Type", "application/json")

    statusCode := http.StatusOK
    if status == "unhealthy" {
        statusCode = http.StatusServiceUnavailable
    }

    w.WriteHeader(statusCode)
    json.NewEncoder(w).Encode(response)
}
```

**Deliverable:** Health Check Endpoint ready

------------------------------------------------------------------------

# ## Phase 3: Worker Discovery via mDNS (Woche 5)

# ### 3.1 mDNS Discovery Service

``` go
// pkg/discovery/mdns.go

package discovery

import (
    "context"
    "fmt"
    "log/slog"
    "time"

    "github.com/grandcat/zeroconf"
    wr "github.com/mfahsold/fluxibri_core/pkg/workerregistry"
)

type MDNSDiscovery struct {
    registry   wr.WorkerRegistry
    logger     *slog.Logger
    domain     string
    scanInterv time.Duration
}

func NewMDNSDiscovery(registry wr.WorkerRegistry, logger *slog.Logger) *MDNSDiscovery {
    return &MDNSDiscovery{
        registry:   registry,
        logger:     logger,
        domain:     "local.",
        scanInterv: 30 * time.Second,
    }
}

func (md *MDNSDiscovery) Start(ctx context.Context) error {
    md.logger.Info("starting mDNS worker discovery")

    // Create resolver
    resolver, err := zeroconf.NewResolver(nil)
    if err != nil {
        return fmt.Errorf("failed to create mDNS resolver: %w", err)
    }

    entries := make(chan *zeroconf.ServiceEntry)

    // Browse for Fluxibri workers
    go func() {
        err := resolver.Browse(ctx, "_fluxibri-worker._tcp", md.domain, entries)
        if err != nil {
            md.logger.Error("mDNS browse failed", "error", err)
        }
    }()

    // Process discovered entries
    go func() {
        for entry := range entries {
            md.processDiscoveredWorker(ctx, entry)
        }
    }()

    // Periodic heartbeat check for offline workers
    go md.periodicHealthCheck(ctx)

    return nil
}

func (md *MDNSDiscovery) processDiscoveredWorker(ctx context.Context, entry *zeroconf.ServiceEntry) {
    md.logger.Info("discovered worker via mDNS",
        "instance", entry.Instance,
        "ip", entry.AddrIPv4,
        "port", entry.Port,
    )

    if len(entry.AddrIPv4) == 0 {
        md.logger.Warn("no IPv4 address for worker", "instance", entry.Instance)
        return
    }

    workerID := entry.Instance
    endpoint := fmt.Sprintf("http://%s:%d", entry.AddrIPv4[0], entry.Port)

    // Try to fetch capabilities
    capabilities, err := md.fetchCapabilities(ctx, endpoint)
    if err != nil {
        md.logger.Warn("failed to fetch worker capabilities",
            "worker", workerID,
            "error", err,
        )
        return
    }

    // Register worker
    worker := &wr.Worker{
        ID:           workerID,
        Hostname:     entry.HostName,
        Endpoint:     endpoint,
        Status:       wr.StatusOnline,
        Capabilities: capabilities,
        LastSeen:     time.Now(),
    }

    if err := md.registry.RegisterWorker(ctx, worker); err != nil {
        md.logger.Error("failed to register worker",
            "worker", workerID,
            "error", err,
        )
    } else {
        md.logger.Info("worker registered",
            "worker", workerID,
            "models", len(capabilities.SupportedModels),
        )
    }
}

func (md *MDNSDiscovery) fetchCapabilities(ctx context.Context, endpoint string) (*wr.Capabilities, error) {
    // HTTP GET to worker's /capabilities endpoint
    // (Worker muss diesen Endpoint exponieren)

    // Placeholder: Return mock capabilities
    return &wr.Capabilities{
        Backend:          "llama.cpp",
        SupportedModels:  []string{"llama2-7b", "mistral-7b"},
        MaxTokens:        2048,
        MaxConcurrent:    1,
    }, nil
}

func (md *MDNSDiscovery) periodicHealthCheck(ctx context.Context) {
    ticker := time.NewTicker(md.scanInterv)
    defer ticker.Stop()

    for {
        select {
        case <-ticker.C:
            // Periodically check all registered workers
            workers, err := md.registry.GetAllWorkers(ctx)
            if err != nil {
                md.logger.Error("failed to get workers", "error", err)
                continue
            }

            for _, worker := range workers {
                if time.Since(worker.LastSeen) > 2*md.scanInterv {
                    md.logger.Warn("worker heartbeat timeout",
                        "worker", worker.ID,
                        "last_seen", worker.LastSeen,
                    )
                    // Mark as offline or remove
                    md.registry.MarkWorkerOffline(ctx, worker.ID)
                }
            }
        case <-ctx.Done():
            return
        }
    }
}
```

**Deliverable:** Funktionsfähige mDNS Discovery für Workers

# ### 3.2 Worker-Seite: mDNS Announcement

``` go
// pkg/workerbase/agent.go - mDNS Announcement hinzufügen

package workerbase

import (
    "github.com/grandcat/zeroconf"
    "log/slog"
)

func (wa *WorkerAgent) announceViaMDNS(log *slog.Logger) error {
    log.Info("announcing worker via mDNS",
        "worker_id", wa.config.WorkerID,
        "port", wa.config.Port,
    )

    server, err := zeroconf.Register(
        wa.config.WorkerID,          // Instance name
        "_fluxibri-worker._tcp",     // Service type
        "local.",                    // Domain
        wa.config.Port,              // Port
        []string{                    // TXT records
            "backend=" + wa.config.Backend,
            "version=2.0",
        },
        nil,
    )
    if err != nil {
        return err
    }

    wa.mdnsServer = server
    log.Info("worker announced via mDNS")

    return nil
}

// In main cleanup:
defer wa.mdnsServer.Shutdown()
```

**Deliverable:** Workers können sich via mDNS ankündigen

------------------------------------------------------------------------

# ## Phase 4: Admin Dashboard (Woche 6-7)

# ### 4.1 Admin Dashboard Handler Structure

``` go
// cmd/admin/main.go

package main

import (
    "html/template"
    "log/slog"
    "net/http"
    "os"

    orch "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

type AdminServer struct {
    orchestrator *orch.Orchestrator
    logger       *slog.Logger
    templates    *template.Template
}

func main() {
    // Setup
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

    // Load orchestrator instance
    // (könnte über gRPC-Client kommunizieren, oder gemeinsamen Process)

    // Load templates
    templates, err := template.ParseGlob("web/admin/templates/*.html")
    if err != nil {
        logger.Error("failed to parse templates", "error", err)
        os.Exit(1)
    }

    server := &AdminServer{
        logger:    logger,
        templates: templates,
    }

    // Routes
    mux := http.NewServeMux()

    // Dashboard
    mux.HandleFunc("GET /admin", server.handleDashboard)
    mux.HandleFunc("GET /admin/", server.handleDashboard)

    // Workers
    mux.HandleFunc("GET /admin/workers", server.handleWorkersPage)
    mux.HandleFunc("GET /api/admin/workers", server.handleWorkersAPI)

    // Energy
    mux.HandleFunc("GET /admin/energy", server.handleEnergyPage)
    mux.HandleFunc("GET /api/admin/energy/status", server.handleEnergyStatus)

    // Policies
    mux.HandleFunc("GET /admin/policies", server.handlePoliciesPage)
    mux.HandleFunc("POST /api/admin/policies", server.handleUpdatePolicies)

    // Static files
    mux.Handle("GET /admin/static/", http.StripPrefix("/admin/static/", http.FileServer(http.Dir("web/admin/static"))))

    // Start server
    logger.Info("starting admin dashboard",
        "port", 8081,
    )

    if err := http.ListenAndServe(":8081", mux); err != nil {
        logger.Error("admin server failed", "error", err)
        os.Exit(1)
    }
}

func (s *AdminServer) handleDashboard(w http.ResponseWriter, r *http.Request) {
    data := map[string]interface{}{
        "Title": "Fluxibri Dashboard",
    }

    s.templates.ExecuteTemplate(w, "dashboard.html", data)
}

func (s *AdminServer) handleWorkersPage(w http.ResponseWriter, r *http.Request) {
    data := map[string]interface{}{
        "Title": "Worker Management",
    }

    s.templates.ExecuteTemplate(w, "workers.html", data)
}

func (s *AdminServer) handleWorkersAPI(w http.ResponseWriter, r *http.Request) {
    // Return JSON of all workers for AJAX
    // (siehe nächster Punkt)
}

// ... weitere Handler
```

**Deliverable:** Admin Dashboard Handler Struktur

# ### 4.2 Go Templates für Dashboard

``` html
<!-- web/admin/templates/base.html -->
<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.Title}} - Fluxibri Admin</title>
    <link rel="stylesheet" href="/admin/static/style.css">
</head>
<body>
    <div class="sidebar">
        <div class="logo">⚡ Fluxibri</div>
        <nav>
            <a href="/admin" class="nav-item active">Dashboard</a>
            <a href="/admin/workers" class="nav-item">Workers</a>
            <a href="/admin/energy" class="nav-item">Energy Sources</a>
            <a href="/admin/policies" class="nav-item">Policies</a>
            <a href="/admin/health" class="nav-item">Health</a>
        </nav>
    </div>

    <div class="main-content">
        <div class="header">
            <h1>{{.Title}}</h1>
            <div class="user-info">Admin <a href="/logout">[Logout]</a></div>
        </div>

        <div class="content">
            {{template "content" .}}
        </div>
    </div>
</body>
</html>

<!-- web/admin/templates/dashboard.html -->
{{define "content"}}
<div class="dashboard-grid">
    <div class="widget">
        <h2>Energy Status</h2>
        <div class="energy-display">
            <div class="metric">
                <span class="label">Battery:</span>
                <span class="value" id="battery-level">--</span>%
            </div>
            <div class="metric">
                <span class="label">Solar Production:</span>
                <span class="value" id="solar-production">--</span> W
            </div>
        </div>
    </div>

    <div class="widget">
        <h2>System Health</h2>
        <div class="health-display">
            <div class="status" id="api-status">API: --</div>
            <div class="status" id="workers-status">Workers: --</div>
            <div class="status" id="queue-status">Queue: --</div>
        </div>
    </div>

    <div class="widget wide">
        <h2>Recent Tasks</h2>
        <table id="tasks-table">
            <thead>
                <tr>
                    <th>Time</th>
                    <th>Model</th>
                    <th>Worker</th>
                    <th>Energy</th>
                    <th>Duration</th>
                </tr>
            </thead>
            <tbody>
                <!-- Dynamisch gefüllt -->
            </tbody>
        </table>
    </div>
</div>

<script>
    // Auto-refresh dashboard every 5 seconds
    setInterval(async () => {
        const resp = await fetch('/api/admin/energy/status');
        const data = await resp.json();

        document.getElementById('battery-level').textContent =
            Math.round(data.battery_level);
        document.getElementById('solar-production').textContent =
            Math.round(data.solar_production);
    }, 5000);
</script>
{{end}}
```

**Deliverable:** Basis-HTML für Admin Dashboard

------------------------------------------------------------------------

# ## Phase 5: Docker Compose & Deployment (Woche 8)

# ### 5.1 Docker Compose v2.0

``` yaml
# deploy/v2/docker-compose.yml

version: '3.8'

services:
# Orchestrator + API
  fluxibri-orchestrator:
    build:
      context: ../..
      dockerfile: Dockerfile.orchestrator
    ports:
      - "8080:8080"   # API
      - "8081:8081"   # Admin Dashboard
      - "9090:9090"   # gRPC for workers
    environment:
      - LOG_LEVEL=debug
      - ADMIN_USERNAME=admin
      - ADMIN_PASSWORD=${ADMIN_PASSWORD:-changeme}
      - POSTGRES_HOST=postgres
      - POSTGRES_USER=fluxibri
      - POSTGRES_PASSWORD=${DB_PASSWORD:-fluxibri}
      - REDIS_URL=redis://redis:6379/0
      - ENERGY_SOURCE_OPENEMS_ENDPOINT=http://192.168.1.50:8080
    depends_on:
      - postgres
      - redis
    volumes:
      - fluxibri-data:/var/lib/fluxibri
      - ./config:/etc/fluxibri:ro
    networks:
      - fluxibri
    restart: unless-stopped

# Database
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: fluxibri
      POSTGRES_USER: fluxibri
      POSTGRES_PASSWORD: ${DB_PASSWORD:-fluxibri}
    volumes:
      - postgres-data:/var/lib/postgresql/data
    networks:
      - fluxibri
    restart: unless-stopped

# Cache
  redis:
    image: redis:7-alpine
    volumes:
      - redis-data:/data
    networks:
      - fluxibri
    restart: unless-stopped

# Mock Worker (für Testing)
  mock-worker:
    build:
      context: ../..
      dockerfile: Dockerfile.worker
    environment:
      - ORCHESTRATOR_ENDPOINT=fluxibri-orchestrator:9090
      - WORKER_ID=mock-worker-1
      - BACKEND=llama.cpp
      - MODELS=llama2-7b,mistral-7b
    depends_on:
      - fluxibri-orchestrator
    networks:
      - fluxibri
    restart: unless-stopped

volumes:
  fluxibri-data:
  postgres-data:
  redis-data:

networks:
  fluxibri:
    driver: bridge
```

**Deliverable:** Production-ready Docker Compose für v2.0

# ### 5.2 Quick Start Script

``` bash
# !/bin/bash
# deploy/v2/start.sh

set -e

echo "🚀 Starting Fluxibri v2.0..."

# Create .env if not exists
if [ ! -f .env ]; then
    cp .env.example .env
    echo "📝 Created .env file - please edit with your config"
    exit 1
fi

# Load env
source .env

# Start services
docker compose up -d

echo "✅ Fluxibri v2.0 started!"
echo ""
echo "📊 Access points:"
echo "  - API: http://localhost:8080/v1"
echo "  - Admin Dashboard: http://localhost:8081/admin"
echo "  - Health Check: http://localhost:8080/health"
echo ""
echo "📝 Log stream:"
docker compose logs -f
```

**Deliverable:** Quick Start Script für Entwicklung

------------------------------------------------------------------------

# # 3. Implementation Priority Matrix

# ## Muss für v2.0 MVP (Phase 1 + 2)

  Task                              Aufwand   Abhängigkeiten   Priority
  --------------------------------- --------- ---------------- ----------
  OpenAI API Types + Chat Handler   80-120h   Go 1.25          **P0**
  OpenAI Models API                 20-30h    Chat Handler     **P0**
  Health Check API                  10-15h    Orchest.         **P0**
  Docker Compose v2.0               20-30h    API              **P0**
  mDNS Discovery                    40-60h    Go 1.25          **P1**
  Basic Admin Dashboard             60-80h    API              **P1**
  Energy Source Integration         80-120h   Orchest.         **P1**
  Testing (API + Integration)       60-80h    MVP              **P1**

**Subtotal MVP:** 370-535 Stunden

# ## Nice-to-Have für v2.0 (Phase 3+)

  Task                        Aufwand   Abhängigkeiten   Priority
  --------------------------- --------- ---------------- ----------
  Open Web UI Plugin          30-40h    API              P2
  Kubernetes Helm Chart       40-60h    Docker           P2
  Streaming API Support       40-60h    Chat Handler     P2
  Web UI Performance Tuning   30-50h    Dashboard        P3
  Security (mTLS, RBAC)       60-100h   Discovery        P3

**Subtotal Erweiterungen:** 200-310 Stunden

**Gesamt v2.0:** 570-845 Stunden (≈3-5 Monate mit 1 Entwickler)

------------------------------------------------------------------------

# # 4. Checkpoints & Validation

# ## Checkpoint 1: OpenAI API Ready (Ende Phase 2)

-   ✅ POST /v1/chat/completions funktioniert
-   ✅ GET /v1/models gibt Models zurück
-   ✅ GET /health antwortet
-   ✅ Open Web UI kann Fluxibri als Backend nutzen
-   ✅ Response enthält fluxibri_metadata

**Validation:**

``` bash
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"llama2-7b","messages":[{"role":"user","content":"test"}]}'

# Erwartet:
# {"id":"chatcmpl-xxx","object":"chat.completion","choices":[...],"fluxibri_metadata":{...}}
```

# ## Checkpoint 2: Worker Discovery Ready (Ende Phase 3)

-   ✅ mDNS Discovery funktioniert
-   ✅ Workers registrieren sich automatisch
-   ✅ Orchestrator sieht alle Worker
-   ✅ /v1/models zeigt Modelle aller Worker

**Validation:**

``` bash
# Worker starten
./worker-agent --worker-id=test-worker-1

# Check discovery
curl http://localhost:8080/v1/models

# Erwartet: test-worker-1 in Worker-Liste
```

# ## Checkpoint 3: Admin Dashboard Ready (Ende Phase 4)

-   ✅ Dashboard lädt ohne Fehler
-   ✅ Energy Status wird angezeigt
-   ✅ Worker-Liste ist aktuell
-   ✅ Policies können konfiguriert werden

**Validation:**

``` bash
# Browser
open http://localhost:8081/admin

# Login: admin / <ADMIN_PASSWORD>
# Check: Dashboard zeigt energyStatus, workers, policies
```

# ## Checkpoint 4: Production Ready (Ende Phase 5)

-   ✅ Docker Compose Deployment funktioniert
-   ✅ Full API Test Suite passes
-   ✅ Load Test (k6) erfolgreich
-   ✅ Security Review completed
-   ✅ Dokumentation ist vollständig

------------------------------------------------------------------------

# # 5. Dateien zum Erstellen/Modifizieren

# ## Neue Dateien (Priority-Reihenfolge)

    PHASE 1-2 (OpenAI API):
      pkg/api/v1/types.go                  (150 lines)
      pkg/api/v1/chat.go                   (200 lines)
      pkg/api/v1/models.go                 (100 lines)
      pkg/api/v1/health.go                 (80 lines)
      pkg/api/v1/energy.go                 (100 lines)    [new endpoint]

    PHASE 3 (Discovery):
      pkg/discovery/mdns.go                (250 lines)
      pkg/discovery/types.go               (100 lines)

    PHASE 4 (Admin):
      cmd/admin/main.go                    (150 lines)
      cmd/admin/handlers.go                (400 lines)
      web/admin/templates/base.html        (80 lines)
      web/admin/templates/dashboard.html   (120 lines)
      web/admin/templates/workers.html     (100 lines)
      web/admin/static/style.css           (300 lines)

    PHASE 5 (Deployment):
      deploy/v2/docker-compose.yml         (100 lines)
      deploy/v2/.env.example               (50 lines)
      deploy/v2/start.sh                   (30 lines)
      Dockerfile.orchestrator              (50 lines)
      Dockerfile.worker                    (50 lines)

# ## Zu Modifizierende Dateien

    cmd/orchestrator/main.go
      → HTTP Server Shutdown-Handling für v2.0 API
      → Config-Loading für v2.0 Settings

    pkg/orchestrator/orchestrator.go
      → Neue Methoden: ExecuteOnWorker(), GetEnergyStatus(), etc.
      → Falls noch nicht vorhanden

    pkg/config/config.go
      → v2.0 Config-Struktur hinzufügen
      → Viper-Bindings für neue Settings

    pkg/workerregistry/registry.go
      → Optional: Interface vereinfachen für v2.0

    pkg/discovery/discovery.go
      → mDNS-Discovery registrieren

------------------------------------------------------------------------

# # 6. Häufige Fehler vermeiden

# ## ❌ Anti-Patterns (NICHT MACHEN)

1.  **Alten Code nicht aufräumen**
    - v1.0 Web UI Code sollte NICHT gelöscht werden (noch Referenzen!)
    - Statt dessen: In `cmd/legacy/` verschieben oder archivieren
2.  **Komplexe Admin-UI**
    - Svelte/React/Vue nicht für Admin verwenden
    - Go Templates genügen vollkommen
3.  **Alle Worker als Prozesse spawnen**
    - Discovery (mDNS) handles Auto-Registration
    - Workers sind separate Prozesse/Container
4.  **Synchron alle Energy Sources abfragen**
    - Nutze Goroutines + Channels
    - Timeout nach 2 Sekunden, fallback auf gekachte Werte
5.  **OpenAI API nicht genau implementieren**
    - Viele Tools erwarten exakte API-Kompatibilität
    - Response-Format MUSS identisch sein

# ## ✅ Best Practices (MACHEN)

1.  **Schrittweise Migrationen**
    - Checkpoint nach jeder Phase
    - Alten Code parallel laufen lassen (Feature Flags)
2.  **Strukturierte Logging**
    - slog mit Context verwenden
    - Nicht: log.Printf() oder fmt.Println()
3.  **Configuration as Code**
    - Alles in .env oder config.toml, nicht hardcoded
    - Viper für Type-Safe Access
4.  **Tests schreiben**
    - Unit Tests für API Handler (80%+ Coverage)
    - Integration Tests für Full Flow
5.  **Docker First**
    - Alles läuft in Docker für Konsistenz
    - docker-compose für lokale Entwicklung
    - Helm für Production K3s

------------------------------------------------------------------------

# # 7. Timeline & Ressourcen

# ## Mit 1 Vollzeit-Entwickler

  Phase   Wochenstart   Deliverable            Checkpoints
  ------- ------------- ---------------------- ------------------------------------
  0-1     W1 Mo         Struktur + Config      ✅ Dependencies installiert
  1-2     W1 Mi         OpenAI API MVP         ✅ Chat Completions funktioniert
  2       W3 Mo         Models + Health        ✅ Open Web UI kann verbinden
  3       W4 Mo         mDNS Discovery         ✅ Auto-Registrierung funktioniert
  4       W6 Mo         Admin Dashboard        ✅ Dashboard lädt + zeigt Status
  5       W8 Mo         Docker + Deployment    ✅ docker-compose up funktioniert
  6       W10 Mo        Testing + Docs         ✅ API Tests 80%+ Coverage
  7       W12 Mo        Production Hardening   ✅ Security Review passed

**Geschätzter Abschluss:** 12 Wochen (3 Monate)

# ## Mit 2 Entwicklern (parallel)

  Team    Phase                 Zeitlinie
  ------- --------------------- -----------
  Dev A   API Layer             W1-W4
  Dev B   Discovery + Admin     W1-W5
  Beide   Integration + Tests   W5-W6
  Beide   Deployment + Docs     W6-W7

**Geschätzter Abschluss:** 7 Wochen (≈2 Monate)

------------------------------------------------------------------------

# # 8. Ressourcen & Dependencies

# ## Software Requirements

-   Go 1.25.0+
-   PostgreSQL 16+
-   Redis 7+
-   Docker + Docker Compose
-   Git

# ## Go Libraries (neu)

``` go
github.com/grandcat/zeroconf              // mDNS
github.com/gorilla/mux                    // HTTP Router (optional)
github.com/google/uuid                    // UUID
github.com/grpc-ecosystem/go-grpc-middleware
```

# ## Hardware (Testing)

-   Mindestens 1 Worker-Node (kann Mock sein)
-   2+ GB RAM
-   10 GB Disk Space für Models

# ## External Services (optional für MVP)

-   OpenEMS Instance (für Energy Status)
-   Tibber API Key (für Dynamic Pricing)
-   Victron VRM (für Monitoring)

------------------------------------------------------------------------

# # 9. Nächste Schritte (Sofort)

# ## Heute:

1.  ✅ **Architektur Document lesen** (Sie lesen das gerade!)
2.  ✅ **Repository klonen + analysieren**
3.  **Entscheidung treffen:** 1 oder 2 Entwickler?
4.  **Ressourcen reservieren:** Zeitblock für nächsten Monat

# ## Diese Woche:

1.  Setup Phase 1:
    - Repository-Struktur vorbereiten
    - Go Modules aktualisieren
    - Config System erweitern
2.  Start Phase 2:
    - API Types definieren
    - Chat Handler implementieren
3.  Setup Testing:
    - Docker Compose für Entwicklung
    - erste Integration Tests

# ## Nächste Woche:

-   Phase 2 abschließen (OpenAI API funktioniert)
-   Checkpoint 1 validieren
-   Open Web UI testen

------------------------------------------------------------------------

# # 10. Fragen für Entscheidung

# ## Q1: Timing

**"Sollen wir v2.0 sofort bauen oder noch v1.0 fertigstellen?"** -
Empfehlung: **Sofort v2.0**, da klarer Fokus und schneller zum Markt

# ## Q2: Alte Versionen

**"Was passiert mit bestehendem v1.x Code?"** - Archivieren in
`cmd/legacy_v1/` oder `scripts/archive/` - Feature Flags falls Migration
nötig - Dokumentieren für Referenz

# ## Q3: Deployment

**"Docker Compose oder direkt Kubernetes?"** - MVP: Docker Compose
(einfacher) - Production: K3s + Helm (später)

# ## Q4: Energy Sources

**"Welche Energy Source priorisieren?"** - MVP: OpenEMS (weit
verbreitet) - Dann: Victron, Tibber - Optional: Custom HTTP Bridge

# ## Q5: Performance

**"Wo sind die KPIs?"** - API Latency: \<100ms (p95) - Worker Discovery:
\<5s - Energy Status Update: \<5s - Memory Footprint: \<200MB

------------------------------------------------------------------------

**Nächste Aktion:** Zu Teil 2 gehen - "Praktische Implementation
Schritte" 👇

------------------------------------------------------------------------

**Dokument Version:** 1.0 **Letztes Update:** 24. Oktober 2025
**Status:** Ready for Implementation
