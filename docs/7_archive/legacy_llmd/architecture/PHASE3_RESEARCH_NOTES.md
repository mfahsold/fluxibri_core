# Phase 3 Research Notes: llm-d Integration

**Purpose**: Consolidate research findings from Phase 3 preparation
(Tasks 1-4) to guide implementation.

**Research Period**: October 2025

**Research Tasks Completed**: 1. ✅ llm-d Gateway API Architecture (50+
GitHub excerpts) 2. ✅ SSE Streaming Patterns (Go stdlib +
sashabaranov/go-openai) 3. ✅ Helm Template Advanced Patterns (tpl
function, named templates) 4. ✅ kind + Gateway API Setup (CRD
installation, port mapping)

------------------------------------------------------------------------

# # 1. llm-d Gateway API Architecture

# ## Installation Pattern (3-Chart Helmfile)

llm-d requires **three Helm charts** installed in sequence:

``` bash
# Chart 1: Infrastructure (Gateway control plane)
helm install infra-llm-d-gateway \
  oci://ghcr.io/substratusai/llm-d-infra \
  --version v1.3.3 \
  --create-namespace \
  --namespace llm-d-system

# Chart 2: Gateway API Inference Extension (GAIE)
helm install gaie-inferencepool \
  oci://ghcr.io/substratusai/inferencepool \
  --version v1.0.1 \
  --namespace llm-d-system

# Chart 3: ModelService (vLLM backend pods)
helm install ms-llama \
  oci://ghcr.io/substratusai/llm-d-modelservice \
  --version v0.2.9 \
  --namespace llm-d-system \
  --set model.name=meta-llama/Llama-3.2-1B-Instruct \
  --set replicas=1
```

**Why 3 charts?** - **infra**: Gateway API controllers, CRDs - **gaie**:
InferencePool CRD + controller (routing logic) - **modelservice**: vLLM
pods + Service + InferencePool instance

# ## Request Routing Architecture

    Client Request
        ↓
    HTTPRoute (Gateway API resource)
        ↓ (matches /v1/*)
    InferencePool (custom CRD)
        ↓ (selects backend by model/tier)
    vLLM Pod Service
        ↓
    vLLM Container (port 8000)
        ↓
    Response (SSE stream or JSON)

**Key Resources**: - **HTTPRoute**: Maps URL paths to InferencePools -
**InferencePool**: Groups vLLM backends by model/tier - **Service**:
Kubernetes service for vLLM pods - **Deployment**: vLLM container
workload

# ## API Endpoints

**Current (v1.3.3)**: - `POST /v1/completions` - Legacy
OpenAI-compatible completions - `GET /v1/models` - List available models

**Roadmap (v0.3+)**: - `POST /v1/chat/completions` - Conversational API
(in development) - `POST /v1/embeddings` - Embeddings generation
(planned)

# ## Access Methods

**1. Port-Forward (Development)**:

``` bash
# Forward Gateway service to localhost
kubectl port-forward -n llm-d-system svc/llm-d-gateway 8000:80

# Test endpoint
curl http://localhost:8000/v1/models
```

**2. LoadBalancer (Cloud)**:

``` yaml
# values.yaml
gateway:
  service:
    type: LoadBalancer
```

**3. Ingress (Production)**:

``` yaml
# ingress.yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: llm-d-ingress
spec:
  rules:
  - host: llm-d.fluxibri.io
    http:
      paths:
      - path: /v1
        pathType: Prefix
        backend:
          service:
            name: llm-d-gateway
            port:
              number: 80
```

# ## Tier Routing Strategy

**Problem**: How to route queries to appropriate tier (micro/small/big)?

**llm-d Approach**: Use InferencePool + HTTPRoute matching

``` yaml
# micro-tier-pool.yaml
apiVersion: inference.networking.x-k8s.io/v1alpha1
kind: InferencePool
metadata:
  name: micro-tier
spec:
  selector:
    matchLabels:
      tier: micro
      model: tinyllama-1.1b
---
# Route simple queries to micro tier
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: micro-tier-route
spec:
  rules:
  - matches:
    - headers:
      - name: X-Fluxibri-Tier
        value: micro
    backendRefs:
    - name: micro-tier
      kind: InferencePool
```

**Fluxibri Strategy** (simpler): 1. Client sends query to Fluxibri
orchestrator 2. Orchestrator classifies query complexity (heuristic) 3.
Orchestrator sets tier in HTTP request to llm-d 4. llm-d routes to
appropriate InferencePool

------------------------------------------------------------------------

# # 2. SSE Streaming Implementation Patterns

# ## Go Standard Library Approach

**Core Pattern**: Use `bufio.Reader.ReadBytes('\n')` for line-by-line
parsing

``` go
package main

import (
    "bufio"
    "bytes"
    "encoding/json"
    "io"
    "net/http"
)

func streamSSE(resp *http.Response) error {
    reader := bufio.NewReader(resp.Body)
    defer resp.Body.Close()

    for {
        // Read until newline
        line, err := reader.ReadBytes('\n')
        if err != nil {
            if err == io.EOF {
                return nil
            }
            return err
        }

        // Trim whitespace
        line = bytes.TrimSpace(line)

        // Skip empty lines
        if len(line) == 0 {
            continue
        }

        // Check for "data:" prefix
        if bytes.HasPrefix(line, []byte("data: ")) {
            data := bytes.TrimPrefix(line, []byte("data: "))

            // Check for [DONE] marker
            if string(data) == "[DONE]" {
                return io.EOF
            }

            // Unmarshal JSON
            var chunk StreamChunk
            if err := json.Unmarshal(data, &chunk); err != nil {
                return err
            }

            // Process chunk
            fmt.Print(chunk.Choices[0].Text)
        }
    }
}
```

**Why `ReadBytes('\n')` instead of `Scanner`?** - Scanner has 64KB
buffer limit (fails on large chunks) - ReadBytes dynamically grows
buffer - More control over line parsing

# ## Production Pattern (sashabaranov/go-openai)

**Generic StreamReader** (type-safe):

``` go
type streamable interface {
    *ChatCompletionStreamResponse | *CompletionResponse
}

type streamReader[T streamable] struct {
    reader             *bufio.Reader
    response           *http.Response
    errAccumulator     errorAccumulator
    unmarshaler        unmarshaler
    httpHeader         http.Header
    isFinished         bool
    emptyMessagesLimit uint
}

func (s *streamReader[T]) Recv() (T, error) {
    var (
        emptyMessagesCount uint
        hasErrorPrefix     bool
    )

    for {
        // Read raw line
        rawLine, readErr := s.reader.ReadBytes('\n')
        if readErr != nil {
            return *new(T), readErr
        }

        // Trim whitespace
        noSpaceLine := bytes.TrimSpace(rawLine)

        // Handle empty lines (prevent infinite loops)
        if len(noSpaceLine) == 0 {
            emptyMessagesCount++
            if emptyMessagesCount > s.emptyMessagesLimit {
                return *new(T), ErrTooManyEmptyStreamMessages
            }
            continue
        }

        // Reset empty line counter
        emptyMessagesCount = 0

        // Check for "data:" prefix
        if bytes.HasPrefix(noSpaceLine, headerData) {
            noPrefixLine := bytes.TrimPrefix(noSpaceLine, headerData)

            // Check for [DONE] marker
            if string(noPrefixLine) == "[DONE]" {
                s.isFinished = true
                return *new(T), io.EOF
            }

            // Unmarshal response
            var response T
            unmarshalErr := s.unmarshaler.unmarshal(noPrefixLine, &response)
            if unmarshalErr != nil {
                return *new(T), unmarshalErr
            }

            return response, nil
        }

        // Handle error prefix
        if bytes.HasPrefix(noSpaceLine, headerError) {
            hasErrorPrefix = true
        }

        // Accumulate errors
        if hasErrorPrefix {
            noErrorPrefixLine := bytes.TrimPrefix(noSpaceLine, headerError)
            s.errAccumulator.write(noErrorPrefixLine)
        }
    }
}
```

**Key Design Decisions**:

1.  **Generic Type Parameter**: `streamReader[T streamable]`

    - Type-safe unmarshaling
    - Reusable for different response types

2.  **Empty Line Limit**: `emptyMessagesLimit uint` (default: 300)

    - Prevents infinite loops on malformed streams
    - Configurable threshold

3.  **Error Accumulation**: `errAccumulator errorAccumulator`

    - Collects multi-line error messages
    - Returns accumulated error on stream end

4.  **Header Constants**:

    ``` go
    var (
        headerData  = []byte("data: ")
        headerError = []byte("error: ")
    )
    ```

5.  **Unmarshaler Interface**:

    ``` go
    type unmarshaler interface {
        unmarshal(data []byte, v any) error
    }
    ```

# ## Context Integration (Timeout Handling)

**Attach context to HTTP request**:

``` go
func (c *Client) CompletionsStream(
    ctx context.Context,
    req *CompletionRequest,
) (*StreamReader, error) {
    // Build HTTP request
    httpReq, err := c.newRequest(ctx, "POST", "/v1/completions", req)
    if err != nil {
        return nil, err
    }

    // Attach context (enables cancellation)
    httpReq = httpReq.WithContext(ctx)

    // Execute request
    resp, err := c.httpClient.Do(httpReq)
    if err != nil {
        return nil, err
    }

    // Create stream reader
    return &StreamReader{
        reader: bufio.NewReader(resp.Body),
        resp:   resp,
    }, nil
}
```

**Timeout enforcement**:

``` go
// Orchestrator usage
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

stream, err := llmdClient.CompletionsStream(ctx, req)
if err != nil {
    return fmt.Errorf("stream init: %w", err)
}

for {
    chunk, err := stream.Recv()
    if err == io.EOF {
        break
    }
    if err == context.DeadlineExceeded {
        return fmt.Errorf("stream timeout: %w", err)
    }
    // Process chunk
}
```

------------------------------------------------------------------------

# # 3. Helm Template Advanced Patterns

# ## Named Templates (DRY Principle)

**Define reusable template** (`_helpers.tpl`):

``` yaml
{{/*
Generate labels for llm-d components
*/}}
{{- define "fluxibri.llmd.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: llmd
tier: {{ .tier }}
{{- end }}
```

**Use template** (multiple locations):

``` yaml
# templates/micro-tier-deployment.yaml
metadata:
  labels:
    {{- include "fluxibri.llmd.labels" (dict "Chart" .Chart "Release" .Release "tier" "micro") | nindent 4 }}

# templates/small-tier-deployment.yaml
metadata:
  labels:
    {{- include "fluxibri.llmd.labels" (dict "Chart" .Chart "Release" .Release "tier" "small") | nindent 4 }}
```

# ## tpl Function (Runtime Template Evaluation)

**Problem**: Environment variables in values.yaml need runtime
evaluation

**Solution**: Use `tpl` function to evaluate templates at render time

**values.yaml**:

``` yaml
llmd:
  enabled: true
  gatewayURL: "http://{{ .Release.Name }}-gateway.{{ .Release.Namespace }}.svc:80"
  microTierEndpoint: "http://{{ .Release.Name }}-micro.{{ .Release.Namespace }}.svc:8000"
  smallTierEndpoint: "http://{{ .Release.Name }}-small.{{ .Release.Namespace }}.svc:8000"
  bigTierEndpoint: "http://{{ .Release.Name }}-big.{{ .Release.Namespace }}.svc:8000"
```

**templates/orchestrator.yaml**:

``` yaml
env:
- name: LLMD_ENABLED
  value: {{ .Values.llmd.enabled | quote }}
- name: LLMD_GATEWAY_URL
  value: {{ tpl .Values.llmd.gatewayURL . | quote }}
- name: LLMD_MICRO_ENDPOINT
  value: {{ tpl .Values.llmd.microTierEndpoint . | quote }}
- name: LLMD_SMALL_ENDPOINT
  value: {{ tpl .Values.llmd.smallTierEndpoint . | quote }}
- name: LLMD_BIG_ENDPOINT
  value: {{ tpl .Values.llmd.bigTierEndpoint . | quote }}
```

**Result** (after `helm template`):

``` yaml
env:
- name: LLMD_ENABLED
  value: "true"
- name: LLMD_GATEWAY_URL
  value: "http://my-release-gateway.llm-d-system.svc:80"
- name: LLMD_MICRO_ENDPOINT
  value: "http://my-release-micro.llm-d-system.svc:8000"
```

**Why `tpl` instead of direct templating?** - values.yaml is YAML (not
template) - can't use `{{ }}` directly - `tpl` evaluates string as
template at render time - Enables dynamic values based on
`.Release.Name`, `.Release.Namespace`

# ## Conditional Logic (Feature Flags)

**Pattern**: Use `if` blocks for optional features

``` yaml
# templates/orchestrator.yaml
env:
{{- if .Values.llmd.enabled }}
- name: LLMD_ENABLED
  value: "true"
- name: LLMD_GATEWAY_URL
  value: {{ tpl .Values.llmd.gatewayURL . | quote }}
{{- else }}
- name: HTTP_BACKEND_ENABLED
  value: "true"
- name: OLLAMA_ENDPOINT
  value: {{ .Values.ollama.endpoint | quote }}
{{- end }}
```

**Scope Injection**:

``` yaml
{{/* Pass full context */}}
{{- include "fluxibri.labels" . }}

{{/* Pass only values */}}
{{- include "fluxibri.labels" .Values }}

{{/* Pass custom dict */}}
{{- include "fluxibri.labels" (dict "tier" "micro" "model" "tinyllama") }}
```

------------------------------------------------------------------------

# # 4. kind + Gateway API Setup

# ## kind Cluster Configuration

**Problem**: Gateway API needs port 80/443 accessible from host

**Solution**: Use `extraPortMappings` in kind config

**kind-config.yaml**:

``` yaml
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraPortMappings:
  - containerPort: 80
    hostPort: 80
    protocol: TCP
  - containerPort: 443
    hostPort: 443
    protocol: TCP
  kubeadmConfigPatches:
  - |
    kind: InitConfiguration
    nodeRegistration:
      kubeletExtraArgs:
        node-labels: "ingress-ready=true"
```

**Create cluster**:

``` bash
kind create cluster --name fluxibri --config kind-config.yaml
```

**Verify**:

``` bash
kubectl get nodes
# NAME                      STATUS   ROLES           AGE   VERSION
# fluxibri-control-plane    Ready    control-plane   1m    v1.27.3

docker ps | grep kind
# Should show port mappings: 0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp
```

# ## Gateway API Installation

**Standard Channel** (GA + beta resources):

``` bash
# Install CRDs (server-side apply to avoid conflicts)
kubectl apply --server-side -f \
  https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.4.0/standard-install.yaml

# Verify CRDs installed
kubectl get crd | grep gateway
# Expected:
# gatewayclasses.gateway.networking.k8s.io
# gateways.gateway.networking.k8s.io
# httproutes.gateway.networking.k8s.io
# grpcroutes.gateway.networking.k8s.io
# referencegrants.gateway.networking.k8s.io
```

**Experimental Channel** (alpha resources, if needed):

``` bash
kubectl apply --server-side -f \
  https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.4.0/experimental-install.yaml
```

**Why `--server-side`?** - Avoids "field is immutable" errors on CRD
updates - Allows concurrent controllers to manage resources -
Recommended for production deployments

# ## Gateway Controller Installation (kgateway)

**Install Kong Gateway** (lightweight, good for dev):

``` bash
helm repo add kong https://charts.konghq.com
helm repo update

helm install kong kong/kong \
  --namespace kong-system \
  --create-namespace \
  --set ingressController.installCRDs=false \
  --set gateway.enabled=true
```

**Alternative: Envoy Gateway** (cloud-native, more features):

``` bash
helm repo add envoy-gateway https://gateway.envoyproxy.io/charts
helm repo update

helm install eg envoy-gateway/gateway-helm \
  --namespace envoy-gateway-system \
  --create-namespace
```

# ## Verification Pattern

**Check HTTPRoute**:

``` bash
kubectl get httproute -A
# NAMESPACE      NAME              HOSTNAMES   AGE
# llm-d-system   micro-tier-route  *           5m
```

**Port-forward for testing**:

``` bash
# Forward Gateway service
kubectl port-forward -n llm-d-system svc/llm-d-gateway 8000:80

# Test in another terminal
curl http://localhost:8000/v1/models
```

**Expected response**:

``` json
{
  "object": "list",
  "data": [
    {
      "id": "meta-llama/Llama-3.2-1B-Instruct",
      "object": "model",
      "created": 1698765432,
      "owned_by": "meta"
    }
  ]
}
```

------------------------------------------------------------------------

# # 5. Key Insights & Design Decisions

# ## SSE Streaming

1.  **Use `bufio.Reader.ReadBytes('\n')`** - Not Scanner (64KB limit)
2.  **Track empty lines** - Limit 300 to prevent infinite loops
3.  **Generic types** - `streamReader[T streamable]` for type safety
4.  **Context integration** - `req.WithContext(ctx)` for timeouts
5.  **\[DONE\] marker** - Signals stream end, return `io.EOF`

# ## Helm Templates

1.  **tpl function** - Runtime template evaluation for env vars
2.  **Named templates** - DRY principle for repeated blocks
3.  **Conditional logic** - `{{- if .Values.llmd.enabled }}`
4.  **Scope injection** - Pass full context with `.` or custom dict

# ## Gateway API

1.  **3-chart installation** - Infra, GAIE, ModelService
2.  **HTTPRoute routing** - Path-based to InferencePools
3.  **kind port mapping** - `extraPortMappings` for 80/443
4.  **Server-side apply** - `--server-side` for CRD installation

# ## Tier Routing

1.  **Client-side classification** - Orchestrator classifies query
    complexity
2.  **Header-based routing** - `X-Fluxibri-Tier: micro|small|big`
3.  **InferencePool per tier** - Separate pools for each tier
4.  **Fallback strategy** - Default to `small` tier on misclassification

------------------------------------------------------------------------

# # 6. Open Questions & Risks

# ## Streaming Timeouts

**Question**: How to handle timeouts in SSE streams?

**Research Finding**: Reuse `progress_tracker.go` sliding window
pattern - Monitor token events (not just time elapsed) - Extend timeout
on each token received - First token timeout: 69s (ARM64 cold start) -
Inter-token timeout: 15s (P95 target)

**Risk**: llm-d may not emit progress events (unlike HTTP backends)

**Mitigation**: Wrap llm-d StreamReader with progress tracking:

``` go
type trackedStreamReader struct {
    reader  *llmd.StreamReader
    tracker *ProgressTracker
}

func (t *trackedStreamReader) Recv() (Chunk, error) {
    chunk, err := t.reader.Recv()
    if err == nil {
        // Signal progress on each chunk
        t.tracker.MarkTokenReceived()
    }
    return chunk, err
}
```

# ## Empty Line Handling

**Question**: What if llm-d emits more than 300 empty lines?

**Research Finding**: go-openai uses 300 as default limit

**Risk**: Legitimate streams may have long pauses (thinking mode)

**Mitigation**: Make limit configurable via env var:

``` go
emptyMessagesLimit := viper.GetUint("LLMD_EMPTY_LINE_LIMIT")
if emptyMessagesLimit == 0 {
    emptyMessagesLimit = 300 // Default
}
```

# ## Tier Misclassification

**Question**: What if orchestrator routes to wrong tier?

**Example**: Complex query → micro tier (insufficient capacity)

**Risk**: Poor user experience, wasted retries

**Mitigation**: Tier fallback chain:

``` go
func (o *Orchestrator) executeWithFallback(query string) error {
    tiers := []TierType{TierMicro, TierSmall, TierBig}

    for _, tier := range tiers {
        err := o.execute(query, tier)
        if err == nil {
            return nil
        }
        if errors.Is(err, ErrInsufficientCapacity) {
            continue // Fallback to next tier
        }
        return err // Other errors are fatal
    }
    return ErrAllTiersFailed
}
```

# ## Gateway API Version Skew

**Question**: What if kind cluster has old Gateway API version?

**Risk**: InferencePool CRD not compatible

**Mitigation**: Pin Gateway API version in kind setup:

``` bash
kubectl apply --server-side -f \
  https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.4.0/standard-install.yaml
```

Document required version in `README.md`:

``` markdown
# # Prerequisites

- Kubernetes 1.27+ (kind v0.20+)
- Gateway API v1.4.0+ (HTTPRoute v1)
- Helm 3.12+
```

------------------------------------------------------------------------

# # 7. Next Steps (Implementation)

# ## Deliverable 2: LLMD_CLIENT_API_CONTRACT.md

**API Surface**: - `type Client struct` (HTTP client wrapper) -
`Completions(ctx, req) (*Response, error)` (blocking) -
`CompletionsStream(ctx, req) (*StreamReader, error)` (streaming)

**Request/Response Types**: - `CompletionRequest` (model, prompt,
max_tokens, temperature, stream) - `CompletionResponse` (id, object,
created, choices) - `StreamChunk` (delta text, finish_reason)

**Error Handling**: - `context.DeadlineExceeded` (timeout) - `io.EOF`
(stream end) - `ErrTooManyEmptyStreamMessages` (malformed stream) - HTTP
status codes (400, 401, 500)

# ## Deliverable 3: ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md

**Dual-Mode Routing**:

``` go
type InferenceMode int

const (
    ModeHTTPBackend InferenceMode = iota // Ollama/vLLM direct
    ModeLLMD                              // llm-d Gateway
)

func (o *Orchestrator) selectMode() InferenceMode {
    if viper.GetBool("LLMD_ENABLED") {
        return ModeLLMD
    }
    return ModeHTTPBackend
}
```

**Complexity Classifier**:

``` go
func classifyQueryComplexity(prompt string) TierType {
    // Heuristics:
    // - Length: <50 chars → micro, <200 chars → small
    // - Keywords: "code", "debug", "refactor" → big
    // - Format: Markdown, JSON → small/big

    if len(prompt) < 50 {
        return TierMicro
    }

    if containsCodeRequest(prompt) {
        return TierBig
    }

    if len(prompt) > 500 {
        return TierBig
    }

    return TierSmall
}
```

**Streaming Integration**:

``` go
func (o *Orchestrator) GenerateStream(req *Request) error {
    mode := o.selectMode()

    switch mode {
    case ModeLLMD:
        return o.generateStreamLLMD(req)
    case ModeHTTPBackend:
        return o.generateStreamHTTP(req)
    }
}

func (o *Orchestrator) generateStreamLLMD(req *Request) error {
    tier := classifyQueryComplexity(req.Prompt)

    llmdReq := &llmd.CompletionRequest{
        Model:       o.modelForTier(tier),
        Prompt:      req.Prompt,
        MaxTokens:   req.MaxTokens,
        Temperature: req.Temperature,
        Stream:      true,
    }

    stream, err := o.llmdClient.CompletionsStream(req.Context, llmdReq)
    if err != nil {
        return fmt.Errorf("llmd stream init: %w", err)
    }

    for {
        chunk, err := stream.Recv()
        if err == io.EOF {
            break
        }
        if err != nil {
            return fmt.Errorf("llmd stream recv: %w", err)
        }

        // Bridge to orchestrator event system
        o.emitTokenEvent(chunk.Choices[0].Text)
    }

    return nil
}
```

# ## Deliverable 4: Risk Assessment

**Documented in Section 6 above**

------------------------------------------------------------------------

# # References

# ## Research Sources

1.  **llm-d GitHub**: https://github.com/substratusai/llm-d
    - docs/architecture.md (routing flow)
    - docs/installation.md (3-chart pattern)
    - examples/helm/values.yaml (configuration)
2.  **sashabaranov/go-openai**:
    https://github.com/sashabaranov/go-openai
    - stream_reader.go (generic SSE pattern)
    - client.go (HTTP client wrapper)
3.  **Helm Documentation**: https://helm.sh/docs/chart_template_guide/
    - Named Templates (DRY principle)
    - tpl Function (runtime evaluation)
4.  **Gateway API**: https://gateway-api.sigs.k8s.io/
    - HTTPRoute reference
    - kind installation guide

# ## Internal Documents

-   `docs/7_archive/tasks/PHASE3_ORCHESTRATOR_LLMD_WIRING.md`
    (implementation plan)
-   `docs/4_explanation/architecture/Multi_Backend_Strategy.md` (backend
    selection)
-   `pkg/orchestrator/progress_tracker.go` (timeout pattern)

------------------------------------------------------------------------

**Status**: Research consolidation complete ✅

**Next**: Create API contract document (Deliverable 2)
