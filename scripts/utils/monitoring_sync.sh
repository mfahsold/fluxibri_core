#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$ROOT_DIR"

if [[ ! -f .env ]]; then
  echo "[monitoring_sync] Missing .env in repo root" >&2
  exit 1
fi

set -a
source .env
if [[ -f .env.local ]]; then
  source .env.local
fi

: "${FLUXIBRI_MON_ALERTMANAGER_ENABLED:=false}"
: "${FLUXIBRI_MON_KSM_ENABLED:=true}"
: "${FLUXIBRI_MON_NODE_EXPORTER_ENABLED:=true}"
: "${FLUXIBRI_MON_OPERATOR_TLS_ENABLED:=false}"
: "${FLUXIBRI_MON_OPERATOR_WEBHOOKS_ENABLED:=false}"
: "${FLUXIBRI_MON_OPERATOR_KUBELET_SERVICE_ENABLED:=true}"
: "${FLUXIBRI_MON_PROM_RETENTION:=15d}"
: "${FLUXIBRI_MON_PROM_SCRAPE_INTERVAL:=30s}"
: "${FLUXIBRI_MON_PROM_EVAL_INTERVAL:=30s}"
: "${FLUXIBRI_MON_PROM_SVC_SELECTOR_NIL:=false}"
: "${FLUXIBRI_MON_PROM_POD_SELECTOR_NIL:=false}"
: "${FLUXIBRI_MON_PROM_RULE_SELECTOR_NIL:=false}"
: "${FLUXIBRI_MON_PROM_NODE_HOSTNAME:=codeai-fluxibriserver}"
: "${FLUXIBRI_MON_PROM_STORAGE_CLASS:=local-path}"
: "${FLUXIBRI_MON_PROM_STORAGE_SIZE:=20Gi}"
: "${FLUXIBRI_MON_KUBE_ETCD_ENABLED:=false}"
: "${FLUXIBRI_MON_KUBE_CM_ENABLED:=false}"
: "${FLUXIBRI_MON_KUBE_SCHEDULER_ENABLED:=false}"
: "${FLUXIBRI_MON_KUBE_PROXY_ENABLED:=false}"
: "${FLUXIBRI_MON_GRAFANA_ENABLED:=true}"
: "${FLUXIBRI_MON_GRAFANA_DEFAULT_DASH_ENABLED:=false}"
: "${FLUXIBRI_MON_GRAFANA_ADMIN_USER:=admin}"
: "${FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD:?Set FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD in .env or .env.local}"
: "${FLUXIBRI_MON_GRAFANA_SERVICE_TYPE:=ClusterIP}"
: "${FLUXIBRI_MON_GRAFANA_SERVICE_PORT:=80}"
: "${FLUXIBRI_MON_GRAFANA_SERVICE_NODEPORT:=}"
: "${FLUXIBRI_MON_GRAFANA_INGRESS_ENABLED:=false}"
: "${FLUXIBRI_MON_PROM_DS_NAME:=Fluxibri Prometheus}"
: "${FLUXIBRI_MON_PROM_DS_UID:=fluxibri-prom}"
: "${FLUXIBRI_MON_PROM_DS_URL:=http://prometheus-operated.monitoring.svc.cluster.local:9090}"
: "${FLUXIBRI_MON_PROM_DS_IS_DEFAULT:=true}"
: "${FLUXIBRI_MON_PROM_DS_EDITABLE:=false}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DASH_ENABLED:=true}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DASH_FOLDER:=Fluxibri}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DASH_LABEL:=grafana_dashboard}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DASH_LABEL_VALUE:=fluxibri}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DS_ENABLED:=true}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DS_LABEL:=grafana_datasource}"
: "${FLUXIBRI_MON_GRAFANA_SIDECAR_DS_LABEL_VALUE:=fluxibri}"

set +a

VALUES_TEMPLATE="deploy/k3s/core/monitoring/values.tmpl.yaml"
RENDER_DIR="${TMPDIR:-/tmp}/fluxibri-monitoring"
VALUES_RENDERED="$RENDER_DIR/values.yaml"
mkdir -p "$RENDER_DIR"

envsubst < "$VALUES_TEMPLATE" > "$VALUES_RENDERED"

HELM_RELEASE="monitoring"
HELM_CHART="prometheus-community/kube-prometheus-stack"
HELM_NAMESPACE="monitoring"

helm upgrade --install "$HELM_RELEASE" "$HELM_CHART" \
  --namespace "$HELM_NAMESPACE" --create-namespace \
  -f "$VALUES_RENDERED" "$@"

kubectl kustomize deploy/k3s/core/monitoring/ --load-restrictor=LoadRestrictionsNone | kubectl apply -f -

echo "[monitoring_sync] Monitoring stack reconciled successfully."
