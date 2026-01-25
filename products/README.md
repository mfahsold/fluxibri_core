---
title: "Fluxibri Produkte"
updated: 2026-01-09
---

# Fluxibri Produkte

Dieses Verzeichnis enthält alle kundenorientierten Produkte und Service-Delivery-Pakete.

## 📦 Service-Delivery-Modelle

### 1. [Self-Service](./self-service/)
**Zielgruppe**: Erfahrene IT-Teams mit Kubernetes-Kenntnissen

Dokumentation, vorkonfigurierte Skripte und Community-Support für eigenständiges Setup einer Fluxibri-Installation.

**Inhalt**:
- 📖 Schritt-für-Schritt Installationsanleitung
- 🔧 Automatisierungsskripte
- ⚙️ Konfigurationsvorlagen
- ✅ Validierungstools

### 2. [Assisted Setup](./assisted-setup/)
**Zielgruppe**: IT-Teams mit Grundkenntnissen, die Remote-Unterstützung benötigen

Beratung, Assessment und Remote-Support während der Installation.

**Inhalt**:
- 📊 Assessment-Tools
- 🎭 Deployment Playbooks (Ansible/Terraform)
- 🛠️ Remote-Support-Tools
- 📈 Monitoring-Dashboards

### 3. [Schlüsselfertig / Turnkey](./turnkey/)
**Zielgruppe**: Organisationen ohne eigene IT-Ressourcen

Vollständige Implementation vor Ort durch Fluxibri-Team.

**Inhalt**:
- 🏗️ Referenzarchitekturen
- 💻 Hardware-spezifische Konfigurationen
- 🚀 Vollautomatisierte Deployment-Skripte
- 📋 Kundenprojekt-Templates

## 🔋 Energy-aware Scheduler (Eigenentwicklung)

### [Energy Scheduler](./energy-scheduler/)

> NOTE: On 2026-01-13 this repository was pruned to an energy-first subset. Several product folders (assisted-setup, self-service, turnkey) and exo deployment manifests were archived to `docs/7_archive/pruned-2026-01-13/`. See the archive for removed components and migration notes.
**USP von Fluxibri**: Intelligentes, energiebewusstes Workload-Scheduling

Unsere proprietäre Lösung für CO₂-optimierte KI-Workload-Verteilung:
- ☀️ Priorisierung bei hoher Solarstrom-Verfügbarkeit
- 🔋 Integration mit Batterie-Management-Systemen
- 📊 CO₂-Bilanz-Reporting
- ⚡ Automatische Workload-Verlagerung

---

## Verwendung

Wählen Sie das passende Service-Modell basierend auf Ihren Ressourcen und Anforderungen:

| Kriterium | Self-Service | Assisted Setup | Turnkey |
|-----------|-------------|----------------|---------|
| IT-Expertise | Hoch | Mittel | Keine |
| Zeitaufwand | Tage-Wochen | Tage | Stunden |
| Kosten | Niedrig | Mittel | Hoch |
| Support | Community | Remote | Vor Ort |

Siehe auch: [Kundendokumentation](../docs/customers/) für detaillierte Anleitungen.
