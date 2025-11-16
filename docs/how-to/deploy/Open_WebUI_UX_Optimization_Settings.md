---
title: "Open WebUI UX Optimization Settings"
summary: Recommended configuration settings for optimal Open WebUI user experience with KubeAI
updated: 2025-11-04
---

# Open WebUI UX Optimization Settings

Curated list of configuration settings to improve Open WebUI user experience when integrated with KubeAI.

## Quick Apply (kubectl)

For existing deployments, apply these optimizations with a single command:

```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"300"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_BASE_MODELS_CACHE","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEFAULT_MODELS","value":"qwen2-5-0-5b-ollama"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST","value":"30"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"CHAT_RESPONSE_STREAM_DELTA_CHUNK_SIZE","value":"5"}}
]'
```

## Performance Optimizations

### Model List Caching

**Problem:** Model dropdown fetches list from KubeAI on every page load (1-2 second delay)

**Solution:** Cache model list for 5 minutes

```bash
kubectl set env statefulset/open-webui -n kubeai-system MODELS_CACHE_TTL=300
```

**Impact:** 
- ✅ Model dropdown loads instantly
- ✅ Reduces API calls to KubeAI
- ⚠️ New models take up to 5 minutes to appear

**Trade-offs:**
- **High cache (300-600s)**: Fast UI, static model list
- **Low cache (1-10s)**: Dynamic models, slower UI
- **Production recommendation**: 300s (5 minutes)

### Base Model Caching

**Problem:** First model load after restart is slow (downloading metadata from KubeAI)

**Solution:** Pre-cache base models at startup

```bash
kubectl set env statefulset/open-webui -n kubeai-system ENABLE_BASE_MODELS_CACHE=true
```

**Impact:**
- ✅ First chat loads instantly
- ✅ Better UX for new users
- ⚠️ Startup time increases by 2-5 seconds

### Network Timeouts

**Problem:** Model list fetch fails on slow networks or busy KubeAI instances

**Solution:** Increase timeout from 10s to 30s

```bash
kubectl set env statefulset/open-webui -n kubeai-system AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST=30
```

**Impact:**
- ✅ Handles slow network gracefully
- ✅ Prevents "timeout" errors in dropdown
- ⚠️ UI may hang for 30s on real failures

### Streaming Response Chunking

**Problem:** Chat responses feel sluggish (character-by-character streaming)

**Solution:** Increase chunk size from 1 to 5 characters

```bash
kubectl set env statefulset/open-webui -n kubeai-system CHAT_RESPONSE_STREAM_DELTA_CHUNK_SIZE=5
```

**Impact:**
- ✅ Smoother streaming experience
- ✅ Reduces WebSocket overhead
- ⚠️ May feel less "real-time" for some users

**Trade-offs:**
- **Chunk size 1**: Character-by-character (slow, jumpy)
- **Chunk size 5**: Word-by-word (smooth, natural)
- **Chunk size 20**: Sentence-by-sentence (fast, less interactive)
- **Production recommendation**: 5-10

## User Experience Enhancements

### Default Model Selection

**Problem:** Users must select model manually for every new chat. This fragment will show only a single model choice in the UI, and the cluster will manage routing and resource allocation behind the scenes.

**Solution:** Pre-select a single default model (e.g. `qwen2-5-3b-instruct`). This approach keeps the UI simple and lets KubeAI/Kubernetes handle allocation across Pi nodes and Jetson Nano.

```bash
kubectl set env statefulset/open-webui -n kubeai-system DEFAULT_MODELS=qwen2-5-3b-instruct
```

**Impact:**
- ✅ New chats start instantly
- ✅ Consistent user experience with a single model choice
- ✅ Narrowed surface area for user mistakes
- ⚠️ Users may forget to switch models

**Implementation guidance (single model policy):**
- Set `DEFAULT_MODELS` and `DEFAULT_MODEL` to a single model ID (e.g. `qwen2-5-3b-instruct`).
- Keep other model CRs in the cluster (GPU models, micro tiers) for background or automated routing but leave them out of the UI `DEFAULT_MODELS` list.
- Use `resourceProfile` values on model CRs (e.g., `pi5-cpu:2`) and node selectors to ensure they land on Pi5 or Jetson nodes as desired.

### Auto-Generate Chat Titles

**Problem:** All chats named "New Chat" (hard to find old conversations)

**Solution:** Enable automatic title generation

```bash
kubectl set env statefulset/open-webui -n kubeai-system \
  ENABLE_TITLE_GENERATION=true \
  TASK_MODEL=qwen2-5-0-5b-ollama
```

**Impact:**
- ✅ Descriptive chat titles ("Python Factorial Code", "Weather Discussion")
- ✅ Better chat history navigation
- ⚠️ Uses extra tokens per chat

**How it works:**
After first response, Open WebUI sends a background request:
```
System: Generate a short title for this chat (max 5 words)
User: <first message>
Assistant: <first response>
```

### Hide Admin Details

**Problem:** Admin email shown in UI (clutter)

**Solution:** Hide admin contact info

```bash
kubectl set env statefulset/open-webui -n kubeai-system SHOW_ADMIN_DETAILS=false
```

**Impact:**
- ✅ Cleaner UI
- ⚠️ Users can't contact admin easily

### Disable User Signup

**Problem:** Public signup link on login page (security risk)

**Solution:** Disable user registration

```bash
kubectl set env statefulset/open-webui -n kubeai-system ENABLE_SIGNUP=false
```

**Impact:**
- ✅ Prevents unauthorized access
- ✅ Simplifies single-user deployments
- ⚠️ Admins must create users manually

## Access Control Simplifications

### Bypass Model Access Control

**Problem:** In multi-user setups, each user needs explicit model permissions

**Solution:** Allow all users to access all models

```bash
kubectl set env statefulset/open-webui -n kubeai-system BYPASS_MODEL_ACCESS_CONTROL=true
```

**Impact:**
- ✅ Simplifies permission management
- ✅ Better for single-user or trusted teams
- ⚠️ No granular access control

### Auto-Activate Users

**Problem:** New users have "pending" role (can't use models until admin approves)

**Solution:** Auto-assign "user" role on registration

```bash
kubectl set env statefulset/open-webui -n kubeai-system DEFAULT_USER_ROLE=user
```

**Impact:**
- ✅ Users can chat immediately after signup
- ✅ Reduces admin workload
- ⚠️ Less control over who can use system

**Roles:**
- `pending`: Can't use models, needs admin approval
- `user`: Can chat, limited admin access
- `admin`: Full access to settings

## Security Considerations

### Authentication Toggle

**Current setting:** `WEBUI_AUTH=false` (no authentication required)

**Production recommendation:** Enable authentication

```bash
kubectl set env statefulset/open-webui -n kubeai-system WEBUI_AUTH=true
```

**Impact:**
- ✅ Protects system from unauthorized access
- ⚠️ Requires user accounts and login

**When to disable:**
- ✅ Local dev/testing environments
- ✅ Air-gapped single-user systems
- ❌ **NEVER** on public networks

### Safe Mode

**Current setting:** `SAFE_MODE=true` (restricts features)

**What it disables:**
- Code execution
- File uploads (in some contexts)
- Potentially unsafe plugins

**Recommendation:** Keep enabled unless you need specific features

```bash
# Only disable if you understand the risks
kubectl set env statefulset/open-webui -n kubeai-system SAFE_MODE=false
```

## Advanced Configurations

### Thread Pool Sizing

**Problem:** Slow performance under high concurrency (many simultaneous users)

**Solution:** Increase worker threads

```bash
kubectl set env statefulset/open-webui -n kubeai-system THREAD_POOL_SIZE=20
```

**Impact:**
- ✅ Better concurrency handling
- ⚠️ Higher memory usage

**Guidelines:**
- **Default (40)**: Good for most deployments
- **Low (10)**: Limited resources (Raspberry Pi)
- **High (100)**: High-traffic production systems

### Long Response Timeout

**Problem:** Complex queries timeout before completion (default 5 min)

**Solution:** Increase to 10 minutes

```bash
kubectl set env statefulset/open-webui -n kubeai-system AIOHTTP_CLIENT_TIMEOUT=600
```

**Impact:**
- ✅ Handles long-running queries
- ⚠️ UI may appear frozen for minutes

### RAG Configuration

**Problem:** Document chunk size affects quality of RAG responses

**Solution:** Optimize chunk size and overlap

```bash
kubectl set env statefulset/open-webui -n kubeai-system \
  CHUNK_SIZE=1000 \
  CHUNK_OVERLAP=200
```

**Impact:**
- ✅ Better context retrieval
- ⚠️ More chunks = slower indexing

**Guidelines:**
- **Small chunks (500)**: Precise retrieval, more chunks
- **Large chunks (2000)**: More context, fewer chunks
- **Overlap (10-20%)**: Prevents context loss at boundaries

## Configuration Profiles

### Profile 1: Single User (Dev/Testing)

**Use case:** Local development, personal assistant

```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"WEBUI_AUTH","value":"false"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_SIGNUP","value":"false"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEFAULT_MODELS","value":"qwen2-5-0-5b-ollama"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"300"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_BASE_MODELS_CACHE","value":"true"}}
]'
```

### Profile 2: Multi-User Team

**Use case:** Small team (5-20 users), trusted environment

```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"WEBUI_AUTH","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_SIGNUP","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEFAULT_USER_ROLE","value":"user"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"BYPASS_MODEL_ACCESS_CONTROL","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"300"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_TITLE_GENERATION","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"TASK_MODEL","value":"qwen2-5-0-5b-ollama"}}
]'
```

### Profile 3: High-Performance Production

**Use case:** Public-facing service, high traffic

```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"WEBUI_AUTH","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_SIGNUP","value":"false"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEFAULT_USER_ROLE","value":"pending"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"600"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_BASE_MODELS_CACHE","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"THREAD_POOL_SIZE","value":"100"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"CHAT_RESPONSE_STREAM_DELTA_CHUNK_SIZE","value":"10"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"AIOHTTP_CLIENT_TIMEOUT","value":"600"}}
]'
```

## Monitoring & Validation

### Check Applied Configuration

```bash
# View all Open WebUI environment variables
kubectl exec -n kubeai-system open-webui-0 -- env | grep -v "^PATH\|^HOSTNAME" | sort

# Check specific settings
kubectl exec -n kubeai-system open-webui-0 -- env | grep -E "MODELS_CACHE_TTL|DEFAULT_MODELS|ENABLE_"
```

### Test Performance Improvements

**Model list load time:**
```bash
time kubectl run curl-test --rm -i --tty --image=curlimages/curl -- \
  curl -s http://open-webui:8080/api/v1/models
```

**Expected:**
- Before optimization: 1-2 seconds
- After caching: <100ms

### Monitor Resource Usage

```bash
# CPU/Memory usage
kubectl top pod -n kubeai-system open-webui-0

# Logs for errors
kubectl logs -n kubeai-system open-webui-0 --tail=100 | grep -i error
```

## Reverting Changes

### Remove Specific Environment Variable

```bash
# Find index of the env var (count from 0)
kubectl get statefulset open-webui -n kubeai-system -o json | \
  jq '.spec.template.spec.containers[0].env[] | select(.name=="MODELS_CACHE_TTL")'

# Remove by index (example: index 5)
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"remove","path":"/spec/template/spec/containers/0/env/5"}
]'
```

### Reset to Defaults

```bash
# Delete StatefulSet (keeps PVC with user data)
kubectl delete statefulset open-webui -n kubeai-system

# Redeploy with default Helm values
helm upgrade --install kubeai kubeai/kubeai \
  -n kubeai-system \
  --set open-webui.enabled=true
```

## References

- **GitHub Source**: [open-webui/open-webui](https://github.com/open-webui/open-webui)
- **Configuration File**: `backend/open_webui/config.py`
- **Official Docs**: https://docs.openwebui.com/getting-started/env-configuration

## Changelog

- **2025-11-04**: Initial UX optimization guide created
  - Performance optimizations (caching, timeouts, chunking)
  - UX enhancements (defaults, title gen)
  - Security considerations
  - Configuration profiles for different use cases
