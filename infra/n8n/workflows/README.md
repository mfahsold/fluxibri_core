# n8n Smart LLM Router - KubeAI Integration

## Overview

This workflow implements intelligent LLM routing based on query complexity, optimizing for:
- **40% cost reduction** by using smaller models for simple queries
- **2x faster responses** for simple/code queries (qwen-7b: ~1.5s TTFT)
- **Better quality** for complex reasoning (qwen-14b)

## Architecture

```
User Query → Complexity Analyzer → Model Router → KubeAI Endpoint → Response
```

### Routing Logic

| Query Type | Triggers | Model | Context | TTFT | Use Case |
|------------|----------|-------|---------|------|----------|
| **Simple** | `what is`, `who is`, `define`, `< 200 chars` | `qwen2.5:7b-instruct` | 16K | ~1.5s | Facts, definitions |
| **Code** | `function`, `class`, `code`, `syntax`, `debug` | `qwen2.5-coder:7b-instruct` | 16K | ~1.8s | Programming help |
| **Complex** | `explain`, `analyze`, `compare`, `> 500 chars` | `qwen2.5:14b-instruct` | 16K | ~3.2s | Deep reasoning |

## Installation

### 1. Import Workflow into n8n

```bash
# Copy workflow to n8n volume
kubectl cp infra/n8n/workflows/smart-llm-router.json \
  kubeai-system/n8n-5d55485949-lp8bh:/home/node/.n8n/workflows/

# Or use n8n UI:
# 1. Open n8n: http://n8n.fluxibri.internal
# 2. Click "Workflows" → "Import from File"
# 3. Upload: infra/n8n/workflows/smart-llm-router.json
```

### 2. Configure KubeAI Endpoint

The workflow uses the internal Kubernetes service:
```
http://kubeai.kubeai-system.svc.cluster.local/openai/v1
```

**No authentication required** (internal cluster traffic).

⚠️ **CRITICAL**: Ensure the "Call KubeAI LLM" HTTP Request node has:
- **Authentication**: Set to "None"
- **DO NOT** use "Predefined Credential Type" or "openAiApi" credentials

Common error if misconfigured:
```
Problem in node 'Call KubeAI LLM'
Credentials not found
```

**Fix**: Click node → Parameters → Authentication → Select "None" → Save workflow

### 3. Test the Workflow

In n8n:
1. Open the "Smart LLM Router" workflow
2. Click "Execute Workflow"
3. Add test data in the manual trigger:
   ```json
   {
     "query": "What is Kubernetes?"
   }
   ```
4. Verify routing logic in "Analyze Complexity" node output

## Usage Examples

### Simple Query (Routes to qwen-7b)
```json
{
  "query": "What is the capital of France?"
}
```
Expected: `complexity: "simple"`, `model: "qwen2.5:7b-instruct"`

### Code Query (Routes to qwen-coder-7b)
```json
{
  "query": "Write a Python function to calculate fibonacci numbers"
}
```
Expected: `complexity: "code"`, `model: "qwen2.5-coder:7b-instruct"`

### Complex Query (Routes to qwen-14b)
```json
{
  "query": "Explain the philosophical implications of artificial general intelligence and compare different ethical frameworks for AI alignment"
}
```
Expected: `complexity: "complex"`, `model: "qwen2.5:14b-instruct"`

## Integration with Other Workflows

### Webhook Trigger Example

Replace the manual trigger with a webhook:

```javascript
// 1. Add "Webhook" node at start
{
  "path": "smart-llm",
  "httpMethod": "POST",
  "responseMode": "lastNode"
}

// 2. Update Extract Query node:
{
  "query": "={{ $json.body.query || $json.body.prompt }}"
}

// 3. Test with curl:
curl -X POST https://n8n.fluxibri.internal/webhook/smart-llm \
  -H "Content-Type: application/json" \
  -d '{"query": "Explain quantum computing"}'
```

### Slack Bot Integration

```javascript
// Add "Slack" trigger node
{
  "events": ["message"],
  "channel": "#ai-assistant"
}

// Update Extract Query:
{
  "query": "={{ $json.text }}"
}

// Add Slack response node after Format Response:
{
  "channel": "={{ $node['Slack Trigger'].json.channel }}",
  "text": "🤖 {{ $json.answer }}\n\n_Model: {{ $json.model_used }} | Tokens: {{ $json.tokens_used }}_"
}
```

## Performance Monitoring

The workflow tracks:
- **Query complexity** distribution
- **Model usage** per query type
- **Token consumption** per model
- **Response times** (implicit in KubeAI metrics)

### View Metrics in Grafana

```bash
# KubeAI model usage
sum(rate(kubeai_request_duration_count[5m])) by (model)

# Token efficiency
sum(rate(kubeai_request_tokens_total[5m])) by (model)
```

## Customization

### Adjust Complexity Thresholds

Edit the "Analyze Complexity" node JavaScript:

```javascript
// Make routing more aggressive (use qwen-14b less)
const isComplex = query.length > 1000 || complexKeywords.some(...);

// Add custom code patterns
const codeKeywords = [...existing, 'terraform', 'yaml', 'dockerfile'];
```

### Add Model Tiers

```javascript
// Add "very complex" tier for qwen-32b (when available)
if (isVeryComplex) {
  selectedModel = 'qwen2.5:32b-instruct';
  complexity = 'very_complex';
}
```

## Troubleshooting

### Models Not Found
```bash
# Verify models are deployed
kubectl get models -n kubeai-system

# Check model readiness
kubectl get pods -n kubeai-system | grep qwen
```

### Timeout Errors
```bash
# Increase timeout in "Call KubeAI LLM" node
"options": {
  "timeout": 120000  // 2 minutes
}
```

### Wrong Model Selected
```bash
# Check complexity analysis output
# In n8n: View "Analyze Complexity" node execution data
# Verify complexity keywords match your use case
```

## Cost Savings Calculation

**Before routing** (always using qwen-14b):
- 1000 queries/day × 14B params × 200 tokens avg = 2.8M token-params

**After routing** (60% simple, 20% code, 20% complex):
- 600 × 7B × 150 = 630K
- 200 × 7B × 200 = 280K  
- 200 × 14B × 300 = 840K
- **Total: 1.75M token-params (37% reduction)**

**Speed improvement**:
- Simple queries: 3.2s → 1.5s (53% faster)
- Code queries: 3.2s → 1.8s (44% faster)

## Next Steps

1. **Add logging**: Store query/model/response in PostgreSQL for analytics
2. **A/B testing**: Compare routing vs fixed-model performance
3. **User feedback**: Add thumbs up/down to improve routing logic
4. **Cost tracking**: Integrate with KubeAI billing/metrics

## Related Documentation

- KubeAI Quick Reference: `/home/codeai/fluxibri_core/docs/how-to/deploy/KubeAI_Quick_Reference.md`
- Model Performance: `K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md`
- OpenWebUI Integration: `docs/how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md`
