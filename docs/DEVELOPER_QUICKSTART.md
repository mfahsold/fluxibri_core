# Fluxibri Developer Quickstart

Kurzanleitung fuer neue Entwickler zum Einstieg in das Multi-Arch Build-System.

## Voraussetzungen

### Erforderlich

| Tool | Mindestversion | Pruefung |
|------|---------------|----------|
| Docker | 24.0+ | `docker --version` |
| Docker Buildx | 0.11+ | `docker buildx version` |
| curl | beliebig | `curl --version` |

### Optional (fuer Cluster-Deployment)

| Tool | Zweck | Pruefung |
|------|-------|----------|
| kubectl | Kubernetes-Zugriff | `kubectl version --client` |
| Cluster-Zugang | kubeconfig konfiguriert | `kubectl cluster-info` |

### Installation (falls fehlend)

```bash
# Docker (Ubuntu/Debian)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
```

---

## Schnellstart in 3 Schritten

### 1. Repository klonen und Umgebung einrichten

```bash
git clone <repo-url> fluxibri_core
cd fluxibri_core

# Automatische Einrichtung der Build-Umgebung
make dev-setup
```

Das `dev-setup` Target:
- Prueft Docker und buildx Verfuegbarkeit
- Erstellt einen Multi-Arch Builder (`insecure-multiarch`)
- Testet die Registry-Erreichbarkeit
- Prueft die Cluster-Konnektivitaet

### 2. Umgebung verifizieren

```bash
make dev-check
```

Erwartete Ausgabe bei korrekter Einrichtung:
```
Fluxibri Build-Umgebung Check
------------------------------
Docker:     OK (Docker version 27.x.x)
Buildx:     OK (v0.19.x)
Builder:    OK (insecure-multiarch: linux/amd64 linux/arm64)
Registry:   OK (192.168.1.12:30500)
kubectl:    OK (context: default)

Alles bereit fuer Multi-Arch Builds!
```

### 3. Ersten Build ausfuehren

```bash
# Einzelnen MCP-Server bauen
make build-mcp-filesystem

# Oder alle MCP-Server auf einmal
make build-mcp-all
```

---

## LLM Inference mit llama.cpp

Die LLM Inference basiert auf **llama.cpp** (migriert von EXO im Januar 2026).

### Architektur

- **llama-box-server** (Deployment) - OpenAI-kompatible API
- **llama-box-worker** (DaemonSet) - RPC Worker auf GPU-Nodes

### Deployment

```bash
# LLM Stack deployen
make deploy-llama-box

# Oder direkt mit kubectl
kubectl apply -k deploy/k3s/llama-box/
```

### API testen

```bash
# Health-Check
curl http://llama-box-server.llama-box-system.svc.cluster.local:8080/health

# Chat Completion
curl -X POST http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello!"}]}'
```

### llama.cpp Images bauen

```bash
# Multi-arch Images bauen (AMD64 + ARM64)
cd images/llama-cpp
./build.sh

# Verfuegbare Dockerfiles:
# - Dockerfile       (CPU)
# - Dockerfile.rocm  (AMD ROCm)
# - Dockerfile.cuda  (NVIDIA CUDA)
```

Siehe `deploy/k3s/llama-box/MIGRATION.md` fuer vollstaendige Details.

---

## Build-Konfiguration

### Umgebungsvariablen

Diese Variablen koennen ueberschrieben werden:

| Variable | Standard | Beschreibung |
|----------|----------|--------------|
| `DEV_REGISTRY_ENDPOINT` | `192.168.1.12:30500` | Registry NodePort-Adresse |
| `DEV_BUILDER` | `insecure-multiarch` | Name des buildx Builders |
| `MCP_REGISTRY` | `registry.registry.svc.cluster.local:5000` | Registry fuer MCP-Images |
| `MCP_NAMESPACE` | `fluxibri` | Image-Namespace in Registry |
| `MCP_VERSION` | `latest` | Image-Tag |

### Beispiel: Andere Registry verwenden

```bash
# Lokale Registry auf anderem Port
DEV_REGISTRY_ENDPOINT=localhost:5000 make dev-check

# Build mit anderem Tag
MCP_VERSION=v1.2.3 make build-mcp-all
```

---

## Haeufige Probleme und Loesungen

### Problem: "Builder nicht gefunden"

**Symptom:**
```
Builder:    FEHLT - fuehre 'make dev-setup' aus
```

**Loesung:**
```bash
# Builder neu erstellen
make dev-setup

# Oder manuell:
docker buildx create --name insecure-multiarch \
  --driver docker-container \
  --driver-opt network=host \
  --config buildkitd.concrete.toml \
  --use
docker buildx inspect insecure-multiarch --bootstrap
```

---

### Problem: "Registry nicht erreichbar"

**Symptom:**
```
Registry:   NICHT ERREICHBAR
```

**Moegliche Ursachen und Loesungen:**

1. **Cluster nicht gestartet:**
   ```bash
   # K3s Status pruefen
   sudo systemctl status k3s

   # Registry-Pod pruefen
   kubectl get pods -n registry
   ```

2. **Firewall blockiert NodePort:**
   ```bash
   # Port 30500 freigeben
   sudo ufw allow 30500/tcp
   ```

3. **Falsche IP-Adresse:**
   ```bash
   # Aktuelle Cluster-IPs ermitteln
   kubectl get nodes -o wide

   # Registry-Endpoint anpassen
   DEV_REGISTRY_ENDPOINT=<NEUE_IP>:30500 make dev-check
   ```

4. **Port-Forwarding als Workaround:**
   ```bash
   # In separatem Terminal:
   kubectl port-forward -n registry svc/registry 5000:5000

   # Dann mit localhost testen:
   DEV_REGISTRY_ENDPOINT=localhost:5000 make dev-check
   ```

---

### Problem: "Push schlaegt fehl (TLS/HTTP)"

**Symptom:**
```
error pushing to registry: server gave HTTP response to HTTPS client
```

**Loesung:**

Die `buildkitd.concrete.toml` muss alle Registry-Endpunkte als HTTP markieren:

```bash
# Pruefen ob Konfiguration existiert
cat buildkitd.concrete.toml

# Falls nicht vorhanden, aus Template erstellen:
cp buildkitd.toml buildkitd.concrete.toml
# Dann IPs aus deploy/k3s/CLUSTER_STATE.md eintragen
```

---

### Problem: "Plattform nicht unterstuetzt"

**Symptom:**
```
ERROR: Multi-platform build is not supported
```

**Loesung:**

QEMU fuer Cross-Platform-Builds einrichten:
```bash
# QEMU binfmt Handler installieren
docker run --privileged --rm tonistiigi/binfmt --install all

# Builder neu erstellen mit Bootstrap
docker buildx rm insecure-multiarch || true
make dev-setup
```

---

### Problem: "Build haengt bei Registry-Push"

**Symptom:** Build bleibt bei "pushing layers" haengen

**Loesungen:**

1. **Netzwerk-Timeout erhoehen:**
   ```bash
   # In buildkitd.concrete.toml hinzufuegen:
   [registry."192.168.1.12:30500"]
     http = true
     insecure = true
   ```

2. **Builder-Cache leeren:**
   ```bash
   docker buildx prune -f
   ```

3. **Builder neu erstellen:**
   ```bash
   docker buildx rm insecure-multiarch
   make dev-setup
   ```

---

## Diagnose-Befehle

```bash
# Schnelle Statusuebersicht
make dev-check

# Detaillierte Registry-Diagnose
make dev-registry-check

# Builder-Details anzeigen
make dev-builder-check

# Vollstaendiger Konnektivitaetstest
make dev-connectivity-test

# Cluster-weiter Health-Check
./scripts/ops/cluster-doctor.sh
```

---

## Architektur-Uebersicht

```
┌─────────────────────────────────────────────────────────────────┐
│  Entwickler-Maschine                                            │
│  ┌───────────────┐    ┌──────────────────────────────────────┐ │
│  │ make dev-setup│───>│ Docker Buildx (insecure-multiarch)   │ │
│  └───────────────┘    │   - linux/amd64                      │ │
│                       │   - linux/arm64                      │ │
│                       └──────────────┬───────────────────────┘ │
└──────────────────────────────────────┼─────────────────────────┘
                                       │ Push via NodePort :30500
                                       v
┌─────────────────────────────────────────────────────────────────┐
│  K3s Cluster                                                    │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │ Registry (namespace: registry)                            │  │
│  │   ClusterIP: 10.43.x.x:5000                              │  │
│  │   NodePort:  <NODE_IP>:30500                             │  │
│  └──────────────────────────────────────────────────────────┘  │
│                              │                                  │
│                              v                                  │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐            │
│  │ AMD64 Node  │  │ ARM64 Node  │  │ ARM64 Node  │            │
│  │ (x86_64)    │  │ (aarch64)   │  │ (aarch64)   │            │
│  └─────────────┘  └─────────────┘  └─────────────┘            │
└─────────────────────────────────────────────────────────────────┘
```

---

## Weitere Ressourcen

- [Build and Distribution Architecture](4_explanation/architecture/Build_And_Distribution_Architecture.md)
- [Cluster Operations Runbook](2_how-to/Cluster_Operations_Runbook.md)
- [Tekton CI/CD](../deploy/ci/tekton/README.md)

---

## Schnellreferenz

| Befehl | Beschreibung |
|--------|--------------|
| `make dev-setup` | Vollstaendige Einrichtung |
| `make dev-check` | Status pruefen |
| `make build-mcp-all` | Alle MCP-Server bauen |
| `make build-mcp-filesystem` | Einzelnen Server bauen |
| `make mcp-smoke` | MCP Smoke-Tests |
| `make dev-registry-check` | Registry diagnostizieren |
| `make dev-builder-check` | Builder-Details |
