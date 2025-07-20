variable "TAG" {
  default = "latest"
}

# Container registry for publishing images. Include the host
# and optional port ("host[:port]"). Can be overridden from
# the environment when needed.
variable "REGISTRY" {
  # Use a local registry by default for offline development
  default = "localhost:5000"
}

variable "CACHE_DIR" {
  default = ".buildx-cache"
}

variable "CACHE_REGISTRY" {
  # optional registry for BuildKit caches
  default = ""
}

variable "CACHE_TAG" {
  default = "cache"
}

variable "BUILDX_BAKE_ENTITLEMENTS_FS" {
  default = ""
}

group "default" {
  targets = [
    "base",
    "llama-build",
    "orchestrator",
    "api_server",
    "webui",
    "worker_small",
    "worker_big",
    "context_builder",
    "energy_manager"
  ]
}


target "base" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/base"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/base,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = ["${REGISTRY}/fluxibri-base:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "llama-build" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/llama-build"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/llama-build,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/llama_build/Dockerfile"
  context    = "."
  platforms  = ["linux/amd64", "linux/arm64"]
  output     = ["type=cacheonly"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "orchestrator" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/orchestrator"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/orchestrator,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/go/orchestrator.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-orchestrator:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "worker_small" {
  inherits   = ["base"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/worker_small"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/worker_small,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/worker_small/Dockerfile"
  context    = "."
  contexts   = { base = "target:base", llama-build = "target:llama-build" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-worker_small:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "worker_big" {
  inherits   = ["base"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/worker_big"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/worker_big,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/worker_big/Dockerfile"
  context    = "."
  contexts   = { base = "target:base", llama-build = "target:llama-build" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-worker_big:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "context_builder" {
  inherits   = ["base"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/context_builder"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/context_builder,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/context_builder/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-context_builder:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "energy_manager" {
  inherits   = ["base"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/energy_manager"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/energy_manager,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/energy_manager/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-energy_manager:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "api_server" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/api_server"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/api_server,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/go/api_server.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-api_server:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}

target "webui" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/webui"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    ["type=local,dest=${CACHE_DIR}/webui,mode=max"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max"] : []
  )
  dockerfile = "infra/docker/go/webui.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-webui:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
}
