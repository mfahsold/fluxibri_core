variable "TAG" {
  default = "latest"
}

# Container registry for publishing images. Include the host
# and optional port ("host[:port]"). Can be overridden from
# the environment when needed.
variable "REGISTRY" {
  default = "ghcr.io"
}

variable "CACHE_DIR" {
  default = ".buildx-cache"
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

target "cached" {
  # Use per-target subdirectory to avoid concurrent writes to the same cache
  cache-from = ["type=local,src=${CACHE_DIR}/{{.target}}"]
  cache-to   = ["type=local,dest=${CACHE_DIR}/{{.target}},mode=max"]
}

target "base" {
  inherits   = ["cached"]
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = ["${REGISTRY}/fluxibri-base:${TAG}"]
}

target "orchestrator" {
  inherits   = ["cached"]
  dockerfile = "infra/docker/go/orchestrator.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-orchestrator:${TAG}"]
}

target "worker_small" {
  inherits   = ["base", "cached"]
  dockerfile = "infra/docker/worker_small/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-worker_small:${TAG}"]
}

target "worker_big" {
  inherits   = ["base", "cached"]
  dockerfile = "infra/docker/worker_big/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-worker_big:${TAG}"]
}

target "context_builder" {
  inherits   = ["base", "cached"]
  dockerfile = "infra/docker/context_builder/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-context_builder:${TAG}"]
}

target "energy_manager" {
  inherits   = ["base", "cached"]
  dockerfile = "infra/docker/energy_manager/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-energy_manager:${TAG}"]
}
