---
title: "Gap-Analyse: Repository vs. Konzeptpapier"
summary: Detaillierte Analyse der Abweichungen zwischen Ist-Zustand und Ziel-Struktur
updated: 2025-11-28
---

# Gap-Analyse: Fluxibri Repository Streamlining

**Datum**: 2025-11-28
**Scope**: Abgleich zwischen REPOSITORY_STRUCTURE.md, Fluxibri_Concept.md, PRD und tatsächlichem Code
**Status**: ⚠️ Erhebliche Lücken identifiziert

---

## Executive Summary

Das Repository befindet sich in einer **aktiven Transition-Phase**. Die neue Verzeichnisstruktur (`products/`, `integrations/`, `infrastructure/`) existiert bereits als **Skeleton**, aber der **meiste Code und Content liegt noch in der alten Struktur** (`pkg/`, `deploy/`, Root-Level).

**Kernbefunde**:
1. ✅ **Strukturen existieren** - Neue Verzeichnisse sind angelegt
2. ❌ **Code fehlt** - Migration von `pkg/` → `products/` nicht durchgeführt
3. ❌ **Implementierungen fehlen** - Solar/Battery/Integrations sind nur Platzhalter
4. ⚠️ **Duplikate** - Fehlerhafte Verzeichnisse in `integrations/hardware/` und `integrations/backends/`
5. ⚠️ **Dokumentation** - Teilweise ohne Front Matter, `docs/customers/` fehlt

---

## 1. Energy Scheduler (Eigenentwicklung)

### ✅ Was existiert

**Code-Basis** (in `pkg/`):
- `pkg/energy/` - Vollständig implementiert (Budget, Power Profile, Telemetry, Metrics Fetcher)
- `pkg/scheduler/` - Task Scheduler mit Tests
- `pkg/memvid/energy_*` - Energy Monitoring (NVML, LevelZero)
- `pkg/warpstore/energy` - Energy-bezogene Warpstore-Features

**Produktstruktur**:
- `products/energy-scheduler/` - Verzeichnisstruktur vorhanden
- `products/energy-scheduler/README.md` - ✅ **Exzellent dokumentiert** (5517 Zeilen, detailliert)

### ❌ Kritische Gaps

1. **`products/energy-scheduler/core/` ist LEER**
   - Sollte enthalten: `energy/`, `scheduler/`, `metrics/`
   - Aktuell: 0 Dateien

2. **`products/energy-scheduler/integrations/` ist LEER**
   - Sollte enthalten: Solar/Battery Integrationen
   - Aktuell: 0 Unterverzeichnisse

3. **Code-Migration nicht durchgeführt**
   - `pkg/energy/` → `products/energy-scheduler/core/energy/` ❌
   - `pkg/scheduler/` → `products/energy-scheduler/core/scheduler/` ❌
   - Import-Pfade müssen angepasst werden
   - Build-System (Makefile, Docker) muss angepasst werden

4. **Dashboards fehlen**
   - `products/energy-scheduler/dashboards/` ist leer
   - Grafana Dashboards sollten von `deploy/grafana/` migriert werden

### 📊 Impact

**High Priority** - Energy Scheduler ist das **Alleinstellungsmerkmal** laut Konzeptpapier!

---

## 2. Solar/Battery Integrationen

### ✅ Was existiert

**Struktur**:
- `integrations/hardware/solar/` - Verzeichnisse für SolarEdge, SMA, Fronius, Generic
- `integrations/hardware/battery/` - Verzeichnisse für Tesla, LG Chem, BYD, Generic

**Dokumentation**:
- `integrations/hardware/solar/README.md` - ✅ **Sehr gut** (168 Zeilen, detailliert)
- `integrations/hardware/battery/README.md` - ✅ **Sehr gut** (253 Zeilen, Use Cases, Metriken)

### ❌ Kritische Gaps

1. **ALLE Unterverzeichnisse sind LEER**
   - `solaredge/`, `sma/`, `fronius/`, `generic/` - 0 Dateien
   - `tesla-powerwall/`, `lg-chem/`, `byd/`, `generic/` - 0 Dateien

2. **Keine Implementierungen**
   - Kein Python/Go Code für Exporters
   - Keine Kubernetes Manifests
   - Keine Konfigurationsbeispiele (außer in README)

3. **Verzeichnis-Fehler in `integrations/hardware/`**
   - ❌ `integrations/hardware/comfyui/` - **FALSCH** (sollte in `applications/` sein)
   - ❌ `integrations/hardware/n8n/` - **FALSCH**
   - ❌ `integrations/hardware/open-webui/` - **FALSCH**
   - ❌ `integrations/hardware/searxng/` - **FALSCH**
   - ❌ `integrations/hardware/mcp-gateway/` - **FALSCH**
   - Diese müssen gelöscht werden!

### 📊 Impact

**Medium Priority** - Konzept beschreibt diese als "empfohlen" für CO₂-Optimierung, aber nicht MVP-kritisch.

---

## 3. Delivery-Modelle (Self-Service, Assisted, Turnkey)

### ✅ Was existiert

**Produktstruktur**:
- `products/self-service/` - Verzeichnisstruktur vorhanden
- `products/assisted-setup/` - Verzeichnisstruktur vorhanden
- `products/turnkey/` - Verzeichnisstruktur vorhanden

**Dokumentation**:
- `products/self-service/README.md` - ✅ **Exzellent** (129 Zeilen, sehr detailliert)

### ❌ Kritische Gaps

1. **READMEs fehlen**
   - `products/assisted-setup/README.md` - ❌ **FEHLT**
   - `products/turnkey/README.md` - ❌ **FEHLT**

2. **ALLE Inhalte fehlen**
   - `self-service/installation-guide/` - 0 Dateien (README verweist auf 01-planning.md bis 06-validation.md - **EXISTIEREN NICHT**)
   - `self-service/scripts/` - 0 Dateien (README verweist auf setup-cluster.sh, deploy-fluxibri.sh - **EXISTIEREN NICHT**)
   - `self-service/configs/` - 0 Dateien
   - `self-service/validation/` - 0 Dateien
   - `assisted-setup/*` - ALLE Unterverzeichnisse leer
   - `turnkey/*` - ALLE Unterverzeichnisse leer

3. **Bestehende Skripte nicht organisiert**
   - Root `scripts/` hat viele Deployment-Skripte (quickstart.sh, etc.)
   - Diese sollten nach `products/self-service/scripts/` oder `scripts/deployment/` migriert werden

### 📊 Impact

**High Priority** - Konzept basiert auf drei Delivery-Modellen als **Geschäftsmodell-Kern**!

---

## 4. Integrations (Applications + Backends)

### ✅ Was existiert

**Tatsächliche Deployments** (in `deploy/`):
- `deploy/k3s/apps/open-webui/` - Kubernetes Manifests vorhanden
- `deploy/k3s/apps/comfyui/` - Kubernetes Manifests vorhanden
- `deploy/k3s/apps/n8n/` - Kubernetes Manifests vorhanden
- `deploy/k3s/apps/searxng/` - Kubernetes Manifests vorhanden
- `deploy/compose/docker-compose.n8n.yml` - Docker Compose Config
- `deploy/k3s/kubeai/` - KubeAI Backend-Configs
- `deploy/k3s/kubeai/vllm/` - vLLM Backend-Configs

### ❌ Kritische Gaps

1. **`integrations/applications/` ist KOMPLETT LEER**
   - `open-webui/`, `n8n/`, `comfyui/`, `searxng/`, `mcp-gateway/` - 0 Dateien
   - Keine READMEs, keine Manifests, keine Docs

2. **`integrations/backends/` ist FALSCH strukturiert**
   - Enthält: comfyui, n8n, open-webui, searxng, mcp-gateway - **FALSCH!**
   - Sollte enthalten: kubeai, vllm, ollama, petals
   - Alle Verzeichnisse sind leer

3. **Migration nicht durchgeführt**
   - `deploy/k3s/apps/` → `integrations/applications/` nicht migriert
   - `deploy/k3s/kubeai/` → `integrations/backends/kubeai/` nicht migriert

4. **Integration-READMEs fehlen komplett**
   - Laut AGENTS.md muss JEDE Integration ein README haben mit:
     - Zweck & Features
     - Quick Start (< 5 Min)
     - Konfiguration
     - Troubleshooting
     - Beispiele
   - Aktuell: 0 READMEs in `integrations/`

### 📊 Impact

**High Priority** - Konzept listet Open WebUI, n8n, ComfyUI als **Kernprodukte**!

---

## 5. Infrastructure (Headscale, K3s, Monitoring)

### ✅ Was existiert

**Headscale** (NEU in Ziel-Struktur):
- `infrastructure/kubernetes/headscale/` - ✅ **Vollständig implementiert**
  - `base/` mit Kubernetes Manifests
  - `config-example-v0.27.1.yaml`
  - `deploy.sh`
  - `overlays/` für verschiedene Environments
  - `README.md` (vermutlich vorhanden)

**K3s Infrastruktur** (noch in alter Struktur):
- `deploy/k3s/` - Vollständige K3s-Deployment-Struktur
  - `apps/`, `core/`, `kubeai/`, `secrets/`
  - Monitoring (Prometheus, Grafana, Loki)
  - Storage-Konfigurationen

### ❌ Kritische Gaps

1. **K3s-Infrastruktur nicht migriert**
   - `deploy/k3s/core/` → `infrastructure/kubernetes/base/` ❌
   - `deploy/k3s/kubeai/` → `infrastructure/kubernetes/operators/kubeai/` ❌

2. **Monitoring nicht migriert**
   - `deploy/k3s/core/monitoring/` → `infrastructure/monitoring/prometheus/` ❌
   - Grafana Dashboards sollten nach `infrastructure/monitoring/grafana/` ❌

3. **Docker Compose nicht organisiert**
   - `deploy/compose/` → `infrastructure/compose/` ❌

### 📊 Impact

**Medium Priority** - Headscale ist bereits migriert (✅), Rest ist funktional aber falsch strukturiert.

---

## 6. Dokumentations-Struktur (Diátaxis Framework)

### ✅ Was existiert

**Diátaxis-Struktur** vorhanden:
- `docs/1_tutorials/` - 6 Markdown-Dateien
- `docs/2_how-to/` - **348 Markdown-Dateien** (sehr umfangreich!)
- `docs/3_reference/` - Vorhanden
- `docs/4_explanation/` - Vorhanden
- `docs/5_development/` - Vorhanden
- `docs/6_business/` - Vorhanden (Fluxibri_Concept.md, PRD, etc.)
- `docs/7_archive/` - Vorhanden (Archiv)

**Business-Docs**:
- `docs/6_business/Fluxibri_Concept.md` - ✅ Konzeptpapier vorhanden
- `docs/6_business/Product_Requirements_Document.md` - ✅ PRD vorhanden
- `docs/6_business/Customer_Overview.md` - ✅ Kunden-Übersicht vorhanden

### ❌ Kritische Gaps

1. **`docs/customers/` fehlt komplett**
   - Laut REPOSITORY_STRUCTURE.md sollte es einen separaten `docs/customers/` Hub geben
   - Aktuell: Verzeichnis existiert nicht

2. **Front Matter Compliance**
   - `docs/6_business/Fluxibri_Concept.md` - ❌ **KEIN Front Matter** (AGENTS.md Violation!)
   - Viele ältere Docs haben kein/unvollständiges Front Matter
   - Pre-Commit Hook sollte dies validieren

3. **Tutorials fehlen**
   - Nur 6 Tutorials bei 348 How-To Guides
   - Konzept spricht von "Quick Start < 15 Minuten" - Tutorial-Gap!

4. **Kundendokumentation verstreut**
   - `Customer_Overview.md` liegt in `docs/6_business/`
   - Sollte nach `docs/customers/` migriert werden

### 📊 Impact

**Medium Priority** - Dokumentation ist umfangreich, aber Struktur nicht perfekt aligned.

---

## 7. Platform Code (cmd/, pkg/ → platform/)

### ✅ Was existiert

**Aktueller Code**:
- `cmd/` - 84 Service-Binaries (orchestrator, api_server, model_server, etc.)
- `pkg/` - 86 Libraries (orchestrator, api, model, llm_service, etc.)
- `proto/` - Protocol Buffers
- `internal/` - Internal Packages

### ❌ Kritische Gaps

1. **Migration nicht durchgeführt**
   - `cmd/` → `platform/cmd/` ❌ (außer energy-scheduler → products/)
   - `pkg/` → `platform/pkg/` ❌ (außer energy/scheduler → products/)
   - `proto/` → `platform/proto/` ❌
   - `internal/` → `platform/internal/` ❌

2. **Import-Pfade müssen angepasst werden**
   - Großer Refactor erforderlich (alle `import "github.com/mfahsold/fluxibri_core/pkg/*"` ändern)
   - Go module paths anpassen
   - Docker build paths anpassen
   - CI/CD Pipelines anpassen

3. **`platform/` Verzeichnis existiert nicht**
   - Laut REPOSITORY_STRUCTURE.md sollte `platform/` der neue Ort sein
   - Aktuell: Verzeichnis nicht erstellt

### 📊 Impact

**Low Priority (für jetzt)** - Code funktioniert in alter Struktur, Migration ist großer Aufwand aber nicht dringend.

---

## Zusammenfassung: Prioritäten

### 🔴 CRITICAL (Phase 1 - Sofort angehen)

1. **Energy Scheduler Code migrieren**
   - `pkg/energy/` → `products/energy-scheduler/core/energy/`
   - `pkg/scheduler/` → `products/energy-scheduler/core/scheduler/`
   - Import-Pfade anpassen
   - **Warum kritisch**: USP des Produkts, im Konzept zentral

2. **Delivery-Modelle Content erstellen**
   - READMEs für `assisted-setup/` und `turnkey/` schreiben
   - Installations-Guides in `self-service/installation-guide/` erstellen (01-planning.md bis 06-validation.md)
   - Skripte in `self-service/scripts/` erstellen oder migrieren
   - **Warum kritisch**: Geschäftsmodell-Kern, Kunden brauchen diese Guides

3. **Integration-READMEs erstellen**
   - `integrations/applications/open-webui/README.md` - Quick Start, Config, Troubleshooting
   - `integrations/applications/n8n/README.md`
   - `integrations/applications/comfyui/README.md`
   - `integrations/applications/searxng/README.md`
   - `integrations/backends/kubeai/README.md`
   - **Warum kritisch**: AGENTS.md Requirement, Kunden-facing

4. **Fehlerhafte Verzeichnisse bereinigen**
   - `integrations/hardware/comfyui/` LÖSCHEN
   - `integrations/hardware/n8n/` LÖSCHEN
   - `integrations/hardware/open-webui/` LÖSCHEN
   - `integrations/hardware/searxng/` LÖSCHEN
   - `integrations/hardware/mcp-gateway/` LÖSCHEN
   - `integrations/backends/` KOMPLETT LÖSCHEN und neu strukturieren (kubeai, vllm, ollama, petals)
   - **Warum kritisch**: Verwirrend, falsche Struktur

### 🟡 IMPORTANT (Phase 2 - Nächste 2-4 Wochen)

5. **Solar/Battery Integrationen implementieren (mindestens 1)**
   - Entscheidung: Welches System? (SolarEdge? Tesla Powerwall?)
   - Prometheus Exporter implementieren
   - Kubernetes Manifests erstellen
   - README mit Setup-Anleitung
   - **Warum wichtig**: Konzept-Versprechen, aber nicht MVP-kritisch

6. **Deployment-Manifests migrieren**
   - `deploy/k3s/apps/` → `integrations/applications/` (mit READMEs!)
   - `deploy/k3s/kubeai/` → `integrations/backends/kubeai/`
   - **Warum wichtig**: Strukturbereinigung, bessere Wartbarkeit

7. **Dokumentation bereinigen**
   - `docs/customers/` erstellen
   - `Customer_Overview.md` migrieren
   - Front Matter zu `Fluxibri_Concept.md` hinzufügen
   - Mehr Tutorials erstellen (Quick Start, First Deployment)
   - **Warum wichtig**: Compliance, Kundenerfahrung

### 🟢 NICE-TO-HAVE (Phase 3 - Nach MVP)

8. **Platform Code migrieren**
   - `cmd/`, `pkg/`, `proto/`, `internal/` → `platform/`
   - Import-Pfade refactoren
   - Build-System anpassen
   - **Warum später**: Großer Aufwand, Code funktioniert bereits

9. **Infrastructure konsolidieren**
   - `deploy/k3s/core/` → `infrastructure/kubernetes/`
   - `deploy/compose/` → `infrastructure/compose/`
   - Monitoring nach `infrastructure/monitoring/`
   - **Warum später**: Funktional, nur strukturelle Verbesserung

---

## Nächste Schritte (Empfehlung)

### Schritt 1: Sofortmaßnahmen (1-2 Tage)
1. Fehlerhafte Verzeichnisse löschen (`integrations/hardware/{comfyui,n8n,etc.}`)
2. `integrations/backends/` korrekt strukturieren (kubeai/, vllm/, ollama/, petals/)
3. Front Matter zu `Fluxibri_Concept.md` hinzufügen

### Schritt 2: Content-Sprint (3-5 Tage)
1. READMEs für Delivery-Modelle schreiben (assisted-setup, turnkey)
2. Integration-READMEs erstellen (Open WebUI, n8n, ComfyUI, SearXNG, KubeAI)
3. Self-Service Installations-Guides schreiben (01-planning.md bis 06-validation.md)

### Schritt 3: Code-Migration (5-10 Tage)
1. Energy Scheduler migrieren (`pkg/energy` + `pkg/scheduler` → `products/`)
2. Import-Pfade anpassen
3. Build-System testen
4. CI/CD Pipelines anpassen

### Schritt 4: Implementierung (Backlog)
1. Erste Solar/Battery Integration implementieren
2. Self-Service Scripts erstellen
3. Tutorials schreiben

---

## Metriken

**Strukturelle Readiness**: ~30%
- ✅ Verzeichnisse existieren (100%)
- ⚠️ READMEs vorhanden (40%)
- ❌ Inhalte vorhanden (10%)

**Konzept-Alignment**: ~50%
- ✅ Vision dokumentiert (100%)
- ✅ Energy Scheduler Code vorhanden (100%, aber falsche Location)
- ⚠️ Delivery-Modelle beschrieben (30% - nur self-service README)
- ❌ Integrationen dokumentiert (0%)

**AGENTS.md Compliance**: ~60%
- ✅ Diátaxis Struktur (90%)
- ⚠️ Front Matter (70% - viele Docs OK, einige fehlen)
- ❌ Integration-READMEs (0%)
- ❌ Mandatory Dokumentations-Updates (nur teilweise)

---

**Erstellt mit Claude Code** 🤖
**Nächstes Review**: Nach Phase 1 Completion
