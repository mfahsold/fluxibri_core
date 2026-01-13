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

variable "CACHE_LOCAL" {
  # enable writing local caches when set to "1"
  default = "0"
}

variable "PROVENANCE" {
  # disable provenance/attestations by default for faster dev builds
  default = "false"
}

variable "EMBED_GRPC_ADDR" {
  # gRPC embedder address for build tag detection
  default = ""
}

group "default" {
  targets = [
    "base",
    # ARCHIVED (October 2025): CGO workers replaced by HTTP backends (LocalAI/Ollama)
    # "llama-build",     # Only needed for CGO worker builds (not HTTP-only mode)
    # "worker_small",    # Archived: See scripts/archive/deprecated_2025_10_21/cgo_workers/
    # "worker_micro",    # Archived: TinyLlama via Ollama
    # "worker_big",      # Archived: Mistral 7B via LocalAI
    "orchestrator",
    "api_server",
    "retriever",
    "latentreasoner",
    "embed_server",
    "context_builder",
    "energy_manager",
    "mcp_gateway"
  ]
}

 

target "worker_common" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker-base.dockerfile"
  context    = "."
  contexts   = { base = "target:base", llama-build = "target:llama-build" }
  args       = {
    ENABLE_GPU             = "false"
    EXTRA_RUNTIME_PACKAGES = ""
  }
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance   = PROVENANCE == "true"
}



target "base" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/base"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-base:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/base,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-base:${CACHE_TAG},mode=min"] : []
  )
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = ["${REGISTRY}/fluxibri-base:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "llama-build" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/llama-build"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-llama_build:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/llama-build,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-llama_build:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/llama_build/Dockerfile"
  context    = "."
  platforms  = ["linux/amd64", "linux/arm64"]
  # Provide cache/artifacts for other bake targets without publishing an image
  # (targets use contexts = { llama-build = "target:llama-build" }).
  output     = ["type=cacheonly"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "orchestrator" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/orchestrator"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-orchestrator:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/orchestrator,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-orchestrator:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/go/orchestrator.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-orchestrator:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "worker_small" {
  inherits   = ["worker_common"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/worker_small"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-worker_small:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/worker_small,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-worker_small:${CACHE_TAG},mode=min"] : []
  )
  args = merge(
    {
      ENABLE_GPU             = "true"
      EXTRA_RUNTIME_PACKAGES = ""
    },
    { WORKER_CMD = "worker_small" }
  )
  tags       = ["${REGISTRY}/fluxibri-worker_small:${TAG}"]
}

target "worker_micro" {
  inherits   = ["worker_common"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/worker_micro"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-worker_micro:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/worker_micro,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-worker_micro:${CACHE_TAG},mode=min"] : []
  )
  args = merge(
    {
      ENABLE_GPU             = "true"
      EXTRA_RUNTIME_PACKAGES = ""
    },
    { WORKER_CMD = "worker_micro" }
  )
  tags       = ["${REGISTRY}/fluxibri-worker_micro:${TAG}"]
}

target "worker_big" {
  inherits   = ["worker_common"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/worker_big"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-worker_big:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/worker_big,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-worker_big:${CACHE_TAG},mode=min"] : []
  )
  args = merge(
    {
      ENABLE_GPU             = "true"
      EXTRA_RUNTIME_PACKAGES = ""
    },
    { WORKER_CMD = "worker_big" }
  )
  tags       = ["${REGISTRY}/fluxibri-worker_big:${TAG}"]
}

target "context_builder" {
  inherits   = ["base"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/context_builder"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-context_builder:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/context_builder,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-context_builder:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/context_builder/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-context_builder:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "energy_manager" {
  inherits   = ["base"]
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/energy_manager"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-energy_manager:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/energy_manager,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-energy_manager:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/energy_manager/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = { BASE_IMAGE = "base" }
  tags       = ["${REGISTRY}/fluxibri-energy_manager:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "energy_manager_stub" {
  inherits   = ["base"]
  dockerfile = "infra/docker/energy_manager_dummy/Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-energy_manager:${TAG}"]
  platforms  = ["linux/amd64","linux/arm64"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "api_server" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/api_server"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-api_server:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/api_server,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-api_server:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/go/api_server.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-api_server:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "retriever" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/retriever"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-retriever:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/retriever,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-retriever:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/go/retriever.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-retriever:${TAG}"]
  args       = { EMBED_GRPC_ADDR = "${EMBED_GRPC_ADDR}" }
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "latentreasoner" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/latentreasoner"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-latentreasoner:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/latentreasoner,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-latentreasoner:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/go/latentreasoner.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-latentreasoner:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}

target "embed_server" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/embed_server"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-embed_server:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/embed_server,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-embed_server:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/embed_server/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }
  args       = {
    # Use base image with pre-installed ONNX Runtime (DRY consolidation)
    BASE_IMAGE = "base"
  }
  tags       = ["${REGISTRY}/fluxibri-embed_server:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
  depends_on = ["base"]
}

target "mcp_gateway" {
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/mcp_gateway"],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-mcp_gateway:${CACHE_TAG}"] : []
  )
  cache-to   = concat(
    CACHE_LOCAL == "1" ? ["type=local,dest=${CACHE_DIR}/mcp_gateway,mode=max"] : [],
    CACHE_REGISTRY != "" ? ["type=registry,ref=${CACHE_REGISTRY}/buildcache-mcp_gateway:${CACHE_TAG},mode=min"] : []
  )
  dockerfile = "infra/docker/go/mcp_gateway.Dockerfile"
  context    = "."
  tags       = ["${REGISTRY}/fluxibri-mcp_gateway:${TAG}"]
  entitlements = BUILDX_BAKE_ENTITLEMENTS_FS == "1" ? ["network.host","security.insecure"] : []
  provenance = PROVENANCE == "true"
}


