# Tekton Triggers (GitHub webhook)

This directory contains Tekton Trigger manifests for receiving GitHub webhooks and creating PipelineRuns in the `ci` namespace.

Files:

- `github-webhook-secret.yaml` — Secret storing HMAC webhook secret (base64 `secret` key).
- `trigger-binding.yaml` — Maps GitHub event fields to Trigger params (repo, commit, ref).
- `trigger-template.yaml` — Template that creates a `PipelineRun` for `k8s-canary`.
- `eventlistener.yaml` — EventListener which validates GitHub signatures and triggers the template.

Kanonischer Installations- und Deploy-Weg:

Folge exakt dem kanonischen Ablauf in `deploy/ci/tekton/triggers/USAGE.md` — dort sind alle Schritte kompakt und verbindlich dokumentiert (Secrets, Apply, Verifikation mit `./scripts/ci/check_tekton_ready.sh`, Webhook-Konfiguration und Smoke-Tests).

Hinweis: Andere, abweichende Installationsanweisungen existieren nur in `docs/7_archive/` und dürfen **nur in Ausnahmefällen** verwendet werden.

Notes:

- The EventListener uses the `github` interceptor to verify signatures; it expects the secret under key `secret` in the `github-webhook-secret` Secret (base64 encoded in YAML, or created via `kubectl create secret generic`).
- The `PipelineRun` created by the template mounts the existing `git-deploy-key` secret into the `ssh` workspace so Tasks can clone private repos.
- Consider replacing the webhook secret with a GitHub App for production (recommended for org-level integration).
- To report status back to GitHub (checks API) you'll need a GitHub token; implement a final Task using `github-set-status` and provide a `github-token` secret (not included here).
