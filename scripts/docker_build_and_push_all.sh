#!/bin/bash
set -e

REGISTRY="localhost:5000"
TAG="latest"

# Worker Small
docker build -t $REGISTRY/fluxibri-worker_small:$TAG -f infra/docker/worker_small/Dockerfile .
docker push $REGISTRY/fluxibri-worker_small:$TAG

# Worker Micro
docker build -t $REGISTRY/fluxibri-worker_micro:$TAG -f infra/docker/worker_small/Dockerfile .
docker push $REGISTRY/fluxibri-worker_micro:$TAG

# Worker Big
docker build -t $REGISTRY/fluxibri-worker_big:$TAG -f infra/docker/worker_big/Dockerfile .
docker push $REGISTRY/fluxibri-worker_big:$TAG

# Orchestrator
docker build -t $REGISTRY/fluxibri-orchestrator:$TAG -f infra/docker/go/orchestrator.Dockerfile .
docker push $REGISTRY/fluxibri-orchestrator:$TAG

# API Server
docker build -t $REGISTRY/fluxibri-api_server:$TAG -f infra/docker/go/api_server.Dockerfile .
docker push $REGISTRY/fluxibri-api_server:$TAG

# Retriever
docker build -t $REGISTRY/fluxibri-retriever:$TAG -f infra/docker/go/retriever.Dockerfile .
docker push $REGISTRY/fluxibri-retriever:$TAG

# Context Builder
docker build -t $REGISTRY/fluxibri-context_builder:$TAG -f infra/docker/go/context_builder.Dockerfile .
docker push $REGISTRY/fluxibri-context_builder:$TAG

# Energy Manager
docker build -t $REGISTRY/fluxibri-energy_manager:$TAG -f infra/docker/go/energy_manager.Dockerfile .
docker push $REGISTRY/fluxibri-energy_manager:$TAG
