---
title: "Session Contract Validation Runbook"
summary: "How to verify that Open WebUI, n8n, and ComfyUI propagate the unified ULID session identifier through the KubeAI gateway."
updated: 2025-11-17
---

## Overview

The Fluxibri stack expects every user-facing service to emit a ULID-formatted `session_id`, persist it in Redis (`session:<channel>:<id>`), and forward it to the `llmd-*` KubeAI models. This runbook captures a minimal validation pass for the three services currently in scope.

## Prerequisites

- KubeAI gateway reachable at `https://kubeai.fluxibri.lan/openai/v1`.
- Redis CLI access (`redis-cli -u redis://localhost:6379/0`).
- `jq` for parsing JSON responses.

## 1. Open WebUI

1. Send a chat completion via the WebUI or API.
1. Export the conversation (`Menu → Export Thread`) and inspect the payload: the `metadata.session_id` field should match the ULID logged by the API server.
1. Cross-check Redis:

```bash
redis-cli -u redis://localhost:6379/0 keys 'session:webui:*'
```

## 2. n8n Workflow

1. Trigger the KubeAI workflow (e.g., via webhook node).
1. In the execution log, verify that the HTTP Request node receives `session_id` in the JSON body and writes it to Redis using the same ULID.
1. Optional curl trace from outside n8n:

```bash
curl -X POST https://n8n.fluxibri.lan/webhook/kubeai-demo \
  -H 'Content-Type: application/json' \
  -d '{"session_id":"01HFQAYP8GZV1MRQBN80WAFNXQ","prompt":"ping"}' | jq .
```

## 3. ComfyUI

1. Trigger an image render via Open WebUI (Images tab) or the REST API described in `ComfyUI_Bringup_Checklist`.
1. Download the generated PNG and inspect the metadata:

```bash
exiftool -b -Subject https://comfyui.fluxibri.lan/api/v1/view/outputs/<file>.png | jq '.extra_pnginfo.session_id'
```

1. Confirm that the reported session matches the Redis entry and the KubeAI gateway log line (`session_id` label in Prometheus).

## Success Criteria

- ULID present and identical in: user request, Redis key, and KubeAI log/metric.
- Missing session IDs should surface as warning logs in each service; resolve before release.
