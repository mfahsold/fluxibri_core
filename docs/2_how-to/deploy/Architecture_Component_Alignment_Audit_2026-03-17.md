---
title: "Architecture & Component Alignment Audit"
summary: "Systematische Architektur-Dokumentation und Abstimmungspruefung der technischen Komponenten (Stand 2026-03-17)."
updated: 2026-03-17
---

# Architecture & Component Alignment Audit (2026-03-17)

## Ziel

Dieses Dokument erfasst die aktuelle Zielarchitektur, die technischen Kernkomponenten und eine umfangreiche Abstimmungspruefung zwischen:

- Routing/Inference: LiteLLM, vLLM, llama-box tiers
- Ingest-Pipeline: ingest-watcher, docling, embedding-server, cognee
- Netzwerk/Security: NetworkPolicies und Service-Endpunkte
- Betriebsfaehigkeit: Scheduling, Scale-to-zero, Health-Probes, Fallback-Strategien

## Methodik und Evidenz

Audit-Grundlage:

- Statische Konfigurationen in:
  - deploy/k3s/llama-box/litellm.yaml
  - deploy/k3s/llama-box/vllm-server.yaml
  - deploy/k3s/llama-box/netpol-litellm-allow.yaml
  - deploy/k3s/llama-box/vllm-networkpolicy.yaml
  - deploy/k3s/core/cognee/resources/ingest-watcher.yaml
  - deploy/k3s/core/cognee/resources/embedding-server.yaml
- Laufzeitstatus im Cluster via kubectl (Deployments, Services, Endpoints, Events, Node-Allocation)
- Laufzeitfehler aus run-scoped ingest-watcher Logs

## Architekturuebersicht (Ist)

```text
Open WebUI Upload
  -> ingest-watcher (default)
      -> autoscale up: docling + embedding-server
      -> docling parse
      -> embedding preflight + embeddings
      -> cognee add
      -> cognify via LiteLLM model openai/cognify
           -> vLLM (llama-box-system)

LiteLLM (llama-box-system)
  - eco/perf/heavy aliases (llama-box APIs)
  - cognify/openai/cognify alias -> vLLM Qwen3-8B
  - fallback disabled for cognify aliases
```

## Komponenteninventar

| Komponente | Namespace | Rolle | Ist-Status | Wichtige Konfig-Quelle |
|---|---|---|---|---|
| litellm | llama-box-system | Router/Policy/Model-Aliasing | Ready 1/1 | deploy/k3s/llama-box/litellm.yaml |
| vllm-server | llama-box-system | Tool-calling Runtime (Qwen3-8B) | Ready 1/1 | deploy/k3s/llama-box/vllm-server.yaml |
| ingest-watcher | default | Orchestrator fuer ingest + autoscale | Ready 1/1 | deploy/k3s/core/cognee/resources/ingest-watcher.yaml |
| docling | default | Layout-/Text-Parsing | Scale-to-zero (0/0 idle) | deploy/k3s/core/cognee/resources/docling-deployment.yaml |
| embedding-server | default | Embedding API (OpenAI-kompatibel) | Scale-to-zero (0/0 idle) | deploy/k3s/core/cognee/resources/embedding-server.yaml |
| cognee-mcp | default | GraphRAG Backend | Ready 1/1 | deploy/k3s/core/cognee/resources/cognee-mcp.yaml |

## Alignment-Check (umfangreich)

### 1. Routing-Alignment: LiteLLM -> vLLM fuer Cognify

Bewertung: PASS

- model_name openai/cognify und cognify sind explizit auf vLLM geroutet.
- Fallback fuer cognify aliases ist explizit leer.
- Tool-calling relevante Parameter sind gesetzt (parallel_tool_calls false, stream false, qwen3 parser auf vLLM).

### 2. Netzwerk-Alignment

Bewertung: PASS

- litellm egress zu vllm:8000 vorhanden.
- vllm ingress von litellm:8000 vorhanden.
- ingest-watcher egress zu llama-box-system:4000 vorhanden (ingest-watcher-allow).
- default-deny-all wird durch spezifische Policies korrekt ergaenzt.

### 3. Ingest-Health-Gating Alignment

Bewertung: PASS (nach letzter Korrektur)

- COGNIFY_HEALTH_URL zeigt auf litellm health endpoint.
- Health-Gate bewertet Reachability robust (4xx nicht als Ausfall), damit kein false circuit open durch auth-protected health.
- run-cognee call isolation ist aktiv.

### 4. Scale-to-zero / Scheduling Alignment

Bewertung: PASS (verifiziert)

- Verifikation ueber Canary `canary_embedfix_1773739269.txt`:
  - embedding scale-up erfolgreich,
  - stage `embedding_contract_ok` erreicht,
  - terminal status `ingested`.
- Runtime-Timeout wurde auf 600s angehoben (`DEV_AUTOSCALE_SCALEUP_TIMEOUT_S`), wodurch dependency-starts innerhalb des ingest-Pfads stabiler abgefangen werden.

### 5. Embedding & LanceDB Schema Alignment

Bewertung: PASS (nach Schema-Guard-Deployment 2026-03-17)

- LanceDB Dimension-Mismatch gerepariert: Tafel-Schema war [3072] (Pre-March-14 LiteLLMEmbeddingEngine default), jetzt [1024] via env EMBEDDING_DIMENSIONS
- Guard-Funktion `ensure_lancedb_schema_alignment()` deployed in ingest-watcher:
  - Detektiert Dimension-Mismatch via Regex auf Arrow-Schema-String
  - Quarantiniert stale Datenbanken auto
  - Erstellt neue Tafel mit korrektem Schema im ersten Ingest-Durchlauf
- Verifikation: Canary `canary_lancedbfix3_1773743182.txt` post-guard → Lance tables [1024] dimension ✅

### 6. Runtime Supply-Chain Alignment (vLLM)

Bewertung: PARTIAL

- vLLM ist funktionsfaehig und stabil.
- Deployment referenziert jedoch weiterhin einen upstream Tag statt lokale Registry + Digest-Pinning.
- Fuer reproduzierbare Rollouts ist Digest-Pinning auf das intern gespiegelte Image vorzuziehen.

## Findings (priorisiert)

### Hoch (Aktiv)

1. **vLLM Context Window Limit (NEW - 2026-03-17)**
   - Symptom: `ContextWindowExceededError: 5138 tokens > 4096 max` bei Cognify mit mittellangen Dokumenten
   - Root Cause: Hardcoded `--max-model-len 4096` in vllm-server.yaml (Qwen3-8B-Instruct)
   - Wirkung: Graph-Pfad blockiert bei >2500-wort-Dokumenten; Vector-Pfad kann aber noch teiltätigkeit leisten
   - Optionen: (A) max-model-len auf 8192/16384 erhöhen, (B) Context-Fenster-Fallback in LiteLLM, (C) Text-Reduktion in cognify
   - Status: Identifiziert, Remediation pending

### Mittel (Gelöst)

2. **Lance Vector Dimension Mismatch (✅ RESOLVED 2026-03-17)**
   - Root Cause: LanceDB Tables mit [3072]-Dimension (LiteLLMEmbeddingEngine pre-March-14 default), aber EMBEDDING_DIMENSIONS=1024 seit March 14
   - Manifestation: merge_insert Panic in DataFusion async spill (`merge_insert.rs:1348`)
   - Fix: Schema-Guard `ensure_lancedb_schema_alignment()` deployed → detectet Mismatch, quarantiniert alte DB, recreatete neue Schema mit [1024]
   - Verification: Canary `canary_lancedbfix3_1773743182.txt` post-guard → Lance tables [1024] ✅

3. embedding-server Laufzeitinstallation (pip install bei Start)
   - Erhoeht Startzeit/Jitter und macht Readiness von externen Faktoren abhaengig.
   - Kurzfristig beherrscht, strukturell weiterhin ein Robustheitsrisiko.

4. vLLM noch nicht per local registry digest gepinnt
   - Erhoeht Drift-Risiko bei Pull/Tag-Aenderungen.

### Niedrig

5. Monitoring- und Audit-Dokumentation muessen mit jedem Canary-Lauf synchron gehalten werden
   - Ist jetzt aktualisiert (2026-03-17); sollte aber als fester Betriebsablauf bleiben.

## Empfohlene Massnahmen (in Reihenfolge)

1. **vLLM max-model-len erhoehen (PRIORITY 1)**
   - Erhoehen auf 8192 oder 16384 in `/deploy/k3s/llama-box/vllm-server.yaml` line 106
   - Teste mit canary, die >2500-wort-PDF ladet
   - RAM-Verbrauch Monitor auf fluxibriserver (derzeit 32GB node, capacity fuer +4-8GB KV-cache bei 8K context)
   - Optional: Fallback-Routing zu smaller modellen implementieren statt global limit erhoehen

2. **Embedding image hardening (PRIORITY 2)**
   - Multi-stage Build mit vorinstallierten Dependencies (torch, transformers, sentence-transformers)
   - Keine Laufzeit-pip-Installationen
   - Persistenter Model-Cache (PVC)

3. **vLLM Supply-Chain hardening (PRIORITY 3)**
   - Umstellen auf interne Registry + Digest-Pin
   - Dokumentiertes Rollout-Verfahren fuer Runtime-Upgrades

## Zielbild fuer "ideal abgestimmt"

Die Komponenten gelten als ideal abgestimmt, wenn alle Punkte erfuellt sind:

- ingest canary endet reproduzierbar in terminal completed (nicht degradiert)
- Keine init-timeouts durch dependency scale-up
- embedding-server startet deterministisch < Scale-up Timeout
- vLLM/LiteLLM Route ist stabil, Cognify-Kontext reicht fuer typische Dokumente (~5K tokens)
- Alle produktiven Images sind intern gespiegelt und digest-gepinnt
- Monitoring- und Architektur-Doku entsprechen dem laufenden Ist-Zustand

## Audit-Fazit

**Gesamtbewertung: WEITGEHEND ABGESTIMMT → OPTIMAL (nach vLLM Context Fix)**

### Starke Punkte
- Routing (LiteLLM → vLLM) stabil und explizit konfiguriert
- Netzwerk-Paths (NetPolicies) korrekt aligned
- Cognify-Health-Gating funktioniert und verhindert false circuit-opens
- vLLM-Laufzeit stabil, knuepft korrekte Qwen3-8B instanz auf
- embedding scale-up Verifikation end-to-end erfolgreich (canary_embedfix_1773739269.txt)
- **Lance Vector Dimension Mismatch aufgelöst (2026-03-17)** via Schema-Guard → graph path kein IO-blocker mehr

### Restrisiken (Priorität)
- (P1) vLLM max-model-len=4096 ist Bottleneck fuer mittellange Dokumente → Erhoehung auf 8K/16K pending
- (P2) embedding-server Container-Startverhalten noch nicht maximal deterministisch (runtime pip install)
- (P3) Supply-Chain noch nicht vollstaendig digest-gepinnt

### Architektur-Status
Die Architektur ist operativ **deutlich stabiler** als vor 2026-03-17. Lance IO-Fehlerklasse ist eliminiert (Guard deployed und verifiziert). Einzige aktuelle Blockade ist vLLM Context-Limit bei cognify, welche durch einfachen Parameter-Anpassung behoben werden kann.

**Nächster Schritt (Priority 1):** vLLM max-model-len erhöhen → validates vollständige end-to-end graph completion ohne Degradation.
