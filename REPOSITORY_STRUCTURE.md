# Fluxibri Repository Structure - Single Source of Truth
**Version**: 1.0
**Updated**: 2025-11-28
**Status**: ⚠️ In Transition (Migration in Progress)

## Übersicht

Dieses Dokument ist die **einzige verbindliche Quelle** für die Repository-Struktur von Fluxibri. Alle Entwickler und AI-Agents müssen sich an diese Struktur halten.

## Design-Prinzipien

1. **Kundenorientierung**: Produkte und Services stehen im Vordergrund
2. **Klare Trennung**: Produkt ↔ Platform ↔ Infrastructure ↔ Integrations
3. **Diátaxis Framework**: Dokumentation nach Lern-/Nutzungskontext
4. **DRY (Don't Repeat Yourself)**: Keine Duplikate, klare Ownership
5. **Service-Delivery-First**: Struktur unterstützt Self-Service, Assisted, Turnkey

## Ziel-Struktur (Nach Migration)

```
fluxibri_core/
│
├── products/                           # 🎯 KUNDENPRODUKTE (Was Kunden kaufen/nutzen)
│   ├── self-service/                   # Self-Service Delivery Model
│   │   ├── installation-guide/         #   Schritt-für-Schritt Installation
│   │   │   ├── 01-planning.md
│   │   │   ├── 02-preparation.md
│   │   │   ├── 03-kubernetes.md
│   │   │   ├── 04-fluxibri-core.md
│   │   │   ├── 05-networking.md        #   → Headscale Setup
│   │   │   ├── 06-applications.md
│   │   │   └── 07-validation.md
│   │   ├── scripts/                    #   Automatisierungsskripte
│   │   │   ├── setup-cluster.sh
│   │   │   ├── deploy-fluxibri.sh
│   │   │   ├── install-applications.sh
│   │   │   └── validate-installation.sh
│   │   ├── configs/                    #   Vorkonfigurierte Templates
│   │   │   ├── kubernetes/
│   │   │   ├── applications/
│   │   │   └── monitoring/
│   │   ├── validation/                 #   Self-Check Tools
│   │   │   ├── cluster-health.sh
│   │   │   ├── service-check.sh
│   │   │   └── performance-bench.sh
│   │   └── README.md
│   │
│   ├── assisted-setup/                 # Assisted Setup Delivery Model
│   │   ├── assessment/                 #   Tools für initiales Assessment
│   │   ├── deployment-playbooks/       #   Ansible/Terraform Playbooks
│   │   ├── remote-support/             #   Remote-Support-Tools
│   │   ├── monitoring/                 #   Überwachungs-Dashboards
│   │   └── README.md
│   │
│   ├── turnkey/                        # Schlüsselfertig Delivery Model
│   │   ├── reference-architecture/     #   Referenzarchitekturen
│   │   ├── hardware-configs/           #   Hardware-spezifische Configs
│   │   ├── deployment-automation/      #   Vollautomatisierte Deployment
│   │   ├── customer-templates/         #   Templates für Kundenprojekte
│   │   └── README.md
│   │
│   └── energy-scheduler/               # 🔋 EIGENENTWICKLUNG (USP!)
│       ├── core/                       #   Energy-aware Scheduling Kernlogik
│       │   ├── scheduler/              #     Von pkg/scheduler/
│       │   ├── energy/                 #     Von pkg/energy/
│       │   └── metrics/                #     Energy-Metriken
│       ├── integrations/               #   Integrationen
│       │   ├── solar/                  #     → integrations/hardware/solar/
│       │   ├── battery/                #     → integrations/hardware/battery/
│       │   └── grid/                   #     Strompreis-APIs
│       ├── dashboards/                 #   Grafana Dashboards
│       ├── docs/                       #   Technische Dokumentation
│       │   ├── architecture.md
│       │   ├── api-reference.md
│       │   └── integration-guides/
│       └── README.md                   #   Produktbeschreibung
│
├── customer-projects/                  # 🏢 KUNDENPROJEKTE
│   ├── templates/                      #   Projekt-Templates
│   │   ├── coworking-space/
│   │   ├── fablab/
│   │   ├── education/
│   │   └── ngo/
│   ├── reference-installations/        #   Referenz-Installationen (anonymisiert)
│   │   ├── prototype-coworking-2025/
│   │   └── README.md
│   └── README.md                       #   Projektmanagement-Richtlinien
│
├── docs/                               # 📚 DOKUMENTATION (Diátaxis Framework)
│   ├── 1_tutorials/                    #   Learning-oriented
│   │   ├── quickstart/
│   │   └── first-deployment/
│   │
│   ├── 2_how-to/                       #   Task-oriented, problem-solving
│   │   ├── ops/                        #     Operations Guides
│   │   │   ├── Headscale_Setup.md     #     🆕 Headscale Deployment
│   │   │   ├── K3s_Worker_Node_Setup.md
│   │   │   └── Backup_Restore.md
│   │   ├── deploy/                     #     Deployment Guides
│   │   └── troubleshooting/
│   │
│   ├── 3_reference/                    #   Technical descriptions, API docs
│   │   ├── api/
│   │   ├── cli/
│   │   └── configuration/
│   │
│   ├── 4_explanation/                  #   Understanding-oriented, conceptual
│   │   ├── architecture/
│   │   ├── concepts/
│   │   └── design-decisions/
│   │
│   ├── 5_development/                  #   Developer guides
│   │   ├── contributing/
│   │   ├── architecture/
│   │   └── plans/
│   │
│   ├── 6_business/                     #   Business docs
│   │   ├── concept/                    #     Konzeptdokumente
│   │   │   └── Fluxibri_Konzept_v1.md
│   │   ├── pricing/
│   │   ├── case-studies/
│   │   └── roadmap/
│   │
│   ├── 7_archive/                      #   Deprecated/historical
│   └── customers/                      #   🆕 Kundendokumentation
│       ├── getting-started/
│       ├── use-cases/
│       ├── guides/
│       └── faq/
│
├── platform/                           # 🔧 PLATFORM DEVELOPMENT (intern)
│   ├── cmd/                            #   Service Binaries
│   │   ├── orchestrator/
│   │   ├── api_server/
│   │   ├── model_server/
│   │   └── ...
│   ├── pkg/                            #   Core Libraries
│   │   ├── orchestrator/
│   │   ├── api/
│   │   ├── model/
│   │   ├── llm_service/
│   │   └── ...  # (außer energy/scheduler → products/)
│   ├── proto/                          #   Protocol Buffers
│   ├── internal/                       #   Internal Packages
│   └── tests/                          #   Platform Tests
│
├── infrastructure/                     # 🏗️ INFRASTRUCTURE (Deployment-Artefakte)
│   ├── kubernetes/                     #   K8s/K3s Manifests
│   │   ├── base/                       #     Base Konfigurationen
│   │   ├── overlays/                   #     Environment-spezifische Overlays
│   │   ├── headscale/                  #     🆕 Headscale Deployment
│   │   │   ├── base/
│   │   │   │   ├── namespace.yaml
│   │   │   │   ├── postgres.yaml
│   │   │   │   ├── headscale.yaml
│   │   │   │   ├── headscale-config.yaml
│   │   │   │   ├── headscale-acl.yaml
│   │   │   │   ├── ingress.yaml
│   │   │   │   └── kustomization.yaml
│   │   │   ├── overlays/
│   │   │   │   ├── production/
│   │   │   │   └── development/
│   │   │   ├── deploy.sh
│   │   │   └── README.md
│   │   ├── monitoring/                 #     Von deploy/k3s/monitoring/
│   │   ├── storage/
│   │   └── operators/                  #     Operators (KubeAI, etc.)
│   │
│   ├── compose/                        #   Docker Compose Stacks
│   │   ├── development/
│   │   ├── production/
│   │   └── testing/
│   │
│   ├── monitoring/                     #   Monitoring & Observability
│   │   ├── prometheus/
│   │   ├── grafana/
│   │   └── loki/
│   │
│   └── systemd/                        #   Systemd Units
│
├── integrations/                       # 🔌 EXTERNE INTEGRATIONEN
│   ├── applications/                   #   KI-Anwendungen
│   │   ├── open-webui/
│   │   │   ├── manifests/
│   │   │   ├── configs/
│   │   │   ├── README.md
│   │   │   └── DEPLOYMENT.md
│   │   ├── n8n/
│   │   ├── comfyui/
│   │   ├── searxng/
│   │   └── mcp-gateway/
│   │
│   ├── backends/                       #   KI-Backends
│   │   ├── kubeai/
│   │   ├── vllm/
│   │   ├── ollama/
│   │   └── petals/
│   │
│   └── hardware/                       #   Hardware-Integrationen
│       ├── nvidia/
│       ├── axera/
│       ├── solar/                      #   🆕 Solar-Integrationen
│       │   ├── solaredge/
│       │   │   ├── exporter.py
│       │   │   ├── manifests/
│       │   │   ├── config.example.yaml
│       │   │   └── README.md
│       │   ├── sma/
│       │   ├── fronius/
│       │   ├── generic/
│       │   └── README.md
│       └── battery/                    #   🆕 Batterie-Integrationen
│           ├── tesla-powerwall/
│           ├── lg-chem/
│           ├── byd/
│           ├── generic/
│           └── README.md
│
├── tools/                              # 🛠️ ENTWICKLUNGS-TOOLS (intern)
│   ├── build/
│   ├── testing/
│   ├── debugging/
│   └── generators/
│
├── scripts/                            # 📜 UTILITY SCRIPTS (intern)
│   ├── bootstrap/
│   ├── deployment/
│   ├── maintenance/
│   └── validation/
│
├── models/                             # 🤖 MODELLVERWALTUNG
│   ├── catalog/
│   ├── downloads/
│   └── README.md
│
├── archive/                            # 📦 ARCHIV
│   └── [deprecated code]
│
├── third_party/                        # 🔗 THIRD-PARTY CODE
│   ├── llama.cpp/
│   ├── llm-d/
│   └── ...
│
├── .github/                            # GitHub Spezifisch
│   ├── workflows/                      #   CI/CD Pipelines
│   ├── ISSUE_TEMPLATE/
│   └── PULL_REQUEST_TEMPLATE.md
│
├── REPOSITORY_STRUCTURE.md             # 📋 DIESE DATEI (Single Source of Truth)
├── REORGANIZATION_PLAN.md              #   Migrations-Plan
├── CORE_SERVICES.md                    #   Service-Hierarchie
├── AGENTS.md                           #   Agent Guidelines (inkl. Docs-Guardrail)
├── README.md                           #   Haupt-Eingangs-Dokumentation
├── Fluxibri_Konzept_v1.md             #   → docs/business/concept/ (zu migrieren)
├── CONTRIBUTING.md
├── LICENSE
├── SECURITY.md
├── CHANGELOG.md
└── .env.example
```

## Aktueller Status (2025-11-28)

### ✅ Erstellt
- `products/` - Verzeichnisstruktur mit READMEs
- `products/energy-scheduler/` - Produkt-README
- `products/self-service/` - README mit Installationskonzept
- `customer-projects/` - Struktur + README
- `docs/customers/` - Kundendokumentation-Hub
- `integrations/hardware/solar/` - Solar-Integrations-Struktur + README
- `integrations/hardware/battery/` - Batterie-Integrations-Struktur + README
- `infrastructure/kubernetes/headscale/` - Headscale Deployment-Manifests
- `cmd/tools/` & `cmd/experimental/` - Taktische Reorganisation von `cmd/`

### ⏳ In Arbeit
- Headscale Deployment (Config-Migration v0.23 → v0.27.1)
- Repo-weite Dokumentation

### 📋 TODO
- [ ] `pkg/energy/` → `products/energy-scheduler/core/energy/`
- [ ] `pkg/scheduler/` → `products/energy-scheduler/core/scheduler/`
- [x] `cmd/` Cleanup (Tactical): Tools nach `cmd/tools/`, Experimente nach `cmd/experimental/`
- [ ] `cmd/` → `platform/cmd/` (Strategische Migration)
- [ ] `pkg/` → `platform/pkg/` (außer Energy-Scheduler-bezogene)
- [ ] `deploy/` → `infrastructure/` (strukturiert nach Compose/K8s/Monitoring)
- [ ] Alte `docs/` nach neuer Diátaxis-Struktur migrieren
- [ ] Integration-READMEs für Open WebUI, n8n, ComfyUI erstellen
- [ ] Solar-/Batterie-Integrationen implementieren (nach Anlage bekannt)

## Migrations-Reihenfolge (Priorität)

### Phase 1: Foundation ✅ (Größtenteils erledigt)
1. ✅ Neue Verzeichnisstruktur erstellen
2. ✅ READMEs in Hauptverzeichnissen
3. ⏳ Headscale deployen (Netzwerk-Grundlage)

### Phase 2: Energy Scheduler (Nächstes)
1. Code extrahieren:
   ```bash
   mkdir -p products/energy-scheduler/core
   mv pkg/energy products/energy-scheduler/core/
   mv pkg/scheduler products/energy-scheduler/core/
   # Update imports
   ```

2. Solar/Battery Integrations vorbereiten:
   - Welche Anlage? (SolarEdge/SMA/Fronius?)
   - Welches Batterie-System? (Tesla/LG/BYD?)
   - Exporter implementieren

3. Dashboards migrieren:
   ```bash
   mv deploy/grafana/dashboards/energy-*.json products/energy-scheduler/dashboards/
   ```

### Phase 3: Platform Code organisieren
1. Platform-Verzeichnis erstellen:
   ```bash
   mkdir -p platform/{cmd,pkg,proto,internal,tests}
   ```

2. Services migrieren:
   ```bash
   mv cmd/* platform/cmd/  # (außer energy-scheduler-bezogene)
   mv pkg/* platform/pkg/  # (außer energy/scheduler)
   mv proto/* platform/proto/
   mv internal/* platform/internal/
   ```

3. Imports anpassen (großer Refactor!)

### Phase 4: Infrastructure organisieren
1. Kubernetes-Manifests:
   ```bash
   mkdir -p infrastructure/kubernetes/{base,overlays,operators}
   mv deploy/k3s/* infrastructure/kubernetes/
   ```

2. Compose-Stacks:
   ```bash
   mv deploy/compose/* infrastructure/compose/
   ```

3. Monitoring:
   ```bash
   mv deploy/{prometheus,grafana,loki} infrastructure/monitoring/
   ```

### Phase 5: Integrations dokumentieren
1. Pro Integration (Open WebUI, n8n, ComfyUI, SearXNG):
   - README mit Zweck, Quick Start, Config, Troubleshooting
   - Deployment-Guide
   - Config-Templates
   - Beispiele

### Phase 6: Dokumentation finalisieren
1. Docs nach Diátaxis migrieren
2. Kunden-Guides pro Use Case
3. Self-Service Installationsguide vervollständigen
4. Business-Docs (Pricing, Case Studies, etc.)

## Datei-Ownership & Responsibilities

| Verzeichnis | Owner | Zweck | Änderungs-Policy |
|-------------|-------|-------|------------------|
| `products/` | Product Team | Kundenprodukte | Requires stakeholder approval |
| `customer-projects/` | Sales/Support | Kundenprojekte | Confidential, limited access |
| `docs/customers/` | Support Team | Kundendokumentation | Must sync with product changes |
| `docs/business/` | Business Team | Konzepte, Roadmap | Version controlled, PR required |
| `platform/` | Dev Team | Core Platform | Standard dev workflow |
| `infrastructure/` | DevOps Team | Deployment | Tested before merge |
| `integrations/` | Integration Team | Externe Tools | Per-integration ownership |

## Dokumentations-Policy

Siehe `AGENTS.md` für vollständige Dokumentations-Guardrails.

**Zusammenfassung**:
- **JEDE Code-Änderung** erfordert gleichzeitige Dokumentations-Updates
- READMEs in **jedem Produkt/Integration-Verzeichnis** sind Pflicht
- Front Matter in **allen Markdown-Dateien** erforderlich
- CHANGELOG.md bei **jeder substantiellen Änderung** aktualisieren

## Commit-Message-Convention

```
<type>(<scope>): <subject>

<body>

<footer>
```

**Types**:
- `feat`: Neues Feature (products/, integrations/)
- `fix`: Bug-Fix
- `docs`: Nur Dokumentation
- `refactor`: Code-Reorganisation (z.B. Migration)
- `infra`: Infrastructure-Änderungen
- `chore`: Wartungsarbeiten

**Scopes**:
- `products`: Produkt-bezogen
- `platform`: Platform-Code
- `infra`: Infrastructure
- `integrations`: Integration-Änderungen
- `docs`: Dokumentation

**Beispiele**:
```
feat(products): Add Energy Scheduler solar integration

Implements SolarEdge API integration for Energy-aware Scheduling.

Closes #123

---

refactor(platform): Move pkg/energy to products/energy-scheduler/core

Part of repository restructuring according to REPOSITORY_STRUCTURE.md

---

docs(customers): Add Headscale setup guide

Guide for Self-Service customers to deploy Headscale networking.
```

## Validierung

### Pre-Commit Checks
```bash
# Strukturvalidierung
./scripts/validate/check-repo-structure.sh

# Dokumentations-Front-Matter
make precommit  # oder: pre-commit run --all-files

# Broken Links
./scripts/validate/check-broken-links.sh
```

### CI/CD Checks
- Verzeichnisstruktur-Compliance
- README-Existenz in Produkt/Integration-Verzeichnissen
- Front-Matter-Validierung
- Broken Link Detection

## Migration-Tracking

Siehe `REORGANIZATION_PLAN.md` für detaillierten Migrations-Plan.

**Status-Tracking**:
```bash
# Aktuellen Migrations-Status anzeigen
./scripts/repo-migration-status.sh

# Migrations-Progress (TODO)
# [ ] 20% - Foundation
# [ ] 40% - Energy Scheduler
# [ ] 60% - Platform Code
# [ ] 80% - Infrastructure
# [ ] 100% - Dokumentation
```

## FAQ

### Q: Wo füge ich ein neues Feature hinzu?
**A**: Kommt darauf an:
- **Kundenfeature**: `products/<product>/`
- **Platform-Feature**: `platform/pkg/` oder `platform/cmd/`
- **Infrastructure**: `infrastructure/kubernetes/` oder `infrastructure/compose/`
- **Integration**: `integrations/<category>/<integration>/`

### Q: Wo dokumentiere ich etwas?
**A**: Diátaxis Framework nutzen:
- **Tutorial**: `docs/1_tutorials/`
- **How-to**: `docs/2_how-to/`
- **Reference**: `docs/3_reference/`
- **Explanation**: `docs/4_explanation/`
- **Kundendoku**: `docs/customers/`
- **Business**: `docs/6_business/`

### Q: Darf ich alte Struktur noch nutzen?
**A**: Nur bis Migration abgeschlossen:
- **Lesen**: Ja
- **Schreiben**: Nur in Notfällen, dann Issue für Migration erstellen
- **Neue Features**: NUR in neuer Struktur!

### Q: Was passiert mit `cmd/` und `pkg/`?
**A**: Migration zu `platform/`:
- `cmd/` → `platform/cmd/` (außer energy-scheduler → `products/`)
- `pkg/` → `platform/pkg/` (außer energy/scheduler → `products/`)
- Timing: Nach Headscale-Deployment (Phase 2)

## Kontakt bei Fragen

- **Repo-Struktur-Fragen**: matthias@fluxibri.org
- **Migration-Support**: Siehe `REORGANIZATION_PLAN.md` → Issues
- **Dokumentations-Policy**: Siehe `AGENTS.md`

---

**Letzte Aktualisierung**: 2025-11-28
**Nächstes Review**: Nach Headscale-Deployment & Energy-Scheduler-Migration
