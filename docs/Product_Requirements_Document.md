Produktanforderungsdokument (PRD) – Fluxibri

Datum: 02. 09. 2025 – Hamburg, Deutschland
Produkt: Fluxibri – Energy‑aware AI

1 Vision und Scope

Vision: Fluxibri verspricht lokal betriebene, private und energieeffiziente KI‑Dienste. Jede Node soll wie ein kleiner Kolibri arbeiten: lokal, agil und mit Energie aus erneuerbaren Quellen. Das Branding‑Dokument hebt hervor, dass der Name Fluxibri Technik ("Flux") und Natur ("Kolibri") vereint und damit Dynamik, Effizienz und Präzision suggeriert
GitHub
. Das langfristige Ziel ist ein federierter Verbund leichter LLM‑Knoten, die mit Solar‑ oder erneuerbarer Energie versorgt werden
GitHub
.

Scope (12–18 Monate):
– Energie‑Management: Lokale Steuerung der Energieflüsse und Optimierung der Auslastung von CPU/GPU‑Ressourcen.
– LLM‑Orchestrierung: Mehrere lokale LLM‑Instanzen (u. a. Mixture‑of‑Experts) verteilen Anfragen auf CPU und GPU; APEX‑Scheduler‑Ansätze (z. B. parallele CPU‑GPU‑Ausführung) steigern die Effizienz
arxiv.org
.
– RAG‑Engine: Lokale Retrieval‑Augmentation (Warp‑Core) mit YCbCr‑Speicherung der Embeddings, √N‑Baumstruktur und optionaler Hybrid‑Abfrage (BM25 + FAISS).
– CLI und VS‑Code‑Integration: Primäre Interfaces sind Kommandozeile und Cline‑Plug‑in; ein Web‑UI bleibt sekundär.
– Off‑Grid‑Betrieb: Offline‑Funktion für Inferenz und Retrieval; optionale Internet‑Plugins (Office 365 etc.) dürfen zugeschaltet werden.

Out‑of‑Scope: Early‑Releases verzichten auf eine umfassende grafische Oberfläche; UX‑Themen (Onboarding, Tutorial‑Flows) werden nachgereicht. Nicht geplant sind cloudbasierte Dienste; die Plattform konzentriert sich auf lokale Installation.

2 Zielgruppen und Use‑Cases

Primäre Nutzergruppen: Makers, prosumierende Privathaushalte, kleine und mittlere Unternehmen (IT‑SMB), Edge‑/IoT‑Entwickler und Forschungseinrichtungen. Alle profitieren von lokaler KI, Datenschutz und der Möglichkeit, Energie aus eigener Solargenerierung zu nutzen
GitHub
.

Jobs‑to‑be‑done:
– Lokaler RAG‑Assistent: Dokumente durchsuchen und beantworten (FAQs, Berichte) ohne Cloud.
– Verteilte Inferenz: MoE‑LLMs orchestrieren Anfragen über mehrere Geräte im Netzwerk; Energie‑Budget entscheidet, ob GPU oder CPU verwendet wird.
– Batch‑Antworten und Evaluation: Daten‑Extraktion und Analyse lokal; Messung von Zeitersparnis gegenüber Cloud‑Diensten.
– Off‑Grid‑Home‑Office: Codier‑ oder Design‑Assistent läuft auf Balkon‑PV‑Power
GitHub
.

Priorisierte Flows (1 = höchste Priorität):

Priorität	End‑to‑End‑Flow	Bemerkung
1	Distributed MoE‑Inferenz	Energie‑bewusste Orchestrierung von CPU/GPU‑Ressourcen; power‑aware Scheduler trifft Pausen‑ oder Abbruchentscheidung.
2	Lokaler RAG	Retrieval aus YCbCr‑Speicher; optionaler Hybrid‑Retriever (BM25 + FAISS) verbessert Präzision
chitika.com
.
3	Fluxibri CLI und VS‑Code Cline	Tools zur Verwaltung von Jobs, Modellen und Energie; Cline‑Integration vereinfacht den Workflow.
4	Batch‑Antworten & Evaluation	Off‑line Verarbeitungen; z. B. Dokumentenklassifizierung, Tabellen‑Extraktion.
5	Erweiterung via Plug‑ins	Externe Dienste (Office 365, Kalender) optional; strikte Datengrenzen beachten.

Offline‑Modus: Inferenz, lokale Retrieval‑Engine und Energie‑Management funktionieren ohne Internet. Optional dürfen Crawling‑Module und APIs zugeschaltet werden. Offline‑Verfügbarkeit ist kritisch für Datenschutz und remote‑Betrieb; keine externen API‑Abhängigkeiten für Kernfunktionen.

3 Wert und Erfolgskriterien

Messgrößen (KPIs):

Leistungs‑ und Qualitätsmetriken:

Recall@k / Precision@k / Mean Reciprocal Rank (MRR): Standardmetriken für Retrieval‑Augmented‑Generation
ridgerun.ai
. Recall@10 ≥ 0,85 und F1@10 ≥ 0,8 gelten als Release‑Gate.

P90‑Latenz: End‑to‑End‑Zeit (inkl. Orchestrator) pro Anfrage. Ziel < 200 ms wie im MVP‑Extension‑Dokument
GitHub
; optional 400 ms auf schwacher Hardware.

Tokens pro Joule (TPJ): Energieeffizienz = Anzahl generierter Tokens pro Joule; Ziel ist eine Verbesserung gegenüber Cloud‑LLMs um ≥ 30 %. Der NVIDIA‑Blog betont, dass Tokens per Joule ein sinnvolles Element moderner Energiebenchmarks ist
blogs.nvidia.com
.

mJ/Token & Gesamtenergie: Basierend auf Samsi et al. werden aktuell 3–6 Joule pro Token gemessen; umgerechnet ~7,6×10⁻⁹ kWh pro Token pro Milliarde Parameter
llmemissions.com
. Fluxibri strebt ≤ 3 J/Token beim Standardmodell an (durch Quantisierung & Scheduler).

Nutzerglück & NPS: Qualitative Messung (Net Promoter Score) aus Feedback der Node‑Betreiber.

Energie‑und Datenschutzmetriken:

Erneuerbare Nutzungsquote (kWh lokal vs. Netzbezug): Ziel: ≥ 70 % Solar‑oder erneuerbare Einspeisung (für Balkon‑PV 80 %
GitHub
).

Energie‑BudgetmJ: Parameter power_budget_mJ im Scheduler; Nutzer können mJ‑Grenzen definieren (MVP v0.3).

Zero‑Knowledge Toggle: Option für verschlüsselte Chat‑Logs (AES‑256)
GitHub
; Aktivierung erhöht Latenz um < 5 %.

Release‑Blocking‑Gate: Der Dienst wird nicht veröffentlicht, wenn P90‑Latenz > 1,5 s, Recall@10 < 0,85 oder Energieeffizienz < 80 % des Zielwerts. Die Benchmarks HotpotQA, Natural Questions und MS MARCO dienen als Goldstandard
hotpotqa.github.io
research.google
microsoft.github.io
.

4 System & Architektur

Unterstützte Plattformen:
– Ubuntu amd64 & arm64 (Raspberry Pi 5) als primäre Zielsysteme.
– RTX/AMD‑GPU‑Rechner; Jetson‑Geräte sekundär.
– Geräte mit weniger als 4 GB RAM werden nicht offiziell unterstützt.

Deployment‑Modi:
– Bare‑metal‑CLI: Standardinstallation via setup_fluxibri.sh und Go‑Binaries; optional Docker‑Compose für Entwickler.
– Verteilte Orchestrierung: Späterer Support für Kubernetes/Swarm; orchestriert mehrere Nodes über gRPC.
– Local Model Registry: fluxibri pull lädt Modelle via HTTP und verifiziert SHA‑256‑Prüfsummen
GitHub
; unterstützt Resume, optional lokale Registry.

APIs / Interfaces:
– External: Fast‑HTTP/REST API, kompatibel mit OpenAI‑Protokoll; GraphQL optional.
– Internal: gRPC für Node‑Node‑Kommunikation; Redis‑Stack (Pub/Sub, Streams) für Warteschlangen; WebRTC für P2P‑Datenströme.

Hardware‑Orchestrierung: Die Architektur aus der MVP‑Extension v0.3 steuert Offline‑Encoder, Online‑Retrieval, LLM‑Engine und Power‑Monitor (NVML) über einen QoS‑Governor
GitHub
. Der QoS‑Governor prüft fortlaufend den Energieverbrauch und steuert den Quantisierungslevel und das Refinement des Retrievals (Y‑only vs. CbCr‑Decodierung).

5 Warp‑Core Retrieval

Speicherdesign:
– YCbCr MP4 + √N‑Baum: Embeddings werden als Y (Helligkeitskomponente) und optional Cb/Cr in MP4‑Dateien gespeichert. Top‑k‑Suche nutzt nur Y, um Energie und I/O zu sparen; Fein‑Suche dekodiert die CbCr‑Komponenten
GitHub

6 CLI/TUI Observability & Resilience (Addendum)

Reliable install and ops flows are a core product requirement: users must always see what is happening, and be able to stop it safely.

Scope (release‑gated):
– Live streaming logs for Doctor/Check/Build/Compose/Self‑Check with low latency.
– Persistent per‑run transcript for Quick Up (`logs/quickup_YYYYMMDD‑HHMMSS.log`).
– Automatic PTY→pipes fallback when no output is received for several seconds; heuristics for known terminals (e.g., VS Code) choose pipes by default.
– Soft/Hard abort semantics: `q/Esc` then `y` to cancel gracefully; `Q` to force kill.
– Step banner above the viewport (“Current Step: …”) to avoid confusion from earlier lines.

KPIs (TUI):
– p95 time‑to‑first‑log < 500 ms after child start.
– No UI busy‑loop: TUI CPU < 5 % on a typical dev machine while idle.
– 100 % of Quick Up runs produce a transcript file.
– Abort latency: soft abort < 1 s, hard abort < 300 ms.

Future (12–18 M):
– Persist logs for all Ops TUIs (Doctor/Self‑Check/Dev‑Stack) with optional JSON‑lines markers for machine parsing.
– Configurable flush intervals per tool; auto‑tuning based on throughput.
– Structured health summaries appended to transcripts (component status, ports, endpoints).

Takeaway: Observability is a product feature. A resilient TUI reduces failure ambiguity, speeds support, and aligns with the PRD’s local‑first, developer‑friendly goals.
.
– Fallback Store: Solange Warp‑Core experimentell ist, dienen FAISS (dichter Vektorindex) und Parquet‑Tabellen als Backup. Hybrid‑Retrieval (BM25 + FAISS) kombiniert exaktes Wort‑Matching und semantische Suche, wobei BM25 als präziser Filter fungiert und FAISS relevantere Ergebnisse liefert
chitika.com
.

Durability & Rebuild:
– Prüfsummen & Index Rebuild: Jeder MP4‑Block enthält SHA‑256‑Checksum; beim Start werden Stichproben validiert. Beschädigte Indexeinträge werden automatisch aus Backup‑Parquet rekonstruiert.
– Backup‑Strategie: Nightly‑Snapshots der Memvid‑Dateien auf ein zweites Laufwerk oder Netzspeicher; wöchentliche Vollbackups. Daten werden mit AES‑256 verschlüsselt; Off‑site‑Backups alle 30 Tage.
– Compaction: Wöchentliches "Compaction"‑Fenster, das ungenutzte oder veraltete Video‑Frames entfernt und die √N‑Baumstruktur neu balanciert.

Quality‑Tiers:
– Standardfall: Y‑only Retrieval (qualitativ hochwertig bei Recall‑Loss ≤ 2 %)
GitHub
.
– Y + CbCr (4:2:0): Aktiviert, wenn Recall < 0,85 oder die Energie‑Budget‑Grenze es erlaubt.
– Übergangsregeln: QoS‑Governor analysiert Recall und Energie pro Anfrage; wenn Energie reichlich vorhanden, wird der komplette Vektor rekonstruiert, ansonsten bleibt es bei Y‑Only.

6 Honey Badger Orchestrator

Scheduling‑Ziel: Priorisierung des Energie‑Budgets. Latente, energieintensive Aufgaben werden nur ausgeführt, wenn ausreichend Solar‑ oder Batterie‑Kapazität vorhanden ist. Ist dies nicht der Fall, werden Tasks pausiert, in die Warteschlange verschoben oder abgebrochen; der Nutzer entscheidet per Policy.

Telemetrie‑Metriken:
– NVML‑Power: nvmlDeviceGetTotalEnergyConsumption liefert den Energieverbrauch in mJ
ml.energy
. Bei älteren GPUs muss nvmlDeviceGetPowerUsage gepollt und integriert werden.
– Temperatur & Auslastung: NVML liefert GPU‑Temperaturen; CPU‑Auslastung via sysfs.
– Tokens/Joule: Scheduler teilt consumed_energy durch generierte Tokens; Werte dienen zum Vergleich verschiedener Modelle.
– RAM‑Usage: Monitoring via psutil; verwendet zur frühzeitigen Vermeidung von OOM‑Situationen.
– Latency‑Tracing: Messen der P90‑Latenz pro Pipeline‑Abschnitt (RAG vs. LLM).

Fehler‑ und Retry‑Strategien:
– Circuit‑Breaker: Wie das Azure‑Pattern beschreibt, verhindert ein Circuit‑Breaker, dass eine Operation bei wiederholten Fehlern endlos erneut versucht wird; er wechselt zwischen den Zuständen closed, open und half‑open, begrenzt den Fehlzähler und lässt nach einem Timeout langsam wieder Anfragen zu
learn.microsoft.com
.
– Bulkhead‑Pattern: Ressourcen werden partitioniert, um zu verhindern, dass der Ausfall eines Moduls andere Komponenten lahmlegt
cerbos.dev
.
– Timeouts & Retries mit Exponentiellem Backoff: Kurze Timeouts verhindern Ressourcensperren; bei transienten Fehlern wird mit exponentiellem Backoff erneut versucht. Strategien mit "Jitter" vermeiden Synchronisierung
cerbos.dev
.
– Self‑Healing / Failover: Bei GPU‑Überlast werden Jobs automatisch auf CPU verlegt; ein Health‑Check aktiviert inaktive Worker.
– Incident Response: Logs und Metriken werden zentral aggregiert; nach großen Störungen wird ein blameless post‑mortem durchgeführt
cerbos.dev
.

7 Modelle und Qualitätsbewertung

Default‑Modelle:

Kategorie	Modell	Begründung
SLM	Gemma 2B/7B (Google)	Geringer Verbrauch, multilingual, gut für Geräte mit 8–16 GB RAM
odsc.medium.com
.
SLM	Mistral 7B	Effizienter Decoder; starker Chat‑Generalist; unterstützt deutschsprachige Aufgaben
odsc.medium.com
.
SLM	Phi‑3 Mini (Microsoft)	Optimiert für Edge‑Geräte und IoT; geringe mJ/Token
odsc.medium.com
.
LLM‑MoE	Llama 3 low‑param	Für umfangreichere Anfragen; optional in MoE‑Architektur; offener Lizenzstatus abklären
odsc.medium.com
.
Low‑Power Vision	TinyLlama	Für Bild‑und Video‑Retrieval; Ressourcenarm
odsc.medium.com
.

Weitere Modelle (Gemma 2B/7B) können via fluxibri pull nachgeladen werden.

Evaluation & Benchmarks:
– Datasets: HotpotQA (Multi‑Hop‑Fragen)
hotpotqa.github.io
, Natural Questions
research.google
, MS MARCO V1 (Passage Ranking & Q&A)
microsoft.github.io
.
– Test‑Tags: unit – Funktionsprüfungen; integration – End‑to‑End‑Pfad inkl. Energy‑Budget; benchmark – Messung von Recall, P90‑Latenz, Tokens/Joule.
– Continuous Evaluation: Loader‑Skripte für die genannten Datensätze sind Teil des MVP v0.3
GitHub
. Tests laufen wöchentlich; Regressionen blockieren den Release.

8 Security & Privacy

Datengrenzen: Standardmäßig verarbeitet Fluxibri alle Daten strikt lokal; externe Plugins dürfen nur mit Zustimmung aktiviert werden.

TLS & Secrets:
– TLS überall: Geheimnisse (Passwörter, Tokens) dürfen niemals unverschlüsselt übertragen werden; die OWASP‑Cheat‑Sheet empfiehlt durchgängige TLS‑Verbindungen
cheatsheetseries.owasp.org
.
– Secrets‑Management: Alle Secrets (Redis‑Passwort, API‑Tokens, gRPC‑Zertifikate) werden in .env bzw. Secrets‑Manager gespeichert; sie unterliegen Lebenszyklus‑Regeln (Erstellung, Rotation, Widerruf). Backups der Secrets sind verschlüsselt und werden regelmäßig getestet
cheatsheetseries.owasp.org
.
– Mutual TLS & Certificates: Redis ≥ 6 unterstützt mTLS; es benötigt Zertifikat, Schlüssel und CA. Client‑Authentifizierung (tls-auth-clients) ist standardmäßig aktiv, kann aber konfiguriert werden
redis.io
.
– Minimum Defaults: TLS v1.2 oder höher, AES‑256‑GCM; strong cipher suites; separate certs für dev und prod.

PII & GDPR: Obwohl Daten lokal bleiben, sollten Mechanismen existieren, um personenbezogene Daten zu löschen, Log‑Rotation zu erzwingen und Einwilligungen zu dokumentieren. Die EDPB‑Guidance fordert Maßnahmen zur Risikobeurteilung und privacy‑by‑design
edpb.europa.eu
. Eine optionale "Erase"‑API ermöglicht den Nutzern das Löschen von Chat‑Histories.

9 UX & Konfiguration

Interfaces:
– CLI & VS‑Code Cline: Kern‑Bedienoberflächen für das Starten/Verwalten von Modellen, Jobs und Energie‑Parametern.
– Web‑UI Demo: Späterer Beta‑Release; zeigt grafisch Energieverbrauch, Recall und Latenz; bleibt optional.
– API: REST/GraphQL für externe Programme und Home‑Automation.

Konfigurationssurface: Vorschlag für konsolidierte .env/CLI‑Flags:

Parameter	Funktion
MODEL_REPO	Standard‑Modellrepository (z. B. https://huggingface.co).
POWER_BUDGET_MJ	Energie‑Budget pro Anfrage (mJ).
ENABLE_CITATION_TRACE	Exportiert Retrieval‑Graph als JSON‑LD.
ENABLE_TLS	Aktiviert TLS für alle Server.
REDIS_PASSWORD, REDIS_HOST, REDIS_PORT	Verbindungsdaten für interne Warteschlangen.
LLM_SERVER_ENDPOINT	Endpoint für remote Llama‑Server (falls genutzt).
MICRO_MODEL_REPO	Pfad zu Mikro‑Modellen für On‑Device‑LLMs.

Onboarding:
– Happy Path: setup_fluxibri.sh installiert Abhängigkeiten, startet Redis und initialisiert den Energy Manager.
– Quickstart‑Docs: Die README ist die Single Source of Truth; sie enthält Screenshots und ein 10‑Minuten‑Tutorial.
– Friction Measurement: User‑Feedback (GitHub Issues), Durchlaufzeit beim Setup, Fehlerquote beim ersten Start.

10 Distribution & DevOps

Installation:
– Scripted Setup: Shell‑ und Go‑Skripte für Linux; setup_fluxibri.sh bereitet das System vor.
– Container‑Images: Bereitstellung als Multi‑arch‑Images (amd64/arm64) im internen Registry.
– Package Manager: Längerfristig DEB/RPM‑Pakete und Homebrew Tap.

CI‑Quality‑Gates:
– Pre‑Commit Hooks: Linting (golangci‑lint), Formatierung, Spell‑Check.
– Static Analysis & Tests: CGO_ENABLED=1 go test -tags llama mit Coverage ≥ 80 %.
– Integration Tests: Pipeline‑Runs mit HotpotQA/NQ; Energie‑Budget‑Simulation; Secrets‑Scanning (verhindert Committing von Secrets).

Multi‑Arch Build Matrix: Build‑Jobs für amd64 und arm64; Cross‑Compilation mit go build und optional zig cc. Artefakte werden im Container‑Registry veröffentlicht.

11 Legal & Governance

Lizenzierung:
– Kern – Apache 2.0: Offene Lizenz mit Patentklausel; ermöglicht Nutzung und Modifikation.
– Kommerzielle Module: Proprietäre Add‑ons (z. B. Energiemarkt‑Integration) unter dualer Lizenz; Option für Dual‑Licensing für Integratoren
GitHub
.
– Open‑Model Weights: Nur Modelle mit offener Lizenz (Apache‑2.0, MIT, Llama Community License) werden gebündelt; kommerzielle Modelle nur als Download‑Option.

Marken & Branding: Die Markenanalyse zeigt keine Konflikte im EUIPO/DPMA; der Name ist einzigartig und prägnant
GitHub
. Das Branding betont Retro‑Modern‑Stil mit Kolibri‑Symbolen und Daten‑/Energie‑Fluss
GitHub
. Entwickler‑Dokumente müssen diesem Stil folgen.

Kooperative Rechtsform: Fluxibri wird als SCE‑Genossenschaft gegründet. Der Vorteil: Demokratische Mitbestimmung und Anschluss an europäische Energie‑Communities
GitHub
. Statuten sehen 30 Tsd € Kapital mit 25 % Einlagen vor
GitHub
.

Stakeholder: Gründungsmitglieder, Node‑Betreiber, Energietechnik‑Partner, Software‑Entwickler, Forschungspartner, Investoren.

12 Risiken & Roadmap

Technische Risiken & Mitigation:
– GPU‑Decode Bottleneck: Das YCbCr‑Format benötigt GPU‑Beschleunigung (cuFFT). Ausfall oder mangelnde Unterstützung kann Retrieval verlangsamen. Mitigation: Fallback auf CPU‑Decodierung; Benchmarking; Späterer Wechsel auf NVDec/FFmpeg.
– √N‑Baum‑Skalierung: Großes Datenvolumen könnte zu hohen Speicheranforderungen führen. Mitigation: Incremental Indexing & Sharding; Partitionierung über mehrere Nodes; regelmäßige Compaction.
– Redis‑Engpässe: Hohe Parallelität kann Redis überlasten; latente Operationen blockieren. Mitigation: Sharded Redis, Backpressure, Bulkheads & Circuit‑Breaker Patterns
cerbos.dev
.
– Sicherheitslücken: Unsichere Konfigurationen (z. B. offenes Redis ohne Passwort) führen zu Datenlecks. Mitigation: TLS everywhere
cheatsheetseries.owasp.org
, Secrets‑Rotation, Audits.
– Rechtliche Unsicherheiten bei DAO‑Elementen: Smart Contracts für Bonuspunkte sind rechtlich unklar
GitHub
. Mitigation: Start als klassische Genossenschaft; DAO‑Module nur optional.

Meilensteine:

Phase	Zeitraum	Exit‑Kriterien
MVP (v0.1)	0–6 Monate	Funktionsfähige CLI mit Model‑Pull, RAG‑Retrieval (FAISS fallback), LLM‑Inferenz, Solar‑Energy‑Manager.
Beta (v0.2)	6–12 Monate	Integration von Warp‑Core (YCbCr), QoS‑Governor, Telemetrie (NVML), HotpotQA/NQ‑Loader, AES‑256‑Chat‑Logs.
Extension (v0.3)	12–18 Monate	Power‑Budget‑API, Graph‑Trace‑Export, Support für KG²RAG, 32k‑Context, NVML Token/Joule‑Monitoring
GitHub
.
1.0 Release	18–24 Monate	Stabiler Betrieb auf 100‑300 Nodes, Web‑UI, Token‑Marketplace, Kooperative Registrierung abgeschlossen
GitHub
.

Takeaway: Fluxibri verbindet lokale, erneuerbare Energie mit modularer KI, um Souveränität und Effizienz zu maximieren. Dieses PRD fasst die Anforderungen, Metriken und geplanten Funktionen zusammen und liefert Vorschläge für offene Punkte, gestützt auf wissenschaftliche Quellen und interne Dokumente. Eine konsequente Umsetzung dieser Spezifikation soll sicherstellen, dass Fluxibri innerhalb der nächsten 18 Monate von der Idee zu einem stabilen, energie‑bewussten KI‑System reift.
