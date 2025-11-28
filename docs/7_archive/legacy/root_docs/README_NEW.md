# Fluxibri
**Lokale KI-Infrastruktur für verantwortungsvolle Organisationen**

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/status-Alpha-orange.svg)](docs/business/roadmap/2026.md)

---

## 🎯 Was ist Fluxibri?

Fluxibri bietet **Dienstleistungen, Installationsskripte und Konfigurationen** für lokale KI-Infrastruktur, die speziell für **kleine und mittlere gemeinwohlorientierte Organisationen** entwickelt wurde.

### Das Problem
- **70%** der deutschen Daten liegen in US-Clouds (US CLOUD Act)
- **62%** glauben, Cloud-KI ist nicht DSGVO-konform
- **65%** berichten von unerwarteten Cloud-KI-Kosten
- **93%** möchten einen deutschen KI-Anbieter - **praktische Alternativen fehlen**

### Unsere Lösung
✅ **Datensouverän** - Ihre Daten bleiben bei Ihnen
✅ **Kostenplanbar** - Fixkosten statt variable Cloud-Kosten
✅ **Nachhaltig** - CO₂-optimiert durch Energy-aware Scheduling
✅ **Open Source** - Keine Vendor Lock-ins
✅ **Schlüsselfertig** - Vom Konzept bis zur fertigen Installation

---

## 🚀 Für wen ist Fluxibri?

### Coworking Spaces
KI-Services als Mehrwert für Mitglieder - ohne Cloud-Abhängigkeit

### FabLabs & Makerspaces
KI-gestützte Fertigung und Design-Tools vor Ort

### Bildungseinrichtungen
Hands-on KI-Workshops ohne Datenabfluss

### NGOs & Vereine
Sichere Verarbeitung sensibler Daten (Beratung, Gesundheit)

[Mehr Use Cases →](docs/customers/use-cases/)

---

## 📦 Service-Modelle

Wir bieten **drei Wege**, Fluxibri in Ihrer Organisation zu nutzen:

### 1. 🛠️ Self-Service
**Für: Erfahrene IT-Teams**

- Detaillierte Installationsanleitungen
- Vorkonfigurierte Skripte
- Community-Support
- **Kosten**: Hardware + Zeitinvestment

[Self-Service Guide →](products/self-service/)

### 2. 🤝 Assisted Setup
**Für: IT-Teams mit Grundkenntnissen**

- Initiales Assessment
- Remote-Unterstützung während Installation
- Deployment-Playbooks
- **Kosten**: ab 3.000 € + Hardware

[Assisted Setup →](products/assisted-setup/)

### 3. 🎁 Schlüsselfertig (Turnkey)
**Für: Organisationen ohne IT-Ressourcen**

- Komplette Planung & Installation
- Vor-Ort Deployment
- Schulung & Dokumentation
- **Kosten**: ab 8.000 € + Hardware

[Turnkey Service →](products/turnkey/)

---

## ⚡ Kernfunktionen

### KI-Anwendungen (sofort nutzbar)
- **Open WebUI** - GPT-ähnliches Chat-Interface
- **ComfyUI** - Bildgenerierung (Stable Diffusion)
- **n8n** - KI-gestützte Automatisierungen
- **SearXNG** - Privacy-first Websuche
- **MCP Gateway** - Tool-Integration

### Technische Basis
- **Kubernetes/K3s** - Container-Orchestrierung
- **KubeAI/vLLM** - High-Performance LLM Inference
- **Heterogene Hardware** - GPU, CPU, NPU Mixed Clusters
- **Monitoring** - Prometheus, Grafana, Loki

### 🔋 Energy-aware Scheduler (Eigenentwicklung)
**Unser USP**: Intelligente Workload-Verteilung für CO₂-Neutralität

- ☀️ Priorisierung bei hoher Solarstrom-Verfügbarkeit
- 🔋 Batterie-Integration
- 📊 CO₂-Reporting
- **40-80% CO₂-Reduktion** in Referenzinstallationen

[Energy Scheduler Details →](products/energy-scheduler/)

---

## 🏗️ Repository-Struktur

```
fluxibri_core/
├── products/                    # 🎯 KUNDENPRODUKTE
│   ├── self-service/           # Self-Service Paket
│   ├── assisted-setup/         # Assisted Setup Tools
│   ├── turnkey/                # Turnkey Service Templates
│   └── energy-scheduler/       # Energy-aware Scheduler (USP)
│
├── customer-projects/          # 🏢 Kundenprojekte & Templates
├── docs/                       # 📚 Dokumentation
│   ├── customers/              # Kundendokumentation
│   ├── technical/              # Technische Docs
│   └── business/               # Business-Docs & Konzept
│
├── integrations/               # 🔌 Integrationen
│   ├── applications/           # Open WebUI, n8n, ComfyUI, etc.
│   ├── backends/               # KubeAI, vLLM, Ollama, Petals
│   └── hardware/               # NVIDIA, Axera, Solar, Battery
│
├── platform/                   # 🔧 Platform Development (intern)
├── infrastructure/             # 🏗️ Infrastructure (K8s, Compose, etc.)
└── tools/                      # 🛠️ Dev-Tools (intern)
```

[Detaillierte Struktur →](REORGANIZATION_PLAN.md)

---

## 💰 Preisbeispiele

### Coworking Space (Klein)
- **Hardware**: 5.000-10.000 € (GPUs, Server, Solar)
- **Setup**: 3.000 € (Assisted) oder 8.000 € (Turnkey)
- **Laufend**: 200-400 €/Jahr Stromeinsparung durch Solar

### FabLab (Mittel)
- **Hardware**: 10.000-20.000 €
- **Setup**: 5.000 € (Assisted) oder 12.000 € (Turnkey)
- **Laufend**: 500-1.000 €/Jahr Einsparung

[Detaillierte Preise →](docs/business/pricing/)

---

## 🎓 Schnellstart

### Option 1: Self-Service (für IT-Profis)

```bash
# 1. Repository klonen
git clone https://github.com/fluxibri/fluxibri_core.git
cd fluxibri_core/products/self-service

# 2. Installationsguide lesen
cat installation-guide/README.md

# 3. Deployment starten
./scripts/setup-cluster.sh
```

[Self-Service Guide →](products/self-service/README.md)

### Option 2: Assisted/Turnkey Setup

[Kontakt aufnehmen →](mailto:sales@fluxibri.org) für:
- Kostenlose Erstberatung
- Hardware-Empfehlung
- Individuelle Kostenschätzung

---

## 📊 Erfolgsgeschichten

> "Wir haben unsere Cloud-KI-Kosten von 400 €/Monat auf 50 €/Monat Strom reduziert - und volle Datenkontrolle."
> — **Green Collective Coworking, Köln**

> "Fluxibri macht KI-Schulungen endlich DSGVO-konform möglich. Keine Datenabflüsse mehr!"
> — **VHS Freiburg**

[Mehr Case Studies →](docs/business/case-studies/)

---

## 🌱 Nachhaltigkeit

### CO₂-Einsparung durch Energy-aware Scheduling

| Szenario | CO₂-Reduktion | Investition Solar |
|----------|---------------|-------------------|
| Klein (Coworking) | 40-60% | 5k-10k € |
| Mittel (FabLab) | 50-70% | 10k-20k € |
| Groß (Bildung) | 60-80% | 20k-50k € |

**Empfehlung**: Installation mit Solaranlage + Batteriespeicher für maximale CO₂-Neutralität

---

## 🤝 Community & Support

### Community (kostenlos)
- **Forum**: https://community.fluxibri.org
- **Discord**: https://discord.gg/fluxibri
- **GitHub**: https://github.com/fluxibri/fluxibri_core

### Kommerzieller Support
| Option | Reaktionszeit | Preis |
|--------|---------------|-------|
| E-Mail Support | 2 Werktage | Inkl. bei Setup |
| Premium Support | 4 Stunden | 200 €/Monat |
| On-Site Support | Nach Vereinbarung | Auf Anfrage |

[Kontakt →](mailto:support@fluxibri.org)

---

## 🗺️ Roadmap 2026

- **Q4 2025**: ✅ Prototyp im ersten Coworking Space
- **Q1 2026**: 🚧 5 Referenz-Installationen
- **Q2 2026**: 🔜 Community-Edition Launch
- **Q3 2026**: 🔜 Premium Features (Multi-Site)

[Detaillierte Roadmap →](docs/business/roadmap/2026.md)

---

## 🏢 Über uns

**Fluxibri** ist ein Startup mit Gemeinwohlfokus.

Wir glauben:
- Digitale Souveränität darf kein Privileg sein
- KI-Nutzung muss nachhaltig sein
- Open Source schafft Vertrauen
- Kleine Organisationen verdienen große Lösungen

**Gründer**: [Name] - 7 Jahre IT-Consulting, Kubernetes-Experte
**Rechtsform**: In Gründung (Verantwortungseigentum / Purpose-Modell)
**Standort**: Deutschland

[Mehr über uns →](docs/business/about/)

---

## 📄 Lizenz

- **Fluxibri Core**: Apache 2.0 (Open Source)
- **Energy-aware Scheduler**: Proprietär, aber kostenlos für alle Fluxibri-Installationen
- **Dokumentation**: CC BY-SA 4.0

---

## 🎯 Nächste Schritte

### Für Organisationen
1. [Use Case erkunden](docs/customers/use-cases/)
2. [Hardware-Bedarf prüfen](docs/customers/getting-started/hardware-requirements.md)
3. [Service-Modell wählen](docs/customers/getting-started/choose-service-model.md)
4. [Kontakt aufnehmen](mailto:sales@fluxibri.org)

### Für Entwickler
1. [Technical Docs lesen](docs/technical/)
2. [Contributing Guide](CONTRIBUTING.md)
3. [Development Setup](platform/README.md)
4. [Community beitreten](https://community.fluxibri.org)

### Für Investoren/Förderer
1. [Business-Konzept lesen](docs/business/concept/Fluxibri_Konzept_v1.md)
2. [Roadmap ansehen](docs/business/roadmap/2026.md)
3. [Kontakt aufnehmen](mailto:invest@fluxibri.org)

---

<p align="center">
  <strong>Fluxibri - Lokale KI für eine souveräne und nachhaltige Zukunft</strong>
  <br>
  <a href="https://fluxibri.org">fluxibri.org</a> |
  <a href="mailto:hello@fluxibri.org">hello@fluxibri.org</a>
</p>
