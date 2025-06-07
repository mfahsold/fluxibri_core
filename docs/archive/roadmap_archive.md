---
title: Entwicklungs-Roadmap für den llm_local-Stack
summary: Archivierte Roadmap mit Systemarchitektur und priorisiertem Backlog.
updated: 2025-06-06
---

Perfekt, ich stelle dir eine vollständige Entwicklungs-Roadmap für heute Abend zusammen: inklusive finaler Systemarchitektur, verteilter Agent-Topologie (inkl. MCP für Websearch und internen MCP-ähnlichen Message-Bus), konkreter Hardwarezuweisung (Pi, T14s, MacBook), Libraries, Startkonfigurationen, Dateistruktur (Repos, Services, Agents) und einem priorisierten Backlog für 5–6 Stunden produktives Arbeiten. Das Ganze wird technisch präzise und als dauerhafte Referenzstruktur dokumentiert.

Ich mache mich direkt an die Ausarbeitung.


# Entwicklungs-Roadmap für den llm\_local-Stack

## Ziele und Überblick

In dieser Roadmap wird eine modulare Architektur für einen **lokalen LLM-Stack** (`Fluxibri`) entworfen. Die Lösung verteilt die Last auf drei vorhandene Geräte (Raspberry Pi 5, Lenovo T14s, MacBook Pro Intel) mit dem Ziel, innerhalb von \~5–6 Stunden Kernfunktionen bereitzustellen. Geplant sind u.a.: ein zentraler **Orchestrator** mit **gRPC**-Schnittstelle, **LLM-Worker-Agenten** für ein kleines und ein größeres Sprachmodell (Phi-3 Mini und Mistral 7B), ein **Context-Builder** (z.B. mit FAISS-Vektorindex) zur Einbettung und Bereitstellung von Zusatzkontext, sowie ein optionaler **Websuche-Agent** über Bright Data’s **MCP** (Model Context Protocol). Die **Message Control Plane (MCP)** im internen Sinne dient als *Steuer- und Nachrichtenvermittlung* zwischen Orchestrator und Agenten (auf Basis von Redis). Wichtig sind dabei eine klare **Datei- und Deployment-Struktur**, geeignete Bibliotheken und ein Fokus auf Effizienz (CO₂-sparender Betrieb durch vorrangigen Einsatz des kleinen Modells und optimierte Nutzung der Hardware).

## Architektur und Hauptkomponenten

Die Architektur besteht aus lose gekoppelten **Microservices/Agenten**, die über den Orchestrator koordiniert werden. Der Orchestrator empfängt eingehende **Text-Prompts** (z.B. von einem VS Code-Client via gRPC) und leitet Aufgaben an spezialisierte Komponenten weiter. Eine zentrale **MCP-Nachrichtenebene** (Redis-basiert) vermittelt diese Aufträge asynchron zwischen den Prozessen. Nachfolgend die Kernkomponenten und ihre Rollen:

* **Orchestrator** – Zentrale Steuereinheit mit gRPC-Server, die externe Anfragen annimmt und intern Aufgaben verteilt. Er verwaltet den **MCP**-Datenverkehr (Auftragsverteilung) und entscheidet je nach Anfrage, ob der **kleine LLM-Worker** (energieeffizient) ausreicht oder der **große LLM-Worker** benötigt wird (siehe „LLM-Cascade“-Ansatz). Der Orchestrator aggregiert zudem Responses von LLM-Worker und Context-Builder, um eine konsolidierte **TextResponse** zurückzugeben.

* **LLM-Worker (Phi-3 Mini)** – Ein Agent mit dem **kleinen Modell** (Phi-3-Mini, ca. 3,8 Mrd. Parameter). Dieses von Microsoft veröffentlichte Modell gilt als sehr leistungsfähig für seine Größe (es übertrifft sogar teils doppelt so große Modelle auf Benchmarks) und ist damit prädestiniert für lokale Inferenz auf begrenzter Hardware. Der Worker lädt das Modell (z.B. via HuggingFace Transformers oder als quantisiertes GGUF-Format für llama.cpp) und generiert Antworten auf Prompt-Aufträge. **Einsatzgebiet:** weniger komplexe Anfragen mit geringem Kontextumfang, schnelle erste Entwürfe von Antworten, um Energie zu sparen.

* **LLM-Worker (Mistral 7B)** – Ein Agent mit dem **größeren Modell** (Mistral 7B, \~7 Mrd. Parameter). Mistral 7B ist ein hochqualitatives offenes Modell, das sogar Llama 2 13B in Benchmarks übertrifft. Dieser Worker wird aktiviert für anspruchsvollere Prompts, längere Kontexte oder wenn der kleine Worker nicht ausreicht. Das Modell wird voraussichtlich mittels **llama-cpp-python** (ggf. 4-bit quantisiert) auf CPU des T14s betrieben. Optional kann für zukünftige Optimierungen **vLLM** als Inferenz-Engine eingebunden werden – vLLM ist eine Open-Source-Bibliothek für effiziente LLM-Inferenz, die dank PagedAttention und Continuous Batching deutlich höheren Durchsatz und geringere Latenz ermöglicht. In der initialen Umsetzung liegt der Fokus jedoch auf einer zuverlässigen CPU-Ausführung des Modells.

* **Context-Builder** – Ein Agent, der **kontextrelevante Daten** bereitstellt. Für Retrieval-Augmented Generation (RAG) werden Textdaten (z.B. Knowledge-Base, Dokumente oder vorherige Dialoge) vektorisiert und in einem **FAISS**-Index abgelegt. **FAISS** (Facebook AI Similarity Search) ist eine Bibliothek für effiziente Ähnlichkeitssuche in Vektorräumen, ideal um per Embedding relevante Dokumentfragmente zum Prompt zu finden. Der Context-Builder enthält einen Embedder (etwa Huggingface `SentenceTransformer` oder `InstructorEmbedding`), um neue Anfragen zu vektorisieren, sucht im FAISS-Index nach ähnlichsten Inhalten und gibt gefundene Texte an den Orchestrator zurück. Dieser kann den Prompt des LLM-Workers damit erweitern (LightRAG-Prinzip). **Hinweis:** In der 5–6h Grundimplementierung kann dieser Komponenten zunächst rudimentär bleiben (z.B. statischer Dummy-Kontext oder vorbereitete Vektordaten), mit Ausbaupotential für echte Dokumentensuche via FAISS.

* **Websearch-Agent (Bright Data MCP)** – Optionaler Agent zur **Live-Websuche und Scraping**, angebunden über Bright Data’s **Model Context Protocol (MCP)**. Bright Data stellt einen MCP-Server bereit, der KI-Modellen über ein *JSON-RPC 2.0*-Interface Zugriff auf Web-Browsing, Proxies, CAPTCHA-Lösen etc. erlaubt. Diese Komponente würde es dem System ermöglichen, aktuelle Web-Daten in Antworten einfließen zu lassen, ohne selbst komplexes Scraping zu implementieren. In der Architektur fungiert der Websearch-Agent als Spezial-Tool: Er erhält vom Orchestrator z.B. den Auftrag, eine bestimmte Frage im Web zu recherchieren, nutzt den Bright Data MCP-Service (benötigt API-Token und evtl. Node.js basierten MCP-Server) und liefert extrahierte Informationen zurück. Da die Einrichtung des MCP-Servers und Bright Data API zeitaufwändig ist, kann dieser Part in der heutigen Session vorbereitet (Struktur, Schnittstellen) aber evtl. noch nicht voll integriert werden.

* **Message Control Plane (MCP, intern)** – Die interne *Message-Bus*-Schicht (nicht zu verwechseln mit Bright Data MCP) basiert auf **Redis** und steuert den Kommunikationsfluss zwischen Orchestrator und Agenten. Anstatt direkte Aufrufe zu verwenden, stellt Redis ein entkoppeltes **Job-Routing** bereit: Der Orchestrator veröffentlicht Aufträge auf bestimmte Channels/Queues, und die jeweiligen Agenten lauschen darauf, verarbeiten die Jobs und legen Ergebnisse auf Rückkanäle zurück. Dieses Muster erhöht die **Modularität** und Ausfallsicherheit – Agenten können unabhängig gestartet/gestoppt werden, und der Orchestrator muss die Netzwerkadressen der Worker nicht kennen. Konkret bietet sich **Redis Pub/Sub** oder **Redis Streams** an. Für den Prototyp reicht Pub/Sub: z.B. ein Channel `"requests:llm_small"` für Phi-3-Jobs und `"requests:llm_large"` für Mistral-Jobs. Der Orchestrator veröffentlicht eine Nachricht (JSON mit Prompt, Job-ID, ggf. Antwort-Channel) und blockiert bis zum Eintreffen einer Antwort auf einem entsprechend benannten `"responses:<job_id>"` Channel. Alternativ kann ein **Redis-Stream** mit Consumer-Groups genutzt werden, was bei späterem Skalieren (mehrere Worker pro Modell) nützlich wäre. Wichtig ist, dass die MCP-Schicht **leichtgewichtig** bleibt (nur wenige kB Nachrichten), um Latenzen gering zu halten. Redis übernimmt hier die Rolle einer Steuerzentrale für Agentenverkehr; Anforderungen an dieses Muster sind: *zustandslose* Worker (jede Instanz holt sich eigenständig Jobs), *Idempotenz/Wiederholbarkeit* (falls ein Agent abstürzt, kann Job neu verarbeitet werden), und einfache **Routing-Logik**, z.B. via Präfix/Namenskonvention der Channels.

**Zusammenspiel:** Ein typischer Ablauf könnte so aussehen: Der gRPC-Server (Orchestrator) erhält einen Prompt von einem Client. Der Orchestrator prüft Kontext (via Context-Builder) und entscheidet anhand von Heuristiken oder Parametern, welchen LLM-Worker er nutzt (z.B. immer Phi-3 zuerst und nur wenn unzureichend dann Mistral – analog zum *LLM Cascade*-Prinzip für Effizienz). Er veröffentlicht den Job in Redis. Der entsprechende LLM-Worker-Agent holt den Job, generiert die Antwort und sendet sie zurück über Redis. Der Orchestrator empfängt das Resultat, fügt ggf. Kontextinformationen hinzu (z.B. Zitate) und sendet die finale TextResponse über gRPC an den aufrufenden Client. Durch diese Architektur kann der **CO₂-Fußabdruck** minimiert werden, da standardmäßig das kleine Modell (Phi-3) genutzt wird und der rechenintensive 7B-Worker nur bei Bedarf einspringt – ähnlich wie in FrugalGPT-Ansätzen, wo kleinere Modelle nach Möglichkeit große ersetzen. Zudem können alle Komponenten lokal (on-premise) laufen, was Datenschutz fördert und Latenzen reduziert.

## Hardware-Zuweisung

Um die vorhandenen Geräte optimal zu nutzen, werden die Dienste wie folgt verteilt:

* **Raspberry Pi 5 (16 GB RAM, ARM64):** Läuft der *LLM-Worker mit Phi-3-Mini*. Dank 16 GB RAM kann das 3,8B-Modell in 4-bit-Quantisierung geladen werden. Die ARM-Architektur erfordert ggf. spezielle Builds (z.B. `llama-cpp-python` muss auf ARM kompiliert werden, oder via `pip` falls verfügbar). Der Pi5 eignet sich für kontinuierlichen 24/7-Betrieb mit niedriger Leistungsaufnahme – ideal für den kleinen Worker.

* **Lenovo T14s (AMD CPU, 8 GB RAM):** Läuft der *LLM-Worker mit Mistral 7B*. Dieses Gerät hat mehr Rechenleistung pro Kern und kann den größeren 7B-Parameter-Checkpoint in 4-bit (ca. 4 GB) oder 8-bit (ca. 8 GB) knapp laden. Hier wird auf CPU-Multithreading gesetzt. Die Integration von **llama-cpp-python** ermöglicht es, das Mistral-Modell effizient auf der CPU auszuführen (ggf. mit BLAS/OpenBLAS Optimierungen). Optional könnte perspektivisch ein eGPU oder eine zukünftige GPU genutzt werden, wo dann **vLLM** zum Einsatz käme – vLLM nutzt GPU-Speicher besonders effizient –, aber für jetzt fokussieren wir uns auf CPU-Betrieb. Der T14s sollte für rechenintensive Tasks (große Prompts, komplexe Anfragen) aktiviert werden.

* **MacBook Pro (Intel, älteres Modell):** Läuft der *Orchestrator*, *Context-Builder* und ggf. der *Redis-Server*. Das MacBook übernimmt die **Koordination** (gRPC-Server, Aufgabenverteilung) und führt leichtere Aufgaben aus, wie das Einbetten von Texten für den Context-Builder (z.B. via CPU-inferierte Embeddings). Als x86\_64-System kann es Bibliotheken wie FAISS und Transformers einfach nutzen. Auch **Redis** kann hier lokal laufen und für die beiden anderen Hosts im Netzwerk erreichbar gemacht werden (Achtung auf Firewall/Netzwerk-Einstellungen). Alternativ könnte der Redis-Server auch auf dem Pi 5 gehostet werden – Redis hat geringe Ansprüche und der Pi ist stromsparend. Für die heutige Umsetzung nehmen wir an, Redis läuft auf dem Mac (Deployment-Gründe siehe unten). Der Mac orchestriert also alles und ist zentraler Knoten im lokalen Netzwerk für die Agentenkommunikation.

*(Hinweis:* Alle drei Systeme müssen im selben Netzwerk kommunizieren können. Falls direkte Verbindungen schwierig sind (z.B. unterschiedliche Standorte), müsste man tunneln – aber wir gehen von lokalem Netz aus.)

## Deployment-Struktur

Eine klare **Projekt- und Dateistruktur** hilft, die Entwicklung parallel auf den Hosts umzusetzen. Vorgeschlagene Repository-Struktur (als Python-Package-Layout):

```
Fluxibri/
├── orchestrator/
│   ├── orchestrator.py         # Hauptprogramm für Orchestrator (startet gRPC Server, Redis-Client)
│   ├── service.proto           # gRPC Protobuf Definition (TextPrompt -> TextResponse)
│   ├── grpc_server.py          # generierte gRPC-Server-Klassen (aus .proto)
│   └── mcp_router.py           # Modul für Redis-MCP Routing (Publish/Subscribe Logik)
├── workers/
│   ├── llm_small/
│   │   ├── worker_small.py     # Startskript für Phi-3-Worker (Redis-Subscribe, Modell laden, inferieren)
│   │   ├── model/              # Verzeichnis für Modellgewichte (Phi-3)
│   │   └── … (evtl. Prompt-Templates)
│   └── llm_large/
│       ├── worker_large.py     # Startskript für Mistral-Worker
│       ├── model/              # Verzeichnis für Modellgewichte (Mistral 7B)
│       └── … (ggf. Prompt-Templates)
├── context_builder/
│   ├── context_agent.py        # Code für Context-Builder Agent (kann auch mit orchestrator laufen)
│   ├── index.faiss             # (Beispiel) vorab erstellter FAISS-Index
│   └── data/                   # Rohdaten für Kontext (Textdateien, Dokumente etc.)
├── websearch_agent/            # (Optional, vorerst vlt. nur Platzhalter)
│   └── web_agent.py            # Agent der Anfragen via Bright Data MCP weiterleitet
├── proto/ 
│   └── service.proto           # (falls nicht im orchestrator ordner) gRPC Protobuf Definition 
├── requirements.in
├── requirements.txt
└── README.md
```

**Hinweise zur Struktur:** Jeder Dienst/Agent hat ein eigenes Unterverzeichnis mit eigenem Startskript, was die **Agentisierung** fördert. Gemeinsame Definitionen (z.B. Proto-Datei oder Utility-Funktionen) liegen zentral (z.B. `proto/`, `fluxibri.utils` Module). Die Modellgewichte werden in `workers/llm_x/model/` abgelegt oder dort referenziert (ggf. in .gitignore).

Die **Deployment-Einheiten** könnten folgendermaßen sein:

* **Orchestrator-Service:** Python-Prozess, startet `orchestrator.py`. Dieser initialisiert den Redis-Client (Verbindungsaufbau zu Redis-Server via Umgebungsvariable oder config), lädt gRPC-Server (gebunden an z.B. Port 50051), und wartet auf RPCs. Bei Request: orchestrator ruft intern z.B. `mcp_router.publish_task(model="small", payload)` auf und wartet blockierend auf Antwort. Der Context-Builder kann entweder als Thread innerhalb des Orchestrators laufen (einfachere Integration), oder als separater Prozess (falls er eigenständig via Redis kommunizieren soll). Für den Anfang kann Context-Builder innerhalb des orchestrator-Prozesses implementiert werden (d.h. Orchestrator ruft direkt Context-Funktionen auf, da Embedding/FAISS schnell sind), um Komplexität zu sparen.

* **LLM-Worker Services:** Je ein Python-Prozess pro Modell auf jeweiligem Host. Sie laden zu Start das Modell in den Speicher (Achtung: Startzeit der Modelle kann hoch sein – evtl. Lazy Load nach erstem Job). Danach abonnieren sie via Redis-PubSub ihren Request-Channel. Bei Eintreffen eines Jobs wird die **Inference** ausgeführt (unter Verwendung der passenden Bibliothek, siehe unten), und das Ergebnis via Redis zurückgesendet. Die Worker sollten möglichst **stateless** sein – falls sie abstürzen, kann man sie neu starten und weiterarbeiten. Logging ist wichtig (beide sollten zumindest auf stdout loggen, damit im Fehlerfall Diagnose möglich ist). Auch **Abbruch-Mechanismen** sollten mitgedacht werden (z.B. maximale Token oder Timer, damit kein Job ewig hängt – ggfs. durch die Inferenzbibliothek begrenzt).

* **Redis-Server:** Läuft als eigener Dienst (entweder Docker-Container oder direkt installierter Dienst). Das Deployment kann z.B. auf dem MacBook erfolgen. Für Entwicklung reicht es, Redis lokal zu starten (`redis-server` im Terminal, default Port 6379) und die anderen Hosts lassen ihre Redis-URL auf `tcp://<IP-des-Mac>:6379` zeigen. In Produktion wäre eine robuste Konfiguration mit Persistence etc. sinnvoll, aber für jetzt ist Standard-Config ok. Wichtig: Netzwerk-Zugriff erlauben (Redis lauscht sonst nur auf localhost; in `/etc/redis/redis.conf` `bind 0.0.0.0` setzen und ggf. `requirepass` falls im unsicheren Netz).

* **Bright Data MCP Server:** Sollte dieser Teil umgesetzt werden, müsste auf einem der Hosts (vermutlich MacBook) Node.js installiert werden und der MCP-Server via `npx @brightdata/mcp` gestartet werden, konfiguriert mit API-Schlüsseln (Bright Data Token, Zone, etc.). Der Websearch-Agent würde dann lokal per Python einen JSON-RPC Client (z.B. via Websockets/HTTP) zu diesem MCP-Server aufbauen. In der 5h-Session ist dies eher optional; man kann jedoch schon den Code und die Umgebungsvariablen vorbereiten, damit später leicht zu integrieren.

Jede Komponente kann als **Service** via `systemd` (auf Linux) oder Autostart-Skript eingerichtet werden. Während der Entwicklung reicht aber der manuelle Start in VS Code-Terminals oder via SSH. Perspektivisch kann man aus obiger Struktur auch Docker-Images bauen (Achtung: Multi-Arch needs – Pi5 ist ARM64, T14s/Linux x86\_64, Mac x86\_64/Darwin). Vorerst setzen wir auf native Ausführung in Python-venvs.

## Genutzte Bibliotheken und Abhängigkeiten

Um die genannten Komponenten umzusetzen, kommen folgende Libraries und Tools zum Einsatz:

* **LLM-Inferenz:** `llama-cpp-python` (Python-Bindings zu llama.cpp) – für lokale CPU-Ausführung quantisierter Modelle (insb. Mistral 7B und ggf. Phi-3 falls als GGUF verfügbar). Alternativ/für Zukunft: `vllm` (High-Throughput Inference-Engine mit PagedAttention, v.a. interessant falls später GPU-Unterstützung hinzugefügt wird). Ebenfalls `transformers` (ab Version 4.41+ für Phi-3) mit `torch` und `accelerate`, falls das Phi-3-Modell direkt über HuggingFace geladen wird. Gegebenenfalls `bitsandbytes` oder `gptq` für 4/8-bit Quantisierung in Transformers, falls llama-cpp nicht genutzt wird.

* **Kommunikation & Backend:** `redis` (Server) und Python-Client `redis-py` (`redis` auf PyPI) – für die MCP-Nachrichtenvermittlung. `grpcio` und `grpcio-tools` – für die gRPC Schnittstelle (Service Definition in `.proto` und Code-Gen für Python Stubs). Dies ermöglicht die Anbindung externer Clients. (Optional kann `googleapis-common-protos` installiert werden, abhängig vom Proto-Inhalt).

* **Daten & Kontext:** `faiss-cpu` – FAISS Vektorindex für Kontext-Suche. `numpy` – für Vektormathematik. Mögliche Embedding-Modelle: z.B. `sentence-transformers` (für einen einfachen Universal-Embedder) oder direkt `transformers` falls ein spezifischer Embeddingsmodel (wie `intfloat/e5-small` etc.) genutzt wird. Für erste Tests kann man auch einen einfachen TF-IDF nehmen (`scikit-learn`) oder Dummy-Kontext. `PyYAML` oder `python-dotenv` – zum Laden von Konfig (z.B. Pfade, API-Keys) aus Dateien.

* **DevOps & Sonstiges:** `uvloop` (kann gRPC Server beschleunigen, optional), `click` oder `typer` (für CLI-Scripts, z.B. zum Index bauen offline), `pydantic` (für strukturierte Config/Modelldefinitionen), aber diese sind optional. Für die Websuche-Komponente: `requests` oder `httpx` für API Calls, eventuell Bright Data spezifische SDKs falls verfügbar. Mögliche weitere: `langchain` oder `langchain_mcp_adapters` (wie im Bright Data Beispiel), aber das wäre wahrscheinlich overkill für unsere minimal funktionsfähige Architektur.

**Initiale `requirements.in`:** (Ausschnitt der wichtigsten Abhängigkeiten)

```text
grpcio==1.56.0           # gRPC framework for Python
grpcio-tools==1.56.0     # protoc codegen for Python
redis==4.5.5             # Redis client for Python
llama-cpp-python==0.3.9  # Llama.cpp Python bindings (CPU LLM inference)
transformers==4.41.2     # HuggingFace Transformers (Phi-3 integration):contentReference[oaicite:15]{index=15}
torch==2.0.1             # PyTorch for model loading (CPU)
accelerate==0.21.0       # HF Accelerate (model offloading, optional):contentReference[oaicite:16]{index=16}
faiss-cpu==1.7.4         # FAISS for vector search
numpy==1.24.3            # NumPy for embeddings & math
sentence-transformers==2.2.2   # (Optional) for easy embedding models
```

*(Hinweis: Versionen sind beispielhaft; in der Praxis neueste kompatible wählen. Die Transformers-Version sollte >=4.41 sein für Phi-3-Unterstützung.)*

Aus dieser `requirements.in` kann via `pip-compile` ein `requirements.txt` generiert werden, das auch alle Unterabhängigkeiten pinnt. Zusätzlich werden auf den Hosts entsprechende systemabhängige Bibliotheken benötigt (z.B. build-essential, cmake für llama-cpp-python Build, etc., siehe nächster Abschnitt).

## Einrichtung und Setup pro Host

Nachfolgend die grundlegenden Schritte, um die Umgebung auf jedem Gerät aufzusetzen:

**Allgemeine Vorbereitung:** Alle Hosts sollten Python 3.10+ installiert haben (Phi-3 erfordert mind. 3.8). Ggf. müssen auf Raspberry Pi fehlende Build-Tools installiert werden, da einige Pakete (llama-cpp-python, faiss) auf ARM kompiliert werden müssen.

1. **Gemeinsames Repository einrichten:** Den Code (oben beschriebene Struktur) per git oder manuell auf alle Hosts verteilen. Oder z.B. auf dem Mac entwickeln und für Pi/T14s jeweils relevanten Teil kopieren. Empfohlen: ein *virtuelles Python-Environment* pro Host anlegen (`python3 -m venv .venv`), dann aktivieren und Requirements installieren.

2. **Redis-Server (MacBook):** Auf dem Mac entweder via Homebrew (`brew install redis && brew services start redis`) oder Docker (`docker run -p 6379:6379 redis:7.0`) starten. Verifizieren, dass Port 6379 erreichbar ist. In Firewall Einstellungen ggf. eingehenden Traffic auf 6379 erlauben im LAN. Zur Sicherheit kann ein Passwort in Redis konfiguriert werden (und in den Agents dann `redis.Redis(password=...)` genutzt werden).

3. **Orchestrator & Context-Builder Setup (MacBook):** Im Projektordner `Fluxibri/` auf dem Mac, im aktivierten venv: `pip install -r requirements.txt` (die zuvor erstellte). Dies installiert grpcio, redis-py, faiss-cpu etc. Falls FAISS auf Mac Probleme macht (manchmal braucht es `conda` oder brew), kann als Workaround der Context-Builder zunächst ohne FAISS laufen. Nach Installation: Mit `python orchestrator/orchestrator.py` starten. Dieser sollte den gRPC-Server eröffnen (z.B. loggen „gRPC listening on 0.0.0.0:50051“) und die Verbindung zu Redis testen. **Tipp:** Vor dem Start sicherstellen, dass die `service.proto` kompiliert wurde – per `python -m grpc_tools.protoc -I./proto --python_out=./orchestrator --grpc_python_out=./orchestrator proto/service.proto`. Dies erzeugt z.B. `service_pb2.py` und `service_pb2_grpc.py` im Orchestrator-Module. Alternativ kann man einen Code-Generator-Schritt ins Setup integrieren. Für Testzwecke kann man lokal schon einen Prompt an den gRPC senden (mit z.B. `grpcurl` CLI oder einem kleinen Python client using grpcio). **VS Code Integration:** Man könnte die gRPC-Schnittstelle in VS Code testen, etwa mit der *gRPC CLI* extension oder indem man ein einfaches Python-Script in VS Code Terminal ausführt, das den Stub aufruft. Wichtig ist, dass der **Proto-Vertrag** klar definiert und kompiliert ist, damit Client-Entwicklung einfach wird.

4. **LLM-Worker (Raspberry Pi – Phi-3):** Auf dem Pi ebenfalls Code/venv vorbereiten. Installation der Requirements: Beachte, dass `llama-cpp-python` evtl. auf ARM selbst gebaut wird – dafür müssen `cmake` und `gcc` vorhanden sein (`sudo apt-get install build-essential cmake`). Gleiches für `faiss-cpu` – aber falls nur der Orchestrator FAISS braucht, kann man auf dem Pi faiss auslassen (oder installieren, FAISS hat aber ARM support über pip? Falls nicht, könnte man notfalls den Context-Builder nicht auf Pi nutzen). Transformers/PyTorch auf ARM: man kann `pip install transformers torch` versuchen – es gibt torch whl für aarch64 (über pip oder via `pip install torch==2.0.0 --extra-index-url=https://download.pytorch.org/whl/cpu` falls nötig). Für unser Mini-Modell könnte man alternativ den Weg über GGUF + llama-cpp gehen, was auf dem Pi performanter sein dürfte. Angenommen, wir nutzen **llama.cpp mit GGUF**: Dann muss das Phi-3-Modell zunächst in GGUF quantisiert vorliegen. Microsoft hat einen GGUF-Export bereitgestellt, z.B. auf HuggingFace (`microsoft/Phi-3-mini-4k-instruct-gguf`). Dieses Modell (z.B. 4bit quantisiert \~2GB) wird in `workers/llm_small/model/` abgelegt. Der Worker-Code nutzt dann `llama_cpp.Llama(model_path=..., n_threads=4, n_ctx=4096)` um das Modell zu laden. **Start:** `python workers/llm_small/worker_small.py`. Der Worker verbindet sich zu Redis (Konfiguration z.B. via Umgebungsvariablen `REDIS_HOST`, `REDIS_PASS`) und subscribt auf `"requests:llm_small"`. Beim Test sollte der Orchestrator manuell einen Test-Job einstellen können (z.B. via Redis CLI `PUBLISH requests:llm_small "{'id':1,'prompt':'Hallo'}"`). Der Worker sollte den Prompt vom Modell beantworten (zunächst kann man zum Test auch eine Dummy-Antwort zurücksenden, um End-to-End zu prüfen). Sobald das klappt, kann man den echten Modellaufruf aktivieren.

5. **LLM-Worker (Lenovo T14s – Mistral):** Setup analog zum Pi. Auch hier venv, Requirements installieren. Auf x86\_64 gibt es fertige wheels: `llama-cpp-python` installiert i.d.R. problemlos. Das Mistral-7B-Modell sollte in quantisierter Form bereitliegen (ggf. vorher auf Mac quantisieren, oder direkt ein fertiges ggml/gguf von HuggingFace laden – es gibt community quantizations). 4-bit quantisiert (q4\_0 oder q4\_K) passt gut in 8GB RAM. Modell in `workers/llm_large/model/` speichern. Start mit `python workers/llm_large/worker_large.py`. Dieser lauscht auf `"requests:llm_large"`. Test analog: Dummy-Job über Redis schicken und Response abwarten. Beachte Performance: Der 7B braucht evtl. \~10-20 Sekunden pro Antwort (je nach Länge), was ok ist. Logging auf dem Worker soll zumindest laden des Modells bestätigen und eingehende Job-IDs ausgeben.

6. **Context-Builder-Agent:** Dieser kann wie erwähnt zunächst im Orchestrator-Prozess integriert sein, aber wenn separat: Auf dem MacBook venv laufen lassen: `python context_builder/context_agent.py`. Er könnte z.B. auf `"requests:context"` Channel warten. Der Orchestrator würde vor LLM-Aufruf einen Context-Job schicken, der Agent sucht (z.B. in `index.faiss`) und antwortet mit gefundenem Textsnippet. Anfangs kann man das vereinfachen: Statt direkt FAISS einzubinden, kann der Orchestrator auch eine lokale Funktion `get_relevant_docs(prompt)` nutzen, die aus einer kleinen vordefinierten Liste von Texten einen auswählt (hardgecodet). So wird der Ablauf schonmal hergestellt. Später ersetzt man die Implementation durch echten Vektor-Index.

7. **Integrationstests:** Sobald alle Komponenten laufen, sollte ein End-to-End-Test erfolgen. Vom VS Code aus (oder irgendeinem gRPC-Client) einen Beispiel-Prompt an den Orchestrator schicken und die Antwort loggen. Erwarteter Ablauf: Orchestrator loggt „Prompt empfangen“, schickt an llm\_small -> Worker\_small generiert Antwort („…“) -> Orchestrator erhält Antwort und gibt über gRPC zurück. Das muss einmal erfolgreich funktionieren (Happy Path). Danach kann man komplexere Dinge probieren, z.B. den Context-Flow dazunehmen oder die große Modellschleife forcieren (etwa indem man dem Orchestrator einen Parameter gibt „force\_large\_model“ im Prompt für Test).

Falls irgendwo Probleme auftreten, entsprechend Debugging: z.B. sicherstellen, dass Redis-Verbindungen klappen (evtl. Redis CLI Monitor verwenden um zu sehen ob Nachrichten durchgehen), gRPC errors abfangen (z.B. falsches Proto-Mapping). In dieser Phase auch darauf achten, dass *Fehlermeldungen sinnvoll zum Client propagiert* werden (z.B. wenn der Worker abstürzt, sollte Orchestrator einen Fehlercode senden statt ewig zu hängen).

## Priorisierte Entwicklungsreihenfolge

Um das Ziel in \~5 Stunden zu erreichen, wird schrittweise vorgegangen. Wichtige Milestones in sinnvoller Reihenfolge:

1. **Grundgerüst & Proto:** Zuerst die gRPC-Schnittstelle definieren (`service.proto` mit z.B. `rpc Generate(TextPrompt) returns (TextResponse)`). Dann Python-Code für Orchestrator-Gerüst erstellen: Lade Config, verbinde Redis, starte gRPC-Server mit dummy-Implementierung (z.B. prompt entgegennehmen und *statisch* `"Hello World"` zurückgeben). Dies stellt sicher, dass die **Client-Server-Kommunikation** (VS Code -> gRPC -> Antwort) prinzipiell funktioniert, bevor komplexe Logik hinzukommt.

2. **Redis MCP Routing (Dummy):** Implementiere im Orchestrator eine einfache Ausgabe eines Jobs in Redis und warte auf Antwort. Gleichzeitig einen kleinen **Test-Agenten** schreiben (kann sogar im Orchestrator-Code als separater Thread laufen), der auf denselben Channel hört und eine Dummy-Antwort zurückschickt. Damit kann man das Pub/Sub-Pattern verproben, ohne direkt die LLM-Modelle zu benötigen. Ziel: Orchestrator schickt z.B. `{"id":123,"prompt":"ping"}` auf `requests:test` und erhält auf `responses:123` ein `"pong"`. Dieser Schritt stellt die **Funktionalität der Message Control Plane** sicher.

3. **LLM-Worker Small integrieren:** Jetzt den echten `worker_small.py` auf dem Pi (oder testweise auch erstmal auf Mac) lauffähig machen. Dieser subscribed auf `requests:llm_small` und beim Eintreffen generiert er **vorerst eine Mock-Antwort** (z.B. `"[Phi-3 stub]"`). Orchestrator leitet echte gRPC-Prompts an `llm_small` weiter und gibt die Worker-Antwort an den Client. Test: Man sendet über gRPC, die Antwort kommt (vom Worker stub generiert). Dann **Modell laden** im Worker: Die Integration von Phi-3 (über `llama-cpp` oder HF Transformers) erfolgt, und man testet eine einfache Ausgabe (z.B. Prompt: "Hallo", bekommt sinnvolle Antwort). Hier kann iterativ vorgegangen werden – erst einmal Modell laden und 1-2 Tokens generieren (zur Verifizierug), dann Parameter wie `max_tokens`, `temperature` etc. einstellen.

4. **LLM-Worker Large integrieren:** Parallel oder nach Erfolg mit dem kleinen Modell, den großen Worker auf dem T14s aufsetzen. Ebenfalls erst als Stub testen (identisch zu Step 3), dann das Mistral-Modell laden. Da hier mehr Risiko von Fehlern (Speicherengpässe, Performance) besteht, diesen Schritt sorgfältig beobachten. Ggf. quantisiertes Modell vorher auf Mac testen. Wenn Mistral auf T14s läuft (auch wenn langsam), ist der Kern erreicht. Orchestrator kann nun (vielleicht per Parameter im Prompt) entscheiden, welchen Channel er nutzt – zu Testzwecken könnte man zwei RPC-Methoden machen wie `GenerateSmall` und `GenerateLarge`, oder einen optionalen Flag im Request. Später kann das intern mit einer intelligenteren Logik (Heuristiken, length of prompt, etc.) entschieden werden.

5. **Context-Builder (einfach):** Einen ersten *rudimentären* Context-Lookup integrieren. Z.B. eine Liste von testbaren Frage-Antwort-Paaren hardcoden, oder einen mini-FAISS-Index mit 2-3 Sätzen erstellen. Im Orchestrator-Flow vor dem LLM-Call: den Prompt prüfen, den Context-Agent fragen (der entweder im gleichen Prozess oder via Redis antwortet), und falls etwas gefunden wird, den Prompt modifizieren (z.B. als System-Message oder ans Ende anfügen: `"Relevant info: ..."`). Dann ans LLM schicken. Testen, dass der LLM-Worker den angehängten Kontext beachtet (ggf. im Promptvorlage sicherstellen, dass er es als Info interpretiert).

6. **gRPC-Client Test & VS Code Anbindung:** Zu diesem Zeitpunkt sollte man das Gesamtsystem einmal aus VS Code heraus benutzen. Entweder mittels eines einfachen Python-Skripts mit `grpcio` Stub als Client, oder via Tools wie `grpcurl` oder einer VS Code Extension. Testfrage stellen, Antwort betrachten. Idealerweise funktioniert: *Prompt -> kleiner LLM -> Antwort*. Dann testweise kompliziertere Frage, evtl. manuell aus Orchestrator heraus forciert, *Prompt -> großer LLM -> Antwort*. Die VS Code Integration kann auch bedeuten, dass ein Kollege in VS Code z.B. mittels Jupyter-Notebook oder REST proxy das gRPC antriggert – Hauptsache die Schnittstelle ist handhabbar. Dokumentiere kurz im README, wie man z.B. mit `grpcurl` einen Call absetzt, damit das Team es leicht nachstellen kann.

7. **Feinschliff & Doku:** Zum Abschluss die Codebasis aufräumen (überall error-handling einbauen, z.B. wenn ein Agent nicht antwortet nach Timeout – dann Timeout-Fehler zurückgeben; Logging konsistent machen). Die **Dateistruktur im Repository** finalisieren (unnötige Dateien raus, README mit Startanweisungen ergänzen). Auch notieren, wie man neue Modelle integrieren würde (z.B. Ort für Modelldateien). Kurze Hinweise, wie die Modularität Energie spart (z.B. könnte man den Mistral-Worker nur bei Bedarf starten, um Strom zu sparen – z.B. via API Trigger).

8. **(Optional) Bright Data MCP Vorbereitung:** Wenn Zeit übrig ist oder als nächster Schritt nach dem Kern: Bright Data Account anlegen, die benötigten **Tokens** besorgen und Node MCP-Server installieren. In den Websearch-Agent Code den JSON-RPC Call vorbereiten, z.B. eine Funktion `search(query)` die einen Request an den MCP schickt (z.B. via `requests.post` oder dem provided `langchain_mcp_adapters`). Einen Mini-Flow integrieren: Wenn der Prompt eine bestimmte Form hat (z.B. beginnt mit "Search:"), dann soll Orchestrator den Websearch-Agent bemühen, bevor er ans LLM geht. Dieser Teil ist Bonus und kann nach der Session fertiggestellt werden, da er externen Setup-Aufwand hat.

Mit dieser Priorisierung wird zuerst die **Kommunikation und Basisfunktion** sichergestellt, dann sukzessive die *KI-Funktionalität* ergänzt. So ist gewährleistet, dass am Ende der Session zumindest ein einfacher Prompt durch das System fließt und beantwortet wird – auf diese Grundlage kann man anschließend aufbauen (Modellfeintuning, mehr Tools einbinden, Optimierungen wie parallele Verarbeitung mit vLLM, etc.). Viel Erfolg bei der Umsetzung! 🚀

**Kurz vorweg:** Wir starten heute Abend „grüne Wiese 2.0“: alles, was aus den letzten Analysen bewährt bleibt, halten wir – alles andere bauen wir moderner, klarer und stromsparender neu. Wichtigste Eckpunkte: **Phi-3 Mini (3.8 B) als permanenter Routing/Review-Worker**, **Mistral 7B als „Big Expert“**, **Redis Queues + gRPC** als schnelles LAN-Nervensystem, ein **Context-Service auf FAISS (später LightRAG)**, dazu ein **Webrecherche-Agent via Bright Data**.
Hardware‐Rollen: **Raspberry Pi 5 (16 GB)** = Orchestrator + Redis, **Lenovo T14s (AMD, 8 GB RAM)** = Big-LLM-Worker (CPU + iGPU, llama-cpp q4\_K\_M), **MacBook Pro (2016, Intel)** = Embedding/Context/Utility-Worker. Damit können wir in 5–6 Stunden einen ersten End-to-End-Prototyp anwerfen.

---

## 1 | Bisherige Erkenntnisse – Kurz­review

| Thema                | Ergebnis                                                                                                                | Quelle                  |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------- | ----------------------- |
| **Kleine Modelle**   | *Phi-3-Mini-128k-Instruct* bietet \~7 GPT-4-Turbo-Score bei 3.8 B Parametern, Quant-GGUF verfügbar → 2 GB RAM auf Pi 5. | ([Hugging Face][1])     |
| **Große Modelle**    | *Mistral 7B* schlägt Llama-2-13B in MMLU & GSM8K, in 4-bit ≈ 3.5 GB RAM.                                                | ([Mistral AI][2])       |
| **CPU-Inference**    | `llama-cpp-python` mit q4\_K\_M erzielt \~10-15 tok/s auf Ryzen 7 PRO 6850U (T14s).                                     | ([GitHub][3])           |
| **PagedAttention**   | vLLM bringt 3-4× Durchsatz per Continuous-Batching; nützlich, wenn wir später GPU-Worker betreiben.                     | ([docs.vllm.ai][4])     |
| **Vector Search**    | FAISS bleibt Industriestandard für Milliarden-Scale-Ähnlichkeitssuche; GPU-Beschleunigung möglich.                      | ([GitHub][5])           |
| **Embeddings**       | `intfloat/e5-small-v2` (384-dim) ist leicht & performant, gut für CPU-Inference.                                        | ([Hugging Face][6])     |
| **gRPC-Vorteil**     | HTTP/2 + Protobuf liefert bis zu 7× weniger Latenz als REST in Microservices.                                           | ([Medium][7])           |
| **Redis Streams**    | Best-Practice für Micro-Queueing; Pub/Sub nutzbar für Echtzeit-Events.                                                  | ([RisingWave][8])       |
| **Web-MCP**          | Bright Data bietet KYC-konformen Proxy + Scraper-API inkl. JS-Rendering.                                                | ([Bright Data][9])      |
| **PyTorch auf Pi 5** | Vor-kompilierte wheels für ARM64 verfügbar; torch 2.0 CPU-only genügt für Embeddings.                                   | ([qengineering.eu][10]) |

---

## 2 | Abgespeckte Architektur (Sprint 0)

### Hardware-Topologie

| Gerät                      | Rolle                  | Hauptprozesse                                                               |
| -------------------------- | ---------------------- | --------------------------------------------------------------------------- |
| **Raspberry Pi 5 (16 GB)** | Orchestrator · Redis   | `orchestrator.py`, `redis-server`, `grpc-gateway`, `energy-daemon` (später) |
| **Lenovo T14s (AMD)**      | Big-LLM-Worker         | `mistral_worker.py` (llama-cpp), optional `vllm_server`                     |
| **MacBook Pro 2016**       | Utility/Context-Worker | `embedding_worker.py`, `context_builder.py`, `websearch_agent.py`           |

> *Anbindung*: alles via LAN/Wi-Fi, Port-Schema (siehe Ordner `infra/ports.yaml`).

### Dienstebus

```
          ┌────────────┐
          │ gRPC-Gate  │  (Pi 5)
          └────┬───────┘
               │  ➜ request
         ╔═════╧═════╗  Redis Streams
         ║ orchestr. ║
         ╚══╤══╤══╤══╝
            │  │  │
 Cmd->Mistral│  │Search
         Phi-3│  │Context
```

* **Streams**

  * `inbox.requests` → alle neuen Calls
  * `jobs.small` → Phi-3
  * `jobs.big` → Mistral
  * `jobs.ctx` → Context Builder
  * `jobs.web` → BrightData-Agent
  * `results.*` → Antworten nach Request-ID

---

## 3 | Repo-Layout (grüne Wiese)

```
Fluxibri/
├─ infra/
│  ├─ docker/          # später container
│  ├─ ports.yaml       # Port-Konventionen
│  └─ compose.yml      # optional
├─ orchestrator/
│  ├─ core.py          # Routing + energy policies
│  ├─ grpc_api.proto
│  └─ config.yaml      # Pfade, Schwellen
├─ workers/
│  ├─ small_phi/       # Phi-3 on-Pi
│  │  └─ worker.py
│  ├─ big_mistral/     # Mistral on T14s
│  │  └─ worker.py
│  ├─ context/
│  │  ├─ builder.py
│  │  └─ index.faiss
│  └─ websearch/
│     └─ agent.py
├─ embeddings/
│  └─ models/          # e5-small-v2 etc.
├─ scripts/
│  ├─ bootstrap.sh
│  └─ benchmarks.ipynb
└─ requirements.in
```

---

## 4 | `requirements.in` (neu)

```text
# core
grpcio==1.62.1
grpcio-tools==1.62.1
redis==5.0.1
PyYAML==6.0.1

# orchestration helpers
pydantic>=2.6
rich==13.7.1            # pretty logs
aiohttp==3.9.5

# LLM inference
llama-cpp-python==0.2.67.post1   # q4_K_M + server mode :contentReference[oaicite:10]{index=10}
vllm==0.4.2                      # optional fast-path :contentReference[oaicite:11]{index=11}
transformers==4.41.2
torch==2.0.1; platform_machine=="aarch64"  # extras=["cpu"]
torch==2.1.2; platform_system!="Linux" and platform_machine!="aarch64"

# RAG
faiss-cpu==1.7.4                 # :contentReference[oaicite:12]{index=12}
sentence-transformers==2.2.2
numpy>=1.26

# web search
brightdata==0.9.3                # thin-wrapper SDK :contentReference[oaicite:13]{index=13}
beautifulsoup4==4.12.3
selectolax==0.3.20

# monitoring
prometheus-client==0.20.0
```

> **Tipp:** auf dem Pi 5 zuerst `pip install --no-binary :all: faiss-cpu` kann dauern; wheel-Build statt Source spart Zeit.

---

## 5 | Konkretes Abend-Backlog (\~5 h)

| Nr     | Dauer  | Aufgabe                                                                                            | Host    | Dateien                                               |
| ------ | ------ | -------------------------------------------------------------------------------------------------- | ------- | ----------------------------------------------------- |
| **0**  | 15 min | *Repo-Gerüst klonen & Ordner anlegen*                                                              | Pi 5    | `mkdir -p Fluxibri/{infra,orchestrator,workers,...}` |
| **1**  | 30 min | Redis 7 über `apt` installieren, Streams aktivieren (`appendonly yes`)                             | Pi 5    |                                                       |
| **2**  | 45 min | `grpc_api.proto` entwerfen → Methoden: `Chat`, `CompleteCode`, `SearchWeb`, `GetStatus`            | Pi 5    | `orchestrator/grpc_api.proto`                         |
| **3**  | 60 min | Orchestrator-Stub (`core.py`):  ⬩ gRPC-Server ⬩ Request ➜ Streams ⬩ Poll `results.*`               | Pi 5    | `orchestrator/core.py`                                |
| **4**  | 40 min | **Small LLM-Worker**: load Phi-3-Mini-GGUF via llama-cpp; Worker loop `jobs.small`                 | Pi 5    | `workers/small_phi/worker.py`                         |
| **5**  | 60 min | **Big LLM-Worker** auf T14s: install llama-cpp, download Mistral-7B-q4\_K\_M, subscribe `jobs.big` | T14s    | `workers/big_mistral/worker.py`                       |
| **6**  | 35 min | **Context Builder** (FAISS) initial: index 3–5 Test-Docs; RESTless loop `jobs.ctx`                 | MacBook | `workers/context/builder.py`                          |
| **7**  | 30 min | **Websearch Agent**: BrightData quick-query endpoint; place HTML in `jobs.web` result              | MacBook | `workers/websearch/agent.py`                          |
| **8**  | 20 min | Minimal **Cline Test-Client** (Python) → send `Chat` ➜ print stream                                | any     | `scripts/cli_client.py`                               |
| **9**  | 25 min | Smoke-Test Flow: Client → Orchestrator → Phi-3 only → Antwort zurück                               | —       | Logs OK                                               |
| **10** | 30 min | Add `--use_big` flag im Client ⇒ Orchestrator route zu Mistral-Worker                              | —       | Verify speed/latency                                  |

> **Zwischenziel 23:00 Uhr:** Antwortfluss für beide Modellwege funktioniert; Context & Websearch-Agent werden erkannt (noch keine RAG-Einbindung).

---

## 6 | Nächste 48 h (Ausblick)

1. **RAG-Integration**: vor Phi-3-Routing Ergebnis in Prompt injizieren.
2. **Prometheus-Metriken**: Latenz je Stream, Token/s, Queue-Größen.
3. **Energy-Policy-Skeleton**: Dummy JSON `power_mode=ECO|PERF`.
4. **Docker-Compose** für Workers (leichtes Umziehen).
5. **VS Code Cline-Plugin** mit gRPC-Client-stub.

---

## 7 | Offene Punkte / To-Do-Liste

* **LightRAG** PoC nach stabiler FAISS-Version.
* **vLLM** testen, falls T14s später via eGPU 3060 aufgerüstet wird.
* **Wake-on-LAN** Skript, um T14s nur bei Big-Jobs zu wecken.
* **AuthN/Z**: mTLS zwischen Clients ↔ Orchestrator.
* **Docs**: `README.md` & mermaid-Diagramme für Contributor-Onboarding.

---

Mit diesem Fahrplan hast du heute Abend einen schlanken, *but working* llm\_local-Proto, der sich nahtlos erweitern lässt – und alles bereits abgestimmt auf dein CO₂-Spar-Mantra. Viel Spaß beim Hacken 🚀

[1]: https://huggingface.co/QuantFactory/Phi-3-mini-128k-instruct-GGUF?utm_source=chatgpt.com "QuantFactory/Phi-3-mini-128k-instruct-GGUF - Hugging Face"
[2]: https://mistral.ai/news/announcing-mistral-7b?utm_source=chatgpt.com "Mistral 7B"
[3]: https://github.com/abetlen/llama-cpp-python/issues/49?utm_source=chatgpt.com "Incredibly slow response time #49 - abetlen/llama-cpp-python - GitHub"
[4]: https://docs.vllm.ai/?utm_source=chatgpt.com "vLLM - vLLM"
[5]: https://github.com/facebookresearch/faiss?utm_source=chatgpt.com "facebookresearch/faiss: A library for efficient similarity ... - GitHub"
[6]: https://huggingface.co/intfloat/e5-small-v2?utm_source=chatgpt.com "intfloat/e5-small-v2 - Hugging Face"
[7]: https://medium.com/%40EmperorRXF/evaluating-performance-of-rest-vs-grpc-1b8bdf0b22da?utm_source=chatgpt.com "Evaluating Performance of REST vs. gRPC | by Ruwan Fernando"
[8]: https://risingwave.com/blog/google-cloud-pub-sub-vs-redis-streams-pros-and-cons/?utm_source=chatgpt.com "Google Cloud Pub/Sub vs Redis Streams: Pros and Cons"
[9]: https://brightdata.com/blog/ai/web-scraping-with-mcp?utm_source=chatgpt.com "Web Scraping With MCP Servers: A Step-by-Step Guide - Bright Data"
[10]: https://qengineering.eu/install%20pytorch%20on%20raspberry%20pi%205.html?utm_source=chatgpt.com "Install PyTorch on Raspberry Pi 5 - Q-engineering"


Kurz vorab – das Kernproblem:
pip-tools 7.4.1 versteht sich nicht mehr mit pip ≥ 25. Seit pip 25 wurde die interne API (find_all_candidates.cache_clear) entfernt/umgebaut, weshalb pip-compile beim Sammeln der Hashes crasht – siehe die offenen Issues und Changelogs 
GitHub
GitHub
. Es gibt zwar schon einen Fix auf main, aber noch keine releasede Version > 7.4.1. Das erzeugt gerade unsere Endlosschleife.

Mein Denkprozess – „Was lernen wir daraus?“
Funktionen vs. Wartungskosten abwägen

Hash-Lockfiles sind super für Repro – kosten aber Zeit (→Langsame CI) und brechen, wenn das Tooling stale ist.

Für ein Schnellstart-/Hackathon-Setup (heute Abend 5-6 h) reicht erst einmal ein weiches Lock (=keine Hashes, nur Versions-Pins), damit wir loslegen können und nicht am Package Manager hängen.

Green-Field nutzen

Wir haben keinerlei Legacy-Constraints – also lieber Poetry 1.8+ (aktuell stabil, locked, hash-basiert, aber funktioniert mit pip 25) 
PyPI
.

Poetry erzeugt poetry.lock, kümmert sich um Virtualenvs und ist auf allen drei Hosts identisch zu bedienen.

Hardware-Verteilung bedenken

T14s (8 GB RAM, iGPU) bekommt Big-Worker (Mistral 7B‐Q4_0), läuft via llama-cpp-python CPU-backend + --n-gpu-layers 35 falls ROCm/(amdgpu) später funktioniert.

MacBook Pro (Intel) → kleine Helfer-AGENTen (Context-Builder, CLI-Tools, evtl. Phi-3 Review-Worker).

Raspberry Pi 5 (16 GB) → Orchestrator, Redis (läuft schon), gRPC-Gateway, Energie-Daemon.

MVP-Leitplanken

Heute kein Bright-Data-Web-Agent ⇒ Fokus auf End-to-End LLM-Pipeline.

Ziel: „Prompt rein → Antwort raus“ via gRPC + Redis Queues, mit Routing-Stub (noch heuristisch) zwischen Phi-3 und Mistral.

Gangbarer Weg (Stand heute)
0 | Repository & Grundgerüst
bash
Kopieren
Bearbeiten
# T14s & MacBook  •  in $HOME/code
git clone https://github.com/<you>/Fluxibri.git
cd Fluxibri
Ordnerstruktur (minimal)

go
Kopieren
Bearbeiten
Fluxibri/
├─ pyproject.toml        ← Poetry ↑
├─ Fluxibri/            ← Python package
│  ├─ orchestrator.py
│  ├─ rpc/               ← gRPC stubs
│  └─ workers/
│     ├─ big_llm_worker.py
│     ├─ small_llm_worker.py
│     └─ context_builder.py
├─ scripts/
│  ├─ smoke_gprc.py
│  └─ smoke_redis.py
└─ README.md
1 | Poetry install & Basispakete
bash
Kopieren
Bearbeiten
# einmalig (pro Host)
curl -sSL https://install.python-poetry.org | python3 -
# sicherstellen, dass poetry im PATH ist, ggf. terminal neu laden
poetry --version   # >=1.8

# Projekt-Venv & Lockerstellung
poetry init --no-interaction
poetry add grpcio@1.62.1 grpcio-tools@1.62.1 redis@4.5.5 \
           llama-cpp-python@0.3.9 transformers@4.41.2 torch@2.0.1 \
           accelerate@0.21.0 faiss-cpu@1.7.4 sentence-transformers@2.2.2

poetry lock  # erstellt poetry.lock (mit Hashes, funktioniert mit pip25)
Warum grpc 1.62.1? 1.63 hat noch Edge-Bugs beim Code-Gen unter macOS .

2 | Smoke-Tests
bash
Kopieren
Bearbeiten
poetry run python scripts/smoke_redis.py   # ➜ PONG
poetry run python scripts/smoke_gprc.py    # ➜ OK  (Empty Ping)
Beispiel scripts/smoke_gprc.py:

python
Kopieren
Bearbeiten
import grpc, rpc.ping_pb2 as pb2, rpc.ping_pb2_grpc as pb2_grpc
channel = grpc.insecure_channel("raspi5:50051")
stub = pb2_grpc.HealthStub(channel)
resp = stub.Ping(pb2.Empty())
print("gRPC Ping:", resp)   # Erwartet → "pong"
3 | Worker-Skeletons starten
bash
Kopieren
Bearbeiten
# Raspi5
poetry run python Fluxibri/orchestrator.py

# T14s  (Big-Worker, braucht mehrere Threads – set env!)
POETRY_VIRTUALENVS_IN_PROJECT=true poetry shell
export OMP_NUM_THREADS=8
python Fluxibri/workers/big_llm_worker.py --model ~/models/mistral-7b.Q4_0.gguf

# MacBook (Small-Worker + Context)
poetry run python Fluxibri/workers/small_llm_worker.py --model ~/models/phi-3-mini.Q4_0.gguf
poetry run python Fluxibri/workers/context_builder.py --index ./index/faiss
4 | End-to-End Probe
bash
Kopieren
Bearbeiten
# VS Code mit einfachem Test-Client oder:
echo "How does Redis pub/sub work?" \
  | poetry run python Fluxibri/tools/cli_chat.py
Erwartung: Orchestrator routet an Phi-3, Antwort zurück via gRPC → stdout.

Warum nicht einfach „neuste Versionen“?
Punkt	weiche Pins (>=)	harte Pins (==)
Reproduzierbarkeit	❌ „it works on my machine“	✅ identisch
Up-to-date Security	✅ ja	❌ evtl. veraltet
Breakage-Risiko	hoch bei optionalen C-EXTs (FAISS, llama-cpp)	moderat
Setup-Speed	schnell (kein compile)	schnell, aber evtl. Konflikte
Aufwand für CI	gering	mittel (Lockfile updaten)

Kompromiss für Fluxibri:

Main-branch → semver-Caret (^4.41) → frische Dev-Umgebung.

Stable Tag / Prod-Deploy → poetry lock committen → deterministisch.

Nächste Mini-Aufgaben (Schritt-für-Schritt)
(Du jetzt):
Poetry installieren, poetry add durchlaufen lassen, Smoke-Tests grün machen.

Als Nächstes (wenn grün):
Big-Worker Prompt-Loop implementieren (erst basic no-stream).

Danach:
Routing-Heuristik orchestrator.route() – z. B. „Tokens > 512 → Mistral“.

Abendziel:
Frage aus VS Code → Antwort ≤ 10 s auf allen Hosts.

Ich halte diese Roadmap jetzt für „eingelockt“ und werde künftige Schritte daran messen. Lass mich wissen, sobald Smoke-Tests (Schritt 2) laufen – dann gehen wir zum nächsten Item !