#!/usr/bin/env bash
set -euo pipefail

echo "1/5 Installing Tekton Pipelines (CRDs & controller)..."
kubectl apply -f https://storage.googleapis.com/tekton-releases/pipeline/latest/release.yaml

echo "2/5 Creating namespace 'ci' and RBAC objects..."
kubectl apply -f deploy/ci/tekton/rbac/namespace-ci.yaml
kubectl apply -f deploy/ci/tekton/rbac/ci-runner-serviceaccount.yaml
kubectl apply -f deploy/ci/tekton/rbac/ci-runner-role.yaml
kubectl apply -f deploy/ci/tekton/rbac/ci-runner-rolebinding.yaml

echo "3/5 Create registry secret (if required). See deploy/ci/tekton/rbac/registry-secret-template.yaml"
# user should create secret manually or via sealed secret: kubectl apply -f deploy/ci/tekton/rbac/registry-secret-template.yaml

echo "4/5 Deploy pipeline and tasks into 'ci' namespace"
kubectl -n ci apply -f deploy/ci/tekton/tasks/check-registry-literals-task.yaml
kubectl -n ci apply -f deploy/ci/tekton/k8s-canary-pipeline.yaml
kubectl -n ci apply -f deploy/ci/tekton/pipelineruns/k8s-canary-pipelinerun-example.yaml

echo "5/5 Installation complete. To run the sample PipelineRun:"
echo "  kubectl -n ci get pipelineruns"
echo "  kubectl -n ci logs -l tekton.dev/pipelineRun=k8s-canary-run-example --all-containers"

echo "Notes:"
echo "- If you run Tekton in a different namespace, adjust the -n flags accordingly."
echo "- Ensure the service account 'ci-runner' has an image pull secret named 'registry-credentials' if your Tasks need to pull private images."
echo "- For production, review RBAC rules in deploy/ci/tekton/rbac/*.yaml and scope them as narrowly as possible."
