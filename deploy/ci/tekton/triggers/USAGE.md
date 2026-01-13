Tekton Triggers: Pipeline & Tasks Usage

This short doc supplements the README with Pipeline and Task usage for the push→build→deploy flow.

Pipeline & Tasks (build → push → deploy)

We include a sample Pipeline (`build-push-deploy-pipeline`) and Tasks (`build-and-push-kaniko`, `deploy-kubectl`, `smoke-test`, `github-status`) under `deploy/ci/tekton/`.

Kanonischer Ablauf (Kurz):

1. Secrets anlegen (Namespace `ci`):
   - `kaniko-secret` (Docker credentials):
     kubectl -n ci create secret generic kaniko-secret --from-file=.dockerconfigjson=$HOME/.docker/config.json --type=kubernetes.io/dockerconfigjson
   - `github-token` (Status/Checks):
     kubectl -n ci create secret generic github-token --from-literal=GITHUB_TOKEN='<your-token>'
   - `github-webhook-secret` (HMAC for GitHub webhook):
     export WEBHOOK_SECRET="$(openssl rand -hex 20)"
     kubectl -n ci create secret generic github-webhook-secret --from-literal=secret="$WEBHOOK_SECRET"

2. Artefakte anwenden (Tasks, Pipeline, Triggers):
   kubectl -n ci apply -f deploy/ci/tekton/tasks/
   kubectl -n ci apply -f deploy/ci/tekton/pipelines/
   kubectl -n ci apply -f deploy/ci/tekton/triggers/

3. Unbedingt verifizieren (vor Aktivierung Webhook):
   ./scripts/ci/check_tekton_ready.sh ci 60

   # Prüft: Tekton controller, erforderliche Tasks, Pipeline und EventListener

4. Webhook konfigurieren (GitHub → EventListener URL) und den Secret-HMAC verwenden.

5. Smoke-Test ausführen:
   ./deploy/ci/tekton/scripts/run_smoke_test.sh --secret "$WEBHOOK_SECRET" --url '<EVENT_LISTENER_URL>'

Hinweis: Für Produktion unbedingt SealedSecrets/ExternalSecrets verwenden. Abweichende Deployments gibt es nur in Ausnahmefällen (siehe `docs/7_archive/`).

