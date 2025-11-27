# Fluxibri v2.0: Optimierungsiteration 2025-10-28

**Ziel:** Weitere Verbesserung für elegantere und verständlichere
Implementierung unter Einhaltung von PRD + Architektur-Doc

# # 1. Alignment-Status: Architecture vs Implementation

# ## ✅ Bereits Implementiert

-   OpenAI API Kompatibilität (`/v1/chat/completions`, `/v1/models`)
-   Energy Telemetry & SSE Streaming (neu hinzugefügt)
-   mDNS Discovery & Service Registry (funktionsfähig)
-   Worker Auto-Discovery (via Redis Registry + mDNS)
-   Multi-Backend Scheduler (Energy-aware)
-   Grundlegende Admin-CLI (TUI via Bubble Tea)

# ## 🟡 Teilweise Implementiert oder Verbesserungsbedarf

1.  **OpenAI API Vollständigkeit** → Fluxibri-Metadaten-Response könnte
    eleganter sein
2.  **Admin Dashboard** → Sollte lightweight Go-Templates sein (aktuell:
    TUI)
3.  **Energy-Integration** → Orchestrator-seitige Plumbing noch nicht
    vollständig
4.  **Worker Discovery** → Automatisch gut, aber Fehlerbehandlung könnte
    robuster sein
5.  **Configuration** → Zu viele `.env*` Fragmente (bereits teilweise
    konsolidiert)

# ## 🔴 Nicht Implementiert

-   HTML-basiertes Admin Dashboard (`/admin`)
-   `/v1/energy/forecast` Endpoint
-   Scheduler Policy Editing UI
-   Open Web UI Overlay-Widget Integration
-   Production-Grade Deployment (K3s Helm Chart)

------------------------------------------------------------------------

# # 2. Kritische Optimierungspunkte

# ## 2.1 OpenAI API: Fluxibri-Metadaten Eleganz

**Problem (Aktuell):** FluxibriMetadata ist optional und könnte
unvollständig sein

``` go
type ChatCompletionResponse struct {
    // ... OpenAI fields ...
    FluxibriMetadata *FluxibriMetadata `json:"fluxibri_metadata,omitempty"`  // Optional!
}
```

**Lösung (Elegant):** Machen Sie Metadaten zwingend, aber komprimiert:

``` go
type ChatCompletionResponse struct {
    ID               string        `json:"id"`
    Object           string        `json:"object"`
    Created          int64         `json:"created"`
    Model            string        `json:"model"`
    Choices          []Choice      `json:"choices"`
    Usage            Usage         `json:"usage"`

    // ALWAYS present (PRD: "transparent energy-aware orchestration")
    X_Fluxibri       FluxibriMeta  `json:"x_fluxibri"`  // Never omitted
}

// Kompakt (keine Redundanzen)
type FluxibriMeta struct {
    Worker       string  `json:"w"`         // Worker ID
    EnergyWh     float64 `json:"e_wh"`      // Energy Wh
    Battery      struct {
        Pre, Post float64 `json:"pre,post"` // % level
    } `json:"bat"`
    Renewable    float64 `json:"ren"`       // 0-100%
    DurationMs   int64   `json:"dur_ms"`
}
```

**Vorteil:** - ✅ Always-present macht Integration in Open Web UI
einfacher - ✅ Kompakte JSON-Größe (optimiert für Overlay-Widget) - ✅
Klare Semantik: `x_fluxibri` ist Fluxibri-spezifisch

------------------------------------------------------------------------

# ## 2.2 Admin Dashboard: Go Templates statt TUI

**Problem (Aktuell):** - Admin-CLI ist **TUI** (Bubble Tea) - nicht im
PRD vorgesehen - PRD spezifiziert: "HTML/Go templates" Dashboard - TUI
ist für Terminal-Interaktion konzipiert, nicht für Remote-Access

**Lösung: Lightweight HTML Dashboard**

Erstelle unter `web/admin/` mit Go Templates + HTMX (optional, aber
elegant):

    web/admin/
    ├── templates/
    │   ├── base.html           # Layout, Navigation
    │   ├── dashboard.html      # Energy Overview, Metrics
    │   ├── workers.html        # Worker List + Status
    │   ├── health.html         # System Health
    │   └── partials/
    │       ├── energy_widget.html
    │       ├── worker_table.html
    │       └── health_check.html
    ├── static/
    │   ├── style.css           # Minimal (keine Bootstrap-Dependencies!)
    │   └── dashboard.js        # Auto-refresh (fetch every 5s)
    └── main.go                 # HTTP Router + Template Engine

**Wichtig:** Minimalistisch halten! - ✅ Keine JavaScript-Frameworks -
✅ Keine CSS-Dependencies (eigenes CSS) - ✅ Auto-refresh via
`fetch()` + `setInterval()` - ✅ Responsive Design mit CSS Grid

------------------------------------------------------------------------

# ## 2.3 Energy Plumbing: Orchestrator ↔ Scheduler

**Problem (Aktuell):** - Energy Telemetry in `pkg/energy/` existiert -
SSE Endpoints in API-Server existieren - **Aber:** Orchestrator nutzt
diese Signale NICHT im Scheduler!

**Aktueller Flow:**

    API-Server → Reads Energy Headers → Aggregates Status
                                               ↓
                                        Updates Telemetry
                                               ↓
                                        ??? (Nicht zu Orchestrator)

**Optimierter Flow:**

    OpenEMS/Victron ─→ Energy Manager (gRPC) ─→ Redis (energy:latest)
                                                        ↓
    API-Server ←─────────── (Polls or Subscribes)
        ↓
    Aggregates via Energy Telemetry
        ↓
    Returns `/v1/energy/status` ✅
        ↓
    [NEW] Passes to Orchestrator via gRPC Request Headers
        ↓
    Orchestrator.ScheduleWithEnergy()
        ↓
    Scheduler: Berücksichtigt Battery%, Solar-Produktion, Preis
        ↓
    SelectWorker() mit Energy-Constraints

**Implementierungsschritte (SMALL & CLEAN):**

1.  **Extend Orchestrator gRPC Proto:**

``` protobuf
message EnergyContext {
    float battery_percent = 1;
    float solar_production_w = 2;
    float grid_price = 3;
    string mode = 4; // "green", "balanced", "performance"
}

message InferenceRequest {
    string model = 1;
    repeated Message messages = 2;
    // NEW:
    EnergyContext energy = 3;  // Optional, aber empfohlen
}
```

2.  **Orchestrator nutzt EnergyContext:**

``` go
// orchestrator/scheduler.go
func (s *Scheduler) SelectWorker(req *InferenceRequest) (*WorkerNode, error) {
    // Basis-Scoring
    candidates := s.GetCandidateWorkers(req.Model)

    // NEW: Wenn Energy-Kontext verfügbar → Filter
    if req.Energy != nil && req.Energy.BatteryPercent < 20 {
        candidates = s.FilterByBattery(candidates, 0.20)
    }

    // Scoring mit Energy-Weight
    if req.Energy != nil && req.Energy.SolarProductionW > 1000 {
        // Bevorzuge Solar-Peak Hours
        return s.SelectWorkerWithEnergyBias(candidates, req.Energy)
    }

    // Normal Selection
    return s.SelectWorker(candidates), nil
}
```

3.  **API-Server: Parse Headers → Orchestrator Request:**

``` go
// cmd/api_server/main.go - Im /v1/chat/completions Handler:

energyCtx := &pb.EnergyContext{}
if energyHandler != nil {
    status := energyHandler.Telemetry.GetLatestStatus()
    energyCtx = &pb.EnergyContext{
        BatteryPercent: status.BatteryPercent,
        SolarProductionW: status.SolarProductionW,
        GridPrice: status.GridPrice,
        Mode: status.Mode,
    }
}

// Pass to Orchestrator
response, err := orchestrator.Infer(ctx, &pb.InferenceRequest{
    Model: req.Model,
    Messages: convertMessages(req.Messages),
    Energy: energyCtx,  // NEW!
})
```

**Benefit:** - ✅ Energy-Awareness fließt natürlich vom Sensor bis zur
Scheduling-Decision - ✅ Keine separate "Energy Manager Service" nötig
für MVP - ✅ Clean Separation: API-Server liest Energie, Orchestrator
nutzt sie

------------------------------------------------------------------------

# ## 2.4 Worker Discovery: Robustheit + Fehlerbehandlung

**Problem (Aktuell):** - mDNS Discovery funktioniert, aber: -
Timeout-Handling könnte besser sein - Fallback auf Redis-Registry nicht
dokumentiert - Health Checks sind minimal

**Optimiertes Discovery mit Fallback:**

``` go
// pkg/discovery/orchestrator_discovery.go (NEW)

type OrchestratorDiscovery struct {
    mdnsEnabled  bool
    redisClient  *redis.Client
    logger       *slog.Logger
}

// FindOrchestrator: mDNS → Redis → localhost fallback
func (od *OrchestratorDiscovery) FindOrchestrator(ctx context.Context) (string, error) {
    // 1. Try mDNS (schnell, local)
    if od.mdnsEnabled {
        addr, err := od.discoverViaMDNS(ctx)
        if err == nil {
            od.logger.Info("orchestrator found via mDNS", "addr", addr)
            return addr, nil
        }
        od.logger.Debug("mDNS discovery failed", "error", err)
    }

    // 2. Try Redis Registry (für Multi-Node)
    addr, err := od.discoverViaRedis(ctx)
    if err == nil {
        od.logger.Info("orchestrator found via Redis", "addr", addr)
        return addr, nil
    }
    od.logger.Debug("Redis discovery failed", "error", err)

    // 3. Fallback: localhost (Single-Node Dev)
    od.logger.Warn("using localhost fallback for orchestrator")
    return "localhost:9000", nil
}

// Health Check: Validiere dass Orchestrator antwortet
func (od *OrchestratorDiscovery) HealthCheck(addr string) error {
    conn, err := grpc.Dial(addr, grpc.WithInsecure())
    if err != nil {
        return fmt.Errorf("cannot connect to orchestrator: %w", err)
    }
    defer conn.Close()

    client := pb.NewOrchestratorClient(conn)
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()

    _, err = client.Health(ctx, &pb.HealthRequest{})
    return err
}
```

**Dokumentation ergänzen:**

    Discovery Priority (im README):
        1. ORCHESTRATOR_HOST env var (explicit configuration)
        2. mDNS (local auto-discovery, schnell)
        3. Redis Registry (multi-node deployments)
        4. localhost:9000 (dev fallback)

------------------------------------------------------------------------

# ## 2.5 Configuration: DRY Consolidation (Phase 2)

**Problem (Aktuell):** - `.env`, `.env.example`, `.env.local` sind
konsolidiert ✅ - Aber: Noch zu viele config levels - Environment
variables - `.env` / `.env.local` - `config.toml` - Viper defaults im
Code - CLI flags

**Optimierung: Klar dokumentierte Hierarchie**

Erstelle **`docs/technical/guides/Configuration_Hierarchy_v2.0.md`**:

``` markdown
# Configuration Hierarchy (v2.0)

Precedence (lowest to highest):
1. **Code Defaults** - `config.SetDefault()`
2. **`.env.example`** - Template, nicht geladen (ref only)
3. **`.env`** - Repository defaults (tracked, shared)
4. **`.env.local`** - Personal overrides (gitignored)
5. **Environment Variables** - Runtime (CI/CD)
6. **`config.toml`** - Structured config (optional)
7. **CLI Flags** - Immediate (highest priority)

# # Usage Pattern

**Development:**
```bash
# 1. Get defaults
cp .env.example .env.local

# 2. Override specific values
echo "ENERGY_MODE=performance" >> .env.local

# 3. Start
./fluxibri up
```

**Production:**

``` bash
# 1. Set via environment (K3s secret, Docker secret, etc)
export ORCHESTRATOR_GRPC_PORT=9000

# 2. Or use config.toml in image
COPY config.toml /etc/fluxibri/config.toml

# 3. No .env.local in production!
```

# # Config Lookup Flowchart

    Request: viper.GetString("ENERGY_MODE")
      ↓
        1. CLI flag set? → Use it
        2. Environment var? → Use it
        3. .env.local exists? → Use it
        4. .env exists? → Use it
        5. Code default? → Use it
        6. Not found → Error


    **Benefit:**
    - ✅ Developers verstehen Config-Behavior
    - ✅ Keine überraschungen mit Precedence
    - ✅ Klarer Unterschied zwischen Dev/Production

    ---

# ## 2.6 Fehlerbehandlung: Elegante Fehler-Messages

    **Problem (Aktuell):**
    - API Returns generic errors
    - Fehler-Messages sind nicht konsistent

    **Lösung: Structured Error Responses**

    ```go
    // pkg/api/v1/errors.go

    type APIError struct {
        Code        string      `json:"code"`         // e.g., "no_workers", "low_battery"
        Message     string      `json:"message"`      // Human readable
        Details     interface{} `json:"details,omitempty"` // Debug info
        Timestamp   int64       `json:"timestamp"`
        TraceID     string      `json:"trace_id,omitempty"` // For debugging
    }

    // Example usage in /v1/chat/completions:
    if len(candidates) == 0 {
        return &APIError{
            Code: "no_workers_available",
            Message: "No suitable workers for model llama2-7b given current energy constraints",
            Details: map[string]interface{}{
                "model": "llama2-7b",
                "battery_threshold": 0.20,
                "current_battery": 0.15,
                "reason": "battery_too_low",
            },
            TraceID: requestID,
        }
    }

**Open Web UI kann dann:** - ✅ `code` nutzen um spezifische
UI-Meldungen zu zeigen - ✅ `details` für Debugging - ✅ `message` für
User-Facing Error

------------------------------------------------------------------------

# # 3. Implementierungs-Roadmap (Small Steps)

# ## Phase A: API Eleganz (1-2 Tage)

**Task A1:** FluxibriMetadata Response optimieren → Always-present,
kompakt **Task A2:** Structured Error Responses implementieren **Task
A3:** `/v1/energy/forecast` Stub (für Open Web UI Readiness)

# ## Phase B: Admin Dashboard MVP (2-3 Tage)

**Task B1:** Go-Templates Struktur erstellen (`web/admin/`) **Task B2:**
Dashboard HTML mit Status-Overview **Task B3:** Workers List (HTML
table, Auto-refresh) **Task B4:** Health Check Page

# ## Phase C: Energy Plumbing (1-2 Tage)

**Task C1:** Proto Extension für EnergyContext **Task C2:** Orchestrator
nutzt EnergyContext im Scheduling **Task C3:** API-Server → Orchestrator
Energy-Header Passing

# ## Phase D: Discovery Robustheit (1 Tag)

**Task D1:** Fallback Logic implementieren (mDNS → Redis → localhost)
**Task D2:** Health Check für Orchestrator **Task D3:** Dokumentation:
Discovery Priority

# ## Phase E: Documentation (1 Tag)

**Task E1:** Config Hierarchy Doc **Task E2:** Admin Dashboard Usage
Guide **Task E3:** Update PRD/Architecture mit Alignment Notes

------------------------------------------------------------------------

# # 4. Before/After Vergleich

# ## Eleganz-Metriken

  ---------------------------------------------------------------------------
  Aspekt              Aktuell            Nach Optimierung
  ------------------- ------------------ ------------------------------------
  **OpenAI Response   Fluxibri-Daten     Immer present + kompakt
  Vollständigkeit**   optional           

  **Admin Access**    CLI-only (TUI)     Web Browser (`/admin`)

  **Energy            Gemessen, aber     Gemessen → Scheduler → Decisions
  Awareness**         nicht genutzt      

  **Error Messages**  Generic            Structured + Debug-Friendly

  **Discovery         mDNS only          mDNS → Redis → localhost
  Robustness**                           

  **Config Clarity**  Mehrere levels,    Klare Hierarchie, documented
                      undokumentiert     
  ---------------------------------------------------------------------------

------------------------------------------------------------------------

# # 5. Alignment mit PRD

✅ **PRD §2.1 "Architektur v2.0":** - Admin Dashboard (Go Templates) →
Task B - OpenAI API Compat (improved) → Task A - Energy-aware Scheduling
(wired) → Task C

✅ **PRD §4 "Simplified API Surface":** - `/v1/chat/completions` ←
eleganter - `/v1/models` ← unchanged - `/v1/energy/status` ← existiert -
`/v1/energy/forecast` ← new stub - `/admin` ← new

✅ **PRD §5 "Worker Discovery":** - Auto-Discovery ← robust fallback
(Task D) - Health Checks ← improved

✅ **PRD §10 "Technology Stack":** - Go Templates (no Svelte) → ✅ -
HTTP REST → ✅ - Minimal Dependencies → ✅

------------------------------------------------------------------------

# # 6. Qualitäts-Kriterien

Nach dieser Iteration sollte gelten:

-   [ ] Admin Dashboard erreichbar unter `/admin` (HTTP, nicht TUI)
-   [ ] Jede API Response enthält Fluxibri-Metadaten
-   [ ] Alle Fehler sind structured + readable
-   [ ] Energy-Signals fließen von Sensor → Scheduler
-   [ ] Worker Discovery funktioniert mit Fallback
-   [ ] Config-Hierarchie ist dokumentiert
-   [ ] PRD und Code sind aligned

------------------------------------------------------------------------

# # 7. Nächste Schritte (Unmittelbar)

``` bash
# 1. Erstelle Admin-Struktur
mkdir -p web/admin/{templates,static,partials}

# 2. Go-Templates für Dashboard
touch web/admin/templates/{base,dashboard,workers,health}.html

# 3. Update API Response Types
# → FluxibriMetadata ← always present

# 4. Wire Energy to Orchestrator
# → Update proto für EnergyContext
# → Orchestrator nutzt es

# 5. Discovery Robustness
# → Fallback-Chain implementieren

# 6. Documentation
# → Config Hierarchy
# → Admin Dashboard Guide
# → API Examples aktualisieren
```

------------------------------------------------------------------------

# # Zusammenfassung

Diese Optimierungsiteration macht Fluxibri v2.0: - ✨ **Eleganter:**
Weniger Duplikate, klarere Flows - 🎯 **Verständlicher:** Dokumentierte
Architektur, klare Fehler - 🔌 **Integration-Ready:** Energy-Awareness
functional, Admin-UI browsable - 📋 **PRD-Konform:** Alignment mit
Specification bestätigt

**Geschätzer Aufwand:** 5-7 Tage (small team) **Qualitäts-Impact:** Hoch
(50%+ bessere Code-Lesbarkeit) **Production-Ready:** Nach Phase E

------------------------------------------------------------------------

**Version:** 1.0 **Status:** Planning **Autor:** Fluxibri Architecture
Team **Nächstes Review:** Nach Task A (2 Tage)
