---
title: Deployment-Überblick
summary: Kurzer Leitfaden zur lokalen Container- und Paketstruktur.
updated: 2025-06-06
---

# Deployment-Überblick

Dieser Entwurf fasst zusammen, wie wir die lokale Entwicklungsumgebung starten,
welche Container vorgesehen sind und wie ein Python-Installationspaket bereitgestellt
werden soll.

## Containerisierung
- Dockerfiles befinden sich unter `infra/docker/`. Derzeit existieren Images
  für den Orchestrator, den kleinen Worker und neu auch für den großen
  Worker.
- `deploy/compose/docker-compose.yml` zeigt ein minimales Compose-Beispiel. Jeder
  Dienst läuft in einem eigenen Container; Redis wird aus dem offiziellen Image
  gestartet.
- Über `docker buildx` können Multi-Arch-Images (amd64 und arm64) erzeugt werden.
- Alle Buildziele sind in `docker-bake.hcl` gebündelt. Ein einziger
  `TAG=<version> docker buildx bake --set *.platform=linux/amd64,linux/arm64 --load`
  Buildx kann Manifestlisten dabei nicht direkt mit `--load` exportieren. Bei
  mehreren Plattformen erscheint sonst der Fehler
  `docker exporter does not currently support exporting manifest lists`. Baue in
  diesem Fall nur für eine Architektur und lade das Ergebnis oder verwende
  `--push`, um die Images in eine Registry zu übertragen.
  baut Orchestrator und Worker in einem Durchlauf. `bake` taggt dabei das
  Basisimage als `fluxibri-base:${TAG}` und reicht den Namen per `BASE_IMAGE`
  weiter. Ohne `--load` oder `--push` verbleibt das Ergebnis nur im BuildKit-Cache
  und die Folgetargets melden "pull access denied". Anschließend nutzt Compose
  denselben Tag, um die Container zu starten:

  ```bash
  TAG=<version> docker compose -f fluxibri/infra/compose.yml up -d
  ```

- Ab Buildx ≥ 0.11 nutzt die Bake-Datei `target:base` als internen Build-Kontext.
  Dadurch steht das Basisimage im selben Lauf bereit. Ältere Versionen kennen
  diese Funktion nicht und brechen häufig mit "pull access denied" oder
  "tls: bad record MAC" ab. Baue in dem Fall `fluxibri-base:${TAG}` manuell vor
  oder aktualisiere Buildx:


```bash
docker buildx build -t fluxibri-base:${TAG} -f infra/docker/base/Dockerfile --load
```

Setze `PIP_EXTRA_INDEX_URL` nur, wenn du GPU-Wheels bauen möchtest. Änderst du die
Variable, baue das Basisimage vorsichtshalber mit `--no-cache` neu, um veraltete
Layer auszuschließen.

Standardmäßig werden CPU-Wheels verwendet. Benötigst du GPU-Wheels,
setze vor dem Build einen zusätzlichen PyTorch-Index:

```bash
PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cu121 \
docker buildx build -f infra/docker/base/Dockerfile -t fluxibri-base:gpu .
```
Bei einem Wechsel des Index empfiehlt sich ein `--no-cache`-Build, um
veraltete Layers auszuschließen.


  nutzt dabei `target:base` als internen Build-Kontext. Das Basisimage entsteht
  zuerst und wird anschließend von den Worker- und Orchestrator-Images
  wiederverwendet.
  baut Orchestrator und Worker in einem Durchlauf. Ohne `--load` (oder `--push`)
  bleiben die Images nur im BuildKit-Cache. Das Überschreiben der
  Variablen per `--set` erfordert eine neuere `buildx`-Version; die
  Umgebungsvariable funktioniert universell.

  `TAG=<version> docker buildx bake --load --set *.platform=linux/amd64,linux/arm64`
  baut Orchestrator und Worker in einem Durchlauf. Ohne `--load` oder
  `--push` verbleibt das Basisimage nur im BuildKit-Cache, was bei den
  nachfolgenden Targets zu "pull access denied" führen kann. Das




- Das Basisimage wird dabei automatisch gebaut. Das Dockerfile
  `infra/docker/base/Dockerfile` installiert Faiss plattformabhängig:
  `libfaiss-dev` auf `amd64` (inklusive Symlink von `/usr/include/faiss` nach
  `/usr/local/include/faiss`) und versucht vor `poetry install` ein
  `pip install faiss-cpu==1.7.4`. Auf `arm64` erfolgt weiterhin ein Quellcode-Build und benötigt zusätzlich `python3-dev` sowie `python3-numpy`. Beide Pakete werden vor dem CMake-Durchlauf installiert. Zusätzlich setzen wir `PIP_DEFAULT_TIMEOUT=600` und
  `PIP_RETRIES=10`.

- Die Container sollen später über GitHub Packages ausgeliefert werden.
- Um Multi-Arch-Images hochzuladen, melde dich vor dem Push einmalig bei GHCR an:

  ```bash
  echo <PAT> | docker login ghcr.io -u <user> --password-stdin
  ```
- Die Compose-Datei `fluxibri/infra/compose.yml` kann `worker_big` lokal bauen.
  Ein einfaches `docker compose build worker_big` erzeugt das Image, falls
  `docker buildx bake` nicht genutzt wird.
  Im Normalfall baust du jedoch alle Images mit Buildx und startest den Stack
  anschließend so:

  ```bash
  TAG=<version> docker buildx bake --set *.platform=linux/amd64,linux/arm64 --load
  TAG=<version> docker compose -f fluxibri/infra/compose.yml up -d
  ```
- Für gezielte Builds etwa auf AMD64 oder ARM64 lässt sich das Argument
  `TARGETPLATFORM` übergeben. Beispiel:

  ```bash
  docker compose -f deploy/compose/docker-compose.yml build \
      --build-arg TARGETPLATFORM=linux/amd64

  docker compose -f deploy/compose/docker-compose.yml build \
      --build-arg TARGETPLATFORM=linux/arm64
  ```

  Alte Container und ungenutzte Images entfernst du bequem mit

  ```bash
  poetry run fluxibri cleanup --force --prune-volumes
  ```


## Dev-Server Startup
- Lokal genügt `poetry run fluxibri dev-up`. Das Kommando
  startet `redis-server`, den Orchestrator sowie beide Worker.
- `dev-up` nutzt dabei standardmäßig die Datei `redis.conf`. Über
  `REDIS_CONF` lässt sich ein alternativer Pfad setzen. Ist die Datei
  nicht vorhanden, beendet sich `dev-up` mit einer Fehlermeldung.
- Der Prometheus-Port wird automatisch gewählt. `dev-up` wartet, bis Redis ein
  `PING` beantwortet, bevor die anderen Prozesse loslaufen. Ein Logeintrag
  `[dev-up] Redis ready` signalisiert die Bereitschaft.
- Mit `Ctrl-C` stoppt der Supervisor alle gestarteten Prozesse geordnet.

## Port-Konfiguration
Die Datei `fluxibri/infra/ports.yaml` enthält anpassbare Portnummern. 
`Settings.ORCHESTRATOR_GRPC_PORT` wertet den darin hinterlegten gRPC-Port 
beim Start aus. Ist kein Eintrag vorhanden, nutzt der Orchestrator den 
Standard-Port `50051`.

## Installationspaket
- Ein reguläres Python-Wheel wird per `poetry build` erzeugt. Nach
  Veröffentlichung lässt sich das Paket mit `pip install fluxibri` installieren.
- Die installierte CLI stellt das Kommando `Fluxibri` bereit, das wiederum
  `dev-up` und weitere Subbefehle enthält. Container-Builds können das
Wheel als Basis verwenden.

### Table-aware Chunking

Der Context Builder nutzt beim Laden von Dokumenten eine Heuristik, die Tabellen
zusammenhält. Die Methode `split_into_chunks(text)` erkennt Zeilen mit
gleichmäßigen Trennzeichen wie `|` oder `,` und fasst sie zu einem Block
zusammen. So bleiben Markdown- und CSV-Tabellen intakt, wenn die Texte in kleine
Chunk-Happen zerlegt und anschließend für LlamaIndex aufbereitet werden.
