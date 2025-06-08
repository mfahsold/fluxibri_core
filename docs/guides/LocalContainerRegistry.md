---
title: Lokale Container-Registry
summary: Images ohne Docker Hub oder GHCR bereitstellen.
updated: 2025-06-08
---

# Local Registry on the LAN

Running your own registry removes the need for external services. The included Compose file `docker-compose.registry.yml` launches `registry:2` and stores its data in the `./registry-data` directory:

```yaml
version: "3.8"
services:
  registry:
    image: registry:2
    container_name: flux-registry
    restart: unless-stopped
    ports: ["5000:5000"]
    environment:
      REGISTRY_STORAGE_DELETE_ENABLED: "true"
    volumes:
      - ./registry-data:/var/lib/registry
```

Enable the registry with

```bash
docker compose -f docker-compose.registry.yml up -d
```

## Prepare Buildx

```bash
docker buildx create --name llmbuilder --use
docker buildx inspect --bootstrap
```

For a single platform you can run:

```bash
docker buildx bake --set *.platform=linux/amd64 --push
```

Use this to push multiple architectures to the registry:

```bash
HOST=10.0.0.10:5000
TAG=dev

docker buildx bake \
  --set *.platform=linux/amd64,linux/arm64 \
  --set *.tags=${HOST}/fluxibri-\${target}:$TAG \
  --push
```

Build the base image separately if needed and reference it with `BASE_IMAGE=$HOST/fluxibri-base:$TAG` in your Dockerfiles.

## CI Example

GitHub Actions can push to the local registry as well. A simple job is enough:

```yaml
- uses: docker/setup-qemu-action@v3
- uses: docker/setup-buildx-action@v3
- uses: docker/login-action@v3
  with:
    registry: ${{ secrets.REGISTRY_HOST }}
    username: ${{ secrets.REG_USER }}
    password: ${{ secrets.REG_PASS }}
- run: |
    TAG=${{ github.sha }}
    docker buildx bake \
      --set *.platform=linux/amd64,linux/arm64 \
      --set *.tags=${{ secrets.REGISTRY_HOST }}/fluxibri-\${target}:$TAG \
      --push
```

The runners only need network access to `REGISTRY_HOST:5000`.

## Tips for macOS and Raspberry Pi

- **macOS 12+**: Docker Desktop already includes Buildx and QEMU. Reach the registry via `host.docker.internal:5000`.
- **Raspberry Pi 5**: Install `docker-ce` and enable `cgroup_enable=cpuset`. Docker automatically fetches the `arm64` layers when pulling.

