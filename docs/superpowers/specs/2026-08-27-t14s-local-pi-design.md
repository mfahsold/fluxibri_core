---
title: "T14s Local Pi Agent Harness Design"
summary: "Artikelnahe, lokale Pi- und llama.cpp-Laufzeit mit Qwen3.8-27B für den Snapdragon-X1E-Laptop."
updated: 2026-08-27
status: approved
---

# T14s Local Pi Agent Harness Design

## Entscheidung

Auf dem ThinkPad T14s entsteht eine vom Fluxibri-Cluster und von Configula getrennte, lokale Agent-Laufzeit. Sie verwendet:

- den aktuellen offiziellen Pi Agent Harness von Earendil Works,
- einen aktuellen nativen llama.cpp-Build mit CPU- und Vulkan-Backend,
- Qwen3.8-27B als primäres Qualitätsmodell,
- lokale Pi-Sessions, kontextgerechte Compaction und echte Modell-Tool-Calls,
- ein vertrauenswürdiges Host-Profil und ein isoliertes Gondolin-Profil,
- anschließend einzeln geprüfte Erweiterungen für Suche, RAG, Session Recall und optional Sprache.

Die Umsetzung übernimmt die Prinzipien des Referenzartikels, aktualisiert jedoch dessen inzwischen überholte Paketnamen, Modellgeneration und manuelle llama.cpp-Anbindung. Docker Compose und LiteLLM liegen nicht im Anfragepfad.

### Umsetzungsnachtrag vom 28. August 2026

Die vor der Installation vorgeschriebene Releaseprüfung hat zwei sicherheitsrelevante Anpassungen ergeben:

- Pi `0.84.3` ist zwar das aktuelle npm-Release, scheitert aber gemäß dem reproduzierbaren Upstreamfehler `earendil-works/pi#8620` beim Laden von Extensions, die Pi-Module importieren. Ausgewählt wird deshalb die neueste Version, die einen echten Minimal-Extension-Smoke besteht; aktuell ist das `0.84.2`. Ein Upgrade erfolgt erst nach demselben bestandenen Gate, nicht durch einen Symlink-Workaround.
- Das offizielle Gondolin-Beispiel sperrt Netzwerkverkehr nicht standardmäßig und weist Pfade außerhalb des Workspace lediglich in den Gastroot um. Das eingecheckte, source-matched Profil setzt deshalb `sandbox.netEnabled` auf `false`, ergänzt als Defense-in-depth eine leere HTTP-Allowlist sowie eine strikte Pfad-/Symlink-Policy und testet alle sieben Werkzeuge einschließlich Pis `user_bash`-Pfad. Es bleibt als abgeleiteter Fork auf den exakten Pi-Tag rückverfolgbar.

`fluxibri_core` ist die versionierte Quelle für lokale **und** Cluster-Inferenz. Diese Ausbaustufe dokumentiert und implementiert den lokalen Workstation-Pfad umfassend, ohne den laufenden Clusterpfad umzubauen. Hostzustand wird aus eingecheckten, secret-freien Templates und einem idempotenten Operationsskript erzeugt.

## Ziele

1. Modellinferenz, Sitzungen, Dokumentindex und Erinnerungen bleiben lokal auf dem Laptop.
2. Das möglichst aktuelle, noch realistisch betreibbare Qualitätsmodell hat Vorrang vor maximalen Tokens pro Sekunde.
3. CPU, Vulkan und partieller GPU-Offload werden gemessen statt vorausgesetzt.
4. Pi erhält echte `read`-, `write`-, `edit`-, `bash`-, `grep`-, `find`- und `ls`-Werkzeuge sowie zuverlässige Qwen-Tool-Calls.
5. Lange Sitzungen bleiben durch passende Compaction und Session Recall arbeitsfähig.
6. Die Webextension ist der bevorzugte nachvollziehbare Zugriffspfad; das vertrauenswürdige Hostprofil dokumentiert seine offene Shell-Grenze, während das sichere Profil Werkzeugnetzwerk sperrt.
7. Ein isoliertes Profil begrenzt Toolausführung in nicht vertrauenswürdigen Projekten.
8. Die Installation ist idempotent, konfigurationsgetrieben, prüfbar und rückrollbar.
9. README, Architektur-, Runtime- und Betriebsdokumentation beschreiben den lokalen Pfad als gleichwertigen Bestandteil des Fluxibri-Inferenzstacks.

## Nicht-Ziele

- Keine Änderung am Configula-Repository oder an dessen NVIDIA-NIM-Produktionspfad.
- Keine Änderung am produktiven Fluxibri-K3s- oder LiteLLM-Routing.
- Kein 128K-Kontext als Startkonfiguration; die reale Speichergrenze entscheidet.
- Kein automatischer Cloud-Fallback und keine Bindung des Modellservers an das LAN.
- Kein MTP- oder Vision-Projektor im ersten stabilen Profil.
- Keine sofortige Entfernung des bestehenden Eigenbau-Harnesses.
- Audio und Browserautomation blockieren nicht die Abnahme des Kernsystems.

## Verifizierte Ausgangslage

| Bereich | Befund |
|---|---|
| Host | Ubuntu 26.04, ARM64, Snapdragon X1E, 12 CPU-Kerne, rund 29 GiB RAM |
| GPU | Adreno X1-85 über Mesa Turnip 26.0.8; Vulkan 1.4.335 funktioniert |
| llama.cpp | Aktueller Quellstand vorhanden, existierender Build jedoch CPU-only |
| Vulkan-Build | Frühere Fehler stammen von einem defekten `/usr/local/bin/glslc`-Wrapper, der Shader-Flags verwirft |
| OpenCL | Nur Loader vorhanden, kein nutzbarer ICD; nicht Teil des Zielpfads |
| Pi | Offizielles Pi fehlt; `/home/codeai/pi-agent` ist ein eigener CommonJS-Harness ohne echte Modell-Tool-Calls oder Compaction |
| Suche | Lokales SearXNG ist vorgesehen; dessen JSON-Endpunkt und Containerzustand müssen außerhalb des Agent-Sandboxes erneut geprüft werden |
| Isolation | Bubblewrap ist installiert, aber nicht mit dem Eigenbau-Harness verbunden |
| Audio | PipeWire/ffmpeg-Grundlage vorhanden; lokale STT-/TTS-Binaries und Modelle fehlen |

Der fehlerhafte `glslc`-Wrapper wird nicht weiter umgangen oder gepatcht. Der Build verwendet explizit den echten Distributionscompiler; eine spätere Entfernung des Wrappers erfolgt nur nach Auflösung seines Besitzers und mit separater Bestätigung.

## Zielarchitektur

```text
Benutzer
   |
   +--> pi-local ------------------------------+
   |       |                                   |
   |       +--> offizielles Pi                 +--> lokale Sessions/Compaction
   |              |                            +--> geprüfte Extensions
   |              +--> llama.cpp Router -------+--> Qwen3.8-27B GGUF
   |              +--> Host-Werkzeuge
   |
   +--> pi-safe
           |
           +--> offizielles Pi auf dem Host
           +--> Gondolin-Micro-VM --> gemountetes Projekt `/workspace`

llama.cpp bindet ausschließlich an Loopback. SearXNG ist der bevorzugte
Webpfad; normaler Browserzugriff erfolgt nur nach explizitem Toolaufruf.
```

### Zuständigkeiten

| Komponente | Zuständigkeit |
|---|---|
| llama.cpp | Modell laden, CPU/Vulkan-Offload, Chat-Template und Tool-Call-Parsing |
| Pi | Agent-Schleife, TUI, Werkzeuge, Sessions, Compaction und Modellwahl |
| Gondolin | Betriebssystemgrenze für die eingebauten Dateisystem- und Shell-Werkzeuge im sicheren Profil |
| SearXNG-Extension | Begrenzte Websuche über den lokalen JSON-Endpunkt |
| Local-RAG-Extension | Lokales Hybrid-Retrieval mit Quellenpfaden und Zeilennachweisen |
| Session-Extension | Durchsuchbarer lokaler Index früherer Pi-Sitzungen |
| Audio-Extensions | Optionale lokale STT/TTS-Ein- und Ausgabe |

## Modell- und Kontextentscheidung

### Primärmodell

Das Startmodell ist `unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M`:

- Qwen3.8-27B ist die aktuelle kompakte Qwen-Generation für Coding, Recherche und agentische Aufgaben.
- Die dynamische Q4_K_M-Quantisierung benötigt ungefähr 16,5 GB und lässt auf dem 29-GiB-UMA-System mehr Betriebsreserve als eine 19- bis 21-GB-Alternative.
- Das Modell unterstützt das mitgelieferte Jinja-Template und Werkzeugaufrufe.
- Lizenz und Herkunft werden vor dem Download erneut geprüft; heruntergeladene Dateien werden mit Größe und SHA-256 inventarisiert.

Es wird zunächst nur dieses Modell heruntergeladen. Qwen3.6-35B-A3B bleibt eine optionale Geschwindigkeitsalternative, falls Messungen einen klaren praktischen Vorteil zeigen. Ein älteres Kleinmodell ist nur ein Diagnoseinstrument, kein stiller Qualitätsfallback.

### Kontextprofile

| Profil | Kontext | Reserve | Unkomprimiert behalten | Zweck |
|---|---:|---:|---:|---|
| `stable` | 16.384 | 4.096 | 8.192 | Erste Abnahme mit sicherer RAM-Reserve |
| `extended` | 32.768 | 8.192 | 16.384 | Aktivierung erst nach Stabilitäts- und Speichertest |

Das Artikelprofil mit 128K Kontext, 32K jüngstem Verlauf und 13K Reserve passt nicht belastbar in 29 GiB. Kontext wird erst nach erfolgreichen 16K- und 32K-Messungen erweitert.

## llama.cpp-Laufzeit

### Build

Der bestehende Upstream-Checkout bleibt die Quelle. Ein neuer Buildbaum wird mit folgenden Eigenschaften erzeugt:

- Installation des Ubuntu-Pakets `glslc` sowie der offiziellen Vulkan-/Build-Abhängigkeiten,
- Prüfung, dass `/usr/bin/glslc` existiert, seine Version meldet und einen minimalen Shader mit den benötigten Target-Flags kompiliert,
- Release-Build mit Ninja,
- CPU-Backend und native ARM64-Optimierung,
- Vulkan-Backend,
- explizites `/usr/bin/glslc`,
- mindestens `llama-server`, `llama-cli`, `llama-bench` und `test-backend-ops`.

Der vorhandene CPU-Buildcache wird nicht wiederverwendet. OpenCL wird nicht zusätzlich installiert, solange Vulkan der verifizierte Pfad ist.

### Router

Pi verwendet den nativen llama.cpp-Routermodus. `llama-server` startet ohne festes `--model` und erhält ein konfigurierbares Modelldirectory, `--no-models-autoload`, `--models-max 1`, `--jinja`, Loopback-Bindung und genau einen parallelen Inferenzslot. Pi verbindet sich nativ über den Provider `llama.cpp`; ein handgeschriebenes `models.json` ist nur Rückfalloption für einen nachgewiesenen Router-Metadatenfehler.

Der Launcher macht den Kaltstart deterministisch:

1. Routerprozess starten und Router-Health abwarten.
2. `GET /models?reload=1` prüfen und exakt die konfigurierte Modell-ID auflösen.
3. Ein eventuell anderes geladenes Modell über `POST /models/unload` entladen.
4. Qwen über `POST /models/load` laden.
5. Den Modellstatus bis `loaded` pollen; Timeout, Child-Exit und Modellfehler konkret melden.
6. Erst danach Pi mit dem geladenen Standardmodell starten.

Der Ablauf wird aus einem vollständig gestoppten Zustand getestet. Es darf zu keinem Zeitpunkt mehr als ein Modell geladen sein.

Ports, Modellpfade, Kontextwerte, Threads und Modellkennungen liegen in einer lokalen Environment-Konfiguration. Fluxibri-eigene Runtime-Konfiguration und Modelldaten verwenden XDG-Pfade; der normale Pi-Zustand bleibt bewusst im upstream-kompatiblen `~/.pi/agent`. Startskripte enthalten keine maschinenspezifischen absoluten Werte.

### Backend- und Cache-Strategie

1. CPU-only mit F16-K/V-Cache ist die Korrektheitsreferenz.
2. Vulkan wird zunächst mit F16-K/V-Cache und deaktivierter Flash Attention geprüft.
3. Erst danach werden Flash Attention und maximal möglicher GPU-Offload einzeln aktiviert.
4. Für das Dauerprofil darf der K-Cache nach Vergleich auf Q8_0 wechseln; der V-Cache bleibt F16, bis der bekannte Adreno-Fehler mit quantisiertem V-Cache upstream behoben und lokal widerlegt ist.
5. Threadanzahl und GPU-Layer werden durch Messreihen bestimmt. Partieller Offload ist ein normaler Zielzustand.

Ein Profil wird nur übernommen, wenn Backend-Tests, Modellantworten und Tool-Call-Roundtrips korrekt bleiben. Höhere Geschwindigkeit allein genügt nicht.

## Pi-Konfiguration

Vor Installation werden die neuesten stabilen Releases aufgelöst. Pi-Version, npm-`dist.integrity`, zugehöriger Git-Tag/Commit sowie Gondolin-Version und Integrität werden zuerst in ein Lock-/Installationsmanifest geschrieben. Erst danach wird Pi explizit als `@earendil-works/pi-coding-agent@<aufgelöste-version>` mit deaktivierten npm-Lifecycle-Skripten installiert. Zum Designzeitpunkt ist Pi `0.84.3` der aktuelle, aber wegen seines Extension-Importfehlers abgelehnte Kandidat; `0.84.2` ist die erwartete Auswahl und muss lokal denselben Smoke bestehen. Eine neuere Version darf nur nach bestandener Extensionprobe und demselben Pinning-Schritt verwendet werden. Die Gondolin-Beispielintegration stammt aus genau dem ausgewählten Pi-Quelltag, nicht aus einem beweglichen `main`.

Globale Pi-Einstellungen enthalten:

- llama.cpp als Standardprovider und Qwen3.8 als Standardmodell,
- das zum aktiven Kontextprofil passende Compaction-Paar,
- die eingebauten Werkzeuge `read`, `write`, `edit`, `bash`, `grep`, `find` und `ls`,
- Project Trust auf `ask`,
- keine Pi-Telemetrie und im normalen Betrieb `PI_OFFLINE=1`,
- keine Provider-Retries, die lokale Fehler verdecken oder lange blockieren.

`~/.pi/agent/APPEND_SYSTEM.md` ergänzt den Standardprompt, ersetzt ihn aber nicht. Er hält fest:

- bei komplexen Aufgaben zuerst einen prüfbaren `PLAN.md`-Arbeitsstand anzulegen,
- Quellen und Toolergebnisse nicht zu erfinden,
- lokale Werkzeuge zielgerichtet und destruktive Aktionen nur bestätigt zu verwenden,
- bei fehlendem Kontext nachzufragen statt verdeckt auf Cloudmodelle auszuweichen.

Pi-eigene JSONL-Sessions, `/resume`, `/tree` und `/compact` ersetzen die rudimentäre Sessiondatei des Eigenbaus.

## Betriebsprofile und Isolation

### `pi-local`

Das vertrauenswürdige Profil führt Pi und seine eingebauten Werkzeuge auf dem Host aus. Es eignet sich für eigene Repositories und ermöglicht später Audio- und Browserintegration. Project Trust bleibt aktiv.

### `pi-safe`

Das sichere Profil verwendet ein eigenes, leeres `PI_CODING_AGENT_DIR` unter Fluxibri-Benutzerdaten. Seine Settings enthalten keine Pakete oder automatisch geladenen Extensions, setzen `defaultProjectTrust` auf `never`, und der Launcher setzt zusätzlich `--no-approve --no-extensions`. Dadurch werden weder globale Ressourcen des normalen Pi-Profils noch projektlokale `.pi`-Ressourcen geladen. Nur die gepinnte Gondolin-Extension wird explizit per `-e` eingebunden.

Gondolin ersetzt alle sieben eingebauten Dateisystem- und Shell-Werkzeuge und führt sie in einer lokalen QEMU-Micro-VM aus. Nur das aktuelle Arbeitsverzeichnis wird schreibbar als `/workspace` gemountet. Eine source-matched, versionierte Härtung verwirft absolute Pfade außerhalb des Host-CWD, relative `..`- und Symlink-Escapes und setzt zugleich `sandbox: { netEnabled: false }` sowie `createHttpHooks({ allowedHosts: [] })`; insbesondere bleiben auch `grep` und Pis `user_bash`-Pfad VM-basiert. Das VM-Netzwerk ist im sicheren Profil standardmäßig gesperrt; die Modellverbindung läuft weiterhin vom Pi-Hostprozess über Loopback.

Wichtige Grenze: Pi und zusätzliche Extensions laufen weiterhin auf dem Host. Deshalb lädt `pi-safe` ausschließlich die geprüften, für dieses Profil freigegebenen Extensions. Browser- und Audio-Werkzeuge sind dort zunächst deaktiviert. Ein Escape-Test für `read`, `write`, `edit`, `bash`, `grep`, `find` und `ls` ist Teil der Abnahme.

Vor Freigabe werden `qemu-system-aarch64`, QEMU-Version und die Nutzbarkeit von `/dev/kvm` geprüft; TCG ist als explizit protokollierter Fallback für die leichte Tool-VM zulässig. Falls Gondolin auf ARM64 trotzdem nicht stabil läuft, wird nicht still auf Hostausführung zurückgefallen. Phase A gilt dann als unvollständig und das sichere Profil bleibt gesperrt, bis entweder die Ursache behoben oder eine separat freigegebene Bubblewrap-Alternative vollständig geprüft ist.

## Artikelnahe Erweiterungen

Erweiterungen werden nacheinander installiert oder implementiert. Jede fremde Pi-Extension wird vor Installation aus ihrem Quellrepository geprüft, auf eine konkrete Version festgelegt und ohne unkontrollierte Lifecycle-Skripte installiert.

### Phase A: Kernsystem

- offizielles Pi,
- llama.cpp-Router,
- Qwen3.8-27B,
- echte Tool-Calls und eingebaute Werkzeuge,
- Sessions, Resume, Tree und Compaction,
- `APPEND_SYSTEM.md`,
- beide Startprofile.

Phase A ist Voraussetzung für alle folgenden Phasen.

### Phase B: Websuche

Eine kleine TypeScript-Extension stellt `web_search` bereit:

- bevorzugt lokales SearXNG über dessen JSON-Schnittstelle,
- feste Zeitlimits, begrenzte Trefferanzahl und normalisierte Ergebnisfelder,
- klare Fehler bei HTML-, 403- oder Rate-Limit-Antworten,
- URLs und Titel bleiben als Quellennachweise erhalten.

`web_resume` öffnet oder übernimmt nur auf ausdrücklichen Aufruf einen separaten Firefox-Kontext, wenn eine Suchseite JavaScript oder Interaktion erfordert. Browserzugriff ist lokal ausgeführt, aber nicht offline. Er erhält keinen automatischen Zugriff auf vorhandene Browserprofile oder gespeicherte Anmeldedaten.

### Phase C: Dokument-RAG und Session Recall

Bevorzugter RAG-Kandidat ist nach Quellprüfung `pi-local-rag`: lokales SQLite FTS5 plus sqlite-vec, lokale ONNX-Embeddings und Pfad-/Zeilenbelege. Es wird zunächst nur ein ausdrücklich gewählter Dokumentpfad indiziert; Home-Verzeichnis, Secrets, `.git`, Buildartefakte und Dependency-Verzeichnisse sind ausgeschlossen.

Für Sitzungen wird nach Quellprüfung `pi-sessions` nur mit Index, Suche und Ask-Funktion aktiviert. Handoff, Messaging, Subagents und Auto-Titling bleiben zunächst aus. Der Index bleibt unter Pi-Benutzerdaten und darf keine Sitzungen veröffentlichen.

Wenn eine der Extensions auf ARM64 oder mit der aktuellen Pi-Version nicht korrekt funktioniert, wird die Inkompatibilität dokumentiert und die Funktion nicht durch ein ungetestetes Parallelframework ersetzt.

### Phase D: Sprache, optional

Erst nach Kernabnahme folgen aktuelle lokale STT-/TTS-Pfade. Bevorzugt werden gepflegte native Implementierungen der Qwen-ASR-/Qwen-TTS-Familie, sofern ARM64, Speicherbedarf und Lizenz passen. VAD, Mikrofonaufnahme und Audioausgabe müssen separat funktionieren; Textmodus bleibt stets verfügbar.

Audio-Modelle teilen sich nicht unkontrolliert den Speicher mit Qwen3.8. Bei Bedarf werden sie pro Aufruf geladen und wieder freigegeben.

## Lokale Artefakte

Die Implementierung verwendet eine einzige Fluxibri-Konfigurationsquelle und generiert daraus upstream-kompatiblen Hostzustand. Geplant sind:

| Artefakt | Zweck |
|---|---|
| `config/local/pi-agent.env.example` | kanonische, secret-freie Defaults für Ports, Pfade, Kontext, Threads, Modellrepo und Quantisierung |
| `integrations/pi/` | versionierte Settings-, Prompt-, Gondolin- und Extension-Templates |
| `infra/systemd/fluxibri-local-llama.service` | Template für Loopback-Router mit Logs und sauberem Stop/Restart |
| `scripts/ops/local-pi.sh` | idempotente Befehle für Preflight, Install, Start, Stop, Status, Test und Rollback |
| generiertes `pi-local` | Gesundheitsprüfung, deterministisches Modellladen und Start des vertrauenswürdigen Pi-Profils |
| generiertes `pi-safe` | separates Agent-Verzeichnis plus ausschließlich Gondolin-Toolrouting |
| Installationsmanifest | vorab gepinnte Versionen/Integritäten, Commit-IDs, Modellgröße und SHA-256 |
| Extensiontests | Vertrags-, Sicherheits- und Fehlerfalltests für eigene TypeScript-Extensions |
| aktive Fluxibri-Dokumentation | README, Architektur, Supported Runtimes, Setup-How-to und lokale Runtime-Referenz |

Benutzer-Service und Launcher werden so gebaut, dass ein erneuter Installationslauf keine Duplikate anlegt und bestehende fremde Konfiguration nicht ungeprüft überschreibt.

## Fehlerbehandlung

- Ein nicht erreichbarer Router führt zu einer konkreten Diagnose mit Logpfad, nicht zu einem Cloud-Fallback.
- Ein fehlendes oder unvollständiges GGUF wird vor dem Serverstart erkannt.
- Ein fehlender Modellstatus, Load-Timeout oder zweites geladenes Modell verhindert den Pi-Start.
- Speicherfehler reduzieren zuerst Kontext oder GPU-Offload; sie wechseln nicht verdeckt das Modell.
- Fehlerhafte Tool-Call-JSONs werden als Modell-/Templatefehler sichtbar gemacht und in einem reproduzierbaren Testfall festgehalten.
- Ein nicht verfügbarer SearXNG-Endpunkt meldet Suche als nicht verfügbar; er wechselt nicht automatisch zu einem externen Suchanbieter.
- Das sichere Profil fällt bei VM- oder Policyfehlern geschlossen aus.
- Langlaufende Downloads verwenden fortsetzbare temporäre Dateien und werden erst nach erfolgreicher Integritätsprüfung aktiviert.

## Migration und Rückweg

Der vorhandene Eigenbau unter `/home/codeai/pi-agent` und sein Startskript bleiben während der Einführung unverändert. Neue Befehle und Dienste verwenden eigene Namen und kollidieren nicht mit Port 5000 des alten Profils.

Nach vollständiger Abnahme wird der alte Autostart, falls vorhanden, deaktiviert. Löschen oder Archivieren erfolgt erst nach separater Zustimmung. Ein Rückweg besteht aus Stoppen des neuen User-Service und erneutem Start des unveränderten Altprofils.

## Verifikation und Abnahmekriterien

### Build und Hardware

- `/usr/bin/glslc` stammt aus dem Distributionspaket, besteht Versions- und Shader-Funktionsprobe und wird von CMake tatsächlich verwendet.
- `vulkaninfo` erkennt Turnip/Adreno ohne fremden ICD.
- llama.cpp listet CPU und Vulkan als Backends.
- `test-backend-ops` besteht auf dem verwendeten Vulkan-Pfad.
- CPU- und Vulkan-Benchmarks werden mit identischem Modell, Kontext und Prompt protokolliert.

### Modell und API

- Modellgröße und SHA-256 stimmen mit dem Installationsmanifest überein.
- Router bindet ausschließlich an `127.0.0.1`.
- Ein Kaltstart lädt genau Qwen; `--models-max 1` und Unload-before-load verhindern ein zweites Modell.
- Health-, Model-List- und Chat-Completions-Tests bestehen.
- Pi meldet als effektives `contextWindow` exakt den aktiven 16K- beziehungsweise 32K-Wert. Falls der native Router die reduzierte Grenze falsch meldet, wird der dokumentierte Provider-Fallback mit explizitem `contextWindow` verwendet.
- Eine tokenbasierte Grenzprobe löst Auto-Compaction vor `contextWindow - reserveTokens` aus und beweist dies im Session-JSONL, bevor llama.cpp einen Overflow liefert.
- Der 16K-Lasttest umfasst mindestens 12K Eingabetokens, 1K Generierung und zehn Minuten Warmbetrieb. Er besteht nur ohne OOM/Exit 137, bei mindestens 1,5 GiB `MemAvailable`, höchstens 512 MiB zusätzlicher Swapbelegung und durchschnittlich weniger als 1 MiB/s Swap-I/O nach der Aufwärmphase. 32K wird erst nach denselben Kriterien freigegeben.
- Antworten enthalten keine NaNs, Parserlecks oder unaufgelösten Tool-Call-Textmarker.

### Agent und Werkzeuge

- Pi kann in einem temporären Repository lesen, schreiben, exakt editieren, suchen und einen Shelltest ausführen.
- Je ein Test erzwingt einen Tool-Call, einen Tool-Result-Roundtrip und eine Antwort ohne Tool.
- Session Resume, Tree und manuelle sowie automatische Compaction funktionieren.
- Ein mindestens 20-turniger Agentlauf bleibt stabil.

### Isolation

- `pi-safe` kann innerhalb von `/workspace` arbeiten.
- Alle sieben eingebauten Werkzeuge werden außerhalb von `/workspace` blockiert.
- Eine absichtlich bösartige Extension im normalen globalen Agent-Verzeichnis und eine zweite unter Projekt-`.pi` werden im sicheren Profil nachweislich nicht geladen.
- Shell-Netzwerk aus der Gondolin-VM ist standardmäßig blockiert.
- Ein Gondolin-Fehler ermöglicht keine Hostausführung.
- Nicht freigegebene Host-Extensions sind im sicheren Profil nicht geladen.

### Erweiterungen

- SearXNG-Suche liefert begrenzte, zitierbare Treffer; definierte Fehlerfälle sind getestet.
- RAG findet einen bekannten Testabschnitt mit korrektem Pfad und Zeilenbereich.
- Session Recall findet eine eindeutig markierte frühere Testsitzung.
- Audio erhält eigene Abnahmetests und ist nicht Teil der Kernfreigabe.

### Änderungsgrenzen

- `rosts_services`/Configula bleibt unverändert.
- Produktive Clusterressourcen bleiben unverändert.
- Bestehende Benutzeränderungen im Fluxibri-Repository werden weder gestaged noch verändert.

## Risiken und Gegenmaßnahmen

| Risiko | Gegenmaßnahme |
|---|---|
| 27B-Modell lässt zu wenig UMA-Reserve | 16K-Startprofil, ein Modell, kein mmproj/MTP, RSS- und Swap-Messung |
| Adreno liefert bei optimierten Cache-/FA-Pfaden falsche Ergebnisse | F16-V-Cache, CPU-Referenz, schrittweise Aktivierung, Backendtests |
| Dense 27B ist langsam | Qualität ist Nutzerpriorität; CPU/Vulkan/Thread-Sweep und partieller Offload werden gemessen |
| Qwen-Tool-Parser ist regressiv | aktueller llama.cpp-Stand, eingebettetes Jinja, feste Roundtriptests, kein serverseitiges `--tools all` |
| Drittanbieter-Extension führt Hostcode aus | Source Review, Versionspinning, minimale Featureaktivierung, safe-Profil-Allowlist |
| Gondolin-ARM64-Inkompatibilität | QEMU/KVM-Preflight, protokollierter TCG-Test, Boot-/Escape-Test, fail closed |
| Host-Shell kann direkt ins Netz | Im Hostprofil klar dokumentierte Vertrauensgrenze; im Safe-Profil gesperrtes VM-Netzwerk und keine Host-Extensions |
| Websuche verletzt Offline-Erwartung | Webextension als bevorzugter expliziter Pfad, klare Kennzeichnung, keine automatische externe Alternative |
| Audio verdrängt Hauptmodell aus RAM | separate Phase und bedarfsgesteuerter Prozesslebenszyklus |

## Quellen

- [Pi Agent Harness](https://github.com/earendil-works/pi)
- [Pi llama.cpp router](https://pi.dev/docs/latest/llama-cpp)
- [Pi settings and compaction](https://pi.dev/docs/latest/settings)
- [Pi containerization](https://pi.dev/docs/latest/containerization)
- [Qwen3.8-27B](https://huggingface.co/Qwen/Qwen3.8-27B)
- [Unsloth Qwen3.8-27B GGUF](https://huggingface.co/unsloth/Qwen3.8-27B-GGUF)
- [llama.cpp Vulkan build](https://github.com/ggml-org/llama.cpp/blob/master/docs/build.md#vulkan)
- [llama.cpp router and model lifecycle](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md#using-multiple-models)
- [pi-local-rag package record](https://pi.dev/packages/pi-local-rag)
- [pi-sessions package record](https://pi.dev/packages/pi-sessions)
