variable "TAG" {
  default = "latest"
}

# Container registry host and optional port. These are also
# read from the environment so builds can be redirected to
# another registry without editing this file.
variable "REGISTRY_HOST" {
  default = "ghcr.io"
}

variable "REGISTRY_PORT" {
  default = ""
}

locals {
  # Helper for registry host with optional port
  registry = "${REGISTRY_HOST}${REGISTRY_PORT != "" ? ":${REGISTRY_PORT}" : ""}"
}

group "default" {
  targets = ["base", "orchestrator", "worker_small", "worker_big"]
}

target "base" {
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = [
    "${local.registry}/fluxibri-base:${TAG}",
    "fluxibri-base:${TAG}"
  ]
}

target "orchestrator" {
  inherits   = ["base"]
  dockerfile = "infra/docker/orchestrator/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${local.registry}/fluxibri-orchestrator:${TAG}"]
}

target "worker_small" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_small/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${local.registry}/fluxibri-worker_small:${TAG}"]
}

target "worker_big" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_big/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${local.registry}/fluxibri-worker_big:${TAG}"]
}
