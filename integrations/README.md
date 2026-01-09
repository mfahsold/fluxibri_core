---
title: "Fluxibri Integrationen"
updated: 2026-01-09
---

# Fluxibri Integrationen

Dieses Verzeichnis enthält alle Integrations-Dokumentationen, Konfigurationen und Deployment-Guides für:

- **KI-Anwendungen** (Open WebUI, n8n, ComfyUI, SearXNG, MCP Gateway)
- **KI-Backends** (KubeAI, vLLM, Ollama, Petals)
- **Hardware** (NVIDIA GPUs, Axera NPUs, Solaranlagen, Batterien)

## 📦 Struktur

### [applications/](./applications/) - KI-Anwendungen

End-User-Anwendungen, die auf Fluxibri laufen:

| Anwendung | Beschreibung | Status |
|-----------|--------------|--------|
| [Open WebUI](./applications/open-webui/) | GPT-ähnliches Chat-Interface | ✅ Production |
| [n8n](./applications/n8n/) | No-Code Automatisierungsplattform | ✅ Production |
| [ComfyUI](./applications/comfyui/) | Node-basierter Bild-/Video-Editor | ✅ Production |
| [SearXNG](./applications/searxng/) | Privacy-first Metasuchmaschine | ✅ Production |
| [MCP Gateway](./applications/mcp-gateway/) | Model Context Protocol Gateway | 🚧 Beta |

### [backends/](./backends/) - KI-Backends

Inference-Engines und Model-Server:

| Backend | Beschreibung | Status |
|---------|--------------|--------|
| [KubeAI](./backends/kubeai/) | Kubernetes-native Model Operator | ✅ Production |
| [vLLM](./backends/vllm/) | High-Performance LLM Inference | ✅ Production |
| [Ollama](./backends/ollama/) | Einfacher lokaler LLM Server | ✅ Production |
| [Petals](./backends/petals/) | Distributed LLM Inference | 🧪 Experimental |

### [hardware/](./hardware/) - Hardware-Integrationen

Hardware-spezifische Treiber und Optimierungen:

| Hardware | Beschreibung | Status |
|----------|--------------|--------|
| [NVIDIA](./hardware/nvidia/) | NVIDIA GPU Support (CUDA, cuDNN) | ✅ Production |
| [Axera](./hardware/axera/) | Axera NPU Support | 🚧 Beta |
| [Solar](./hardware/solar/) | Solaranlagen-Integration | ✅ Production |
| [Battery](./hardware/battery/) | Batterie-Management-Systeme | ✅ Production |

## 🚀 Quick Start

### Anwendung integrieren

\`\`\`bash
# 1. Wähle Integration
cd integrations/applications/open-webui

# 2. Lies README
cat README.md

# 3. Deploy via Helm/Compose
./deploy.sh
\`\`\`

### Backend hinzufügen

\`\`\`bash
# Beispiel: vLLM als Backend
cd integrations/backends/vllm
kubectl apply -f manifests/
\`\`\`

### Hardware-Support aktivieren

\`\`\`bash
# Beispiel: NVIDIA GPU Support
cd integrations/hardware/nvidia
./install-drivers.sh
kubectl apply -f gpu-operator.yaml
\`\`\`

## 📚 Integration-Guides

Jede Integration enthält:

- **README.md** - Übersicht und Quick Start
- **DEPLOYMENT.md** - Detaillierte Deployment-Anleitung
- **CONFIGURATION.md** - Konfigurations-Optionen
- **TROUBLESHOOTING.md** - Häufige Probleme
- **manifests/** - Kubernetes Manifests
- **compose/** - Docker Compose Files
- **configs/** - Konfigurations-Templates

## 🔧 Neue Integration hinzufügen

\`\`\`bash
# Template kopieren
cp -r integrations/_template integrations/applications/[neue-app]

# Anpassen
cd integrations/applications/[neue-app]
vim README.md
vim DEPLOYMENT.md
\`\`\`

## 🎯 Empfohlene Integrationen

### Für Coworking Spaces
- ✅ Open WebUI (Chat)
- ✅ n8n (Automatisierung)
- ✅ SearXNG (Websuche)

### Für FabLabs
- ✅ ComfyUI (Bildgenerierung)
- ✅ Open WebUI (Design-Assistent)
- ✅ n8n (Produktions-Workflows)

### Für Bildungseinrichtungen
- ✅ Open WebUI (Lern-Assistent)
- ✅ n8n (Aufgaben-Automatisierung)
- ✅ SearXNG (Recherche-Tool)

### Für NGOs
- ✅ Open WebUI (Dokumenten-Analyse)
- ✅ n8n (Prozess-Automatisierung)
- ✅ MCP Gateway (Tool-Integration)

## 🔌 API-Kompatibilität

Alle Backends implementieren die **OpenAI-kompatible API**:

\`\`\`bash
# Chat Completion
curl http://fluxibri.local/v1/chat/completions \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "llama-3.1-8b",
    "messages": [{"role": "user", "content": "Hallo!"}]
  }'

# Models List
curl http://fluxibri.local/v1/models

# Embeddings
curl http://fluxibri.local/v1/embeddings \\
  -d '{"model": "all-minilm-l6-v2", "input": "Text"}'
\`\`\`

## 🛠️ Development

### Neue Integration testen

\`\`\`bash
# 1. Development Environment
cd integrations/applications/[neue-app]
docker-compose -f compose.dev.yaml up

# 2. Tests ausführen
./test.sh

# 3. Production Deployment testen
kubectl apply -f manifests/ --dry-run=client
\`\`\`

### Best Practices

1. **Dokumentation**: Jede Integration MUSS vollständig dokumentiert sein
2. **Tests**: Integration-Tests für kritische Flows
3. **Monitoring**: Prometheus-Metriken exportieren
4. **Logging**: Strukturierte Logs (JSON)
5. **Security**: Secrets via Kubernetes Secrets, nicht hardcoded

## 📊 Status-Legende

- ✅ **Production** - Produktionsreif, getestet
- 🚧 **Beta** - Funktional, aber noch in Testing
- 🧪 **Experimental** - Proof-of-Concept, nicht für Production
- ⏸️ **Paused** - Entwicklung pausiert
- ❌ **Deprecated** - Wird nicht mehr unterstützt

## 🤝 Beitragen

Neue Integration entwickelt? [Contributing Guide](../CONTRIBUTING.md) lesen!

## Support

- **Integrations-Forum**: https://community.fluxibri.org/integrations
- **GitHub Issues**: https://github.com/fluxibri/fluxibri_core/issues
- **Discord #integrations**: https://discord.gg/fluxibri
