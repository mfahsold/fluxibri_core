Tekton Triggers: Pipeline & Tasks Usage

This short doc supplements the README with Pipeline and Task usage for the push→build→deploy flow.

Pipeline & Tasks (build → push → deploy)

We include a sample Pipeline (`build-push-deploy-pipeline`) and Tasks (`build-and-push-kaniko`, `deploy-kubectl`, `smoke-test`, `github-status`) under `deploy/ci/tekton/`.

Canonical deployment (short):

1. Required secrets (namespace `ci`):
   - `ci-kubeconfig` (kubeconfig for deploy task):
     kubectl -n ci create secret generic ci-kubeconfig --from-file=config=$HOME/.kube/config
   - `kaniko-docker-config` (docker credentials for Kaniko):
     kubectl -n ci create secret generic kaniko-docker-config --from-file=.dockerconfigjson=$HOME/.docker/config.json --type=kubernetes.io/dockerconfigjson
   - `github-token` (GitHub API token for status/checks):
     kubectl -n ci create secret generic github-token --from-literal=GITHUB_TOKEN='<your-token>'
   - `github-webhook-secret` (HMAC for GitHub webhook):
     export WEBHOOK_SECRET="$(openssl rand -hex 20)"
     kubectl -n ci create secret generic github-webhook-secret --from-literal=secret="$WEBHOOK_SECRET"

2. Apply artifacts (Tasks, Pipeline, Triggers):
   kubectl -n ci apply -f deploy/ci/tekton/tasks/
   kubectl -n ci apply -f deploy/ci/tekton/pipelines/
   kubectl -n ci apply -f deploy/ci/tekton/triggers/

3. Verify Tekton readiness before enabling webhooks:
   ./scripts/ci/check_tekton_ready.sh ci 60
   # Verifies Tekton controllers, required Tasks, Pipeline and EventListener

4. Configure GitHub webhook (EventListener URL) and set HMAC secret.

5. Smoke test (example):
   ./deploy/ci/tekton/scripts/run_smoke_test.sh http://localhost:8080/ "$WEBHOOK_SECRET"

IMPORTANT: This repository uses a single canonical deployment path described at:
`docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md` (English). Other deployment paths are archived and must be used only in exceptional, documented cases.

