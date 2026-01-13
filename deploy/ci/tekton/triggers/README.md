# Tekton Triggers (GitHub webhook)

This directory contains Tekton Trigger manifests for receiving GitHub webhooks and creating PipelineRuns in the `ci` namespace.

Files:
- `github-webhook-secret.yaml` — Secret storing HMAC webhook secret (base64 `secret` key).
- `trigger-binding.yaml` — Maps GitHub event fields to Trigger params (repo, commit, ref).
- `trigger-template.yaml` — Template that creates a `PipelineRun` for `k8s-canary`.
- `eventlistener.yaml` — EventListener which validates GitHub signatures and triggers the template.

Install:
1. Create webhook secret (base64):

   export WEBHOOK_SECRET="$(openssl rand -hex 20)"
   echo -n "$WEBHOOK_SECRET" | base64 -w0

   Replace `REPLACE_WITH_BASE64_SECRET` in `github-webhook-secret.yaml` or create the secret directly:

   kubectl -n ci create secret generic github-webhook-secret --from-literal=secret="$WEBHOOK_SECRET"

2. Apply the Trigger resources:

   kubectl apply -f deploy/ci/tekton/triggers/

3. Expose EventListener to GitHub (example with port-forward for testing):

   kubectl -n ci port-forward svc/el-github-listener 8080:8080

   Then configure your GitHub webhook to point to `http://<your-host>:8080/` with content-type `application/json` and the secret set to the raw (non-base64) `WEBHOOK_SECRET` value.

Notes:
- The EventListener uses the `github` interceptor to verify signatures; it expects the secret under key `secret` in the `github-webhook-secret` Secret (base64 encoded in YAML, or created via `kubectl create secret generic`).
- The `PipelineRun` created by the template mounts the existing `git-deploy-key` secret into the `ssh` workspace so Tasks can clone private repos.
- Consider replacing the webhook secret with a GitHub App for production (recommended for org-level integration).
- To report status back to GitHub (checks API) you'll need a GitHub token; implement a final Task using `github-set-status` and provide a `github-token` secret (not included here).
