# Fluxibri Backlog - Blocker & Issues

> Aktualisiert: 2026-03-15

---

## 🔴 Kritische Blocker

### 1. LiteLLM "No connected db" - Service nicht funktionsfähig

**Status:** 🟡 Partial gelöst (allow_requests_on_db_unavailable)

**Symptom:**
```
{"error":{"message":"No connected db.","type":"no_db_connection","param":null,"code":400}}
```

**Ursache:**
- Keine DATABASE_URL in litellm-Deplyoment konfiguriert
- Secret `litellm-database-url` enthält nur Placeholder

**Versuchte Lösungen:**
1. ✅ ConfigMap-Option `allow_requests_on_db_unavailable: true` - reduziert Fehler, aber Requests hängen
2. ❌ SQLite inline - OOM-Killed (nicht genug Memory)
3. ❌ external-DB erfordert PostgreSQL-Setup

**Nächste Schritte:**
- [ ] PostgreSQL-Deployment aufsetzen (z.B. mit CrunchyData oder Cloud SQL)
- [ ] ODER: LiteLLM direkt ohne Proxy nutzen (direkt auf llama-box-api-* zugreifen)

---

### 2. Service-Label-Fehlanpassung - Keine Endpoints

**Status:** 🔴 Kritisch

**Symptom:**
```bash
$ kubectl get endpoints -n llama-box-system | rg llama-box-api
llama-box-api                 <none>                                                                   55d
llama-box-api-distributed     <none>                                                                   49d
```

**Ursache:**
| Service | Erwarteter Selector | Tatsächliche Pod-Labels |
|---------|-------------------|----------------------|
| `llama-box-api` | `app=llama-box, component=distributed-server` | `app=llama-box, component=worker` |
| `llama-box-api-distributed` | `app=llama-box, component=distributed-server` | Nicht gefunden |

**Betroffene Deployments:**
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

## ✅ Erledigte Tasks (2026-03-15)

- [x] E2E-Ingest-Benchmark erstellt (`scripts/bench/e2e_ingest_benchmark.py`)
- [x] LLM-Benchmark konsolidiert (`scripts/bench/llm_inference_benchmark.py`)
- [x] Veraltete Skripte archiviert (7 Dateien → `docs/7_archive/scripts/`)
- [x] Makefile-Benchmark-Targets aktualisiert
- [x] Dokumentation aktualisiert (`docs/7_archive/scripts/README.md`)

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
