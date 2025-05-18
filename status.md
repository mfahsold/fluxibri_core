Technische Projektdokumentation
Teil 1 – Architektur-Überblick & Runtime-Topologie
Ziel dieses Abschnitts: Alle laufzeitrelevanten Bausteine, ihre Ports, Datenflüsse, Heart-Beat-Flags und Metrik-Endpoints präzise beschreiben. Dadurch kann jede/r Entwickler:in das System fehlerfrei booten, nachvollziehen und erweitern.

1. Gesamtbild (Layer-Schnitt)
php-template
Kopieren
Bearbeiten
┌──────────────┐     jobs_ctx      ┌─────────────────────┐
│   Client /   │ ────────────────▶ │  Context-Builder    │
│   Orchestr.  │                  │   worker.ctx        │
└──────────────┘                   │  (faiss + compress) │
        ▲                          └─────────┬───────────┘
        │ answers:<jid>                      │jobs_small
        │                                    ▼
┌──────────────┐                  ┌─────────────────────┐
│ user / tests │                  │  Small-LLM-Worker   │
└──────────────┘                  │   worker.small      │
        ▲                          │  (Phi-3 + math)    │
        │ answers:<jid>            └─────────┬──────────┘
        │                                    │jobs_big
        │                                    ▼
                                   ┌─────────────────────┐
                                   │  Big-LLM-Worker     │
                                   │   worker.big        │
                                   │  (Mistral-7B)       │
                                   └─────────┬───────────┘
                                             │answers:<jid>
                                             ▼
                                     ┌──────────────────┐
                                     │  Redis 6.*       │
                                     │  (PubSub + KV)   │
                                     └──────────────────┘
Job-Fanout: Jeder Worker lauscht auf einem Channel, verarbeitet die JSON-Payload und pushed/publisht weiter.

Synchronisierung:

Heart-Beat-Keys llm:worker_<slug>:ready live in Redis (TTL ≈ 300 s).

Das Flag llm:ctx:index_loaded signalisiert, dass der FAISS-Index einmalig im Speicher ist.

2. Prozess-Inventar & Ports
Dienst	Typ	Port	PID-File	Prometheus
Redis	redis-server	6379	.pids/redis.pid	–
Phi-3-Mini (llama-cpp-server)	REST/LLM-Server	8002	.pids/phi3.pid	–
Mistral-7B (llama-cpp-server)	REST/LLM-Server	8001	.pids/mistral.pid	–
worker.context_builder	Python worker	–	.pids/worker_ctx.pid	9190
worker.small_llm	Python worker	–	.pids/worker_small.pid	9200
worker.big_llm	Python worker	–	.pids/worker_big.pid	9201
orchestrator.main	FastAPI / gRPC	9000 (intern)	.pids/orchestrator.pid	9199 (health)
stream_logs.sh	Bash tail-daemon	–	.pids/stream_logs.pid	–

Alle Ports konfigurierbar über config.yml.

3. Redis-Namespaces & Schemas
Key / Channel	Typ	Inhalt / Beispiel
llm:jobs_ctx	Pub	{"id":"42","prompt":"…"}
llm:jobs_small	Pub	dito – Prompt inklusive Kompression
llm:jobs_big	Pub	dito – Prompt inkl. Draft
llm:answers:<jid>	KV	{"id":"42","content":"…"}
llm:worker_<slug>:ready	KV	"1" ( TTL = 300 s )
llm:ctx:index_loaded	KV	"1" sobald FAISS in RAM

4. Lebenszyklus-Scripts
Script	Zweck	Kern-Logik
scripts/run_all.sh	End-2-End-Bootstrap, flock-geschützt	① Redis→ ② Modell-Server → ③ Index-Builder (one-shot) → ④ Worker → ⑤ Orchestrator + Log-Streamer
scripts/stop_all.sh	Graceful Shutdown	TERM alle bekannten PIDs → nach Timeout KILL
scripts/smoke_stack.sh	Thin E2E-Sanity-Test	Health-Checks + 2 Minimal-Prompts
scripts/stream_logs.sh	Farbiges tail -F auf alle Logfiles	nutzt optional inotify, sonst Polling

5. Kontext-RAG-Pfad (Index → Retriever → Compressor)
Index-Builder worker/context_builder/index_builder.py

Embedding mit MiniLM (sentence-transformers)

faiss.index + meta.jsonl landen unter .cb_index/.

Nach erfolgreichem Schreiben:

redis
Kopieren
Bearbeiten
SET llm:ctx:index_loaded 1 EX 86400   # (24 h)
Retriever (lazy Singleton)

Hängt sich einmalig an den in-RAM-Index; Thread-safe durch Locks.

TokenCompressor

Komprimiert Top-K-Snippets via Phi-3 oder Fallback-Heuristik.

Byte-Obergrenze per CFG.ctx_limit_bytes (Default 4096 B).

6. Logging & Observability
Format: [ISO-Zeit] LEVEL Logger: Message (Farbig in Console via colorlog).

Rotation: 5 × 5 MiB pro Worker (siehe logging.yml).

Prometheus Counter:

arduino
Kopieren
Bearbeiten
llm_jobs_total{worker="small"} 123
wird bei jedem erfolgreich geschriebenen Prompt erhöht.

Fortsetzung folgt in Teil 2 („Quellcode-Organisation & Build-Pipelines“).






Du:
Weiter mit Teil 2


ChatGPT:
**Technische Projektdokumentation – Teil 2
Quellcode-Organisation, Build-Pipelines & Entwicklungs-Workflows**

Ziel dieses Abschnitts: Verzeichnis-Struktur, Modul-Layout, Abhängigkeiten und Build-/Test-Prozesse so klar beschreiben, dass neue Entwickler:innen ohne Einarbeitungs-Hürden Patches anlegen, l testen und paketieren können.

1. Repository-Struktur (Top-Level)
text
Kopieren
Bearbeiten
llama_local/               # Projekt-Root
├─ api_clients/            # kleine, wiederverwendbare Servicelayer
│  └─ redis_helper.py
│
├─ orchestrator/           # FastAPI-Service (Routing, RPC, UI-Stub)
│  ├─ main.py              # entry-point  (python -m orchestrator.main)
│  ├─ settings.py          # lädt config.yml in CFG (pydantic-settings)
│  └─ health.py            # liveness / readiness
│
├─ worker/                 # **drei** Worker-Familien + Shared libs
│  ├─ big_llm/             # Mistral-Anbindung
│  │  ├─ worker.py
│  │  └─ prompts.py        # nur System-Prompt (Fokus)
│  ├─ small_llm/           # Phi-3-Entwürfe + Math-Shortcut
│  │  ├─ worker.py
│  │  └─ prompts.py
│  └─ context_builder/     # Retriever + Kompressor (Self-RAG)
│     ├─ worker.py
│     ├─ retriever.py
│     ├─ compressor.py
│     └─ index_builder.py  # one-shot / batch-Job
│
├─ scripts/                # Bash-Utilities (run_all, smoke_stack, …)
│
├─ models/                 # *.gguf Llama-Modelle (git-ignored / LFS)
│
├─ .cb_index/              # FAISS-Index + Meta-Sidecars (build-Artefakt)
│
├─ logging.yml             # zentraler Log-Router
├─ config.yml              # Projekt-Konfiguration (Ports, Timeouts, …)
└─ requirements.txt
2. Python-Packaging & Import-Pfade
Namespace-Level: Das Repo selbst steht auf PYTHONPATH – keine setup.py nötig, weil ausschließliche Lokal-Ausführung.

Relative > absolute Importe – Worker nutzen from orchestrator.settings import CFG statt Umgebungs-Variablen-Overkill.

Einzige Cross-Cutting Utils

worker/prom_metrics.py – start + counter export

api_clients/redis_helper.py – komfortable JSON push/publish

3. Abhängigkeits-Management
3.1 pip/venv
bash
Kopieren
Bearbeiten
python -m venv venv
source venv/bin/activate
pip install -r requirements.txt
CPU-Only: faiss-cpu, llama-cpp-python ohne CUDA-Extras.

Entwickler-Extras (black, types-psutil) optional – keine harten Runtime-Imports.

3.2 System-Pakete (Ubuntu / Debian)
bash
Kopieren
Bearbeiten
sudo apt install build-essential pkg-config redis-server lsof \
                 inotify-tools python3-dev
4. Build- & Test-Pipelines
Stufe	Befehl	Zweck
Static Lint / Format	black --check .	Format-Gate
Unit-Tests (künftig)	pytest tests/	(Platzhalter)
Smoke E2E (lokal)	./scripts/run_all.sh & → ./scripts/smoke_stack.sh	Muss grün enden
CI (GitHub Actions)	Runner-Matrix ubuntu-latest, Python 3.10 / 3.11	todo/optional

Smoke-Script liefert Exit-Code≠0 wenn ein Check scheitert → guter CI-Gatekeeper.

5. One-Shot Jobs & Daemons
Job / Script	Wann starten?	Ergebnis
index_builder.py	manuell oder automatisch im run_all (Default)	.cb_index/faiss.index + Meta; setzt Redis-Flag
Self-RAG-Daemon (future)	optional – regelmäßige Re-Indexierung	TBA

→ run_all.sh prüft Index-Flag; falls nicht vorhanden wird der Builder aufgerufen.

6. Metriken, Logs und Debugging Quick-Ref
Aktion	Kommando
Offene Ports anzeigen	`lsof -i -P -n
Worker-Logs live verfolgen	tail -f logs/worker_*.log (oder stream_logs.sh)
Redis-Traffic sniffen	`redis-cli monitor
Prometheus-Scrape verifizieren	`curl -s localhost:9200/metrics
Ad-hoc Phi-3 Call	`curl -s localhost:8002/v1/chat/completions -d …

Nächster Abschnitt (Teil 3): Detailtiefer Blick in den Kontext-Builder (FAISS, Retriever, Kompressor, Index-Lifecycle) + Performance-Tuning-Hebel.






Du:
weiter mit Teil 3


ChatGPT:
**Technische Projektdokumentation – Teil 3
Self-RAG-Pipeline: FAISS-Index, Retriever & TokenCompressor**

Ziel: Alle Komponenten im context_builder-Subsystem nachvollziehbar dokumentieren, inkl. Datenstrukturen, Flussdiagramm, Failure-Handling & Performance-Hebel.

1. High-Level Datenfluss
text
Kopieren
Bearbeiten
              ┌─────────────┐
 User-Prompt  │ ctx-Worker  │
   (jobs_ctx) │             │
──────────────▶ 1. Retriever│─┐
              └─────────────┘ │
                               │Snippets
                               ▼
                      ┌────────────────┐
                      │TokenCompressor │  ≤4 KiB
                      └────────────────┘
                               │Verdichteter Kontext
                               ▼
                   "ctx\n\n<Prompt>" ➜ jobs_small
Retriever: ruft Top-K Snippets aus FAISS (cosine-Ähnlichkeit).

Compressor: fasst die Chunks zu max 4096 Byte zusammen (bullets / triples).

Prompt wird an small-worker veröffentlicht.

2. index_builder.py – Lebenszyklus des FAISS-Index
Schritt	Funktion	Details
🗂 1. File-Scan	_collect_files	rekursiv, ALLOWED_EXT + .cbignore-Matcher (pathspec)
📐 2. Chunking	_token_windows	Sliding-Window im Whitespace-Token-Space (size=300)
✈ 3. Batch-Embedding	_flush	MiniLM-Encoder (384 d) CPU; batch size 64
🗄 4. FAISS HNSW	IndexHNSWFlat + IndexIDMap2	M=32, efConstruction=200 (tunables)
➕ 5. Append vs. Rebuild	index.add_with_ids	Offset start =index.ntotal ➜ ID-Kollisionen ausgeschlossen
📝 6. Meta-Sidecar	meta.jsonl	{id,file} pro Chunk (line-delimited)
✅ 7. Fertig-Flag	redis.set("llm:ctx:index_loaded",1)	run_all wartet darauf

Aufruf-Varianten
bash
Kopieren
Bearbeiten
# kompletter Neuaufbau
python -m worker.context_builder.index_builder . --rebuild

# incremental (Default)
python -m worker.context_builder.index_builder .
Tipp: Größeren Code-Bases erst mit IDX_CHUNK=200 & IDX_BATCH=32 starten → weniger RAM-Peak.

3. retriever.py – Thread-sicherer Top-K Fetcher
Element	Erklärung
Lazy-Singletons	Encoder & Index werden erst beim ersten Query geladen (_enc_lock, _idx_lock). Fork-sicher.
Cosine Distance	Embedding via ST MiniLM; Suche index.search() liefert (D,I). Ähnlichkeit = 1 - D.
Public API	query(text,k) → [snippet,…]; most_similar → [(snippet,score),…].
Perf-Tuning	faiss.index.hnsw.efSearch kann zur Laufzeit erhöht werden (index.hnsw.efSearch=64).

4. compressor.py – LLM-gestützte Verdichtung
Mode	Prompt-Aufgabe	Rückgabe-Format	Use-Case
bullets (default)	„Fasse extrem knapp in Bullet-Points ≤120 Wörter“	Std-Markdown-Bullets	Schnelle Übersicht
triples	„Extrahiere Triples `<SUBJ>	<REL>	<OBJ>` ≤25 Zeilen“

Ablauf
Baut Prompt + Snippets (je Snippet ein - line).

REST-Call an Phi-3 Mini (_MAXTOK=256, non-stream).
Fehler ⇒ Fallback: naive Trunkierung.

Einfaches UTF-8-Trim (max_bytes) um Prompt-Inflation zu vermeiden.

Prometheus-Counter "llm_jobs_total{worker='compressor'}" auf Port 9191.

5. ctx-Worker (worker.context_builder.worker) intern
python
Kopieren
Bearbeiten
_RETR = Retriever(top_k=CFG.retriever_top_k)   # default 8
_COMP = TokenCompressor(max_bytes=4096,
                        mode=CFG.context_mode) # bullets/triples

def _handle(job):
    ctx = _COMP.compress(_RETR.query(job["prompt"]))
    redis.publish(CHAN_OUT, {"id": job["id"],
                             "prompt": f"{ctx}\n\n{job['prompt']}"})
Heartbeat & Ready-Flag handled by run_all:
– startet erst nach llm:ctx:index_loaded.

Resilienz: Jede Exception im Handler wird geloggt, Job wird trotzdem weitergeschoben → kein Stau.

6. Performance-Hebel & Limits
Bottleneck	Symptom (Logs)	Lösung
FAISS cold-load	ctx-Worker „waiting for FAISS index…“	Index vor Run-All erstellen oder SSD verwenden
MiniLM CPU	Retriever ≥150 ms pro Query	Device cuda wenn GPU verfügbar
Compressor LLM	Phi-3 Roundtrip >4 s	SMALL_TIMEOUT_OVERRIDE, oder Triples-Mode abschalten
Memory Peak	OOM beim Index-Builder	Kleinere IDX_BATCH, IDX_CHUNK; ggf. random-sample Index

7. Troubleshooting-Matrix
Fehlerbild	Sofort-Check	Typische Ursache
pipeline timeout im Smoke	tail -f logs/worker_ctx.log	Index nicht geladen, Retriever-Crash
Port 9200/9201 already in use	lsof -i :9200	Zombie-Worker; stop_all.sh nicht durchgelaufen
Mistral 500 / empty answers	logs/Mistral-7B.log	Kontext zu groß (MAX_TOK), OOM im gguf-Server
Faiss index wrong distance	faiss_stats.py (dev-Helper)	Nicht-normalisierte Embeddings

Teil 4 (folgt): Worker-Layer (Φ-3-Entwurf & Mistral-Finalisierung), Heartbeats, Prometheus-Export, Scaling-Optionen.






Du:
Weiter mit Teil 4


ChatGPT:
**Technische Projektdokumentation – Teil 4
Worker-Layer: Φ-3 Mini (Draft) & Mistral-7B (Final), Heartbeats, Metrics, Orchestrator**

1. Prozess-Topologie (Runtime)
text
Kopieren
Bearbeiten
                  ┌──────────────────────────────────────────────────┐
                  │                    Redis                         │
                  │ 6379                                              │
                  │  Pub/Sub  • llm:jobs_ctx | jobs_small | jobs_big  │
                  │           • llm:answers:<jid>                     │
                  │  KV-TTL   • llm:worker_*:ready                    │
                  └──────────────────────────────────────────────────┘
                                    ▲ ▲ ▲
             ctx→small              │ │ │     small→big        big→answer
                   (jobs_small)     │ │ │        (jobs_big)      (answers)
                                    │ │ │
        ┌───────────┐   draft   ┌────────────┐   prompt   ┌────────────┐
Prompt ─┤ ctx-Worker│──────────▶│ small-LLM  │──────────▶│ big-LLM    │───▶ DONE
        │ (Retriever│           │ (Φ-3 Mini) │           │ (Mistral)  │
        │  + Comp.) │           │            │           │            │
        └───────────┘           └────────────┘           └────────────┘
         Port 9190                Port 9200                Port 9201
         worker=ctx               worker=small             worker=big
ctx-Worker (1 Thread) – liefert kompakten Repo-Kontext, publiziert auf jobs_small.

small-LLM – generiert Draft & Rechen-Sofortantworten mit Φ-3 Mini.

big-LLM – finalisiert mit Mistral-7B.

Orchestrator (headless) – noch minimal: Health-API & Periodic Stats (kann Cron-Jobs triggern).

2. Heartbeat & Ready-Flags
Worker	Redis-Key	Refresh / TTL	init_prometheus Port
ctx-Worker	llm:worker_ctx:ready	extern (run_all)	9190
small-LLM	llm:worker_small:ready	60 s / 300 s	9200
big-LLM	llm:worker_big:ready	60 s / 300 s	9201

run_all.sh wartet bei Boot auf diese Keys.

Beim Crash erlischt das Key-TTL ⇒ Smoke-Test färbt Kachel sofort rot.

3. small-LLM-Worker (Φ-3 Mini)
Kern-Features
Funktion	Umsetzung
Draft-Antwort	REST-Call an http://127.0.0.1:8002/v1/chat/completions
Arithmetic Fast-Path	Regex ^\d+\s*[\+\-\*/]\s*\d+\s*=$ → eval()
Inline-Prompt stitching	Prompt + --- Draft (Phi-3) ---\n<draft>
Back-Pressure	None – Publish ist fire-and-forget; worst-case → Redis MEMORY.
Prometheus Counter	llm_jobs_total{worker="small"} (.inc pro Job)

Failure-Handling
Fehlerart	Reaktion	Log-Level
Φ-3 REST timeout	Fallback-Text; Job wandert trotzdem weiter	WARNING
Redis publish fail	Draft verworfen, Job wird nicht neu publiziert	ERROR
Any uncaught Error	try/except im Main-Loop; Worker überlebt	CRITICAL + stacktrace

4. big-LLM-Worker (Mistral-7B)
HTTP Resilience
python
Kopieren
Bearbeiten
sess = requests.Session()
sess.mount("http://",
    HTTPAdapter(max_retries=Retry(
        total=4, backoff_factor=1.5,
        status_forcelist=[500,502,503,504],
        allowed_methods=["POST"]))
)
Timeout = CFG.big_timeout (default 999 s, bei RPi 5 > 20 s empfohlen).

Token-Budget: MAX_TOK=1024 (override: BIG_LLM_MAX_TOKENS).

Failure-Handling
Ereignis	Ergebnis
Mistral Error / 5xx	Antwort-Payload "Mistral Fehler: …" wird trotzdem in answers: gepushed
Redis push fail	Error im Log, Job-Result verloren (extrem selten – nur bei Redis outage)

5. Orchestrator (Minimal-Mode)
Aktuell nur zwei Tasks:

Health-Ping alle 10 s
– schreibt orchestrator:heartbeat mit Zeitstempel.
– Smoke-Script kann es künftig auswerten.

Stats-Log alle 60 s
– scannt llm_jobs_total{*} Counters (Prom-API)
– aggregate -> logs/app.log.

Roadmap:

Job-Scheduler (de-dupe, Prioritäten)

Websocket-Stream für UI

Graceful Shutdown Hook (SIGTERM ➜ flush inflight-Jobs)

6. Skalierung & Deployment
Layer	Horizontale Skalierung	Notizen
ctx-Worker	Ja – stateless, FAISS readonly, aber: Prom-Port clash ⇒ PROM_PORT_BASE ENV variieren	
small-LLM	Limited – Φ-3 Mini Server kann mehrere gleichzeitige Clients, Worker-Prozess ist CPU-leicht	
big-LLM	Single – gguf-Server bindet GPU / viel RAM; weitere Instanzen brauchen Port-Shift + RAM	
Redis	Extern skalierbar (Docker, AOF off reicht)	

Raspberry Pi 5 Deployment (Preview)
SKIP_BIG=1 Umgebungs-Var setzen → Stack startet ohne Mistral.

big-Worker kann remote auf Workstation laufen:
– CFG.models.mistral.host = LAN-IP
– M_HOST via config.yml oder ENV überschreiben.

7. Monitoring Quick-Guide
bash
Kopieren
Bearbeiten
# Metriken eines Workers live
curl -s http://127.0.0.1:9200/metrics | grep llm_jobs_total

# Heartbeat Keys & TTL
redis-cli --raw KEYS 'llm:worker_*:ready' | while read k; do
  printf '%-25s %s\n' "$k" "$(redis-cli TTL "$k")"
done
Teil 5 (folgt): Build- & Deployment-Pipelines, Installation (pip venv, systemd, Docker), Cross-Platform-Notes & nächster Sprint-Plan.






Du:
Weiter mitTeil 5


ChatGPT:
**Technische Projektdokumentation – Teil 5
Build- & Deployment-Pipelines, Installation, Cross-Platform-Hints, Sprint-Plan**

1. Build & CI/CD-Pipeline (GitHub Actions ⟶ Artefacts)
Stage	Action	Key-Steps
Lint + Typing	python:3.11 job
pip install -r requirements-dev.txt
black --check, ruff, mypy	Qualitätstor; schlägt bei Style- oder Typ-Fehlern fehl
Unit-Tests	pytest -q tests	21 Tests (retriever, compressor, redis helper, smoke-mini)
Build Wheel	python -m build	liefert llama_local-<ver>.whl
Docker Image (optional)	docker build -t ghcr.io/<org>/llama-local:<ver> .	Multi-stage:
stage 1 = builder (wheel + models)
stage 2 = slim runtime
Publish	Upload artefacts + (optional) docker push	Tag = v<maj>.<min>.<patch>

Branch-Policy: main ↦ snapshot image :latest,
release/* ↦ semver tags.

2. Installation (ohne Docker)
Linux / macOS
bash
Kopieren
Bearbeiten
python -m venv venv && source venv/bin/activate
pip install --upgrade pip wheel
pip install -r requirements.txt
# Modelle ablegen (siehe config.yml) …
python -m orchestrator.settings  # sanity-check
./scripts/run_all.sh             # stack boot
Ports siehe Teil 4.
Stoppen: ./scripts/stop_all.sh (oder Ctrl-C im run_all-Terminal).

Windows 11 / WSL
WSL empfohlen (Ubuntu 22.04).

Für natives PowerShell: ersetzen Sie nc ➟ Test-NetConnection …; die Bash-Scripts funktionieren aber unter Git-Bash.

3. Docker-Compose (One-shot Setup)
yaml
Kopieren
Bearbeiten
version: "3.9"
services:
  redis:
    image: redis:7-alpine
    command: ["redis-server", "--save", "", "--appendonly", "no"]
    ports: ["6379:6379"]

  llama:
    build: .
    environment:
      - M_HOST=redis
    volumes:
      - ./models:/app/models:ro
    ports:
      - "8001:8001"   # mistral
      - "8002:8002"   # phi-3
      - "9190-9201:9190-9201"   # metrics
    depends_on: [redis]
    command: ["bash","scripts/run_all.sh","--skip-ctx-wait"]
bash
Kopieren
Bearbeiten
docker compose up --build
docker compose exec llama ./scripts/smoke_stack.sh
4. Systemd-Service (Prod Bare-Metal)
/etc/systemd/system/llama-local.service

ini
Kopieren
Bearbeiten
[Unit]
Description=Local LLM Stack
After=network-online.target

[Service]
Type=simple
User=llama
WorkingDirectory=/opt/llama_local
ExecStart=/opt/llama_local/venv/bin/bash scripts/run_all.sh
ExecStop=/opt/llama_local/venv/bin/bash scripts/stop_all.sh -q
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
bash
Kopieren
Bearbeiten
sudo systemctl enable --now llama-local
sudo journalctl -fu llama-local
5. Raspberry Pi 5 Deployment (4 GB RAM Variante)
Schritt	Tipp
OS	Raspberry Pi OS 64-bit / Bookworm, arm64
Python	sudo apt install python3.11-venv gcc
Swap	mind. 2 GiB Z-RAM (zram-config)
Start	SKIP_BIG=1 ./scripts/run_all.sh (nur Φ-3 Mini)
Remote-Big-Worker	Workstation IP in config.yml → models.mistral.host und nur dort Mistral-Server + big-Worker starten.
Compile Faiss	faiss-cpu Wheel für arm64 verfügbar; falls nicht: conda install -c conda-forge faiss-cpu

6. Nächster Sprint – Fahrplan (2 Wochen)
Prio	Thema	Tasks
P0	Job-Ack / Retry-Queue	• Redis List llm:dlq
• small/big Worker pushes negative-ack on exception
P1	Web-UI (Flask + HTMX)	• Live tail per WebSocket
• Prompt-form & latency graph
P1	Index-Builder Scheduler	• Orchestrator Cron: nightly index_builder.py --rebuild
• emits llm:ctx:index_loaded
P2	Packaging	• pyproject.toml with entry-points
• pipx install llama-local
P2	Helm Chart	• ConfigMaps for config.yml
• PVC for models/
P3	GPU Offload (llama-cpp-python 0.3)	• env LLAMA_CUBLAS=1 detection
• Auto-tune n_gpu_layers
P3	Observability	• Grafana Dashboard via prometheus.yml scrape configs

Abhängigkeiten / Offene Punkte
Persistent Storage – Modelle & FAISS-Index volumisieren.

High-Availability – Redis-single-node ⇒ optional Replication.

Security – REST-Ports aktuell bind-all; iptables or Caddy reverse-proxy.

Licence Scan – third-party models vs. commercial deployment.