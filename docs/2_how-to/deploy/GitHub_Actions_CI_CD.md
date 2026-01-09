---
title: "GitHub Actions → Cluster CI/CD Pipeline"
summary: "Automated build, test, and deployment pipeline using GitHub Actions + distributed buildkit"
updated: 2026-01-05
---

# GitHub Actions CI/CD Pipeline

**Objective:** Automated workflow that builds multi-arch images and deploys to Fluxibri cluster on every Git push

---

## Architecture

```
GitHub Push
    ↓
GitHub Actions Workflow
    ├─ 1. Run tests (unit, integration)
    ├─ 2. Build multi-arch image (via buildkit)
    ├─ 3. Push to registry (192.168.1.12:5000)
    └─ 4. Deploy to cluster (kubectl apply)
    
Result: Production deployment in 5-10 minutes
```

---

## Setup

### Step 1: GitHub Secrets

Add to GitHub repository settings (`Settings → Secrets and variables → Actions`):

```
KUBECONFIG_B64       - Base64-encoded kubeconfig file
REGISTRY_URL         - 192.168.1.12:5000
BUILDKIT_HOST        - tcp://192.168.1.12:1234
```

Generate secrets:

```bash
# Encode kubeconfig
base64 -w0 ~/.kube/config > /tmp/kubeconfig.b64

# Create KUBECONFIG_B64 secret from output
cat /tmp/kubeconfig.b64 | xclip -selection clipboard
```

### Step 2: Workflow File

Create `.github/workflows/build-deploy.yml`:

```yaml
name: Build & Deploy to Fluxibri

on:
  push:
    branches:
      - main
    paths:
      - 'cmd/myapp/**'
      - 'pkg/**'
      - 'Dockerfile'
      - 'deploy/k3s/apps/myapp/**'
      - '.github/workflows/build-deploy.yml'

env:
  REGISTRY: 192.168.1.12:5000
  IMAGE_NAME: myapp

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
    - uses: actions/checkout@v4
    
    - uses: actions/setup-go@v4
      with:
        go-version: '1.23'
    
    - name: Run tests
      run: |
        go test -v -race -coverprofile=coverage.out ./...
    
    - name: Upload coverage
      uses: actions/upload-artifact@v3
      with:
        name: coverage
        path: coverage.out

  build:
    needs: test
    runs-on: ubuntu-latest
    
    steps:
    - uses: actions/checkout@v4
    
    # Setup buildx with remote driver
    - uses: docker/setup-buildx-action@v3
      with:
        driver: remote
        endpoint: tcp://192.168.1.12:1234
        buildkitd-flags: --allow-insecure-entitlement security.insecure
    
    # Build multi-arch image
    - name: Build and push multi-arch image
      uses: docker/build-push-action@v5
      with:
        context: .
        file: ./Dockerfile
        platforms: linux/amd64,linux/arm64
        push: true
        tags: |
          ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}:latest
          ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}:${{ github.sha }}
        cache-from: type=registry,ref=${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}:buildcache
        cache-to: type=registry,ref=${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}:buildcache,mode=max

  deploy:
    needs: build
    runs-on: ubuntu-latest
    
    steps:
    - uses: actions/checkout@v4
    
    # Setup kubectl with kubeconfig secret
    - name: Setup kubeconfig
      run: |
        mkdir -p $HOME/.kube
        echo "${{ secrets.KUBECONFIG_B64 }}" | base64 -d > $HOME/.kube/config
        chmod 600 $HOME/.kube/config
    
    # Update image tag in manifests
    - name: Update image tag
      run: |
        cd deploy/k3s/apps/myapp/base
        kustomize edit set image \
          ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}=${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}:${{ github.sha }}
    
    # Apply manifests
    - name: Deploy to cluster
      run: |
        kubectl apply -k deploy/k3s/apps/myapp/overlays/production
    
    # Wait for rollout
    - name: Wait for rollout
      run: |
        kubectl rollout status deployment/myapp -n apps --timeout=5m
    
    # Health check
    - name: Health check
      run: |
        kubectl get pods -n apps -l app=myapp
        kubectl logs -n apps -l app=myapp --tail=20

  notify:
    if: always()
    needs: [test, build, deploy]
    runs-on: ubuntu-latest
    
    steps:
    - name: Slack notification
      uses: slackapi/slack-github-action@v1
      with:
        payload: |
          {
            "text": "Fluxibri Build ${{ job.status }}",
            "blocks": [
              {
                "type": "section",
                "text": {
                  "type": "mrkdwn",
                  "text": "*${{ github.repository }}* - ${{ job.status }}\n<${{ github.server_url }}/${{ github.repository }}/actions/runs/${{ github.run_id }}|View Workflow>"
                }
              }
            ]
          }
      env:
        SLACK_WEBHOOK_URL: ${{ secrets.SLACK_WEBHOOK }}
```

---

## Cost controls & self-hosted runners

To minimize GitHub-hosted runner costs, prefer running heavy workflows on self-hosted runners (your own cluster or VM) and limit automatic runs on non-main branches.

- Register self-hosted runners: `Settings → Actions → Runners` (add runners with labels: `self-hosted`, `linux`, `x64`).
- Update workflows to use `runs-on: [self-hosted, linux, x64]`, add `concurrency` groups and `workflow_dispatch` triggers for manual runs. Limit automatic triggers to `main` for heavy jobs.
- Add guards so PRs do not automatically run expensive jobs (for example, use job-level `if: github.event_name == 'workflow_dispatch' || github.ref == 'refs/heads/main'`).
- Example concurrency snippet to cancel duplicate runs:

```yaml
concurrency:
  group: build-deploy-${{ github.ref }}
  cancel-in-progress: true
```

- Organization billing controls: set Actions usage policy and spending limits under Organization Settings → Billing → Actions. If you are an org admin I can prepare and apply the exact org-level policy (this requires admin permissions).

- Quick policy recommendations:
  - Restrict automatic GitHub-hosted runs for non-main branches.
  - Prefer `workflow_dispatch` for expensive workflows and run them manually or on self-hosted runners.
  - Add small, fast PR checks and move heavier integration/build steps to `main` or to scheduled runs.

If you want, I can also prepare a self-hosted runner setup script and a short runbook for your team.

---

## Usage

Just push to main:

```bash
git add -A
git commit -m "feat: add new feature"
git push origin main

# GitHub Actions automatically:
# 1. Runs tests
# 2. Builds multi-arch image (2-5 min)
# 3. Pushes to registry
# 4. Deploys to cluster (zero-downtime)
# 5. Verifies health
```

Monitor in GitHub UI: `Actions → Build & Deploy to Fluxibri`

---

## Troubleshooting

```bash
# Check GitHub Actions logs
# https://github.com/fluxibri/fluxibri-core/actions

# Manual deployment if workflow fails
kubectl apply -k deploy/k3s/apps/myapp/overlays/production

# Rollback to previous version
kubectl rollout undo deployment/myapp -n apps
```

---

## Advanced: GitOps + Flux

For production, use Flux instead of GitHub Actions for deployments:

```yaml
# deploy/k3s/core/flux/gitrepository.yaml
apiVersion: source.toolkit.fluxcd.io/v1
kind: GitRepository
metadata:
  name: fluxibri-core
  namespace: flux-system
spec:
  interval: 1m
  url: ssh://git@github.com:fluxibri/fluxibri-core.git
  ref:
    branch: main
  secretRef:
    name: flux-ssh
---
# deploy/k3s/core/flux/kustomization.yaml
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata:
  name: myapp
  namespace: flux-system
spec:
  interval: 1m
  sourceRef:
    kind: GitRepository
    name: fluxibri-core
  path: ./deploy/k3s/apps/myapp/overlays/production
  prune: true
  wait: true
  timeout: 5m
```

Benefits:
- ✅ Automatic syncs every 1 minute (vs manual on push)
- ✅ Drift detection (ensures cluster matches Git)
- ✅ Automatic rollback on failures
- ✅ Audit trail (all changes in Git)

Deploy Flux:

```bash
flux install --namespace=flux-system
flux create source git fluxibri \
  --url=ssh://git@github.com:fluxibri/fluxibri-core.git \
  --branch=main \
  --interval=1m
```
