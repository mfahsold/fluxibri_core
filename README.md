🧭 Gliederung der Zusammenfassung (10 Teile)
Einleitung & Kontext

Systemvision & Philosophie

Zielarchitektur (Komponenten, Datenflüsse, Designentscheidungen)

Orchestrator & Worker-Design

Retrieval-System (FAISS, LightRAG)

Energie-Management & Modellwahl-Strategie

Websuche, Datenschutz und Proxy-Schicht

DevOps, Tests, CI/CD & Infrastruktur

Roadmap, Backlog, Prioritäten & Entwicklungsstand

Kritische Bewertung & Empfehlungen zur Reduktion/Modularisierung

1. Einleitung & Kontext
   Das Dokument status.md stellt die umfassende und historisch gewachsene Planungs- und Implementierungsbasis für das Projekt llm_local dar – ein auf Nachhaltigkeit, Energieeffizienz und lokale Kontrolle ausgelegtes verteiltes LLM-System. Es basiert auf dem Prinzip der vollständigen Cloud-Unabhängigkeit, mit einer Redis-zentrierten Orchestrierung, gRPC-basierter Hochleistungs-Kommunikation, mehreren aufgabenbasierten Agents und einem Fokus auf hardware-naher Kontrolle über Energie und Rechenlastverteilung.

Dabei verfolgt llm_local ein in dieser Form seltenes Ziel: den Betrieb leistungsfähiger Sprachmodelle (z. B. Mistral 7B, Phi-3 Mini) auf lokaler Hardware wie Raspberry Pi 5, T14s Notebooks und älteren MacBooks, ohne dass zentrale Cloudserver oder fremde APIs notwendig sind.

Technische Rahmenbedingungen:
Modularisiertes Multi-Agent-System mit getrennten Workers (LLM groß/klein, Context, Websearch)

Redis (Streams + Queues) als Job-Backbone

gRPC als effizienter Transportmechanismus mit Streaming-Support

energie- und kontextadaptive Modellwahl über einen zentralen Orchestrator

geplante Erweiterungen für Energie-Manager, Wake-on-LAN, Battery-Awareness

Zielgruppe dieser Zusammenfassung:
Die Zusammenfassung richtet sich an:

Entwickler:innen und Architekt:innen, die sich in das Projekt einarbeiten oder beitragen möchten

Open-Source-Reviewer, die nach technischer Klarheit und Durchdringung suchen

Entscheidungsinstanzen für mögliche Förderung oder institutionelle Einbettung

zukünftige Maintainer, die das Projekt übernehmen oder weiterentwickeln sollen

2.1 Ziel und Vision
llm_local ist konzipiert als lokal ausgeführtes, energieeffizientes KI-System, das bewusst auf Cloud-Infrastruktur verzichtet. Das Ziel ist ein verteiltes LLM-Framework, das sich selbstständig orchestriert, modular aufgebaut ist und sich intelligent an Systemressourcen, Energieverfügbarkeit und Aufgabenkomplexität anpasst
.

Kernprinzipien:

Cloudless-by-default: Alle Modelle, Abfragen, Indexierungen und Entscheidungen erfolgen lokal. Onlinezugriffe sind optional und kontrolliert.

Modularisierung durch Agentisierung: Jede Funktion (LLM-Klein/Groß, RAG, WebSearch, Energie-Steuerung) ist ein austauschbarer Worker-Dienst.

Adaptivität: Die Auswahl der LLM-Komponenten richtet sich nach Energieprofil (z. B. Solarstrom verfügbar?) und Kontextkomplexität.

Nachhaltigkeit: Einsatz vorhandener Hardware (Pi 5, T14s, MacBook) bei minimalem Stromverbrauch.

Fehlertoleranz: Durch Queue-basierte Kommunikation via Redis sind Ausfälle einzelner Worker verkraftbar.

Wartungsfreiheit im Betrieb: Das System läuft ohne Admin-Eingriff im Hintergrund weiter, Dienste werden automatisch neu gestartet oder umgeschichtet.

2.2 Motivation
Die Motivation hinter llm_local ist zweigeteilt:

Technisch-pragmatisch:
Große LLMs verursachen hohe Infrastrukturkosten, Latenz und Datenschutzprobleme bei Cloudbetrieb. Entwickler:innen brauchen eine lokale, modulare Alternative, die performant, steuerbar und sicher ist.

Ökologisch-ethisch:
Der wachsende Energieverbrauch generativer KI wird zunehmend kritisch diskutiert. llm_local soll zeigen, dass durch clevere Architektur (Modell-Routing, Quantisierung, Solarstromausnutzung) ein wirklich energieeffizienter KI-Betrieb möglich ist – und zwar auf Geräten, die Nutzer:innen selbst besitzen und verstehen.

2.3 Philosophie der Entscheidungsarchitektur
llm_local implementiert bewusst ein “Mixture-of-Experts Light”:

Kleine Modelle (Phi-3 Mini) analysieren, ob sie selbst antworten können oder ob das große Modell (z. B. Mistral 7B) aktiviert werden muss.

Energiezustand (z. B. Batteriespannung) beeinflusst Entscheidungen, etwa das Aufschieben von Aufgaben, Nutzung von Wake-on-LAN oder das Zwischenspeichern für Sonnenphasen.

Zusätzlich verfolgt das Projekt eine explizite Design-Minimalität:

Kein Kubernetes, kein HTTP-Overhead, keine Third-Party-Clouddienste im Core.

Fokus auf gRPC + Redis + Systemd für Performance, Robustheit und einfache Wartung.

2.4 Zielgruppen & Anwendungsfelder
Entwickler:innen, die eigene LLM-Tools betreiben wollen – ohne Cloud-Compliance.

Energie- und IT-affine Privatpersonen mit Raspberry Pi / Balkonkraftwerk.

Indie Hacker & Tool-Builder, die schnelle LLM-Pipelines brauchen.

Öffentliche Institutionen mit Data Sovereignty-Anforderungen (z. B. Behörden, Forschungsnetzwerke).

Nachhaltigkeitsprojekte & Initiativen für „grüne KI“.

2.5 Abgrenzung von vergleichbaren Systemen
System Architektur Energieprofil Cloud-Freiheit Anwendungsfokus
OpenAI API zentralisiert hoch ❌ allgemeine Textaufgaben
Ollama lokalisiert moderat ✅ Dev-/UX-zentriert
LocalAI embedded + REST gut ✅ lokal + REST-Gateways
llm_local agentenbasiert maximal adaptiv ✅ 100% Energie-/Kontextoptim.

Fazit:
llm_local ist nicht nur ein LLM-Stack – es ist ein Systementwurf für verantwortungsvolle KI-Infrastruktur. Die Philosophie dahinter ist ein klarer Gegenentwurf zu Big-Tech-zentrierten, stromhungrigen KI-Modellen. llm_local ist dezentral, verständlich, steuerbar – und vor allem: nutzbar von jedem, der ein bisschen Hardware, Neugier und Open-Source-Mut mitbringt.

3.1 Überblick: Architekturmuster
Die Architektur von llm_local folgt dem Prinzip eines verteilten Agentensystems mit einem zentral koordinierenden Orchestrator. Sie ist durch folgende Merkmale gekennzeichnet:

asynchrone Kommunikation über Redis-Queues und Streams

modulare Dienste mit klarer Verantwortung pro Agent

bidirektionale Kommunikation über gRPC (für Client-Interaktion und Worker-Steuerung)

trennscharfe Aufgabenzuteilung (LLM-Routing, Kontextaufbereitung, Energie-Steuerung)

Der gesamte Aufbau lässt sich als eine leichtgewichtige, lokale Alternative zu Microservice- und Lambda-Architekturen verstehen – jedoch optimiert für Edge-Devices und maximale Wartungsfreiheit.

3.2 Komponentenübersicht (logisch)
Komponente Funktion
Orchestrator zentrale Entscheidungs- und Routing-Logik, verwaltet Queues
LLM Worker (klein) – Phi-3 Mini schnelle, energieeffiziente Antworten, Routing-Entscheidungen
LLM Worker (groß) – Mistral 7B komplexe, qualitativ hochwertige Texte bei ausreichender Energie
Context Builder lokale Wissensindizierung (FAISS/LightRAG) und Snippet-Extraktion
WebSearch Agent optionaler externer Kontextbezug über Proxy (Bright Data MCP)
Energy Manager überwacht PV/Batterie-Status, beeinflusst Task- und Modellwahl
Redis Server zentrale Message-Queue, Rückkanal, Heartbeat und Status-Puffer
Clients (Cline/CLI) senden gRPC-Anfragen (Prompt), erhalten Stream oder Finalantwort

3.3 Komponentenübersicht (physisch)
Gerät Rolle Komponenten
Raspberry Pi 5 Hauptknoten Orchestrator, Redis, Phi-3
Lenovo T14s LLM-Worker groß Mistral-7B (4-bit)
MacBook Pro (2017) Entwicklerknoten CI/CD, WebSearch-Agent

3.4 Datenflüsse (vereinfacht)
text
Kopieren
Bearbeiten
Client → gRPC → Orchestrator → Redis (jobs.small / jobs.big)
↓
Worker (phi-3 oder mistral)
↓
Redis (result:<id>)
↓
Orchestrator → gRPC → Client
Zusätzlich:

Context Builder wird vom Orchestrator getriggert, liefert Ergebnisse in context:<id>.

Websearch-Agent wird über jobs.web aktiviert, Antwort in webresult:<id>.

Energiezustand fließt als Parameter in die Entscheidungskette des Orchestrators ein.

3.5 Architekturdiagramm (ASCII)
text
Kopieren
Bearbeiten
[ Client (z. B. VS Code) ]
│
▼ gRPC
┌─────────────────────┐
│ Orchestrator │
│ (Raspberry Pi 5) │
└────────┬────────────┘
│
┌──────────┴────────────┐
Redis Streams Energy Manager
(jobs._, result._) (Sensor API, Status)
│ │
▼ ▼
┌──────────────┐ ┌────────────────────┐
│ Context-Builder│ │ WebSearch Agent │
│ (T14s oder Pi)│ │ (BrightData Proxy) │
└──────────────┘ └────────────────────┘
│
▼
┌──────────────────┐ ┌──────────────────┐
│ LLM Small (Pi) │◀────▶│LLM Large (T14s) │
│ Phi-3 Mini │ │Mistral 7B (4bit) │
└──────────────────┘ └──────────────────┘
3.6 Kommunikationsprotokolle & Schnittstellen
Kanal Protokoll Zweck
Client ↔ Orchestrator gRPC + Proto Hauptkommunikation, Streaming
Orchestrator ↔ Redis RESP Queueing, State, Result, Heartbeat
Orchestrator ↔ Worker gRPC + Redis Prompt-Dispatch & Ergebnisannahme
Context ↔ Orchestrator Redis Retrievalauftrag, Rückgabe Kontext
WebSearch ↔ Proxy HTTPS (API) Suche via MCP
Energie ↔ Pi MQTT/HTTP Ladezustand, Steuerung, Trigger

3.7 Architekturprinzipien
Loose Coupling: jeder Agent ist über Redis isoliert, kann ausfallen/neu starten.

Schnelle Recovery: Redis erlaubt Job-Requeueing, systemd-Autorestart.

Minimaler Overhead: kein HTTP-JSON bei internen Abläufen (gRPC statt REST).

Skalierbarkeit nach unten & oben: 1 Worker → n Worker, Pi-only bis Multinode.

4.1 Der Orchestrator
🧠 Kernaufgabe:
Der Orchestrator ist die zentrale Logikschicht von llm_local. Er übernimmt:

gRPC-Interface für externe Anfragen (z. B. von Cline)

Verteilung von Jobs an Redis-Queues (jobs.small, jobs.big)

Einbezug von Energieprofilen und Kontextverfügbarkeit in die Modellwahl

Aggregation und Rückmeldung der Ergebnisse (teils als Token-Stream)

Logging, Heartbeats, Jobstatusverwaltung und Error-Fallbacks

⚙️ Technische Hauptkomponenten (Dateien aus /src/llm_local/orchestrator/):
Datei Funktion
core.py CLI-Entrypoint: llm_local serve (gRPC) und llm_local run (Jobs)
grpc_server.py Bootstrapping des gRPC-Servers
grpc_api.proto Protobuf-Service-Definition
service_impl.py Implementierung von Methoden wie Generate(), Ping(), Stream()
settings.py zentrale Konfiguration (Ports, Redis-URL, Queue-Namen etc.)
config.yaml Beispielhafte Konfigurationsdatei (overridebar per .env)

🔄 Datenfluss beim Prompt-Handling
text
Kopieren
Bearbeiten
Client → gRPC: Generate(prompt)
↓
Orchestrator:
↳ prüft Energieprofil
↳ prüft Kontextbedarf
↳ entscheidet: small oder big
↓
Push in Redis Queue (z. B. jobs.small)
↓
Worker verarbeitet Job, speichert Resultat in Redis (result:<id>)
↓
Orchestrator liest Ergebnis, schickt Antwort via gRPC zurück
🔁 Token-Streaming über gRPC
GenerateStream() implementiert Server-Streaming:

Tokens werden nach und nach über gRPC gesendet (yield)

Bereits implementiert: test_grpc_token_stream.py prüft korrekte Abfolge

Vorteil: geringere Latenz, erste Token erscheinen < 1 s nach Anfrage

Interne Nutzung von TextIteratorStreamer aus transformers (für phi-3)

4.2 Jobmodellierung
Element Beschreibung
Job ID UUIDv4 oder Hash, eindeutig pro Anfrage
Prompt Nutzeranfrage als Text
Params Modellwahl, Tokenbegrenzung, Streaming ja/nein
Target Queue jobs.small, jobs.big, jobs.ctx, jobs.web
Result-Key z. B. result:<job_id>
Status-Key job:<job_id> mit Feldern wie status, worker, error

4.3 LLM Worker: klein & groß
🐜 Small Worker: phi-3-mini
Läuft auf Raspberry Pi oder Notebook

Eingehende Jobs aus Queue jobs.small

Verarbeitet mit Transformers + generate() oder generate_stream

Rückgabe des Ergebnisses: SET result:<id> in Redis oder Stream

Features:
schnell startklar (~2 GB RAM, 4-bit quant)

ideal für Kontextanalyse, Pre-Routing, Review

niedriger Energieverbrauch

🐘 Big Worker: mistral-7B
Läuft auf leistungsfähigerem Gerät (T14s, eGPU-System)

Jobs kommen aus jobs.big

Unterstützt Streaming (geplant) und ggf. längere Kontexte

4-bit Quantisierung nötig (~3.5 GB RAM)

Besonderheiten:
Derzeit als Stub implementiert, jedoch testweise startbar

Zeitbudget bei Ausführung höher, dafür qualitativ besser

4.4 Zustands- und Fehlermodell
Status Bedeutung
pending Job wurde eingestellt, aber nicht verarbeitet
running Worker verarbeitet Job aktuell
completed Ergebnis liegt vollständig vor
streaming Antwort wird gerade Token für Token zurückgegeben
failed Fehler im Worker oder beim Orchestrator
delayed Energieprofil verhindert Ausführung (z. B. „Strom sparen“)

Fehlerstrategien:
Timeout des Workers → Job retry oder downgrade auf Phi-3

Redis-Ausfall → reconnect mit Backoff

Worker-Heartbeat fehlt → aus Balancer entfernen

4.5 Optional: Wake-on-LAN & Energiesteuerung
Power Manager (geplant): liest Systemstatus (Batterie, Solarertrag)

Modellwahl wird angepasst (nur Phi-3 bei ECO-Modus)

WakeWorker()-RPC sendet Magic-Packet via Python-WOL

bereits als Stub implementiert

Beispieltest: test_wol_stub.py prüft Sockets & Payload-Länge

4.6 Teststrategie für Orchestrator & Worker
Testname Funktion
test_job_roundtrip_small.py End-to-End: Redis → phi-3 → Redis
test_grpc_token_stream.py Test für Streaming über gRPC
test_health_check.py gRPC-Healthcheck auf Servern
test_worker_timeout.py Fehlerbehandlung bei Timeout
test_wol_stub.py Magic-Packet-Test für Wake-on-LAN
