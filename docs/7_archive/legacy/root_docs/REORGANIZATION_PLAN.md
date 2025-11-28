# Fluxibri Repository Reorganisationsplan
**Basierend auf Fluxibri_Konzept_v1.md**

## Übersicht

Dieser Plan strukturiert das Repository um, damit es die drei Service-Delivery-Modelle optimal unterstützt:
1. **Self-Service** - Dokumentation, Skripte und Community-Support
2. **Assisted Setup** - Beratung + Remote-Unterstützung
3. **Schlüsselfertig** - Vollständige Implementation vor Ort

## Neue Repository-Struktur

```
fluxibri_core/
│
├── products/                           # 🎯 KUNDENPRODUKTE
│   ├── self-service/                   # Self-Service Delivery Model
│   │   ├── installation-guide/         # Schritt-für-Schritt Installationsanweitung
│   │   ├── scripts/                    # Automatisierungsskripte für Installation
│   │   ├── configs/                    # Vorkonfigurierte Config-Templates
│   │   ├── validation/                 # Self-Check und Validierungstools
│   │   └── README.md                   # Einstiegspunkt für Self-Service Kunden
│   │
│   ├── assisted-setup/                 # Assisted Setup Delivery Model
│   │   ├── assessment/                 # Tools für initiales Assessment
│   │   ├── deployment-playbooks/       # Ansible/Terraform Playbooks
│   │   ├── remote-support/             # Remote-Support-Tools und Scripts
│   │   ├── monitoring/                 # Überwachungs-Dashboards
│   │   └── README.md                   # Assisted Setup Prozessbeschreibung
│   │
│   ├── turnkey/                        # Schlüsselfertig Delivery Model
│   │   ├── reference-architecture/     # Referenzarchitekturen
│   │   ├── hardware-configs/           # Hardware-spezifische Configs
│   │   ├── deployment-automation/      # Vollautomatisierte Deployment-Skripte
│   │   ├── customer-templates/         # Templates für Kundenprojekte
│   │   └── README.md                   # Turnkey Service Beschreibung
│   │
│   └── energy-scheduler/               # 🔋 EIGENENTWICKLUNG (USP)
│       ├── core/                       # Energy-aware Scheduling Kernlogik
│       ├── integrations/               # Integrationen (Solaranlagen, BMS)
│       ├── dashboards/                 # CO₂-Reporting Dashboards
│       ├── docs/                       # Technische Dokumentation
│       └── README.md                   # Produktbeschreibung
│
├── customer-projects/                  # 🏢 KUNDENPROJEKTE
│   ├── templates/                      # Projekt-Templates
│   ├── reference-installations/        # Referenz-Installationen (anonymisiert)
│   └── README.md                       # Projektmanagement-Richtlinien
│
├── docs/                               # 📚 DOKUMENTATION (zielgruppenorientiert)
│   ├── customers/                      # Kundendokumentation
│   │   ├── getting-started/            # Einstieg für Kunden
│   │   ├── use-cases/                  # Anwendungsfälle (Coworking, FabLab, etc.)
│   │   ├── faq/                        # FAQ
│   │   └── training/                   # Schulungsmaterialien
│   │
│   ├── technical/                      # Technische Dokumentation
│   │   ├── architecture/               # Architektur-Docs
│   │   ├── api-reference/              # API-Referenz
│   │   ├── operations/                 # Betriebshandbücher
│   │   └── troubleshooting/            # Fehlerbehandlung
│   │
│   ├── business/                       # Business-Dokumentation
│   │   ├── concept/                    # Konzeptdokumente (Fluxibri_Konzept_v1.md)
│   │   ├── pricing/                    # Preismodelle
│   │   ├── case-studies/               # Fallstudien
│   │   └── pitch-decks/                # Präsentationsmaterialien
│   │
│   └── community/                      # Community-Dokumentation
│       ├── contributing/               # Contribution Guidelines
│       ├── best-practices/             # Best Practices aus Community
│       └── examples/                   # Community-Beispiele
│
├── platform/                           # 🔧 PLATFORM DEVELOPMENT (intern)
│   ├── cmd/                            # Service Binaries
│   ├── pkg/                            # Core Libraries
│   ├── proto/                          # Protocol Buffers
│   ├── internal/                       # Internal Packages
│   └── tests/                          # Platform Tests
│
├── infrastructure/                     # 🏗️ INFRASTRUCTURE (intern)
│   ├── kubernetes/                     # K8s/K3s Manifests
│   │   ├── base/                       # Base Konfigurationen
│   │   ├── overlays/                   # Environment-spezifische Overlays
│   │   └── operators/                  # Operators (KubeAI, etc.)
│   │
│   ├── compose/                        # Docker Compose Stacks
│   │   ├── development/                # Development Setup
│   │   ├── production/                 # Production Setup
│   │   └── testing/                    # Testing Setup
│   │
│   ├── monitoring/                     # Monitoring & Observability
│   │   ├── prometheus/                 # Prometheus Configs
│   │   ├── grafana/                    # Grafana Dashboards
│   │   └── loki/                       # Loki Logging
│   │
│   └── networking/                     # Network Configs
│       ├── ingress/                    # Ingress Controllers
│       ├── service-mesh/               # Service Mesh (optional)
│       └── vpn/                        # VPN Configs (Tailscale, WireGuard)
│
├── integrations/                       # 🔌 INTEGRATIONEN
│   ├── applications/                   # KI-Anwendungen
│   │   ├── open-webui/                 # Open WebUI Integration
│   │   ├── n8n/                        # n8n Integration
│   │   ├── comfyui/                    # ComfyUI Integration
│   │   ├── searxng/                    # SearXNG Integration
│   │   └── mcp-gateway/                # MCP Gateway Integration
│   │
│   ├── backends/                       # KI-Backends
│   │   ├── kubeai/                     # KubeAI Integration
│   │   ├── vllm/                       # vLLM Integration
│   │   ├── ollama/                     # Ollama Integration
│   │   └── petals/                     # Petals Swarm Integration
│   │
│   └── hardware/                       # Hardware-Integrationen
│       ├── nvidia/                     # NVIDIA GPU Support
│       ├── axera/                      # Axera NPU Support
│       ├── solar/                      # Solar Integration
│       └── battery/                    # Battery Management Integration
│
├── tools/                              # 🛠️ ENTWICKLUNGS-TOOLS (intern)
│   ├── build/                          # Build Tools
│   ├── testing/                        # Test Tools
│   ├── debugging/                      # Debug Tools
│   └── generators/                     # Code Generators
│
├── scripts/                            # 📜 UTILITY SCRIPTS (intern)
│   ├── bootstrap/                      # Bootstrap Scripts
│   ├── deployment/                     # Deployment Scripts
│   ├── maintenance/                    # Maintenance Scripts
│   └── validation/                     # Validation Scripts
│
├── models/                             # 🤖 MODELLVERWALTUNG
│   ├── catalog/                        # Modellkatalog
│   ├── downloads/                      # Download Scripts
│   └── README.md                       # Modellempfehlungen
│
├── archive/                            # 📦 ARCHIV
│   └── [alte Dateien]                  # Deprecated Code
│
├── .github/                            # GitHub Spezifisch
│   ├── workflows/                      # CI/CD Pipelines
│   ├── ISSUE_TEMPLATE/                 # Issue Templates
│   └── PULL_REQUEST_TEMPLATE.md        # PR Template
│
├── README.md                           # Hauptdokumentation
├── REORGANIZATION_PLAN.md              # Dieser Plan
├── Fluxibri_Konzept_v1.md             # Business Konzept
├── CONTRIBUTING.md                     # Contribution Guidelines
├── LICENSE                             # Lizenz
├── SECURITY.md                         # Security Policy
└── CHANGELOG.md                        # Changelog
```

## Migrations-Strategie

### Phase 1: Struktur aufbauen (ohne Dateien zu bewegen)
1. Neue Verzeichnisstruktur erstellen
2. README-Dateien in jedem Verzeichnis platzieren
3. Navigationsdokumentation erstellen

### Phase 2: Kundenprodukte extrahieren
1. **products/self-service/** befüllen:
   - Installations-Guides aus docs/ extrahieren
   - Setup-Scripts aus scripts/ identifizieren und kopieren
   - Config-Templates erstellen

2. **products/energy-scheduler/** erstellen:
   - pkg/energy/ → products/energy-scheduler/core/
   - pkg/scheduler/ → products/energy-scheduler/core/
   - Dokumentation schreiben
   - Dashboards aus deploy/grafana/ extrahieren

3. **products/assisted-setup/** und **products/turnkey/** vorbereiten:
   - Templates aus bestehenden Deployments erstellen
   - Playbooks entwickeln

### Phase 3: Dokumentation reorganisieren
1. **docs/customers/** erstellen:
   - Getting-Started für jede Zielgruppe (Coworking, FabLab, NGO, Bildung)
   - FAQ aus bestehendem Support-Wissen
   - Use-Cases dokumentieren

2. **docs/business/** befüllen:
   - Fluxibri_Konzept_v1.md → docs/business/concept/
   - Pricing-Dokumentation erstellen
   - Pitch-Decks vorbereiten

3. **docs/technical/** konsolidieren:
   - Bestehende docs/technical/ bereinigen
   - API-Dokumentation zentralisieren

### Phase 4: Platform & Infrastructure trennen
1. **platform/** erstellen:
   - cmd/ → platform/cmd/
   - pkg/ → platform/pkg/ (außer energy/scheduler → products/)
   - proto/ → platform/proto/
   - internal/ → platform/internal/

2. **infrastructure/** erstellen:
   - deploy/k3s/ → infrastructure/kubernetes/
   - deploy/compose/ → infrastructure/compose/
   - deploy/grafana/ → infrastructure/monitoring/grafana/
   - etc.

### Phase 5: Integrations organisieren
1. **integrations/applications/** befüllen:
   - Bestehende Integration-Docs und Configs sammeln
   - Pro Anwendung (Open WebUI, n8n, ComfyUI, etc.): Deployment-Guide, Config-Templates

2. **integrations/backends/** befüllen:
   - KubeAI, vLLM, Ollama, Petals Integrationsdocs

3. **integrations/hardware/** befüllen:
   - GPU, NPU, Solar, Battery Management Integrations

### Phase 6: Bereinigung
1. Alte Struktur als archive/ markieren oder löschen
2. Symlinks erstellen für Rückwärtskompatibilität (falls nötig)
3. CI/CD Pipelines anpassen
4. Dokumentation aktualisieren

## Vorteile der neuen Struktur

### Für Kunden
- ✅ Klare Einstiegspunkte je nach Service-Level
- ✅ Zielgruppenspezifische Dokumentation
- ✅ Schneller Zugriff auf relevante Tools und Guides

### Für das Team
- ✅ Klare Trennung: Produkt vs. Development
- ✅ Einfachere Wartung und Updates
- ✅ Bessere Übersicht über Kundenprojekte

### Für das Geschäft
- ✅ Unterstützt alle drei Service-Delivery-Modelle
- ✅ Energy-Scheduler als USP klar hervorgehoben
- ✅ Skalierbar für zukünftige Produkte/Services

## Nächste Schritte

1. **Review dieses Plans** mit Team/Stakeholdern
2. **Phase 1 umsetzen**: Verzeichnisstruktur erstellen
3. **Phase 2 umsetzen**: Energy-Scheduler als erstes Produkt extrahieren
4. **Iterativ weitermachen**: Weitere Phasen nach Bedarf

## Offene Fragen

- [ ] Soll die alte Struktur parallel erhalten bleiben (Symlinks)?
- [ ] Welche Teile sind Open Source vs. proprietär (Energy-Scheduler)?
- [ ] Wie werden Kundenprojekte verwaltet (separate Repos vs. Templates)?
- [ ] Welche CI/CD-Anpassungen sind notwendig?
