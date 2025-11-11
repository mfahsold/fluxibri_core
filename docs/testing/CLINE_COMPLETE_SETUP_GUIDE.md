---
title: "Cline Complete Setup (Fluxibri KubeAI Gateway)"
summary: End-to-end VS Code Cline configuration for the Fluxibri KubeAI gateway with optional Petals tiers.
updated: 2025-11-11
---

# Cline + Fluxibri KubeAI: Vollständige Konfigurations-Anleitung

> Fluxibri verbindet VS Code Cline jetzt standardmäßig mit dem
> **KubeAI OpenAI-kompatiblen Gateway**. Optionale **Petals Swarm**
> Provider können zusätzlich registriert werden, sind aber nicht mehr
> Teil des Pflicht-Setups.

**Ziel**: Schritt-für-Schritt Setup von Cline in VS Code mit Fluxibri's energy-aware **KubeAI** Endpoint

**Recherche-Basis**:
- Cline Official Docs (OpenAI-compatible providers)
- MCP Server Configuration
- KubeAI Gateway + Petals Parameter (OpenAI-kompatibel)

---

## Übersicht: Was muss konfiguriert werden?

Es gibt **2 Konfigurationsmethoden**:

| Methode | Datei | Zweck | Empfohlen für |
|---------|-------|-------|---------------|
| **A) VS Code User Settings** | `settings.json` | Basis-Integration | Einfaches Setup, schneller Start |
| **B) MCP Server Config** | `cline_mcp_settings.json` | Erweiterte Features | Fortgeschrittene Nutzer, Custom Tools |

**Empfehlung für dich**: Starte mit **Methode A** (einfacher)

---

## METHODE A: VS Code User Settings (EMPFOHLEN)

### Schritt 1: VS Code Settings öffnen

```bash
# VS Code starten
code .

# In VS Code:
# 1. Drücke: Ctrl+Shift+P (Command Palette)
# 2. Tippe: "Preferences: Open User Settings (JSON)"
# 3. Enter
```

### Schritt 2: Cline Provider Konfiguration einfügen

Füge folgende Konfiguration in deine `settings.json` ein:

```json
{
  // ========================================
  // CLINE FLUXIBRI KubeAI KONFIGURATION
  // ========================================

  "cline.customProviders": [
    {
      // Provider Name (wird in Cline Dropdown angezeigt)
      "name": "Fluxibri KubeAI Gateway",

      // Provider Type: OpenAI-compatible
      "provider": "openai-compatible",

      // *** WICHTIG: Fluxibri API Endpoint (KubeAI Gateway) ***
      "baseUrl": "https://kubeai.fluxibri.lan/openai/v1",

      // API Key (Fluxibri benötigt keine echte Auth)
      "apiKey": "dummy",

      // ========================================
      // VERFÜGBARE MODELLE
      // ========================================
      "models": [
        {
          "name": "llmd-coding",
          "description": "⚡ Coding Model (command-r:35b über KubeAI) - 131K context",
          "contextWindow": 131072,
          "maxTokens": 4096
        },
        {
          "name": "llmd-big",
          "description": "🧠 Complex Analysis (qwen2.5:14b via KubeAI) - 32K context",
          "contextWindow": 32768,
          "maxTokens": 4096
        },
        {
          "name": "llmd-small",
          "description": "⚖️ Balanced (qwen2.5:7b) - 16K context",
          "contextWindow": 16384,
          "maxTokens": 2048
        },
        {
          "name": "llmd-micro",
          "description": "⚡ Ultra-fast (Qwen2.5-0.5B) - 8K context",
          "contextWindow": 8192,
          "maxTokens": 1024
        },
        {
          "name": "llmd-ocr",
          "description": "👁️ Vision & OCR (LLaVA-7B) - 16K context",
          "contextWindow": 16384,
          "maxTokens": 2048
        }
      ],

      // ========================================
      // DEFAULT SETTINGS
      // ========================================

      // Standard-Modell beim Start
      "defaultModel": "llmd-coding",

      // Context Window (für das Default-Modell)
      "contextWindow": 131072,

      // Max Tokens pro Request
      "maxTokens": 4096,

      // Temperature (0.0 = deterministisch, 1.0 = kreativ)
      "temperature": 0.3,

      // Streaming Support (WICHTIG: auf true setzen!)
      "supportsStreaming": true,

      // ========================================
      // ENERGY-AWARE HEADERS
      // ========================================

      "customHeaders": {
        // Energy Budget Mode
        // Optionen: "eco" | "balanced" | "performance"
        "X-Energy-Budget-Mode": "balanced"

        // Optional: Explizite Energie-Werte setzen
        // (Kommentiere aus bei Bedarf)
        // "X-Energy-Solar": "{\"generation_w\": 1500}",
        // "X-Energy-Battery": "{\"percent\": 70, \"available_mwh\": 7.0}",
        // "X-Energy-Price": "{\"eur_kwh\": 0.32}"
      }
    }
  ],

  // ========================================
  // GLOBAL CLINE SETTINGS
  // ========================================

  // Default Model über alle Providers
  "cline.defaultModel": "llmd-coding",

  // Cline UI Settings (optional)
  "cline.autoApprove": false,  // Manuelle Approval für Aktionen
  "cline.showDiff": true        // Zeige Diffs vor dem Apply
}
```

### Schritt 3: Settings speichern & VS Code neu laden

```bash
# In VS Code:
# 1. Speichere settings.json (Ctrl+S)
# 2. Reload Window: Ctrl+Shift+P → "Developer: Reload Window"
```

---

## METHODE B: MCP Server Config (ERWEITERT)

**Use Case**: Wenn du zusätzliche Tools oder Custom Logic brauchst

### Schritt 1: MCP Settings Datei bearbeiten

```bash
# Öffne die MCP Config Datei
nano ~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json
```

### Schritt 2: Fluxibri MCP Server konfigurieren

```json
{
  "mcpServers": {
    "fluxibri-energy-aware": {
      "command": "curl",
      "args": [
        "-X", "POST",
        "http://localhost:8100/v1/chat/completions",
        "-H", "Content-Type: application/json",
        "-H", "X-Energy-Budget-Mode: balanced",
        "-d", "@-"
      ],
      "env": {
        "FLUXIBRI_API_URL": "http://localhost:8100",
        "FLUXIBRI_DEFAULT_MODEL": "llmd-coding"
      },
      "alwaysAllow": [
        "chat.completions.create"
      ],
      "disabled": false
    }
  }
}
```

**Hinweis**: Diese Methode ist komplexer und wird nur empfohlen, wenn du:
- Custom Tool-Integration brauchst
- Server-side Logic implementieren willst
- Mehrere MCP Server gleichzeitig nutzen willst

---

## Energy-Aware Header Konfiguration

### Was bedeuten die Energy Headers?

| Header | Zweck | Werte | Effekt |
|--------|-------|-------|--------|
| **X-Energy-Budget-Mode** | Überschreibt Auto-Modus | `eco`, `balanced`, `performance` | Forciert Energy-Level |
| **X-Energy-Solar** | Solar-Generation | `{"generation_w": 0-3000}` | Mehr Solar = mehr Power |
| **X-Energy-Battery** | Akku-Status | `{"percent": 0-100, "available_mwh": 0-10}` | Niedriger = Eco Mode |
| **X-Energy-Price** | Strompreis | `{"eur_kwh": 0.15-0.70}` | Hoher Preis = Eco Mode |

### Vorkonfigurierte Szenarien

#### 1. **BALANCED MODE** (Standard - Empfohlen)

```json
"customHeaders": {
  "X-Energy-Budget-Mode": "balanced"
}
```

- ✅ Moderate Antwortlängen
- ✅ Max Tokens: ~1024
- ✅ Backend: ollama-coding (CPU)
- ✅ Use Case: Normales Coding

---

#### 2. **ECO MODE** (Strom sparen)

```json
"customHeaders": {
  "X-Energy-Budget-Mode": "eco",
  "X-Energy-Battery": "{\"percent\": 20}",
  "X-Energy-Price": "{\"eur_kwh\": 0.60}"
}
```

- 🔋 Kurze, prägnante Antworten
- 🔋 Max Tokens: ~512
- 🔋 Backend: ollama-micro/small
- 🔋 Use Case: Akkuschonen, schnelle Checks

---

#### 3. **PERFORMANCE MODE** (Maximale Qualität)

```json
"customHeaders": {
  "X-Energy-Budget-Mode": "performance",
  "X-Energy-Solar": "{\"generation_w\": 2500}",
  "X-Energy-Battery": "{\"percent\": 85}"
}
```

- 🚀 Ausführliche, detaillierte Antworten
- 🚀 Max Tokens: 4096 (maximum)
- 🚀 Backend: llmd-vllm-gpu (falls GPU) oder ollama-coding
- 🚀 Use Case: Komplexe Architektur, Learning

---

#### 4. **SOLAR PEAK** (Gratis-Solar nutzen)

```json
"customHeaders": {
  "X-Energy-Solar": "{\"generation_w\": 2000}",
  "X-Energy-Battery": "{\"percent\": 70}",
  "X-Energy-Price": "{\"eur_kwh\": 0.18}"
}
```

- 🌞 Nutzt Solar-Überschuss
- 🌞 Max Tokens: 2048-4096 (dynamisch)
- 🌞 Backend: Beste verfügbar
- 🌞 Use Case: Tagsüber, Solar-Überschuss

---

## Test-Szenarien

### Test 1: Basis-Funktionalität (Balanced Mode)

**1. Cline öffnen**:
- Klicke auf Cline Icon in VS Code Sidebar
- Wähle Provider: "Fluxibri KubeAI Gateway"
- Wähle Model: "llmd-coding"

**2. Test-Prompt**:
```
Write a Python function to calculate fibonacci numbers
```

**3. Expected Output**:
- Response innerhalb 5-10 Sekunden
- Vollständiger Python-Code
- ~20-40 Zeilen Code
- Backend: ollama-coding (CPU)

**4. Logs checken**:
```bash
docker logs -f fluxibri-orchestrator-1 | grep -E "⚡|Backend selected"
```

**Expected Log**:
```
⚡ [ENERGY] Energy-aware backend selected
backend: ollama-coding
available_power_w: 50
max_tokens: 1024
```

---

### Test 2: Eco Mode (Energie sparen)

**1. Settings anpassen**:
```json
"customHeaders": {
  "X-Energy-Budget-Mode": "eco"
}
```

**2. VS Code neu laden**: `Ctrl+Shift+P` → "Reload Window"

**3. Test-Prompt**:
```
Explain async/await in Python
```

**4. Expected Output**:
- Kürzere Antwort (~10-15 Zeilen)
- Max Tokens: 512
- Backend: ollama-small oder ollama-micro

---

### Test 3: Performance Mode (Maximale Qualität)

**1. Settings anpassen**:
```json
"customHeaders": {
  "X-Energy-Budget-Mode": "performance"
}
```

**2. Test-Prompt**:
```
Design a REST API for a todo application with:
- Authentication (JWT)
- CRUD operations
- Database schema
- Error handling
- Unit tests
```

**3. Expected Output**:
- Sehr ausführliche Antwort (100-200 Zeilen)
- Max Tokens: 4096
- Detaillierte Code-Beispiele
- Backend: llmd-vllm-gpu oder ollama-coding

---

### Test 4: Code-Spezialisierung (llmd-coding)

**Test mit Bug-Fix**:
```
Find and fix all issues in this code:

def calculate_average(numbers):
    sum = 0
    for num in numbers:
        sum += num
    return sum / len(numbers)

# Test
print(calculate_average([]))
print(calculate_average([1, 2, 3, 4, 5]))
```

**Expected Output**:
- Erkennung: Division by zero
- Fix: Empty list handling
- Optional: Type hints, docstring
- Backend: ollama-coding (Qwen2.5-Coder-7B)

---

## Monitoring & Debugging

### 1. Live Energy Selection Logs

```bash
# Orchestrator Logs (Backend Selection)
docker logs -f fluxibri-orchestrator-1 | grep -E "⚡|ENERGY|Backend"

# Expected Output:
# ⚡ [ENERGY] Energy signals parsed
# ⚡ [ENERGY] Power budget: 50W
# ⚡ [ENERGY] Backend selected: ollama-coding
# ⚡ [ENERGY] Max tokens adjusted: 1024
```

### 2. API Request/Response Logs

```bash
# API Server Logs (Header Parsing)
docker logs -f fluxibri-api_server-1 | grep -E "ENERGY|/v1/chat"

# Expected Output:
# ⚡ [ENERGY] Headers parsed: battery=70%, solar=1500W
# POST /v1/chat/completions - 200 OK
```

### 3. Prometheus Metrics (optional)

```bash
# Energy Metrics abfragen
curl -s http://localhost:9090/metrics 2>/dev/null | grep fluxibri_energy

# Expected Metrics:
# fluxibri_solar_generation_watts 1500
# fluxibri_battery_percent 70
# fluxibri_backend_power_watts{backend="ollama-coding"} 15
# fluxibri_energy_mode_requests_total{mode="balanced"} 5
```

### 4. Direct API Test (ohne Cline)

```bash
# Test API direkt mit curl
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Budget-Mode: balanced" \
  -d '{
    "model": "llmd-coding",
    "messages": [
      {"role": "user", "content": "Write hello world in Python"}
    ],
    "stream": false
  }' | jq '{model: .model, tokens: .usage, content: .choices[0].message.content[:100]}'
```

---

## Troubleshooting

### Problem 1: Cline zeigt "Fluxibri KubeAI Gateway" nicht an

**Ursache**: Settings nicht korrekt geladen

**Lösung**:
1. Check settings.json Syntax: `code ~/.config/Code/User/settings.json`
2. Suche nach JSON Errors (rote Wellen)
3. Reload Window: `Ctrl+Shift+P` → "Reload Window"
4. Check Cline Extension Status: Muss installiert und aktiviert sein

---

### Problem 2: Connection refused (localhost:8100)

**Ursache**: Fluxibri Stack läuft nicht

**Lösung**:
```bash
# Check Stack Status
cd /home/codeai/fluxibri_core
docker compose ps | grep api_server

# Expected: "Up" status

# Falls nicht running:
docker compose up -d api_server
```

---

### Problem 3: Model "llmd-coding" nicht verfügbar

**Ursache**: Ollama Model nicht geladen

**Lösung**:
```bash
# Check Ollama Models
docker exec fluxibri-ollama-1 ollama list

# Expected: qwen2.5-coder:7b-instruct

# Falls fehlt, laden:
docker exec fluxibri-ollama-1 ollama pull qwen2.5-coder:7b-instruct
```

---

### Problem 4: Antworten zu kurz trotz Performance Mode

**Ursache**: Power Budget überschreibt User-Setting

**Lösung**: Setze explizit hohe Solar-Werte
```json
"customHeaders": {
  "X-Energy-Budget-Mode": "performance",
  "X-Energy-Solar": "{\"generation_w\": 2500}",
  "X-Energy-Battery": "{\"percent\": 85}"
}
```

---

### Problem 5: Streaming funktioniert nicht

**Ursache**: `supportsStreaming` nicht auf `true`

**Lösung**:
```json
"supportsStreaming": true  // In customProviders config
```

---

## Erweiterte Konfiguration

### 1. Temperature-Einstellungen

```json
// In customProviders:
"temperature": 0.3  // Empfohlen für Coding (deterministisch)
// 0.0 = sehr deterministisch
// 0.3 = leicht kreativ (gut für Code)
// 0.7 = kreativ (gut für Brainstorming)
// 1.0 = sehr kreativ (gut für Story-Telling)
```

### 2. Context Window Anpassung

```json
// Für große Code-Bases:
"contextWindow": 131072  // 131K tokens (Qwen2.5-Coder)

// Für kleinere Tasks:
"contextWindow": 32768   // 32K tokens (Mistral-7B)
```

### 3. Max Tokens per Model

```json
"models": [
  {
    "name": "llmd-coding",
    "maxTokens": 4096  // Lange Antworten
  },
  {
    "name": "llmd-small",
    "maxTokens": 1024  // Kürzere Antworten
  }
]
```

---

## Best Practices

### ✅ DO:

1. **Nutze llmd-coding für Code-Tasks**
   - Spezialisiert auf Code-Generierung
   - 131K Context Window
   - Qwen2.5-Coder-7B (SOTA Coding Model)

2. **Setze Balanced Mode als Default**
   - Guter Kompromiss zwischen Qualität und Energie
   - ~1024 tokens = vollständige Antworten
   - Moderate CPU-Nutzung

3. **Performance Mode für komplexe Tasks**
   - Architektur-Design
   - Learning-Sessions
   - Comprehensive Reviews

4. **Eco Mode für Quick Checks**
   - Syntax-Checks
   - Kurze Fragen
   - Akku-Schonen

5. **Check Logs bei Problemen**
   - `docker logs -f fluxibri-orchestrator-1`
   - Zeigt Backend Selection Reasons
   - Debugging-Infos

### ❌ DON'T:

1. **Nicht Performance Mode permanent**
   - Hoher Stromverbrauch
   - Nur bei Bedarf nutzen

2. **Nicht zu viele Custom Headers gleichzeitig**
   - Kann verwirrend sein
   - Start mit Budget-Mode only

3. **Nicht ohne Stack-Check starten**
   - `docker compose ps` zuerst
   - API muss laufen

4. **Nicht baseUrl ändern ohne Grund**
   - `http://localhost:8100/v1` ist korrekt
   - Nur ändern für Remote-Setup

---

## Zusammenfassung: Was du jetzt einstellen musst

### Minimale Konfiguration (Quick Start)

**1. Öffne VS Code Settings**:
```bash
Ctrl+Shift+P → "Preferences: Open User Settings (JSON)"
```

**2. Füge hinzu**:
```json
{
  "cline.customProviders": [
    {
      "name": "Fluxibri KubeAI Gateway",
      "provider": "openai-compatible",
      "baseUrl": "http://localhost:8100/v1",
      "apiKey": "dummy",
      "models": [
        {
          "name": "llmd-coding",
          "description": "Coding Model",
          "contextWindow": 131072,
          "maxTokens": 4096
        }
      ],
      "defaultModel": "llmd-coding",
      "supportsStreaming": true,
      "customHeaders": {
        "X-Energy-Budget-Mode": "balanced"
      }
    }
  ]
}
```

**3. Reload VS Code**: `Ctrl+Shift+P` → "Reload Window"

**4. Teste in Cline**:
- Öffne Cline Chat
- Wähle "Fluxibri KubeAI Gateway"
- Prompt: "Write hello world in Python"

**FERTIG!** 🎉

---

## Nächste Schritte

Nach erfolgreichem Setup:

1. **Teste verschiedene Energy Modes**
   - Eco → Balanced → Performance
   - Vergleiche Antwortlängen

2. **Monitoring Setup**
   - Grafana Dashboard (optional)
   - Log-Watching Scripts

3. **Production Tuning**
   - Echte Solar/Battery Integration
   - Custom Power Profiles

4. **Advanced Features**
   - MCP Server für Custom Tools
   - Multi-Backend Routing
   - Carbon Intensity API

---

**Status**: ✅ Complete Configuration Guide
**Last Updated**: 2025-10-28
**Support**: Check logs mit `docker logs -f fluxibri-orchestrator-1`

**Happy Coding!** 🚀⚡🔋
