#!/usr/bin/env bash
set -euo pipefail

# Deploy a simple energy_manager Deployment and Service to the cluster
# Usage: scripts/ops/deploy-energy-manager.sh --image REGISTRY/fluxibri-energy_manager:TAG --namespace energy --replicas 1 --dry-run

IMAGE="${1:-${REGISTRY_IP:-registry.registry.svc.cluster.local:5000}/fluxibri-energy_manager:latest}"
NAMESPACE="${2:-energy}"
REPLICAS=${3:-1}
DRY_RUN=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --image) IMAGE="$2"; shift 2 ;;
    --namespace) NAMESPACE="$2"; shift 2 ;;
    --replicas) REPLICAS="$2"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --help) echo "Usage: $0 [--image IMAGE] [--namespace NAMESPACE] [--replicas N] [--dry-run]"; exit 0 ;;
    *) shift ;;
  esac
done

echo "Deploying energy_manager image: $IMAGE -> namespace: $NAMESPACE (replicas: $REPLICAS)"

DEPLOY_YAML=$(cat <<YAML
apiVersion: apps/v1
kind: Deployment
metadata:
  name: energy-manager
  labels:
    app: energy-manager
spec:
  replicas: ${REPLICAS}
  selector:
    matchLabels:
      app: energy-manager
  template:
    metadata:
      labels:
        app: energy-manager
    spec:
      serviceAccountName: ci-runner
      containers:
        - name: energy-manager
          image: ${IMAGE}
          env:
            - name: REDIS_URL
              value: "redis://redis:6379/0"
            - name: ENERGY_MANAGER_GRPC_PORT
              value: "9101"
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              cpu: 500m
              memory: 512Mi
---
apiVersion: v1
kind: Service
metadata:
  name: energy-manager
spec:
  selector:
    app: energy-manager
  ports:
    - protocol: TCP
      port: 9101
      targetPort: 9101
YAML
)

if [[ $DRY_RUN -eq 1 ]]; then
  echo "$DEPLOY_YAML"
  exit 0
fi

# Create namespace if needed
if ! kubectl get ns "$NAMESPACE" >/dev/null 2>&1; then
  kubectl create ns "$NAMESPACE"
fi

echo "$DEPLOY_YAML" | kubectl -n "$NAMESPACE" apply -f -

# Wait for rollout
kubectl -n "$NAMESPACE" rollout status deploy/energy-manager --timeout=120s

echo "energy-manager deployed to namespace $NAMESPACE"
