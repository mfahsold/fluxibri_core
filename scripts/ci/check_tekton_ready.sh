#!/usr/bin/env bash
set -euo pipefail

NAMESPACE=${1:-ci}
TIMEOUT=${2:-60}
REQUIRED_TASKS=(test-and-lint build-and-push-kaniko deploy-kubectl smoke-test github-status check-registry-literals)
REQUIRED_PIPELINE=build-push-deploy-pipeline

echo "Checking Tekton controller availability..."
kubectl -n tekton-pipelines get deployment tekton-pipelines-controller >/dev/null 2>&1 || { echo "tekton-pipelines-controller deployment not found in namespace tekton-pipelines"; exit 2; }
kubectl -n tekton-pipelines wait --for=condition=Available deployment/tekton-pipelines-controller --timeout=${TIMEOUT}s >/dev/null || { echo "tekton-pipelines-controller did not become Available within ${TIMEOUT}s"; exit 2; }

echo "Checking required Tasks in namespace '${NAMESPACE}'..."
MISSING=0
for t in "${REQUIRED_TASKS[@]}"; do
  if ! kubectl -n "${NAMESPACE}" get task "$t" >/dev/null 2>&1; then
    echo "- Missing Task: $t"
    MISSING=1
  fi
done

if ! kubectl -n "${NAMESPACE}" get pipeline "${REQUIRED_PIPELINE}" >/dev/null 2>&1; then
  echo "- Missing Pipeline: ${REQUIRED_PIPELINE}"
  MISSING=1
fi

if [ "$MISSING" -ne 0 ]; then
  echo "One or more required Tekton resources are missing in namespace '${NAMESPACE}'."
  echo "Ensure the YAMLs in deploy/ci/tekton/tasks/ and deploy/ci/tekton/pipelines/ are applied before enabling webhooks."
  exit 3
fi

# Optional: check EventListener readiness (some distros name the deployment 'el-<name>')
ELS=(github-listener github-build-listener)
for el in "${ELS[@]}"; do
  # Try deployment name as-is
  if kubectl -n "${NAMESPACE}" get deployment "${el}" >/dev/null 2>&1; then
    deploy_name="$el"
  elif kubectl -n "${NAMESPACE}" get deployment "el-${el}" >/dev/null 2>&1; then
    deploy_name="el-${el}"
  else
    # Try label-based lookup
    deploy_name=$(kubectl -n "${NAMESPACE}" get deployment -l eventlistener="${el}" -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
  fi

  if [ -z "${deploy_name}" ]; then
    echo "- EventListener deployment '${el}' not found in namespace ${NAMESPACE}"
    MISSING=1
  else
    kubectl -n "${NAMESPACE}" rollout status deployment/${deploy_name} --timeout=${TIMEOUT}s >/dev/null || { echo "EventListener ${deploy_name} not Ready"; MISSING=1; }
  fi
done

if [ "$MISSING" -ne 0 ]; then
  echo "EventListener(s) or Tasks/Pipeline are not ready. Fix and re-run this script."
  exit 4
fi

echo "Tekton readiness check passed: controller, tasks, pipeline and eventlisteners present and ready." 
exit 0
