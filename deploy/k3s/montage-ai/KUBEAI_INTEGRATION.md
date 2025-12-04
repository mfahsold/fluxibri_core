---
title: "KubeAI LLM Integration für Montage-AI"
summary: "Anleitung zur Nutzung der KubeAI Modelle im Fluxibri Cluster"
updated: 2025-12-04
---

# KubeAI LLM Integration für Montage-AI

## 🎯 Übersicht

Das Fluxibri Cluster stellt mehrere LLM-Modelle über eine **OpenAI-kompatible API** bereit. Montage-AI kann diese für den "Creative Director" und andere KI-Features nutzen.

## 📊 Verfügbare Modelle (Stand: Dezember 2025)

| Modell                | Zweck                     | Nodes           | Latenz | Empfehlung                |
| --------------------- | ------------------------- | --------------- | ------ | ------------------------- |
| **gemma3-4b**         | Text-Generierung, schnell | ThinkPad        | ~0.5s  | ⭐ **Creative Director**   |
| **moondream2**        | Vision + Text (1.8B)      | Multi-Node (3x) | ~0.8s  | 🖼️ Bild-Analyse            |
| **moondream2-jetson** | Vision (Edge)             | Jetson          | ~1.2s  | Edge-Inferenz             |
| **llava-7b**          | Vision + Text (7B)        | Fluxibriserver  | ~3-5s  | Detaillierte Bild-Analyse |
| **qwen2-5-32b**       | Große Inferenz            | On-Demand       | ~30s+  | Komplexe Aufgaben         |

## 🔌 API Endpoints

### Internes Cluster (aus Pods)

```yaml
# OpenAI-kompatibel
OPENAI_API_BASE: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"

# Ollama-kompatibel (Legacy)
OLLAMA_HOST: "http://ollama.kubeai-system.svc.cluster.local:11434"
```

### Externes Netzwerk

```bash
# Via Ingress
https://kubeai.fluxibri.de/openai/v1

# Via LAN (direkt)
http://kubeai.fluxibri.lan/openai/v1
```

## ⚙️ Konfiguration für Montage-AI

### Option 1: Minimale Änderung (nur ENV-Variable)

In `deployment.yaml` ändern:

```yaml
env:
  # NEU: KubeAI OpenAI-kompatibel
  - name: OPENAI_API_BASE
    value: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
  - name: OPENAI_MODEL
    value: "gemma3-4b"  # Schnell für Creative Director
  
  # LEGACY: Ollama (falls benötigt)
  - name: OLLAMA_HOST
    value: "http://ollama.kubeai-system.svc.cluster.local:11434"
```

### Option 2: ConfigMap (empfohlen für Flexibilität)

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: montage-ai-llm-config
  namespace: montage-ai
data:
  # Primäres Modell für Creative Director
  LLM_MODEL: "gemma3-4b"
  LLM_API_BASE: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
  
  # Fallback Modelle
  LLM_VISION_MODEL: "moondream2"
  LLM_LARGE_MODEL: "qwen2-5-32b"  # On-Demand für komplexe Aufgaben
  
  # Timeouts (wichtig!)
  LLM_TIMEOUT_SECONDS: "120"
  LLM_MAX_RETRIES: "3"
```

## 💻 Code-Integration (Python)

### OpenAI SDK (empfohlen)

```python
from openai import OpenAI

# Initialisierung
client = OpenAI(
    base_url=os.environ.get("OPENAI_API_BASE", 
                            "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"),
    api_key="not-needed",  # KubeAI braucht keinen API-Key
    timeout=120.0  # Wichtig für größere Modelle
)

# Creative Director Prompt
def get_creative_suggestion(video_description: str) -> str:
    response = client.chat.completions.create(
        model=os.environ.get("OPENAI_MODEL", "gemma3-4b"),
        messages=[
            {"role": "system", "content": "Du bist ein kreativer Video-Editor."},
            {"role": "user", "content": f"Schlage Schnitte vor für: {video_description}"}
        ],
        max_tokens=500,
        temperature=0.7
    )
    return response.choices[0].message.content
```

### Vision-Modell für Bild-Analyse

```python
import base64

def analyze_frame(image_path: str) -> str:
    """Analysiert einen Video-Frame mit moondream2."""
    with open(image_path, "rb") as f:
        image_data = base64.b64encode(f.read()).decode()
    
    response = client.chat.completions.create(
        model="moondream2",  # Vision-fähig!
        messages=[{
            "role": "user",
            "content": [
                {"type": "text", "text": "Beschreibe diese Szene kurz."},
                {"type": "image_url", "image_url": {"url": f"data:image/jpeg;base64,{image_data}"}}
            ]
        }],
        max_tokens=100
    )
    return response.choices[0].message.content
```

## 🧪 Testen der Integration

### Aus dem Cluster (kubectl exec)

```bash
# In einen Pod einloggen
kubectl exec -it -n montage-ai deploy/montage-ai-web -- bash

# Test-Request
curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"gemma3-4b","messages":[{"role":"user","content":"Hallo!"}],"max_tokens":20}' | jq
```

### Von außerhalb (LAN)

```bash
curl -s http://kubeai.fluxibri.lan/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"gemma3-4b","messages":[{"role":"user","content":"Hallo!"}],"max_tokens":20}' | jq
```

### Modelle auflisten

```bash
curl -s http://kubeai.fluxibri.lan/openai/v1/models | jq '.data[].id'
```

## 📈 Performance-Tipps

1. **Verwende `gemma3-4b`** für schnelle Text-Generierung (Creative Director)
2. **`max_tokens` begrenzen** - Reduziert Latenz erheblich
3. **Timeouts erhöhen** auf mind. 60s für Vision-Modelle
4. **moondream2 skaliert** automatisch auf bis zu 4 Replicas bei Last
5. **qwen2-5-32b** nur on-demand nutzen - startet bei erster Anfrage (~30s Warmup)

## 🔧 Troubleshooting

### "Connection refused"

```bash
# Prüfe ob KubeAI läuft
kubectl get pods -n kubeai-system | grep kubeai
```

### Timeout bei großen Modellen

```python
# Erhöhe Timeout
client = OpenAI(
    base_url="...",
    timeout=180.0  # 3 Minuten für qwen2-5-32b
)
```

### Modell nicht verfügbar

```bash
# Prüfe Modell-Status
kubectl get models -n kubeai-system

# Starte Modell manuell
kubectl scale model gemma3-4b -n kubeai-system --replicas=1
```

## 📋 Deployment Checklist

- [ ] `OPENAI_API_BASE` in deployment.yaml gesetzt
- [ ] `OPENAI_MODEL` konfiguriert (default: `gemma3-4b`)
- [ ] Timeouts auf mind. 60s erhöht
- [ ] NetworkPolicy erlaubt Zugriff auf `kubeai-system` Namespace
- [ ] Test-Request aus dem Pod erfolgreich

## 🔗 Weiterführende Dokumentation

- [KubeAI Quick Reference](../kubeai/README.md)
- [Montage-AI Deployment Guide](./DEPLOYMENT_AUTOMATION_GUIDE.md)
- [GPU Acceleration Requirements](../../docs/5_development/montage-ai/GPU_ACCELERATION_REQUIREMENTS.md)
