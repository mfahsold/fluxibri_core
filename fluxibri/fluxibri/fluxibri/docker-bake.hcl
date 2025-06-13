variable "TAG" {
  default = "latest"
}

# Container registry for publishing images. Include the host
# and optional port ("host[:port]"). Can be overridden from
# the environment when needed.
variable "REGISTRY" {
  default = "ghcr.io"
}

group "default" {
  targets = [
    "base",
    "orchestrator",
    "worker_small",
    "worker_big",
    "context_builder",
    "energy_manager"
  ]
}

target "base" {
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = [
    "${REGISTRY}/fluxibri-base:${TAG}",
    "fluxibri-base:${TAG}"
  ]
}

target "orchestrator" {
  dockerfile = "infra/docker/go/orchestrator.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-orchestrator:${TAG}"]
}

target "worker_small" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_small/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-worker_small:${TAG}"]
}

target "worker_big" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_big/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-worker_big:${TAG}"]
}

target "context_builder" {
  inherits   = ["base"]
  dockerfile = "infra/docker/context_builder/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-context_builder:${TAG}"]
}

target "energy_manager" {
  inherits   = ["base"]
  dockerfile = "infra/docker/energy_manager/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-energy_manager:${TAG}"]
}
