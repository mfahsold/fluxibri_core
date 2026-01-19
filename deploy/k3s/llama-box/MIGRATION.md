# Migration von EXO zu llama.cpp (llama-box)

## Zusammenfassung

Dieses Dokument beschreibt die strategische Migration des Fluxibri-Projekts von **EXO** (exolabs/exo) zu **llama.cpp** fuer die verteilte LLM-Inferenz. Die Migration wurde im Januar 2026 durchgefuehrt.

---

## 1. Warum die Migration notwendig war

### 1.1 EXO v0.3.0: MLX-only Einschraenkung

**Kritische Entdeckung:** EXO v0.3.0 ist ausschliesslich auf **MLX** (Apple Metal) ausgerichtet und unterstuetzt **nur Apple Silicon** Hardware.

| EXO Version | Backend | Hardware-Unterstuetzung |
|-------------|---------|-------------------------|
| < v0.3.0 | tinygrad | AMD, NVIDIA, CPU (theoretisch) |
| **v0.3.0+** | **MLX-only** | **Nur Apple Silicon (M1/M2/M3)** |

Das urspruengliche Ziel des Fluxibri-Projekts war **tinygrad-basierte distributed inference** ueber heterogene Hardware. Mit dem Wechsel zu MLX-only ist EXO fuer unseren Anwendungsfall **nicht mehr nutzbar**.

### 1.2 Fluxibri Cluster-Hardware

Unser Cluster besteht aus heterogener Hardware, die Apple Silicon **nicht** einschliesst:

| Node | Architektur | GPU/Beschleuniger | EXO-kompatibel? |
|------|-------------|-------------------|-----------------|
| codeai-worker-amd64 | x86_64 | AMD RX 7900 XTX (RDNA3) | Nein (kein MLX) |
| codeaijetson-desktop | ARM64 | NVIDIA Jetson Orin | Nein (kein MLX) |
| pi-worker-1 | ARM64 | Raspberry Pi 5 (CPU) | Nein (kein MLX) |
| raspillm8850 | ARM64 | Raspberry Pi 5 (CPU) | Nein (kein MLX) |
| codeai-thinkpad-t14s-gen-6 | ARM64 | Snapdragon X Elite | Nein (kein MLX) |
| codeai-fluxibriserver | x86_64 | CPU-only | Nein (kein MLX) |
| codeai-esprimo-q958 | x86_64 | CPU-only | Nein (kein MLX) |
| codeai | x86_64 | CPU-only | Nein (kein MLX) |

**Fazit:** 0 von 8 Nodes sind MLX-kompatibel. EXO ist fuer unseren Cluster unbrauchbar.

### 1.3 EXO Stabilitaetsprobleme (dokumentiert vor der Migration)

Selbst vor dem MLX-Wechsel hatte EXO erhebliche Probleme:

1. **Dependency Drift:** Abhaengigkeiten aendern sich haeufig (siehe CHANGELOG.md Updates 2-4)
2. **anyio Import-Bug:** Inkompatibilitaet mit anyio 4.11.0
3. **PID 1 Handling:** Python/Rust async Prozesse benoetigen tini als Init-Prozess
4. **Containerd Modul-Bug:** `python -m` funktioniert nicht korrekt in K8s
5. **AMD RDNA3 Performance:** "USABLE BUT EXTREMELY SLOW" - OpenCL Backend unoptimiert
6. **Fehlende AM Backend Module:** `tinygrad.runtime.autogen.am` nicht vorhanden

### 1.4 Upstream-Empfehlung

Das EXO-Projekt selbst empfiehlt MLX/Apple Silicon:

> "For the best experience, we recommend using Apple Silicon Macs."
> -- EXO Documentation

---

## 2. Architektur-Entscheidungen

### 2.1 llama.cpp Server + Worker RPC-Architektur

Die neue Architektur basiert auf llama.cpp mit verteilter Inferenz ueber RPC:

```
+------------------------------------------------------------------+
|                        llama-box-system                           |
+------------------------------------------------------------------+
|                                                                   |
|  +------------------------+      +----------------------------+   |
|  |  llama-box-server      |      |  llama-box-worker          |   |
|  |  (Deployment)          |      |  (DaemonSet)               |   |
|  +------------------------+      +----------------------------+   |
|  | - API Endpoint (8080)  |      | - RPC Server (50051)       |   |
|  | - Model Management     |<---->| - Tensor Computation       |   |
|  | - Request Routing      | RPC  | - GPU/CPU Execution        |   |
|  | - OpenAI-kompatible API|      | - ROCm/CUDA/CPU Support    |   |
|  +------------------------+      +----------------------------+   |
|           |                               ^                       |
|           v                               |                       |
|    +-------------+              +---------+---------+             |
|    |  Ingress    |              | Node 1  | Node 2  | ...         |
|    | (Traefik)   |              | (AMD)   | (ARM64) |             |
|    +-------------+              +---------+---------+             |
|                                                                   |
+------------------------------------------------------------------+
```

### 2.2 Komponenten

#### Server (Deployment)
- **Replicas:** 1 (kann skaliert werden)
- **Image:** `ghcr.io/ggml-org/llama.cpp:server`
- **Port:** 8080 (HTTP API)
- **Funktion:** Zentraler Coordinator, empfaengt API-Anfragen, verteilt Arbeit an Worker
- **Node Selector:** `kubernetes.io/arch: amd64` (wegen ARM64-Bug, siehe Abschnitt 3)

#### Worker (DaemonSet)
- **Replicas:** Einer pro Node (DaemonSet)
- **Image:** `ghcr.io/ggml-org/llama.cpp:server` (Base) oder `server-rocm` (AMD)
- **Ports:** 50051 (HTTP), 50052 (RPC)
- **Funktion:** Fuehrt Tensor-Operationen aus, meldet sich beim Server
- **Host Network:** Aktiviert fuer direkte RPC-Kommunikation

#### GPU-Patches (Kustomize)
- `patches/amd-rocm-worker.yaml`: ROCm-Optimierung fuer AMD GPUs
- `patches/common-tolerations.yaml`: Tolerations fuer GPU/Control-Plane Nodes

### 2.3 Warum llama.cpp?

| Kriterium | EXO (alt) | llama.cpp (neu) |
|-----------|-----------|-----------------|
| **AMD ROCm Support** | Nur OpenCL (langsam) | Native HIP/ROCm |
| **NVIDIA CUDA** | Via tinygrad | Native CUDA |
| **ARM64 Support** | Ungetestet | Offiziell (mit Bug, siehe unten) |
| **x86_64 CPU** | Via tinygrad CLANG | Native AVX2/AVX-512 |
| **Distributed Inference** | P2P (instabil) | RPC (stabil) |
| **Aktive Entwicklung** | Fokus auf MLX | Sehr aktiv, alle Plattformen |
| **Produktionsreife** | Experimentell | Weit verbreitet |
| **API Kompatibilitaet** | OpenAI-kompatibel | OpenAI-kompatibel |

---

## 3. Bekannte Einschraenkungen

### 3.1 ARM64-Bug in llama.cpp (Issue #13891)

**Problem:** Die offiziellen ARM64 Docker-Images von llama.cpp haben einen bekannten Bug, der zu Abstuerzen oder fehlerhaftem Verhalten fuehrt.

**Upstream Issue:** https://github.com/ggerganov/llama.cpp/issues/13891

**Auswirkung:** Server und Worker koennen derzeit nur auf `amd64` Nodes laufen.

**Workaround im Code:**
```yaml
# In server.yaml und worker.yaml
nodeSelector:
  kubernetes.io/arch: amd64
```

**Status:** Warten auf Upstream-Fix

### 3.2 Betroffene Hardware

Durch den ARM64-Bug koennen folgende Nodes **nicht** als llama-box Worker dienen:

| Node | Architektur | Status |
|------|-------------|--------|
| codeaijetson-desktop | ARM64 | Blockiert |
| pi-worker-1 | ARM64 | Blockiert |
| raspillm8850 | ARM64 | Blockiert |
| codeai-thinkpad-t14s-gen-6 | ARM64 | Blockiert |

### 3.3 Netzwerk-Einschraenkungen (aus EXO-Migration gelernt)

Aus der EXO-Deployment-Erfahrung sind folgende Netzwerk-Probleme bekannt:

1. **Flannel VXLAN TX Checksum Bug:** Betrifft bestimmte Kernel/NIC-Kombinationen
   - Fix: `ethtool -K flannel.1 tx-checksum-ip-generic off`
   - Alternative: `flannel-backend: host-gw` in K3s Config

2. **K3s registries.yaml HTTPS Bug:** K3s generiert `server = "https://..."` auch bei HTTP-Konfiguration
   - Fix: NodePort Workaround oder manuelle hosts.toml

---

## 4. Naechste Schritte

### 4.1 Kurzfristig (diese Woche)

- [ ] Model-Downloads auf Server-Node einrichten
  ```bash
  # Auf dem llama-box-server Node
  sudo mkdir -p /var/lib/llama-box-models/llama-box
  # Models werden bei Start automatisch heruntergeladen oder manuell via HuggingFace CLI
  ```

- [ ] Deployment testen
  ```bash
  kubectl apply -k deploy/k3s/llama-box/
  kubectl -n llama-box-system get pods -o wide
  ```

- [ ] API-Endpoints verifizieren
  ```bash
  curl http://<server-ip>:8080/health
  curl http://<server-ip>:8080/v1/models
  ```

### 4.2 Mittelfristig (naechste 2 Wochen)

- [ ] **Eigene ARM64-Builds erstellen**
  - llama.cpp aus Source bauen mit ARM64-Fixes
  - Multi-arch Image erstellen und in lokale Registry pushen
  - nodeSelector entfernen sobald ARM64 funktioniert

- [ ] **RPC Worker auf AMD GPU Node aktivieren**
  ```bash
  # Verify ROCm installation on codeai-worker-amd64
  rocm-smi
  # Deploy with ROCm patch
  kubectl apply -k deploy/k3s/llama-box/
  ```

- [ ] **Model-Auswahl finalisieren**
  - Empfohlene Modelle fuer verteilte Inferenz:
    - `TheBloke/Llama-2-7B-GGUF` (7B Parameter, gut fuer Tests)
    - `TheBloke/Llama-2-13B-GGUF` (13B Parameter, bessere Qualitaet)
    - `TheBloke/Mixtral-8x7B-GGUF` (46B Parameter, MoE fuer Cluster)

### 4.3 Langfristig (naechster Monat)

- [ ] Upstream ARM64-Fix abwarten und integrieren
- [ ] Jetson Orin CUDA Worker aktivieren (nach ARM64-Fix)
- [ ] Performance-Benchmarks: EXO vs llama.cpp
- [ ] Auto-Scaling basierend auf Last implementieren

---

## 5. Feature-Vergleich: EXO vs llama.cpp

### 5.1 Inference Capabilities

| Feature | EXO | llama.cpp |
|---------|-----|-----------|
| Text Generation | Ja | Ja |
| Streaming | Ja | Ja |
| Batching | Nein | Ja |
| KV-Cache | Ja | Ja (optimiert) |
| Speculative Decoding | Nein | Ja |
| Grammar Constraints | Nein | Ja |
| Vision Models | Nur LLaVA | LLaVA, BakLLaVA, etc. |

### 5.2 Hardware Support

| Hardware | EXO v0.3.0+ | llama.cpp |
|----------|-------------|-----------|
| Apple Silicon (MLX) | Native | Ja (Metal) |
| AMD ROCm (RDNA3) | Nein | Native HIP |
| NVIDIA CUDA | Nein | Native |
| Jetson (ARM64 CUDA) | Nein | Ja |
| x86_64 CPU | Nein | AVX2/AVX-512 |
| ARM64 CPU | Nein | NEON (mit Bug) |

### 5.3 Distributed Inference

| Aspekt | EXO | llama.cpp |
|--------|-----|-----------|
| Architektur | P2P (libp2p) | Client-Server (RPC) |
| Discovery | Automatisch (UDP) | Manuell (--rpc Flag) |
| Tensor Sharding | Automatisch | Layer-basiert |
| Heterogene Hardware | Theoretisch | Ja |
| Stabilitaet | Instabil | Stabil |

### 5.4 API Kompatibilitaet

| API | EXO | llama.cpp |
|-----|-----|-----------|
| OpenAI Chat Completions | Ja | Ja |
| OpenAI Completions | Ja | Ja |
| OpenAI Embeddings | Nein | Ja |
| OpenAI Models List | Ja | Ja |
| Health Endpoint | Custom | /health |
| Metrics (Prometheus) | Nein | Ja |

### 5.5 Betriebsaspekte

| Aspekt | EXO | llama.cpp |
|--------|-----|-----------|
| Docker Images | Selbst gebaut | Offiziell verfuegbar |
| Dependency Management | Komplex (Rust, Python, tinygrad) | Einfach (single binary) |
| Logs | loguru (async) | Direkt (stdout) |
| Health Probes | Custom | Standard HTTP |
| Resource Limits | Problematisch (FD limits) | Standard |
| PID 1 Handling | Benoetigt tini | Standard |

---

## 6. Dateien und Ressourcen

### 6.1 Neue llama-box Dateien

| Datei | Beschreibung |
|-------|--------------|
| `namespace.yaml` | Namespace `llama-box-system` |
| `server.yaml` | Server Deployment (API Coordinator) |
| `worker.yaml` | Worker DaemonSet (RPC Tensor Workers) |
| `services.yaml` | ClusterIP und NodePort Services |
| `ingress.yaml` | Traefik Ingress fuer externe Zugriffe |
| `kustomization.yaml` | Kustomize Konfiguration |
| `patches/amd-rocm-worker.yaml` | AMD ROCm GPU Optimierung |
| `patches/common-tolerations.yaml` | Gemeinsame Tolerations |

### 6.2 Archivierte EXO Dateien

Die alten EXO-Deployments bleiben unter `deploy/k3s/exo/` erhalten fuer Referenzzwecke:

- `exo.yaml` - EXO DaemonSet
- `Dockerfile` - Angepasstes EXO Image
- `CHANGELOG.md` - Ausfuehrliche Deployment-Historie
- `README.md` - EXO-spezifische Dokumentation

### 6.3 Relevante Dokumentation

- [llama.cpp GitHub](https://github.com/ggerganov/llama.cpp)
- [llama.cpp Server Dokumentation](https://github.com/ggerganov/llama.cpp/tree/master/examples/server)
- [llama.cpp RPC Dokumentation](https://github.com/ggerganov/llama.cpp/tree/master/examples/rpc)
- [ARM64 Bug Issue #13891](https://github.com/ggerganov/llama.cpp/issues/13891)

---

## 7. Fazit

Die Migration von EXO zu llama.cpp war **notwendig und unvermeidlich** aufgrund des MLX-only Wechsels in EXO v0.3.0. llama.cpp bietet:

1. **Native Unterstuetzung** fuer unsere heterogene Hardware (AMD ROCm, NVIDIA CUDA, x86 CPU)
2. **Stabile RPC-Architektur** fuer verteilte Inferenz
3. **Aktive Entwicklung** mit regelmaessigen Updates
4. **Produktionsreife** mit weit verbreiteter Nutzung
5. **Einfacheres Deployment** durch offizielle Docker-Images

Der einzige verbleibende Blocker ist der **ARM64-Bug (Issue #13891)**, der unsere ARM64-Nodes (Jetson, Raspberry Pi, Snapdragon) temporaer blockiert. Sobald dieser Upstream behoben ist, koennen wir den vollen Cluster nutzen.

---

*Dokumentation erstellt: 2026-01-19*
*Letzte Aktualisierung: 2026-01-19*
*Autor: Fluxibri Infrastructure Team*
