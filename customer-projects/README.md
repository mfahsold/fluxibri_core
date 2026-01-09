---
title: "Fluxibri Kundenprojekte"
updated: 2026-01-09
---

# Fluxibri Kundenprojekte

Dieses Verzeichnis dient der Verwaltung von Kundenprojekten und Referenz-Installationen.

## 📋 Verzeichnisstruktur

### [templates/](./templates/)
Wiederverwendbare Projekt-Templates für verschiedene Kundenszenarien:

- **Coworking Space Template** - Standard-Setup für Coworking Spaces
- **FabLab Template** - Maker-Space mit ComfyUI-Schwerpunkt
- **Bildungseinrichtung Template** - Multi-User Setup mit Rechteverwaltung
- **NGO Template** - DSGVO-konforme, sichere Installation

### [reference-installations/](./reference-installations/)
Anonymisierte Referenz-Installationen als Best-Practice-Beispiele:

- Erfolgreiche Deployments
- Lessons Learned
- Performance-Benchmarks
- Konfigurations-Beispiele

## 🎯 Verwendung

### Neues Kundenprojekt starten

\`\`\`bash
# 1. Template kopieren
cp -r templates/coworking-space customer-projects/[kunde-name]-[jahr]

# 2. Projekt anpassen
cd customer-projects/[kunde-name]-[jahr]
vim project-config.yaml

# 3. Deployment durchführen
./deploy.sh
\`\`\`

### Best Practices

1. **Naming Convention**: \`[kundenname]-[jahr]-[monat]\`
   - Beispiel: \`green-space-coworking-2025-11\`

2. **Dokumentation**: Jedes Projekt sollte enthalten:
   - \`README.md\` - Projektübersicht
   - \`DEPLOYMENT.md\` - Deployment-Dokumentation
   - \`HANDOVER.md\` - Übergabe-Dokumentation für Kunden
   - \`config/\` - Alle Konfigurationsdateien
   - \`docs/\` - Kundendokumentation

3. **Vertraulichkeit**:
   - Keine sensiblen Daten committen
   - Verwende \`.env\` und \`.gitignore\`
   - Anonymisiere Referenz-Installationen

4. **Versionierung**:
   - Tag bei Übergabe: \`v1.0-handover\`
   - Support-Updates: \`v1.1\`, \`v1.2\`, etc.

## 📊 Projekt-Template Struktur

Jedes Kundenprojekt sollte folgende Struktur haben:

\`\`\`
[kunde-name]-[jahr]/
├── README.md                    # Projektübersicht
├── DEPLOYMENT.md                # Deployment-Log
├── HANDOVER.md                  # Übergabe-Dokumentation
├── project-config.yaml          # Zentrale Konfiguration
├── config/
│   ├── kubernetes/              # K8s Manifests
│   ├── applications/            # App-Configs (Open WebUI, n8n, etc.)
│   └── monitoring/              # Monitoring-Dashboards
├── scripts/
│   ├── deploy.sh                # Deployment-Script
│   ├── backup.sh                # Backup-Script
│   └── restore.sh               # Restore-Script
├── docs/
│   ├── architecture-diagram.png # Architektur
│   ├── user-guide.pdf           # Benutzerhandbuch
│   └── admin-guide.pdf          # Admin-Handbuch
└── .env.example                 # Environment-Template
\`\`\`

## 🔒 Sicherheit & Datenschutz

**WICHTIG**: Dieses Verzeichnis kann sensible Kundendaten enthalten!

- [ ] Niemals Passwörter oder API-Keys committen
- [ ] \`.env\` Dateien in \`.gitignore\`
- [ ] Anonymisiere IPs und Hostnamen vor dem Commit
- [ ] Verwende separate private Repos für kritische Projekte
- [ ] Referenz-Installationen: Kundenzustimmung einholen

## 📝 Projekt-Lifecycle

### 1. Pre-Sales
- [ ] Anforderungsanalyse
- [ ] Hardware-Empfehlung
- [ ] Kostenschätzung
- [ ] Angebot erstellen

### 2. Planung
- [ ] Projekt-Template kopieren
- [ ] Konfiguration anpassen
- [ ] Deployment-Plan erstellen
- [ ] Risiken identifizieren

### 3. Implementation
- [ ] Hardware-Setup
- [ ] Kubernetes-Cluster
- [ ] Fluxibri-Installation
- [ ] Anwendungen deployen
- [ ] Tests durchführen

### 4. Handover
- [ ] Dokumentation finalisieren
- [ ] Admin-Schulung
- [ ] User-Schulung
- [ ] Support-Vertrag
- [ ] Projekt-Review

### 5. Support
- [ ] Regelmäßige Updates
- [ ] Monitoring
- [ ] Incident-Management
- [ ] Feature-Requests

## 📚 Weiterführende Dokumentation

- [Turnkey Service Beschreibung](../products/turnkey/README.md)
- [Deployment Best Practices](../docs/technical/operations/deployment-best-practices.md)
- [Customer Onboarding Guide](../docs/business/onboarding.md)

## Kontakt

Bei Fragen zu Kundenprojekten:
- **Projektleitung**: projects@fluxibri.org
- **Technischer Support**: support@fluxibri.org
