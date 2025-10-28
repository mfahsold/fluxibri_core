# 🚀 Fluxibri v2.0 Quick Reference

# # 📋 Was ist v2.0?

**Alte Vision (v1.x):** Standalone Energy-Aware AI Platform **Neue
Vision (v2.0):** OpenAI-kompatible Backend Provider für Open Web UI

# # ⚡ TL;DR

  Aspekt            Details
  ----------------- --------------------------------------
  **Ziel**          3 Monate zum Markt statt 12+
  **Code**          50% weniger Komplexität
  **Team**          1-2 Entwickler statt 3-5
  **Fokus**         Backend-Orchestrierung, nicht UI
  **API**           OpenAI-kompatibel (Chat Completions)
  **Integration**   Plug-in zu Open Web UI (drop-in)
  **Discovery**     Automatisch via mDNS (keine Config)

# # 📦 3 Hauptdokumente

# ## 1. 📖 ARCHITECTURE_V2_MIGRATION_STRATEGY.md

**Lesen wenn:** Sie die vollständige Architektur verstehen wollen
**Länge:** 50+ Seiten **Sections:** - Bestandsaufnahme (was bleibt, was
geht) - 5-Phasen Roadmap - Detaillierte Code-Samples - Deployment
Strategy - Testing Approach

# ## 2. ⏰ V2_WEEK1_ACTION_PLAN.md

**Lesen wenn:** Sie diese Woche entwickeln werden **Länge:** Stundenplan
**Sections:** - Tages-für-Tages Planung - TASK mit Zeit-Schätzung -
Checkpoint 1 Validation - Troubleshooting für häufige Probleme

# ## 3. 📊 V2_STATUS_DASHBOARD.md

**Lesen wenn:** Sie Status tracken wollen **Länge:** Live-aktualisiert
**Sections:** - Wöchentliche Deliverables - Aufwands-Tracking -
Kritische Pfade - Success Indicators

# # 🎯 Schnelle Entscheidungen

# ## Q: Sollen wir START oder WAIT?

**ANSWER: START JETZT** - ✅ Architektur genehmigt - ✅ Timeline machbar
(12 Wochen) - ✅ 1 Entwickler verfügbar - ✅ v1.x läuft weiter ungestört

# ## Q: Was wird aus v1.0?

**ANSWER: Archiviert & Referenz** - Move to: `cmd/legacy_v1/` -
Document: Migration guide - Parallel: Run both during transition -
Later: Sunset nach v2.0 stable

# ## Q: OpenAI API auch für andere?

**ANSWER: Ja, vollständig kompatibel** - ✅ Alle Standard-Tools
funktionieren - ✅ Ollama/LocalAI-parity - ✅ Industry-standard format -
✅ Erweiterbar ohne Breaking Changes

# ## Q: Kompliziert die Migration zu viel?

**ANSWER: Nein, Parallel-Betrieb** - v1.x läuft unverändert - v2.0 läuft
auf anderen Ports (8080, 8081) - Keine Abhängigkeit zwischen beiden -
Migrieren wenn v2.0 stable

# # 📅 Phasen-Überblick

    WEEK 1-2  │ WEEK 3-4  │ WEEK 5-7  │ WEEK 8-10 │ WEEK 11-12
    ──────────┼───────────┼───────────┼───────────┼────────────
    OpenAI API│ Discovery │ Dashboard │ Deployment│ Hardening
    HTTP Srv  │ mDNS      │ Go Tmpl   │ Docker    │ Docs
    Types     │ Registry  │ Admin     │ Helm      │ Security
    Config    │ Auto-Reg  │ UI        │ K3s       │ Testing
              │           │           │           │
    ✅ CP1    │ ✅ CP2    │ ✅ CP3    │ ✅ CP4    │ ✅ SHIP

# # 🛠️ Technologie-Stack (unverändert)

-   **Language:** Go 1.25+
-   **API:** REST (HTTP) + gRPC
-   **Database:** PostgreSQL 16
-   **Cache:** Redis 7
-   **Discovery:** mDNS (zeroconf)
-   **Deployment:** Docker + K3s
-   **Admin UI:** Go Templates (nicht Svelte!)

# # 📊 High-Level Architecture

    ┌─────────────────────┐
    │   Open Web UI       │ (external)
    │   (Chat Interface)  │
    └──────────┬──────────┘
               │
               ├──POST /v1/chat/completions
               ├──GET  /v1/models
               └──GET  /health
               │
               ▼
    ┌─────────────────────────────────────┐
    │  Fluxibri v2.0 Backend              │
    │                                     │
    │  ┌────────────────────────────────┐ │
    │  │ OpenAI API Compatibility       │ │
    │  │ /v1/chat/completions           │ │
    │  │ /v1/models                     │ │
    │  │ /health                        │ │
    │  └────────────────────────────────┘ │
    │           │                          │
    │  ┌────────┴────────────────┬────────────────┐
    │  │                         │                │
    │  ▼                         ▼                ▼
    │ Scheduler         Energy Manager      Worker Registry
    │ (route tasks)     (optimize)          (auto-discover)
    │                   ↓                    ↓
    │              OpenEMS, Victron      mDNS Discovery
    │              Tibber, Solar
    │
    └─────────────────────────────────────┘
               │
               ▼
        ┌─────────────────┐
        │  Worker Nodes   │
        │  (llama.cpp,    │
        │   Ollama, etc)  │
        └─────────────────┘

# # 🎯 Key Endpoints (MVP)

    POST   /v1/chat/completions         Main inference endpoint
    GET    /v1/models                   List available models
    GET    /health                      Health check
    GET    /v1/energy/status            Energy metrics (optional)
    GET    /admin                       Admin dashboard
    POST   /admin/api/*                 Admin API

# # 🏃 Wochenplan (aus ACTION_PLAN)

# ## Woche 1

**Monday:** Setup + HTTP Skeleton **Tuesday:** OpenAI Types
**Wednesday:** Chat Handler **Thursday:** Models Handler **Friday:**
Docker Compose + Checkpoint 1

# ## Woche 2

**Monday:** Chat Handler Integration **Tuesday:** Worker Registry
**Wednesday:** Energy Status **Thursday:** Testing **Friday:**
Checkpoint 1 Validation

# ## Woche 3-4

**Discovery:** mDNS + Auto-Registration **Checkpoint 2:** Workers
automatisch registriert

# ## Woche 5-7

**Dashboard:** Admin UI mit Go Templates **Checkpoint 3:** Dashboard
functional

# ## Woche 8-10

**Deployment:** Docker Compose Production + Helm **Checkpoint 4:** K3s
deployment ready

# ## Woche 11-12

**Docs + Security:** Full documentation + security review **Launch:**
Production v2.0 ready

# # ✅ Checkpoint Criteria

# ## Checkpoint 1 (Freitag W2)

-   ✅ POST /v1/chat/completions funktioniert
-   ✅ GET /v1/models gibt Models zurück
-   ✅ GET /health antwortet
-   ✅ Response hat fluxibri_metadata
-   ✅ Open Web UI kann verbinden

# ## Checkpoint 2 (Freitag W4)

-   ✅ mDNS Discovery funktioniert
-   ✅ Workers registrieren sich automatisch
-   ✅ /v1/models zeigt Worker-Modelle
-   ✅ Scheduling funktioniert

# ## Checkpoint 3 (Freitag W7)

-   ✅ Dashboard homepage zeigt Status
-   ✅ Worker-Tabelle updatet live
-   ✅ Energy Sources konfigurierbar
-   ✅ Policies editierbar

# ## Checkpoint 4 (Freitag W10)

-   ✅ docker-compose up startet alles
-   ✅ Helm chart installiert auf K3s
-   ✅ Load test: 100 req/s, \<100ms latency
-   ✅ 80%+ API test coverage

# # 🚨 Kritische Erfolgsfaktoren

  ------------------------------------------------------------------------
  Faktor                Status                Bedeutung
  --------------------- --------------------- ----------------------------
  **1 Entwickler        🟢 READY              Macht-oder-brechen
  engagiert**                                 

  **Orchestrator API    🟡 VERIFY             Blockiert Task Scheduling
  dokumentiert**                              

  **Go Module           🟢 READY              zeroconf, uuid verfügbar
  Dependencies                                
  verfügbar**                                 

  **Docker Compose      🟡 VERIFY             Nötig für localhost testing
  working**                                   

  **mDNS im Netzwerk**  🟡 VERIFY             Arbeitet nur wenn
                                              Avahi/Bonjour läuft
  ------------------------------------------------------------------------

# # 🔄 Falls etwas blockiert ist

# ## Fehler: "Port 8080 already in use"

``` bash
lsof -i :8080
kill -9 <PID>
```

# ## Fehler: "Module not found"

``` bash
go mod tidy
go mod verify
go clean -cache
```

# ## Fehler: "mDNS not working"

``` bash
# Check mDNS on Linux
avahi-browse -a | grep fluxibri

# Enable if needed
sudo systemctl start avahi-daemon
```

# ## Fehler: "Build failed"

``` bash
# Clean build
go clean -cache
go build -v ./cmd/orchestrator

# Check Go version
go version  # Must be 1.25+
```

# # 📞 Dokumentation Index

**Detaillierte Docs:** 1. ARCHITECTURE_V2_MIGRATION_STRATEGY.md ---
Vollständige Architektur 2. V2_WEEK1_ACTION_PLAN.md --- Stundenplan für
W1 3. V2_STATUS_DASHBOARD.md --- Status tracking 4.
EXECUTIVE_MEMO_V2_DECISION.md --- Business case

**Externe Refs:** - OpenAI API:
https://platform.openai.com/docs/api-reference - mDNS/zeroconf:
https://tools.ietf.org/html/rfc6763 - Go net/http:
https://pkg.go.dev/net/http

# # 🎓 Learning Resources

# ## Falls Sie neu in einem Bereich sind:

**OpenAI API Format:** - Read: OpenAI API docs (30 min) - Example: Copy
JSON from our types.go

**mDNS Discovery:** - Read: RFC 6763 (1 hour optional) - Use:
grandcat/zeroconf library (handles complexity)

**Go Templates:** - Read: pkg.go.dev/html/template (30 min) - Example:
Copy our templates/ structure

# # 🎯 Success Metrics (End of Project)

    Performance:
      - API latency: <100ms (p95)
      - Worker discovery: <5s
      - Energy update: <5s

    Reliability:
      - Uptime: >99.5%
      - Error rate: <0.1%
      - Recovery time: <10s

    Testing:
      - API test coverage: 80%+
      - Integration tests: 100%
      - Load test: 100 req/s stable

    Deployment:
      - Single command startup: `docker-compose up`
      - K3s installation: `helm install fluxibri`
      - Admin dashboard: Responsive <1s

# # 🚀 Post-Launch

**Nach v2.0 Release (W13+):** - Phase 1: Open Web UI plugin (energy
widget) - Phase 2: Streaming support (long responses) - Phase 3:
Multi-backend optimization (vLLM, SGLang) - Phase 4: Enterprise features
(RBAC, SSO, audit)

# # 💡 Pro Tips

1.  **Commit often:** Nach jedem Checkpoint
2.  **Test early:** Nicht am Ende
3.  **Document as you go:** Nicht nachher
4.  **Ask for help:** Blockiert ≠ stuck
5.  **Keep scope tight:** Feature creep = timeline slip

# # 📞 Fragen?

**Häufige Fragen:**

Q: Wo sind die bestehenden Services? A: `pkg/orchestrator/`,
`pkg/scheduler/`, `pkg/workerregistry/`

Q: Können v1.x und v2.0 parallel laufen? A: Ja! Andere Ports (8080,
8081)

Q: Was wenn ich Fragen habe zur API? A: Siehe
ARCHITECTURE_V2_MIGRATION_STRATEGY.md Kapitel 2

Q: Wie teste ich das? A: Siehe V2_WEEK1_ACTION_PLAN.md - Validation
Sections

Q: Was wenn ich nicht fertig bin in 12 Wochen? A: Buildphase war für 1
Entwickler. Mit 2 Devs: 6-8 Wochen.

------------------------------------------------------------------------

**Ready to Start? ➡️ Read: V2_WEEK1_ACTION_PLAN.md**

*Last Updated: 24. Oktober 2025*
