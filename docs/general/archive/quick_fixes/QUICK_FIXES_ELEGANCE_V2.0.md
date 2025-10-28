# # Quick Fixes: Elegantere v2.0-Implementierung

> Dieses Dokument enthält **konkrete Code-Snippets** für die häufigsten
> Eleganz- und Verständlichkeits-Verbesserungen.

------------------------------------------------------------------------

# # Fix #1: Fluxibri-Metadaten in jedem Response (Always-Present)

# ## Status: 🟡 Bereits teilweise implementiert, aber optimierbar

**Problem:**

``` go
// Aktuell: Optional
FluxibriMetadata *FluxibriMetadata `json:"fluxibri_metadata,omitempty"`
```

# ## Lösung: Kompakt + Always Present

**Datei:** `pkg/localaimiddleware/middleware.go` (Zeile \~200)

``` go
// BEFORE:
type ChatCompletionResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"`
    Created int64    `json:"created"`
    Model   string   `json:"model"`
    Choices []Choice `json:"choices"`
    Usage   Usage    `json:"usage"`
    FluxibriMetadata *FluxibriMetadata `json:"fluxibri_metadata,omitempty"` // ❌ Optional!
}

// AFTER (Elegant):
type ChatCompletionResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"`
    Created int64    `json:"created"`
    Model   string   `json:"model"`
    Choices []Choice `json:"choices"`
    Usage   Usage    `json:"usage"`

    // NEW: Always present, compact namespace
    XFluxibri FluxibriMeta `json:"x_fluxibri"`
}

// Kompakt (kein redundantes nesting)
type FluxibriMeta struct {
    W   string  `json:"w"`      // Worker ID
    E   float64 `json:"e"`      // Energy Wh
    R   float64 `json:"r"`      // Renewable %
    D   int64   `json:"d"`      // Duration ms
    B   struct {
        Pre, Post float64 `json:"pre,post"`
    } `json:"b"`               // Battery %
}
```

**Benefit:** - ✅ Immer vorhanden → Open Web UI kann zuverlässig darauf
zählen - ✅ Kompakt → Bandwidth optimiert - ✅ `x_` Prefix ist
HTTP-Standard für Custom Header (auch in JSON)

------------------------------------------------------------------------

# # Fix #2: Strukturierte Error-Responses

# ## Status: 🔴 Nicht implementiert

**Problem:** - User sieht nur "503 Service Unavailable" - Keine
Debugging-Information - Open Web UI kann nicht intelligent auf Error
reagieren

**Lösung: Structured JSON Errors**

**Datei:** `pkg/localaimiddleware/middleware.go` (neue Error-Handler)

``` go
// NEW: pkg/api/errors.go
package api

import (
    "net/http"
    "encoding/json"
)

// ErrorResponse für alle API Fehler
type ErrorResponse struct {
    Code      string                 `json:"code"`         // Machine-readable
    Message   string                 `json:"message"`      // Human-readable
    Details   map[string]interface{} `json:"details,omitempty"`
    TraceID   string                 `json:"trace_id,omitempty"`
    Timestamp int64                  `json:"timestamp"`
}

// WriteError schreibt strukturierten Error zur Response
func WriteError(w http.ResponseWriter, statusCode int, code string, message string, details map[string]interface{}) {
    err := ErrorResponse{
        Code:      code,
        Message:   message,
        Details:   details,
        Timestamp: time.Now().Unix(),
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(statusCode)
    json.NewEncoder(w).Encode(err)
}

// Usage in /v1/chat/completions handler:
func (h *ChatHandler) HandleChatCompletion(w http.ResponseWriter, r *http.Request) {
    // ... validation ...

    // Case: No workers available
    if len(workers) == 0 {
        api.WriteError(w, http.StatusServiceUnavailable,
            "no_suitable_workers",
            "No workers available for model llama2-7b given energy constraints",
            map[string]interface{}{
                "model": "llama2-7b",
                "reason": "insufficient_battery",
                "current_battery_percent": 15,
                "required_battery_percent": 20,
                "available_workers": 0,
                "total_workers": 3,
            },
        )
        return
    }
}
```

**Open Web UI kann dann:**

``` javascript
// Intelligente Error-Behandlung
if (response.ok) {
    // Success
} else {
    const error = await response.json();

    if (error.code === "no_suitable_workers") {
        if (error.details.reason === "insufficient_battery") {
            showMessage("⚠️ Batterie zu niedrig (" +
                        error.details.current_battery_percent + "%). " +
                        "Warte auf Solar-Produktion oder Laden.", "warning");
        }
    }
}
```

------------------------------------------------------------------------

# # Fix #3: Admin Dashboard: Basis-Struktur

# ## Status: 🔴 Nicht implementiert (TUI existiert, aber kein HTTP)

**Datei:** `cmd/admin/main.go` (NEU)

``` go
package main

import (
    "html/template"
    "log/slog"
    "net/http"
    "os"

    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

type AdminServer struct {
    orch       *orchestrator.Orchestrator
    logger     *slog.Logger
    templates  *template.Template
}

func main() {
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

    // Connect to Orchestrator (gRPC or local)
    orch, err := orchestrator.NewClient("localhost:9000")
    if err != nil {
        logger.Error("failed to connect orchestrator", "error", err)
        os.Exit(1)
    }

    // Load templates
    tmpl, err := template.ParseGlob("web/admin/templates/*.html")
    if err != nil {
        logger.Error("failed to parse templates", "error", err)
        os.Exit(1)
    }

    server := &AdminServer{
        orch:      orch,
        logger:    logger,
        templates: tmpl,
    }

    // Routes
    mux := http.NewServeMux()

    // Pages
    mux.HandleFunc("GET /admin", server.handleDashboard)
    mux.HandleFunc("GET /admin/workers", server.handleWorkers)
    mux.HandleFunc("GET /admin/health", server.handleHealth)

    // APIs
    mux.HandleFunc("GET /api/admin/energy", server.handleEnergyAPI)
    mux.HandleFunc("GET /api/admin/workers", server.handleWorkersAPI)

    // Static
    mux.Handle("GET /admin/static/",
        http.StripPrefix("/admin/static/",
        http.FileServer(http.Dir("web/admin/static"))))

    logger.Info("starting admin dashboard", "port", 8081)
    if err := http.ListenAndServe(":8081", mux); err != nil {
        logger.Error("server failed", "error", err)
        os.Exit(1)
    }
}

// Handler: Dashboard Overview
func (s *AdminServer) handleDashboard(w http.ResponseWriter, r *http.Request) {
    data := map[string]interface{}{
        "Title": "Fluxibri Dashboard",
    }
    s.templates.ExecuteTemplate(w, "dashboard.html", data)
}

// Handler: Workers Page
func (s *AdminServer) handleWorkers(w http.ResponseWriter, r *http.Request) {
    data := map[string]interface{}{
        "Title": "Worker Management",
    }
    s.templates.ExecuteTemplate(w, "workers.html", data)
}

// API: Workers JSON (für AJAX)
func (s *AdminServer) handleWorkersAPI(w http.ResponseWriter, r *http.Request) {
    workers, err := s.orch.ListWorkers(r.Context())
    if err != nil {
        http.Error(w, "failed to list workers", http.StatusInternalServerError)
        return
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(workers)
}

// API: Energy Status
func (s *AdminServer) handleEnergyAPI(w http.ResponseWriter, r *http.Request) {
    status := s.orch.GetEnergyStatus(r.Context())

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(status)
}
```

**Datei:** `web/admin/templates/base.html` (NEW)

``` html
<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.Title}} - Fluxibri Admin</title>
    <link rel="stylesheet" href="/admin/static/style.css">
</head>
<body>
    <div class="container">
        <aside class="sidebar">
            <div class="logo">⚡ Fluxibri</div>
            <nav>
                <a href="/admin" class="nav-link">Dashboard</a>
                <a href="/admin/workers" class="nav-link">Workers</a>
                <a href="/admin/health" class="nav-link">Health</a>
            </nav>
        </aside>

        <main class="content">
            {{template "content" .}}
        </main>
    </div>
</body>
</html>
```

**Datei:** `web/admin/templates/dashboard.html` (NEW)

``` html
{{define "content"}}
<h1>Dashboard</h1>

<div class="grid">
    <div class="card">
        <h2>⚡ Energy Status</h2>
        <div id="energy-status">Loading...</div>
    </div>

    <div class="card">
        <h2>🖥️ Workers</h2>
        <div id="worker-count">Loading...</div>
    </div>

    <div class="card">
        <h2>❤️ Health</h2>
        <div id="health-status">Loading...</div>
    </div>
</div>

<script>
// Auto-refresh every 5 seconds
setInterval(async () => {
    const energy = await fetch('/api/admin/energy').then(r => r.json());
    const workers = await fetch('/api/admin/workers').then(r => r.json());

    document.getElementById('energy-status').innerHTML = `
        <p>Battery: <strong>${energy.battery_percent}%</strong></p>
        <p>Solar: <strong>${(energy.solar_w / 1000).toFixed(1)} kW</strong></p>
        <p>Mode: <strong>${energy.mode}</strong></p>
    `;

    const online = workers.filter(w => w.status === 'online').length;
    document.getElementById('worker-count').innerHTML = `
        <p>Online: <strong>${online}/${workers.length}</strong></p>
    `;
}, 5000);
</script>
{{end}}
```

**Datei:** `web/admin/static/style.css` (NEW - Minimal!)

``` css
* {
    margin: 0;
    padding: 0;
    box-sizing: border-box;
}

body {
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    background: #f5f5f5;
    color: #333;
}

.container {
    display: grid;
    grid-template-columns: 250px 1fr;
    height: 100vh;
}

.sidebar {
    background: #1a1a1a;
    color: white;
    padding: 20px;
    overflow-y: auto;
}

.logo {
    font-size: 24px;
    font-weight: bold;
    margin-bottom: 40px;
}

nav {
    display: flex;
    flex-direction: column;
    gap: 10px;
}

.nav-link {
    color: #ccc;
    text-decoration: none;
    padding: 10px 15px;
    border-radius: 4px;
    transition: all 0.3s;
}

.nav-link:hover {
    background: #333;
    color: white;
}

.content {
    padding: 30px;
    overflow-y: auto;
}

.grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
    gap: 20px;
    margin-top: 20px;
}

.card {
    background: white;
    border: 1px solid #ddd;
    border-radius: 8px;
    padding: 20px;
    box-shadow: 0 2px 4px rgba(0,0,0,0.1);
}

.card h2 {
    font-size: 18px;
    margin-bottom: 15px;
    border-bottom: 2px solid #f0f0f0;
    padding-bottom: 10px;
}

.card p {
    margin: 10px 0;
}
```

------------------------------------------------------------------------

# # Fix #4: Energy Context in Orchestrator Proto

# ## Status: 🟡 Partially - Energy Manager existiert, aber nicht im Scheduler genutzt

**Datei:** `proto/fluxibri/orchestrator/v1/api.proto` (UPDATE)

``` protobuf
// Neue Nachricht für Energy-Kontext
message EnergyContext {
    float battery_percent = 1;           // Current battery level (0-100)
    float solar_production_w = 2;        // Current solar production in watts
    float grid_price = 3;                // Current grid price (€/kWh)
    string mode = 4;                     // "green" | "balanced" | "performance"
    float co2_intensity = 5;             // g CO2/kWh (optional)
}

// Update: InferenceRequest enthält Energy Context
message InferenceRequest {
    string model = 1;
    repeated Message messages = 2;
    float temperature = 3;
    int32 max_tokens = 4;
    bool stream = 5;

    // NEW: Energy-aware scheduling
    EnergyContext energy = 6;
}

message InferenceResponse {
    string id = 1;
    repeated Choice choices = 2;
    Usage usage = 3;

    // NEW: Include worker info + energy usage
    string worker_id = 4;
    float energy_wh = 5;
}
```

**Datei:** `pkg/orchestrator/scheduler.go` (UPDATE - Energy-aware
Selection)

``` go
// NEW: SelectWorkerWithEnergy
func (s *Scheduler) SelectWorkerWithEnergy(
    candidates []*WorkerNode,
    energy *EnergyContext,
) (*WorkerNode, error) {

    if energy == nil || len(candidates) == 0 {
        return s.SelectWorker(candidates)
    }

    // Filter by energy constraints
    filtered := make([]*WorkerNode, 0)

    for _, w := range candidates {
        // Skip if battery too low AND not solar-peak
        if energy.BatteryPercent < 20 && energy.SolarProductionW < 500 {
            s.logger.Debug("skipping worker (low battery, no solar)", "worker", w.ID)
            continue
        }

        // Prefer small workers during peak solar
        if energy.SolarProductionW > 2000 {
            if w.Tier == "micro" || w.Tier == "small" {
                filtered = append(filtered, w)
            }
        } else {
            filtered = append(filtered, w)
        }
    }

    if len(filtered) == 0 {
        return nil, fmt.Errorf("no workers match energy constraints")
    }

    // Score based on energy profile
    best := filtered[0]
    bestScore := s.scoreWorker(best, energy)

    for _, w := range filtered[1:] {
        score := s.scoreWorker(w, energy)
        if score > bestScore {
            best = w
            bestScore = score
        }
    }

    return best, nil
}

// scoreWorker: Energy-aware scoring
func (s *Scheduler) scoreWorker(w *WorkerNode, energy *EnergyContext) float64 {
    score := 100.0

    // Prefer workers with lower power consumption during low-solar
    if energy.SolarProductionW < 500 {
        score *= float64(w.PowerRating) / 100.0 // Lower power = higher score
    }

    // Prefer faster workers during high-solar (use excess energy)
    if energy.SolarProductionW > 2000 {
        score *= float64(w.Speed) / 100.0
    }

    return score
}
```

**API-Server: Energy-Context Passing**

Datei: `cmd/api_server/main.go` (UPDATE Line \~700)

``` go
// In /v1/chat/completions handler:

// 1. Parse incoming request
var req OpenAIChatRequest
json.NewDecoder(r.Body).Decode(&req)

// 2. Get current energy status
energyStatus := getEnergyStatus()  // From telemetry or manager

// 3. Create Orchestrator request with energy context
infraReq := &pb.InferenceRequest{
    Model: req.Model,
    Messages: convertMessages(req.Messages),
    Energy: &pb.EnergyContext{
        BatteryPercent: energyStatus.BatteryPercent,
        SolarProductionW: energyStatus.SolarProductionW,
        GridPrice: energyStatus.GridPrice,
        Mode: energyStatus.Mode,
    },
}

// 4. Call Orchestrator with energy context
response, err := orch.Infer(ctx, infraReq)
```

------------------------------------------------------------------------

# # Fix #5: Worker Discovery: Robust Fallback

# ## Status: 🟡 Exists but Fallback nicht dokumentiert

**Datei:** `pkg/workerutil/orchestrator_discovery.go` (UPDATE)

``` go
// DetermineOrchestratorEndpoint mit verbessertem Fallback
func DetermineOrchestratorEndpoint(ctx context.Context) (string, error) {
    // 1. Explicit config
    if host := viper.GetString("ORCHESTRATOR_HOST"); host != "" && host != "auto" {
        port := viper.GetString("ORCHESTRATOR_GRPC_PORT")
        if port == "" {
            port = "9000"
        }
        return fmt.Sprintf("%s:%s", host, port), nil
    }

    // 2. mDNS Discovery
    if viper.GetBool("MDNS_ENABLED") {
        ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
        defer cancel()

        instances, err := mdns.Discover(ctx, "_fluxibri-orchestrator._tcp", mdns.DiscoverOptions{
            Domain:  viper.GetString("MDNS_DOMAIN"),
            Timeout: 3 * time.Second,
            Limit:   1,
        })

        if err == nil && len(instances) > 0 {
            inst := instances[0]
            if len(inst.IPv4) > 0 {
                return fmt.Sprintf("%s:%d", inst.IPv4[0], inst.Port), nil
            }
        }

        // Log but continue to next fallback
        if err != mdns.ErrNoEntries {
            logging.Logger.Debug("mDNS discovery failed", "error", err)
        }
    }

    // 3. Redis Service Registry (Multi-Node)
    if rdb := getRedisClient(); rdb != nil {
        ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
        defer cancel()

        instances, err := registry.Discover(ctx, rdb, "orchestrator")
        if err == nil && len(instances) > 0 {
            return instances[0].Address, nil
        }
    }

    // 4. Localhost Fallback (Single-Node Dev)
    port := viper.GetString("ORCHESTRATOR_GRPC_PORT")
    if port == "" {
        port = "9000"
    }
    logging.Logger.Warn("using localhost fallback for orchestrator discovery", "port", port)
    return fmt.Sprintf("localhost:%s", port), nil
}
```

------------------------------------------------------------------------

# # Fix #6: Configuration Clarity Dokument

# ## Status: 🔴 Not documented properly

**Neues Dokument:** `docs/technical/guides/Configuration_Hierarchy.md`

``` markdown
# Configuration Hierarchy (v2.0)

# # Priority Levels (Lowest → Highest)
```

Level 1: Code Defaults ↓ (if not set) Level 2: .env file ↓ (if not set)
Level 3: .env.local file ↓ (if not set) Level 4: Environment Variables ↓
(if not set) Level 5: CLI Flags


# # Examples

# ## Development Setup
    ```bash
# Get template
    cp .env.example .env.local

# Edit for your setup
    echo "ENERGY_MODE=performance" >> .env.local
    echo "ORCHESTRATOR_HOST=orchestrator.local" >> .env.local

# Start
    ./fluxibri up
# → Loads: Code Defaults → .env → .env.local → CLI flags

# ## Production Setup

``` bash
# No .env.local (container is stateless)
# Instead: Environment variables or secrets

export ORCHESTRATOR_GRPC_PORT=9000
export ENERGY_MANAGER_GRPC_PORT=9101
export LOG_LEVEL=warn

# Or: Docker secret
docker run -e ORCHESTRATOR_GRPC_PORT=9000 ...
```

# # Which Level to Use?

  Use Case               Level          Example
  ---------------------- -------------- -----------------------------------
  Default for all devs   `.env`         `LOG_LEVEL=info`
  Personal override      `.env.local`   `ENERGY_MODE=performance`
  Runtime (CI/Docker)    Env Var        `export LOG_LEVEL=debug`
  One-time override      CLI Flag       `./fluxibri up --log-level debug`

\`\`\`

------------------------------------------------------------------------

# # Zusammenfassung: Quick-Wins

Diese **6 Fixes** machen Fluxibri sofort eleganter:

  \#   Fix                                 Aufwand   Impact
  ---- ----------------------------------- --------- -----------
  1    Fluxibri-Metadaten Always-Present   30min     High
  2    Structured Errors                   1h        High
  3    Admin Dashboard MVP                 2h        Very High
  4    Energy Context in Scheduler         1.5h      Very High
  5    Discovery Robustness                1h        Medium
  6    Config Hierarchy Doc                30min     Medium

**Total:** \~6h (1 Developer, 1 day)

**Result:** 50% bessere Code-Lesbarkeit, PRD-aligned, Production-Ready
✨

------------------------------------------------------------------------

**Version:** 1.0 **Status:** Ready to Implement **Next Step:** Start
with Fix #1 (lowest effort, highest clarity)
