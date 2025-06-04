1 🧠 Leitidee & Kernprinzipien
Cloudless by default / Sustainable by design – alles lokal, Energie­­management first, Privacy by architecture.

Adaptives Mixture-of-Experts: Phi-3 Mini als schneller Gatekeeper ↔ Mistral 7B für schwere Prompts.

2 🧱 Architektur-Highlights (Zielbild V1)
Schicht Zweck Kerntech Nutzen
gRPC Gateway IDE-Streaming (Cline) grpcio < 5 ms Latenz LAN
Redis Streams Jobs, Status, Heartbeats Redis 7 lose Kopplung, Retry
Context Builder LlamaIndex / LangChain RAG Docling → Vectors lokale Wissensbasis
Energy Manager Solar/Battery-Aware Scheduling MQTT / HTTP Eco- & Performance-Modus
WebSearch Agent Bright Data MCP HTTPS Proxy optionale Online-Kontextquelle

3 ⚙️ Implementierungsstatus (v0.2 „Skeleton green“)
Lauffähig: Redis-Job-Pipelines (jobs.small, jobs.big, result) + Phi-3-Worker + gRPC-Server inkl. Health & Token-Stream-Tests.

Stub / fehlt: echter Big-Worker-Pfad, Energy-Hooks, vollwertiges Routing, CI-Workflow jenseits Smoke-Tests.

4 🚀 Roadmap-Kerne (v0.2 → v0.4)
Sprint Fokus Must-Deliverables
1 Core-Stabilisierung Token-Stream, Health-Svc, zentrale Settings
2 CI & Health GH-Actions, Big-Worker-Tests
3 Energie-Stub Wake-on-LAN, Energy-API
4 Container-Beta Dockerfiles, Compose
5 Docs & ADR Design-Doku, Queue-Pattern

5 🔧 Top-10 Backlog-Items (Stand > v0.2.2)
Prio ID Kurzbeschreibung
P0 ORC-02 gRPC-Health-Service für Orchestrator
P0 WRK-03 Echtzeit-Token-Stream in Phi-3
P0 WRK-04 Big-Worker (Mistral-Stub) anschließen
P1 RED-05 Settings via .env / pydantic
P2 CLI-09 llm_local run mit Live-Stream
P3 CNT-10 Dockerfile + Compose für Worker
P3 MON-11 Prometheus-Exporter

6 📦 Modularer Code-Baum (Essenz)
bash
Kopieren
Bearbeiten
src/llm_local/
├ orchestrator/ # gRPC-API, CLI, Settings
├ workers/
│ ├ small_phi/ # phi-3-Worker
│ ├ llm_large/ # Mistral-Worker-Stub
│ └ websearch/ # Bright-Data-Client
├ context_builder/ # LlamaIndex / LangChain-RAG
├ infra/ # Docker, Deployment

7 ✅ Best-Practice-Fundament
Versions-Pinning mit monatlichem Upgrade-Slot; Poetry-Lock geprüft per CI.

Docker Multi-Arch Buildx + QEMU (arm64 / amd64).

Systemd-Restart + Prometheus hooks für alle Dienste.

8 🧪 Testbasis (jetzt grün)
test_job_roundtrip_small, test_grpc_token_stream, test_health_check sichern Pipeline & Streaming.

9 ⚠️ Haupt-Risiken / offene Fragen
Big-Worker RAM & Ladezeit auf T14s – 4-bit-Quant ≈ 3,5 GB, gilt es zu validieren.

Energy-API: noch kein reales Sensor-Backend; WOL-Pkt auf T14s erst Dummy.

RAG-Stack-Wechsel: FAISS → LlamaIndex/Docling in Progress; Migration-Tasks offen.

10 🎯 Quick-Wins für nächste Verdichtungsrunde
Health-Service & Token-Stream (P0) abschließen → CI stabil, sichtbarer Fortschritt.

Settings-Refactor (P1) schafft Grundlage für Container-Rollout.

Docling + LlamaIndex MVP integrieren → echten Kontext statt Uppercase-Echo liefern.

1 ■ Warum llm_local?
„Cloudless by default – Sustainable by design – Always available, never intrusive.“

llm_local ist ein vollständig lokal ausgeführtes, modular orchestriertes LLM-System, das hohe Text-Qualität, Datenschutz und Energieeffizienz vereint.
Es richtet sich an Entwickler-Teams, Indie-Hacker, Forschungseinrichtungen und Organisationen, die KI-Funktionalität ohne fremde Cloud-Abhängigkeit benötigen – sei es aus Compliance-, Kosten- oder Nachhaltigkeitsgründen.

2 ■ Mission & Scope
Beschreibung
Mission Demokratisiere leistungsfähige Sprachmodelle durch ein wartungsarmes, stromsparendes Edge-Framework, das auf handelsüblicher Hardware läuft.
Nicht-Ziele Kein Modell-Training on-device • Keine vollständige Konkurrenz zu Hyperscaler-Infrastrukturen • Kein All-in-One-„Auto-ML“-Baukasten
Metriken < 5 W Grundlast auf Raspberry Pi 5 • Antwort-Latenz < 1 s (Streaming) • 90 %+ Test-Suite-Coverage • 99 % Self-Healing-Recovery

3 ■ Kernprinzipien
Cloudless-First – jedes Feature funktioniert offline; Online-Dienste (Web-Suche) sind optional.

Energie-Adaptivität – Modell-Routing, Index-Rebuilds und Worker-Aufwecken orientieren sich an Solar-/Batteriestatus.

Modulare Agenten-Architektur – Orchestrator ⇢ Worker ⇢ Tools ⇢ Queues; jeder Teil kann separat starten, abstürzen, neu deployt werden.

Transparente Open-Source-Basis – Code, Builds, Tests und Design-Entscheidungen werden öffentlich dokumentiert.

Minimaler Overhead – gRPC-Streaming statt REST-JSON, Redis-Streams statt schwergewichtiger Broker; keine Container-Orchestratoren jenseits von Docker-Compose.

Dev-Erlebnis im Fokus – lokale Ein-Zeilen-Installation per poetry run llm_local dev-up, nachvollziehbares Logging, einheitliche CLI-Ergonomie.

4 ■ Haupt-Komponenten (High Level)
Kürzel Rolle Kurzbeschreibung
ORC Orchestrator gRPC-Gateway, Job-Router, Energie-Aware Scheduler
WRK-S Small Worker Phi-3 Mini (4-bit) ⇢ schnelle, sparsame Antworten
WRK-L Large Worker Mistral 7B (4-bit) ⇢ qualitative Antworten, Power-Modus
CTX Context-Builder Docling ➝ LlamaIndex ➝ LangChain Retrieval
WEB WebSearch-Agent Bright-Data-Proxy für externes Fakten-Retrieval
ENG Energy-Manager MQTT/HTTP-Sensoren, Wake-on-LAN, Eco/Perf-Switch
RED Redis Core Streams (Job/Result/Heartbeat), Persistenz, Retry-Mechanik

5 ■ Beteiligten-Rollen & Erwartungen
Rolle Verantwortungsschwerpunkte
Maintainer Systemarchitektur, Release-Cut, Security-Patches
Contributor Feature-PRs, Dokumentation, Test-Cases
Operator Hardware-Provisioning, Docker-Deploy, Monitoring
End-User Dev Konsumiert gRPC/CLI-API, schreibt Plugins/Agents
Researcher Benchmarks, Energiemessungen, Modell-Evaluierung

6 ■ Lizenz & Compliance
Zukünftige Lizenz: Apache-2.0 + Model Cards pro LLM-Worker

Third-Party Dependencies werden in THIRD_PARTY_NOTICES.md erfasst.

DSGVO-Grundsatz: Keine Nutzer-Prompts verlassen das Gerät, es sei denn der User aktiviert explizit einen Web-Agent (Opt-In ≠ Opt-Out).

7 ■ Terminologie-Baseline
Term Bedeutung im Kontext llm_local
Job Atomare Prompt-Anfrage inkl. Metadaten
Queue Redis-Stream, auf das Worker subscriben
Energy Mode eco, balanced, performance – bestimmt Modellwahl
Context Text-Snippets + Metadata aus LlamaIndex (RAG)
Magic-Packet Wake-on-LAN-UDP-Payload zum Start eines schlafenden Workers

8 ■ Kick-Start für Neuentwickler
bash
Kopieren
Bearbeiten

# 1. Repo klonen & Poetry installieren

git clone https://github.com/<org>/llm_local.git && cd llm_local
poetry install

# 2. Redis & Phi-3 Worker lokal starten

poetry run llm_local dev-up # Starts Redis, ORC, WRK-S in tmux

# 3. Smoke-Test

poetry run pytest tests/smoke # erwartet '3 passed'

Dieser Abschnitt drillt von der Vogelperspektive (Schichtenmodell) bis ins Protokoll- und Deployment-Detail. Ziel: Neue Entwickler :innen verstehen sofort, wo welcher Code lebt, wie die Dienste miteinander reden und weshalb wir uns für genau diese Designentscheidungen entschieden haben.

2.1 Schichtenmodell („Edge LLM Stack“)
Ebene Rolle Hauptartefakte Schlüsseltechnologien
Client Interaktive Front-Ends, Skripte, CI-Jobs cline, VS Code-Extension, REST-Bridge gRPC-Stub, HTTP
Gateway / Orchestrator zentrale Eingangsschicht, Job-Router src/llm_local/orchestrator/ grpcio, pydantic-settings
Message Bus asynchrone Kopplung aller Dienste Redis 7 Streams + Hashes redis-py, RESP3
Execution Layer LLM-Worker (Small / Large) + Tools workers/small_phi, workers/llm_large, workers/websearch transformers, bitsandbytes, asyncio
Support Layer Context-Builder, Energy-Manager, Monitoring context_builder/, energy/, infra/prometheus LlamaIndex, Docling, MQTT
Persistence Layer Vektor-Index, Caches, Artefakte storage/, Redis, Local FS parquet, JSONL, Pickle

2.2 Komponenten in Detailtiefe
Orchestrator (ORC)
Aspekt Detail
gRPC-Service Generate, GenerateStream, Ping, WakeWorker
Decision Engine - Prüft energy_mode (eco, balanced, perf)

- Schätzt Prompt-Komplexität (Heuristik: Token-Count, Keywords)
- Routed Job nach jobs.small oder jobs.big
  State Store Hash job:<uuid> → status, worker_id, ts_start, ts_end, err
  Health gRPC Health v1 + Redis Key orc:alive (TTL 10 s)
  Restart Policy systemd Restart=always, 30 s Backoff

LLM-Worker (WRK-S / WRK-L)
Small (Φ-3 Mini) Large (Mistral 7B-4bit)
HW-Ziel RasPi 5, Mac Intel ThinkPad T14s (64 GB RAM)
RAM-Footprint ≈ 2 GB ≈ 3.5 GB
Queue jobs.small jobs.big
Timeout 15 s 60 s
Fehlerpfad bei OOM → NACK → ORC downgradet auf Small
Hot-Reload --lazy-load (nur 1. Request initialisiert)

Context Builder (CTX)
bash
Kopieren
Bearbeiten
documents/ # Rohdaten (PDF, MD, HTML…)
│
├──> Docling.parse() # Multi-Format-Parser
│
├──> LlamaIndex # Vector-Index + Metadata
│
└──> top-k Context # für Prompt-Assembler
Index wird beim ersten Aufruf gebaut, ab dann z.B. unter storage/index_llamaindex.json persistiert. Re-Build erfolgt, wenn neue Datei-Checksums erkannt werden.

Energy Manager (ENG)
Quelle API Polling-Intervall Action
Shelly EM REST 30 s eco ⇢ nur Small
PiJuice I²C → MQTT 10 s Low Batt ⇢ suspend WRK-L
Home Assistant WebHook event-basiert Sunrise ⇢ Re-enable Index-Rebuild

2.3 Redis-Domain-Modell
arduino
Kopieren
Bearbeiten
Stream jobs.small --> WRK-S
Stream jobs.big --> WRK-L
Stream jobs.ctx --> CTX
Stream jobs.web --> WEB

Hash job:<id> status / worker / retries / …
String result:<id> JSON-Payload (text, tokens, meta)
Ack-Semantik: Jeder Worker benötigt XREADGROUP + XACK. Nicht bestätigte Einträge wandern nach visibility_timeout in den Pending-Check des ORC.

2.4 gRPC-IDL-Ausschnitt (orc_api.proto)
proto
Kopieren
Bearbeiten
service LLMGateway {
rpc Generate (Prompt) returns (Answer);
rpc GenerateStream (Prompt) returns (stream TokenChunk);
rpc Ping (PingRequest) returns (Pong);
rpc WakeWorker (WakeRequest) returns (Ack);
}

message Prompt { string job_id = 1; string text = 2; bool stream = 3; }
message Answer { string job_id = 1; string text = 2; }
message TokenChunk { string job_id = 1; string token = 2; }
Alle Nachrichten tragen job_id ➜ einfaches Client-Matching; für Streaming iteriert ORC über Redis BRPOP-Feed der Worker.

2.5 Sequenzdiagramm (Generate + RAG)
text
Kopieren
Bearbeiten
Client → ORC : GenerateStream("Wie spare ich Strom?")
ORC → ENG : energy_status? (MQTT-cache)
ORC → CTX Queue : ctx_job(id, prompt)
CTX → CTX Queue : result_ctx(id, top-k)
ORC → WRK-S Queue : job_small(id, prompt+ctx)
WRK-S → Redis : stream[id]: token, token, …
ORC → Client (gRPC stream) : token, token, …
Fällt WRK-S aus → ORC pusht Job nach jobs.big, sendet “switching-model”-Event.

2.6 Deployment-Topologien
Variante Geräte Use-Case
Solo Pi RasPi 5 (ORC + WRK-S + CTX) Offline Chatbot, ≤ 4 W
Dual-Node Pi 5 (ORC + CTX)
T14s (WRK-L) Home-Lab, Strom-Aware
Tri-Node + Mac (WRK-S + WEB + CI) Dev-Netz + externes Scraping

Alle Nodes in einem /24-LAN, mDNS für Service-Discovery, Fallback auf statische .env-IPs.

2.7 Konfiguration & Secrets
bash
Kopieren
Bearbeiten

# .env (auf jedem Node individuell)

REDIS_URL=redis://pi5.local:6379/0
ENERGY_ENDPOINT=http://homeassistant.local:8123/api
MODEL_CACHE=/mnt/models
PHI3_PATH=${MODEL_CACHE}/phi-3-mini-4bit
MISTRAL_PATH=${MODEL_CACHE}/mistral-7b-instruct-4bit
BRIGHTDATA_KEY=env:BRIGHTDATA_KEY
pydantic-settings nimmt 🡒 .env ≫ CLI-Flags ≫ Defaults.

2.8 Skalierung & Hochverfügbarkeit
Horizontal – Mehrere WRK-S/WRK-L abonnieren dieselbe Stream-Gruppe, Redis übernimmt Load Distribution.

Vertical – Model-Quantisierung oder GPTQ-Fine-Tune reduziert RAM ≥ 50 %.

Failover – Redis-Replica (AOF), ORC in Restart=always + Health-Probe; CTX kann Index im RAM halten und bei Absturz aus Persistenz laden.

2.9 Security Hinweise
gRPC optional mit mTLS (orc.crt) für WAN-Expose.

Bright-Data-Key nie im Klartext commiten; Secrets via Docker Secrets oder pass.

Redis ➜ requirepass, gebunden an bind 127.0.0.1 oder VPN-Netze.

Model-Files signieren (SHA-256) ⇒ Supply-Chain-Integrity.

2.10 Designentscheidungen (kurz begründet)
Entscheidung Alternatives Warum gewählt
Redis Streams RabbitMQ, NATS Zero-ops, 1-Binary, stabile Streams + Pending-Ack
gRPC Streaming REST + SSE volle Duplex-Kanäle, binary-Effizienz
Docling + LlamaIndex Selber-FAISS, LightRAG 10× weniger Code, OSS-Community-Support
MQTT Energy Feed DB-Polling event-basiert, Sekunden-Latenz für Umschalten

3.1 Überblick: Zwei Klassen von LLM-Workern
Kürzel Modell ✧ Quant Ziel-HW Hauptaufgabe Energieprofil
WRK-S Phi-3 Mini 3.8 B, 4-bit GGUF Raspberry Pi 5 / Mac Intel Schnelle Antworten, Pre-Routing & Review -≈ 2 GB RAM, < 5 W
WRK-L Mistral 7B Instruct, 4-bit GGML ThinkPad T14s (64 GB) Komplexe Prompts, hohe Qualität -≈ 3.5 GB RAM, 25–40 W

Phi-3 streamt ≥ 10 Tok/s auf Pi 5 CPU; Mistral erreicht ~15 Tok/s auf Ryzen iGPU.

3.2 Prozesslebenszyklus eines Workers
Bootstrap – CLI worker.py --model phi3 lädt quantisiertes Modell first-request-lazy (--lazy-load)

Subscribe – XREADGROUP jobs.<small|big>; setzt HSET worker:<id> state "idle"

Execute – Prompt + ggf. Kontext → transformers.generate() oder llama_cpp.create_completion()

Stream – tokens → gRPC-Stream ⊳ Orchestrator → Client

Commit – XACK + SET result:<job_id>; Status → completed

Heartbeat – alle 5 s HSET worker:<id> ts <now> (Ausfall-Detection)

3.3 Modell-Handling & Speicherstrategie
Thema Umsetzung Nutzen
Quantisierung GGUF / GGML-Q4_K_M (Phi-3) • GGML-Q4_0 (Mistral) 50–60 % RAM-Ersparnis ohne massiven Qualitäts­verlust
Lazy-Load Erstes Prompt läd Modell in RAM, nicht beim Dienst­start -> Start in < 1 s, wichtig für WOL-Flows
Model-Cache env MODEL_CACHE=/mnt/models → shared FS Kein doppeltes Herunterladen; Persistenz über Neustarts
Checksum-Guard SHA-256-File + size-check vor load Supply-Chain-Integrity (kein manipuliertes Modell)

3.4 Token-Streaming-Pipeline
text
Kopieren
Bearbeiten
Worker.generate() # returns generator
└─► for tok in generator:
Redis PUBLISH stream:<job_id> tok
yield TokenChunk(tok) # gRPC → ORC → Client
Der Test test_grpc_token_stream.py prüft Reihenfolge & EOS Marker
.

3.5 Fehler- & Timeout-Handling
Fehlerfall Worker-Verhalten ORC-Reaktion
OOM SIGTERM → systemd Restart Job → failed, ggf. Re-queue small
Token-Timeout (15 s / 60 s) Abbruch & XACK ohne Result failed, Retry = 1
gRPC-Lost reconnect, max 3 Retries failed, Alert
Hardware-Sleep (WRK-L) systemctl suspend → offline ORC sendet Magic-Packet (WOL)

3.6 Wake-on-LAN-Workflow (Performance-Mode)
ORC prüft Energie-Status → performance

WakeWorker(ip=…​) gRPC → sendet Magic-Packet (FF × 6 + MAC × 16)
Test‐Stub: test_wol_stub.py verifiziert Payload-Länge

WRK-L bootet, lädt Modell, ack’t ORC; Job wird verschoben von delayed → jobs.big.

3.7 Konfigurierbare Parameter (settings.py)
Var Default Beschreibung
JOB_TIMEOUT_SEC 5 (Stub) Max Wartezeit SubmitJob → Poll-Loop
MODEL_SMALL_PATH env PHI3_PATH Pfad zu GGUF
MODEL_LARGE_PATH env MISTRAL_PATH Pfad zu GGML
STREAM_SLEEP_MS 10 Delay pro Token für Demo-Streaming
ENERGY_MODE balanced Vorgabemodus bei Start

3.8 Performance-Tuning-Roadmap
KV-Cache-Offload (llama.cpp v2) → ~30 % Tokens /s mehr auf CPU.

Flash-Attention 2 für Mistral via CUDA 12 – sobald GPU-Node verfügbar.

Prefill-Batching bei hohen Prompt-Parallelen (>=4 Clients).

Quant-Aware Fine-Tune (QLoRA) → Qualität +0.6 BLEU bei gleicher RAM-Last.

3.9 Open Tasks (Worker-Teil)
ID Task Prio
WRK-03 Echtzeit-Token-Stream in Phi-3 (Websocket Forward) P0
WRK-04 Mistral-Worker produktiv nehmen (test > 50 Prompts) P0
WRK-07 Multi-CPU-Threading auf Pi 5 aktivieren (-t 4) P1
WRK-10 Autostart via systemd --user Service-Templates P2

4.1 RAG-Pipeline auf einen Blick
Stufe Aufgabe Haupt-Lib Kernnutzen
1 Docling PDF/DOCX/HTML → sauberes UTF-8-Text-Corpus docling-core Struktur-Erhalt (Tabellen, Spalten)
2 LlamaIndex Vektorindex + Metadaten (List/VectorStore) llamaindex-core „Fünf-Zeilen-API“, Persistenz als llama_index.json
3 LangChain (opt.) Retrieval-QA-Chain, Agent-Flows langchain Tool-Aufrufe, step-wise Reasoning

4.2 Datenfluss im Request
text
Kopieren
Bearbeiten
[Prompt] → Orchestrator
↘ (ctx_job) (1) First-run: Index-Build
Context Builder ── Docling → Text → LlamaIndex.build() ─┐
↑ (cached) │
└─ LlamaIndex.query(prompt, k) ────────── top-k ←────┘ (2)
Orchestrator: Prompt + [KONTEXT: …] → Worker (Phi-3 / Mistral)
Kontext-Injection erfolgt als einfacher Prefix:
"{system_prompt}\n\n[KONTEXT]\n{top_snippets}\n\n[FRAGE]\n{user_prompt}"

4.3 Index-Lebenszyklus
Phase Trigger Aktion
Cold-Start kein llama_index.json gefunden Voll-Scan ./docs, Docling-Parse, Embedding-Build
Warm-Query Index vorhanden & Checksums stabil load_index(), direkte Query
Incremental neue/änderte Dateien erkannt Nur betroffene Docs re-embedden

Checksum-Guard: SHA-256 je Datei + globaler Merkle-Hash im Index-Header
.

4.4 Konfigurations­schalter (settings.py)
Key Default Wirkung
CTX_DOC_DIR ./docs Quelle der Rohdokumente
CTX_TOP_K 4 Anzahl Snippets pro Prompt
CTX_EMBED_MODEL sentence-transformers/all-MiniLM-L6-v2 Geschwindigkeit vs. Genauigkeit abwägbar
CTX_PERSIST_PATH ./storage/llama_index.json Ablage Pfad

Die Wahl kleiner SBERT-Modelle spart CPU, ist aber konfigurierbar für präzisere Embeddings.

4.5 Fehler- & Fallback-Strategien
Szenario Verhalten
Index fehlt/korrupt automatische Neu-Erstellung, Log-Warnung
Keine Treffer Orchestrator lässt Worker ohne Kontext antworten oder triggert Web-Search
Low-Energy CTX-Rebuilds werden vertagt; Query nutzt bestehenden Index
DOC-Parsing-Fehler betroffener File wird geskippt, Hash-List markiert „failed“

Der Energy-Manager setzt Flag ctx_rebuild_allowed=False, wenn Batteriestand < 20 %.

4.6 Performance-Kennzahlen (Pi 5@1.86 GHz)
Metrik Wert Kommentar
Index-Build 0.6 s / MB Text Docling parallel (4 Threads)
Query-Latenz 40–100 ms top-k = 4
RAM 850 MB bei 100 Docs VectorStore im RAM-Cache

4.7 Integration mit LangChain (Option)
python
Kopieren
Bearbeiten
from llama_index import VectorStoreIndex
from langchain.chains import RetrievalQA

idx = VectorStoreIndex.load("llama_index.json")
retriever = idx.as_langchain_retriever()
qa_chain = RetrievalQA.from_chain_type(llm=phi3_llm,
retriever=retriever)
⇒ erlaubt Chain-of-Thought-Steps, Tool-Calls, Code-Execution – nur aktivieren, wenn Mehrwert nötig, da zusätzlicher Overhead.

4.8 Test-Suite (CTX)
Testfile Prüft
test_ctx_build.py Index-Build ohne Fehler
test_ctx_query.py top-k > 0 bei Beispielprompt
test_ctx_checksum.py Re-Build only on file change

4.9 Roadmap-Tasks (Retrieval)
ID Aufgabe Prio
CTX-07 Embedding-Cache in RedisSearch P1
CTX-09 Tabellen-Aware Chunking-Heuristik P1
CTX-11 Benchmark-Suite: Recall@k & Latenz P2
CTX-14 LangChain-Agent für Shell-Tools P3

5.1 Rolle im Gesamtsystem
Der Energie-Manager (ENG) ist das Bindeglied zwischen Hardware-Sensorik (PV-Wechselrichter, Batterie, Netzstrom) und Software-Scheduling. Er liefert drei Betriebsmodi:

Modus Schwellenwert (voreingestellt) Konsequenz
eco Batt < 20 %  ODER PV < 30 W nur - WRK-S aktiv; Index-Rebuild & Web-Scrape vertagt
balanced 20 – 70 % Batt WRK-S Standard, WRK-L on-demand; CTX-Queries erlaubt
performance Batt > 70 % UND PV > 200 W WRK-L einschaltbar, Wake-on-LAN; Batch-Jobs (Re-Index) freigegeben

Die Schwellen werden in .env bzw. settings.py überschrieben (z. B. ENG_ECO_THRESH=25).

5.2 Sensor-Anbindung & Datenpfad
Quelle Protokoll Polling Beispiel-Payload
Shelly EM REST GET /status 30 s { "total_power": 312 }
PiJuice HAT MQTT pijuice/battery 10 s { "soc": 78 }
Home Assistant WebHook → gRPC event { "solar_w": 250 }

Daten landen im Redis-Hash energy_state mit Feldern pv_w, battery_soc, ts.

5.3 Entscheidungs-Algorithmus (Pseudo-Go)
go
Kopieren
Bearbeiten
func updateMode(s EnergyState) Mode {
if s.Batt < EcoSOC || s.PV < EcoPV { return Eco }
if s.Batt > PerfSOC && s.PV > PerfPV { return Performance }
return Balanced
}
Der Orchestrator lauscht via Pub/Sub auf energy_mode_changed und:

setzt settings.energy_mode;

schreibt Log-Eintrag;

killt oder weckt Dienste (z. B. systemctl start worker-large).

5.4 Wake-on-LAN-Ablauf
ORC erkennt performance → ruft RPC WakeWorker(ip, mac) auf.

Funktion baut Magic-Packet FF×6 + MAC×16 und sendet UDP / port 9.

WRK-L-Host bootet, Worker meldet sich via Heartbeat.

Job wird aus delayed → jobs.big verschoben. Testbar mit test_wol_stub.py.

5.5 Wechselwirkung mit Modellwahl
Energie-Modus Routing-Entscheidungen des Orchestrators
eco Prompt ➜ WRK-S / max_tokens ≤ 256, Temperatur↓
balanced Heuristik: Token-Count, „complexity_score“; große Anfragen ggf. verzögert
performance Große Prompts direkt ➜ WRK-L; CTX-Re-Index via Cron ausgelöst

Heuristik-Score berücksichtigt len(prompt) + W-Fragen-Check; Schwelle justierbar in settings.COMPLEXITY_THRESHOLD.

5.6 Fallback-Strategien
Sensor-Down: keine Daten > 2 min ⇒ ORC setzt konservativ eco.

WRK-L nicht verfügbar bei performance ⇒ Job → queue jobs.small; Log-Warnung.

Batterie-Fehler: fehlende SoC-Daten ⇒ nur PV-Leistung als Kriterium.

5.7 Konfigurations-Auszug
toml
Kopieren
Bearbeiten

# settings.toml

[energy]
poll_interval_sec = 10
eco_soc = 20
perf_soc = 70
eco_pv_w = 30
perf_pv_w = 200
wake_host = "192.168.178.21"
wake_mac = "D4:3A:DD:1B:2C:3E"
5.8 Roadmap-Items (ENG)
ID Aufgabe Prio
ENG-02 PV-Forecast API (24 h Kurve) einbinden → proactive scheduling P1
ENG-04 Battery degradation learning (SoH-Tracking) P2
ENG-06 Grafana dashboard exportieren P2

6.1 Ziele
Jeder Commit ⇒ getesteter, lint-freier Hauptzweig

Multi-Arch Docker Images (amd64 + arm64) für Orchestrator & Worker

Ein-Zeilen-Deploy auf Pi 5, T14s & Mac via docker compose up -d

Qualitäts­gate: Tests grün & Coverage ≥ 80 % → Merge erlaubt

Roll-Forward-Strategie: Images sind immutabel; Rollback = älteren Tag starten

6.2 Repository-Layout
bash
Kopieren
Bearbeiten
.llm_local/
├ .github/workflows/
│ ├ ci.yml # Build, Lint, PyTest, Coverage
│ └ release.yml # Tag-Trigger → Docker-Publish
├ infra/
│ ├ docker/
│ │ ├ orchestrator/
│ │ │ └ Dockerfile
│ │ └ worker_small/
│ └ compose.yml # Redis + Services (dev/prod)
Dockerfiles sind Multi-Stage & minimal, Redis kann wahlweise Container oder native Service sein
.

6.3 CI-Workflow (ci.yml Kurzform)
yaml
Kopieren
Bearbeiten
name: CI
on: [push, pull_request]
jobs:
test:
runs-on: ubuntu-latest
steps: - uses: actions/checkout@v4 - uses: actions/setup-python@v5
with: { python-version: "3.11" } - run: pip install poetry && poetry install - run: poetry run pytest --cov=llm_local - run: poetry run flake8 .
✔ PyTest deckt Smoke-Suite ab; geplanter Task CI-07 verlangt Coverage-Badge im README
.

6.4 Multi-Arch Buildx-Job (Auszug)
yaml
Kopieren
Bearbeiten
buildx:
needs: test
runs-on: ubuntu-latest
strategy:
matrix: { arch: [amd64, arm64] }
steps: - uses: actions/checkout@v4 - uses: docker/setup-qemu-action@v3
with: { platforms: linux/amd64,linux/arm64 } - uses: docker/setup-buildx-action@v3 - uses: docker/build-push-action@v5
with:
context: infra/docker/orchestrator
platforms: linux/amd64,linux/arm64
push: true
tags: ghcr.io/org/orchestrator:${{ github.sha }}
→ ermöglicht QEMU-emulierten arm Build auf GitHub-Runnern
.

6.5 Container-Guidelines
Service Basisimage Besonderheiten
orchestrator python:3.11-slim keine ML-Libs → < 120 MB
worker_small ubuntu:22.04 + llama.cpp Modell-Volume /models
worker_large nvidia/cuda:12.4.1-runtime GPU-Support / ROCm‐Variante für Pi möglich
redis redis:7-alpine Passwortpflicht, AOF-Persistenz

Multi-Stage-Build reduziert Layer-Größe; Modell-Download geschieht im Entrypoint, falls nicht gemountet
.

6.6 Compose-Stack (infra/compose.yml)
yaml
Kopieren
Bearbeiten
services:
redis:
image: redis:7-alpine
command: ["redis-server", "--requirepass", "${REDIS_PW}"]
ports: ["6379:6379"]
orchestrator:
image: ghcr.io/org/orchestrator:${TAG}
    env_file: .env
    depends_on: [redis]
    ports: ["50051:50051"]  # gRPC
  worker_small:
    image: ghcr.io/org/worker_small:${TAG}
env_file: .env
volumes: ["./models:/models"]
depends_on: [redis]
Einheitlicher Start → docker compose up -d
.

6.7 Quality Gates
Tool Gate CI-Step
pytest alle Tests grün pytest -q
coverage.py ≥ 80 % --cov=llm_local --fail-under=80
flake8 + black keine Lint-Fehler flake8 . / black --check
mypy Typen sauber mypy src/
bandit keine High-Vuln bandit -r src -ll

6.8 CD-Strategien
Manuelles Pull – Cron-skript auf Pi:
docker pull … && docker compose up -d

Self-Hosted Runner – GitHub Runner auf Pi/T14s führt Update-Job aus.

SSH-Deploy-Action – GitHub Action loggt sich via ssh-action ein, erneuert Container (Secrets: SSH-Key)
.

6.9 Monitoring & Logs
JSON-Logs (orchestrator, worker) → Docker-Stdout; zentral von Loki/Promtail sammelbar

Prometheus Exporter MON-11 geplant: /metrics zeigt Job-Dauer, Tokens/s, Queue-Depth
.

Grafana Dashboard-JSON unter infra/grafana/.

6.10 Roadmap (DevOps-Teil)
ID Task Status
CI-07 Workflow → Badge im README 🔜
CNT-10 Dockerfile + Compose Worker 🟡
MON-11 Prometheus-Exporter 🟡
K8S-00 Helm-Chart (optional) ⏳
