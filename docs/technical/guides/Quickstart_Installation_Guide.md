# Quickstart Installation Guide

# # Übersicht

Das erweiterte Quickstart-System von Fluxibri ermöglicht eine
vollständig automatisierte Installation auf einem frischen
Ubuntu-System. Seit dem 25. September 2025 ist der komplette Pfad von
der Provisionierung bis zur TUI als „Quickstart Stable" validiert:
Vorbereitung, Build, TUI-Preflight und anschließender
`fluxibri up`-Start laufen ohne manuelle Nacharbeiten durch. Fehlende
Abhängigkeiten werden standardmäßig automatisch erkannt und installiert.
Der Schalter `--with-install` bleibt kompatibel, ist aber optional;
verwenden Sie `--no-install`, um nur Prüfungen auszuführen.

# ## Was „Quickstart Stable" umfasst

-   **Modelle & Hugging Face:** Quickstart normalisiert
    `.env`/`.env.local` automatisch, expandiert Pfade wie
    `/fluxibri-models/...` zu `$HOME/fluxibri-models/...` und lädt die
    in `SMALL_MODEL_REPO`, `MICRO_MODEL_REPO`, `BIG_MODEL_REPO` usw.
    referenzierten Dateien inklusive `/resolve/main/<Datei>`-Suffix
    herunter. Für verschachtelte Modelle wie
    `microsoft/Phi-3-mini-4k-instruct-onnx` wird der benötigte Pfad
    `cpu_and_mobile/...` automatisch ergänzt, sodass Quickstart,
    `fluxibri model env --download` und der Orchestrator denselben
    Speicherort verwenden. Nach erfolgreichem Download übernimmt der
    Orchestrator diese lokalen Pfade; es sind keine zusätzlichen
    Curl-Befehle mehr nötig.
-   **Whisper & Voice:** Das Skript richtet Whisper Mini (Binary +
    Modell) repo-lokal ein und exportiert
    `WHISPER_BIN`/`WHISPER_MODEL_PATH` für spätere Runs.
-   **Orchestrator Sync:** Quickstart führt nach dem Download
    `fluxibri model ensure` aus, berechnet so die SHA256-Digests der
    konfigurierten Modelle und schreibt sie in das lokale
    Cache-Verzeichnis. Der Orchestrator übernimmt dieselben Pfade und
    startet sofort; die periodische Modell-Synchronisation läuft nur
    noch im Hintergrund und blockiert den gRPC-Boot nicht mehr.
-   **Llama-Validierung:** Direkt nach dem Generieren der CGO-Flags ruft
    Quickstart automatisch `scripts/checks/check_llama_env.sh` auf. Bei
    fehlenden Symbolen oder abweichenden `CGO_*`-Flags werden
    `scripts/setup_llama_cpp.sh --force` und `go run ./cmd/llama_flags`
    erneut ausgeführt, anschließend lädt Quickstart
    `local_env/llama_env.sh` neu, bevor der CLI-Build startet. So
    bleiben Header, pkg-config-Metadaten und der gebaute
    `fluxibri`-Binary synchron und verhindern Laufzeitsegfaults beim
    Laden der GGUF-Modelle. Seit September 2025 normalisieren die
    erzeugten `CGO_LDFLAGS` Pfade, die noch auf
    `third_party/llama.cpp/build/<arch>` zeigen, automatisch auf die
    installierten Artefakte, damit Cross-Builds keine doppelten
    `install/lib`‑Segmente mehr erzeugen.
-   **HF-Token-Prüfung:** `check_hf_login` verifiziert
    `HF_TOKEN`/`HUGGINGFACE_TOKEN` vor dem ersten Download. Fehlende
    oder ungültige Tokens werden früh gemeldet.
-   **Lokaler phi-mini Stub:** Quickstart startet automatisch
    `cmd/phi_mini_embed_server`, wenn `CTX_STORE=warp` und kein
    `PHI_MINI_ENDPOINT` gesetzt ist. Der Preflight prüft `/healthz` und
    schickt einen kurzen Embed-Ping, damit Warp-Core Warmups
    out-of-the-box mit echten Vektoren laufen; setzen Sie eine eigene
    URL oder `PHI_MINI_STUB_DISABLE=1`, wenn ein produktiver
    Embed-Service verfügbar ist.

# ## Warp-Core Benchmarks

-   **Recall & Energie prüfen:** Nach erfolgreichem Quickstart steht das
    Kommando `warpbench` (Build über `go build ./cmd/warpbench`) bereit.
    Es akzeptiert vorbereitete Query-Vektoren (`--queries queries.json`)
    und die persistierte Warp-Core-Store-Datei
    (`--store path/to/warpstore.gob`). Die Ausgabe enthält Recall@K,
    p95-Latenz sowie Tokens/Joule -- ideal für Regressionstests nach
    Änderungen an `pkg/warpstore` oder GPU-/ANN-Konfigurationen.

-   **Sample Workflow:**

    ``` bash
    go build -o warpbench ./cmd/warpbench
    ./warpbench --store $HOME/.fluxibri/warp_store/warp.gob --queries benchmarks/hotpot_qa_vectors.json --top_k 10 --refine=true
    ```

    Die JSON-Datei erwartet pro Eintrag ein Float-Vektor-Feld (`vector`)
    und eine Liste relevanter Dokument-IDs (`expected`). Nutzen Sie
    bestehende Evaluations-Snippets oder exportierte Embeddings aus
    Ihrer Pipeline, um diesen Benchmark zu füttern.

Diese Schritte wurden im Build-Log `logs/quickstart_20250925-182507.log`
und beim anschließenden `./fluxibri up` validiert.

# ## LatentReasoner (experimentell)

-   Protobuf-Stub-Generierung (Go):
    `protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/latent/latent.proto`
-   Python-Worker (Activation Steering) vorbereiten:
    `python -m pip install grpcio grpcio-tools torch` und
    `python -m grpc_tools.protoc -I proto --python_out=workers/latent_steer --grpc_python_out=workers/latent_steer proto/fluxibri/latent/latent.proto`
-   Feature-Flag setzen: `LATENT_REASONER_ENABLED=1` und
    `LATENT_REASONER_ADDR=localhost:9105`
-   CLI Bench aktivieren:
    `go test -tags latentbench ./cmd/fluxibri -run LatentBench` oder
    `go build -tags latentbench ./cmd/fluxibri` und
    `fluxibri tools latent-bench --dry-run --runs 3`

# # Automatische Installation

# ## Grundlegende Verwendung

``` bash
# Vollständige automatisierte Installation (Provisioning only)
./scripts/quickstart.sh

# Direkt nur die Vorbereitung fahren
./scripts/quickstart.sh --prepare-only

# Umgebungsvariablen für automatisierte Installation
QUICKSTART_WITH_INSTALL=1 ./scripts/quickstart.sh
```

Alternative ohne Quickstart-Skript (nur TUI, wenn Artefakte bereits
existieren):

``` bash
# Interaktive TUI mit Preflight und Modell-Check
fluxibri up

# Headless (nicht-interaktiv)
fluxibri up --non-interactive
```

> Hinweise: - Sowohl Quickstart als auch `fluxibri up` starten
> automatisch den lokalen phi-mini Stub, wenn `CTX_STORE=warp` gesetzt
> ist und kein `PHI_MINI_ENDPOINT` konfiguriert wurde. Setzen Sie
> `PHI_MINI_ENDPOINT` (oder `PHI_MINI_STUB_DISABLE=1`), um einen
> produktiven Embedding-Dienst zu verwenden. - Dev Up (`fluxibri up`)
> prüft bei jedem Start mittels `fluxibri model env --download`, ob die
> in `.env`/`.env.local` hinterlegten Modelle vorhanden sind. Fehlende
> Dateien werden nachinstalliert, sodass die TUI auch ohne vorherigen
> Quickstart lauffähig bleibt. - Bereits kompilierte Binaries unter
> `build/` werden wiederverwendet. Eine Neu-Kompilierung findet nur
> statt, wenn `go list -f {{.Stale}}` ein veraltetes Paket meldet oder
> `DEVUP_FORCE_BUILD=1` gesetzt ist. Die historischen Flags
> `DEVUP_SKIP_BUILD` bzw. `NO_ON_THE_FLY_BUILD` erzwingen weiterhin
> reine Reuse-Läufe. - `fluxibri prompt …` gibt jetzt die `job_id`
> direkt aus und zeigt Status-Events
> (CLAIMED/GENERATING/PROGRESS/COMPLETED/FAILED) live an. Das
> erleichtert das Debuggen von Retries und Dead-Letter-Fällen. -
> `fluxibri ask` arbeitet ohne Session, bis du `--session <id>` setzt.
> Mit Session landen Unterhaltungen unter `~/.fluxibri/chat/<id>.jsonl`
> und lassen sich via `--history` wiedergeben. Verwenden Sie `--docs`,
> um die vom Retriever gelieferten Top-Snippets auf `stderr` anzuzeigen
> -- ideal, um Warp-Core-Ergebnisse zu verifizieren. - Die neue
> Umgebungsvariable `WORKER_CLAIM_MIN_IDLE_MS` steuert, wie lange Worker
> auf ausstehende Redis-Events warten, bevor Jobs per `XAUTOCLAIM`
> zurückgeholt werden. Ein Wert ≥500 ms vermeidet Doppel-Claims bei
> laufenden Jobs. - Session-Memory-Parameter
> (`SESSION_MEMORY_MAX_SENTENCES`, `SESSION_MEMORY_SENTENCES_PER_DOC`,
> `SESSION_MEMORY_TTL_SEC`) steuern, wie viele Focus-Mode-Sätze pro
> `session_id` persistiert werden und wie lange sie verfügbar bleiben.
> Die gespeicherten Sätze werden bei Folgeturns wieder als Kontext
> eingeblendet und in den Warp-Core-Fokus integriert.

# # Monitoring & Metriken

-   **Prometheus-Endpoint:** `fluxibri up` startet standardmäßig einen
    Exporter auf `http://localhost:${PROM_PORT:-8000}/metrics`. Nutzen
    Sie
    `watch -n5 'curl -s localhost:8000/metrics | rg "worker_jobs_total"'`,
    um Durchsatz und Latenzen live zu verfolgen, oder binden Sie den
    Endpoint in Grafana ein.
-   **Warp-Core-Qualität:** Über die neue CLI-Option
    `fluxibri ask --docs` können Sie die abgerufenen Sätze eines
    Sessions mitsamt Doc-IDs kontrollieren und so Focus-Mode- oder
    Contrastive-ICL-Experimente nachvollziehen.
-   **Redis-Streams:** Setzen Sie bei Bedarf
    `redis-cli xpending jobs.small   flux-workers`, um zu prüfen, ob
    Worker durch `WORKER_CLAIM_MIN_IDLE_MS` ausreichend Wartezeit vor
    Reclaims einhalten.
-   **Auto-Claim-Metriken:** Die Histogramme
    `worker_claim_pending_idle_seconds` und `worker_claim_retries_total`
    zeigen im Prometheus-Endpoint, ob weitere Feinjustierungen (z. B.
    höhere `WORKER_CLAIM_MIN_IDLE_MS`) nötig sind. \> - Der CLI-Befehl
    `fluxibri status <job_id>` liest jetzt sowohl den \> Pub/Sub-Stream
    (`status:<job_id>`) als auch die persistente Hash-Struktur \>
    `job_status:<job_id>` aus Redis. Damit bleiben State, Worker,
    Timestamps \> und Token-Progress auch nach einem Neustart sichtbar
    (TTL ≈ 6 h).

# # Architekturprofil (automatische CPU‑Erkennung)

Quickstart erkennt die Host‑Architektur und passt Build‑Parameter
zentral an. Das betrifft insbesondere llama.cpp und die
Container‑Plattformen.

-   Host‑Erkennung: `GOARCH` (Fallback `uname -m`) →
    `QUICKSTART_HOST_ARCH` (`amd64`/`arm64`).
-   Container‑Plattformen: Standard
    `QUICKSTART_STACK_PLATFORMS="linux/${GOARCH}"` (überschreibbar).
-   ARM64 Defaults:
    - `LLAMA_ARM_BASELINE` wird automatisch aus `/proc/cpuinfo`
        abgeleitet:
        - mit `asimddp` → `armv8.2-a+dotprod` (falls vorhanden
            zusätzlich `+i8mm`)
        - sonst → `armv8-a`
    - `LLAMA_LTO=0` (LTO deaktiviert) -- stabilere Builds auf ARM.
        Aktivieren nur mit gepatchtem llama.cpp.
-   AMD64 Defaults:
    - `LLAMA_LTO=1` (Standard), kann bei Bedarf überschrieben werden.

Overrides bleiben erhalten: gesetzte Umgebungsvariablen haben Vorrang
vor den Quickstart‑Defaults. Die Werte gelten für den aktuellen Lauf und
werden bei Bedarf in den Build‑Schritten weitergereicht
(CMake/Pkg‑Config für llama.cpp).

# # Performance‑Tuning (CPU & Timeouts)

-   Volle CPU‑Nutzung:
    - `WORKER_THREADS=$(nproc)` explizit setzen oder `ENERGY_MODE`
        leer/`balanced` wählen.
    - Worker setzt automatisch `GOMAXPROCS`, `OMP_NUM_THREADS`,
        `GGML_N_THREADS` sowie `OMP_PROC_BIND=close`,
        `OMP_PLACES=cores`.
-   Schnellere Wiederholungen: `ENABLE_KV_CACHE=1` aktiviert den
    KV‑Cache.
-   Streaming‑Flush: Für weniger Overhead `STREAM_FLUSH_INTERVAL_MS=200`
    und `STREAM_FLUSH_CHARS=128` testen.
-   Timeouts skalieren: `JOB_TIMEOUT_AUTO=1` + optional
    `WORKER_TARGET_TPS=20` (Standard 15). Die dynamische Berechnung
    erhöht das Job‑Timeout je nach `max_tokens` (+5s Puffer) und fällt
    nie unter `JOB_TIMEOUT_SEC`.
-   RAG-Präzision nachregeln: `FOCUS_MODE_SENTENCES=1` +
    `RERANK_ENABLE=1` aktivieren Fokussatz-Pakete und
    Cross-Encoder-Reranking. Quickstart setzt
    `RERANK_PROVIDER=llama-server` automatisch (fällt auf `overlap`
    zurück, wenn kein `/v1/rerank`-Endpoint erreichbar ist).

# # Chat‑Speicher (Redis)

Wenn Clients `conversation_id` an `/v1/chat/completions` senden,
speichert der API‑Server Chat‑Turns in Redis und stellt die letzten
Nachrichten als kompakten Prompt‑Vorspann wieder her.

-   `CHAT_TTL_SEC` -- Lebensdauer der History (Default 86400).
-   `CHAT_HISTORY_MAX` -- Anzahl gespeicherter Nachrichten pro
    Conversation (Default 30; neueste bleiben).

Quickstart ruft dabei `scripts/bootstrap/install_system_prereqs.sh` auf,
um cmake, Compiler-Toolchains, ccache, Redis, libcurl-Header, ffmpeg
sowie Git/Git LFS nachzuinstallieren. Zusätzlich richtet die Build-Phase
standardmäßig Whisper Mini ein
(`scripts/bootstrap/setup_whisper_mini.sh`), sodass STT und Voice-Tests
sofort einsatzbereit sind. Mit `--dry-run` sehen Sie die vorgesehenen
Paketmanager-Kommandos, ohne Änderungen vorzunehmen:

``` bash
CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe
```

**Note:** Fluxibri Core requires Go 1.25.0 or later. Ensure your Go
installation is up to date before building.

Sobald die Systempakete bereitstehen, lädt Quickstart automatisch die in
`.env` konfigurierten Hugging-Face-Modelle (`SMALL_MODEL_REPO`,
`MICRO_MODEL_REPO`, `BIG_MODEL_REPO` usw.) herunter. Dabei werden
relative Repositorien (`google/gemma-2b`) automatisch zu direkten
Download-URLs
(`https://huggingface.co/google/gemma-2b/resolve/main/<Datei>?download=1`)
erweitert. Fehlen Konfigurationswerte wie `HF_TOKEN` oder die Zielpfade
(`SMALL_MODEL_PATH`), erscheint ein Hinweis mit den noch offenen
Variablen. Sie können den Download jederzeit separat anstoßen:

``` bash
./fluxibri model env --download
```

# ## Verfügbare Optionen

# # Dünne Bootstrap-Schicht (empfohlen; jetzt Standard)

``` bash
# Read-only Checks
./scripts/doctor.sh

# Delegation in Dev-Container oder Makefile-Tasks (standardmäßig aktiv) für Provisioning
./scripts/quickstart.sh

# TUI starten, sobald Quickstart durch ist
./fluxibri up
```

Quickstart delegiert jetzt standardmäßig: Zuerst läuft der read‑only
`doctor`, anschließend wird --- wenn verfügbar --- ein Dev‑Container
gestartet und darin `make build test` (und optional die TUI) ausgeführt.
Fällt kein Dev‑Container an, werden Makefile‑Tasks auf dem Host genutzt.
Schlägt der `doctor` fehl (fehlende Tools), fällt Quickstart automatisch
auf die integrierte Pipeline mit Installer‑Schritten zurück.

Opt‑out: Verwenden Sie `--no-delegate` oder setzen Sie
`QUICKSTART_NO_DELEGATE=1`, um die integrierte Pipeline zu erzwingen.

# ### Automatische Installation

Die automatische Installation läuft jetzt standardmäßig. Der historische
Schalter `--with-install` kann weiterhin verwendet werden, ändert aber
nichts am Verhalten. Nutzen Sie `--no-install`, wenn nur Prüfungen ohne
Paketinstallation gewünscht sind.

# ### Sprachunterstützung

Whisper Mini (Binary + GGML-Modell) wird automatisch eingerichtet.
Verwenden Sie `--skip-whisper` oder setzen Sie
`QUICKSTART_SKIP_WHISPER=1`, wenn Sie eigene Sprachpipelines betreiben.

# ### Umgebungsvariablen

-   `QUICKSTART_WITH_INSTALL=1` - Aktiviert automatische Installation
-   `QUICKSTART_SKIP_PREPARE=1` - Überspringt die Vorbereitungsphase
-   `QUICKSTART_SKIP_BUILD=1` - Überspringt die Build-Phase
-   `QUICKSTART_SKIP_TESTS=1` - Überspringt alle Tests
-   `QUICKSTART_NO_DELEGATE=1` - Delegation deaktivieren (erzwingt
    integrierte Pipeline)
-   `QUICKSTART_DELEGATE=1` - Delegation unabhängig von Auto‑Erkennung
    erzwingen

# # Unterstützte Paketmanager

Das System erkennt automatisch den verwendeten Paketmanager und
installiert die entsprechenden Pakete:

# ## APT (Ubuntu/Debian)

``` bash
# Automatisch installierte Pakete:
sudo apt-get install -y libqrencode-dev libzbar-dev libopus-dev ffmpeg git-lfs libcurl4-openssl-dev ccache redis-stack-server
```

# ## DNF (Fedora/RHEL/CentOS)

``` bash
# Automatisch installierte Pakete:
sudo dnf install -y qrencode-devel zbar-devel opus-devel ffmpeg git-lfs libcurl-devel ccache redis
```

# ## Homebrew (macOS)

``` bash
# Automatisch installierte Pakete:
brew install qrencode zbar opus ffmpeg git-lfs curl ccache redis
```

# # Installierte Abhängigkeiten

# ## Memvid/Video Processing

-   **libqrencode-dev** - QR-Code Generierung für Memvid
-   **libzbar-dev** - QR-Code Erkennung für Memvid
-   **ffmpeg** - Video/Audio Processing für Memvid

# ## WebRTC/Audio

-   **libopus-dev** - Opus Audio Codec für WebRTC
-   **libcurl4-openssl-dev** - HTTP Client Library für Downloads

# ## Development Tools

-   **git-lfs** - Git Large File Storage für Model-Dateien
-   **cmake** - Build System für llama.cpp
-   **build-essential** - Grundlegende Build-Tools
-   **ccache** - Compiler-Cache für schnellere Wiederholungs-Builds
-   **redis-stack-server** (oder **redis**) - Persistenter Redis-Dienst
    mit RediSearch-Modul für Vektorfunktionen

# # Konfiguration

# ## Automatische .env Erstellung

Das Quickstart-System erstellt automatisch eine `.env` Datei aus
`.env.example`:

``` bash
# Wird automatisch ausgeführt:
cp .env.example .env
```

# ## Hugging Face Token

Für den Download von Modellen ist ein Hugging Face Token erforderlich:

``` bash
# In .env setzen:
HF_TOKEN=hf_YourTokenHere
HUGGINGFACE_TOKEN=${HF_TOKEN}
```

# ## Model-Pfade

Die Standard-Modelle werden automatisch konfiguriert:

``` bash
# In .env:
MODEL_CACHE="$HOME/fluxibri-models"
SMALL_MODEL_REPO=lm-kit/phi-3.5-mini-3.8b-instruct-gguf
MICRO_MODEL_REPO=TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF
```

# ## Worker-Retries & Dead-Letter-Queue

# ## Leistungs- und Qualitäts-Schalter (Toggles)

Für schnelle Verbesserungen von Antwortqualität und Latenz ohne
Codeänderungen stehen Environment‑Toggles bereit (Details in
`docs/technical/guides/Performance_And_Quality_Toggles.md`). Typische
Beispiele:

``` bash
# Kontext gezielt kürzen und neu gewichten
export CTX_TOP_K=6
export SUM_MAX_DOCS=3
export SUM_CHAR_BUDGET=400
export RERANK_ENABLE=1

# Dynamische Retrieval‑Loops (Backchannel)
export ENABLE_BACKCHANNEL=true

# Persona / Pep‑Talk
export PEP_TALK="You are precise and helpful."
```

# ## Planner/Critic & Web Research (neu)

-   Planner/Preprocessor ist nun standardmäßig aktiv. Deaktivieren per
    `PROMPT_PREPROCESSOR=0` oder `PROMPT_PREPROCESSOR_DISABLED=1`.
-   Vor der Generierung führt der Critic bei niedriger Abdeckung genau
    eine Web‑Recherche‑Augmentation aus:
    - Schwelle per `PLANNER_COVERAGE_STOP` (Default `0.75`) steuerbar.
    - Zusätzlich wird augmentiert, wenn die verifizierten Treffer
        kleiner `SELF_VERIFY_MIN_RESULTS` sind (Default `1`).
-   Web‑Recherche aktivieren: `WEB_RESEARCH_ENABLED=1` und einen
    Provider konfigurieren:
    - Brave: `BRAVE_API_KEY` (optional `BRAVE_ENDPOINT`,
        `BRAVE_DEFAULT_LANGUAGE`, `BRAVE_DEFAULT_COUNTRY`)
    - oder SearxNG: `SEARXNG_ENDPOINT` (optional `SEARXNG_API_KEY`)
    - Reihenfolge/Fallbacks:
        `WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng`
    - Qualitätsstufe:
        `WEB_RESEARCH_DEFAULT_TIER=cheap|balanced|max_fidelity` (Default
        `balanced`)
    - Archivierung/Caching:
        `WEB_RESEARCH_ARCHIVE_BACKENDS=redis,warp`,
        `WEB_RESEARCH_ARCHIVE_TTL=24h`, optional
        `WEB_RESEARCH_WARP_PATH`
    - Reranker: `RERANK_PROVIDER=llama-server` (+
        `LLAMA_SERVER_ENDPOINT` oder `LLAMA_RERANK_ENDPOINT`)
-   Verification‑Gating: `SELF_VERIFY_SYNC_RETRY=1` erlaubt genau einen
    synchronen Retry; weitere Schwellen per `SELF_VERIFY_TOPK` und
    `SELF_VERIFY_MIN_RESULTS`.
-   Telemetrie: Der Orchestrator sendet ein `WEB_RESEARCH`‑Status‑Event
    und erhöht `planner_critic_revisions`.

Beobachtung/Debug: - CLI: `./fluxibri status <job_id>` zeigt `CONTEXT`,
`ESCALATED`, `WEB_RESEARCH` und Laufzeitdaten. - Redis:
`redis-cli PSUBSCRIBE status:<job_id>` für Roh‑Events.

Starten Sie danach erneut `./fluxibri up` oder den betreffenden Dienst.

``` bash
# In .env.local (optional)
WORKER_MAX_RETRIES=2     # Anzahl automatischer Wiederholungen pro Job (0 = aus)
JOB_DEAD_STREAM=jobs.dead
```

Fehlgeschlagene Jobs landen anschließend im Redis-Stream `jobs.dead`.
Statusabrufe (`fluxibri status <job_id>`) zeigen Retries und Fehler
inklusive Zeitstempel an.

# # Vollständiges Setup-Beispiel

# ## 1. Repository klonen

``` bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

# ## 2. Automatische Installation starten

``` bash
# Vollständige Installation mit allen Abhängigkeiten (Provisioning)
./scripts/quickstart.sh
```

# ## 3. TUI starten

``` bash
./fluxibri up --preflight
```

# ## 4. Manuelle Konfiguration (falls erforderlich)

``` bash
# Hugging Face Token setzen (falls nicht bereits vorhanden)
echo "HF_TOKEN=hf_YourNewTokenHere" >> .env.local

# Model-Cache Verzeichnis anlegen
mkdir -p "$HOME/fluxibri-models"
```

# # Zwischenstand: CPU-Tuning für ARM64 und AMD

Die Backlog-Einträge [PERF-21](../../general/backlog.md) bis
[PERF-23](../../general/backlog.md) automatisieren mittelfristig die
CPU-Optimierung. Bis diese Aufgaben umgesetzt sind, helfen folgende
konservative Schritte, um Snapdragon‑X‑(ARM64) und aktuelle
AMD‑Zen‑Systeme besser auszulasten und Antwortzeiten zu verkürzen:

1.  **ARM64/Snapdragon X -- richtige Intrinsics aktivieren**

    ``` bash
# In .env.local setzen und anschließend llama.cpp neu bauen
    echo "LLAMA_ARM_BASELINE=armv8.2-a+dotprod+i8mm" >> .env.local
    ./scripts/bootstrap/setup_llama_cpp.sh --force
    ./check_llama_env   # bestätigt Baseline und gelinkte Bibliotheken
    ```

    Falls die Kombination instabil wirkt, auf `armv8.2-a+dotprod`
    zurückschalten.

2.  **AMD Zen 3/4 -- VNNI/AVX2 in llama.cpp erzwingen**

    ``` bash
    cat <<'EOF' >> .env.local
    export LLAMA_CMAKE_ARGS="${LLAMA_CMAKE_ARGS} -DLLAMA_NATIVE=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_VNNI=ON"
    EOF
    ./scripts/bootstrap/setup_llama_cpp.sh --force
    ```

    Damit werden die wichtigsten SIMD-Pfade für Ryzen-CPUs aktiviert,
    bis PERF-21 das automatisch erledigt.

3.  **Worker-Threads und Affinität justieren**

    ``` bash
    cores=$(nproc)
    threads=$(( cores > 4 ? cores - 2 : cores ))
    cat <<EOF >> .env.local
    WORKER_THREADS=${threads}
    GOMAXPROCS=${threads}
    OMP_NUM_THREADS=${threads}
    EOF
    taskset 0x$(printf '%x' $(( (1<<threads) - 1 ))) ./fluxibri up   # optional, pinnt den Prozess
    ```

    Diese Werte liefern eine solide Ausgangsbasis, bis PERF-22
    automatische Topologie-Heuristiken ergänzt.

4.  **Quantisierung testen und festhalten**

    ``` bash
    ./scripts/quickstart.sh --prepare-only
    ./fluxibri prompt "Warmup" --translate=false >/dev/null
    ./scripts/quickstart.sh --tune-only   # aktuell manuell: Q4_K_M vs. Q5_K_M/Q8_0 vergleichen
    ```

    Notieren Sie den besten Mix in `.env.local` (z. B.
    `SMALL_MODEL_PATH=...Q5_K_M.gguf`). PERF-23 ersetzt diesen manuellen
    Schritt künftig durch einen Quickstart-Benchmark.

5.  **GPU-Backends nutzen**

    ``` bash
# vLLM für GPU-Nodes aktivieren
    echo "FLUXIBRI_BACKEND=vllm" >> .env.local
    echo "VLLM_ENDPOINT=http://localhost:8000" >> .env.local
    ```

    Starten Sie `vllm serve` (oder TensorRT-LLM) auf dem Node, um
    \>60 Token/s mit Mistral‑7B (RTX 4090) zu erreichen. Für Tests
    eignet sich das mitgelieferte `scripts/vllm/README.md`.

6.  **Retry- und Dead-Letter-Verhalten konfigurieren**

    ``` bash
    cat <<'EOF' >> .env.local
    WORKER_MAX_RETRIES=2    # 0 deaktiviert Retries
    JOB_DEAD_STREAM=jobs.dead
    EOF
    ```

    Permanente Fehler landen in `jobs.dead`. Der Befehl
    `fluxibri status <job_id>` zeigt Retry-Versuche und das finale
    Ergebnis an.

Die Kombination aus passender Baseline, Threads und Quantisierung
reduziert die Token-Latenz spürbar und liefert bereits messbare Daten
für die anstehenden Optimierungen.

# # Token-pro-Sekunde optimieren

# ## Backend-Strategie: GPU, CPU und Quantisierung

-   **GPU-Backends aktivieren:** Auf RTX 4090 liefert vLLM mit
    Mistral‑7B rund 60 Token/s; die aktuelle llama.cpp-Implementierung
    erreicht etwa 35 Token/s. Setzen Sie auf GPU-fähigen Nodes
    `FLUXIBRI_BACKEND=vllm` und konfigurieren Sie `VLLM_ENDPOINT`, um
    diesen Durchsatz zu nutzen. TensorRT-LLM verspricht mit INT8/FP8
    noch mehr, erfordert aber ein komplexeres Build-Setup --
    dokumentiert in `scripts/vllm/README.md`.
-   **INT4-Modelle für CPU-Worker:** Das ONNX-Runtime-Backend lädt
    INT4-Modelle mit nur 25 % des FP16-Speicherbedarfs. Im Repository
    gemessene Benchmarks zeigen bis zu 1.3× höhere CPU-Durchsätze
    gegenüber INT8 (z. B. \~15 Token/s für Mistral‑7B‑INT4 auf
    AMD 7540U). Hinterlegen Sie die entsprechenden Pfade
    (`*_MODEL_PATH`) für „small"/„micro"-Worker.
-   **AWQ/GPTQ in vLLM:** vLLM unterstützt 4/8‑Bit Quantisierungen (AWQ,
    GPTQ) mit hoher Genauigkeit. Nutzen Sie den Quickstart-Download
    (`fluxibri model env --download`), um quantisierte Artefakte lokal
    zu cachen und GPU-Speicher zu sparen.
-   **FP8- & Helix-Versuche:** Der Backlog führt FP8-Experimente mit
    Llama 3 70B sowie Helix-Scheduling (KV-Cache-Slicing). Tragen Sie
    Ergebnisse in die entsprechenden Tickets ein, sobald Pilotläufe
    stehen.

# ## Software- und Pipeline-Optimierung

-   **Dynamisches Batching:** vLLM bündelt Prompts automatisch. Für
    CPU/Redis-Pfade sollte der Orchestrator mehrere Anfragen
    zusammenziehen, um Matrix-Multiplikationen besser auszulasten.
-   **Redis-Pipelining:** Das Benchmark-Dokument belegt einen
    Publish-Anstieg von \~300 auf \~1 600 Ops/s mit Pipeline-Batching.
    Senden Sie Tokens in Paketen (z. B. alle fünf Tokens) an den Stream.
-   **Persistente KV-Caches:** Halten Sie pro Modell einen warmen
    KV-Cache und invalidieren Sie ihn nur bei Kontextwechseln. Die Zeit
    bis zum ersten Token fällt damit auf \<1 s (GPU) bzw. niedrige
    Sekundenbereiche (CPU).
-   **PagedAttention & KV-Pruning:** Für lange Kontexte können Sie
    Seitenweise Speicher entladen und so größere Fenster auf kleineren
    GPUs fahren. Die Umsetzung ist im Paged-Attention-Sketch
    dokumentiert.
-   **Go-Runtime tunen:** Setzen Sie `GOGC`/`GOMEMLIMIT` pro Node-Klasse
    und nutzen Sie PGO-Builds (Go 1.24/1.25). Laut Future-Ideas-Dokument
    bringt das +2 bis 14 % Leistung.
-   **Schnellere JSON-Pfade:** Für häufige gRPC-Aufrufe lohnen
    `jsoniter` oder `easyjson` statt `encoding/json`.
-   **Pinned Memory & CUDA-Streams:** Kombinieren Sie Pinned Memory mit
    separaten CUDA-Streams, um nvJPEG-/cuFFT-Artefakte parallel zur
    LLM-Inferenz zu decodieren.

# ## Parallelisierung & Concurrency

-   **Worker-Pools einführen:** Statt „Goroutine pro Job" empfiehlt sich
    ein begrenzter Pool für Build-Koordinator und LLM-Worker. Das
    reduziert Kontextwechsel und glättet CPU-Spitzen.
-   **Concurrency-Plateau einhalten:** Studien im Repository zeigen,
    dass ab \~100 parallelen Requests ein Energieplateau entsteht.
    Nutzen Sie dynamisches Batching und Preemption, um die
    GPU-Auslastung in diesem Bereich zu halten.
-   **gRPC-Streaming testen:** Eine Streaming-Antwort für `Generate`
    (anstelle von Redis Pub/Sub) reduziert Latenz und Overhead. Der
    Entwurf im Backlog skizziert die nötigen Änderungen an
    `proto/llm.proto`.

# ## Modellarchitektur & Expertenmix

-   **Mixture-of-Experts (MoE):** Laden Sie spezialisierte Experten pro
    Worker und aktivieren Sie nur die benötigten. Kleinere Experten
    parallelisieren besser und erhöhen den Durchsatz.
-   **Runtime-Quantisierung & Sparsity:** Ein Controller kann je nach
    `ENERGY_MODE` zwischen Q8/Q4 umschalten oder Gewichte
    sparsifizieren. So wechseln Sie bei Bedarf zwischen Effizienz und
    Genauigkeit.
-   **Prompt-/Pep-Tuning:** Kurze „Pep Talk"-Prompts oder Fantasy-Setups
    verbesserten in Tests die Modellqualität um bis zu 10 %. Halten Sie
    diesen Ansatz als leichtgewichtige Optimierung bereit.

# ## Hardware-Skalierung & Energie

-   **GPU-Budgetierung:** Messungen zeigen, dass GPU-Worker \~8× mehr
    Strom pro Token als CPU-Worker verbrauchen. Aktivieren Sie den
    GPU-Pfad daher gezielt über den Honey-Badger-Scheduler.
-   **Heterogene Cluster:** Kombinieren Sie Raspberry Pi (micro),
    Laptop-CPU (small) und Desktop-GPU (big), um kleine Prompts
    energieeffizient zu bedienen und nur bei Bedarf auf GPUs zu
    wechseln.

# ## Beispiel: CLI-Ausgabe & Fehlermeldung deuten

``` text
2025-09-28T19:37:25+02:00 INFO  logging/interceptors.go:26  /fluxibri.orchestrator.LLMService/GenerateStream stream started (code=OK target=localhost:9000)
How can I help you today?

Agent: "Hello, checking label A12 mapping…"
Customer: "Thanks, variant B14 works; A12 fails intermittently."
Resolution:
Patched label template; confirmed stable.
```

Das Beispiel zeigt, wie `fluxibri prompt` den Verlauf mitsamt Resolution
aufbereitet. Wiederholte Meldungen wie `predict error: decode prompt: 1`
in `pkg/simpleworker` deuten auf ein inkompatibles Prompt-Format oder
ein korruptes Modell hin. Führen Sie den Kontext-Builder erneut aus
(z. B. via `go run ./cmd/context_builder --rebuild`) und stellen Sie
sicher, dass das Worker‑Modell zum aktuell gewählten Backend passt.
Alternativ wärmt `fluxibri up` bzw. `fluxibri devstack` den Index
automatisch an.

> Hinweis (Build ≥ 2025‑09‑28): Die Worker bereinigen den
> llama.cpp-KV-Cache inzwischen automatisch vor jeder Anfrage.
> Aktualisieren Sie die Binaries mit
> `./scripts/quickstart.sh --build-only`, falls der Fehler noch aus
> einer älteren Installation stammt.

# ## Kleine, wirkungsvolle Tweaks (Retriever/Warp)

-   Standard‑Top‑K für den Retriever setzen (ohne Codeänderung):

    ``` bash
    echo "FLUXIBRI_RETRIEVER_TOPK=2" >> .env.local
    ./fluxibri up
    ```

    Der Retriever verwendet dann `TopK=2`, sofern kein expliziter Wert
    übergeben wird (Anfragen ohne explizites `top_k` fallen auf diesen
    Standard zurück).

-   Warp‑Core Flags (Aliases unterstützt):

    - Refinement aktivieren: `WARP_REFINE=1` (Alias:
        `WARP_REFINE_ENABLED=1`)

    - Summaries/Tree Retrieval: `WARP_USE_TREE=1` (Aliase:
        `WARP_TREE_ENABLED=1`, `WARP_USE_SUMMARIES=1`)

    - Feintuning:

        ``` bash
        echo "WARP_REFINE_INFLATE=3" >> .env.local           # 3×K Kandidaten
        echo "WARP_REFINE_MARGIN=0.12" >> .env.local         # Auto‑Refine Margin
        echo "WARP_REFINE_AUTO=1" >> .env.local             # Heuristik an
        ```

    - Energie/Telemetry: Metriken wie `warp_decode_seconds` und
        `warp_refine_candidates_total` werden bereits emittiert;
        Grafana‑Dashboards können diese direkt verwenden.

-   Warp‑Fallbacks & adaptive τ:

    ``` bash
    echo "WARP_FALLBACK_REDIS=1" >> .env.local    # Fallback zu RediSearch bei Latenz/zu wenigen Treffern
    echo "WARP_MAX_LATENCY_MS=120" >> .env.local  # optional: max. erlaubte Warp‑Latenz
    echo "WARP_MIN_RESULTS=1" >> .env.local       # optional: min. Trefferzahl
    echo "WARP_ADAPT_TAU=1" >> .env.local         # τ nach ENERGY_MODE voreinstellen (eco/balanced/performance)
    ```

-   CTX‑CACHE (Redis‑gestützter Kontext‑Cache):

    ``` bash
    echo "CTX_CACHE_REDIS=1" >> .env.local        # Context‑Tree Read‑Through Cache aktivieren
    echo "CTX_CACHE_TTL=10m" >> .env.local        # TTL für Summaries/Leaf‑Tokens (optional)
    echo "CTX_CACHE_WARM=1" >> .env.local         # Cache beim Laden vorwärmen (optional)
    ```

    Anzeigen der effektiven Einstellungen:

    ``` bash
    ./fluxibri env show
    ```

# # Fehlerbehebung

# ## Problem: sudo Passwort wird abgefragt

``` bash
# Für vollständig automatisierte Installation ohne sudo:
# 1. Alle Pakete manuell installieren:
sudo apt-get update
sudo apt-get install -y libqrencode-dev libzbar-dev libopus-dev ffmpeg git-lfs libcurl4-openssl-dev

# 2. Dann Quickstart ohne automatische Installation ausführen:
./scripts/quickstart.sh --no-install
```

# ## Problem: Model-Downloads schlagen fehl

``` bash
# Hugging Face Token überprüfen:
echo $HF_TOKEN

# Token in .env setzen:
echo "HF_TOKEN=hf_YourTokenHere" >> .env.local

# Model-Cache Berechtigungen prüfen:
mkdir -p "$HOME/fluxibri-models"
chmod 755 "$HOME/fluxibri-models"
```

# ## Problem: Redis Stack Server nicht verfügbar

``` bash
# Redis Stack manuell installieren:
curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb $(lsb_release -cs) main" | sudo tee /etc/apt/sources.list.d/redis.list
sudo apt-get update
sudo apt-get install redis-stack-server

# Oder Docker verwenden:
docker run -d --name redis-stack -p 6379:6379 redis/redis-stack-server:latest
```

# # Erweiterte Optionen

# # Hugging Face Auth Troubleshooting

Wenn `401 Unauthorized` bei `huggingface-cli whoami` oder während des
Model-Downloads auftritt, liegt fast immer ein ungültiger/abgelaufener
Token oder ein Token‑Mismatch (CLI vs. Umgebungsvariable) vor.

-   Alte Tokens löschen und neu anmelden:
    - `rm -f ~/.huggingface/token ~/.cache/huggingface/token 2>/dev/null || true`
    - Interaktiv ersetzen: `hf auth login` (empfohlen)
    - Nicht‑interaktiv:
        `hf auth login --token hf_your_token_here --add-to-git-credential`
    - Prüfen: `hf auth whoami` (oder `huggingface-cli whoami`)
-   Umgebungsvariablen setzen (Quelle der Wahrheit für
    Quickstart/Go‑Tools):
    - `echo 'HF_TOKEN=hf_XXXX' >> .env.local`
    - `echo 'HUGGINGFACE_TOKEN=${HF_TOKEN}' >> .env.local`
    - Check:
        `bash -lc 'source .env.local; curl -s -o /dev/null -w "%{http_code}\n" -H "Authorization: Bearer $HF_TOKEN" https://huggingface.co/api/whoami-v2'`
        (200 erwartet)

Hinweis: Die Meldung „Cannot authenticate through git-credential" ist
unkritisch, wenn Sie nicht zu HF pushen. Optional:
`git config --global credential.helper store`.

# ## Nur bestimmte Phasen ausführen

``` bash
# Nur Vorbereitung (inkl. Installation):
./scripts/quickstart.sh --prepare-only

# Nur Build:
./scripts/quickstart.sh --build-only

# Nur Tests:
./scripts/quickstart.sh --tests=quick
```

# ## Parallele Ausführung

``` bash
# Build und Preflight parallel ausführen:
./scripts/quickstart.sh --parallel-build

# Parallele Ausführung deaktivieren:
./scripts/quickstart.sh --no-parallel-build
```

# ## Debugging

``` bash
# Detaillierte Logs:
./scripts/quickstart.sh -v

# Log-Datei anzeigen:
tail -f logs/quickstart_*.log
```

# # Sicherheitshinweise

# # Warp‑Core GPU‑Probes (optional)

Wenn Sie Warp‑Core GPU‑Pfade (HW‑Decode) validieren möchten, steht eine
kleine CUDA‑Probe als opt‑in zur Verfügung. Standard‑Builds enthalten
kein CGO/FFmpeg.

-   Voraussetzungen: FFmpeg‑Dev‑Pakete (`libavformat`, `libavcodec`,
    `libavutil`) und eine CUDA‑fähige Umgebung.
-   Build der Probe:
    - `CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe`
-   Ausführung (z. B. erste 64 Frames prüfen):
    - `./memvid_hwprobe -n 64 path/to/shard.mp4`
-   Erwartete Ausgabe: `CUDA HW decode: frames=64 size=WxH`

Weitere Hinweise: siehe `docs/technical/guides/Memvid_HW_Decode_PoC.md`.

# ## sudo Rechte

Die automatische Installation verwendet `sudo` für die
Paketinstallation. Stellen Sie sicher, dass:

1.  Der Benutzer sudo-Rechte hat
2.  Das sudo-Passwort korrekt eingegeben wird
3.  Die Paketquellen vertrauenswürdig sind

# ## Hugging Face Token

-   Verwenden Sie einen read-only Token für Model-Downloads
-   Speichern Sie den Token nicht in der Git-Historie
-   Verwenden Sie `.env.local` für lokale Konfiguration

# ## Firewall

Stellen Sie sicher, dass die erforderlichen Ports offen sind:

``` bash
# Für Redis (falls extern):
sudo ufw allow 6379

# Für WebUI (optional):
sudo ufw allow 8080

# Für API Server:
sudo ufw allow 8100
```

# # Performance-Optimierung

# ## Build-Cache

Quickstart erstellt die llama-Bibliothek beim ersten Lauf automatisch
und legt die Stempeldatei `logs/.qs_build_stamp` an. Spätere Durchläufe
überspringen den kostspieligen Neuaufbau, solange diese Datei aktuell
bleibt.

``` bash
# Kompletten Neuaufbau erzwingen (z. B. nach manuellen Änderungen):
./scripts/quickstart.sh --build-only --prebuild-all

# Alternativ via Environment:
QUICKSTART_PREBUILD_ALL=1 ./scripts/quickstart.sh --build-only
```

# ## Cross-Compilation (linux/amd64 & linux/arm64)

-   Standardmäßig baut Quickstart die Docker-Images für die
    Host-Architektur. Setzen Sie
    `QUICKSTART_STACK_PLATFORMS="linux/amd64,linux/arm64"` oder reichen
    Sie `--platform   linux/amd64,linux/arm64` an
    `fluxibri install stack` durch, um Multi-Arch-Manifeste zu erzeugen.
-   Der llama-Build erzwingt eine Basisinstruktion `armv8-a` und setzt
    intern `GGML_CPU_ARM_ARCH=armv8-a`, damit Debian/Ubuntu-Toolchains
    keine `-mno-dotprod`/`-mno-i8mm`-Fehler mehr produzieren.
    Überschreiben Sie die Basis bei Bedarf mit `LLAMA_ARM_BASELINE`,
    z. B. `LLAMA_ARM_BASELINE=armv8.2-a+dotprod`, um Dotproduct- oder
    i8mm-Pfade zu aktivieren.
-   LTO ist auf ARM standardmäßig deaktiviert (`GGML_LTO=OFF`), um einen
    bekannten `llama_batch_free`-Crash in llama.cpp zu vermeiden. Wenn
    Sie eine gepatchte Version einsetzen, können Sie LTO per
    `LLAMA_LTO=1` bzw. `LLAMA_LTO_PLUGIN_FLAGS` wieder aktivieren.

# ## TLS Out-of-the-box

-   Fehlen `GRPC_CERT_FILE`/`GRPC_KEY_FILE` (bzw. die zugehörigen
    Dateien), erzeugt die Prepare-Phase automatisch ein selbstsigniertes
    Bundle unter `certs/` mittels `scripts/setup_tls.sh` und trägt die
    benötigten Variablen (`GRPC_CERT_FILE`, `GRPC_KEY_FILE`,
    `GRPC_CA_FILE`, `TLS_CERT`, `TLS_KEY`) in `.env.local` ein.
-   Wer TLS bewusst deaktivieren möchte, setzt `WORKER_INSECURE=1` in
    `.env.local`; in diesem Fall wird kein Bundle generiert.

# ## Parallele Builds

``` bash
# Mehr CPU-Kerne für Builds nutzen:
export MAKEFLAGS="-j$(nproc)"
./scripts/quickstart.sh
```

# ## Model-Cache

``` bash
# Model-Cache auf schnellerem Speicher:
export MODEL_CACHE="/mnt/fast-ssd/fluxibri-models"
./scripts/quickstart.sh
```

# # Nach der Installation

# ## Services starten

``` bash
# Alle Services starten (TUI):
./fluxibri up

# Headless (kein TUI, z.B. CI-Skripte):
./fluxibri up --non-interactive

# Quickstart-Autostart ohne Menü:
./fluxibri up --quick

# Oder mit Docker Compose:
docker compose -f deploy/compose/docker-compose.yml up -d
```

# ## Erste Tests

``` bash
# System-Check:
./fluxibri check --strict

# Einfachen Prompt testen:
./fluxibri prompt "Hello, Fluxibri!" --translate=false

# WebUI starten:
./fluxibri api server
```

# ## Manuelle Smoke Tests (Terminals & Ablauf)

0.  **Optional -- Artefakte frisch bauen**

    ``` bash
    ./scripts/quickstart.sh --build-only --prebuild-all
# Falls die Buildx-Phase im Quickstart scheitert:
    ./scripts/quickstart/build.sh --force --install-prereqs
    ```

1.  **Terminal A -- Stack starten**

    ``` bash
    source .env
    source .env.local
    ./fluxibri up --non-interactive   # TUI vermeiden; läuft bis Strg+C
    ```

    - Alternativ: `./fluxibri up` (mit TUI) oder
        `./fluxibri up --quick` für den Autostart.
    - Zum Beenden: Strg+C oder in einem zweiten Terminal
        `./fluxibri down`.

2.  **Terminal B -- Tests ausführen**

    ``` bash
    source .env
    source .env.local
# Prompt via gRPC (setzt laufenden Dev Up voraus)
    ./fluxibri prompt "Hello, Fluxibri!" --translate=false

# TLS/Orchestrator prüfen
    ./fluxibri tls doctor --check

# Direkter Health-Check des Retrievers
    grpcurl -cacert certs/ca.crt localhost:9001 grpc.health.v1.Health/Check

# Redis-Queue-Füllstand inspizieren
    redis-cli -a "$(grep REDIS_PASSWORD .env | cut -d= -f2)" XINFO STREAM jobs.small
    ```

3.  **Logs & Monitoring (optional)**

    ``` bash
# Laufende Logs tailen (Terminal B)
    tail -f logs/serv_orchestrator_*.log

# Prometheus-Metriken ansehen
    curl http://localhost:8000/metrics | head
    ```

4.  **Aufräumen**

    ``` bash
# Falls Dev Up im Hintergrund läuft
    ./fluxibri down
    rm -f logs/devup_state.json   # nur nötig, wenn Dev Up nicht sauber beendet
    ```

**Best Practice:** Zwei Terminals oder eine Multiplexer-Session
(tmux/screen) verwenden. So bleibt Terminal A für den Stack reserviert,
während Terminal B Prompts, Tests und Logs ausführt. Für Skripte oder CI
ist `./fluxibri up --non-interactive` geeignet; bei Bedarf mit `&` oder
`nohup` in den Hintergrund schicken.

# ## Monitoring

``` bash
# Logs verfolgen:
./fluxibri logs

# Metriken anzeigen:
curl http://localhost:8000/metrics

# Health-Check:
curl http://localhost:8100/health
```

# ## Job-Status in Echtzeit beobachten

Während der Entwicklung können Sie den Fortschritt einzelner Jobs live
verfolgen. Der Worker/Orchestrator veröffentlicht Statusereignisse auf
`status:<job_id>`.

``` bash
# Kompakte Anzeige per CLI-Helfer
./fluxibri status <job_id>

# Alternativ rohes JSON via redis-cli
redis-cli -p "$REDIS_PORT" -a "$REDIS_PASSWORD" PSUBSCRIBE status:<job_id>
```

Typische Reihenfolge: `QUEUED` → `CLAIMED` → `GENERATING` → `PROGRESS`
... → `COMPLETED` (oder `FAILED`). Token‑Deltas werden zusätzlich auf
`stream:<job_id>` veröffentlicht. Der CLI-Befehl `fluxibri ask`
abonniert diesen Stream inzwischen automatisch, sodass Tokens live auf
STDOUT erscheinen; verwenden Sie `--no-progress`, wenn Sie nur das
Endergebnis ohne Streaming wünschen.

# # Setup Options

Fluxibri can run directly from prebuilt container images or you can
build every component yourself. Pick the path that matches your needs.

# ## Using Prebuilt Images

If your registry already contains the images, you only have to start the
services:

``` bash
# Set registry host and tag if they differ from the defaults
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
export REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
export TAG=dev

docker compose -f deploy/compose/docker-compose.yml up -d
```

This method skips any local builds and downloads the images from the
registry. Ensure the environment variables point to the correct
registry.

# ## Building from Source

When no images exist yet or you want custom modifications, build
everything locally. This step only creates the container images. Start
the services afterwards.

# ### Container Registry Options

**Option 1: Use Local Registry Container**

``` bash
# Start local registry
REGISTRY_HOST=127.0.0.1
REGISTRY_PORT=5000 docker compose -f docker-compose.registry.yml up -d

# If port 5000 is already used, stop the previous registry or use a different port
# docker stop flux-registry
# or set REGISTRY_PORT to an unused port

# Configure ko to use the registry
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
export KOCACHE=$HOME/.cache/ko

# Build images
ko build ./cmd/worker_small
ko build ./cmd/retriever
ko build ./cmd/orchestrator
ko build ./cmd/worker_big
ko build ./cmd/context_builder
ko build ./cmd/energy_manager
```

**Option 2: Build Without Registry (Local Testing)**

For short-lived tests you can skip the registry service entirely. `ko`
accepts `ko.local` as a pseudo repository and keeps images inside your
Docker daemon:

``` bash
export KO_DOCKER_REPO=ko.local
ko build --bare \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
docker compose -f deploy/compose/docker-compose.yml up -d
```

The `--bare` flag requires a recent `ko` release; see [Go and ko
Setup](Go_Ko_Setup.md) if your binary is outdated.

# ### Start Services

After building images, start the services:

``` bash
# First time or after rebuilds
./fluxibri devstack

# Subsequent runs (without rebuilding)
./fluxibri up
```

The `fluxibri devstack` command replaces the former
`scripts/dev_stack.sh` helper and keeps the environment consistent.

**Note**: Both flows rely on Redis. Docker Compose already runs the
`redis/redis-stack-server` container. Installing `redis-stack-server`
via `apt` is optional when you want a stand-alone host service.

# # Development Workflow

This section covers the complete development workflow from initial setup
to running services.

# ## Environment Setup

1.  **Copy environment template**:

    ``` bash
    cp .env.example .env
# Edit MODEL_CACHE and HF_TOKEN in .env
    ```

2.  **Setup llama.cpp**:

    ``` bash
    scripts/setup_llama_cpp.sh --arch amd64,arm64
    ```

3.  **Download models**:

    ``` bash
    ./fluxibri model env --download
    ```

See [Environment Variables
Reference](../reference/Environment_Variables.md) for the full variable
table.

# ## Build Steps Explained

1.  **Fetch dependencies** -- `scripts/install_go_local.sh` installs Go
    and builds `llama.cpp`. Run `go mod tidy` and
    `scripts/setup_llama_cpp.sh --arch amd64,arm64` to prepare the
    environment. When the `third_party/llama.cpp` directory is missing,
    `setup_llama_cpp.sh` now fetches the submodule automatically so a
    fresh clone compiles without extra steps.

2.  **Sync submodules** -- run
    `git submodule update --init --recursive third_party/llama.cpp`
    before any Docker build. CI jobs and custom scripts should call it
    explicitly; `scripts/quickstart.sh` also updates to the latest
    upstream commit unless `FETCH_LATEST_LLAMA=0`.

3.  **Build the CLI** -- `scripts/quickstart.sh` compiles the binary,
    checks `llama.cpp` with `go run ./cmd/check_llama_env` and then
    calls `fluxibri devstack --build`. If the environment check fails it
    prints a hint to run `scripts/setup_llama_cpp.sh --force`. Use
    `go build -tags llama -o fluxibri ./cmd/fluxibri` only for custom
    builds or cross-compilation. Afterwards run
    `./fluxibri install --yes -v` to install dependencies and start the
    Redis Stack container with `scripts/start_redis_stack.sh` when
    needed.

4.  **Install hooks and download models** -- enable pre-commit, copy
    `.env` and fetch the sample model via
    `./fluxibri model env --download`. `fluxibri devstack` first uses
    files under `${MODEL_CACHE}`. When `MODEL_CACHE_SERVER` is defined
    it mounts the share with `scripts/mount_model_cache.sh` and only
    offers to download weights when the paths remain empty.

5.  **Build and start the stack** -- run
    `bash scripts/setup_fluxibri.sh` to build the images and launch the
    services. Pass `--build-only` or `--runtime-only` to skip parts.
    After boot the CLI performs a one-time `self-check` and logs whether
    Redis, Retriever and Orchestrator are reachable. When multiple
    architectures were built `check_prereqs` validates each set of
    libraries. Subsequent runs can reuse the images with
    `./fluxibri up`.

6.  **Run tests** -- `CGO_ENABLED=1 go test -tags llama ./...` ensures
    the bindings work. Install `ffmpeg` via your package manager or bake
    it into the base Docker image so video-related tests pass. See
    [Environment Variables
    Reference](../reference/Environment_Variables.md) for details.

# ## Worker Backend Selection

You can override the worker backend explicitly during local runs:

``` bash
./fluxibri up --backend bitnet   # CPU-first draft (requires -tags=bitnet when building)
./fluxibri up --backend llama    # GPU-first (default)
```

# ## Troubleshooting Build Issues

**Undefined Symbols**:

When `go run ./cmd/check_llama_env` prints `undefined symbol` messages,
the `llama.cpp` libraries are out of sync with your current toolchain.
Rebuild them with:

``` bash
scripts/setup_llama_cpp.sh --arch amd64,arm64 --force
source local_env/llama_env.sh
```

Run `source local_env/llama_env.sh` afterward so the updated paths
apply. `PKG_CONFIG_PATH` then points to the build directory for the
first architecture.

**CGO/Linker Errors**:

Failures often indicate that `llama.cpp` was not built or `CGO_LDFLAGS`
are missing. Re-run `scripts/setup_llama_cpp.sh --arch amd64,arm64` and
`source local_env/llama_env.sh` if you encounter linker errors. The
sourced file sets `PKG_CONFIG_PATH` for the first architecture in the
list.

**Missing ko CLI**:

The [`ko` CLI](https://ko.build/install) must be present to build
container images. Install it with:

``` bash
go install github.com/google/ko@latest
# Ensure $(go env GOPATH)/bin is in your PATH
```

When missing, the command fails with `✗ 'ko' missing`. See [Go and ko
Setup](Go_Ko_Setup.md) for a detailed guide.

# ## Development Best Practices

-   **Two terminals**: Use one terminal for the stack (`./fluxibri up`)
    and another for commands, tests, and logs
-   **Multiplexer sessions**: Consider using `tmux` or `screen` for
    better management
-   **Non-interactive mode**: For scripts or CI, use
    `./fluxibri up --non-interactive`
-   **Background processes**: Use `&` or `nohup` when needed, but prefer
    foreground for development

# ## Takeaway

Install Go once, build the CLI, fetch the models and then run
`make devstack` to start developing. Rebuilding the C libraries resolves
most symbol errors.

# # Support

Bei Problemen mit der automatischen Installation:

1.  **Logs prüfen**: `tail -f logs/quickstart_*.log`
2.  **Manuelle Installation**: Siehe [System
    Requirements](../../System_Requirements.md)
3.  **Issue melden**: [GitHub
    Issues](https://github.com/mfahsold/fluxibri_core/issues)

# # Architektur

Das erweiterte Quickstart-System besteht aus:

-   **prepare.sh** - Erkennt und installiert fehlende Abhängigkeiten
-   **build.sh** - Kompiliert llama.cpp und Go-Binärdateien
-   \*\*test\_\*.sh\*\* - Führt Tests durch
-   **launch.sh** - Startet die TUI

Jede Phase kann unabhängig ausgeführt und cached werden für schnellere
Wiederholungen. \### Problem: Pfade beginnen mit `/fluxibri-models/...`
Ursache: In `.env` steht `MODEL_CACHE="$HOME/fluxibri-models"`, aber ein
Loader expandiert `$HOME` nicht korrekt. Dadurch entstehen Pfade wie
`/fluxibri-models/...`.

Lösung (eine der folgenden): - `.env.local` mit absoluten Pfaden
überschreiben: -
`echo "MODEL_CACHE=$HOME/fluxibri-models" >> .env.local` - Quickstart
schreibt seit September 2025 beim Prepare‑Schritt automatisch absolute
Pfade in `.env.local`, wenn es solche `/fluxibri-models/...`‑Werte
erkennt. - Alternativ `.env` korrigieren (nicht empfohlen, da
versioniert): - `MODEL_CACHE=/home/<user>/fluxibri-models`

Hinweis: `.env.local` überschreibt `.env` und ist der bevorzugte Ort für
lokale Anpassungen.
