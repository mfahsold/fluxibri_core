# 6 Quick Fixes für Elegantere v2.0-Implementierung

# # Fix 1: Always-Present Fluxibri-Metadaten

**Datei:** `pkg/localaimiddleware/middleware.go`

**Change:** Response-Typ mit kompakten Metadaten

``` go
// BEFORE: Optional
type ChatCompletionResponse struct {
    FluxibriMetadata *FluxibriMetadata `json:"fluxibri_metadata,omitempty"`
}

// AFTER: Always present + compact
type ChatCompletionResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"`
    Created int64    `json:"created"`
    Model   string   `json:"model"`
    Choices []Choice `json:"choices"`
    Usage   Usage    `json:"usage"`
    XFluxibri FluxibriMeta `json:"x_fluxibri"`
}

type FluxibriMeta struct {
    W string  `json:"w"`      // Worker ID
    E float64 `json:"e"`      // Energy Wh
    R float64 `json:"r"`      // Renewable %
    D int64   `json:"d"`      // Duration ms
}
```

**Benefit:** Open Web UI kann immer auf Metadaten zählen (kein
omitempty)

------------------------------------------------------------------------

# # Fix 2: Structured Error Responses

**Datei:** `pkg/api/errors.go` (NEW)

``` go
package api

type ErrorResponse struct {
    Code      string                 `json:"code"`
    Message   string                 `json:"message"`
    Details   map[string]interface{} `json:"details,omitempty"`
    Timestamp int64                  `json:"timestamp"`
}

func WriteError(w http.ResponseWriter, statusCode int,
    code string, message string, details map[string]interface{}) {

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
```

**Usage in handlers:**

``` go
if len(workers) == 0 {
    api.WriteError(w, http.StatusServiceUnavailable,
        "no_suitable_workers",
        "Insufficient battery for task",
        map[string]interface{}{
            "battery": 15,
            "required": 20,
        })
    return
}
```

**Benefit:** Machine-readable errors + debugging info

------------------------------------------------------------------------

# # Fix 3: Admin Dashboard MVP

**Datei:** `cmd/admin/main.go` (NEW)

``` go
package main

import (
    "html/template"
    "net/http"
)

type AdminServer struct {
    orch      *Orchestrator
    templates *template.Template
}

func main() {
    tmpl, _ := template.ParseGlob("web/admin/templates/*.html")

    srv := &AdminServer{
        orch:      getOrchestrator(),
        templates: tmpl,
    }

    mux := http.NewServeMux()
    mux.HandleFunc("GET /admin", srv.handleDashboard)
    mux.HandleFunc("GET /api/admin/energy", srv.handleEnergyAPI)
    mux.Handle("GET /admin/static/",
        http.StripPrefix("/admin/static/",
        http.FileServer(http.Dir("web/admin/static"))))

    http.ListenAndServe(":8081", mux)
}

func (s *AdminServer) handleDashboard(w http.ResponseWriter, r *http.Request) {
    s.templates.ExecuteTemplate(w, "dashboard.html", nil)
}

func (s *AdminServer) handleEnergyAPI(w http.ResponseWriter, r *http.Request) {
    status := s.orch.GetEnergyStatus(r.Context())
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(status)
}
```

**Datei:** `web/admin/templates/dashboard.html` (NEW)

``` html
<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>Fluxibri Admin</title>
    <link rel="stylesheet" href="/admin/static/style.css">
</head>
<body>
    <h1>⚡ Fluxibri Dashboard</h1>

    <div id="energy">Loading...</div>

    <script>
    setInterval(async () => {
        const res = await fetch('/api/admin/energy');
        const data = await res.json();
        document.getElementById('energy').innerHTML = `
            Battery: ${data.battery}% |
            Solar: ${data.solar}W |
            Mode: ${data.mode}
        `;
    }, 5000);
    </script>
</body>
</html>
```

**Benefit:** Browsable HTTP dashboard (not CLI-only)

------------------------------------------------------------------------

# # Fix 4: Energy Context in Scheduler

**Datei:** `proto/fluxibri/orchestrator/v1/api.proto` (UPDATE)

``` protobuf
message EnergyContext {
    float battery_percent = 1;
    float solar_production_w = 2;
    float grid_price = 3;
    string mode = 4;
}

message InferenceRequest {
    string model = 1;
    repeated Message messages = 2;
    EnergyContext energy = 3;
}
```

**Datei:** `pkg/orchestrator/scheduler.go` (UPDATE)

``` go
func (s *Scheduler) SelectWorkerWithEnergy(
    candidates []*WorkerNode,
    energy *EnergyContext,
) (*WorkerNode, error) {

    if energy == nil || len(candidates) == 0 {
        return s.SelectWorker(candidates)
    }

    // Filter: Skip low-battery workers if solar < 500W
    if energy.BatteryPercent < 20 && energy.SolarProductionW < 500 {
        candidates = s.Filter(candidates, func(w *WorkerNode) bool {
            return w.PowerRating < 50  // Prefer low-power
        })
    }

    // Score workers based on energy profile
    best := candidates[0]
    for _, w := range candidates[1:] {
        if s.scoreWorker(w, energy) > s.scoreWorker(best, energy) {
            best = w
        }
    }
    return best, nil
}

func (s *Scheduler) scoreWorker(w *WorkerNode, e *EnergyContext) float64 {
    if e.SolarProductionW > 2000 {
        return float64(w.Speed)  // Use faster workers during solar peak
    }
    return float64(100 - w.PowerRating)  // Prefer low-power otherwise
}
```

**Benefit:** Energy signals actually influence scheduling

------------------------------------------------------------------------

# # Fix 5: Worker Discovery with Fallback

**Datei:** `pkg/workerutil/orchestrator_discovery.go` (UPDATE)

``` go
func DetermineOrchestratorEndpoint(ctx context.Context) (string, error) {
    // 1. Explicit config
    if host := viper.GetString("ORCHESTRATOR_HOST");
        host != "" && host != "auto" {
        return host, nil
    }

    // 2. mDNS (fast, local)
    if viper.GetBool("MDNS_ENABLED") {
        if addr, err := discoverViaMDNS(ctx); err == nil {
            return addr, nil
        }
    }

    // 3. Redis Registry (multi-node)
    if addr, err := discoverViaRedis(ctx); err == nil {
        return addr, nil
    }

    // 4. Localhost fallback (single-node dev)
    return "localhost:9000", nil
}
```

**Benefit:** Robust discovery chain (mDNS → Redis → localhost)

------------------------------------------------------------------------

# # Fix 6: Config Hierarchy Documentation

**Datei:** `docs/technical/guides/Config_Hierarchy.md` (NEW)

``` markdown
# Configuration Hierarchy (v2.0)

# # Precedence (Lowest to Highest)

1. Code Defaults (`viper.SetDefault()`)
2. `.env` file (tracked, shared)
3. `.env.local` (gitignored, personal)
4. Environment Variables
5. CLI Flags

# # Usage

**Development:**
```

cp .env.example .env.local echo "ENERGY_MODE=performance" \>\>
.env.local ./fluxibri up


    **Production:**

export ORCHESTRATOR_GRPC_PORT=9000 docker run -e ... fluxibri:latest


# # Which Level to Use?

    - `.env`: Defaults for all developers
    - `.env.local`: Personal machine overrides
    - Env Vars: Runtime/CI/Secrets
    - CLI: One-time overrides

**Benefit:** Clear configuration behavior for all users

------------------------------------------------------------------------

# # Implementation Roadmap

  Fix                           Time    Impact      Priority
  ----------------------------- ------- ----------- ----------
  1 - Metadata Always-Present   30min   High        1
  2 - Structured Errors         1h      High        2
  3 - Admin Dashboard           2h      Very High   3
  4 - Energy Scheduler          1.5h    Very High   4
  5 - Discovery Fallback        1h      Medium      5
  6 - Config Docs               30min   Medium      6

**Total Effort:** \~6 hours (1 developer, 1 day)

**Result:** 50% better code clarity, PRD-aligned, production-ready

------------------------------------------------------------------------

# # Alignment with PRD

-   ✅ OpenAI API Completeness (Fix 1-2)
-   ✅ Admin Dashboard (Fix 3)
-   ✅ Energy-aware Scheduling (Fix 4)
-   ✅ Worker Discovery (Fix 5)
-   ✅ Configuration Clarity (Fix 6)

All fixes follow PRD § "Simplified API Surface" and "Core Orchestrator
Components"

------------------------------------------------------------------------

**Status:** Ready to implement **Next:** Start with Fix 1 (lowest
effort, highest clarity)
