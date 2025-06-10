[![CI](https://github.com/mfahsold/llm_local/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/mfahsold/llm_local/actions/workflows/ci.yml)
[![Coverage](https://codecov.io/gh/mfahsold/llm_local/branch/main/graph/badge.svg)](https://codecov.io/gh/mfahsold/llm_local)

1 🧠 Guiding Idea & Core Principles
> **Note**: English is now the main project language. Many sections below remain in German until translated. Contributions for translation are welcome.
Cloudless by default / Sustainable by design – everything runs locally, energy management first and privacy by architecture.

Additional concepts and business notes can be found in [docs/](docs/README.md). A short overview of the container setup and the dev server lives under [docs/concepts/DeploymentSetup.md](docs/concepts/DeploymentSetup.md).
The full project documentation resides under [docs/README.md](docs/README.md) as the **single point of truth**. Test details are in [docs/tests/README.md](docs/tests/README.md); local results are stored in [docs/tests/LocalEnvResults.md](docs/tests/LocalEnvResults.md).

A quick introduction to the CLI tools is available in [docs/guides/CLI_Quickstart.md](docs/guides/CLI_Quickstart.md).
A short list of manual smoke tests is collected in [docs/guides/SmokeTests.md](docs/guides/SmokeTests.md).
Tips on how to keep the documentation LLM-friendly are in [docs/guides/LLM_Friendly_Docs.md](docs/guides/LLM_Friendly_Docs.md).
The logging structure is explained in [docs/guides/Logging.md](docs/guides/Logging.md).
Remote backup instructions using `rclone` live in [docs/guides/GoogleDrive_Backup.md](docs/guides/GoogleDrive_Backup.md).

### Build the documentation

The entire `docs/` folder can be rendered into a static website via MkDocs. A
local build is created with

```bash
poetry run mkdocs build
```

To publish the pages on GitHub Pages, simply run

```bash
poetry run mkdocs gh-deploy --clean --force
```

This updates the `gh-pages` branch. Afterwards GitHub Pages can point to this
branch in the repository settings to publish the documentation.


## Quickstart

To try Fluxibri locally, first install the dependencies and then start the
entire stack with a single command:

```bash
poetry install
poetry run fluxibri dev-up
```

`dev-up` optionally runs the tests before startup and prints `[dev-up] Redis ready`
once all services are running. See the
[CLI Quickstart](docs/guides/CLI_Quickstart.md) for details.

Adaptive mixture-of-experts: Phi-3 Mini acts as the fast gatekeeper while
Mistral 7B handles heavy prompts.
2 🧱 Architecture highlights (target V1)
![Orchestration Diagram](docs/assets/orchestration_diagram.svg)
Layer | Purpose | Core tech | Benefit
--- | --- | --- | ---
gRPC Gateway | IDE streaming (Cline) | grpcio | < 5 ms LAN latency
Redis Streams | Jobs, status, heartbeats | Redis 7 | loose coupling, retry
Context Builder | LlamaIndex / LangChain RAG | Docling → vectors local knowledge base
Energy Manager | Solar/battery-aware scheduling | MQTT / HTTP | eco & performance mode
WebSearch Agent | Bright Data MCP | HTTPS proxy | optional online context source

3 ⚙️ Implementation status (v0.2 "Skeleton green")
Running: Redis job pipelines (``jobs.small``, ``jobs.big``, ``result``) plus the
Phi-3 worker and gRPC server including health and token‑stream tests.
Energy hooks with automatic model routing are now active. The CI
workflow checks ruff linting and test coverage.
A pre-built ``worker_big`` image is not yet published.
New: ``Ping`` and ``WakeWorker`` RPCs are defined in the proto and wake the
large worker via the energy hook.
New: logging is centrally initialized via ``init_logging_and_metrics()`` from
``logging.yml``.

New: creative workshop stub ``Fluxibri workshop [--stream]`` demonstrates
streaming with four personas. New: Alpha Evolve can optionally store workshop
feedback to improve future name suggestions. A small cross-encoder now
rates each candidate for clarity. New: the evolution stub ``AlphaEvolveNamePlanner``
experimentally creates new names from existing ideas.
Further details of the interplay are described in
``docs/concepts/AlphaEvolveWorkshop.md``. ``docs/concepts/AlphaEvolveNamingPlan.md``
covers new ideas and the evolution logic.

The workshop shows how multiple small workers exchange ideas via gRPC streaming.
Each worker embodies a persona and reacts to proposals using simple rules. This
side project illustrates how collaborative agents can be tested on a small
scale.

4 🚀 Roadmap Essentials (v0.2 → v0.4)
Sprint Focus Key Deliverables
1 Core stabilization Token stream, Health service, central settings
2 CI & health GH-Actions, big-worker tests
3 Energy stub Wake-on-LAN, Energy API
4 Container beta Dockerfiles, Compose
5 Docs & ADR design documentation, queue pattern

5 🔧 Backlog (Stand > v0.2.2)

### Orchestrator (ORC)

| ID     | Short description                             | Prio | Status |
| ------ | -------------------------------------------- | ---- | ------ |
| ORC-02 | gRPC-Health-Service                          | P0   | ✔      |
| ORC-03 | Neue RPCs (GenerateStream, Ping, WakeWorker) | P0   | ✔      |
| ORC-04 | Dynamische Node-Verwaltung über NodeRegistry (Auto-Register, Heartbeat) | P2 | |

### Worker (WRK)

| ID     | Short description                        | Prio | Status |
| ------ | --------------------------------------- | ---- | ------ |
| WRK-03 | Echtzeit-Token-Stream in Phi-3          | P0   | ✔      |
| WRK-04 | Big-Worker (Mistral-Stub) anschließen   | P0   | ✔      |
| WRK-07 | Multi-CPU-Threading auf Pi 5 aktivieren | P1   |        |
| WRK-10 | Autostart via systemd --user            | P2   |        |

### Retrieval (CTX)

| ID     | Short description                                                        | Prio |
| ------ | ----------------------------------------------------------------------- | ---- |
| CTX-07 | Embedding-Cache in RedisSearch                                          | P1   |
| CTX-09 | Tabellen-Aware Chunking-Heuristik                                       | P1   |
| CTX-11 | Benchmark-Suite: Recall@k & Latenz                                      | P2   |
| CTX-14 | LangChain-Agent für Shell-Tools                                         | P3   |
| CTX-16 | Cross-Encoder-Reranking für Top-K Ergebnisse                            | P1   |
| CTX-17 | Selbstreflexive Retrieval-Schleife evaluieren _(Alpha Evolve Prototyp)_ | P2   |
| CTX-18 | gRPC-Backchannel: Worker kann Kontext dynamisch nachladen; Redis dient als Zwischenspeicher. Neuere RAG-Forschung (2024) zeigt klaren Qualitätsgewinn durch solche Retrieval-Loops. | P2   |
| CTX-19 | MP4-Vektor-Speicher (Memvid) evaluieren | P2   |
| CTX-20 | Memvid-Reindex bei voller Batterie       | P2   |
| CTX-21 | Inkrementelles Update des Memvid-Index   | P3   |
| CTX-22 | HybridRetriever parallelisieren          | P3   |
| CTX-23 | Besserer Hinweis bei fehlendem Memvid    | P2   |

Mehr Details zu experimentellen Ideen wie dem [gRPC-Backchannel](docs/concepts/FutureFeatures.md#grpc-backchannel), der [LangGraph-Orchestrierung](docs/concepts/FutureFeatures.md#langgraph-fuer-multi-agenten-orchestrierung) und einem [antizipierenden Energie-Manager](docs/concepts/FutureFeatures.md#antizipierender-energie-manager) finden sich in den Future Features.

### Energy Manager (ENG)

| ID     | Short description            | Prio |
| ------ | ---------------------------- | ---- |
| ENG-02 | Integrate PV forecast API    | P1   |
| ENG-04 | Battery degradation learning | P2   |
| ENG-06 | Export Grafana dashboard     | P2   |

### CLI & Tools

| ID     | Short description                                     | Prio |
| ------ | ------------------------------------------------------ | ---- |
| CLI-09 | `Fluxibri run` with live stream                        | P2   |
| CLI-11 | Naming workshop stub (`Fluxibri workshop [--stream]`) | P3   |
| CLI-14 | Alpha workshop (`alpha-workshop`)                      | P3   |

| CLI-15 | Alpha name planner (`alpha-name-planner`) | P3 |

### Container & Monitoring

| ID     | Short description                | Prio | Status |
| ------ | ------------------------------- | ---- | ------ |
| CNT-10 | Dockerfile + Compose für Worker | P3   | ✔      |
| MON-11 | Prometheus-Exporter             | P3   | ✔      |

### CI & Testing

| ID     | Short description                            | Prio | Status |
| ------ | ------------------------------------------- | ---- | ------ |
| CI-07  | GitHub CI Badge & 85 % Coverage Badge       | P1   | ✔      |
| TST-06 | bg_process Fixture CI-Runtime < 60 s        | P1   | ✔      |
| QA-08  | Chaos-Monkey-Cron (kill -9 Worker)          | P1   |        |
| QA-10  | RediSearch-Failover-Tests                   | P2   |        |
| QA-13  | Energy-Regression-Alert via Prometheus Rule | P2   |        |
| QA-15  | Windows-Runner-Smoke (optional)             | P3   |        |

### Business & Licensing

| ID     | Short description                                          | Prio |
| ------ | ----------------------------------------------------------- | ---- |
| BIZ-01 | Evaluate token-based compute marketplace prototype          | P2   |
| BIZ-02 | Define dual-license or pro-module scheme                    | P2   |

6 📦 Modular Code Tree (Essentials)

fluxibri/
├ orchestrator/ # gRPC-API, CLI, Settings
├ llm_service/ # Worker-Module
├ context_builder/ # LlamaIndex / LangChain-RAG
├ infra/ # Compose & Deployment
deploy/compose/ # Beispiel-Compose

7 ✅ Best-Practice Foundation
Versions-Pinning mit monatlichem Upgrade-Slot; Poetry-Lock geprüft per CI.

Docker Multi-Arch Buildx + QEMU (arm64 / amd64).

Systemd-Restart + Prometheus hooks für alle Dienste.
Detaillierte Hinweise zur Testsuite befinden sich unter [docs/tests/README.md](docs/tests/README.md).
Dort sind auch alle PyTest-Marker dokumentiert, etwa `cli` für Kommandozeilenläufe und `worker` für die Worker-Services.

9 ⚠️ Haupt-Risiken / offene Fragen
Big-Worker RAM & Ladezeit auf T14s – 4-bit-Quant ≈ 3,5 GB, gilt es zu validieren.

Energy-API: noch kein reales Sensor-Backend; WOL-Pkt auf T14s erst Dummy.

RAG-Stack-Wechsel: FAISS → LlamaIndex/Docling in Progress; Migration-Tasks offen.

10 🎯 Quick-Wins für nächste Verdichtungsrunde
Health-Service & Token-Stream (P0) abschließen → CI stabil, sichtbarer Fortschritt.

Settings-Refactor (P1) schafft Grundlage für Container-Rollout.

Docling + LlamaIndex MVP integrieren → echten Kontext statt Uppercase-Echo liefern.

1 ■ Why Fluxibri?
"Cloudless by default – Sustainable by design – Always available, never intrusive."

Fluxibri is a completely local, modularly orchestrated LLM stack that combines high text quality with privacy and energy efficiency.
It targets developer teams, indie hackers, research institutions and organisations that require AI features without relying on third‑party clouds – be it for compliance, cost or sustainability reasons.

2 ■ Mission & Scope
Description
Mission Democratise capable language models through a low-maintenance, power‑saving edge framework that runs on commodity hardware.
Non‑Goals No on-device model training • No full replacement for hyperscaler infrastructure • No all-in-one "Auto-ML" toolkit
Metrics < 5 W idle on Raspberry Pi 5 • Response latency < 1 s (streaming) • 90 %+ test-suite coverage • 99 % self-healing recovery

3 ■ Core Principles
Cloudless first – every feature works offline; online services (web search) are optional.

Energy adaptivity – model routing, index rebuilds and worker wake-ups depend on solar/battery status.

Modular agent architecture – orchestrator ⇢ worker ⇢ tools ⇢ queues; each part can start, crash and redeploy independently.

Transparent open-source base – code, builds, tests and design decisions are publicly documented.

Minimal overhead – gRPC streaming instead of REST‑JSON, Redis streams instead of heavy brokers; no container orchestrators beyond Docker Compose.

Developer experience in focus – local one‑liner setup via `poetry run Fluxibri dev-up`; unified CLI ergonomics.

4 ■ Main components (high level)
Code Role Short description
ORC Orchestrator gRPC gateway, job router, energy‑aware scheduler
WRK‑S Small worker Phi‑3 Mini (4‑bit) ⇢ fast, efficient answers
WRK‑L Large worker Mistral 7B (4‑bit) ⇢ higher quality answers, power mode
CTX Context builder Docling ➝ LlamaIndex ➝ LangChain retrieval
WEB WebSearch agent Bright Data proxy for external fact retrieval
ENG Energy manager MQTT/HTTP sensors, wake‑on‑LAN, eco/perf switch
RED Redis Core streams (job/result/heartbeat), persistence, retry mechanism

5 ■ Stakeholder roles & expectations
Role Area of responsibility
Maintainer System architecture, releases, security patches
Contributor Feature PRs, documentation, test cases
Operator Hardware provisioning, Docker deploy, monitoring
End user Dev Consumes gRPC/CLI API, writes plugins/agents
Researcher Benchmarks, energy measurements, model evaluation

6 ■ License & compliance
The code is released under the [Apache License 2.0](LICENSE).
Model cards are maintained per LLM worker.

Third‑party dependencies are tracked in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

GDPR principle: no user prompts leave the device unless the user explicitly enables a web agent (opt-in ≠ opt-out).

7 ■ Terminology baseline
Term Meaning in the Fluxibri context
Job Atomic prompt request including metadata
Queue Redis stream which workers subscribe to
Energy mode eco, balanced, performance – determines model choice
Context Text snippets + metadata from LlamaIndex (RAG)
Magic packet Wake-on-LAN UDP payload to start a sleeping worker

8 ■ Quick start for new developers

# 1. Clone the repo & install Poetry

> Requirement: Python 3.11 or 3.12

git clone https://github.com/<org>/Fluxibri.git && cd Fluxibri
poetry lock
poetry install --without big-model  # small worker only
# or ``poetry install --with big-model`` for full features

# colorlog provides coloured log output and is installed automatically

poetry run build-proto  # generate gRPC bindings
brew install osv-scanner  # CLI for CVE checks
poetry run osv-scan  # creates osv-report.json

# Run the command from the repo root directory; otherwise `protoc` cannot find the files

# Important: After changes to proto/fluxibri/orchestrator/grpc_api.proto

# run `poetry run build-proto` again to keep the Python modules in sync

# 2. Docker & Buildx installieren

Damit der Container-Stack funktioniert, muss ein laufender
Docker-Daemon vorhanden sein (Docker Desktop oder Engine ≥ 24).
Nach der Installation sollte `docker version` ohne Fehler laufen.
Buildx aktiviert Multi-Arch-Builds:

```bash
docker buildx create --use --name llmbuilder || true
docker buildx version   # Buildx ≥0.11 erforderlich
```

Auch entfernte Builder lassen sich per TCP anbinden. Eine Kurzfassung steht im
[docs/README.md#verteiltes-build](docs/README.md#verteiltes-build). Das Skript
`scripts/setup_buildx_builder.sh` liest die IPs aus `infra/nodes.yaml` und bindet
alle Knoten automatisch an (Buildx ≥0.11 empfohlen).
Falls die Rechner noch keine feste IP haben, hilft
`scripts/network_setup.py` beim Setzen der Adresse. Das Skript erweitert den
Python-Pfad automatisch. Wenn die Abhängigkeiten nur im Poetry-Umfeld
installiert sind, rufe es mit dem Poetry-Python auf,
z.B. `sudo $(poetry run which python) scripts/network_setup.py`.

Nutze `--dry-run` zum Testen. Das Skript kann zudem Gateway und
Netzpräfix über `--gateway` und `--prefix` konfigurieren.
Optional lassen sich IP und Hostname direkt angeben
(`--ip`, `--hostname`). Mit `--detect` erkennt es den passenden Eintrag
per MAC-Adresse. Vor jeder Änderung prüft es, ob die angegebene
Schnittstelle existiert oder sucht automatisch eine passende, falls keine
oder eine falsche angegeben wurde. Findet `nmcli` kein zugehöriges
Profil, fällt das Skript auf simple `ip`-Befehle zurück.


Sollte dabei die Fehlermeldung "permission denied while trying to connect to the Docker daemon" erscheinen,
fehlt deinem Benutzer oft die Mitgliedschaft in der `docker`‑Gruppe:

```bash
sudo usermod -aG docker $USER
newgrp docker
```



Alle Dockerfiles sind in `docker-bake.hcl` miteinander verknüpft. Ein einziger
`docker buildx bake` erstellt die Images für Orchestrator und beide Worker –
einschließlich des gemeinsamen Basisimages. Füge `--load` (oder `--push`)
hinzu, damit das Basisimage direkt in Docker importiert wird:

```bash
TAG=dev docker buildx bake --set '*.platform=linux/amd64' --load
TAG=dev docker compose --profile dev -f fluxibri/infra/compose.yml up -d
```

All containers are grouped under the `default` profile. To start only a single
service, supply its profile name, for example `--profile orchestrator`.

`buildx` kann Multi-Arch-Manifestlisten nicht direkt mit `--load` exportieren.
Bei mehreren Plattformen führt das zu `docker exporter does not currently support exporting manifest lists`.
Baue in diesem Fall entweder nur für die Zielarchitektur und lade das Ergebnis,
oder pushe Multi-Arch-Images in eine Registry:

```bash
TAG=dev docker buildx bake --set '*.platform=linux/amd64' --load
TAG=dev docker buildx bake \
  --set '*.platform=linux/amd64,linux/arm64' \
  --push
```
`docker buildx bake` liest `REGISTRY` direkt aus der Umgebung, wenn die Tags wie
oben gesetzt sind. `REGISTRY` sollte den Host und optionalen Port enthalten
(z.B. `ghcr.io` oder `localhost:5000`).

Beim Build auf `arm64` werden zusätzlich `python3-dev` und `python3-numpy`
benötigt, damit der Quellcode-Build von Faiss funktioniert. Sollen die
Performance-Tests von Faiss mitgebaut werden, ist außerdem
`libgflags-dev` erforderlich. Ohne Testlauf – z.B. mit

Bei `llama-cpp-python` < 0.4 scheitert der Build auf ARM oft, weil das
CMake-Skript den Flag `-mcpu=native` erzwingt. Setze vor `poetry install`
die Variablen

```bash
export CMAKE_ARGS="-DLLAMA_NATIVE=OFF -DLLAMA_ARM_NEON=ON -DLLAMA_ARM_DOTPROD=OFF -DLLAMA_I8MM=OFF"
export FORCE_CMAKE=1
export GGML_CCACHE=OFF
export LLAMA_CMAKE_ARGS="$CMAKE_ARGS"
export CFLAGS="-march=armv8-a"
export CXXFLAGS="-march=armv8-a"
```

dann läuft der Quell-Build auch unter QEMU zuverlässig. `-DFAISS_ENABLE_TESTS=OFF`
beim CMake-Aufruf kann das Paket entfallen.


`bake` taggt dabei auch das Basisimage als `fluxibri-base:${TAG}` und reicht den
Wert per `BASE_IMAGE` an die Folgetargets weiter. Ohne Ausgabestrategie bleiben
die Images nur im BuildKit-Cache und die weiteren Schritte melden meist
"pull access denied".



`bake` taggt dabei auch das Basisimage als `fluxibri-base:${TAG}` und reicht den
Wert per `BASE_IMAGE` an die Folgetargets weiter. Ohne Ausgabestrategie bleiben
die Images nur im BuildKit-Cache und die weiteren Schritte melden meist
"pull access denied".


Ab Buildx ≥0.11 enthält die Bake-Datei bereits `target:base`, sodass das Basisimage
im selben Durchlauf bereitsteht. Ältere Versionen (Buildx < 0.11) kennen dieses
Feature nicht und brechen häufig mit "pull access denied" oder "tls: bad record MAC"
ab. Baue in dem Fall `fluxibri-base:${TAG}` manuell vor **und führe danach**
`docker buildx bake` aus oder aktualisiere Buildx:


```bash
docker buildx build -t fluxibri-base:${TAG} -f infra/docker/base/Dockerfile --load
```



```bash
docker compose -f fluxibri/infra/compose.yml build worker_big
```
Die Compose-Dateien nutzen standardmäßig `TARGETPLATFORM=linux/amd64`. Um
gezielt für eine andere Architektur zu bauen, kann `TARGETPLATFORM` beim
Compose-Build überschrieben werden. Bei `docker buildx build --platform` setzt
Buildx diesen Wert automatisch:

```bash
docker compose -f deploy/compose/docker-compose.yml build \
    --build-arg TARGETPLATFORM=linux/arm64
docker compose -f deploy/compose/docker-compose.yml build \
    --build-arg TARGETPLATFORM=linux/amd64
```

Tritt der Build beim Laden von Python-Paketen ins Stocken, fehlt dem Builder
oft die Netzwerkanbindung. Teste den Zugriff nach außen direkt im BuildKit:

```bash
docker buildx inspect --bootstrap
docker run --rm busybox ping files.pythonhosted.org
```
Lässt sich die Verbindung herstellen, kann ein striktes Firewall- oder
Proxy-Setup den Download verhindern. Führe `bake` wahlweise mit
Host-Netzwerk aus oder konfiguriere deine Proxy-Variablen:

```bash
docker buildx bake --set *.network=host
```
Beim Docker-Build installiert das Dockerfile automatisch `grpcio-tools`,
damit `scripts.gen_proto` die gRPC-Bindings erzeugen kann. Der Ordner
`proto` wird daher mitkopiert, bevor das Skript ausgeführt wird. Die
resultierenden Dateien `grpc_api_pb2.py` und `grpc_api_pb2_grpc.py` sind
im Repository eingecheckt, werden aber **nie** manuell bearbeitet. Sie
werden ausschließlich durch den Generator aktualisiert.

Bevor der Compose-Stack startet, müssen die Modellordner vorhanden sein.
Lade die Gewichte gemäß [models/README.md](models/README.md) herunter oder
mount eigene Pfade. Das Skript `scripts/download_models.py` kann Modelle von
Hugging Face ziehen (Repo-ID oder URL). Ohne Zielordner schreibt es nach
`models/<repo>`. Es liest einen optionalen `HF_TOKEN` (oder `HUGGINGFACE_TOKEN`)
aus der Umgebung und versucht anschließend ein Login. Ist kein Token gesetzt,
öffnet das Skript automatisch den interaktiven Prompt von
`huggingface_hub.login()`. Fehlen die Ordner, bricht `docker compose` ab.



# optional: authenticate with GitHub Container Registry

echo <PAT> | docker login ghcr.io -u <user> --password-stdin

# Der PAT benötigt mindestens `read:packages`, um vorgebaute Images zu ziehen.

Alternativ kannst du eine eigene Registry betreiben. Die Datei
`docker-compose.registry.yml` startet einen schlanken `registry:2` Dienst im LAN
und lauscht auf `${REGISTRY_PORT:-5000}`. Setze anschließend
`REGISTRY=localhost:${REGISTRY_PORT:-5000}`, um Images in diese Registry zu
pushen.
Eine Schritt-für-Schritt-Anleitung findest du unter
[docs/guides/LocalContainerRegistry.md](docs/guides/LocalContainerRegistry.md).

Die bereitgestellte Compose-Datei startet Redis und beide
Worker zusammen mit dem Orchestrator:

```bash
docker compose --profile dev -f fluxibri/infra/compose.yml up -d
```

Sollten sich Dockerfiles geändert haben, hänge `--build` an oder führe zuvor
`docker compose -f fluxibri/infra/compose.yml build` aus, damit die Container
neu erstellt werden.

Alte Container und ungenutzte Images entfernst du anschließend mit

```bash
poetry run fluxibri cleanup --force --prune-volumes
poetry run fluxibri cleanup --profile orchestrator
```

### Stack aktualisieren

Nach einem `git pull` oder bei veränderten Dockerfiles beendest du den
Stack am einfachsten mit dem obigen Kommando und baust die Images neu:

```bash
TAG=dev docker buildx bake --set '*.platform=linux/amd64' --load
TAG=dev docker compose --profile dev -f fluxibri/infra/compose.yml up -d
```
Bake taggt dabei auch das Basisimage als `fluxibri-base:${TAG}` und setzt `BASE_IMAGE` entsprechend.

Möchtest du ein eigenes Big-Worker-Image verwenden, passe den Service
`worker_big` in `fluxibri/infra/compose.yml` entsprechend an.

Eine kompakte Liste manueller Smoke-Tests findet sich unter
`docs/guides/SmokeTests.md`.

# 3. Start the dev server locally

All core components can be launched in one terminal with a single
command:

```bash
poetry run Fluxibri dev-up
```

`dev-up` uses the provided `redis.conf`, starts a temporary Redis instance
together with the orchestrator and both workers and waits until Redis is
reachable. If the default Prometheus exporter port (8000) is occupied the
command automatically selects a free port and exposes it via `PROM_PORT`.
Press `Ctrl-C` to stop all processes. Optionally the command runs the test
suite beforehand and stores the results in `logs/tests.log`.

# 4. Try your own prompts

You can run simple tests in a second terminal:

```bash
poetry run python -m fluxibri.prompt_composer.cli "Hello world"
```

*Note:* Run all Python commands via `poetry run` or inside a `poetry shell`
so that every dependency is available.

The command also accepts `--big` or `--langchain`.
`--big` is currently a placeholder for the future large worker, while
`--langchain` enables the experimental LangChain retriever.

The CLI script parses the supplied arguments and determines the prompt
(interactive when none is provided). It then calls
`generate_response` and prints the answer.

# 5. Workshop demos and tools

Besides individual prompts you can launch small demos via the CLI.

```bash
poetry run Fluxibri workshop --stream
```

This command starts four workers that discuss name proposals.
Run the Alpha Evolve variant with

```bash
poetry run alpha-workshop
```

Generate additional names with

```bash
poetry run alpha-name-planner
```

All output streams directly to STDOUT. Make sure to run the demos from the
repository root – they automatically load `Marketing_Namensideen.md` from
`docs/business`.

# The Prometheus exporter uses port 8000 by default.

# If the port is taken `Fluxibri dev-up` now automatically chooses a free one
# and sets `PROM_PORT` accordingly. You can still specify a fixed port if
# needed:

# PROM_PORT=9100 poetry run Fluxibri dev-up

# The worker loops now run continuously when `dev-up` is used. The command exits
# only on errors or when you stop it with `Ctrl-C`.

# `dev-up` waits for a Redis connection at startup.

# Since v0.2.4 the command automatically uses the local `redis.conf` and starts
# a transient instance.

# After five seconds without a successful `PING` response

# the command aborts with an error. `dev-up` uses `redis.conf` by default.
# Use the `REDIS_CONF` environment variable to point to a custom file. If the
# file is missing the command exits with a warning.

# Integration tests now start Redis automatically via a fixture if no server
# responds on `REDIS_HOST`/`REDIS_PORT`.

# A running server is still detected.

# Start only Redis for local tests if another service is already running on
# port 6379:

redis-server redis.conf

# Alternatively the file can be changed via the `REDIS_CONF` environment
# variable, e.g. for separate test instances.

# The config uses relative paths (`./redis_data`, `./logs/redis`), writes no
# snapshots ("save """, appendonly no) and sets `stop-writes-on-bgsave-error no`
# to avoid MISCONF errors.

# The test suite creates these folders automatically and expects this
# snapshot-free configuration. Since v0.2.5 `Fluxibri dev-up` also creates the
# `redis_data` and `logs/redis` directories automatically if they are missing.

# Since v0.2.3 Pytest uses the lean `tests/redis_no_persist.conf` so a
# transient Redis instance still starts even when another Redis is already
# running.

# Set `USE_FAKE_REDIS=true` to use the in-memory mock instead. Further test
# details can be found in [docs/tests/README.md](docs/tests/README.md).
# [fakeredis](https://github.com/cunla/fakeredis-py)

# 6. Running tests

First install the dependencies and generate the gRPC bindings:

```bash
poetry install
poetry run build-proto
```

Then the entire test suite can be run with

```bash
poetry run pytest -q
```

Use `poetry run pytest -m contract` for the contract tests. For reproducible
results the fixture `tests/redis_no_persist.conf` launches a transient Redis
instance. Likewise CLI and worker tests are run via `-m cli` and `-m worker`.

This section drills down from the bird's-eye view (layer model) to protocol and
deployment details. The goal is that new contributors immediately understand
where each piece of code lives, how the services communicate and why these
design decisions were made.

### Short ASCII sketch

```
      Client (VS Code)
            │ gRPC
            ▼
     ┌───────────────┐
     │ Orchestrator  │
     └───────┬───────┘
             │ Redis Streams
             ▼
    ┌───────────────┐
    │ Worker S/L    │
    └────────┬──────┘
             ▼
      Context Builder
```

Ausführliche Diagramme befinden sich unter [docs/archive/status_archive.md](docs/archive/status_archive.md).

2.1 Schichtenmodell („Edge LLM Stack“)
Ebene Rolle Hauptartefakte Schlüsseltechnologien
Client Interaktive Front-Ends, Skripte, CI-Jobs cline, VS Code-Extension, REST-Bridge gRPC-Stub, HTTP
Gateway / Orchestrator zentrale Eingangsschicht, Job-Router fluxibri/orchestrator/ grpcio, pydantic-settings
Message Bus asynchrone Kopplung aller Dienste Redis 7 Streams + Hashes redis-py, RESP3
Execution Layer LLM-Worker (Small / Large) + Tools llm_service/worker_small.py, llm_service/worker_big.py (optional: websearch_agent) transformers, bitsandbytes, asyncio
Support Layer Context-Builder, Energy-Manager, Monitoring context_builder/, energy/, infra/prometheus LlamaIndex, Docling, MQTT
Persistence Layer Vektor-Index, Caches, Artefakte storage/, Redis, Local FS parquet, JSONL, Pickle

2.2 Komponenten in Detailtiefe
Orchestrator (ORC)
Aspekt Detail
gRPC-Service Ask, Retrieve, Generate
Decision Engine - Prüft energy_mode (eco, balanced, perf)

- Schätzt Prompt-Komplexität (Heuristik: Token-Count, Keywords)
- Routed Job nach jobs.small oder jobs.big
  State Store Hash job:<uuid> → status, worker_id, ts_start, ts_end, err
  Health gRPC Health v1 + Redis Key orc:alive (TTL 10 s)
  Restart Policy systemd Restart=always, 30 s Backoff

LLM-Worker (WRK-S / WRK-L)
Small (Φ-3 Mini) Large (Mistral 7B-4bit)
HW-Ziel Raspberry Pi 5 (16 GB), MacBook Pro (Intel, 8 GB) ThinkPad T14s (8 GB RAM, Ryzen 5)
RAM-Footprint ≈ 2 GB ≈ 3.5 GB
Queue jobs.small jobs.big
Timeout 15 s 60 s
Fehlerpfad bei OOM → NACK → ORC downgradet auf Small
Hot-Reload --lazy-load (nur 1. Request initialisiert)

Context Builder (CTX)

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

Stream jobs.small --> WRK-S
Stream jobs.big --> WRK-L
Stream jobs.ctx --> CTX
Stream jobs.web --> WEB

Hash job:<id> status / worker / retries / …
String result:<id> JSON-Payload (text, tokens, meta)
String ctx:<id> JSON-Liste zusätzlicher Kontext-Snippets (von WRK-L abgelegt)
Ack-Semantik: Jeder Worker benötigt XREADGROUP + XACK. Nicht bestätigte Einträge wandern nach visibility_timeout in den Pending-Check des ORC.

2.4 gRPC-IDL-Ausschnitt (orc_api.proto)
proto

service LLMGateway {
rpc Ask (Prompt) returns (Answer);
rpc Retrieve (Query) returns (ContextChunks);
rpc Generate (Prompt) returns (Answer);
}

message Prompt { string job_id = 1; string text = 2; bool stream = 3; }
message Answer { string job_id = 1; string text = 2; }
message TokenChunk { string job_id = 1; string token = 2; }
Alle Nachrichten tragen job_id ➜ einfaches Client-Matching; beim Streaming senden die Worker Tokens per ``stream:<job_id>`` über Redis Pub/Sub.

## RetrieverService RPC

Der Orchestrator nutzt intern einen separaten `RetrieverService`, um
Kontext-Snippets zu laden, bevor der eigentliche LLM-Aufruf startet. Die
Definition befindet sich in
[proto/fluxibri/orchestrator/grpc_api.proto](proto/fluxibri/orchestrator/grpc_api.proto).

```proto
service Retriever {
  rpc Retrieve(RetrievalRequest) returns (RetrievalResponse);
}

message RetrievalRequest {
  string query_text = 1;
  int32 top_k = 2;
}
```

Ein Aufruf mit `grpcurl` sieht z.B. so aus:

```bash
grpcurl -plaintext \
  -d '{"query_text": "Wie funktioniert Fluxibri?", "top_k": 3}' \
  localhost:50051 fluxibri.orchestrator.Retriever/Retrieve
```

Das RPC liefert eine Liste von Dokumenten, die später in den Prompt
eingespeist werden. Es bildet damit die erste Stufe der RAG-Pipeline,
bevor `Generate` die Antwort generiert.

## NodeRegistry RPC

Der Orchestrator verwaltet eine kleine Datenbank aller Worker-Knoten.
Beim Start liest er `infra/nodes.yaml` ein. Über das RPC `NodeRegistry`
kann ein Client neue Einträge anlegen oder die aktuelle Liste abrufen.
Jede IP- und MAC-Adresse wird dabei kurz geprüft, um fehlerhafte Daten
frühzeitig abzufangen.

Ein Auszug aus `infra/nodes.yaml` verdeutlicht das Format:

```yaml
orchestrator:
  ip: 192.168.2.20
  mac: "aa:bb:cc:dd:ee:ff"
worker_small:
  ip: 192.168.2.21
  mac: "00:11:22:33:44:55"
worker_big:
  ip: 192.168.2.22
  mac: "66:77:88:99:aa:bb"
context_builder:
  ip: 192.168.2.23
  mac: "aa:bb:cc:11:22:33"
energy_manager:
  ip: 192.168.2.24
  mac: "aa:bb:cc:44:55:66"
```

All nodes appear in this YAML. Each worker learns the orchestrator's
address from the `ORCHESTRATOR_HOST` and `ORCHESTRATOR_GRPC_PORT`
environment variables in the `.env` file.

Der Pfad kann über die Umgebungsvariable `NODES_FILE` angepasst werden,
z.B. in der `.env`:

```bash
NODES_FILE=/home/user/custom_nodes.yaml
```

```proto
service NodeRegistry {
  rpc RegisterNode(RegisterNodeRequest) returns (RegisterNodeReply);
  rpc ListNodes(ListNodesRequest) returns (ListNodesReply);
  rpc Heartbeat(NodeHeartbeatRequest) returns (NodeHeartbeatReply);
}
```

Worker nodes call ``Heartbeat`` every 30 s to update their ``last_seen``
timestamp.

Ein Beispielaufruf mit `grpcurl` registriert einen Knoten:

```bash
grpcurl -plaintext \
  -d '{"name": "worker_small", "ip": "192.168.2.21", "mac": "00:11:22:33:44:55"}' \
  localhost:50051 fluxibri.orchestrator.NodeRegistry/RegisterNode
```

Die aktuelle Liste aller Einträge erhält man ähnlich einfach:

```bash
grpcurl -plaintext \
  localhost:50051 fluxibri.orchestrator.NodeRegistry/ListNodes
```

2.5 Sequenzdiagramm (Generate + RAG)

Client → ORC : Generate("Wie spare ich Strom?")
ORC → ENG : energy_status? (MQTT-cache)
ORC → CTX Queue : ctx_job(id, prompt)
CTX → CTX Queue : result_ctx(id, top-k)
ORC → WRK-S Queue : job_small(id, prompt+ctx)
WRK-S → Redis : stream[id]: token, token, …
ORC → Client (gRPC stream) : token, token, …
Fällt WRK-S aus → ORC pusht Job nach jobs.big, sendet “switching-model”-Event.

2.6 Deployment-Topologien
Variante Geräte Use-Case
Solo Pi Raspberry Pi 5 (16 GB) (ORC + WRK-S + CTX) Offline Chatbot, ≤ 4 W
Dual-Node Raspberry Pi 5 (16 GB) (ORC + CTX + WRK-S)

ThinkPad T14s (Linux, Ryzen 5, 8 GB) (WRK-L) Home-Lab, Strom-Aware
Tri-Node MacBook Pro (Intel, 8 GB) (WEB + CI + Management) Dev-Netz + externes Scraping
Power-Mgmt Raspberry Pi 5 + MPPT (Victron SolarSmart, Stub) Wake-on-LAN & Stromüberwachung

Pi und T14s kommunizieren über Redis und gRPC als verteiltes System.
Fluxibri dev-up läuft auf jedem Node und startet die nötigen Services.

ThinkPad T14s (Linux, 64 GB) (WRK-L) Home-Lab, Strom-Aware
Tri-Node + Mac (WRK-S + WEB + CI) Dev-Netz + externes Scraping

Pi und T14s kommunizieren über Redis und gRPC als verteiltes System.
Fluxibri dev-up läuft auf jedem Node und startet die nötigen Services.

Alle Nodes in einem /24-LAN, mDNS für Service-Discovery, Fallback auf statische .env-IPs.

2.6.1 Deployment (praktische Schritte)

- Jede Maschine nutzt eine eigene `.env` mit `REDIS_URL` und `ORCHESTRATOR_GRPC_PORT`. Die Ports für Redis und gRPC müssen im LAN erreichbar sein.
- Danach `poetry run Fluxibri dev-up` ausführen, um Orchestrator, Worker und Tools lokal zu starten.


- Optional lassen sich die Dockerfiles via `docker compose -f fluxibri/infra/compose.yml up -d` verwenden. Bei Änderungen an den Dockerfiles
  `--build` anhängen oder `docker compose -f fluxibri/infra/compose.yml build` ausführen, damit die Container neu gebaut werden. Um einzelne
  Komponenten zu starten, übergib `--profile <service>`.



  2.7 Konfiguration & Secrets

Alle Settings lassen sich komfortabel über eine `.env` steuern. Die Datei
`/.env.example` zeigt sämtliche Variablen und dient als Vorlage. Kopiere sie
bei Bedarf nach `.env` und passe die Werte an. Typische Inhalte sind:

```bash
# Redis configuration
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_URL=redis://localhost:6379/0
REDIS_RS_HOST=localhost
REDIS_RS_PORT=6379
REDIS_PUBSUB_TIMEOUT=1.0

# Model paths and names
SMALL_MODEL_PATH=/path/to/phi3-mini-4bit.gguf
BIG_MODEL_PATH=/path/to/mistral-7b-instruct-4bit.gguf
BIG_MODEL_NAME=gpt2
FAISS_INDEX_PATH=./context_builder/index.faiss
DOC_INDEX_PATH=./context_builder/faiss_retriever.index
EMBEDDING_MODEL_NAME=sentence-transformers/all-MiniLM-L6-v2
SMALL_MODEL_REPO=mlx-community/Phi-3-mini-4k-instruct-4bit
BIG_MODEL_REPO=TheBloke/Mistral-7B-Instruct-v0.2-GGUF
MODEL_CACHE=/mnt/models
PHI3_PATH=${MODEL_CACHE}/phi-3-mini-4bit
MISTRAL_PATH=${MODEL_CACHE}/mistral-7b-instruct-4bit

# Kontextaufbau
CTX_DOC_DIR=fluxibri/context_builder/documents
CTX_PERSIST_PATH=fluxibri/context_builder/llama_index.json
CTX_EMBED_MODEL=sentence-transformers/all-MiniLM-L6-v2
RANKER_MODEL_NAME=cross-encoder/ms-marco-MiniLM-L-6-v2
CTX_TOP_K=4
CTX_STORE=llama

# gRPC server
ORCHESTRATOR_HOST=localhost
ORCHESTRATOR_GRPC_PORT=50051
ENABLE_BACKCHANNEL=false

# Monitoring
PROM_PORT=8000
LOG_LEVEL=INFO

# Binaries
REDIS_SERVER_BIN=redis-server
REDIS_CONF=redis.conf

# Node registry
NODES_FILE=infra/nodes.yaml

# Container registry
# (host[:port]) used when building and pulling images
REGISTRY=localhost:5000

# Generation limits
MAX_NEW_TOKENS=200

# Wake-on-LAN for large worker
BIG_MODEL_WOL_MAC=
BIG_MODEL_WOL_IP=255.255.255.255
BIG_MODEL_WOL_PORT=9

# Energy manager thresholds
ENG_ECO_THRESH=20
ENG_PERF_THRESH=70
ENG_ECO_PV=30
ENG_PERF_PV=200
ENG_PV_FORECAST_URL=
ENERGY_ENDPOINT=http://homeassistant.local:8123/api

# Worker settings
WORKER_THREADS=6

# External integrations
BRIGHTDATA_KEY=env:BRIGHTDATA_KEY
HF_TOKEN=
HUGGINGFACE_TOKEN=
```

Pydantic lädt die Werte automatisch beim Start (`.env` ≫ CLI-Flags ≫ Defaults).
Nutze sie z.B. via

```bash
poetry run dotenv run -- make start
```

Die AGENTS-Richtlinien erinnern daran, `coverage.xml` nicht zu löschen und
Tests während der Entwicklung sparsam auszuführen.

2.8 Skalierung & Hochverfügbarkeit
Horizontal – Mehrere WRK-S/WRK-L abonnieren dieselbe Stream-Gruppe, Redis übernimmt Load Distribution.

Vertical – Model-Quantisierung oder GPTQ-Fine-Tune reduziert RAM ≥ 50 %.

Failover – Redis-Replica (AOF), ORC in Restart=always + Health-Probe; CTX kann Index im RAM halten und bei Absturz aus Persistenz laden.

2.9 Security Hinweise
gRPC optional mit mTLS (orc.crt) für WAN-Expose.

Bright-Data-Key nie im Klartext commiten; Secrets via Docker Secrets oder pass.
Auch `HF_TOKEN` bzw. `HUGGINGFACE_TOKEN` sollten nur als Umgebungsvariablen
oder in einer lokalen `.env` stehen, die nicht ins Repository gehört.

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
WRK-S Phi-3 Mini 3.8 B, 4-bit GGUF Raspberry Pi 5 / MacBook Pro (Intel, 8 GB) Schnelle Antworten, Pre‑Routing & Review -≈ 2 GB RAM, < 5 W
WRK-L Mistral 7B Instruct, 4-bit GGML ThinkPad T14s (8 GB, Ryzen 5) Komplexe Prompts, hohe Qualität -≈ 3.5 GB RAM, 25–40 W

Phi-3 streamt ≥ 10 Tok/s auf Pi 5 CPU; Mistral erreicht ~15 Tok/s auf Ryzen iGPU.

3.2 Prozesslebenszyklus eines Workers
Bootstrap – CLI worker.py --model phi3 lädt quantisiertes Modell first-request-lazy (--lazy-load)

Subscribe – XREADGROUP jobs.<small|big>; setzt HSET worker:<id> state "idle"

Execute – Prompt + ggf. Kontext → transformers.generate() oder llama_cpp.create_completion()

Stream – tokens → gRPC-Stream ⊳ Orchestrator → Client

Commit – XACK + SET result:<job_id>; Status → completed

Heartbeat – jeder Worker aktualisiert alle 5 s via `SETEX`
`worker_small:alive` bzw. `worker_big:alive` mit TTL 10 s (Ausfall-Detection)

Beispielhafte Einbindung:

```python
from fluxibri.common.health import start_heartbeat

start_heartbeat("worker_small:alive")  # TTL 10 s, Intervall 5 s
# Für große Modelle analog:
# start_heartbeat("worker_big:alive")

```

3.3 Modell-Handling & Speicherstrategie
Thema Umsetzung Nutzen
Quantisierung GGUF / GGML-Q4_K_M (Phi-3) • GGML-Q4_0 (Mistral) 50–60 % RAM-Ersparnis ohne massiven Qualitäts­verlust
Lazy-Load Erstes Prompt läd Modell in RAM, nicht beim Dienst­start -> Start in < 1 s, wichtig für WOL-Flows
Model-Cache env MODEL_CACHE=/mnt/models → shared FS Kein doppeltes Herunterladen; Persistenz über Neustarts
Checksum-Guard SHA-256-File + size-check vor load Supply-Chain-Integrity (kein manipuliertes Modell)

3.4 Token-Streaming-Pipeline

Worker.generate() # returns generator
└─► for tok in generator:
Redis PUBLISH stream:<job_id> tok
yield TokenChunk(tok) # gRPC → ORC → Client
Der Test test_generate_response.py prüft Reihenfolge & EOS Marker

Minimaler Job-Loop (worker_small.py):

```python
while True:
    items = r.xreadgroup(
        "wrk-small",
        "c1",
        {"jobs.small": ">"},
        count=1,
        block=1000,
    )
    if not items:
        continue
    _, msgs = items[0]
    msg_id, fields = msgs[0]
    job = json.loads(fields.get("data", "{}"))
    for tok in generate_stream(job.get("prompt", "")):
        r.publish(f"stream:{job.get('job_id')}", tok)
    r.set(f"result:{job.get('job_id')}", json.dumps({"output": "..."}))
    r.xack("jobs.small", "wrk-small", msg_id)
```

#### Migration Helper

Ältere Versionen nutzten die Listen-Queues `job_queue_small` und
`job_queue_big` sowie Antwort-Keys `response_queue:<id>`. Das folgende
Snippet zeigt die Umstellung auf Streams:

```bash
redis-cli XGROUP CREATE jobs.small wrk-small "$" MKSTREAM
redis-cli XGROUP CREATE jobs.big wrk-big "$" MKSTREAM
for k in $(redis-cli --raw KEYS 'response_queue:*'); do
  id=${k#response_queue:}
  redis-cli RENAMENX "$k" "result:$id"
done
```

Producer schicken Jobs nun mit `XADD jobs.small * data '{"job_id": "..."}'`.
Worker lesen via `XREADGROUP` und bestätigen mit `XACK`.

Die CLI-Einstiegspunkte der Worker sind reine Stubs. Ein Aufruf wie
`worker-small` oder
`worker-big` initialisiert Logging und
Metriken und gibt folgende Meldung aus.  Die Docker-Container nutzen
diese Kommandos direkt (intern verweisen sie auf `scripts/worker_small_entrypoint.py`
und `scripts/worker_big_entrypoint.py`), weshalb in der Compose-Datei kein
`command:`-Override mehr nötig ist:

```python
def main() -> None:
    init_logging_and_metrics()
    _LOG.info("ready – waiting for gRPC calls (stub).")
```

Der eigentliche Redis-Loop ist nun in `llm_service/common.py` unter
`run_worker_loop` gebündelt. `worker_small_main` und
`worker_big_main` reichen nur ihre jeweiligen Handler an diese
Funktion weiter. Enthält ein Prompt den Platzhalter `[CTX]`, lädt der
große Worker vor der Generierung zusätzlichen Kontext über den
Retriever und speichert die Dokumente in `ctx:<job_id>`.

3.5 Fehler- & Timeout-Handling
Fehlerfall Worker-Verhalten ORC-Reaktion
OOM SIGTERM → systemd Restart Job → failed, ggf. Re-queue small
Token-Timeout (15 s / 60 s) Abbruch & XACK ohne Result failed, Retry = 1
Malformed JSON oder fehlende job_id → Log + XACK ohne Result → no-op
gRPC-Lost reconnect, max 3 Retries failed, Alert
Hardware-Sleep (WRK-L) systemctl suspend → offline ORC sendet Magic-Packet (WOL)

3.6 Wake-on-LAN-Workflow (Performance-Mode)
ORC prüft Energie-Status → performance

WakeWorker(ip=…​) gRPC sendet jetzt Magic-Packet (FF × 6 + MAC × 16)
Worker wird damit gezielt aufgeweckt

WRK-L bootet, lädt Modell, ack’t ORC; Job wird verschoben von delayed → jobs.big.

3.7 Konfigurierbare Parameter (Settings via `.env`)
Var Default Beschreibung
JOB_TIMEOUT_SEC 5 (Stub) Max Wartezeit SubmitJob → Poll-Loop
MODEL_SMALL_PATH env PHI3_PATH Pfad zu GGUF
BIG_MODEL_PATH env MISTRAL_PATH Pfad zu GGUF/GGML
STREAM_SLEEP_MS 10 Delay pro Token für Demo-Streaming
ENERGY_MODE balanced Vorgabemodus bei Start
Alle Werte lassen sich über `.env` oder Environment-Variablen anpassen.

3.8 Performance-Tuning-Roadmap
KV-Cache-Offload (llama.cpp v2) → ~30 % Tokens /s mehr auf CPU.

Flash-Attention 2 für Mistral via CUDA 12 – sobald GPU-Node verfügbar.

Prefill-Batching bei hohen Prompt-Parallelen (>=4 Clients).

Quant-Aware Fine-Tune (QLoRA) → Qualität +0.6 BLEU bei gleicher RAM-Last.

3.9 Open Tasks (Worker-Teil)
ID Task Prio Status
WRK-03 Echtzeit-Token-Stream in Phi-3 (Websocket Forward) P0 ✔
WRK-04 Mistral-Worker produktiv nehmen (test > 50 Prompts) P0 ✔
WRK-07 Multi-CPU-Threading auf Pi 5 aktivieren (-t 4) P1
WRK-10 Autostart via systemd --user Service-Templates P2

4.1 RAG-Pipeline auf einen Blick
Stufe Aufgabe Haupt-Lib Kernnutzen
1 Docling PDF/DOCX/HTML → sauberes UTF-8-Text-Corpus docling-core Struktur-Erhalt (Tabellen, Spalten)
2 LlamaIndex Vektorindex + Metadaten (List/VectorStore) llamaindex-core „Fünf-Zeilen-API“, Persistenz als llama_index.json
3 LangChain (opt.) Retrieval-QA-Chain, Agent-Flows langchain Tool-Aufrufe, step-wise Reasoning

Der zugrunde liegende Retriever befindet sich in
`fluxibri/context_builder/llama_index_retriever.py`.

4.2 Datenfluss im Request

[Prompt] → Orchestrator
↘ (ctx_job) (1) First-run: Index-Build
Context Builder ── Docling → Text → LlamaIndex.build() ─┐
↑ (cached) │
└─ LlamaIndex.query(prompt, k) ────────── top-k ←────┘ (2)
Orchestrator: Prompt + [KONTEXT] → Worker (Phi-3 / Mistral)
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
CTX_DOC_DIR ./context_builder/documents Quelle der Rohdokumente
CTX_TOP_K 4 Anzahl Snippets pro Prompt
CTX_EMBED_MODEL sentence-transformers/all-MiniLM-L6-v2 Geschwindigkeit vs. Genauigkeit abwägbar
RANKER_MODEL_NAME cross-encoder/ms-marco-MiniLM-L-6-v2 Reranker-Modell für Fein-Sortierung
CTX_PERSIST_PATH ./context_builder/llama_index.json Ablage Pfad
CTX_STORE llama Backend für den Context-Index (llama, memvid, redissearch oder hybrid, siehe [MP4 Vector Store](docs/concepts/MemvidVectorStore.md))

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
from llama_index import VectorStoreIndex
from langchain.chains import RetrievalQA

idx = VectorStoreIndex.load("llama_index.json")
retriever = idx.as_langchain_retriever()
qa_chain = RetrievalQA.from_chain_type(llm=phi3_llm,
retriever=retriever)
⇒ erlaubt Chain-of-Thought-Steps, Tool-Calls, Code-Execution – nur aktivieren, wenn Mehrwert nötig, da zusätzlicher Overhead.

4.8 Test-Suite (CTX)
Testfile Prüft
test_llama_retriever.py temporären Index und Queries
scripts/bench_retrieval.py Recall@k & Latenz-Benchmark

4.9 Roadmap-Tasks (Retrieval)
ID Aufgabe Prio
CTX-07 Embedding-Cache in RedisSearch P1
CTX-09 Tabellen-Aware Chunking-Heuristik P1
CTX-11 Benchmark-Suite: Recall@k & Latenz P2
CTX-14 LangChain-Agent für Shell-Tools P3
CTX-16 Cross-Encoder-Reranking für Top-K Ergebnisse P1
_Short description: Nutzt ein kleines Modell (z. B. MiniLM) zur präziseren Sortierung der Treffer._
Environment variable `RANKER_MODEL_NAME` controls the reranker model (default `cross-encoder/ms-marco-MiniLM-L-6-v2`).
CTX-17 Selbstreflexive Retrieval-Schleife evaluieren P2
_Short description: Experiment mit leichtgewichtigem BERT-Evaluator zur Qualitätsbewertung und optionaler Websuche._
Seit v0.2.4 existiert ein erster **Alpha Evolve Learner**, der Suchergebnisse mitprotokolliert
und daraus einen dynamischen `top_k`-Vorschlag ableitet. Dieser Prototyp dient als
Grundlage für künftige self-learning RAG-Iterationen.
Neu hinzugekommen ist der `AlphaEvolveNamePlanner`, der auf Basis dieser Logs experimentell neue Namensideen generiert.

4.10 MP4-Vektor-Speicher (experimentell)

4.11 Zwei Routen: Q&A vs. Agent
Fluxibri unterstuetzt eine leichte Frage-Antwort-Pipeline und plant einen zweiten Pfad fuer komplexe Agent-Aufgaben.
Der Standardbefehl nutzt `generate_response` und ruft den Retriever direkt auf.
Ein optionaler LangChain-Agent (Backlog **CTX-14**) soll kuenftig Tools und mehrschrittiges Reasoning verwenden.
Mehr Details: [AgentRouting](docs/concepts/AgentRouting.md).
Ein alternativer Ansatz nutzt die Bibliothek **memvid**, um Embeddings in einem MP4-Video abzulegen. Aktivierbar über `CTX_STORE=memvid` entsteht so ein leichter, persistenter Index ohne separate Vektor-Datenbank. Der experimentelle Hybridschalter `CTX_STORE=hybrid` fragt Memvid und LlamaIndex parallel ab. Erste Tests zeigen sub-sekundäre Suchzeiten selbst auf einem Raspberry Pi 5. Mehr Details liefert [MP4 Vector Store](docs/concepts/MemvidVectorStore.md). Der aktuelle Stand gilt noch als **experimentell** – das energieabhängige Reindexing aus CTX-20 ist in Arbeit.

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

Job wird aus delayed → jobs.big verschoben. WakeWorker ist Teil der Tests.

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

Ein-Zeilen-Deploy auf Pi 5, T14s & MacBook Pro via docker compose up -d

Qualitäts­gate: Tests grün & Coverage ≥ 85 % → Merge erlaubt

Roll-Forward-Strategie: Images sind immutabel; Rollback = älteren Tag starten

6.2 Repository-Layout

.fluxibri/
├ .github/workflows/
│ ├ ci.yml # Build, Lint, PyTest, Coverage
│ └ release.yml # Tag-Trigger → Docker-Publish
├ infra/
│ ├ docker/
│ │ ├ orchestrator/
│ │ │ └ Dockerfile
│ │ └ worker_small/
│ └ compose.yml # Redis + Services (dev/prod)
├ docker-bake.hcl # Multi-Arch Builddefinitionen
Dockerfiles sind Multi-Stage & minimal, Redis kann wahlweise Container oder native Service sein
.

6.3 CI-Workflow (ci.yml Kurzform)

name: CI
on: [push, pull_request]
jobs:
lint-and-test:

runs-on: ubuntu-latest
steps: - uses: actions/checkout@v4 - uses: actions/setup-python@v5
with: { python-version: "3.11" } - run: pip install poetry && poetry install --no-root - run: poetry run ruff check . - run: poetry run pytest --cov=Fluxibri
✔ PyTest deckt die volle Suite ab; Coverage-Badge wird automatisch erzeugt

Separate security.yml führt Bandit und OSV-Scanner auf Pull-Requests aus und
liefert JSON-Reports.
.
=======
runs-on: ${{ matrix.os }}
    strategy:
      matrix:
        os: [ubuntu-latest, macos-latest]
        python: ["3.11", "3.12"]
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-python@v5
        with: { python-version: "${{ matrix.python }}" } - run: pip install poetry && poetry install --no-root - run: poetry run ruff check . - run: poetry run pytest --cov-fail-under=85
✔ PyTest deckt die volle Suite ab; Coverage-Badge wird automatisch erzeugt

#### Pact Broker (optional)

Der CI-Workflow kann einen lokalen Pact Broker starten, um Consumer- und Provider-Verträge zu versionieren. Ein schlanker Broker läuft via Docker:

```bash
docker run -d --name pact-broker -p 9292:9292 pactfoundation/pact-broker:latest
```

Die Tests publizieren ihre Pacts anschließend an `http://localhost:9292`. Im CI genügt das Hinzufügen des Containers als Service.

```
services:
  pact-broker:
    image: pactfoundation/pact-broker:latest
    ports: ["9292:9292"]
```

Contract-Tests lassen sich dann via

```bash
poetry run pytest -m contract
```
Weitere Marker wie `cli` oder `worker` begrenzen den Testlauf auf
Kommandozeilen- bzw. Worker-Komponenten.

6.4 Multi-Arch Buildx-Job (Auszug)

```yaml
buildx:
  needs: test
  runs-on: ubuntu-latest
  strategy:
    matrix: { arch: [amd64, arm64] }
  steps:
    - uses: actions/checkout@v4
    - uses: docker/setup-qemu-action@v3
      with: { platforms: linux/amd64,linux/arm64 }
    - uses: docker/setup-buildx-action@v3
    - uses: docker/bake-action@v4
      with:
        files: docker-bake.hcl
        push: true
        set: "TAG=${{ github.sha }}"
```
  → ermöglicht QEMU-emulierten arm Build auf GitHub-Runnern

Die GitHub-Action `release.yml` baut mit derselben Bake-Datei multi-arch Images,
wenn ein Tag (`v*`) gepusht wird.
.

6.5 Container-Guidelines
Service Basisimage Besonderheiten
orchestrator python:3.11-slim keine ML-Libs → < 120 MB
worker_small ubuntu:22.04 + llama.cpp Modell-Volume /models
worker_large nvidia/cuda:12.4.1-runtime GPU-Support / ROCm‐Variante für Pi möglich
redis redis:7-alpine Passwortpflicht, AOF-Persistenz

Ein gemeinsames Basisimage (`fluxibri-base`) enthält alle Python-Abhängigkeiten und Poetry.
Orchestrator und beide Worker bauen darauf auf, was die Build-Zeiten spürbar verkürzt.

Multi-Stage-Build reduziert Layer-Größe; Modell-Download geschieht im Entrypoint, falls nicht gemountet
.

Beim Start prüfen die Entrypoints, ob `Settings().SMALL_MODEL_PATH` bzw.
`Settings().BIG_MODEL_PATH` existieren. Fehlt der Pfad, ruft das Skript
`scripts.download_models._download()` mit den in `.env` hinterlegten
`SMALL_MODEL_REPO` oder `BIG_MODEL_REPO` auf und speichert das Modell dort.

Setze daher `SMALL_MODEL_REPO` und `BIG_MODEL_REPO` in deiner `.env`. Als
Referenz dienen die getesteten Repositories
`mlx-community/Phi-3-mini-4k-instruct-4bit` für den Small-Worker und
`TheBloke/Mistral-7B-Instruct-v0.2-GGUF` für den Big-Worker.


6.6 Compose-Stack (fluxibri/infra/compose.yml)

services:
redis:
image: redis:7-alpine
command: ["redis-server", "--requirepass", "${REDIS_PW}"]
ports: ["6379:6379"]
orchestrator:
image: ${REGISTRY:-ghcr.io}/fluxibri-orchestrator:${TAG}
    env_file: .env
    depends_on: [redis]
    ports: ["50051:50051"]  # gRPC
  worker_small:
    image: ${REGISTRY:-ghcr.io}/fluxibri-worker_small:${TAG}
env_file: .env
volumes: ["./models:/models"]
depends_on: [redis]
  worker_big:
    image: ${REGISTRY:-ghcr.io}/fluxibri-worker_big:${TAG}
env_file: .env
depends_on: [redis]

Einheitlicher Start → docker compose up -d

Die Worker werden über die Befehle `worker-small` bzw.
`worker-big` gestartet und bleiben damit dauerhaft
aktiv. Ein `command:`-Override ist nicht mehr nötig.
.

6.7 Quality Gates
Tool Gate CI-Step
pytest alle Tests grün pytest -q
coverage.py ≥ 85 % --cov=Fluxibri --fail-under=85
flake8 + black keine Lint-Fehler flake8 . / black --check
mypy Typen sauber mypy src/
bandit keine High-Vuln bandit -r src -ll
osv-scanner Abhängigkeiten ohne CVEs poetry run osv-scan

6.8 CD-Strategien
Manuelles Pull – Cron-skript auf Pi:
docker pull … && docker compose up -d

Self-Hosted Runner – GitHub Runner auf Pi/T14s führt Update-Job aus.

SSH-Deploy-Action – GitHub Action loggt sich via ssh-action ein, erneuert Container (Secrets: SSH-Key)
.

6.9 Monitoring & Logs
JSON-Logs (orchestrator, worker) → Docker-Stdout; zentral von Loki/Promtail sammelbar
Lokale Läufe schreiben zusätzlich Dateien in `./logs`. Das Verzeichnis wird beim Start automatisch angelegt.

Prometheus Exporter verfügbar: /metrics liefert Zähler für Requests, Tokens und Fehler sowie die Dauer der letzten Anfrage
.

```bash
curl http://localhost:8000/metrics
```
Die Ausgabe enthält die Request- und Token-Zähler des `prom_exporter`.

Grafana Dashboard-JSON unter infra/grafana/.

6.10 Roadmap (DevOps-Teil)
ID Task Status
CI-07 Workflow → Badge im README ✔
CNT-10 Dockerfile + Compose Worker ✔
MON-11 Prometheus-Exporter ✔
K8S-00 Helm-Chart (optional) ⏳

8.1 Version Matrix (geplant → 2025 Q4)
Release Zeithorizont Fokus Kern-Deliverables
v0.2.1 Sprint 1 Core-Stabilisierung gRPC-Health ORC-02, Token-Streaming WRK-03, Big-Stub + Roundtrip WRK-04, Settings-Refactor RED-05
v0.2.2 Sprint 2 CI & Test-Hardening PyTest-Fixtures TST-06, GitHub-Action CI-07, Big-Worker-Tests
v0.3.0 Sprint 3 Energie-Manager MVP Wake-on-LAN PWR-08, CLI Streaming CLI-09
v0.3.1 Sprint 4 Container-Beta Dockerfile/Compose CNT-10, Prom-Exporter MON-11
v0.4.0 Sprint 5 Docs & Cleanup ADR Queue-Pattern DOC-12, Setting-Cleanup, Release-Tag

Alle Sprints sind zwei Wochen „time-boxed“; P0-Items sind harte Blocker
.

8.2 Governance-Struktur
Rolle Rechte Auswahlmechanismus
Maintainer Merge PR, Release-Cut, Security CVEs „+1/−1“ Vote der bestehenden Maintainer ≥ ⅔
Core Contributor Review-Gate, Label Issues nach ≥ 3 qualifizierten PR-Merges
Reviewer LGTM / Requested Changes GitHub Team „reviewers“ (opt-in)
Community Issues, Discussions, RFC-Comments Öffentliche Repo-Rechte

Entscheidungsmodell
Technische RFCs → Pull Request ins Verzeichnis docs/adr/ ⇒ Diskussion ≥ 5 Tage ⇒ Merge ≥ ⅔ Maintainer-Zustimmung. Kleinere Design-Fragen per GitHub Discussion + einfacher Mehrheits-Vote.

8.3 Dependency Governance
SemVer-Freeze > minor: Feature-Upgrades erst nach Security-Check & Solar-Überschuss-Fenster (siehe Eng-Manager)

CVE-Fixes: sofortige Patch-Releases (z. B. 1.56.3 → 1.56.4)

Historie in roadmap.md → Kapitel „Dependency Governance“ wird changelog-artig gepflegt.

8.4 Backlog siehe Abschnitt 5

8.5 Release-Checkliste (v0.4 Beispiel)
pytest -q alles grün (Local & CI)

Coverage ≥ 85 % (fail-under)

Bench-Suite: Tok/s not −10 % vs. Baseline

docker scout cves = 0 High/CRIT

Tag & GitHub Release (v0.4.0)

Images → ghcr.io/fluxibri-*:v0.4.0 gepusht

Generate Changelog (auto-changelog)

Docs Deploy → gh-pages (mkdocs default theme)

8.6 Community Touchpoints
GitHub Discussions — RFC, Q&A

Matrix Room #fluxibri:matrix.org — Async Chat

Bi-Weekly Sync (30 min Google-Meet) — Roadmap Review

Newsletter (monthly) — Highlights, Energy-Stats, CVE-Notes

8.7 Funding & Sustainability
Open Collective für laufende Hosting-Kosten (Bright Data, GH Storage).

GH Sponsors-Tier „Green LLM Backer“: 5 €/Monat → Name in README.

Support- und Beratungspakete für Firmenkunden (Workshops, priorisierter Issue-Support) – siehe `docs/business/Support.md`.

Langfristig: EU-Förderprogramm „Green AI Edge“ (Research Grant Skizze in docs/grants/).

9.1 Installation & Setup


Standardmäßig pinnen wir die CPU-Wheels (`torch==2.3.0`, `torchvision==0.18.0`) über `extras=["cpu"]`. Setze `PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cu121` nur, wenn du GPU-Wheels installieren willst. Dann überschreibt das Build-Argument die Variable:

Bei lokalen Setups reicht `poetry install --without big-model`. Die CPU-Wheels (`torch==2.3.0`, `torchvision==0.18.0`) sind über `extras = ["cpu"]` fest vorgegeben. Nur für GPU‑Wheels muss ein zusätzlicher PyTorch-Index gesetzt werden:


```bash
PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cu121 \
docker build -f infra/docker/base/Dockerfile -t fluxibri-base:gpu .
```
*Bei einem Wechsel der Variable empfiehlt sich ein `--no-cache`-Build, um
 veraltete Layers zu verwerfen.*

Frage Symptome Quick Fix
„poetry install friert bei torch ein." Endloser Build auf RasPi. Nutze `poetry install --extras "cpu"` oder setze `--extras` beim Hinzufügen neuer Pakete.
poetry add "torch=2.3.0" --extras "cpu"
poetry add "torchvision=0.18.0" --extras "cpu"
„Docker-Build für worker_small dauert ewig.“ clang/llvm kompiliert. Vorab llama.cpp als Binary (Release #.tar.gz) in models/ mounten – Dockerfile erkennt Binary und überspringt Build-Stage.
"poetry lock" bricht mit osv-scanner ab. Kein PyPI-Paket – via `brew install osv-scanner` oder `go install github.com/google/osv-scanner/cmd/osv-scanner@v1.9.2` separat installieren und danach `poetry run osv-scan`.

9.2 Runtime — Orchestrator & Worker
Frage Log-Snippet Ursache Lösung
Worker streamt keine Tokens ...[WARN] timeout waiting for first token Modell noch nicht in RAM (Lazy-Load) Erster Prompt größer 50 Token schicken (lädt KV-Cache) oder --preload flag setzen.
UNAVAILABLE: upstream connect error (gRPC) gRPC Fehler sofort nach Start ORC lauscht auf 127.0.0.1, Client auf LAN-IP .env → ORC_BIND=0.0.0.0; compose neu starten.
Jobs bleiben „pending“ Redis XLEN jobs.small wächst Worker offline / Heartbeat älter 30 s systemctl status worker_small, ggf. journalctl -u worker_small -f.

9.3 Retrieval / Context Builder
Frage Symptome Ursache Fix
„Index rebuildet bei jedem Start.“ Start-Log zeigt Index cold-start Schreibpfad read-only (Docker Volumes) volumes: ["./storage:/storage:rw"] in compose.
„Keine Treffer – antwortet ohne Kontext.“ ORC-Log: CTX: 0 results Embedding-Modell falsch CTX_EMBED_MODEL=all-MiniLM-L6-v2 in .env – Index neu bauen.

9.4 Energie-Manager & Wake-on-LAN
Problem Analyse Lösung
WRK-L startet nicht auch bei Sonnenschein Redis key energy_mode=balanced obwohl PV>200 W Prüfe MQTT-Payload; Sensor-Topic evtl. geändert → .env → ENG_TOPIC_SOLAR=...
WOL-Magic Packet wird gesendet, Laptop wacht nicht – trotz WakeWorker-RPC, BIOS Wake-on-LAN deaktiviert / WLAN-WOL unsupported

9.5 Docker & Compose
Frage Symptome Ursache Lösung
standard_init_linux.go: ... cannot allocate memory Worker-Large Container OOM-Killed Host hat 8 GB RAM worker_large auf Host mit ≥16 GB verschieben; sonst q5_K_M Quant ausprobieren.
Compose startet Redis nicht Port 6379 already in use redis-server schon system-weit läuft Stoppe Dienst: sudo systemctl stop redis; oder compose.yml → Ports-Zeile entfernen.

9.6 Tests & CI
Problem Fehlermeldung Quick Fix
pytest-benchmark schlägt auf CI-Runner fehl pyRAPL requires perf_event_open GitHub → runs-on: ubuntu-latest ersetzen durch ubuntu-22.04-4core-ram-8gb; Bench-Suite kann lokal laufen, auf CI skippen: -m "not bench"
Coverage < 85 % obwohl lokal 87 % unterschiedliche omit= Pfad. `.coveragerc` liegt jetzt im Repo-Root (ignoriert z.B. `tests/` und `proto/`); Datei committen, dann sind CI & lokal identisch.

Für CI-Läufe kann Redis ohne Persistenz betrieben werden, um das
Image schlanker zu halten:

```
save ""
stop-writes-on-bgsave-error no
```

9.7 Modell-Management
Frage Fehlerszenario Lösung
model file truncated Download via wget abgebrochen sha256sum <file> prüfen ➜ neu laden aus offiziellen Mirrors.
ggml_tensor_init fails` Falsches Quant-Preset Download zur CPU (q4) auf GPU-Container

9.8 Allgemeine Debug-Befehle

# Redis Queue-Tiefe pro Stream

redis-cli XLEN jobs.small jobs.big jobs.ctx

# Aktive Worker-Heartbeats

redis-cli GET jobs.small:alive
redis-cli GET orc:alive

# gRPC-Health-Check

grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check
(Tool ggf. via `brew install grpcurl` oder Paketmanager installieren)

# Energie-Status

redis-cli HGETALL energy_state
9.9 Eskalationspfad
Issue auf GitHub – Label „bug“ + Repro-Schritte.

Matrix-Chat #fluxibri:matrix.org – schnelle Fragen.

Bi-Weekly Sync — Google-Meet (Link im README).

Logs & compose.yml als Gist anhängen – erleichtert Nachvollzug.

9.10 Pre-commit Hooks
Zur Vereinheitlichung des Code-Stils nutzt das Projekt `pre-commit` mit Ruff und Black.
Installiere die Hooks einmalig nach dem `poetry install`:

```bash
poetry run pre-commit install
```

Die Formatierung lässt sich jederzeit für alle Dateien starten mit:

```bash
poetry run pre-commit run --all-files
```

9.11 Autostart via systemd
Benutzer können die Worker-Services dauerhaft aktivieren. Die Dateien unter
`infra/systemd/` werden dazu in das eigene systemd-Verzeichnis kopiert und mit
`systemctl --user enable` geladen:

```bash
mkdir -p ~/.config/systemd/user
cp infra/systemd/worker_small.service ~/.config/systemd/user/
cp infra/systemd/worker_big.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable worker_small.service
systemctl --user enable worker_big.service
```

Damit starten beide Worker automatisch nach dem Login.

10.1 Glossar zentraler Fach- und Projektausdrücke
Begriff Kurzdefinition (im Kontext Fluxibri)
Agent Eigenständiger Dienst (Worker, CTX, ENG), der über Redis Streams Aufgaben empfängt und isoliert ausführt.
Context Builder (CTX) Pipeline Docling → LlamaIndex → LangChain; generiert lokale Wissens-Snippets („top-k Kontext“) für RAG.
Energy Mode Betriebs­zustand eco, balanced oder performance, bestimmt durch Energie-Manager; beeinflusst Modellwahl & Scheduling.
GGUF / GGML Dateiformate für quantisierte Llama-basierte Modelle; GGUF = neues, metadata-reiches Pendant zu GGML.
gRPC Streaming Duplex-Transport, bei dem Token sequenziell an den Client gesendet werden, sobald sie generiert sind.
Job Atomare Prompt-Anfrage; besteht aus prompt, params, job_id, wird über Redis Stream geroutet.
Magic-Packet UDP-Broadcast‐Payload (FF×6 + MAC×16), weckt schlafende Worker-Hosts per Wake-on-LAN.
Mixture-of-Experts (Light) Dynamischer Wechsel zwischen Φ-3 Mini (WRK-S) und Mistral 7B (WRK-L) abhängig von Energy Mode & Prompt-Komplexität.
Orchestrator (ORC) Einstiegspunkt des Systems; nimmt gRPC-Requests an, entscheidet über Worker-Routing, aggregiert Ergebnisse.
Redis Stream Append-only Log in Redis 7; dient als Queue mit Pending-Acks, Load-Balancing und Replay-Fähigkeit.
RAG Retrieval-Augmented Generation; Kombination aus Kontext-Suche (Vektor-Index) und Text-Generierung.
Worker-S / Worker-L Small- bzw. Large-LLM-Dienst; WRK-S (Φ-3 Mini) für Low-Power, WRK-L (Mistral 7B) für High-Quality.

10.2 Repository-Landkarte
Repo / Ordner Inhalt Wichtigste Dateien
Fluxibri Haupt-Monorepo: Code, Tests, Docs src/, tests/, infra/, docs/
fluxibri/orchestrator gRPC-API, Decision-Engine core.py, service_impl.py, settings.py
fluxibri/workers/small_phi Φ-3-Worker-Code worker.py, model_loader.py
fluxibri/context_builder Docling & LlamaIndex-Integration llama_index_retriever.py

infra/docker/* Dockerfiles für ORC & Worker; CLI-Einstiegspunkte `worker-small`, `worker-big`

fluxibri/infra/compose.yml Dev-/Prod-Compose-Stack Services: redis, orchestrator, worker_small

10.3 Externe Abhängigkeiten & Referenzen
Kategorie Projekt Link / Hinweis
LLM Laufzeit llama.cpp https://github.com/ggerganov/llama.cpp
Index-Lib LlamaIndex https://github.com/run-llama/llama_index
Parser docling-core https://pypi.org/project/docling-core/
Chaining LangChain https://github.com/langchain-ai/langchain
Quant-Modelle Φ-3 Mini (4-bit), Mistral 7B (4-bit) Hugging Face Model Hub – GGUF/GGML Varianten
CI / Build GitHub Actions + Buildx .github/workflows/
Monitoring Prometheus + Grafana infra/grafana/ Dashboard JSON

(Alle externen Tools unter kompatiblen OS-Lizenzen, vgl. THIRD_PARTY_NOTICES.md)

10.4 Weiterführende Lektüre & Inspiration
Thema Quelle / Paper / Talk
Edge-LLM & Energie „Efficient Large Language Models on Edge Devices“ (Arxiv 2024)
RAG-Best-Practices LlamaIndex Blog-Serie „Beyond Simple Vector Search“
Quantisierung „GPTQ: Accurate Post-Training Quantization“ (Frantar et al., 2023)
Sustainable AI Green Software Foundation – Patterns for Energy-Aware Applications
gRPC Patterns „gRPC Best Practices for Streaming“ – Google Cloud Blog
Redis Streams Salvatore Sanfilippo, „Inside Redis Streams“ (2020 Talk)

10.5 Kontakt & Community-Links
GitHub https://github.com/mfahsold/llm_local

Discussions github.com/mfahsold/llm_local/discussions

Matrix Chat #fluxibri:matrix.org

Bi-Weekly Sync Link im README (§ Community)

Open Collective https://opencollective.com/Fluxibri – Finanzierung für Bright-Data & Test-HW

10.6 Lizenz­hinweis
Fluxibri wird unter der [Apache License 2.0](../LICENSE) bereitgestellt.
Alle enthaltenen Modelle behalten ihre jeweiligen Lizenzen; siehe models/README.md für Einzelheiten.

Aktueller Marktüberblick – Analyse
Die README fasst die Ziele und Architektur kompakt zusammen. Schon ganz oben wird der Leitgedanke „Cloudless by default / Sustainable by design – alles lokal, Energiemanagement first“ betont. Direkt darunter folgt der Hinweis auf ein „Adaptives Mixture-of-Experts“ mit Phi‑3 Mini als „schnellem Gatekeeper“ und Mistral 7B für schwerere Prompts.

In den Architektur-Highlights tauchen mehrere Besonderheiten auf:

gRPC-Gateway mit Streaming (< 5 ms Latenz im LAN)

Redis Streams für lose gekoppelte Job-Pipelines

ein dedizierter „Energy Manager“ für Solar/Battery‑Aware Scheduling

Diese Energiesteuerung wird später genauer erläutert. Der „Energy Manager“ verknüpft PV‑Wechselrichter, Batterie‑Sensoren und Netzstrom und nutzt drei Modi – eco, balanced und performance – um den Einsatz des kleinen bzw. großen Workers zu steuern. Wird genug Solarstrom gemessen, kann der Orchestrator sogar per Wake‑on‑LAN den großen Worker wecken.

Die Worker selbst sind quantisierte LLMs: Phi‑3 Mini (~2 GB RAM, < 5 W) und Mistral 7B (~3,5 GB RAM). Lazy‑Loading verkürzt den Start auf unter einer Sekunde und ist wichtig für den Wake‑on‑LAN‑Workflow.

Für das lokale Retrieval setzt Fluxibri auf eine Pipeline Docling → LlamaIndex → LangChain, um Kontext aus eigenen Dokumenten zu generieren. In der Glossar-Sektion wird nochmals das Konzept „Mixture-of-Experts“ erwähnt – der dynamische Wechsel zwischen Φ‑3 Mini und Mistral 7B in Abhängigkeit von Energie-Modus und Prompt-Komplexität.

Besonders und eher einzigartig

Energie‑Adaptives Mixture‑of‑Experts

Kombination zweier lokaler, quantisierter Modelle (Phi‑3 Mini + Mistral 7B) mit einem Energie‑Manager, der basierend auf Solar- und Batteriedaten entscheidet, wann welches Modell aktiv ist, inkl. Wake‑on‑LAN des großen Workers. Diese Art der energieabhängigen Modellwahl ist in anderen Open‑Source‑Projekten kaum zu finden.

Vollständig offline nutzbar, Cloud optional

„Cloudless‑First“ wird explizit gefordert, Online-Dienste (z. B. Web-Suche) sind nur optional. Viele andere Open‑Source‑LLM‑Stacks setzen stark auf Online‑APIs oder benötigen Cloud-Hardware.

Modularer Agenten‑Aufbau mit Redis Streams

Jeder Dienst (Orchestrator, Worker, Context Builder, Energy Manager) kann separat starten und über Redis Streams gekoppelt werden. Das unterstützt lose Kopplung und macht das System sehr leichtgewichtig.

Integration von Docling + LlamaIndex für lokale RAG-Pipeline

Der Einsatz von Docling für mehrformatige Dokumentparsing plus LlamaIndex als Indexlayer (geplant auch mit Cross‑Encoder‑Reranking) ist ein vergleichsweise neuer Ansatz, der in dieser Form selten kombiniert wird.

Fokus auf Low‑Power‑Hardware

Ziel ist eine Grundlast von < 5 W auf einem Raspberry Pi 5 mit dennoch < 1 s Streaming-Latenz. Diesen Effizienzfokus verfolgen nur wenige Open‑Source‑Projekte.

Keines dieser Einzelmerkmale ist völlig einmalig, aber in der Kombination (Mixture‑of‑Experts, Energie‑Manager mit Solar‑Sensoren, Wake‑on‑LAN, RAG-Pipeline und gRPC‑Streaming) entsteht ein ungewöhnlich autarkes, energieoptimiertes und lokales LLM-System. Ein derart ausgeprägter Energiemanager, der hardwareabhängige Betriebsmodi steuert und Worker je nach PV‑Leistung hochfährt, ist bislang in kaum einem anderen Open‑Source‑Projekt dokumentiert.

Fazit

Fluxibri hebt sich vor allem durch die Kombination von lokaler Ausführung, Energie‑Management und einer Mixture‑of‑Experts‑Architektur hervor. Damit adressiert es eine Nische, in der weder große Cloud‑Anbieter noch übliche LLM‑Frameworks agieren. Die Roadmap sieht zudem weitere Innovationen wie Wake‑on‑LAN‑Trigger und Cross‑Encoder‑Reranking vor – Features, die in anderen Projekten (Stand heute) noch selten gebündelt anzutreffen sind.
