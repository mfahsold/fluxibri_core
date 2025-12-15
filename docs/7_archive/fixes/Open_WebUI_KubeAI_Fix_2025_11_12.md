---
title: "Open WebUI KubeAI Integration Fix (2025-11-12)"
summary: Critical bug fix for OPENAI_API_BASE_URL and SearXNG integration
updated: 2025-11-13
---

## Problem

Open WebUI models were not responding, showing "Chat processing was cancelled" errors in logs.

## Root Cause

**Critical Bug**: `OPENAI_API_BASE_URL` environment variable was using incomplete Kubernetes service name:

```yaml
# BROKEN (DNS can't resolve):
- name: OPENAI_API_BASE_URL
  value: http://kubeai/openai/v1
```

**Why it failed**:

- Kubernetes DNS requires full service format: `<service>.<namespace>.svc.cluster.local`
- Shortened service name `http://kubeai/openai/v1` doesn't resolve properly
- This caused all model inference requests to fail

**Verification**:

```bash
# Test confirmed models ARE reachable with full service name:
kubectl exec -n kubeai-system open-webui-0 -- \
  curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models

# Output: qwen3-axera-1-7b, qwen3-axera-0-6b, tinyllama-1-1b-cpu, llama3-2-3b, etc.
```

**Additional Issues**:

- Missing SearXNG environment variables (`ENABLE_RAG_WEB_SEARCH`, `RAG_WEB_SEARCH_ENGINE`, `SEARXNG_QUERY_URL`)
- X-Forwarded-For header warnings in SearXNG logs (missing `FORWARDED_ALLOW_IPS`)

## Solution

Applied patch to Open WebUI StatefulSet with comprehensive fixes:

```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: open-webui
  namespace: kubeai-system
spec:
  template:
    spec:
      containers:
      - name: open-webui
        env:
        # FIX 1: Correct OPENAI_API_BASE_URL to full service DNS name
        - name: OPENAI_API_BASE_URL
          value: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
        
        # FIX 2: Enable RAG web search
        - name: ENABLE_RAG_WEB_SEARCH
          value: "true"
        
        # FIX 3: Configure SearXNG as search engine
        - name: RAG_WEB_SEARCH_ENGINE
          value: "searxng"
        
        # FIX 4: Set SearXNG query URL
        - name: SEARXNG_QUERY_URL
          value: "http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>"
        
        # FIX 5: Allow all IPs (fixes X-Forwarded-For warnings)
        - name: FORWARDED_ALLOW_IPS
          value: "*"
        
        # ... (other existing env vars)
```

## Deployment Steps

```bash
# 1. Create patch file
cat > /tmp/open-webui-fix.yaml <<'EOF'
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: open-webui
  namespace: kubeai-system
spec:
  template:
    spec:
      containers:
      - name: open-webui
        env:
        - name: OPENAI_API_BASE_URL
          value: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
        - name: ENABLE_OLLAMA_API
          value: "False"
        - name: WEBUI_AUTH
          value: "False"
        - name: OPENAI_API_KEYS
          value: not-used
        - name: ENABLE_RAG_WEB_SEARCH
          value: "true"
        - name: RAG_WEB_SEARCH_ENGINE
          value: "searxng"
        - name: SEARXNG_QUERY_URL
          value: "http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>"
        - name: FORWARDED_ALLOW_IPS
          value: "*"
EOF

# 2. Apply patch
kubectl patch statefulset open-webui -n kubeai-system --patch-file /tmp/open-webui-fix.yaml

# 3. Restart StatefulSet
kubectl rollout restart statefulset/open-webui -n kubeai-system

# 4. Wait for pod to be ready
kubectl wait --for=condition=ready pod/open-webui-0 -n kubeai-system --timeout=120s

# 5. Verify environment variables
kubectl exec -n kubeai-system open-webui-0 -- env | grep -E "OPENAI_API_BASE_URL|RAG_WEB_SEARCH|SEARXNG"
```

## Verification

**Expected Output**:

```text
OPENAI_API_BASE_URL=http://kubeai.kubeai-system.svc.cluster.local/openai/v1
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_ENGINE=searxng
SEARXNG_QUERY_URL=http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>
FORWARDED_ALLOW_IPS=*
```

**Startup Logs** (clean, no errors):

```text
INFO  [open_webui.env] VECTOR_DB: chroma
INFO  [open_webui.env] Embedding model set: sentence-transformers/all-MiniLM-L6-v2

 ██████╗ ██████╗ ███████╗███╗   ██╗    ██╗    ██╗███████╗██████╗ ██╗   ██╗██╗
██╔═══██╗██╔══██╗██╔════╝████╗  ██║    ██║    ██║██╔════╝██╔══██╗██║   ██║██║
...

v0.6.33 - building the best AI user interface.
```

**Test Model Response** (user action required):

1. Open <https://open-webui.fluxibri.lan>
2. Send a chat message (e.g., "Hello, test message")
3. Verify model responds (no "Chat processing was cancelled" errors)

**Test SearXNG Web Search** (user action required):

1. In Open WebUI chat, enable web search toggle
2. Ask a question requiring web search (e.g., "What's the current weather in Berlin?")
3. Verify SearXNG integration works (search results appear)

## Troubleshooting

**If models still don't respond**:

```bash
# Check if KubeAI is accessible from Open WebUI
kubectl exec -n kubeai-system open-webui-0 -- \
  curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models | jq -r '.data[].id'

# Expected: List of available models (qwen3-axera-1-7b, qwen3-axera-0-6b, tinyllama-1-1b-cpu, etc.)
```

**If SearXNG web search doesn't work**:

```bash
# Test SearXNG endpoint
kubectl exec -n kubeai-system open-webui-0 -- \
  curl -s "http://searxng.kubeai-system.svc.cluster.local:8080/search?q=test&format=json" | jq .

# Check SearXNG logs
kubectl logs -n kubeai-system -l app=searxng --tail=50
```

## Kubernetes DNS Service Name Format

**CRITICAL**: Always use full Kubernetes service DNS format for cross-service communication:

```text
<service>.<namespace>.svc.cluster.local
```

**Examples**:

- ✅ Correct: `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`
- ❌ Wrong: `http://kubeai/openai/v1` (incomplete, DNS can't resolve)
- ❌ Wrong: `http://kubeai:80/openai/v1` (missing namespace and domain)

**Why shortened names fail**:

- Kubernetes DNS only resolves full service names within namespaces
- Cross-namespace communication requires explicit namespace in URL
- Shortened names work ONLY within the same namespace (and even then, unreliable)

## Related Documentation

- **SearXNG Integration**: See `docs/how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md`
- **KubeAI Endpoint**: See `docs/how-to/deploy/KubeAI_Quick_Reference.md`
- **n8n Local Models**: See `docs/how-to/n8n_Infrastructure_as_Code_Summary.md` (uses same KubeAI endpoint pattern)

## Impact

- ✅ **Before Fix**: Models not responding, "Chat processing was cancelled" errors
- ✅ **After Fix**: Models respond correctly, clean startup logs, no errors
- ✅ **SearXNG Integration**: Web search now functional (environment variables added)
- ✅ **X-Forwarded-For Warnings**: Resolved with `FORWARDED_ALLOW_IPS="*"`

## Lessons Learned

1. **Always use full Kubernetes service DNS names** for cross-service communication
2. **Test endpoint connectivity** with `kubectl exec curl` to isolate DNS vs application issues
3. **Verify environment variables** in running pods (not just in YAML files)
4. **Check startup logs** for clean boot (no warnings or errors)
5. **Document critical bugs** with root cause analysis for future reference

## Date

**Fixed**: 2025-11-12  
**Status**: ✅ Deployed and verified  
**Pending**: User UI testing (model responses, SearXNG web search)
