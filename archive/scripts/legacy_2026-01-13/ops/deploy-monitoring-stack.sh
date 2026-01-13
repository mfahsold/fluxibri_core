#!/bin/bash
# Full Stack Deployment - Day 1: Monitoring Stack
# See: FULL_STACK_DEPLOYMENT_PLAN.md

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check prerequisites
log_info "Checking prerequisites..."

if ! command -v kubectl &> /dev/null; then
    log_error "kubectl not found. Please install kubectl."
    exit 1
fi

if ! command -v helm &> /dev/null; then
    log_error "helm not found. Please install Helm 3."
    exit 1
fi

if ! kubectl cluster-info &> /dev/null; then
    log_error "Cannot connect to Kubernetes cluster. Check kubeconfig."
    exit 1
fi

log_info "Prerequisites OK"

# Step 1: Create monitoring namespace
log_info "Creating monitoring namespace..."
if kubectl get namespace monitoring &> /dev/null; then
    log_warn "Namespace 'monitoring' already exists, skipping creation"
else
    kubectl create namespace monitoring
    log_info "Namespace 'monitoring' created"
fi

# Step 2: Add Prometheus Helm repo
log_info "Adding Prometheus Helm repository..."
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update

# Step 3: Install Prometheus Operator + Stack
log_info "Installing Prometheus Operator (this may take 5-10 minutes)..."

helm upgrade --install prometheus-operator prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --set prometheus.prometheusSpec.retention=15d \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.storageClassName=local-path \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.resources.requests.storage=50Gi \
  --set prometheus.prometheusSpec.resources.requests.cpu=1 \
  --set prometheus.prometheusSpec.resources.requests.memory=2Gi \
  --set prometheus.prometheusSpec.resources.limits.cpu=2 \
  --set prometheus.prometheusSpec.resources.limits.memory=4Gi \
  --set grafana.persistence.enabled=true \
  --set grafana.persistence.storageClassName=local-path \
  --set grafana.persistence.size=10Gi \
  --set grafana.resources.requests.cpu=500m \
  --set grafana.resources.requests.memory=1Gi \
  --set grafana.resources.limits.cpu=1 \
  --set grafana.resources.limits.memory=2Gi \
  --wait --timeout 15m

log_info "Prometheus Operator installed"

# Step 4: Verify CRDs
log_info "Verifying ServiceMonitor CRDs..."
if kubectl get crd servicemonitors.monitoring.coreos.com &> /dev/null; then
    log_info "✅ ServiceMonitor CRD available"
else
    log_error "ServiceMonitor CRD not found. Check Prometheus Operator installation."
    exit 1
fi

# Step 5: Wait for pods to be ready
log_info "Waiting for Prometheus and Grafana pods..."
kubectl wait --for=condition=ready pod \
  -l app.kubernetes.io/name=prometheus \
  -n monitoring \
  --timeout=300s

kubectl wait --for=condition=ready pod \
  -l app.kubernetes.io/name=grafana \
  -n monitoring \
  --timeout=300s

log_info "Prometheus and Grafana pods ready"

# Step 6: Deploy Kepler
log_info "Deploying Kepler energy monitoring..."
if kubectl get namespace kepler &> /dev/null; then
    log_warn "Namespace 'kepler' already exists"
else
    kubectl create namespace kepler
fi

if [ -d "deploy/k3s/kepler" ]; then
    kubectl apply -k deploy/k3s/kepler/
    log_info "Kepler deployed via Kustomize"
else
    log_warn "deploy/k3s/kepler/ not found, skipping Kepler deployment"
fi

# Step 7: Wait for Kepler DaemonSet
if kubectl get daemonset -n kepler kepler &> /dev/null; then
    log_info "Waiting for Kepler DaemonSet to be ready..."
    kubectl rollout status daemonset/kepler -n kepler --timeout=300s
    log_info "Kepler DaemonSet ready on all nodes"
else
    log_warn "Kepler DaemonSet not found, skipping readiness check"
fi

# Step 8: Get Grafana credentials
log_info "Retrieving Grafana admin password..."
GRAFANA_PASSWORD=$(kubectl get secret -n monitoring prometheus-operator-grafana \
  -o jsonpath="{.data.admin-password}" | base64 --decode)

log_info "=========================================="
log_info "Monitoring Stack Deployment Complete!"
log_info "=========================================="
log_info ""
log_info "Prometheus:"
log_info "  kubectl port-forward -n monitoring svc/prometheus-operator-kube-prom-prometheus 9090:9090"
log_info "  Then visit: http://localhost:9090"
log_info ""
log_info "Grafana:"
log_info "  kubectl port-forward -n monitoring svc/prometheus-operator-grafana 3000:80"
log_info "  Then visit: http://localhost:3000"
log_info "  Username: admin"
log_info "  Password: ${GRAFANA_PASSWORD}"
log_info ""
log_info "Kepler Metrics:"
log_info "  kubectl port-forward -n kepler daemonset/kepler 8888:8888"
log_info "  Then visit: http://localhost:8888/metrics"
log_info ""
log_info "Next Steps:"
log_info "  1. Import custom Grafana dashboards (deploy/grafana/dashboards/)"
log_info "  2. Verify Kepler energy metrics visible in Grafana"
log_info "  3. Proceed to Day 2: Exo inference deployment"
log_info "     (See FULL_STACK_DEPLOYMENT_PLAN.md Phase 2)"
log_info ""
log_info "Validation:"
log_info "  kubectl get pods -n monitoring"
log_info "  kubectl get pods -n kepler"
log_info "  kubectl get crd | grep monitoring.coreos.com"
log_info "=========================================="
