---
title: Everything Running

summary: Build and start all services with a distributed builder.

updated: 2025-06-08
---

# Everything Running


The quick way to bring up Fluxibri is:

```bash
poetry run fluxibri dev-up
```

This command reads `fluxibri/infra/compose.yml` and starts Redis, the orchestrator, both workers, and the new `context_builder` and `energy_manager` containers.

This note shows how to start the local registry, attach multiple builder nodes
and build all images. Buildx can combine nodes into one builder.

The [ko](https://github.com/ko-build/ko) tool can build Go images via
`ko build` without Docker. It's handy for single-node setups that mainly run
Go services.

```bash
docker compose -f docker-compose.registry.yml up -d

# create the builder once (reuse it with `docker buildx use llmbuilder`)
docker buildx create --name llmbuilder --use
# add each remote Docker host
docker buildx create --append --name llmbuilder tcp://raspi:2375

docker buildx inspect llmbuilder --bootstrap

REGISTRY_PORT=5000 REGISTRY=localhost:${REGISTRY_PORT} TAG=dev docker buildx bake --push
```

Replace `raspi` with the hostnames from `infra/nodes.yaml`. Buildx copies the
context from the machine running `bake`, so the nodes only need Docker listening
on TCP.
