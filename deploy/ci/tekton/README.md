Tekton CI integration for Fluxibri

This folder contains manifests and helper scripts to install Tekton Pipelines and wire a basic CI namespace with a minimal ServiceAccount and RBAC.

Quick install (requires cluster-admin privileges to install Tekton):

1. Install Tekton Pipelines (CRDs & controller):

   kubectl apply -f https://storage.googleapis.com/tekton-releases/pipeline/latest/release.yaml

2. Create the CI namespace and RBAC (this repository contains the manifests):

   kubectl apply -f deploy/ci/tekton/rbac/namespace-ci.yaml
   kubectl apply -f deploy/ci/tekton/rbac/ci-runner-serviceaccount.yaml
   kubectl apply -f deploy/ci/tekton/rbac/ci-runner-role.yaml
   kubectl apply -f deploy/ci/tekton/rbac/ci-runner-rolebinding.yaml

3. Create a registry secret (if you need private registry access):

   # Create dockerconfig secret
   kubectl apply -f deploy/ci/tekton/rbac/registry-secret-template.yaml

   # Optionally, create a SealedSecret or reference Vault per your infra policy.

4. Deploy the Task and Pipeline and run the example PipelineRun:

   kubectl -n ci apply -f deploy/ci/tekton/tasks/check-registry-literals-task.yaml
   kubectl -n ci apply -f deploy/ci/tekton/k8s-canary-pipeline.yaml
   kubectl -n ci apply -f deploy/ci/tekton/pipelineruns/k8s-canary-pipelinerun-example.yaml

Notes & Security:
- The `ci-runner` Role grants permissions to create/list resources in the `ci` namespace; review and tighten as needed.
- For production deployments prefer to use SealedSecrets and narrow Role rules.
- If you prefer a different namespace, change the `namespace` field in the manifests and the install script.

If you want, I can apply these manifests to the cluster for you — I only need RBAC/cluster access. Otherwise, you can apply them manually or share a kubeconfig and I’ll run the installer script.
