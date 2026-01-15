---
title: "MCP Server Deployment Status"
summary: "Aktueller Stand der MCP Server Infrastruktur (2026-01-09)"
updated: 2026-01-09
---

# MCP Server Deployment Status

**Stand:** 2026-01-09 12:52 UTC
**Cluster:** Fluxibri K3s (8 nodes, <CONTROL_PLANE_IP>)

---

## ✅ Erfolgreich Deployed

| Server | Pods | Status | Tools | Arch Support |
|--------|------|--------|-------|--------------|
| **mcp-fetch** | 3/3 Running | ✅ Production | HTTP GET/POST/HEAD | amd64 + arm64 |
| **mcp-git** | 2/2 Running | ✅ Production | clone, status, log, commit | amd64 + arm64 |
| **mcp-searxng** | 2/2 Running | ✅ Production | web_search, search_health | amd64 + arm64 |
| **mcp-router** | 2/2 Running | ✅ Production | Stdio proxy | amd64 + arm64 |
| **mcp-sqlite** | 1/1 Running | ✅ Production | query, backup, schema | amd64 + arm64 |

**Gesamt:** 10/11 Pods Running (91%)

---

## ⚠️ Bekannte Einschränkungen

### 1. mcp-filesystem (1/2 Pods)

**Status:** 1 Pod Running (pi-worker-1), 1 Pod ContainerCreating (esprimo-q958)

**Problem:** Pod auf Node `codeai-esprimo-q958` kann nicht starten:
```
Warning  FailedMount  MountVolume.SetUp failed for volume "workspace" :
hostPath type check failed: /home/codeai/fluxibri_core is not a directory
```

**Ursache:** mcp-filesystem benötigt lokales Workspace-Volume (`/home/codeai/fluxibri_core`), das auf esprimo-q958 nicht existiert.

**Lösungen:**
- **Option A:** Toleriere 1/2 Pods (pi-worker-1 funktioniert)
- **Option B:** Erstelle `/home/codeai/fluxibri_core` auf esprimo-q958
- **Option C:** Ändere Deployment auf ReadWriteMany PVC (NFS-backed)

**Workaround:** Devs nutzen mcp-filesystem Pod auf pi-worker-1 (funktioniert einwandfrei)

### 2. stdin keepalive bei manuellem Test

**Status:** Technisch irrelevant

**Symptom:** Bei manuellem stdio Test (`echo | kubectl exec`) bricht Verbindung ab mit `ClosedResourceError`.

**Erklärung:** MCP Server benötigen persistente stdin-Verbindung. Bei `echo | kubectl exec` schließt die Shell stdin nach EOF → Server beendet sich.

**Lösung:** In echten AI Tools (Copilot, Claude, Cursor) kein Problem, da diese stdin offen halten.

---

## 🚀 Nutzung für Entwickler

### Quick Start

1. **Kubeconfig prüfen:**
   ```bash
   kubectl get nodes  # 8 nodes Ready
   ```

2. **MCP Status prüfen:**
   ```bash
   kubectl get pods -l 'app in (mcp-fetch,mcp-git,mcp-searxng,mcp-router,mcp-sqlite)'
   ```

3. **AI-Tool konfigurieren:**
   - **Cline:** `/home/codeai/fluxibri_core/examples/cline_mcp_settings.json`
   - **Cursor:** `/home/codeai/fluxibri_core/examples/cursor-mcp-config.json`
   - **Copilot:** Siehe [MCP_Developer_Setup.md](./MCP_Developer_Setup.md)

4. **Testen:**
   ```
   Prompt: "Search the web for Kubernetes 1.30 new features"
   → Nutzt mcp-searxng
   ```

### Vollständige Anleitung

📖 **[MCP Developer Setup Guide](./MCP_Developer_Setup.md)**

---

## 🔧 Maintenance

### Pods neu starten

```bash
kubectl rollout restart deployment/mcp-searxng
kubectl rollout restart deployment/mcp-fetch
kubectl rollout restart deployment/mcp-git
```

### Logs prüfen

```bash
kubectl logs -f deployment/mcp-searxng
kubectl logs -f -l 'app in (mcp-fetch,mcp-git)'
```

### Registry Status

```bash
# Registries.yaml deployed auf allen Nodes
# Node .12, .15, .16, .17, .37, .157, .237 ✓
# k3s/k3s-agent services restarted ✓
```

---

## 📊 Build Status

### Multi-Arch Images

Alle MCP Server sind als multi-arch Images (linux/amd64 + linux/arm64) gebaut und in Registry verfügbar:

```bash
registry.registry.svc.cluster.local:5000/fluxibri/mcp-filesystem:latest  ✓
registry.registry.svc.cluster.local:5000/fluxibri/mcp-fetch:latest       ✓
registry.registry.svc.cluster.local:5000/fluxibri/mcp-git:latest         ✓
registry.registry.svc.cluster.local:5000/fluxibri/mcp-searxng:latest     ✓
```

**Builder:** fluxibri-builder (BuildKit mit TLS + registries.yaml)

**Build Command:**
```bash
cd /home/codeai/fluxibri_core/deploy/k3s
make mcp-build  # Baut alle Server multi-arch
```

---

## 🎯 Nächste Schritte

### Kurzfristig (optional)

- [ ] mcp-filesystem auf esprimo-q958 fixen (Workspace-Verzeichnis anlegen)
- [ ] Health Check Metrics nach Prometheus exportieren
- [ ] MCP Router Logs reduzieren (derzeit sehr verbose)

### Langfristig

- [ ] MCP Gateway HTTP (für Browser-basierte Clients)
- [ ] MCP Puppeteer fixen (stdin keepalive issue)
- [ ] MCP Server für LanceDB, Weaviate (Vector Search)
- [ ] MCP Observability Dashboard (Grafana)

---

## 📚 Dokumentation

- **Setup Guide:** [MCP_Developer_Setup.md](./MCP_Developer_Setup.md)
- **Architecture:** [/home/codeai/fluxibri_core/AGENTS.md](../../../AGENTS.md)
- **Build Guide:** [DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md](../build/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md)
- **Cluster State:** [/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md)

---

## 🤝 Support

Bei Fragen/Problemen:
1. Prüfe Logs: `kubectl logs deployment/mcp-<server>`
2. Prüfe Events: `kubectl describe pod <pod-name>`
3. Konsultiere [MCP_Developer_Setup.md](./MCP_Developer_Setup.md)
4. Kontakt: #fluxibri-support

---

**Deployment erfolgreich!** 🎉
Devs können jetzt alle 5 MCP Server nutzen (fetch, git, searxng, router, sqlite).
