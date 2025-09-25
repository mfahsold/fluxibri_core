---
title: "Quickstart Installation Guide"
summary: Automated setup instructions for Fluxibri Quickstart, including dependency installation.
updated: 2025-09-25
---

# Quickstart Installation Guide

## Übersicht

Das erweiterte Quickstart-System von Fluxibri ermöglicht eine vollständig automatisierte Installation auf einem frischen Ubuntu-System. Ab sofort werden fehlende Abhängigkeiten standardmäßig automatisch erkannt und installiert. Der Schalter `--with-install` bleibt kompatibel, ist aber optional; verwenden Sie `--no-install`, um nur Prüfungen auszuführen.

## Automatische Installation

### Grundlegende Verwendung

```bash
# Vollständige automatisierte Installation
./scripts/quickstart.sh

# Nur Vorbereitungsphase mit automatischer Installation
./scripts/quickstart.sh --prepare-only

# Umgebungsvariablen für automatisierte Installation
QUICKSTART_WITH_INSTALL=1 ./scripts/quickstart.sh
```

Quickstart ruft dabei `scripts/bootstrap/install_system_prereqs.sh` auf, um cmake, Compiler-Toolchains, ccache, Redis, libcurl-Header, ffmpeg sowie Git/Git LFS nachzuinstallieren. Zusätzlich richtet die Build-Phase standardmäßig Whisper Mini ein (`scripts/bootstrap/setup_whisper_mini.sh`), sodass STT und Voice-Tests sofort einsatzbereit sind. Mit `--dry-run` sehen Sie die vorgesehenen Paketmanager-Kommandos, ohne Änderungen vorzunehmen:

```bash
./scripts/bootstrap/install_system_prereqs.sh --dry-run
```

Sobald die Systempakete bereitstehen, lädt Quickstart automatisch die in `.env` konfigurierten Hugging-Face-Modelle (`SMALL_MODEL_REPO`, `MICRO_MODEL_REPO`, `BIG_MODEL_REPO` usw.) herunter. Fehlen Konfigurationswerte wie `HF_TOKEN` oder die Zielpfade (`SMALL_MODEL_PATH`), erscheint ein Hinweis mit den noch offenen Variablen. Sie können den Download jederzeit separat anstoßen:

```bash
go run ./cmd/download_models_env --download
```

### Verfügbare Optionen

## Dünne Bootstrap-Schicht (empfohlen für reproduzierbare Environments)

```bash
# Read-only Checks
./scripts/doctor.sh

# Delegation in Dev-Container oder Makefile-Tasks
./scripts/quickstart.sh --delegate
```

Die `--delegate`-Option startet bevorzugt einen Dev‑Container (falls `devcontainer` verfügbar ist) oder ruft standardisierte Makefile‑Targets auf (`tui-quick` bzw. `build test`). Damit bleibt das Quickstart‑Skript schlank und die eigentliche Orchestrierung in reproduzierbaren Tasks.

#### Automatische Installation
Die automatische Installation läuft jetzt standardmäßig. Der historische Schalter `--with-install` kann weiterhin verwendet werden, ändert aber nichts am Verhalten. Nutzen Sie `--no-install`, wenn nur Prüfungen ohne Paketinstallation gewünscht sind.

#### Sprachunterstützung
Whisper Mini (Binary + GGML-Modell) wird automatisch eingerichtet. Verwenden Sie `--skip-whisper` oder setzen Sie `QUICKSTART_SKIP_WHISPER=1`, wenn Sie eigene Sprachpipelines betreiben.

#### Umgebungsvariablen
- `QUICKSTART_WITH_INSTALL=1` - Aktiviert automatische Installation
- `QUICKSTART_SKIP_PREPARE=1` - Überspringt die Vorbereitungsphase
- `QUICKSTART_SKIP_BUILD=1` - Überspringt die Build-Phase
- `QUICKSTART_SKIP_TESTS=1` - Überspringt alle Tests

## Unterstützte Paketmanager

Das System erkennt automatisch den verwendeten Paketmanager und installiert die entsprechenden Pakete:

### APT (Ubuntu/Debian)
```bash
# Automatisch installierte Pakete:
sudo apt-get install -y libqrencode-dev libzbar-dev libopus-dev ffmpeg git-lfs libcurl4-openssl-dev ccache redis-stack-server
```

### DNF (Fedora/RHEL/CentOS)
```bash
# Automatisch installierte Pakete:
sudo dnf install -y qrencode-devel zbar-devel opus-devel ffmpeg git-lfs libcurl-devel ccache redis
```

### Homebrew (macOS)
```bash
# Automatisch installierte Pakete:
brew install qrencode zbar opus ffmpeg git-lfs curl ccache redis
```

## Installierte Abhängigkeiten

### Memvid/Video Processing
- **libqrencode-dev** - QR-Code Generierung für Memvid
- **libzbar-dev** - QR-Code Erkennung für Memvid
- **ffmpeg** - Video/Audio Processing für Memvid

### WebRTC/Audio
- **libopus-dev** - Opus Audio Codec für WebRTC
- **libcurl4-openssl-dev** - HTTP Client Library für Downloads

### Development Tools
- **git-lfs** - Git Large File Storage für Model-Dateien
- **cmake** - Build System für llama.cpp
- **build-essential** - Grundlegende Build-Tools
- **ccache** - Compiler-Cache für schnellere Wiederholungs-Builds
- **redis-stack-server** (oder **redis**) - Persistenter Redis-Dienst mit RediSearch-Modul für Vektorfunktionen

## Konfiguration

### Automatische .env Erstellung

Das Quickstart-System erstellt automatisch eine `.env` Datei aus `.env.example`:

```bash
# Wird automatisch ausgeführt:
cp .env.example .env
```

### Hugging Face Token

Für den Download von Modellen ist ein Hugging Face Token erforderlich:

```bash
# In .env setzen:
HF_TOKEN=hf_YourTokenHere
HUGGINGFACE_TOKEN=${HF_TOKEN}
```

### Model-Pfade

Die Standard-Modelle werden automatisch konfiguriert:

```bash
# In .env:
MODEL_CACHE="$HOME/fluxibri-models"
SMALL_MODEL_REPO=unsloth/gemma-3n-E2B-it-GGUF
MICRO_MODEL_REPO=unsloth/gemma-3n-E2B-it-GGUF
```

## Vollständiges Setup-Beispiel

### 1. Repository klonen
```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

### 2. Automatische Installation starten
```bash
# Vollständige Installation mit allen Abhängigkeiten
./scripts/quickstart.sh --launch
```

### 3. Manuelle Konfiguration (falls erforderlich)
```bash
# Hugging Face Token setzen (falls nicht bereits vorhanden)
echo "HF_TOKEN=hf_YourNewTokenHere" >> .env.local

# Model-Cache Verzeichnis anlegen
mkdir -p "$HOME/fluxibri-models"
```

## Fehlerbehebung

### Problem: sudo Passwort wird abgefragt
```bash
# Für vollständig automatisierte Installation ohne sudo:
# 1. Alle Pakete manuell installieren:
sudo apt-get update
sudo apt-get install -y libqrencode-dev libzbar-dev libopus-dev ffmpeg git-lfs libcurl4-openssl-dev

# 2. Dann Quickstart ohne automatische Installation ausführen:
./scripts/quickstart.sh --no-install
```

### Problem: Model-Downloads schlagen fehl
```bash
# Hugging Face Token überprüfen:
echo $HF_TOKEN

# Token in .env setzen:
echo "HF_TOKEN=hf_YourTokenHere" >> .env.local

# Model-Cache Berechtigungen prüfen:
mkdir -p "$HOME/fluxibri-models"
chmod 755 "$HOME/fluxibri-models"
```

### Problem: Redis Stack Server nicht verfügbar
```bash
# Redis Stack manuell installieren:
curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb $(lsb_release -cs) main" | sudo tee /etc/apt/sources.list.d/redis.list
sudo apt-get update
sudo apt-get install redis-stack-server

# Oder Docker verwenden:
docker run -d --name redis-stack -p 6379:6379 redis/redis-stack-server:latest
```

## Erweiterte Optionen

### Nur bestimmte Phasen ausführen
```bash
# Nur Vorbereitung (inkl. Installation):
./scripts/quickstart.sh --prepare-only

# Nur Build:
./scripts/quickstart.sh --build-only

# Nur Tests:
./scripts/quickstart.sh --tests=quick
```

### Parallele Ausführung
```bash
# Build und Preflight parallel ausführen:
./scripts/quickstart.sh --parallel-build

# Parallele Ausführung deaktivieren:
./scripts/quickstart.sh --no-parallel-build
```

### Debugging
```bash
# Detaillierte Logs:
./scripts/quickstart.sh -v

# Log-Datei anzeigen:
tail -f logs/quickstart_*.log
```

## Sicherheitshinweise

## Warp‑Core GPU‑Probes (optional)

Wenn Sie Warp‑Core GPU‑Pfade (HW‑Decode) validieren möchten, steht eine kleine CUDA‑Probe als opt‑in zur Verfügung. Standard‑Builds enthalten kein CGO/FFmpeg.

- Voraussetzungen: FFmpeg‑Dev‑Pakete (`libavformat`, `libavcodec`, `libavutil`) und eine CUDA‑fähige Umgebung.
- Build der Probe:
  - `CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe`
- Ausführung (z. B. erste 64 Frames prüfen):
  - `./memvid_hwprobe -n 64 path/to/shard.mp4`
- Erwartete Ausgabe: `CUDA HW decode: frames=64 size=WxH`

Weitere Hinweise: siehe `docs/technical/guides/Memvid_HW_Decode_PoC.md`.

### sudo Rechte
Die automatische Installation verwendet `sudo` für die Paketinstallation. Stellen Sie sicher, dass:

1. Der Benutzer sudo-Rechte hat
2. Das sudo-Passwort korrekt eingegeben wird
3. Die Paketquellen vertrauenswürdig sind

### Hugging Face Token
- Verwenden Sie einen read-only Token für Model-Downloads
- Speichern Sie den Token nicht in der Git-Historie
- Verwenden Sie `.env.local` für lokale Konfiguration

### Firewall
Stellen Sie sicher, dass die erforderlichen Ports offen sind:

```bash
# Für Redis (falls extern):
sudo ufw allow 6379

# Für WebUI (optional):
sudo ufw allow 8080

# Für API Server:
sudo ufw allow 8100
```

## Performance-Optimierung

### Build-Cache
```bash
# Build-Cache aktivieren:
export QUICKSTART_PREBUILD_ALL=1
./scripts/quickstart.sh
```

### Parallele Builds
```bash
# Mehr CPU-Kerne für Builds nutzen:
export MAKEFLAGS="-j$(nproc)"
./scripts/quickstart.sh
```

### Model-Cache
```bash
# Model-Cache auf schnellerem Speicher:
export MODEL_CACHE="/mnt/fast-ssd/fluxibri-models"
./scripts/quickstart.sh
```

## Nach der Installation

### Services starten
```bash
# Alle Services starten:
./fluxibri up

# Oder mit Docker Compose:
docker compose -f deploy/compose/docker-compose.yml up -d
```

### Erste Tests
```bash
# System-Check:
./fluxibri check --strict

# Einfachen Prompt testen:
./fluxibri prompt "Hello, Fluxibri!"

# WebUI starten:
./fluxibri api server
```

### Monitoring
```bash
# Logs verfolgen:
./fluxibri logs

# Metriken anzeigen:
curl http://localhost:8000/metrics

# Health-Check:
curl http://localhost:8100/health
```

## Support

Bei Problemen mit der automatischen Installation:

1. **Logs prüfen**: `tail -f logs/quickstart_*.log`
2. **Manuelle Installation**: Siehe [System Requirements](../../System_Requirements.md)
3. **Issue melden**: [GitHub Issues](https://github.com/mfahsold/fluxibri_core/issues)

## Architektur

Das erweiterte Quickstart-System besteht aus:

- **prepare.sh** - Erkennt und installiert fehlende Abhängigkeiten
- **build.sh** - Kompiliert llama.cpp und Go-Binärdateien
- **test_*.sh** - Führt Tests durch
- **launch.sh** - Startet die TUI

Jede Phase kann unabhängig ausgeführt und cached werden für schnellere Wiederholungen.
