# Fluxibri Self-Service Installation

**Für**: Erfahrene IT-Teams mit Kubernetes-Kenntnissen

## Überblick

Das Self-Service-Paket ermöglicht es Ihnen, eine vollständige Fluxibri KI-Infrastruktur eigenständig aufzusetzen. Sie erhalten:

- 📖 Detaillierte Installationsanleitungen
- 🔧 Getestete Automatisierungsskripte
- ⚙️ Vorkonfigurierte Templates
- ✅ Validierungstools für Self-Checks
- 💬 Zugang zur Community für Support

## Voraussetzungen

### Technische Skills
- [x] Linux-Administration (Ubuntu/Debian)
- [x] Kubernetes/K3s Grundkenntnisse
- [x] Docker & Container-Konzepte
- [x] Netzwerk-Grundlagen (DNS, Ingress, Load Balancing)
- [x] Git und Bash-Scripting

### Hardware (Minimum)
- **Control Plane**: 2 Nodes (4 CPU, 8GB RAM)
- **Service Nodes**: 2 Nodes (8 CPU, 16GB RAM)
- **AI Workload Nodes**: 2+ Nodes mit GPU (je nach Anforderung)
- **Netzwerk**: Gigabit LAN, stabile Konnektivität
- **Storage**: NFS oder Ceph für persistente Volumes

Siehe [Hardware-Empfehlungen](../../docs/technical/hardware/recommendations.md) für Details.

## Schnellstart

### 1. Repository klonen

\`\`\`bash
git clone https://github.com/fluxibri/fluxibri_core.git
cd fluxibri_core/products/self-service
\`\`\`

### 2. Installationsguide folgen

Beginnen Sie mit dem [Installationsguide](./installation-guide/README.md):

1. **[Planung](./installation-guide/01-planning.md)** - Hardware dimensionieren, Netzwerk planen
2. **[Vorbereitung](./installation-guide/02-preparation.md)** - Nodes aufsetzen, Basis-Config
3. **[Kubernetes Setup](./installation-guide/03-kubernetes.md)** - K3s Cluster aufbauen
4. **[Fluxibri Installation](./installation-guide/04-fluxibri.md)** - Core Services deployen
5. **[KI-Anwendungen](./installation-guide/05-applications.md)** - Open WebUI, n8n, ComfyUI
6. **[Validierung](./installation-guide/06-validation.md)** - System testen und verifizieren

### 3. Automatisierungsskripte nutzen

Im Verzeichnis [scripts/](./scripts/) finden Sie Automatisierungsskripte für:

- `setup-cluster.sh` - Cluster-Setup automatisieren
- `deploy-fluxibri.sh` - Fluxibri Core deployen
- `install-applications.sh` - KI-Anwendungen installieren
- `validate-installation.sh` - Installation validieren

### 4. Konfiguration anpassen

Im Verzeichnis [configs/](./configs/) finden Sie Templates für:

- Kubernetes Manifests
- Environment-Variablen
- Ingress-Konfigurationen
- Monitoring-Dashboards

Passen Sie diese an Ihre Umgebung an.

### 5. Validierung durchführen

Nutzen Sie die [Validierungstools](./validation/) um zu prüfen:

- ✅ Cluster-Health
- ✅ Service-Erreichbarkeit
- ✅ Model-Verfügbarkeit
- ✅ Performance-Benchmarks

## Verzeichnisstruktur

\`\`\`
self-service/
├── installation-guide/     # Schritt-für-Schritt Anleitung
├── scripts/                # Automatisierungsskripte
├── configs/                # Konfigurations-Templates
├── validation/             # Validierungstools
└── README.md               # Diese Datei
\`\`\`

## Support

### Community Support

- **Forum**: https://community.fluxibri.org
- **Discord**: https://discord.gg/fluxibri
- **GitHub Issues**: https://github.com/fluxibri/fluxibri_core/issues

### Kostenpflichtiger Support

Wenn Sie während der Installation auf Probleme stoßen:
- **Assisted Setup**: Upgrade zu Remote-Support → [Kontakt](mailto:support@fluxibri.org)
- **Turnkey Service**: Vollständige Übernahme der Installation → [Kontakt](mailto:sales@fluxibri.org)

## Typische Installationszeit

- **Planung & Vorbereitung**: 1-2 Tage
- **Kubernetes Setup**: 1 Tag
- **Fluxibri Installation**: 1 Tag
- **Anwendungen & Tuning**: 1-2 Tage
- **Testing & Validierung**: 1 Tag

**Gesamt**: 5-7 Tage (bei vorhandener Hardware und Erfahrung)

## Nächste Schritte

1. Lesen Sie den [Installationsguide](./installation-guide/README.md)
2. Prüfen Sie die [Hardware-Voraussetzungen](../../docs/technical/hardware/recommendations.md)
3. Treten Sie der [Community](https://community.fluxibri.org) bei
4. Beginnen Sie mit der [Planung](./installation-guide/01-planning.md)

## Lizenz

Fluxibri Core ist Open Source unter [Apache 2.0 Lizenz](../../LICENSE).

Der Energy-aware Scheduler ist proprietär, aber für Self-Service Installationen kostenfrei nutzbar.
