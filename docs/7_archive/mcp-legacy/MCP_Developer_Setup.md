---
title: "MCP Server Setup für Entwickler"
summary: "Schnellstart-Anleitung für Fluxibri MCP Server Integration in AI Tools"
updated: 2026-01-09
---

# MCP Server Setup für Entwickler

## 🎯 Überblick

Fluxibri stellt **5 Model Context Protocol (MCP) Server** bereit, die direkt von deinem AI-Tool (Copilot, Claude, Cursor, Continue.dev) genutzt werden können:

| Server | Tools | Zweck |
|--------|-------|-------|
| **mcp-filesystem** | 14 file operations | Dateien lesen/schreiben/suchen im Workspace |
| **mcp-fetch** | HTTP GET/POST/HEAD | Web-APIs abfragen, Inhalte fetchen |
| **mcp-git** | clone, status, log, commit | Git-Repository-Operationen |
| **mcp-searxng** | web_search, search_health | Privacy-preserving Web-Suche (lokal) |
| **mcp-sqlite** | query, backup, schema | SQLite-Datenbank-Operationen |

**Architektur:** Alle Server laufen als Kubernetes Deployments im Cluster, kommunizieren via **stdio** (Standard MCP Transport).

---

## ✅ Voraussetzungen

1. **kubectl konfiguriert:** Zugriff auf Fluxibri K3s Cluster (<CONTROL_PLANE_IP>)
   ```bash
   kubectl get nodes  # Sollte 7 nodes zeigen
   ```

2. **MCP Server laufen:** Alle Deployments Ready
   ```bash
   kubectl get pods -l fluxibri.ai/component=mcp
   ```
   Erwartete Ausgabe: 5+ Pods `Running` (filesystem, fetch, git, searxng, sqlite)

3. **AI-Tool mit MCP Support:**
   - GitHub Copilot (VSCode)
   - Claude / Anthropic API (Cline Extension)
   - Cursor
   - Continue.dev
   - Oder andere MCP-kompatible Tools

---

## 🚀 Schnellstart

### Option A: Cline (VSCode Extension)

1. **Öffne Cline MCP Settings:**
   - `Ctrl+Shift+P` → "Cline: Open MCP Settings"
   - Oder editiere: `~/.config/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/cline_mcp_settings.json`

2. **Kopiere Konfiguration:**
   ```bash
   cp /home/<user>/fluxibri_core/examples/cline_mcp_settings.json ~/.config/Code/User/globalStorage/rooveterinaryinc.roo-cline/settings/cline_mcp_settings.json
   ```

3. **Reload VSCode:** `Ctrl+Shift+P` → "Developer: Reload Window"

4. **Teste MCP Server:**
   - Öffne Cline Chat
   - Frage: "List available MCP tools"
   - Erwartete Antwort: Liste mit allen 5 Servern und deren Tools

### Option B: Cursor

1. **Öffne Cursor Settings:** `Cmd/Ctrl+Shift+J` → ⚙️ (oben rechts)

2. **Aktiviere MCP:** Tab "Features" → Enable "MCP Servers"

3. **Füge Server-Config hinzu:**
   ```bash
   # Kopiere Beispiel-Config
   cat /home/<user>/fluxibri_core/examples/cursor-mcp-config.json
   # Füge in Cursor Settings ein (JSON-Modus)
   ```

4. **Restart Cursor:** Schließen & neu öffnen

### Option C: GitHub Copilot (VSCode)

1. **Editiere VSCode Settings:** `Ctrl+,` → JSON-Symbol (oben rechts)

2. **Füge MCP-Konfiguration hinzu:**
   ```json
   {
     "github.copilot.advanced": {
       "mcp": {
         "servers": {
           "fluxibri-filesystem": {
             "command": "kubectl",
             "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"],
             "description": "Fluxibri filesystem access"
           },
           "fluxibri-fetch": {
             "command": "kubectl",
             "args": ["exec", "-i", "deployment/mcp-fetch", "--", "python", "-m", "mcp_server_fetch"],
             "description": "Fluxibri web fetch"
           },
           "fluxibri-git": {
             "command": "kubectl",
             "args": ["exec", "-i", "deployment/mcp-git", "--", "python", "-m", "mcp_server_git"],
             "description": "Fluxibri git operations"
           },
           "fluxibri-searxng": {
             "command": "kubectl",
             "args": ["exec", "-i", "deployment/mcp-searxng", "--", "python3", "/app/mcp-searxng-server.py"],
             "description": "Fluxibri web search (SearXNG)"
           },
           "fluxibri-sqlite": {
             "command": "kubectl",
             "args": ["exec", "-i", "deployment/mcp-sqlite", "--", "python", "-m", "mcp_server_sqlite", "--db-path", "/data/app.db"],
             "description": "Fluxibri SQLite operations"
           }
         }
       }
     }
   }
   ```

3. **Reload Window:** `Ctrl+Shift+P` → "Developer: Reload Window"

---

## 🧪 Funktionstest

### 1. MCP Server Status prüfen

```bash
# Alle MCP Server Pods
kubectl get pods -l fluxibri.ai/component=mcp

# Erwartete Ausgabe:
# NAME                              READY   STATUS    RESTARTS   AGE
# mcp-filesystem-xxx-yyy            1/1     Running   0          ...
# mcp-fetch-xxx-yyy                 1/1     Running   0          ...
# mcp-git-xxx-yyy                   1/1     Running   0          ...
# mcp-searxng-xxx-yyy               1/1     Running   0          ...
# mcp-sqlite-xxx-yyy                1/1     Running   0          ...
```

### 2. Manueller stdio Test (optional)

```bash
# Teste mcp-filesystem
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}' | kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace

# Teste mcp-searxng
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}' | kubectl exec -i deployment/mcp-searxng -- python3 /app/mcp-searxng-server.py
```

Erwartete Antwort: JSON mit `"result":{"tools":[...]}`

### 3. Test in deinem AI-Tool

**Beispiel-Prompts:**

```
🔍 "Search the web for the latest Kubernetes 1.30 features"
   → Nutzt mcp-searxng

📁 "List all Go files in the pkg/ directory"
   → Nutzt mcp-filesystem

🌐 "Fetch the latest release info from https://api.github.com/repos/kubernetes/kubernetes/releases/latest"
   → Nutzt mcp-fetch

🔧 "Show git status of the current repository"
   → Nutzt mcp-git

💾 "Query the database for all users with role='admin'"
   → Nutzt mcp-sqlite
```

---

## 🛠️ Troubleshooting

### Problem: "kubectl command not found"

**Lösung:** Stelle sicher, dass kubectl im PATH ist:
```bash
which kubectl
# Falls nicht gefunden:
sudo snap install kubectl --classic
# Oder via package manager
```

### Problem: "Error: dial tcp: connection refused"

**Lösung:** kubeconfig aktualisieren:
```bash
ssh <user>@<CONTROL_PLANE_IP> 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<CONTROL_PLANE_IP>/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

kubectl get nodes  # Sollte jetzt funktionieren
```

### Problem: "Pod not found" oder "ImagePullBackOff"

**Prüfe Pod Status:**
```bash
kubectl get pods -l fluxibri.ai/component=mcp
kubectl describe pod <pod-name>
```

**Häufige Ursachen:**
- Registry nicht erreichbar → `kubectl logs <pod-name>`
- Node hat keine registries.yaml → Kontaktiere Cluster-Admin

### Problem: MCP Server antwortet nicht / Timeout

**Prüfe Logs:**
```bash
kubectl logs -f deployment/mcp-searxng
kubectl logs -f deployment/mcp-filesystem
```

**Häufige Ursachen:**
- SearXNG Service down (für mcp-searxng)
- Workspace-Path falsch (für mcp-filesystem)
- Netzwerk-Policies blockieren (prüfe mit `kubectl get networkpolicies`)

### Problem: "stdin keepalive" Error bei manuellem Test

**Das ist normal!** MCP Server benötigen persistente stdin-Verbindung. Bei manuellem Test mit `echo | kubectl exec` bricht die Pipe vorzeitig ab.

**Lösung:** Teste im echten AI-Tool (Copilot/Cline/Cursor) - diese halten stdin offen.

---

## 📚 Weiterführende Dokumentation

- **MCP Protocol:** https://spec.modelcontextprotocol.io/
- **Fluxibri Architecture:** `/home/<user>/fluxibri_core/AGENTS.md`
- **Build Guide:** `/home/<user>/fluxibri_core/docs/2_how-to/build/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md`
- **Cluster State:** `/home/<user>/fluxibri_core/deploy/k3s/CLUSTER_STATE.md`

---

## 🔄 Updates & Maintenance

### Server neu starten

```bash
kubectl rollout restart deployment/mcp-filesystem
kubectl rollout restart deployment/mcp-searxng
# etc.
```

### Neue Version deployen

```bash
cd /home/<user>/fluxibri_core/deploy/k3s
make mcp-deploy  # Deploy alle MCP Server
```

### Logs verfolgen

```bash
kubectl logs -f -l fluxibri.ai/component=mcp --max-log-requests=10
```

---

## 🤝 Support

Bei Problemen:
1. Prüfe Cluster Status: `kubectl get pods -A`
2. Prüfe MCP Server Logs: `kubectl logs deployment/mcp-<server-name>`
3. Dokumentation: `/home/<user>/fluxibri_core/docs/`
4. Kontaktiere Team: #fluxibri-support

**Letzte Aktualisierung:** 2026-01-09
**Cluster Version:** K3s v1.28+
**MCP Server Status:** ✅ Production-ready (5 Server multi-arch deployed)
