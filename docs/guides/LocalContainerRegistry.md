---
title: Lokale Container-Registry
summary: Images ohne Docker Hub oder GHCR bereitstellen.
updated: 2025-06-08
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.

# Lokale Registry im LAN

Eine eigene Registry erspart externe Dienste. Das beigefügte Compose-File `docker-compose.registry.yml` startet `registry:2` und speichert die Daten im Ordner `./registry-data`:

```yaml
version: "3.8"
services:
  registry:
    image: registry:2
    container_name: flux-registry
    restart: unless-stopped
    ports: ["${REGISTRY_PORT:-5000}:5000"]
    environment:
      REGISTRY_STORAGE_DELETE_ENABLED: "true"
    volumes:
      - ./registry-data:/var/lib/registry
```

Der Dienst lauscht standardmäßig auf `${REGISTRY_PORT:-5000}`.

Aktiviere die Registry mit

```bash
docker compose -f docker-compose.registry.yml up -d
```

## Buildx vorbereiten

```bash
docker buildx create --name llmbuilder --use
docker buildx inspect --bootstrap
```

Für einzelne Plattformen reicht zum Beispiel

```bash
docker buildx bake --set *.platform=linux/amd64 --push
```

Mehrere Architekturen landen so in der Registry:

```bash
REGISTRY_HOST=localhost
REGISTRY_PORT=5000
TAG=dev

docker buildx bake \
  --set *.platform=linux/amd64,linux/arm64 \
  --set *.tags=${REGISTRY_HOST}:${REGISTRY_PORT}/fluxibri-\${target}:$TAG --push
```

Baue das Basisimage bei Bedarf separat und benutze `BASE_IMAGE=${REGISTRY_HOST}:${REGISTRY_PORT}/fluxibri-base:$TAG` in den Dockerfiles.

## Verteiltes Build

Weitere Rechner im LAN können den selben Builder nutzen. Damit lassen sich native `arm64`-Layer auf einem Raspberry Pi erzeugen oder große Caches auf mehrere Maschinen verteilen. Füge einen Knoten per TCP hinzu:

```bash
docker buildx create --append --name llmbuilder tcp://raspi:2375
```

Buildx kopiert den Build-Kontext immer vom Rechner, der den Befehl `buildx bake`
ausführt. Die entfernten Nodes benötigen daher keinen eigenen Checkout. Jeder
Docker-Daemon muss sein API-Port (z.B. 2375 oder 2376 mit TLS) freigeben.

Damit Docker über TCP erreichbar ist, ergänze z.B. `/etc/docker/daemon.json`:

```json
{
  "hosts": ["unix:///var/run/docker.sock", "tcp://0.0.0.0:2375"]
}
```

Alternativ kannst du `systemctl edit docker` nutzen und `dockerd` mit `-H tcp://0.0.0.0:2376 --tlsverify` starten.
Ein ungesicherter Port 2375 erlaubt jedem im LAN Root-Zugriff auf den Host. Aktiviere daher möglichst TLS oder schränke den Zugriff per Firewall ein.

Kontrolliere danach, ob auf allen Nodes die QEMU-Binaries bereitstehen:

```bash
docker buildx inspect llmbuilder --bootstrap
```

Um alle in `infra/nodes.yaml` definierten Rechner automatisch hinzuzufügen und anschließend zu bauen, reicht beispielsweise:

```bash
bash scripts/setup_buildx_builder.sh
REGISTRY_HOST=localhost REGISTRY_PORT=5000 TAG=dev docker buildx bake --push
```
Vor dem Hinzufügen kannst du optional `scripts/network_setup.py` auf jedem Node
laufen lassen. Das Skript weist der angegebenen Netzwerkschnittstelle die in
`infra/nodes.yaml` definierte IP zu und schreibt die ermittelte MAC-Adresse
zurück in die Datei. Führe es mit `sudo` aus oder starte es zuerst mit
`--dry-run`, um nur die geplanten Befehle anzuzeigen. Zusätzlich lassen sich
Gateway und Präfix über `--gateway` beziehungsweise `--prefix` setzen. IP und
Hostname können mit `--ip` und `--hostname` überschrieben werden. Mit
`--list` gibst du die verfügbaren Knoten aus. Mit `--detect` wählt das Skript
automatisch den passenden Eintrag anhand der MAC-Adresse. Vor jeder Änderung
kontrolliert das Skript, ob die angegebene Schnittstelle existiert.

Vor dem Hinzufügen kannst du optional `scripts/network_setup.py` auf jedem Node
laufen lassen. Das Skript weist der angegebenen Netzwerkschnittstelle die in
`infra/nodes.yaml` definierte IP zu und schreibt die ermittelte MAC-Adresse
zurück in die Datei. Führe es mit `sudo` aus oder starte es zuerst mit

`--dry-run`, um nur die geplanten Befehle anzuzeigen. Zusätzlich lassen sich
Gateway und Präfix über `--gateway` beziehungsweise `--prefix` setzen. IP und
Hostname können mit `--ip` und `--hostname` überschrieben werden. Mit
`--list` gibst du die verfügbaren Knoten aus. Vor jeder Änderung kontrolliert
das Skript, ob die angegebene Schnittstelle existiert.



Mehrere Nodes lohnen sich vor allem bei Images mit unterschiedlichen Architekturen oder wenn sich Build-Caches gemeinsam nutzen lassen.

## CI-Beispiel

GitHub Actions kann ebenfalls in die lokale Registry pushen. Ein einfacher Job reicht aus:

```yaml
- uses: docker/setup-qemu-action@v3
- uses: docker/setup-buildx-action@v3
- uses: docker/login-action@v3
  with:
    registry: ${{ secrets.REGISTRY_HOST }}:${{ secrets.REGISTRY_PORT }}
    username: ${{ secrets.REG_USER }}
    password: ${{ secrets.REG_PASS }}
- run: |
    TAG=${{ github.sha }}
    docker buildx bake \
      --set *.platform=linux/amd64,linux/arm64 \
      --set *.tags=${{ secrets.REGISTRY_HOST }}:${{ secrets.REGISTRY_PORT }}/fluxibri-\${target}:$TAG \
      --push
```

Die Runner benötigen lediglich Netzwerkzugriff auf `${REGISTRY_HOST}:${REGISTRY_PORT}`.

## Tipps für macOS und Raspberry Pi

- **macOS 12+**: Docker Desktop enthält Buildx und QEMU bereits. Die Registry erreichst du unter `host.docker.internal:5000`.
- **Raspberry Pi 5**: Installiere `docker-ce` und aktiviere `cgroup_enable=cpuset`. Beim Pull lädt Docker automatisch die `arm64`-Layer.

## Images nutzen

`REGISTRY_HOST` (und optional `REGISTRY_PORT`) lassen sich exportieren, damit
alle Befehle dieselbe Registry-Adresse verwenden. Auch `TAG` kann so einmalig
gesetzt werden:

```bash
export REGISTRY_HOST=localhost
export REGISTRY_PORT=5000
export TAG=dev
```

### docker-bake.hcl

```hcl
target "orchestrator" {
  tags = ["${REGISTRY_HOST}:${REGISTRY_PORT}/fluxibri-orchestrator:${TAG}"]
}
```

### docker compose

```bash
docker compose \
  --env-file .env \
  -f fluxibri/infra/compose.yml \
  up -d
```

All services use Compose profiles and belong to the `default` group. Use
`--profile worker_small` to start only that container, for example.

Im Compose-File stehen die Images bereits als
`image: ${REGISTRY_HOST}:${REGISTRY_PORT}/fluxibri-orchestrator:${TAG}` und
ähnlich für die übrigen Images. Docker ersetzt diese Variablen automatisch beim
Starten des Stacks.

Alle Compose-Dateien präfigieren die Image-Namen damit standardmäßig. 
Setze `REGISTRY_HOST` und optional `REGISTRY_PORT`, um auf eine andere
Registry zu verweisen, z.B. `ghcr.io`.

Beispiel für einen direkten Start gegen GHCR:

```bash
REGISTRY_HOST=ghcr.io REGISTRY_PORT=443 docker compose \
  --env-file .env \
  -f fluxibri/infra/compose.yml \
  up -d
```

## Troubleshooting

Wenn ein Node nicht korrekt im Builder erscheint, hilft ein schneller Test per
Ping und `docker version`. Das Skript `scripts/check_buildx_node.sh` nimmt eine
IP entgegen und prüft beides:

```bash
bash scripts/check_buildx_node.sh 192.168.1.42
```

Schlägt einer der Schritte fehl, gibt das Skript eine Warnung aus. So lässt sich
schnell feststellen, ob der Docker-Daemon auf dem Zielrechner erreichbar ist.

