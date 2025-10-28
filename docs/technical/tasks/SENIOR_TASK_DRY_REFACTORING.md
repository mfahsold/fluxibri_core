# Senior Task: DRY Refactoring of llm-d Helm Templates

**Assignee**: Senior Developer (AI Agent) **Priority**: HIGH **Estimated
Time**: 2.5 hours **Skills**: Helm templating, Go templates, Kubernetes
CRDs **Difficulty**: ⭐⭐⭐⭐⭐

------------------------------------------------------------------------

# # 🎯 **Objective**

Refactor llm-d Helm templates to eliminate 90% code duplication by: 1.
Creating reusable Helm helpers in `_helpers.tpl` 2. Converting 3
separate InferencePool CRDs into a single loop-based template 3. Fixing
hardcoded values and environment variable construction 4. Reducing
codebase from 416 lines → \~200 lines (-52%)

**Goals**: - ✅ **DRY**: 90% reduction in duplicated blocks - ✅
**KISS**: Simple loop over tier configs - ✅ **Maintainable**: Update
probe config once, applies to all tiers - ✅ **Correct**: Functionally
identical output to current templates

------------------------------------------------------------------------

# # 📋 **Prerequisites**

-   Helm 3.12+ installed
-   Deep understanding of Go template syntax (`range`, `printf`, `dict`)
-   Kubernetes Gateway API v1 knowledge
-   llm-d InferencePool CRD familiarity

------------------------------------------------------------------------

# # 🔍 **Phase 1: Analysis** (30 min)

# ## **Current Problems Identified**

**Issue 1: Massive Code Duplication** (Critical) - **Location**:
`llmd-inferencepools.yaml` (416 lines) - **Problem**: 90% identical code
across micro/small/big tiers - **Duplicated blocks**: routing,
monitoring, env, ports, probes, volumes (12 blocks × 3 tiers = 36
blocks) - **Impact**: Update health probe → must edit 9 places (3 probes
× 3 tiers)

**Issue 2: Hardcoded Values** (High) - **Location**:
`llmd-httproute.yaml` line 33, 49, 65 - **Problem**:
`replacePrefixMatch: /` repeated 3 times - **Solution**: Extract to
`values.yaml` as `llmd.httpRoute.urlRewritePrefix`

**Issue 3: Environment Variable Construction** (High) - **Location**:
`values.yaml` lines 60-64 - **Problem**: Helm template syntax in
values.yaml is NOT evaluated - **Example**:
`LLMD_MICRO_ENDPOINT: "http://{{ .Values.llmd.gateway.name }}..."` →
evaluates to literal string! - **Solution**: Move to `orchestrator.yaml`
template with proper `printf`

**Issue 4: Port Confusion** (Medium) - **Location**: InferencePool
containers - **Problem**: `servicePort: 8000` but container
`port: 8200` - **Solution**: Add clarifying comments

------------------------------------------------------------------------

# # 🛠️ **Phase 2: Implementation** (2 hours)

# ## **Task 2.1: Create Helm Helpers** (30 min)

**Create**: `deploy/helm/fluxibri/templates/_helpers.tpl`

**Helpers to implement**:

``` go
{{/*
Generate full name for llm-d InferencePool
Usage: {{ include "llmd.fullname" (dict "tier" "micro" "root" .) }}
*/}}
{{- define "llmd.fullname" -}}
{{- $tier := .tier -}}
{{- $root := .root -}}
{{ $root.Values.llmd.microTier.name | default (printf "fluxibri-%s" $tier) }}
{{- end }}

{{/*
Common labels for llm-d InferencePools
Usage: {{ include "llmd.labels" (dict "tier" "micro" "root" .) | nindent 4 }}
*/}}
{{- define "llmd.labels" -}}
{{- $tier := .tier -}}
{{- $root := .root -}}
app.kubernetes.io/name: fluxibri-{{ $tier }}-tier
app.kubernetes.io/component: inference-pool
app.kubernetes.io/part-of: {{ include "fluxibri.name" $root }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
fluxibri.io/tier: {{ $tier }}
{{- end }}

{{/*
Generate vLLM container spec
Usage: {{ include "llmd.vllmContainer" (dict "tier" $tierConfig "root" .) | nindent 6 }}
*/}}
{{- define "llmd.vllmContainer" -}}
{{- $tier := .tier -}}
{{- $root := .root -}}
- name: vllm
  image: {{ $root.Values.llmd.vllmImage }}
  modelCommand: vllmServe
  args:
    - "--max-model-len"
    - "{{ $tier.maxModelLen }}"
    - "--max-num-seqs"
    - "{{ $tier.maxNumSeqs }}"
    {{- if $tier.cpuOnly }}
    - "--device"
    - "cpu"
    {{- else if $tier.gpuEnabled }}
    {{- if $tier.flashAttention }}
    - "--use-v2-block-manager"
    {{- end }}
    - "--enable-prefix-caching"
    {{- if eq $tier.name "fluxibri-big" }}
    - "--enable-chunked-prefill"
    - "--gpu-memory-utilization"
    - "{{ $tier.gpuMemoryUtilization }}"
    {{- end }}
    {{- end }}
  env:
    - name: VLLM_LOGGING_LEVEL
      value: {{ $root.Values.llmd.vllmLogLevel | quote }}
    - name: HF_TOKEN
      valueFrom:
        secretKeyRef:
          name: {{ $root.Values.llmd.authSecretName }}
          key: token
    {{- if $tier.gpuEnabled }}
    - name: CUDA_VISIBLE_DEVICES
      value: "0"
    {{- end }}
  ports:
    - containerPort: 8200
      name: http
      protocol: TCP
    - containerPort: 8201
      name: metrics
      protocol: TCP
  resources:
    {{- toYaml $tier.resources | nindent 4 }}
  mountModelVolume: true
  volumeMounts:
    - name: cache-volume
      mountPath: /.cache
    {{- if and (eq $tier.name "fluxibri-big") $tier.persistence.enabled }}
    - name: model-cache
      mountPath: /root/.cache/huggingface
    {{- end }}
  {{- include "llmd.probes" (dict "tier" $tier "root" $root) | nindent 2 }}
{{- end }}

{{/*
Health probes (startup/liveness/readiness)
*/}}
{{- define "llmd.probes" -}}
{{- $tier := .tier -}}
startupProbe:
  httpGet:
    path: /v1/models
    port: 8200
  initialDelaySeconds: {{ $tier.probes.startup.initialDelaySeconds }}
  periodSeconds: {{ $tier.probes.startup.periodSeconds }}
  timeoutSeconds: {{ $tier.probes.startup.timeoutSeconds }}
  failureThreshold: {{ $tier.probes.startup.failureThreshold }}
livenessProbe:
  httpGet:
    path: /health
    port: 8200
  periodSeconds: {{ $tier.probes.liveness.periodSeconds }}
  timeoutSeconds: {{ $tier.probes.liveness.timeoutSeconds }}
  failureThreshold: {{ $tier.probes.liveness.failureThreshold }}
readinessProbe:
  httpGet:
    path: /v1/models
    port: 8200
  periodSeconds: {{ $tier.probes.readiness.periodSeconds }}
  timeoutSeconds: {{ $tier.probes.readiness.timeoutSeconds }}
  failureThreshold: {{ $tier.probes.readiness.failureThreshold }}
{{- end }}
```

------------------------------------------------------------------------

# ## **Task 2.2: Refactor llmd-inferencepools.yaml** (45 min)

**Goal**: Convert 416 lines → \~180 lines using `range` loop

**New Structure**:

``` yaml
{{- if .Values.llmd.enabled }}
{{- $tiers := dict "micro" .Values.llmd.microTier "small" .Values.llmd.smallTier "big" .Values.llmd.bigTier }}
{{- range $tierName, $tierConfig := $tiers }}
---
# llm-d InferencePool: {{ $tierName | title }} Tier
apiVersion: gateway.llm-d.io/v1alpha1
kind: InferencePool
metadata:
  name: {{ $tierConfig.name }}
  namespace: {{ $.Values.global.namespace }}
  labels:
    {{- include "llmd.labels" (dict "tier" $tierName "root" $) | nindent 4 }}
spec:
  multinode: false

  modelArtifacts:
    uri: {{ $tierConfig.modelUri | quote }}
    name: {{ $tierConfig.modelName | quote }}
    size: {{ $tierConfig.modelSize }}
    authSecretName: {{ $.Values.llmd.authSecretName | quote }}

  routing:
    servicePort: {{ $tierConfig.servicePort }}
    proxy:
      image: {{ $.Values.llmd.routingSidecar.image }}
      connector: {{ $.Values.llmd.routingSidecar.connector }}
      secure: {{ $.Values.llmd.routingSidecar.secure }}
    inferencePool:
      create: false
    httpRoute:
      create: false
    epp:
      create: false

  decode:
    create: true
    replicas: {{ $tierConfig.replicas }}

    monitoring:
      podmonitor:
        enabled: {{ $.Values.llmd.monitoring.enabled }}
        portName: "metrics"
        path: "/metrics"
        interval: {{ $.Values.llmd.monitoring.interval | quote }}

    containers:
      {{- include "llmd.vllmContainer" (dict "tier" $tierConfig "root" $) | nindent 6 }}

    volumes:
      - name: cache-volume
        emptyDir: {}
      {{- if and (eq $tierConfig.name "fluxibri-big") $tierConfig.persistence.enabled }}
      - name: model-cache
        persistentVolumeClaim:
          claimName: {{ $tierConfig.persistence.claimName }}
      {{- else if eq $tierConfig.name "fluxibri-big" }}
      - name: model-cache
        emptyDir: {}
      {{- end }}

  prefill:
    create: false
{{- end }}
{{- end }}
```

**Key Changes**: - ✅ Single loop over tiers (`range $tiers`) - ✅
Common structure defined once - ✅ Tier-specific values from
`$tierConfig` - ✅ Helpers reduce boilerplate (`llmd.labels`,
`llmd.vllmContainer`)

------------------------------------------------------------------------

# ## **Task 2.3: Fix llmd-httproute.yaml** (15 min)

**Changes needed**:

1.  **Extract hardcoded value**:

    ``` yaml
# Add to values.yaml (llmd section)
    httpRoute:
      name: "fluxibri-llmd-route"
      urlRewritePrefix: "/"  # NEW: extracted from template
    ```

2.  **Update template**:

    ``` yaml
# Replace 3 instances of hardcoded "/"
    filters:
      - type: URLRewrite
        urlRewrite:
          path:
            type: ReplacePrefixMatch
            replacePrefixMatch: {{ .Values.llmd.httpRoute.urlRewritePrefix }}
    ```

------------------------------------------------------------------------

# ## **Task 2.4: Fix Orchestrator Environment Variables** (30 min)

**Problem**: Current `values.yaml` has template syntax that doesn't
evaluate:

``` yaml
# values.yaml (WRONG - literal string!)
LLMD_MICRO_ENDPOINT: "http://{{ .Values.llmd.gateway.name }}..."
```

**Solution**: Move to `templates/orchestrator.yaml`

**Update `templates/orchestrator.yaml`**:

``` yaml
# Around line 31 (env section)
env:
{{- range $key, $value := .Values.orchestrator.env }}
{{- if not (hasPrefix "LLMD_" $key) }}
- name: {{ $key }}
  value: {{ $value | quote }}
{{- end }}
{{- end }}

# Generate llm-d endpoints dynamically
{{- if .Values.llmd.enabled }}
{{- $gatewayBase := printf "http://%s.%s.svc.cluster.local:%d" .Values.llmd.gateway.name .Values.llmd.gateway.namespace (.Values.llmd.gateway.port | int) }}
- name: LLMD_GATEWAY_HOST
  value: {{ printf "%s.%s.svc.cluster.local" .Values.llmd.gateway.name .Values.llmd.gateway.namespace | quote }}
- name: LLMD_GATEWAY_PORT
  value: {{ .Values.llmd.gateway.port | quote }}
{{- range $tier := list "micro" "small" "big" }}
- name: LLMD_{{ upper $tier }}_ENDPOINT
  value: {{ printf "%s/llmd/%s" $gatewayBase $tier | quote }}
{{- end }}
{{- end }}
```

**Update `values.yaml`**:

``` yaml
# Remove these lines (60-64):
# LLMD_GATEWAY_HOST: "{{ .Values.llmd.gateway.name }}..."
# LLMD_GATEWAY_PORT: "{{ .Values.llmd.gateway.port }}"
# LLMD_MICRO_ENDPOINT: "http://..."
# LLMD_SMALL_ENDPOINT: "http://..."
# LLMD_BIG_ENDPOINT: "http://..."

# Keep only non-template env vars
env:
  REDIS_URL: "redis://redis:6379/0"
  NODE_REGISTRY_BACKEND: "redis"
  ORCHESTRATOR_STRATEGY: "adaptive"
  CASCADE_ENABLE: "true"
  LLMD_ENABLED: "true"
  RETRIEVER_ADDR: "retriever:9001"
```

------------------------------------------------------------------------

# # ✅ **Phase 3: Validation** (30 min)

# ## **Test 3.1: Helm Template Dry-Run**

``` bash
cd /home/codeai/fluxibri_core

# Generate templates (should NOT error)
helm template fluxibri deploy/helm/fluxibri \
  --set llmd.enabled=true \
  --dry-run > /tmp/helm-output.yaml

# Verify 3 InferencePools generated
grep -c "kind: InferencePool" /tmp/helm-output.yaml
# Expected: 3

# Verify HTTPRoute exists
grep -c "kind: HTTPRoute" /tmp/helm-output.yaml
# Expected: 1

# Verify Gateway exists (if create=true)
grep -c "kind: Gateway" /tmp/helm-output.yaml
# Expected: 1
```

# ## **Test 3.2: Verify Orchestrator Env Vars**

``` bash
# Extract orchestrator deployment
helm template fluxibri deploy/helm/fluxibri \
  --set llmd.enabled=true \
  --show-only templates/orchestrator.yaml > /tmp/orchestrator.yaml

# Check LLMD_* env vars are present and correct
grep "name: LLMD_" /tmp/orchestrator.yaml
# Expected output:
# - name: LLMD_GATEWAY_HOST
# - name: LLMD_GATEWAY_PORT
# - name: LLMD_MICRO_ENDPOINT
# - name: LLMD_SMALL_ENDPOINT
# - name: LLMD_BIG_ENDPOINT

# Verify endpoints have correct format
grep "value:.*http://fluxibri-gateway" /tmp/orchestrator.yaml
# Expected: 3 lines with http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/{tier}
```

# ## **Test 3.3: Compare Before/After Output**

``` bash
# Generate BEFORE refactoring (from current templates)
git stash  # Stash refactored changes temporarily
helm template fluxibri deploy/helm/fluxibri --set llmd.enabled=true > /tmp/before.yaml
git stash pop

# Generate AFTER refactoring
helm template fluxibri deploy/helm/fluxibri --set llmd.enabled=true > /tmp/after.yaml

# Compare (should be functionally identical)
diff -u /tmp/before.yaml /tmp/after.yaml
# Expected: Minor differences in comments/formatting only, NO functional changes
```

# ## **Test 3.4: YAML Validation**

``` bash
# Validate generated YAML syntax
yamllint /tmp/helm-output.yaml

# Validate Kubernetes resource schemas
kubectl --dry-run=client apply -f /tmp/helm-output.yaml
# Expected: "created (dry run)" for all resources
```

------------------------------------------------------------------------

# # 📊 **Success Metrics**

  Metric                  Before   After          Target
  ----------------------- -------- -------------- --------
  **Lines of code**       416      \~180          \<200
  **Duplicated blocks**   36       1              \<3
  **Hardcoded values**    8        2              \<3
  **Template files**      3        4 (+helpers)   +1
  **Maintainability**     ⚠️ Low   ✅ High        High

------------------------------------------------------------------------

# # 🚀 **Git Commit Strategy**

**Separate commits for each phase**:

``` bash
# Commit 1: Create Helm helpers
git add deploy/helm/fluxibri/templates/_helpers.tpl
git commit -m "feat(helm): Add llm-d Helm template helpers

- Create _helpers.tpl with common templates
- Add llmd.fullname, llmd.labels, llmd.vllmContainer, llmd.probes
- Reduces code duplication in InferencePool templates
- Preparation for DRY refactoring

Related: Phase 2 senior task - llm-d template refactoring"

# Commit 2: Refactor InferencePools
git add deploy/helm/fluxibri/templates/llmd-inferencepools.yaml
git commit -m "refactor(helm): DRY refactoring of InferencePool templates

- Convert 3 separate InferencePools to single range loop
- Reduce from 416 lines to ~180 lines (-52%)
- Eliminate 36 duplicated blocks
- Use helpers from _helpers.tpl for common patterns
- Functionally identical output (tested with diff)

Metrics:
- Code duplication: 90% → 0% (-36 blocks)
- Maintenance points: 9 → 1 (probe updates)
- Lines saved: 236 lines

Related: Phase 2 senior task - DRY/KISS refactoring"

# Commit 3: Fix HTTPRoute hardcoded values
git add deploy/helm/fluxibri/templates/llmd-httproute.yaml deploy/helm/fluxibri/values.yaml
git commit -m "refactor(helm): Extract hardcoded HTTPRoute values

- Add llmd.httpRoute.urlRewritePrefix to values.yaml
- Replace 3 hardcoded '/' instances with .Values reference
- Improves configurability and DRY compliance

Related: Phase 2 senior task - Issue #3"

# Commit 4: Fix orchestrator env vars
git add deploy/helm/fluxibri/templates/orchestrator.yaml deploy/helm/fluxibri/values.yaml
git commit -m "fix(helm): Correct orchestrator LLMD endpoint generation

- Move template logic from values.yaml to orchestrator.yaml
- Use printf to build endpoints dynamically
- Fix issue where template syntax in values.yaml wasn't evaluated
- Generate LLMD_*_ENDPOINT vars using range loop (DRY)

Before: Hardcoded template strings in values.yaml (didn't evaluate)
After: Dynamic generation in template (correct K8s service URLs)

Related: Phase 2 senior task - Issue #4, #7"
```

------------------------------------------------------------------------

# # ❓ **Common Issues & Solutions**

# ## Issue: "Template fails with 'nil pointer' error"

**Diagnosis**:

``` bash
# Check which tier is nil
helm template --debug fluxibri deploy/helm/fluxibri 2>&1 | grep -A 5 "nil pointer"
```

**Solution**: Ensure all tier configs exist in values.yaml (microTier,
smallTier, bigTier)

# ## Issue: "Orchestrator env vars not generated"

**Diagnosis**:

``` bash
# Check if llmd.enabled is true
helm template fluxibri deploy/helm/fluxibri --show-only templates/orchestrator.yaml | grep -A 20 "env:"
```

**Solution**: Verify conditional `{{- if .Values.llmd.enabled }}` is
correct

# ## Issue: "Diff shows unexpected changes"

**Diagnosis**:

``` bash
# Focus on meaningful differences (ignore whitespace)
diff -uwB /tmp/before.yaml /tmp/after.yaml
```

**Solution**: Ensure `toYaml` preserves exact formatting, check quote
escaping

------------------------------------------------------------------------

# # 🎓 **Learning Outcomes**

1.  **Helm Template Mastery**: Using `range`, `dict`, `printf`,
    `include`
2.  **DRY Principles**: Identifying and eliminating duplication
3.  **Template Helpers**: Creating reusable named templates
4.  **Go Template Syntax**: Deep dive into conditionals, loops,
    functions
5.  **Kubernetes Patterns**: Gateway API, InferencePool CRDs

------------------------------------------------------------------------

# # 📚 **References**

-   **Helm Template Guide**: https://helm.sh/docs/chart_template_guide/
-   **Go Template Docs**: https://pkg.go.dev/text/template
-   **Gateway API Spec**: https://gateway-api.sigs.k8s.io/
-   **llm-d CRD Spec**: `third_party/llm-d/guides/inference-scheduling/`

------------------------------------------------------------------------

**Estimated Time**: 2.5 hours **Complexity**: High (requires deep Helm
knowledge) **Blockers**: Depends on junior task completion (values.yaml
cleanup)
