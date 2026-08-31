---
title: "LLM API Usage"
summary: "Choose the native loopback API, Compose adapter, or Cluster LiteLLM API without mixing contracts"
updated: 2026-08-31
---

# LLM API Usage

Select the API from the runtime profile first.

| Caller | Endpoint owner | Authentication/status |
|---|---|---|
| Native Pi on the workstation | `http://127.0.0.1:8080/v1` | loopback only; runtime pending acceptance |
| Local application stack | Compose LiteLLM | defined by `deploy/compose/README.md` and local environment |
| In-cluster application | Cluster LiteLLM Service | key from Kubernetes Secret; discover from cluster config/state |
| Cluster debugging | selected tier Service or port-forward | discover dynamically; do not hardcode a node IP |

## Native workstation

The native router is designed to expose exactly one pinned model at loopback. `integrations/pi/models.json` is the tracked repository asset for the first offline Pi start; it contains one `llama.cpp` provider at `/v1`, one model ID, and the literal non-secret provider-availability marker `apiKey: "local"`. The Task 5 source installer publishes its local/safe host copies as one committed pair, never as two independently launchable files. That marker must not be reused for Compose or Cluster.

The router/launcher and user-service source artifacts are implemented, but host installation and runtime acceptance are still pending, so the following request is an acceptance shape, not a claim that the endpoint currently runs:

```bash
curl --noproxy '*' --fail-with-body http://127.0.0.1:8080/v1/models
curl --noproxy '*' --fail-with-body http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"Qwen3.8-27B-UD-Q4_K_M","messages":[{"role":"user","content":"Reply with LOCAL_OK."}]}'
```

`pi-local` owns normal trusted-agent use once the Task 5 source assets have been explicitly installed and the host runtime is accepted. `pi-safe` is intentionally fail-closed until Task 12 activates it. Direct curl is for acceptance and diagnosis; use `--noproxy '*'` so inherited proxy settings cannot redirect loopback traffic. Never change the native host away from `127.0.0.1`.

## Compose applications

Start and discover the lean local stack from [deploy/compose/README.md](../../../deploy/compose/README.md). Compose is an adapter/application profile and does not share the native Pi model lifecycle.

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose ps

COMPOSE_LITELLM_URL="http://127.0.0.1:${LITELLM_PORT:-4000}"
curl --fail-with-body "$COMPOSE_LITELLM_URL/v1/models"
COMPOSE_MODEL=$(curl --fail-with-body "$COMPOSE_LITELLM_URL/v1/models" | \
  jq -er '.data[0].id')
curl --fail-with-body "$COMPOSE_LITELLM_URL/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d "{\"model\":\"$COMPOSE_MODEL\",\"messages\":[{\"role\":\"user\",\"content\":\"Reply with COMPOSE_OK.\"}]}"
```

The Compose LiteLLM development API is unauthenticated by its current config and its published port is not implicitly private; constrain it through host/network policy. Add `ui` for Open WebUI plus built-in document RAG. The local `cognee` profile is backend-only; use the accepted Cluster path for end-user web search and persistent memory.

## Cluster LiteLLM

For pods, use the LiteLLM Service name configured by the K3s deployment and load its API key from a Secret. For a workstation, prefer a temporary port-forward or discover Ingress/NodePort from Kubernetes. Current endpoints and tiers belong to [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md); do not copy them into application code.

Terminal 1 keeps the port-forward in the foreground:

```bash
kubectl -n llama-box-system get service
kubectl -n llama-box-system port-forward service/litellm 4000:4000
```

Terminal 2 sends requests while Terminal 1 remains open:

```bash
curl --fail-with-body http://127.0.0.1:4000/v1/models \
  -H "Authorization: Bearer ${LITELLM_API_KEY:?set from the approved secret source}"
```

Use a direct tier only for profiling or routing diagnosis and discover both service and model at runtime.

## OpenAI-compatible client

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ["OPENAI_BASE_URL"],
    api_key=os.environ["OPENAI_API_KEY"],
)

models = client.models.list()
model_id = models.data[0].id
response = client.chat.completions.create(
    model=model_id,
    messages=[{"role": "user", "content": "Reply with OK."}],
)
print(response.choices[0].message.content)
```

For native acceptance, set the base URL to loopback and the API key to the literal local marker. For Compose or Cluster, use that profile's approved configuration and secret source.

## Troubleshooting

1. Confirm the chosen profile in [Supported Runtimes](../../3_reference/Supported_Runtimes.md).
2. Check its canonical status source rather than another profile's health endpoint.
3. Query `/v1/models`; never assume a model alias crosses profile boundaries.
4. For native failures, use the operator status and journal after the runtime stages land.
5. For Compose, inspect `docker compose ps` and service logs.
6. For Cluster, inspect `CLUSTER_STATE.md`, Services, pods, and the K3s health target.
