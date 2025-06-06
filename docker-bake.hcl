variable "TAG" {
  default = "latest"
}

group "default" {
  targets = ["orchestrator", "worker_small", "worker_big"]
}

target "base" {
  context    = "."
  dockerfile = "infra/docker/base/Dockerfile"
  platforms  = ["linux/amd64", "linux/arm64"]
  tags       = ["ghcr.io/org/fluxibri-base:${TAG}"]
}

target "orchestrator" {
  inherits   = ["base"]
  dockerfile = "infra/docker/orchestrator/Dockerfile"
  context    = "."
  tags       = ["ghcr.io/org/orchestrator:${TAG}"]
}

target "worker_small" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_small/Dockerfile"
  context    = "."
  tags       = ["ghcr.io/org/worker_small:${TAG}"]
}

target "worker_big" {
  inherits   = ["base"]
  dockerfile = "infra/docker/worker_big/Dockerfile"
  context    = "."
  tags       = ["ghcr.io/org/worker_big:${TAG}"]
}
