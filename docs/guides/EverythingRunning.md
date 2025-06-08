---
title: Everything Running

---

# Everything Running



The quick way to bring up Fluxibri is:

```bash
poetry run fluxibri dev-up
```

This command reads `fluxibri/infra/compose.yml` and starts Redis, the orchestrator, both workers, and the new `context_builder` and `energy_manager` containers.

>
This note shows how to start the local registry, attach multiple builder nodes
and build all images. Buildx can combine nodes into one builder.

```bash
docker compose -f docker-compose.registry.yml up -d

docker buildx create --name llmbuilder --use

# run once per remote Docker host
docker buildx create --append --name llmbuilder tcp://raspi:2375
docker buildx create --append --name llmbuilder tcp://myothernode:2375

# add each remote Docker host
docker buildx create --append --name llmbuilder tcp://raspi:2375


docker buildx inspect llmbuilder --bootstrap

REGISTRY_HOST=localhost REGISTRY_PORT=5000 TAG=dev docker buildx bake --push
```


All commands are wrapped in `scripts/build_everything.sh` so you only need:

```bash
bash scripts/build_everything.sh
```

`build_everything.sh` accepts a builder name and a custom nodes file. Pass `-h`
to see all options. Example with an alternative builder:

```bash
bash scripts/build_everything.sh -b mybuilder -n infra/custom_nodes.yaml
```

Replace `raspi` with the hostnames from `infra/nodes.yaml`. Buildx copies the
context from the machine running `bake`, so the nodes only need Docker listening
on TCP.

Replace `raspi` with the hostnames from `infra/nodes.yaml`. Buildx copies the
context from the machine running `bake`, so the nodes only need Docker listening
on TCP.


