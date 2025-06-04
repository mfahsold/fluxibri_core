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
