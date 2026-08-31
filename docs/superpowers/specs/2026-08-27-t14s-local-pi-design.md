---
title: "T14s Local Pi Agent Harness Design"
summary: "Artikelnahe, lokale Pi- und llama.cpp-Laufzeit mit Qwen3.8-27B für den Snapdragon-X1E-Laptop."
updated: 2026-08-30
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

Die Primärquellenprüfung für den Launcher ergänzt zwei weitere Grenzen. Erstens unterbindet `PI_OFFLINE=1` Pis dynamischen llama.cpp-Katalogrefresh; ein verwaltetes statisches `models.json` ist deshalb Voraussetzung für den deterministischen allerersten Offline-Start und kein optionaler Fallback. Zweitens sind llama.cpp-Load und -Unload asynchron: POST-Erfolg ist nur die Annahme des Auftrags. Unmittelbar vor **jedem einzelnen** `POST /models/unload` und `POST /models/load` belegt ein eigenes unadressiertes `GET /props` ohne intervenierenden Routeraufruf die Routerrolle, genau eine Instanz und deaktiviertes Autoload; danach wird `/models` bis zum terminalen Zustand gepollt und modelladressiertes `/props` separat als Beweis für Modellpfad und Kontext geprüft. Pis Parser besitzt zudem keinen `--`-Sentinel; nur `pi-local` darf kontrollierte Benutzerargumente vor den zuletzt angehängten festen Provider-/Modellargumenten einsetzen. `pi-safe` akzeptiert in Phase A keinerlei Argumente.

Die User-Unit folgt den systemd-259-Verträgen. Eine einmalige, direktivenspezifische Tokenisierung rendert XDG-Pfade ohne rekursive Ersetzung und escaped systemd-Specifier sowie `ExecStart=`-Environmentexpansion. Der Dienst erhält nicht die rohe Operator-Konfiguration, sondern nur eine atomisch erzeugte, sanitierte Runtime-Environmentdatei mit fester Variablen-Whitelist. Sie bindet insbesondere die beim Installieren einmal kanonisch aufgelösten absoluten Daten-, Cache- und Statepfade; Launcher und User-Unit verwenden bytegleich diese Werte und leiten im User-Manager nichts erneut aus `HOME` oder `XDG_*` ab. Installation, Enablement und Prozessstart bleiben getrennte Operatoraktionen; der Installer startet oder restartet nichts und verändert kein User-Linger.

Das Safe-Profil erhält keine Selbstfreigabe aus seinem Releasebaum. Ein internes Manifest beschreibt dessen Inhalt, aber nur eine benutzereigene, private Aktivierungsquittung außerhalb des Releasebaums darf nach bestandener Abnahme den exakten Tree-, Lock- und Reportdigest autorisieren.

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
| `extended` | 32.768 | 8.192 | 16.384 | Deaktiviert und außerhalb von Phase A |

Das Artikelprofil mit 128K Kontext, 32K jüngstem Verlauf und 13K Reserve passt nicht belastbar in 29 GiB. Phase A implementiert und akzeptiert ausschließlich `stable` mit exakt 16.384 Tokens. `extended` bleibt deaktiviert und zurückgestellt, bis ein separater Arbeitsumfang einen profilabhängigen `models.json`-Katalog atomisch rendert und dessen Konsistenz und Umschaltung eigenständig testet; diese Iteration misst oder aktiviert 32K nicht.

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

Pi verwendet den nativen llama.cpp-Routermodus. `llama-server` startet ohne festes `--model` und erhält ein konfigurierbares Modelldirectory, `--no-models-autoload`, `--models-max 1`, `--offline`, `--no-ui`, `--jinja`, Loopback-Bindung und genau einen parallelen Inferenzslot. `LLAMA_CACHE` zeigt auf einen privaten Pfad innerhalb des Fluxibri-XDG-Caches, sodass weder ein fremder Hostcache noch ein Netzwerkdownload den Start beeinflusst. Pi verbindet sich über den Provider `llama.cpp`.

Die versionierte Repositoryquelle `integrations/pi/models.json` deklariert genau `llama.cpp/Qwen3.8-27B-UD-Q4_K_M` mit Loopback-`/v1`, 16.384 Kontext und 4.096 maximalen Ausgabetokens. Task 4 prüft diese Quelle; erst Task 5 veröffentlicht die lokalen und sicheren Hostkopien als committed Paar und erlaubt damit einen ersten Start unter `PI_OFFLINE=1`, obwohl Pi in diesem Modus keinen dynamischen Routerkatalog aktualisiert. Pis Provider-Verfügbarkeitsprüfung benötigt einen `apiKey`; ausschließlich der nicht geheime Literalmarker `providers["llama.cpp"].apiKey: "local"` ist erlaubt. Alle anderen Credentialwerte, Credentialfelder oder Ablageorte bleiben im statischen Gate verboten.

Der Launcher macht den Kaltstart deterministisch:

1. Routerprozess starten und Router-Health abwarten.
2. `GET /models?reload=1` prüfen und exakt die konfigurierte Modell-ID auflösen.
3. Für jedes andere geladene, schlafende, ladende oder herunterladende Modell unmittelbar unadressiertes `GET /props` ausführen und exakt `role == "router"`, `max_instances == 1` sowie `models_autoload == false` verlangen. Nur dann darf als direkt nächster Routeraufruf `POST /models/unload` für genau diese ID folgen; anschließend `/models` bis `unloaded` oder zum Verschwinden pollen.
4. Ist das Ziel nicht geladen, erneut unmittelbar unadressiertes `GET /props` mit denselben drei Assertions ausführen. Nur dann darf als direkt nächster Routeraufruf `POST /models/load` für exakt `Qwen3.8-27B-UD-Q4_K_M` folgen; Source-ID und `.gguf`-Dateiname sind keine Inferenz-ID.
5. `/models` bis zum einzigen `loaded`-Ziel pollen; `failed`, `exit_code`, unerwarteter Zustand, Timeout oder Service-Exit konkret melden.
6. `GET /props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false` muss danach separat exakten GGUF-Pfad und aktiven Kontext belegen.
7. Erst danach Pi mit `PI_OFFLINE=1`, `PI_TELEMETRY=0` und dem geladenen Standardmodell starten.

Der Ablauf wird aus einem vollständig gestoppten Zustand getestet. Es darf zu keinem Zeitpunkt mehr als ein Modell geladen sein.

Ports, Modellpfade, Kontextwerte, Threads und Modellkennungen liegen in einer lokalen Environment-Konfiguration. Fluxibri-eigene Runtime-Konfiguration, Cache und Modelldaten verwenden XDG-Pfade; der Installer löst die daraus entstehenden Daten-, Cache- und State-Roots einmal kanonisch und absolut auf. Der llama-Launcher konsumiert danach ausschließlich `FLUXIBRI_LOCAL_DATA_ROOT`, `FLUXIBRI_LOCAL_CACHE_ROOT` und `FLUXIBRI_LOCAL_STATE_ROOT` aus der sanitisierten Runtime-Env und wertet im User-Manager weder `HOME` noch `XDG_*` aus. Der normale Pi-Zustand bleibt bewusst im upstream-kompatiblen `~/.pi/agent`; eingecheckte Startskripte enthalten keine maschinenspezifischen absoluten Werte.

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
- das zum in Phase A allein aktiven Stable-16K-Profil passende Compaction-Paar,
- die eingebauten Werkzeuge `read`, `write`, `edit`, `bash`, `grep`, `find` und `ls`,
- Project Trust auf `ask`,
- keine Pi-Telemetrie mit `PI_TELEMETRY=0` und im normalen Betrieb `PI_OFFLINE=1` plus `--offline`,
- keine Provider-Retries, die lokale Fehler verdecken oder lange blockieren.

Nur `pi-local` akzeptiert einen eigenen `--`-Trenner und gibt ihn nicht an Pi weiter: Der gepinnte Pi-Parser besitzt keine Sentinelbehandlung. Sämtliche lokalen Benutzerargumente werden bytegetreu zuerst eingesetzt; `--offline --provider llama.cpp --model Qwen3.8-27B-UD-Q4_K_M` folgen zuletzt. `pi-safe` teilt diesen Vertrag ausdrücklich nicht.

`~/.pi/agent/APPEND_SYSTEM.md` ergänzt den Standardprompt, ersetzt ihn aber nicht. Er hält fest:

- bei komplexen Aufgaben zuerst einen prüfbaren `PLAN.md`-Arbeitsstand anzulegen,
- Quellen und Toolergebnisse nicht zu erfinden,
- lokale Werkzeuge zielgerichtet und destruktive Aktionen nur bestätigt zu verwenden,
- bei fehlendem Kontext nachzufragen statt verdeckt auf Cloudmodelle auszuweichen.

Pi-eigene JSONL-Sessions, `/resume`, `/tree` und `/compact` ersetzen die rudimentäre Sessiondatei des Eigenbaus.

## User-Service und Runtime-Environment

`infra/systemd/fluxibri-local-llama.service.in` ist ein secret-freies User-Unit-Template. Es enthält ausschließlich die fünf kontextgebundenen Tokens `@RUNTIME_ENV_FILE@`, `@LLAMA_LAUNCHER@`, `@DATA_ROOT@`, `@CACHE_ROOT@` und `@STATE_ROOT@`. Der Renderer zerlegt nur das Originaltemplate in Text und Tokens; eingefügte Werte werden nie erneut als Templateinhalt interpretiert. Absolute Pfade werden als jeweils ein systemd-Argument gequotet, `%` wird als `%%` vor Specifierexpansion geschützt und `$` im `ExecStart=`-Kontext als `$$` literalisiert. Steuerzeichen, relative Pfade, Symlinkkomponenten und Tokens in einer unerwarteten Direktive sind harte Fehler.

Die rohe `${XDG_CONFIG_HOME:-$HOME/.config}/fluxibri/pi-agent.env` ist eine Operator-Eingabe und niemals selbst `EnvironmentFile=`. Nach Parsing und vollständiger Profilvalidierung erzeugt der Installer daraus atomisch `${XDG_CONFIG_HOME:-$HOME/.config}/fluxibri/pi-agent-runtime.env` als benutzereigene reguläre Datei mit Modus `0600`. Sie enthält sortiert nur die für den llama-Launcher notwendigen `FLUXIBRI_LOCAL_`-Felder: die beim Installieren kanonisch aufgelösten absoluten `FLUXIBRI_LOCAL_DATA_ROOT`, `FLUXIBRI_LOCAL_CACHE_ROOT` und `FLUXIBRI_LOCAL_STATE_ROOT` sowie Host, Port, Kontext, Threads, Parallelität, Device/GPU-Layer, Flash Attention, K/V-Cache, Batch/Ubatch und Modelldatei. Werte folgen den Quotingregeln von systemd 259 für doppelt quotierte, einzeilige `EnvironmentFile=`-Zuweisungen. Build-, Download-, Compaction- und Abnahmeparameter sowie unbekannte Umgebungsvariablen werden nicht an den Dienst weitergereicht.

Die effektive Unit verwendet `Restart=on-failure`, `KillSignal=SIGINT`, ein begrenztes `TimeoutStopSec` und `TasksMax`, `NoNewPrivileges=yes`, `PrivateTmp=yes`, `ProtectSystem=strict`, `ProtectHome=read-only`, eine leere `CapabilityBoundingSet=`, `RestrictSUIDSGID=yes`, `SystemCallFilter=~@mount` und `UMask=0077`; stdout und stderr gehen ins Journal. `ReadOnlyPaths=` enthält exakt Runtime-Env sowie die bytegleichen Werte von `FLUXIBRI_LOCAL_DATA_ROOT` und `FLUXIBRI_LOCAL_STATE_ROOT`; `ReadWritePaths=` enthält ausschließlich den bytegleichen Wert von `FLUXIBRI_LOCAL_CACHE_ROOT`. Der Launcher bleibt durch `ProtectHome=read-only` geschützt. `PrivateDevices` wird ausdrücklich nicht gesetzt und bleibt effektiv `no`, weil llama.cpp für Vulkan/DRM die Hostgeräte benötigt. Weitere spekulative Sandboxoptionen werden nicht aufgenommen. Weder das gesamte Home noch Modelldaten, State oder die rohe Konfiguration werden schreibbar freigegeben. Die festen Loopback-/Ein-Modell-Invarianten werden im validierten Runtime-Environment und erneut vom Launcher erzwungen.

Vor jeder Dateimutation prüft eine read-only Stufe mit `systemd-analyze --user verify` die temporär gerenderte Unit, den tatsächlichen `UnitPath` des laufenden User-Managers sowie `LoadState`, `FragmentPath` und `DropInPaths` des bereits geladenen Namens. Das kanonische Elternverzeichnis der Zielunit muss im Manager-Suchpfad liegen; ein nur für die aufrufende Shell passender abweichender XDG-Pfad bricht geschlossen ab. Nur `not-found` oder das durch den aktuellen Fluxibri-Owner-Ledger belegte kanonische Fragment ohne Drop-ins darf fortfahren; eine fremde gleichnamige Unit, ein fremder Fragmentpfad, ein Drop-in, eine Manager-Suchpfadabweichung oder unbelegter Bestand bricht ab, bevor irgendein Target oder Ledger geschrieben wird. Nach atomischer Installation und `systemctl --user daemon-reload` werden die wirklich geladenen Eigenschaften erneut vollständig geprüft: `FragmentPath`, `DropInPaths`, `ExecStart`, `EnvironmentFiles`, `ReadOnlyPaths` und `ReadWritePaths` müssen dem gerenderten Vertrag und den drei gebundenen Rootbytes entsprechen. Fremde Konfiguration wird weder ignoriert noch gelöscht.

Installation, Enablement und Start sind orthogonal. `install` verändert den Enable-Zustand nicht; `install --enable` darf nur `systemctl --user enable` ohne `--now` ausführen. Kein Installationspfad ruft `start`, `restart`, `try-restart`, `reenable` oder `loginctl enable-linger` auf. Vor optionalem Enablement werden `UnitFileState` und die benutzerspezifischen Symlinks stabil erfasst. Rollback entfernt nur die create-exclusiv als neu und Fluxibri-eigen protokollierten, noch zielidentischen Symlinks; vorbestehende oder konkurrierend geänderte Links bleiben erhalten. Insbesondere wird kein pauschales `systemctl --user disable` als vermeintliche Umkehrung verwendet.

Die Root-Make-Ziele sind feste, nicht frei parametrisierte Delegationen an genau einen Operator-Subcommand. `local-pi-install` aktiviert oder startet nicht. `local-pi-check` ist dagegen kein Runtime-Subcommand, sondern aggregiert ausschließlich nicht mutierende Shellsyntax-, Asset-, Fixture- und gerenderte Unit-Prüfungen; Operator und jeder der drei Launcher erhalten dabei einen eigenen `bash -n`-Aufruf.

## Betriebsprofile und Isolation

### `pi-local`

Das vertrauenswürdige Profil führt Pi und seine eingebauten Werkzeuge auf dem Host aus. Es eignet sich für eigene Repositories und ermöglicht später Audio- und Browserintegration. Project Trust bleibt aktiv.

### `pi-safe`

Das sichere Profil verwendet ein eigenes, leeres `PI_CODING_AGENT_DIR` unter Fluxibri-Benutzerdaten. Seine Settings enthalten keine Pakete oder automatisch geladenen Extensions, setzen `defaultProjectTrust` auf `never`, und der Launcher setzt zusätzlich intern `--no-approve --no-extensions`. Dadurch werden weder globale Ressourcen des normalen Pi-Profils noch projektlokale `.pi`-Ressourcen geladen. Nur die vom Launcher fest gepinnte Gondolin-Extension wird intern per `-e` eingebunden.

Der öffentliche `pi-safe`-Aufruf ist in Phase A ausschließlich interaktiv und akzeptiert **null Argumente**. Jedes Argument wird vor Receiptprüfung und vor einem Pi-Prozessstart verworfen, einschließlich `-e`/`--extension`, Provider/Modell, Agent-Verzeichnis sowie Package-, Skill-, Theme-, Session- und Trust-Overrides. Candidate-Smokes verwenden ausschließlich kontrollierte feste interne Pi-Aufrufe, niemals weitergereichte Benutzerargumente. Eine spätere sichere Extensionoberfläche ist separat in GitHub-Issue `#3367` geplant und gehört nicht zu Phase A.

Gondolin ersetzt alle sieben eingebauten Dateisystem- und Shell-Werkzeuge und führt sie in einer lokalen QEMU-Micro-VM aus. Nur das aktuelle Arbeitsverzeichnis wird schreibbar als `/workspace` gemountet. Eine source-matched, versionierte Härtung verwirft absolute Pfade außerhalb des Host-CWD, relative `..`- und Symlink-Escapes und setzt zugleich `sandbox: { netEnabled: false }` sowie `createHttpHooks({ allowedHosts: [] })`; insbesondere bleiben auch `grep` und Pis `user_bash`-Pfad VM-basiert. Das VM-Netzwerk ist im sicheren Profil standardmäßig gesperrt; die Modellverbindung läuft weiterhin vom Pi-Hostprozess über Loopback.

Wichtige Grenze: Pi und zusätzliche Extensions laufen weiterhin auf dem Host. Deshalb lädt `pi-safe` ausschließlich die geprüften, für dieses Profil freigegebenen Extensions. Browser- und Audio-Werkzeuge sind dort zunächst deaktiviert. Ein Escape-Test für `read`, `write`, `edit`, `bash`, `grep`, `find` und `ls` ist Teil der Abnahme.

Ein unveränderlicher Gondolin-Release enthält nur ein beschreibendes `release-manifest.json`; er darf sich nicht mit einer eigenen `verification.json` freigeben. Nach vollständigem Candidate-Test erzeugt eine ausdrückliche Operatoraktion eine benutzereigene `0600`-Quittung in einem `0700`-Stateverzeichnis außerhalb der Releases. Sie bindet den aufgelösten direkten Releasepfad, Tree-, Manifest-, Runtime-/Image-Lock- und Abnahmebericht-Digest. `pi-safe` rechnet diese Werte bei jedem Start neu und bleibt bei fehlender, fremder, zu offener oder abweichender Quittung geschlossen.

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
| generiertes `pi-agent-runtime.env` | sanitierte, private Environmentdatei mit ausschließlich den validierten llama-Launcherfeldern |
| `integrations/pi/models.json` | getrackte statische Ein-Modell-Quelle; Task 5 veröffentlicht sie als lokales/sicheres Paar für den deterministischen ersten Offline-Start, einziger erlaubter Dummy-Key ist `providers["llama.cpp"].apiKey: "local"` |
| `integrations/pi/` | versionierte Settings-, Prompt-, Gondolin- und Extension-Templates |
| `infra/systemd/fluxibri-local-llama.service.in` | kontextsensitiv gerendertes User-Unit-Template für Loopback-Router mit enger Dateisystemfreigabe |
| `scripts/ops/local-pi.sh` | idempotente Befehle für Preflight, Install, Start, Stop, Status, Test und Rollback |
| getracktes `pi-local`-Quellartefakt | Gesundheitsprüfung, deterministisches Modellladen und Startvertrag des vertrauenswürdigen Pi-Profils; Task 5 installiert den Launcher |
| getracktes `pi-safe`-Quellartefakt | separates Agent-Verzeichnis und fail-closed Gondolin-Gate; Task 12 aktiviert erst den sicheren Pfad |
| externe Safe-Aktivierungsquittung | benutzereigener Freigabebeleg außerhalb des Releasebaums für exakten Tree-, Lock- und Abnahmebericht-Digest |
| Installationsmanifest | vorab gepinnte Versionen/Integritäten, Commit-IDs, Modellgröße und SHA-256 |
| Extensiontests | Vertrags-, Sicherheits- und Fehlerfalltests für eigene TypeScript-Extensions |
| aktive Fluxibri-Dokumentation | README, Architektur, Supported Runtimes, Setup-How-to und lokale Runtime-Referenz |

Benutzer-Service und Launcher werden so gebaut, dass ein erneuter Installationslauf keine Duplikate anlegt und bestehende fremde Konfiguration nicht ungeprüft überschreibt. Die Altlastenerfassung versiegelt dazu genau einmal ein Schema-2-Inventar, dessen Einträge `launchCommand`, `contentPath` und `contentSha256` verbinden. Bei systemd bleibt der vollständige `systemctl --user cat`-Snapshot aus Basis-Unit und Drop-ins um die effektive `ExecStart`-Beobachtung bytegleich und bindet genau eine wirksame Kommandozeile; Desktop- und Crontab-Einträge erhalten dieselbe Snapshot-Bindung. Sidecars und Inventar werden Create-exclusive publiziert. Der alte Harness unter `/home/codeai/pi-agent` bleibt unverändert erhalten.

Managed Targets werden pro Ziel mit `flock` und stabilen Quell-/Zielbeobachtungen serialisiert. Vor jeder ersten Target-Publikation hält ein Create-exclusive Origin-Intent den unveränderlichen Ausgangszustand fest; auch byteidentischer Fremdbestand erhält ein hash- und modusgebundenes Backup. Ein Schema-2-Ownership-Ledger bewahrt diesen Ursprung, wird erstmals Create-exclusive publiziert und bei späteren Ständen nur durch atomaren Exchange mit Compare-and-swap-Prüfung und Recovery ersetzt. Crash-Wiederanläufe akzeptieren ausschließlich versiegelten Ursprung oder geplanten Managed-Stand. Symlink-, Hardlink-, Manipulations- und Rennbedingungen werden isoliert oder brechen ohne unbelegtes Überschreiben geschlossen ab.

## Verifikationsprovenienz

Die unveränderliche Ausgangsbasis liegt außerhalb des Repositorys unter `BASELINE_ROOT=${XDG_STATE_HOME:-$HOME/.local/state}/fluxibri/local-pi-baselines/088f418ee340a41bd9298902de9af458ae8cac40`; der externe Anchor ist `${BASELINE_ROOT}.manifest.sha256`. Der Baum wird privat gestaged und create-exclusive publiziert. Der Baseline-Elternpfad gehört explizit dem aufrufenden Benutzer und bleibt `0700`; `${BASELINE_ROOT}` sowie jedes darin angelegte Verzeichnis einschließlich `mkdocs-site` sind benutzereigen und `0555`. Alle Evidenzdateien, Starting-SHA, internes Manifest und externer Anchor sind benutzereigen und `0444`. Existierende Pfade werden nur validiert und niemals ersetzt.

Die erste flüchtige Erfassung unter `/tmp/fluxibri-local-pi-baseline` wurde gelöscht. Der dauerhafte Beleg wurde transparent als Rekonstruktion aus dem unveränderlichen Startcommit `088f418ee340a41bd9298902de9af458ae8cac40` mit denselben neun Befehlen erzeugt. Alle laufenden Comparatoren sowie Commit- und Task-13-Gates lesen ausschließlich `BASELINE_ROOT`; der Comparator-MkDocs-Lauf schreibt exakt nach `${BASELINE_ROOT}/mkdocs-site`. Direkte MkDocs-Qualitätsgates schreiben dagegen ausschließlich nach `/tmp/fluxibri-local-pi-mkdocs-site` und niemals in den versiegelten Baselinebaum.

## Fehlerbehandlung

- Ein nicht erreichbarer Router führt zu einer konkreten Diagnose mit Logpfad, nicht zu einem Cloud-Fallback.
- Ein fehlendes oder unvollständiges GGUF wird vor dem Serverstart erkannt.
- Ein fehlender Modellstatus, Load-Timeout oder zweites geladenes Modell verhindert den Pi-Start.
- Eine erfolgreiche Load-/Unload-POST-Antwort gilt nicht als Abschluss; terminale Fehlerzustände, Child-Exit und `/props`-Abweichungen verhindern den Pi-Start.
- Eine syntaktisch valide, aber durch fremdes Fragment oder Drop-in effektiv veränderte User-Unit verhindert Installation und Start.
- Der Installer startet oder restartet keinen Prozess, aktiviert nur nach ausdrücklichem `--enable` und verändert User-Linger nie.
- Speicherfehler reduzieren zuerst Kontext oder GPU-Offload; sie wechseln nicht verdeckt das Modell.
- Fehlerhafte Tool-Call-JSONs werden als Modell-/Templatefehler sichtbar gemacht und in einem reproduzierbaren Testfall festgehalten.
- Ein nicht verfügbarer SearXNG-Endpunkt meldet Suche als nicht verfügbar; er wechselt nicht automatisch zu einem externen Suchanbieter.
- Das sichere Profil fällt bei fehlender externer Aktivierungsquittung sowie bei Release-, Receipt-, VM- oder Policyfehlern geschlossen aus.
- Langlaufende Downloads verwenden fortsetzbare temporäre Dateien und werden erst nach erfolgreicher Integritätsprüfung aktiviert.

## Migration und Rückweg

Der vorhandene Eigenbau unter `/home/codeai/pi-agent` und sein Startskript bleiben während der Einführung unverändert. Neue Befehle und Dienste verwenden eigene Namen und kollidieren nicht mit Port 5000 des alten Profils.

Nach vollständiger Abnahme wird der alte Autostart, falls vorhanden, deaktiviert. Löschen oder Archivieren erfolgt erst nach separater Zustimmung. Ein Rückweg besteht aus dem ausdrücklichen Stoppen des neuen User-Service und erneutem Start des unveränderten Altprofils. Für den neuen Dienst bewahrt Rollback jeden vorbestehenden Enable-Zustand und entfernt nur unverändert wiedergefundene Symlinks, deren erstmalige Erzeugung die Fluxibri-Provenienz belegt; es verwendet kein breites `disable`. Ein früherer Gondolin-Release darf nur dann wieder als `current` aktiviert werden, wenn seine unveränderte externe Operatorquittung weiterhin passt; Rollback erzeugt niemals Vertrauen aus einem internen Release-Manifest.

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
- Unmittelbar vor jedem einzelnen `POST /models/unload` und `POST /models/load` belegt ein eigenes unadressiertes `GET /props` ohne intervenierenden Routeraufruf exakt Routerrolle, `max_instances == 1` und deaktiviertes Autoload; ein einmaliger Check pro Lifecycle genügt nicht.
- Ein Kaltstart lädt exakt die Router-ID `Qwen3.8-27B-UD-Q4_K_M`; `--models-max 1`, asynchron geprüftes Unload-before-load und terminales Load-Polling verhindern ein zweites Modell.
- Health-, Model-List-, modelladressiertes `/props` und Chat-Completions-Tests bestehen.
- Ein leeres Pi-Agentverzeichnis findet unter `PI_OFFLINE=1` ohne vorhandenen `models-store.json` ausschließlich `llama.cpp/Qwen3.8-27B-UD-Q4_K_M` aus dem verwalteten statischen Katalog.
- `/props` und Pi melden als effektives `contextWindow` in Phase A exakt 16.384; jede Abweichung ist ein harter Konfigurationsfehler.
- Eine tokenbasierte Grenzprobe löst Auto-Compaction vor `contextWindow - reserveTokens` aus und beweist dies im Session-JSONL, bevor llama.cpp einen Overflow liefert.
- Der 16K-Lasttest umfasst mindestens 12K Eingabetokens, 1K Generierung und zehn Minuten Warmbetrieb. Er besteht nur ohne OOM/Exit 137, bei mindestens 1,5 GiB `MemAvailable`, höchstens 512 MiB zusätzlicher Swapbelegung und durchschnittlich weniger als 1 MiB/s Swap-I/O nach der Aufwärmphase. 32K wird in Phase A weder getestet noch aktiviert; das deaktivierte Extended-Profil wartet auf den separat atomisch gerenderten und geprüften `models.json`-Katalog.
- Antworten enthalten keine NaNs, Parserlecks oder unaufgelösten Tool-Call-Textmarker.

### User-Service

- Template- und Runtime-Env-Renderer bestehen RED/GREEN-Fixtures für Leerzeichen, Backslash, Quotes, `$`, `%`, tokenartige Werte, Steuerzeichen und unbekannte Variablen ohne rekursive Ersetzung oder Argumentinjektion.
- Die rohe Userkonfiguration ist nicht das `EnvironmentFile=`; die sanitierte Datei ist benutzereigen, regulär, `0600` und enthält exakt die Launcher-Allowlist einschließlich der drei einmal kanonisch gebundenen absoluten Rootwerte.
- Die read-only Vorprüfung verwirft eine fremde oder unbelegte gleichnamige Unit, einen fremden `FragmentPath`, jedes Drop-in und einen Manager-`UnitPath`, der die kanonische Zielunit nicht auflösen kann, vor der ersten Dateimutation; Fehler-Fixtures bleiben byteidentisch.
- `systemd-analyze --user verify` besteht; die nach Publikation erneut geprüften effektiven Eigenschaften bestätigen exakten `FragmentPath`, leere `DropInPaths`, Launcher, Runtime-Env, Read-only auf Runtime-Env/Data/State, Cache als einzigen Read-write-Pfad, leere Capability-Grenze, SUID/SGID-Sperre, Mount-Syscallfilter, `UMask=0077`, Journalausgabe und `PrivateDevices=no`. Ein RED-/Host-Smoke mit geleerten oder absichtlich abweichenden Manager-`XDG_*`-Werten belegt, dass Runtime-Env, Unit-Sandbox und Launcher bytegleich denselben Installationsbaum verwenden.
- Install ohne `--enable` lässt den Enable-Zustand unverändert; Install mit `--enable` startet oder restartet nichts. Keine Operation aktiviert Linger.
- Ein Enable-/Rollback-Roundtrip erhält vorbestehende und konkurrierend geänderte Symlinks und entfernt nur exakt protokollierte, unveränderte Fluxibri-Links.
- `make local-pi-check` führt vier getrennte `bash -n`-Aufrufe und ausschließlich nicht mutierende Asset-, Fixture- und gerenderte Unit-Prüfungen aus.

### Agent und Werkzeuge

- Pi kann in einem temporären Repository lesen, schreiben, exakt editieren, suchen und einen Shelltest ausführen.
- Je ein Test erzwingt einen Tool-Call, einen Tool-Result-Roundtrip und eine Antwort ohne Tool.
- Session Resume, Tree und manuelle sowie automatische Compaction funktionieren.
- Ein mindestens 20-turniger Agentlauf bleibt stabil.

### Isolation

- `pi-safe` kann innerhalb von `/workspace` arbeiten.
- Der öffentliche `pi-safe`-Launcher akzeptiert null Argumente; jeder Injectionversuch einschließlich Extension-, Provider-/Modell-, Agentverzeichnis-, Package-/Skill-/Theme-, Session- oder Trust-Override scheitert vor Receiptprüfung und Pi-Start.
- Alle sieben eingebauten Werkzeuge werden außerhalb von `/workspace` blockiert.
- Eine absichtlich bösartige Extension im normalen globalen Agent-Verzeichnis und eine zweite unter Projekt-`.pi` werden im sicheren Profil nachweislich nicht geladen.
- Shell-Netzwerk aus der Gondolin-VM ist standardmäßig blockiert.
- Ein Gondolin-Fehler ermöglicht keine Hostausführung.
- Nicht freigegebene Host-Extensions sind im sicheren Profil nicht geladen.
- Ein selbst erzeugtes Manifest oder `verification.json` im Releasebaum kann `pi-safe` ohne passende externe, private Operatorquittung nicht aktivieren.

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
| Offline-Erststart sieht kein dynamisches Routermodell | verwaltetes statisches `models.json`, exakt begrenzter Dummy-Key `local`, leerer-Agentdir-Smoke |
| Unit-Templatewert wird als Specifier, Environment oder zweiter Token interpretiert | einmalige kontextsensitive Renderphase, strikte Pfadvalidierung und Injection-Fixtures |
| Fremdes Drop-in schwächt Loopback oder Sandbox | effektive Prüfung von Fragment, Drop-ins, ExecStart, Environment und Dateisystempfaden nach `daemon-reload` |
| Rollback entfernt manuelle Enable-Symlinks | create-exclusive Ursprungsprovenienz und zielidentische Einzelentfernung statt breitem `disable` |
| Drittanbieter-Extension führt Hostcode aus | Source Review, Versionspinning, minimale Featureaktivierung, safe-Profil-Allowlist |
| Gondolin-ARM64-Inkompatibilität | QEMU/KVM-Preflight, protokollierter TCG-Test, Boot-/Escape-Test, fail closed |
| Safe-Release autorisiert sich selbst | externes benutzereigenes Receipt bindet Tree-, Lock- und bestandenen Reportdigest; internes Manifest ist nie Freigabe |
| Host-Shell kann direkt ins Netz | Im Hostprofil klar dokumentierte Vertrauensgrenze; im Safe-Profil gesperrtes VM-Netzwerk und keine Host-Extensions |
| Websuche verletzt Offline-Erwartung | Webextension als bevorzugter expliziter Pfad, klare Kennzeichnung, keine automatische externe Alternative |
| Audio verdrängt Hauptmodell aus RAM | separate Phase und bedarfsgesteuerter Prozesslebenszyklus |

## Quellen

- [Pi Agent Harness, gepinnter Quellstand](https://github.com/earendil-works/pi/tree/914cf1472e715297caa30db4b9535d534a9eb718)
- [Pi llama.cpp router, gepinnte Dokumentation](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/docs/llama-cpp.md)
- [Pi `models.json`, gepinnte Dokumentation](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/docs/models.md)
- [Pi Offline-/Telemetry-Umgebung, gepinnte Dokumentation](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/docs/environment-variables.md)
- [Pi CLI-Argumentparser ohne Sentinel, gepinnter Quellstand](https://github.com/earendil-works/pi/blob/914cf1472e715297caa30db4b9535d534a9eb718/packages/coding-agent/src/cli/args.ts)
- [Qwen3.8-27B](https://huggingface.co/Qwen/Qwen3.8-27B)
- [Unsloth Qwen3.8-27B GGUF](https://huggingface.co/unsloth/Qwen3.8-27B-GGUF)
- [llama.cpp Vulkan build, gepinnter Quellstand](https://github.com/ggml-org/llama.cpp/blob/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/docs/build.md#vulkan)
- [llama.cpp Router und Modelllebenszyklus, gepinnter Quellstand](https://github.com/ggml-org/llama.cpp/blob/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/tools/server/README.md#using-multiple-models)
- [systemd 259 `EnvironmentFile=` und Dateisystem-Namespace](https://github.com/systemd/systemd/blob/v259/man/systemd.exec.xml)
- [systemd 259 Unit-/Drop-in-Vertrag](https://github.com/systemd/systemd/blob/v259/man/systemd.unit.xml)
- [systemd 259 Enable-/Disable-Semantik](https://github.com/systemd/systemd/blob/v259/man/systemctl.xml)
- [systemd 259 `ExecStart=`-Expansion](https://github.com/systemd/systemd/blob/v259/man/systemd.service.xml)
- [pi-local-rag package record](https://pi.dev/packages/pi-local-rag)
- [pi-sessions package record](https://pi.dev/packages/pi-sessions)
