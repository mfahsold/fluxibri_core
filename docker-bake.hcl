variable "TAG" {
  default = "latest"
}

group "default" {
  targets = ["base", "orchestrator", "worker_small", "worker_big"]
}

target "base" {
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = [
    "${REGISTRY_HOST:-ghcr.io}${REGISTRY_PORT:+:${REGISTRY_PORT}}/fluxibri-base:${TAG}",
    "fluxibri-base:${TAG}"
  ]
}

target "orchestrator" {
  inherits   = ["base"]
  dockerfile = "infra/docker/orchestrator/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY_HOST:-ghcr.io}${REGISTRY_PORT:+:${REGISTRY_PORT}}/fluxibri-orchestrator:${TAG}"]
}

target "worker_small" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_small/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY_HOST:-ghcr.io}${REGISTRY_PORT:+:${REGISTRY_PORT}}/fluxibri-worker_small:${TAG}"]
}

target "worker_big" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_big/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY_HOST:-ghcr.io}${REGISTRY_PORT:+:${REGISTRY_PORT}}/fluxibri-worker_big:${TAG}"]
}
