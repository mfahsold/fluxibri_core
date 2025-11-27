---
title: "Cline Quick Start (Fluxibri KubeAI Gateway)"
summary: Configure VS Code Cline to talk to the Fluxibri KubeAI OpenAI-compatible endpoint with optional Petals fallbacks.
updated: 2025-11-11
---

# Cline + Fluxibri KubeAI: Quick Start Guide

> Fluxibri nutzt den **KubeAI OpenAI-kompatiblen Gateway** als
> Produktions-Backend und bindet die **Petals Swarm** nur für optionale
> 70B+ Modelle ein. Diese Anleitung spiegelt genau diesen Aufbau wider.

**Ziel**: Nutze das Fluxibri Energy-Aware Coding-Modell (Qwen2.5-Coder-7B) direkt in VS Code mit Cline

---

## 1. Voraussetzungen

✅ **Gateway erreichbar**:
```bash
source .env
curl -s "${KUBEAI_ENDPOINT:-https://kubeai.fluxibri.lan/openai/v1}/models" \
  | jq '.data[] | select(.id == "llmd-coding")'
# Expected: JSON mit "id": "llmd-coding"
```

✅ **API Key (optional)**:
```bash
echo "${KUBEAI_API_KEY:-<not required>}"
# Nur gesetzt, wenn das Gateway Auth erzwingt
```

✅ **VS Code + Cline installiert**:
- VS Code ≥ 1.95
- [Cline Extension](https://marketplace.visualstudio.com/items?itemName=cline.cline) ≥ 2.3.0

✅ **(Optional) Petals Gateway**:
```bash
source .env
echo "${PETALS_GATEWAY_URL:-petals disabled}"
# Setze PETALS_GATEWAY_URL/PETALS_MODEL_NAME für 70B-Modelle
```

---

## 2. Cline Konfiguration (Methode A: VS Code Settings)

### Schritt 1: VS Code Settings öffnen

1. **Öffne VS Code**
2. **Drücke**: `Ctrl+,` (oder `Cmd+,` auf Mac)
3. **Suche nach**: `Cline Custom Providers`
4. **Klicke**: "Edit in settings.json"

### Schritt 2: Konfiguration einfügen

Füge folgende Konfiguration in deine `settings.json` ein:

```json
{
  "cline.customProviders": [
    {
      "name": "Fluxibri KubeAI Gateway",
      "provider": "openai-compatible",
      "baseUrl": "${KUBEAI_ENDPOINT:-https://kubeai.fluxibri.lan/openai/v1}",
      "apiKey": "dummy",
      "models": [
        {
          "name": "llmd-coding",
          "description": "⚡ Energy-Aware Coding via KubeAI (command-r:35b) - 131K context",
          "contextWindow": 131072,
          "maxTokens": 4096
        }
      ],
      "defaultModel": "llmd-coding",
      "temperature": 0.3,
      "supportsStreaming": true,
      "customHeaders": {
        "X-Energy-Budget-Mode": "balanced"
      }
    }
  ],
  "cline.defaultModel": "llmd-coding"
}
```

**Alternativ**: Kopiere die fertige Konfiguration aus:
```bash
cat examples/cline-vscode-settings.json
```

### Schritt 3: Cline neu laden

1. **Reload Window**: `Ctrl+Shift+P` → "Developer: Reload Window"
2. **Öffne Cline Chat**: Klicke auf Cline Icon in der Sidebar
3. **Wähle Provider**: Dropdown oben → "Fluxibri KubeAI Gateway"
4. **Wähle Model**: Sollte automatisch "llmd-coding" sein

---

## 3. Schnelltest

### Test 1: Einfache Frage (Eco Mode)

**In Cline Chat**:
```
What is 2+2?
```

**Expected Behavior**:
- ✅ Antwort innerhalb 2-3 Sekunden
- ✅ Kurze, prägnante Antwort
- ✅ Logs zeigen: "Energy-aware backend selected: ollama-small"

**Logs checken**:
```bash
docker logs -f fluxibri-orchestrator-1 | grep ENERGY
```

---

### Test 2: Code-Generierung (Balanced Mode)

**In Cline Chat**:
```
Write a Python function to calculate fibonacci numbers with memoization
```

**Expected Behavior**:
- ✅ Vollständiger Code mit Kommentaren
- ✅ Backend: ollama-coding (qwen2.5-coder:7b-instruct)
- ✅ Response Zeit: 5-10 Sekunden
- ✅ Max Tokens: ~1024 (balanced mode)

**Logs**:
```bash
docker logs fluxibri-orchestrator-1 --tail 20 | grep -E "Backend selected|Max tokens"
```

---

### Test 3: Performance Mode (Hohe Solar-Leistung simulieren)

**VS Code Settings anpassen**:
```json
"customHeaders": {
  "X-Energy-Solar": "{\"generation_w\": 2500}",
  "X-Energy-Battery": "{\"percent\": 85}",
  "X-Energy-Budget-Mode": "performance"
}
```

**In Cline Chat**:
```
Design a REST API for a todo application with authentication, CRUD, and error handling
```

**Expected Behavior**:
- ✅ Sehr ausführliche Antwort
- ✅ Max Tokens: 4096 (full)
- ✅ Backend: llmd-vllm-gpu (falls GPU) oder ollama-coding
- ✅ Detaillierte Code-Beispiele

---

## 4. Energy-Aware Testing

### Szenario A: Emergency Eco (Niedrig Akku)

**Headers**:
```json
"customHeaders": {
  "X-Energy-Battery": "{\"percent\": 15, \"available_mwh\": 1.5}",
  "X-Energy-Price": "{\"eur_kwh\": 0.65}",
  "X-Energy-Solar": "{\"generation_w\": 0}"
}
```

**Prompt**: "Explain async/await in Python"

**Expected**:
- ⚡ Max Tokens: 256 (emergency)
- ⚡ Backend: ollama-micro
- ⚡ Kurze Antwort

---

### Szenario B: Solar Peak (Hohe Solarleistung)

**Headers**:
```json
"customHeaders": {
  "X-Energy-Solar": "{\"generation_w\": 2500}",
  "X-Energy-Battery": "{\"percent\": 85, \"available_mwh\": 8.5}",
  "X-Energy-Price": "{\"eur_kwh\": 0.18}"
}
```

**Prompt**: "Write a comprehensive guide to Python decorators with examples"

**Expected**:
- ⚡ Max Tokens: 4096 (full)
- ⚡ Backend: llmd-vllm-gpu oder ollama-coding
- ⚡ Ausführliche Antwort mit vielen Beispielen

---

## 5. Monitoring & Debugging

### Live Logs verfolgen

```bash
# Orchestrator Energy Selection
docker logs -f fluxibri-orchestrator-1 | grep -E "⚡|ENERGY|Backend"

# API Server Energy Header Parsing
docker logs -f fluxibri-api_server-1 | grep ENERGY

# Alle Energy Events
docker compose logs -f | grep -E "⚡|ENERGY"
```

### Metrics abfragen

```bash
# Energy Metrics (falls Prometheus läuft)
curl -s http://localhost:9090/metrics 2>/dev/null | grep fluxibri_energy

# Expected:
# fluxibri_solar_generation_watts 2500
# fluxibri_battery_percent 85
# fluxibri_backend_power_watts{backend="ollama-coding"} 15
```

### API Direkttest

```bash
# Test mit Energy Headers
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Solar: {\"generation_w\": 1500}" \
  -H "X-Energy-Battery: {\"percent\": 70}" \
  -d '{
    "model": "llmd-coding",
    "messages": [{"role": "user", "content": "Write a hello world in Python"}],
    "stream": false
  }' | jq .
```

---

## 6. Troubleshooting

### Problem: Cline kann Fluxibri nicht erreichen

**Lösung**:
```bash
# Check API Server
curl http://localhost:8100/v1/models

# Expected: JSON mit llmd-coding, llmd-small, etc.
```

### Problem: Ollama unhealthy

**Lösung**:
```bash
# Restart Ollama
docker compose restart ollama

# Check models
docker exec fluxibri-ollama-1 ollama list
```

### Problem: Keine Energy Headers wirksam

**Lösung**:
```bash
# Check API Logs
docker logs fluxibri-api_server-1 --tail 50 | grep Energy

# Expected: "⚡ [ENERGY] Energy signals parsed from headers"
```

### Problem: Antworten zu kurz trotz Performance Mode

**Ursache**: Power Budget überschreibt User-Einstellung

**Lösung**: Setze explizit `X-Energy-Budget-Mode: performance`
```json
"customHeaders": {
  "X-Energy-Budget-Mode": "performance"
}
```

---

## 7. Energy Mode Cheat Sheet

| Modus | Solar (W) | Battery (%) | Max Tokens | Backend | Use Case |
|-------|-----------|-------------|------------|---------|----------|
| 🚨 Emergency | 0 | <20 | 256 | ollama-micro | Quick syntax check |
| 🔋 Eco | 0-500 | 20-40 | 512 | ollama-small | Simple queries |
| ⚖️ Balanced | 500-1500 | 40-70 | 1024 | ollama-coding | Code generation |
| 🌞 Performance | >1500 | >70 | 4096 | llmd-vllm/coding | Complex tasks |
| 🚀 User Override | any | any | 4096 | best available | Force performance |

---

## 8. Best Practices

### ✅ DO:
- Nutze **llmd-coding** für Code-Tasks
- Setze **X-Energy-Budget-Mode: balanced** für normales Prompting
- Teste mit verschiedenen Energy-Szenarien
- Checke Logs für Energy Selection Details

### ❌ DON'T:
- Nicht zu viele Custom Headers gleichzeitig setzen
- Nicht Performance Mode permanent nutzen (hoher Stromverbrauch)
- Nicht ohne Grund hohe max_tokens requests

---

## 9. Nächste Schritte

Nach erfolgreichem Testing:

1. **Produktiv-Nutzung**: Konfiguriere echte Solar/Battery Integration
2. **Monitoring**: Setup Grafana Dashboard für Energy Metrics
3. **Optimierung**: Tune Power Profiles basierend auf realen Messungen
4. **Deployment**: Teste mit weiteren Backends (vLLM GPU, Axera NPU)

---

**Status**: ✅ Ready to use
**Letzte Aktualisierung**: 2025-10-28
**Support**: `docker logs -f fluxibri-orchestrator-1` für Debugging

---

**Happy Coding mit Energy-Aware AI!** ⚡🔋
