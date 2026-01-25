variable "REGISTRY" {
  default = "registry.registry.svc.cluster.local:5000"
}

variable "NAMESPACE" {
  default = "fluxibri"
}

variable "VERSION" {
  default = "latest"
}

// NOTE: Override platforms via CLI: --set *.platform=linux/amd64,linux/arm64

target "common" {
  context    = "."
  output     = ["type=registry"]
  platforms  = ["linux/amd64", "linux/arm64"]
  pull       = true
}

target "mcp-filesystem" {
  inherits   = ["common"]
  dockerfile = "deploy/k3s/core/mcp-servers/Dockerfile.filesystem"
  tags = [
    "${REGISTRY}/${NAMESPACE}/mcp-filesystem:${VERSION}",
    "${REGISTRY}/${NAMESPACE}/mcp-filesystem:latest",
  ]
}

target "mcp-fetch" {
  inherits   = ["common"]
  dockerfile = "deploy/k3s/core/mcp-servers/Dockerfile.fetch"
  tags = [
    "${REGISTRY}/${NAMESPACE}/mcp-fetch:${VERSION}",
    "${REGISTRY}/${NAMESPACE}/mcp-fetch:latest",
  ]
}

target "mcp-git" {
  inherits   = ["common"]
  dockerfile = "deploy/k3s/core/mcp-servers/Dockerfile.git"
  tags = [
    "${REGISTRY}/${NAMESPACE}/mcp-git:${VERSION}",
    "${REGISTRY}/${NAMESPACE}/mcp-git:latest",
  ]
}

target "mcp-searxng" {
  inherits   = ["common"]
  dockerfile = "deploy/k3s/core/mcp-servers/Dockerfile.searxng"
  tags = [
    "${REGISTRY}/${NAMESPACE}/mcp-searxng:${VERSION}",
    "${REGISTRY}/${NAMESPACE}/mcp-searxng:latest",
  ]
}

group "default" {
  targets = [
    "mcp-filesystem",
    "mcp-fetch",
    "mcp-git",
    "mcp-searxng",
  ]
}
