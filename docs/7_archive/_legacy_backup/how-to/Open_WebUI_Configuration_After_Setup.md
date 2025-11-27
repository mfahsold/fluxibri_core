---
title: "Open WebUI Konfiguration nach Deployment"
summary: Manuelle Konfiguration von SearXNG, Modellen und Features in Open WebUI
updated: 2025-11-05
---

## Zugriff auf Open WebUI

Öffne im Browser: **http://openwebui.fluxibri.lan**

## 🎯 Erstmalige Einrichtung

### 1. Admin-Account erstellen

Beim ersten Besuch:
1. Klicke auf **Sign Up**
2. Erstelle einen Account (dieser wird automatisch Admin!)
3. ⚠️ **Wichtig**: Signup sofort nach dem ersten Account deaktivieren!

### 2. Basis-Einstellungen

Klicke oben rechts auf **dein Profilbild** → **Admin Panel**

---

## 🔍 SearXNG Web Search aktivieren

**Admin Panel → Settings → Web Search**

```
✅ Enable Web Search
Search Engine: SearXNG
SearXNG Query URL: http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>
Result Count: 5
Concurrent Requests: 10
```

**Speichern**

**Test**: In einem Chat schreibe: "Suche nach aktuellen Nachrichten"

---

## 🤖 Verfügbare Modelle

Nach dem Setup sollten diese Modelle erscheinen:

| Modell | Größe | Verwendung | Status |
|--------|-------|------------|--------|
| qwen2-5-0-5b-ollama | 0.5B | Schnell, einfache Fragen | ✅ Running |
| tinyllama-1-1b-ollama | 1.1B | Sehr schnell, Tests | ✅ Running |
| llama3-2-3b | 3B | **Empfohlen für Chat** | ✅ Running |
| qwen2-5-7b | 7B | Komplexe Fragen | ⏸️ On-Demand |
| qwen2-5-coder-7b | 7B | **Code-Generierung** | ⏸️ On-Demand |
| deepseek-coder-6-7b | 6.7B | Alternative für Coding | ⏸️ On-Demand |

### Modell-Status prüfen:

```bash
kubectl get models -n kubeai-system
kubectl get pods -n kubeai-system | grep model
```

**On-Demand Modelle** starten automatisch beim ersten Request (dauert 1-2 Minuten beim ersten Mal).

---

## ⚙️ Empfohlene Einstellungen

### **Admin Panel → Settings → General**

```
✅ Enable Community Sharing: OFF (Privacy!)
✅ Enable Signup: OFF (nach erstem Admin-Account!)
Default User Role: user
```

### **Admin Panel → Settings → Models**

```
Default Models: llama3-2-3b, qwen2-5-coder-7b
Default Model: llama3-2-3b
Task Model (Title Generation): qwen2-5-0-5b-ollama
```

### **Admin Panel → Settings → Interface**

```
✅ Enable Title Generation
Chat Response Stream Delta: 5
Show Admin Details: OFF
```

### **Admin Panel → Settings → Tools**

```
✅ Enable Tools
✅ Enable Community Sharing: OFF
```

Dann kannst du Tools installieren von: https://openwebui.com/tools

### **Admin Panel → Settings → Memory**

```
✅ Enable Memory
Memory Model: qwen2-5-0-5b-ollama
```

Jetzt kann die KI sich Dinge merken:
- "Erinnere dich, dass ich Python bevorzuge"
- "Ich arbeite an einem Kubernetes-Projekt"

### **Admin Panel → Settings → Evaluation**

```
✅ Enable Evaluation Arena
✅ Enable RLHF Annotation
Arena Models: qwen2-5-0-5b-ollama, llama3-2-3b, qwen2-5-coder-7b
```

**Arena Mode**: Vergleiche Modelle blind (Admin Panel → Workspace → Arena)

---

## 🎨 System Prompts

Du kannst verschiedene System-Prompts wählen:

**In einem Chat → Modell-Einstellungen → System Prompt**

Wähle:
- **Energy-Aware**: Energieeffiziente, knappe Antworten
- **Distributed**: Multi-Tier System Awareness
- **Fast**: Extrem kurz und prägnant
- **Technical**: Coding und Architektur-Experte

Oder erstelle eigene!

---

## 📊 Monitoring

### Modell-Performance prüfen:

```bash
# Welche Modelle laufen?
kubectl get pods -n kubeai-system | grep model

# Logs eines Modells:
kubectl logs -n kubeai-system -l model=llama3-2-3b

# Ressourcen-Nutzung:
kubectl top pods -n kubeai-system
```

### In Grafana:

http://grafana.fluxibri.lan

Dashboard: **KubeAI Models**

---

## 🖼️ Bildgenerierung (später mit GPU)

**Aktuell nicht verfügbar** - wird aktiviert sobald die GPU-Hardware da ist.

**Dann**:
1. Deploy ComfyUI:
   ```bash
   kubectl apply -f deploy/k3s/comfyui-gpu.yaml
   ```

2. In Open WebUI → **Admin Panel → Settings → Images**:
   ```
   ✅ Enable Image Generation
   Image Generation Engine: ComfyUI
   ComfyUI Base URL: http://comfyui.kubeai-system.svc.cluster.local:8188
   Image Size: 512x512
   ```

3. Dann im Chat: "Generiere ein Bild von einem Sonnenuntergang"

---

## 🧪 Test-Szenarien

### Test 1: Einfacher Chat
```
User: Hallo! Was kannst du?
Model: llama3-2-3b
```

### Test 2: Web Search
```
User: Suche nach den neuesten KI-Nachrichten
→ Sollte SearXNG verwenden und Ergebnisse zeigen
```

### Test 3: Code-Generierung
```
User: Schreibe eine Python-Funktion um Fibonacci-Zahlen zu berechnen
Model: qwen2-5-coder-7b
```

### Test 4: Memory
```
User: Erinnere dich, dass ich Rust-Entwickler bin
→ Später: Schreibe mir ein Hello World
→ Sollte automatisch Rust verwenden!
```

### Test 5: Arena Mode
```
Admin Panel → Workspace → Arena
→ Stelle dieselbe Frage an 2 Modelle blind
→ Bewerte welches besser war
```

---

## 🔧 Troubleshooting

### Modelle erscheinen nicht

```bash
# KubeAI Service prüfen:
kubectl get svc kubeai -n kubeai-system

# Open WebUI Logs:
kubectl logs -n kubeai-system open-webui-0

# Open WebUI OpenAI Base URL prüfen:
kubectl exec -n kubeai-system open-webui-0 -- env | grep OPENAI
# Sollte zeigen: OPENAI_API_BASE_URL=http://kubeai/openai/v1
```

### SearXNG funktioniert nicht

```bash
# SearXNG testen:
kubectl exec -n kubeai-system open-webui-0 -- curl "http://searxng.kubeai-system.svc.cluster.local:8080/search?q=test"

# Sollte JSON mit Suchergebnissen zurückgeben
```

### Modell startet nicht (On-Demand)

```bash
# Pod Status:
kubectl get pods -n kubeai-system -l model=llama3-2-3b

# Falls ImagePullBackOff:
kubectl describe pod -n kubeai-system -l model=llama3-2-3b

# Ollama-Runner Logs:
kubectl logs -n kubeai-system -l model=llama3-2-3b
```

### Modell ist zu langsam

**CPU-Modelle sind langsam!** Das ist normal.

Sobald die GPU da ist:
```bash
# Modell auf GPU umstellen:
kubectl edit model llama3-2-3b -n kubeai-system

# Ändere:
resourceProfile: cpu:2
# Nach:
resourceProfile: gpu:1
```

---

## 📚 Nächste Schritte

1. **Explore Tools**: https://openwebui.com/tools
   - Code Interpreter
   - Calculator
   - Web Scraper
   - YouTube Summarizer

2. **Custom Prompts erstellen**:
   - Für deine spezifischen Anwendungsfälle
   - Z.B. "Kubernetes-Experte", "Rust-Tutor", etc.

3. **RLHF Training**:
   - Gib Feedback zu Antworten (👍/👎)
   - Hilft Modelle zu verbessern

4. **Workflows** mit n8n:
   - http://n8n.fluxibri.lan
   - Automatisiere Aufgaben mit AI

---

## 🎉 Du bist fertig!

Viel Spaß mit deiner lokalen AI-Plattform! 🚀

Bei Fragen: Check die Logs oder Grafana-Dashboards.
