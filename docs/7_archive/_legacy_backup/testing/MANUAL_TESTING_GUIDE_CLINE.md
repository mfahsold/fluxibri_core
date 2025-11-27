---
title: "Manual Testing Guide (Cline + Fluxibri KubeAI)"
summary: Manual checklist for validating Fluxibri's KubeAI gateway (production) plus optional Petals tiers inside VS Code Cline.
updated: 2025-11-11
---

# Manual Testing Guide: Fluxibri Energy-Aware Orchestration mit Cline/VS Code

**Date**: 2025-10-28
**Purpose**: Manuelles Testing des Energy-Aware Orchestration Systems mit Cline in VS Code

---

## Setup

### 1. Stack Status prüfen

```bash
cd /home/codeai/fluxibri_core

# Stack Status
docker compose ps

# Services sollten laufen:
# ✓ api_server (8100)
# ✓ orchestrator (9000)
# ✓ ollama (11434)
# ✓ redis (6379)
# ✓ retriever (9001)
```

### 2. Coding-Modell laden (falls nicht vorhanden)

```bash
# In Ollama: qwen2.5-coder:7b-instruct laden
docker exec fluxibri-ollama-1 ollama pull qwen2.5-coder:7b-instruct

# Verifizieren
docker exec fluxibri-ollama-1 ollama list
# Expected output:
# qwen2.5-coder:7b-instruct    ...   4.7 GB
```

### 3. Cline/VS Code Konfiguration

**Methode A: VS Code Settings (Empfohlen)**

1. Öffne VS Code Settings (Cmd/Ctrl + ,)
2. Suche nach "Cline Custom Providers"
3. Klicke "Edit in settings.json"
4. Füge folgende Config ein:

```json
{
  "cline.customProviders": [
    {
      "name": "Fluxibri Energy-Aware",
      "provider": "openai-compatible",
      "baseUrl": "http://localhost:8100/v1",
      "apiKey": "dummy",
      "models": [
        {
          "name": "llmd-coding",
          "description": "⚡ Energy-Aware Code Model (Qwen2.5-Coder-7B) - 131K context",
          "contextWindow": 131072,
          "maxTokens": 4096
        },
        {
          "name": "llmd-big",
          "description": "High-quality model for complex analysis",
          "contextWindow": 32768,
          "maxTokens": 4096
        },
        {
          "name": "llmd-small",
          "description": "Balanced model for general tasks",
          "contextWindow": 16384,
          "maxTokens": 2048
        }
      ],
      "defaultModel": "llmd-coding",
      "contextWindow": 131072,
      "maxTokens": 4096,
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

**Methode B: MCP Server (Fortgeschritten)**

Falls du Cline MCP nutzt, erstelle `.cline/config.json`:

```json
{
  "mcpServers": {
    "fluxibri": {
      "command": "curl",
      "args": [
        "-X", "POST",
        "http://localhost:8100/v1/chat/completions",
        "-H", "Content-Type: application/json",
        "-H", "X-Energy-Solar: {\"generation_w\": 1500}",
        "-H", "X-Energy-Battery: {\"percent\": 70}",
        "-d", "@-"
      ]
    }
  }
}
```

---

## Testing Szenarien

### Test 1: Eco Mode (Niedriger Akku, hoher Strompreis)

**Ziel**: Testen, ob das System bei niedrigem Akku kurze Antworten gibt

**Setup**:
```bash
# Test Request mit Energy Headers
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Battery: {\"percent\": 18, \"available_mwh\": 1.8}" \
  -H "X-Energy-Price: {\"eur_kwh\": 0.65}" \
  -H "X-Energy-Solar: {\"generation_w\": 0}" \
  -d '{
    "model": "llmd-coding",
    "messages": [
      {"role": "user", "content": "Write a Python function to calculate fibonacci numbers"}
    ],
    "stream": false
  }' | jq .
```

**In Cline/VS Code**:
1. Öffne Cline Chat
2. Wähle Model: `llmd-coding`
3. Stelle Frage: "Write a Python function to calculate fibonacci numbers"
4. Beobachte Logs:

```bash
# In anderem Terminal: Logs beobachten
docker logs -f fluxibri-orchestrator-1 | grep ENERGY
```

**Expected Behavior**:
- ⚡ Log: "Energy-aware backend selected: ollama-micro"
- ⚡ Log: "Max tokens adjusted: 512 → 256 (emergency eco mode)"
- Response: Kurze, prägnante Fibonacci-Funktion (~10-20 Zeilen)

---

### Test 2: Solar Peak Performance (Hohe Solar-Leistung)

**Setup**:
```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Solar: {\"generation_w\": 2500}" \
  -H "X-Energy-Battery: {\"percent\": 85, \"available_mwh\": 8.5}" \
  -H "X-Energy-Price: {\"eur_kwh\": 0.18}" \
  -d '{
    "model": "llmd-coding",
    "messages": [
      {"role": "user", "content": "Explain async/await in Python with comprehensive examples"}
    ],
    "stream": false
  }' | jq .
```

**Expected Behavior**:
- ⚡ Log: "Available power: 2000W (solar peak)"
- ⚡ Log: "Max tokens: full request (4096)"
- Response: Ausführliche Erklärung mit vielen Code-Beispielen

---

### Test 3: Balanced Mode (Moderate Energie)

**In Cline Settings**, setze Custom Header:
```json
"customHeaders": {
  "X-Energy-Solar": "{\"generation_w\": 800}",
  "X-Energy-Battery": "{\"percent\": 55, \"available_mwh\": 5.5}",
  "X-Energy-Price": "{\"eur_kwh\": 0.32}"
}
```

**Prompt in Cline**:
```
Refactor this code to use modern Python 3.10+ features:

def process_data(items):
    result = []
    for item in items:
        if item.get('active'):
            result.append(item['value'])
    return result
```

**Expected Behavior**:
- ⚡ Backend: ollama-small oder axera-npu
- ⚡ Max tokens: 1024 (balanced)
- Response: Gute Refactoring-Vorschläge, moderate Länge

---

### Test 4: User Override - Force Performance

**Custom Headers**:
```json
"customHeaders": {
  "X-Energy-Budget-Mode": "performance"
}
```

**Prompt**:
```
Design a complete REST API for a todo application with:
- Authentication
- CRUD operations
- Database schema
- Error handling
- Tests
```

**Expected Behavior**:
- ⚡ Log: "User override: performance mode, allowing 200W minimum"
- ⚡ Backend: Best available (coding model mit vollem Context)
- Response: Sehr ausführliche API-Design mit allen Details

---

### Test 5: Code-Spezialisierung testen

**Prompt für llmd-coding**:
```
I have this buggy code. Find and fix all issues:

def calculate_average(numbers):
    sum = 0
    for num in numbers:
        sum += num
    return sum / len(numbers)

# Test
print(calculate_average([]))  # Should not crash
print(calculate_average([1, 2, 3, 4, 5]))
```

**Expected**:
- Erkennung: Division by zero bei leerem Array
- Fix: Empty list handling
- Bonus: Type hints, docstring (bei ausreichend Power)

---

## Monitoring & Debugging

### 1. Live Logs verfolgen

```bash
# Orchestrator Logs (Energy Selection)
docker logs -f fluxibri-orchestrator-1 | grep -E "ENERGY|Backend"

# API Server Logs (Header Parsing)
docker logs -f fluxibri-api_server-1 | grep ENERGY

# Alle Energy-relevanten Logs
docker compose logs -f | grep -E "⚡|ENERGY"
```

### 2. Prometheus Metrics checken

```bash
# Energy Metrics abfragen
curl -s http://localhost:9090/metrics 2>/dev/null | grep fluxibri_energy

# Erwartete Metrics:
# fluxibri_solar_generation_watts 2500
# fluxibri_battery_percent 85
# fluxibri_backend_power_watts{backend="llmd-vllm-gpu"} 1200
# fluxibri_energy_mode_requests_total{mode="performance"} 5
```

### 3. Backend Selection debuggen

```bash
# Check welches Backend gewählt wurde
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Energy-Solar: {\"generation_w\": 1000}" \
  -d '{
    "model": "llmd-coding",
    "messages": [{"role": "user", "content": "Hello"}]
  }' -v 2>&1 | grep -E "backend|power|energy"
```

---

## Energy Mode Matrix (Quick Reference)

| Szenario | Solar (W) | Battery (%) | Mode | Backend | Max Tokens |
|----------|-----------|-------------|------|---------|------------|
| 🚨 Emergency | 0 | 15 | eco | ollama-micro | 256 |
| 🔋 Low Power | 0 | 30 | eco | ollama-small | 512 |
| ⚖️ Balanced | 800 | 55 | balanced | ollama-coding | 1024 |
| 🌞 Solar Peak | 2500 | 85 | performance | llmd-vllm* | 4096 |
| 🚀 User Override | any | any | performance | best available | 4096 |

*llmd-vllm nur wenn GPU verfügbar, sonst ollama-coding

---

## Cline-Spezifische Features testen

### 1. Multi-Turn Conversation mit Energy Awareness

```
Turn 1 (Eco Mode):
User: "Write a function to reverse a string"
→ Kurze, effiziente Lösung

Turn 2 (Performance Mode aktivieren):
User: "Now add error handling, type hints, and docstring"
→ Volle Features

Turn 3 (Zurück zu Balanced):
User: "Add unit tests"
→ Moderate Test-Coverage
```

### 2. Code Refactoring mit Power Budget

**Eco Mode** (X-Energy-Budget-Mode: eco):
- Nur kritische Refactorings
- Kurze Erklärungen
- Minimale Code-Änderungen

**Performance Mode** (X-Energy-Budget-Mode: performance):
- Umfassende Refactorings
- Detaillierte Erklärungen
- Mehrere Verbesserungsvorschläge
- Code-Qualität-Analyse

### 3. Debugging Sessions

**Eco Mode**:
```
User: "Why does this crash?"
→ Direkter Bugfix, wenig Erklärung
```

**Performance Mode**:
```
User: "Why does this crash?"
→ Root Cause Analysis
→ Prevention strategies
→ Best practices
→ Alternative approaches
```

---

## Troubleshooting

### Problem: Ollama unhealthy

```bash
# Check Ollama Status
docker exec fluxibri-ollama-1 ollama list

# Restart Ollama
docker compose restart ollama

# Pull missing model
docker exec fluxibri-ollama-1 ollama pull qwen2.5-coder:7b-instruct
```

### Problem: Energy Headers werden ignoriert

```bash
# Check API Server Logs
docker logs fluxibri-api_server-1 --tail 50 | grep Energy

# Expected: "⚡ [ENERGY] Energy signals parsed from headers"
```

### Problem: Cline kann Fluxibri nicht erreichen

```bash
# Test API Server
curl http://localhost:8100/v1/models

# Expected: JSON mit llmd-coding, llmd-small, llmd-big
```

### Problem: Keine Energy-Aware Selection

```bash
# Check Orchestrator Build
docker compose logs orchestrator | grep "SelectBackendEnergyAware"

# Rebuild if needed
docker compose build orchestrator
docker compose up -d orchestrator
```

---

## Performance Benchmarks

### Latency Expectations

| Model | Backend | Hardware | TTFT | Throughput | Power |
|-------|---------|----------|------|------------|-------|
| llmd-coding | ollama | CPU | 500ms | 20 tok/s | 15W |
| llmd-small | ollama | CPU | 300ms | 30 tok/s | 10W |
| llmd-big | ollama | CPU | 800ms | 15 tok/s | 25W |
| llmd-vllm* | KubeAI Gateway | GPU | 80ms | 150 tok/s | 150W |

*Falls GPU verfügbar

### Token Budget Impact

| Power Budget | Max Tokens | Typical Response | Code Lines |
|--------------|------------|------------------|------------|
| <20W (Eco) | 256 | Short answer | 5-15 |
| 20-50W (Low) | 512 | Medium answer | 15-30 |
| 50-100W (Balanced) | 1024 | Full answer | 30-60 |
| >100W (Performance) | 4096 | Comprehensive | 60-200 |

---

## Best Practices

### 1. Energy-Conscious Prompting

**❌ Bad** (wastes power):
```
Explain everything about async programming in Python
```

**✅ Good** (lets system optimize):
```
Explain async/await in Python
# System decides based on power: short or detailed
```

### 2. Explicit Mode Requests

**When to use eco mode**:
- Quick syntax checks
- Simple refactoring
- Bug identification (not fixing)

**When to use performance mode**:
- Architecture design
- Comprehensive reviews
- Complex debugging
- Learning sessions

### 3. Model Selection

| Task | Recommended Model | Why |
|------|------------------|-----|
| Code completion | llmd-coding | Specialized, 131K context |
| General chat | llmd-small | Balanced, fast |
| Complex analysis | llmd-big | High quality |
| OCR/Images | llmd-ocr | Multimodal |

---

## Success Metrics

Nach erfolgreichem Testing solltest du sehen:

✅ **Logs**:
- "⚡ [ENERGY] Signals received from client"
- "⚡ [ENERGY] Energy-aware backend selected"
- "⚡ [ENERGY] Max tokens adjusted by power budget"

✅ **Metrics** (Prometheus):
- `fluxibri_energy_mode_requests_total{mode="eco"}` > 0
- `fluxibri_backend_power_watts` changing based on queries
- `fluxibri_solar_generation_watts` reflecting test values

✅ **Behavior**:
- Eco mode → kurze Antworten
- Performance mode → ausführliche Antworten
- User overrides funktionieren
- Code-Qualität bleibt hoch trotz Power-Constraints

---

## Next Steps

Nach erfolgreichem Manual Testing:
1. Dokumentiere Findings
2. Erstelle Bug Reports (falls Issues)
3. Optimiere Power Profiles basierend auf realen Messungen
4. Teste Production Deployment

---

**Happy Testing!** 🚀⚡🔋
