---
title: "n8n Local Models Setup (Infrastructure-as-Code Complete)"
summary: "Summary of n8n + KubeAI integration with pre-configured credentials via ConfigMap"
updated: 2025-11-18
---

## ✅ What Was Done

Migrated n8n + KubeAI integration from manual UI credential creation to infrastructure-as-code approach using ConfigMap.

### Changes Made

1. **Updated `deploy/k3s/n8n-config.yaml`**:
   - Added `CREDENTIALS_OVERWRITE_DATA` environment variable
   - Pre-configures "KubeAI Local Models" OpenAI credential
   - Credentials auto-populate in n8n UI after deployment

2. **Rewrote Documentation**:

    - `docs/2_how-to/n8n_Add_Local_Models_UI_Guide.md` - Complete guide (infrastructure-as-code first)
    - `docs/2_how-to/n8n_Local_Models_Quick_Start.md` - 30-second setup (ConfigMap-based)
    - `docs/2_how-to/n8n_KubeAI_Endpoint_Configuration.md` - Updated to reference ConfigMap approach
    - `docs/2_how-to/n8n_Setup.md` - Adds architecture overview, env matrix, queue-mode/observability guidance for Compose and K3s

3. **Old Documentation** (archived for reference):

    - `docs/7_archive/_legacy_backup/how-to/n8n_Add_Local_Models_UI_Guide_OLD.md` - Manual UI credential creation guide
    - `docs/7_archive/_legacy_backup/how-to/n8n_Local_Models_Quick_Start_OLD.md` - Old quick start with manual setup

---

## 🚀 Deployment Instructions

### Initial Deployment

```bash
# Deploy ConfigMap with pre-configured credentials
cd deploy/k3s
kubectl apply -f n8n-config.yaml

# Restart n8n to load new credentials
kubectl rollout restart deployment/n8n -n kubeai-system

# Verify credentials appear in n8n UI
kubectl logs -f deployment/n8n -n kubeai-system | grep -i credential
```

### Verification

1. **Open n8n UI**: <https://n8n.fluxibri.lan>
2. **Check Credentials**: Navigate to Credentials menu (top right)
3. **Expected Result**: See "KubeAI Local Models" (OpenAI API type)
4. **Click credential** → Verify Base URL: `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`

### Using in Workflows

1. Add **OpenAI Chat Model** node to workflow
2. **Credential**: Select "KubeAI Local Models" from dropdown
3. **Model**: Manually type `qwen2-5-7b` (or other model name)
4. **Prompt**: Add your message content
5. **Execute**: Test workflow

---

## 📋 ConfigMap Structure

```yaml
data:
  # Pre-configured Credentials (Infrastructure-as-Code)
  CREDENTIALS_OVERWRITE_DATA: |
    {
      "openAi": {
        "kubeai-local-models": {
          "__name": "KubeAI Local Models",
          "__description": "OpenAI-compatible endpoint for KubeAI local models (auto-configured via ConfigMap)",
          "apiKey": "not-needed-kubeai-does-not-validate",
          "baseURL": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
        }
      }
    }
```

**Key Fields**:

- `__name`: Display name in n8n UI (shows in credential selector)
- `__description`: Tooltip text explaining credential purpose
- `apiKey`: Placeholder value (KubeAI doesn't validate API keys)
- `baseURL`: KubeAI endpoint (OpenAI-compatible API)

**Credential Type Mapping**:

- `openAi` → n8n's OpenAI API credential type
- `kubeai-local-models` → Internal credential ID (must be unique)

---

## 🔧 Adding More Credentials

To add additional credentials (e.g., for testing different endpoints):

**Edit `deploy/k3s/n8n-config.yaml`**:

```yaml
CREDENTIALS_OVERWRITE_DATA: |
  {
    "openAi": {
      "kubeai-local-models": {
        "__name": "KubeAI Local Models",
        "__description": "OpenAI-compatible endpoint for KubeAI local models (auto-configured via ConfigMap)",
        "apiKey": "not-needed-kubeai-does-not-validate",
        "baseURL": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
      },
      "kubeai-testing": {
        "__name": "KubeAI Testing Endpoint",
        "__description": "Test endpoint for development",
        "apiKey": "test-key",
        "baseURL": "http://kubeai-test.kubeai-system.svc.cluster.local/openai/v1"
      }
    }
  }
```

**Deploy**:

```bash
kubectl apply -f n8n-config.yaml
kubectl rollout restart deployment/n8n -n kubeai-system
```

**Verify**: Both credentials should appear in n8n UI Credentials menu.

---

## 🐛 Troubleshooting

### Credentials Not Appearing

**Check ConfigMap applied**:

```bash
kubectl get configmap n8n-config -n kubeai-system -o yaml | grep CREDENTIALS_OVERWRITE_DATA
```

**Check n8n logs**:

```bash
kubectl logs -f deployment/n8n -n kubeai-system | grep -i credential
```

**Restart n8n**:

```bash
kubectl rollout restart deployment/n8n -n kubeai-system
```

### "Model not found in dropdown"

**Expected behavior**: n8n queries OpenAI API `/v1/models` endpoint for model list, but KubeAI doesn't implement this.

**Solution**: **Manually type model name** in Model field instead of selecting from dropdown.

### Credential Shows Wrong Base URL

**Check ConfigMap syntax**: Ensure JSON is valid (no trailing commas, correct quotes).

**Verify ConfigMap mounted**:

```bash
kubectl exec -it deployment/n8n -n kubeai-system -- env | grep CREDENTIALS_OVERWRITE_DATA
```

**Check n8n pod restarts**: ConfigMap changes require pod restart to take effect.

---

## 📚 Documentation References

**Primary Guides**:

- [n8n Add Local Models to UI Guide](./n8n_Add_Local_Models_UI_Guide.md) - Complete setup (infrastructure-as-code approach)
- [n8n Quick Start](./n8n_Local_Models_Quick_Start.md) - 30-second test workflow
- [n8n KubeAI Endpoint Configuration](./n8n_KubeAI_Endpoint_Configuration.md) - Complete n8n + KubeAI integration
- [n8n Setup Guide](./n8n_Setup.md) - Runtime topology, environment matrix, queue-mode best practices

**Technical References**:

- [n8n Official Docs: Credentials Environment Variables](https://docs.n8n.io/hosting/configuration/environment-variables/credentials/)
- [KubeAI Quick Reference](./deploy/KubeAI_Quick_Reference.md)
- [Fluxibri n8n Setup Guide](./n8n_Setup.md)

---

## ✅ Benefits of Infrastructure-as-Code Approach

**vs Manual UI Credential Creation**:

| Aspect               | Infrastructure-as-Code           | Manual UI Creation                       |
| -------------------- | -------------------------------- | ---------------------------------------- |
| **Version Control**  | ✅ ConfigMap tracked in git       | ❌ Stored in n8n database only            |
| **Team Consistency** | ✅ All developers use same config | ❌ Each developer creates own credentials |
| **Deployment Speed** | ✅ Instant (`kubectl apply`)      | ❌ Manual clicking for each environment   |
| **Auditability**     | ✅ Git history shows changes      | ❌ No audit trail                         |
| **Rollback**         | ✅ `git revert` + `kubectl apply` | ❌ Manual deletion/recreation             |
| **CI/CD Ready**      | ✅ Automated deployment           | ❌ Manual intervention required           |
| **Documentation**    | ✅ Config file is documentation   | ❌ Separate docs needed                   |

**Production Recommendation**: Always use ConfigMap for production credentials. Manual UI creation only for temporary testing/debugging.

---

## ♻️ Fluxibri IaC Pipeline (Compose ↔ K3s)

1. **Author** – Define credentials and runtime defaults inside `deploy/k3s/n8n-config.yaml` plus `.env.local` for Compose parity. Keep secrets in `sops`-managed overlays when pushing to git.
2. **Review** – Pair changes with exported workflows in `infra/n8n/workflows/*.json` so credentials + automations are reviewed together.
3. **Apply** – `kubectl apply -f deploy/k3s/n8n-config.yaml && kubectl rollout restart deployment/n8n -n kubeai-system` (K3s) or `docker compose --profile automation up -d n8n` (Compose) so both platforms consume the same env keys.
4. **Validate** – Run the checklist below: verify credential presence, queue-mode health, and `/metrics` scrape before handing off to operators.

This flow keeps laptop labs and the production cluster in sync without duplicating hand-entered secrets.

## 🧭 Compose vs K3s Parity Map

| Concern               | Compose (automation profile)                                 | K3s                                                |
| --------------------- | ------------------------------------------------------------ | -------------------------------------------------- |
| Config source         | `.env` + `.env.local`                                        | `deploy/k3s/n8n-config.yaml`                       |
| Secrets               | `.env.local` (gitignored)                                    | `n8n-secret`, `n8n-postgres-secret`                |
| Credential overwrites | `.env.local` `CREDENTIALS_OVERWRITE_DATA`                    | ConfigMap `CREDENTIALS_OVERWRITE_DATA`             |
| Queue mode            | `N8N_EXECUTIONS_MODE=queue` + worker service in compose file | Same env, second Deployment with `command: worker` |
| Redis endpoint        | `redis://redis:6379/0` (compose network)                     | `redis://redis.n8n.svc:6379/0` (cluster DNS)       |
| Observability         | `N8N_METRICS=true` + Traefik scrape                          | ServiceMonitor scraping `/metrics`                 |
| Backups               | `./backups/n8n/` via volume mounts                           | PVC snapshot + `pg_dump` CronJob                   |

Refer back to `n8n_Setup.md` whenever a knob differs; if it is not listed here, the value should stay identical across runtimes.

## ✅ Validation Checklist

- `kubectl get configmap n8n-config -n kubeai-system -o yaml | grep CREDENTIALS_OVERWRITE_DATA` (or inspect `.env.local`) shows expected JSON.
- n8n pod logs contain `Credential overwrites loaded` after rollout.
- n8n UI → Credentials lists "KubeAI Local Models" without manual creation.
- Queue mode: `redis-cli -a "$REDIS_PASSWORD" llen bull:jobs:wait` stays low and `kubectl logs deployment/n8n-worker` shows jobs consumed.
- Observability: `curl -sf https://n8n.fluxibri.lan/n8n/metrics` succeeds and Prometheus target turns green.
- Workflows under `infra/n8n/workflows/` import cleanly via `n8n import:workflow --input=...`.

---

## 🔄 Next Steps

**Completed**:

- ✅ ConfigMap with `CREDENTIALS_OVERWRITE_DATA` created
- ✅ Documentation updated (infrastructure-as-code first)
- ✅ Quick start guide simplified (ConfigMap-based)
- ✅ Old documentation archived for reference

**Ready to Deploy**:

```bash
cd deploy/k3s
kubectl apply -f n8n-config.yaml
kubectl rollout restart deployment/n8n -n kubeai-system
```

**Validation**:

1. Open n8n UI → Credentials menu
2. See "KubeAI Local Models" credential
3. Create test workflow with OpenAI Chat Model node
4. Execute workflow with `qwen2-5-7b` model

**Future Enhancements** (optional):

- Add more credentials for different KubeAI endpoints (staging, production, etc.)
- Create workflow templates using pre-configured credentials
- Document credential best practices for team onboarding
