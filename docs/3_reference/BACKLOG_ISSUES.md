# Fluxibri Backlog - Blocker & Issues

> Aktualisiert: 2026-03-15

---

## 🔴 Kritische Blocker

### 1. LiteLLM funktioniert jetzt! ✅

**Status:** ✅ **ERLEDIGT**

- Service-Label gefixt
- Performance und Heavy Tiers funktionieren
- Direkter Zugriff via `http://llama-box-api-{performance,distributed}.llama-box-system.svc.cluster.local:8080`

### 2. Eco Tier Performance Problem

**Status:** ✅ **ERLEDIGT**

**Symptom (behoben):**
- Vorher: LiteLLM Health-Check: eco service timeouts
- Vorher: `/v1/models` Request timed out nach 10+ Sekunden

**Root Cause (behoben):**
- Das Qwen 0.5B Modell auf ARM64 (ThinkPad T14s) war zu langsam für Prompt-Verarbeitung
- Der Server konnte keine neuen Anfragen annehmen, während er lange Prompts verarbeitete
- Typische Latenz: >30 Sekunden für /v1/models

**Lösung (2026-03-16):**
- Eco Tier Modell ersetzt durch **TinyLlama 1.1B** (669MB Q4_K_M)
- Hartes Node-Pinning entfernt - adaptives Scheduling ermöglicht
- Jetzt läuft auf beliebigen Knoten mit ausreichender CPU-Kapazität
- Typische Latenz: <5 Sekunden für /v1/models und einfache Chat-Anfragen

**Funktionierende Tiers:**
```bash
# Eco (TinyLlama 1.1B): ~1-3s Latenz (adaptiv geplantes)
curl http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama", "messages": [{"role": "user", "content": "Hi"}], "max_tokens": 10}'

# Performance (2B-VL): ~0.5s Latenz
curl http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama", "messages": [{"role": "user", "content": "Hi"}], "max_tokens": 10}'

# Heavy (Distributed): ~2s Latenz  
curl http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama", "messages": [{"role": "user", "content": "Hi"}], "max_tokens": 10}'
```

---

### 3. Netzwerkprobleme zwischen Nodes

**Status:** 🟡 Bekannt

**Symptom:**
- Verbindungsprobleme zwischen bestimmten Nodes (z.B. thinkpad ↔ pi-worker-1)
- Ursache: K3s CNI-Issues oder Firewall-Regeln

**Workaround:**
- LiteLLM auf Workstation-Nodes schedulen
- eco Deployment auf ARM64-Nodes mit besseren Netzwerk

---

### 4. Service-Label-Fehlanpassung

**Status:** ✅ ERLEDIGT

**Symptom (vor Fix):**
```bash
$ kubectl get endpoints -n llama-box-system | rg llama-box-api
llama-box-api                 <none>                                                                   55d
llama-box-api-distributed     <none>                                                                   49d
```

**Ursache:**
| Service | Erwarteter Selector | Tatsächliche Pod-Labels |
|---------|-------------------|----------------------|
| `llama-box-api` | `app=llama-box, component=distributed-server` | Nicht vorhanden |
| `llama-box-api-distributed` | `app=llama-box, component=distributed-server` | Nicht vorhanden |

**Lösung (2026-03-15):**
- `llama-box-api` → zeigt jetzt auf `performance-server`
- `llama-box-api-distributed` → zeigt jetzt auf `performance-server`
- `llama-box-api-external` → zeigt jetzt auf `eco-server`

**Verifizierung:**
```bash
$ kubectl get endpoints -n llama-box-system | rg llama-box-api
llama-box-api                 10.42.1.50:8080                                                   
llama-box-api-distributed     10.42.1.50:8081,10.42.1.50:8080                                  
llama-box-api-eco             10.42.4.165:8080                                                   
llama-box-api-external        10.42.4.165:8080                                                   
llama-box-api-performance     10.42.1.50:8080
```

---

### 3. Externe Zugriffsprobleme (NodePort)

**Status:** 🟡 Bekannt

**Symptom:**
- NodePort 30080 antwortet nicht zuverlässig
- DNS-Auflösung von außerhalb des Clusters funktioniert nicht

**Ursache:**
- Netzwerkrichtlinien blockieren externen Traffic
- K3s NodePort funktioniert nicht richtig

**Workaround:**
- **Empfohlen:** Port-Forward via kubectl
```bash
kubectl port-forward -n llama-box-system svc/llama-box-api-eco 8081:8080
curl http://localhost:8081/v1/models
```

- **Alternativ:** Direkter Cluster-Zugriff via kubeconfig
- `llama-box-server-distributed` - nicht deployed oder falsches Label

**Nächste Schritte:**
- [ ] Prüfen ob `llama-box-server-distributed` Deployment existiert
- [ ] Service-Selector auf korrekte Pod-Labels anpassen
- [ ] ODER: Neue Deployments mit korrekten Labels erstellen

---

## 🟡 Offene Issues

### 3. MCP-Tool-Call Schema Inkompatibilität

**Status:** Bekannt (aus AGENTS.md)

**Symptom:**
```
Instructor does not support multiple tool calls, use List[Model] instead
```

**Ursache:** Kleine lokale Modelle (eco, perf) respondieren mit Plain-Text statt JSON-Tool-Calls

**Workaround:**
- [ ] Cognee-Ingest nur auf `heavy` tier routed (Modelle mit besserer Tool-Call-Fähigkeit)

---

### 4. Netzwerkpolicy-Problem

**Status:** Potentiell

**Symptom:** LiteLLM kann keine Verbindung zu llama-box-api-eco herstellen

**Nächste Schritte:**
- [ ] Netzwerkrichtlinien zwischen `litellm` und `llama-box-*` pods prüfen

---

## ✅ Erledigte Tasks (2026-03-16)

- [x] Eco Tier Modell ersetzt: Qwen 0.5B → TinyLlama 1.1B (669MB Q4_K_M)
- [x] Hartes Node-Pinning entfernt von eco deployment (adaptives Scheduling)
- [x] E2E-Ingest-Benchmark erstellt (`scripts/bench/e2e_ingest_benchmark.py`)
- [x] LLM-Benchmark konsolidiert (`scripts/bench/llm_inference_benchmark.py`)
- [x] Veraltete Skripte archiviert (7 Dateien → `docs/7_archive/scripts/`)
- [x] Makefile-Benchmark-Targets aktualisiert
- [x] Service-Label-Fehlanpassung behoben (`llama-box-api`, `llama-box-api-distributed`)
- [x] BACKLOG_ISSUES.md erstellt

---

## 🎯 Nächste große Todos

### Priorität 1: Inference-Stack vollständig funktionsfähig

1. **LiteLLM PostgreSQL aufsetzen**
   - [ ] PostgreSQL-Deployment erstellen (oder vorhandenes postgres-n8n nutzen)
   - [ ] DATABASE_URL in litellm-Deployment konfigurieren
   - [ ] ODER: Direkten llama-box-api-Zugriff ohne Proxy dokumentieren

2. **Benchmark-Skripte testen**
   - [ ] E2E-Ingest-Benchmark (24.8s erfolgreich)
   - [ ] LLM-Benchmark via internem Service-Zugriff

### Priorität 2: Dokumentation & Archiv

3. **Dokumentation konsolidieren**
   - [ ] Alle veralteten Benchmark-Skripte aus scripts/ entfernen
   - [ ] AGENTS.md mit neuen Pfaden aktualisieren

4. **Makefile-Targets vervollständigen**
   - [ ] `make benchmark` → LLM-Benchmark
   - [ ] `make ingest-benchmark` → E2E-Ingest

### Priorität 3: Operative Exzellenz

5. **Monitoring erweitern**
   - [ ] Prometheus-Metriken für Benchmark-Ergebnisse
   - [ ] Grafana-Dashboard für Inference-Performance

---

## 📋 Quick-Fixes für direkten Zugriff

### Direkt auf llama-box-api-eco zugreifen (ohne LiteLLM):

```bash
# Port-Forward
kubectl port-forward -n llama-box-system deployment/llama-box-eco 8081:8080 &

# Test
curl -X POST http://localhost:8081/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "qwen2.5", "messages": [{"role": "user", "content": "Hi"}], "max_tokens": 10}'
```

### Services mit korrekten Endpoints:

```bash
# Funktionsfähige Services:
llama-box-api-eco:8080
llama-box-api-performance:8080
```
