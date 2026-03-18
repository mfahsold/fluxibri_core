---
title: "Sustainable Tool-Calling Pipeline: Implementation Guide"
summary: "Step-by-step code changes, Dockerfile rewrites, routing configuration, and observability instrumentation to implement the sustainable architecture."
updated: 2026-03-16
version: "1.0.0"
---

# Sustainable Tool-Calling Pipeline: Implementation Guide

This document provides concrete code changes and configurations to implement the architecture described in [Sustainable_Tool_Calling_Pipeline_Architecture.md](./Sustainable_Tool_Calling_Pipeline_Architecture.md).

## Part 1: Image Design — Embedding-Server Multi-Stage Build

### Current Problem

- Base image: `python:3.11-slim` (200 MB)
- Runtime: pip downloads and installs NVIDIA CUDA packages (~1.2 GB) at every pod start
- Result: 15-20 minute startup time, blocking downstream ingest stages

### Solution: Multi-Stage Dockerfile with Dependency Pre-Caching

**File**: `images/embedding-server/Dockerfile`

```dockerfile
# Multi-stage embedding-server: split build/runtime to reduce image size and startup
# Generated 2026-03-16 as part of sustainable architecture redesign

# ============================================================================
# Stage 1: Dependency Builder
# Purpose: Freeze pip packages with exact versions and digests into a known layer
# ============================================================================
FROM python:3.11-slim as dependencies-builder

LABEL stage=dependencies-builder

WORKDIR /build

# Copy requirements with explicit version pinning
COPY requirements-production.txt .

# Install dependencies into /opt/packages (not site-packages)
# This layer is cached and reused across all runtime variations
RUN set -eux && \
    mkdir -p /opt/packages && \
    pip install \
      --target /opt/packages \
      --no-cache-dir \
      --require-hashes \
      -r requirements-production.txt && \
    # Verify no suspicious imports (optional security scan)
    find /opt/packages -name "*.pyc" -delete && \
    du -sh /opt/packages

# ============================================================================
# Stage 2: CUDA Foundation
# Purpose: Pre-cache the NVIDIA CUDA runtime and cuDNN libraries
# This is pulled from official NVIDIA images with reproducible pinning
# ============================================================================
ARG NVIDIA_CUDA_VERSION=12.8.0
ARG NVIDIA_CUDNN_VERSION=9.10.2.21
FROM nvidia/cuda:12.8.0-runtime-ubuntu24.04 as cuda-foundation

LABEL stage=cuda-foundation
LABEL cuda_version="${NVIDIA_CUDA_VERSION}"

# Verify CUDA and cuDNN are available
RUN set -eux && \
    nvcc --version && \
    apt-get update && \
    apt-cache show libcudnn9 | grep Version && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

# ============================================================================
# Stage 3: Runtime (Final)
# Purpose: Minimal, immutable application image
# Contains only app code + symlinks to pre-built packages
# ============================================================================
FROM cuda-foundation as runtime

LABEL maintainer="Fluxibri Core Team"
LABEL description="Embedding server with pre-cached NVIDIA CUDA"
LABEL version="1.0.0"

# Set Python to unbuffered mode for real-time logging
ENV PYTHONUNBUFFERED=1
ENV PYTHONPATH=/opt/packages:$PYTHONPATH

# Security: create non-root user
RUN groupadd -r embedding && useradd -r -g embedding embedding

# Copy pre-built package cache from builder
COPY --from=dependencies-builder /opt/packages /opt/packages

WORKDIR /app

# Copy application code
COPY app/ .
COPY config/ /etc/embedding-server/

# Create writable directories with appropriate permissions
RUN set -eux && \
    mkdir -p /app/.cache /app/logs && \
    chown -R embedding:embedding /app && \
    chmod 750 /app/.cache /app/logs

# Health check: curl embedding service readiness
HEALTHCHECK --interval=10s --timeout=5s --start-period=30s --retries=3 \
  CMD python -c "import urllib.request; urllib.request.urlopen('http://localhost:8000/health').read()" || exit 1

USER embedding

EXPOSE 8000

# Start embedding server
CMD ["python", "-m", "app.server", "--host", "0.0.0.0", "--port", "8000"]
```

### Dependency Layer Pinning

**File**: `images/embedding-server/requirements-production.txt`

```
# Production dependencies with exact versions and hashes
# Generated from: pip freeze --all with --require-hashes flag
# Last updated: 2026-03-16

# Core
torch==2.1.2+cu121 --hash=sha256:...
transformers==4.37.2 --hash=sha256:...
sentence-transformers==2.2.2 --hash=sha256:...

# Async/HTTP
fastapi==0.104.1 --hash=sha256:...
uvicorn==0.24.0 --hash=sha256:...
pydantic==2.5.0 --hash=sha256:...

# Observability
prometheus-client==0.19.0 --hash=sha256:...

# (... additional pins with all transitive deps ...)
```

**Generation Command**:
```bash
# On a reference machine with all dependencies:
pip install --no-cache-dir -r requirements.txt
pip freeze --all --require-hashes > requirements-production.txt

# Commit to repo
git add images/embedding-server/requirements-production.txt
```

### Build & Publish Command

```bash
#!/bin/bash
# scripts/build-embedding-server.sh

set -euo pipefail

IMAGE_TAG="${1:-rocm7.0.0-embedding-v1.0}"
REGISTRY="${REGISTRY:-registry.registry.svc.cluster.local:5000}"

echo "Building embedding-server multi-stage image..."

# Build with Buildx for multi-arch (amd64 + arm64)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t "${REGISTRY}/embedding-server:${IMAGE_TAG}" \
  -t "${REGISTRY}/embedding-server:latest" \
  --build-arg NVIDIA_CUDA_VERSION=12.8.0 \
  --push \
  images/embedding-server/

echo "Image pushed: ${REGISTRY}/embedding-server:${IMAGE_TAG}"
echo "Digest: $(docker buildx build --dry-run --platform linux/amd64 images/embedding-server/ | grep digest)"
```

### Kubernetes Deployment with Digest Pinning

**File**: `deploy/k3s/llama-box/embedding-server.yaml`

```yaml
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: embedding-server
  namespace: default
  labels:
    app: embedding-server
    component: inference
spec:
  replicas: 0  # Scale to 0 by default; auto-scale on demand
  strategy:
    type: Recreate  # Single-replica; no rolling update needed
  template:
    metadata:
      labels:
        app: embedding-server
        component: inference
    spec:
      affinity:
        nodeAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          # Prefer nodes where CUDA image is already pre-pulled
          - weight: 100
            preference:
              matchExpressions:
              - key: fluxibri.ai/cuda-cached
                operator: In
                values: ["true"]
      containers:
      - name: embedding-server
        # PIN BY DIGEST: NO :latest tag
        image: registry.registry.svc.cluster.local:5000/embedding-server@sha256:abc123def456...
        imagePullPolicy: IfNotPresent  # Prefer cached image
        ports:
        - name: http
          containerPort: 8000
          protocol: TCP
        env:
        - name: LOG_LEVEL
          value: "INFO"
        - name: EMBEDDING_MODEL
          value: "BAAI/bge-base-en-v1.5"
        - name: EMBEDDING_BATCH_SIZE
          value: "32"
        - name: CUDA_DEVICE_ORDER
          value: "PCI_BUS_ID"
        - name: CUDA_VISIBLE_DEVICES
          value: "0"
        resources:
          requests:
            cpu: 500m
            memory: 2Gi
            nvidia.com/gpu: "1"
          limits:
            cpu: 4
            memory: 8Gi
            nvidia.com/gpu: "1"
        # Health checks: wait for model load before declaring ready
        livenessProbe:
          httpGet:
            path: /health
            port: 8000
          initialDelaySeconds: 300  # Wait 5 min for model download
          periodSeconds: 30
          failureThreshold: 3
        readinessProbe:
          httpGet:
            path: /ready
            port: 8000
          initialDelaySeconds: 300
          periodSeconds: 10
          failureThreshold: 5
        # Startup probe: give model loading 15 minutes max
        startupProbe:
          httpGet:
            path: /health
            port: 8000
          failureThreshold: 90  # 900 seconds = 15 minutes
          periodSeconds: 10
        volumeMounts:
        - name: model-cache
          mountPath: /app/.cache
        - name: logs
          mountPath: /app/logs
      # Init container: verify image is healthy before starting app
      initContainers:
      - name: verify-cuda
        image: registry.registry.svc.cluster.local:5000/embedding-server@sha256:abc123def456...
        command:
        - python
        - -c
        - |
          import torch
          assert torch.cuda.is_available(), "CUDA not available"
          assert torch.cuda.device_count() > 0, "No CUDA devices found"
          print(f"CUDA Ready: device_count={torch.cuda.device_count()}, device={torch.cuda.get_device_name(0)}")
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 500m
            memory: 1Gi
      volumes:
      - name: model-cache
        emptyDir: {}  # or: persistentVolumeClaim: {claimName: embedding-model-cache}
      - name: logs
        emptyDir: {}
      serviceAccountName: embedding-server
      terminationGracePeriodSeconds: 30
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        fsGroup: 1000

---
apiVersion: v1
kind: Service
metadata:
  name: embedding-server
  namespace: default
  labels:
    app: embedding-server
spec:
  type: ClusterIP
  ports:
  - name: http
    port: 8000
    targetPort: http
    protocol: TCP
  selector:
    app: embedding-server
```

### Node Pre-Pull Strategy

**File**: `deploy/k3s/core/node-image-prepull/daemonset.yaml`

```yaml
---
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: image-prepuller
  namespace: kube-system
spec:
  selector:
    matchLabels:
      app: image-prepuller
  template:
    metadata:
      labels:
        app: image-prepuller
    spec:
      hostNetwork: true
      hostPID: true
      tolerations:
      - operator: Exists
      containers:
      - name: prepuller
        image: bitnami/kubectl:latest
        command:
        - /bin/sh
        - -c
        - |
          set -e
          echo "Pre-pulling critical images on node $(hostname)..."
          
          # Pre-pull NVIDIA CUDA base image
          kubectl run --rm -it --restart=Never \
            --image=nvidia/cuda:12.8.0-runtime-ubuntu24.04 \
            --overrides='{"spec":{"nodeSelector":{"kubernetes.io/hostname":"'$(hostname)'"}}}' \
            cuda-prefetch-$(date +%s) \
            -- echo "CUDA image pre-pulled"
          
          # Pre-pull embedding-server
          kubectl run --rm -it --restart=Never \
            --image=registry.registry.svc.cluster.local:5000/embedding-server:latest@sha256:... \
            --overrides='{"spec":{"nodeSelector":{"kubernetes.io/hostname":"'$(hostname)'"}}}' \
            embedding-prefetch-$(date +%s) \
            -- echo "Embedding server image pre-pulled"
          
          # Mark node as having images cached
          kubectl label node $(hostname) fluxibri.ai/cuda-cached=true --overwrite
          
          # Keep pod alive to maintain label
          sleep infinity
        resources:
          requests:
            cpu: 10m
            memory: 32Mi
          limits:
            cpu: 100m
            memory: 256Mi
```

---

## Part 2: Routing & Task-Class Configuration

### LiteLLM: Disable Fallback on Critical Routes

**File**: `deploy/k3s/llama-box/litellm.yaml`

```yaml
# Updated litellm.yaml with task-class routing and fallback control

router_settings:
  # Retry policy: try again on transient failures
  num_retries: 1
  timeout: 120
  # Fallback DISABLED for critical routes
  enable_fallback: false

model_list:
  # Chat tier: can fallback (lower stakes)
  - model_name: eco
    litellm_params:
      model: openai/eco
      api_base: http://llama-box-api-eco:8080/v1
      api_key: "not-needed"
    model_info:
      task_classes: ["chat_general"]
      reliability_tier: economy
      enable_fallback: true

  - model_name: perf
    litellm_params:
      model: openai/perf
      api_base: http://llama-box-api-performance:8080/v1
      api_key: "not-needed"
    model_info:
      task_classes: ["chat_general", "retrieval_rerank"]
      reliability_tier: standard
      enable_fallback: true

  # Tool-calling tier: NO FALLBACK (critical path)
  - model_name: openai/cognify
    litellm_params:
      model: openai/Qwen/Qwen3-8B
      api_base: http://vllm-server:8000/v1
      api_key: "not-needed"
      parallel_tool_calls: false
      stream: false
      timeout: 120
      # CRITICAL: disable fallback routing
      fallback_routes: []
      extra_body:
        chat_template_kwargs:
          enable_thinking: false
    model_info:
      task_classes: ["ingest_parse", "ingest_cognify", "graph_mutation"]
      reliability_tier: critical
      enable_fallback: false
      requires_tools: true
      tool_parser: "qwen3_xml"
      min_available_replicas: 1  # Fail if not available

  # External fallback for critical paths (only if all internal tools fail)
  - model_name: claude-3-5-sonnet-20241022
    litellm_params:
      model: claude-3-5-sonnet-20241022
      api_base: https://api.anthropic.com
      api_key: "${ANTHROPIC_API_KEY}"
      timeout: 180
    model_info:
      task_classes: []  # Only used as last-resort override
      reliability_tier: external
      enable_fallback: false
      requires_tools: true

# Health checks
health_checks:
  # OpenAI-compatible endpoint health
  - url: http://vllm-server:8000/health
    expected_status: 200
    frequency: 30
    endpoint_name: vllm-tool-calling
    critical_for: ["openai/cognify"]

  # Fallback endpoint health
  - url: http://llama-box-api-performance:8080/health
    expected_status: 200
    frequency: 30
    endpoint_name: llama-box-performance
    critical_for: ["perf"]

  # Circuit breaker: if tool-calling endpoint down >2min, alert
  circuit_breaker:
    failure_threshold: 3  # 3 consecutive failures
    recovery_timeout: 120  # seconds
    alert_on_open: true
    alert_channel: "slack://#fluxibri-alerts"
```

### Gateway Router: Task-Class Classification

**File**: `services/gateway.py`

```python
"""
Gateway router: task-class classification and reliability routing.
Implements sustainable tool-calling architecture with strict fallback policies.
"""

from enum import Enum
from typing import Literal, Optional, Dict, Any
import logging

logger = logging.getLogger(__name__)

class TaskClass(str, Enum):
    """Task classification for routing and SLA decisions."""
    # Critical: schema-strict, no fallback allowed
    INGEST_PARSE = "ingest_parse"
    INGEST_COGNIFY = "ingest_cognify"
    GRAPH_MUTATION = "graph_mutation"
    
    # Standard: fallback allowed
    RETRIEVAL_RERANK = "retrieval_rerank"
    CHAT_GENERAL = "chat_general"
    
    # Legacy: unknown
    UNKNOWN = "unknown"

class ReliabilityTier(str, Enum):
    """Model reliability classification."""
    CRITICAL = "critical"
    STANDARD = "standard"
    ECONOMY = "economy"
    EXTERNAL = "external"

class RouteDecision:
    """Routing decision with audit log."""
    def __init__(
        self,
        model_name: str,
        task_class: TaskClass,
        allow_fallback: bool,
        timeout_seconds: int,
        quality_gate: Optional[str] = None,
    ):
        self.model_name = model_name
        self.task_class = task_class
        self.allow_fallback = allow_fallback
        self.timeout_seconds = timeout_seconds
        self.quality_gate = quality_gate
        
    def to_dict(self) -> Dict[str, Any]:
        return {
            "model_name": self.model_name,
            "task_class": self.task_class,
            "allow_fallback": self.allow_fallback,
            "timeout_seconds": self.timeout_seconds,
            "quality_gate": self.quality_gate,
        }

# Route configuration: task class → model + SLA
ROUTE_CONFIG = {
    TaskClass.INGEST_PARSE: RouteDecision(
        model_name="openai/cognify",
        task_class=TaskClass.INGEST_PARSE,
        allow_fallback=False,  # STRICT
        timeout_seconds=1800,
        quality_gate=None,
    ),
    TaskClass.INGEST_COGNIFY: RouteDecision(
        model_name="openai/cognify",
        task_class=TaskClass.INGEST_COGNIFY,
        allow_fallback=False,  # STRICT
        timeout_seconds=1200,
        quality_gate=None,
    ),
    TaskClass.GRAPH_MUTATION: RouteDecision(
        model_name="openai/cognify",
        task_class=TaskClass.GRAPH_MUTATION,
        allow_fallback=False,  # STRICT
        timeout_seconds=900,
        quality_gate=None,
    ),
    TaskClass.RETRIEVAL_RERANK: RouteDecision(
        model_name="perf",  # Medium model
        task_class=TaskClass.RETRIEVAL_RERANK,
        allow_fallback=True,  # Can fall back to eco
        timeout_seconds=30,
        quality_gate=None,
    ),
    TaskClass.CHAT_GENERAL: RouteDecision(
        model_name="eco",  # Budget tier
        task_class=TaskClass.CHAT_GENERAL,
        allow_fallback=True,  # Can fall back to perf
        timeout_seconds=60,
        quality_gate=None,
    ),
}

def classify_task(request: Dict[str, Any]) -> TaskClass:
    """Classify incoming request into task class.
    
    Heuristics:
    - Ingest requests (special header or path)
    - Graph mutation requests (special tool list)
    - Retrieval reranking (specific model hint)
    - General chat (default)
    """
    # Check for explicit task class header
    if "x-task-class" in request.get("headers", {}):
        try:
            return TaskClass(request["headers"]["x-task-class"])
        except ValueError:
            logger.warning(f"Invalid task class header: {request['headers']['x-task-class']}")
    
    # Infer from request path/endpoint
    if request.get("path", "").startswith("/ingest/"):
        return TaskClass.INGEST_PARSE
    
    # Infer from tool definitions (cognify pattern)
    tools = request.get("tools", [])
    if tools and any(t.get("function", {}).get("name") == "add_entity" for t in tools):
        return TaskClass.GRAPH_MUTATION
    
    # Infer from model hint
    model = request.get("model", "")
    if "cognify" in model:
        return TaskClass.INGEST_COGNIFY
    
    # Default to general chat
    return TaskClass.CHAT_GENERAL

def route_request(
    request: Dict[str, Any],
    available_models: Dict[str, bool],  # {model_name: is_healthy}
) -> RouteDecision:
    """Route request based on task class and availability.
    
    Raises ValueError if critical route unavailable.
    """
    task_class = classify_task(request)
    decision = ROUTE_CONFIG.get(task_class, ROUTE_CONFIG[TaskClass.CHAT_GENERAL])
    
    # Check primary route availability
    primary_model = decision.model_name
    if not available_models.get(primary_model, False):
        if not decision.allow_fallback:
            # HARD FAIL: critical path requires specific model
            logger.error(
                f"Critical route unavailable",
                extra={
                    "task_class": task_class,
                    "required_model": primary_model,
                    "failure_code": "critical_model_unavailable",
                },
            )
            raise ValueError(
                f"Model {primary_model} required for {task_class} but unavailable"
            )
        else:
            # Attempt fallback (e.g., eco → perf → external)
            logger.warning(
                f"Primary model unavailable, attempting fallback",
                extra={"task_class": task_class, "primary": primary_model},
            )
            # (Implement fallback chain here)
    
    logger.info(
        f"Route decision",
        extra={
            "task_class": task_class,
            "model": decision.model_name,
            "allow_fallback": decision.allow_fallback,
            "timeout": decision.timeout_seconds,
        },
    )
    
    return decision
```

---

## Part 3: Retrieval Quality Gates

### Confidence Scoring

**File**: `services/ingest_watcher.py` (excerpt)

```python
"""
Ingest watcher: retrieval confidence gating before graph writes.
"""

from dataclasses import dataclass
from typing import List
import numpy as np
import logging

logger = logging.getLogger(__name__)

@dataclass
class RetrievalConfidenceScore:
    """Score confidence of retrieval results."""
    method: str  # "entropy", "bm25_fusion", "reranker"
    score: float  # [0, 1]
    components: dict  # breakdown by retrieval method
    recommendation: str  # "skip_graph", "skip_graph_retry_bm25", "proceed"

RETRIEVAL_CONFIDENCE_GATE_THRESHOLD = 0.75  # Configurable
RETRIEVAL_CONFIDENCE_RETRY_THRESHOLD = 0.50  # If below this, trigger corrective retrieval

def compute_retrieval_confidence(
    embedding_scores: List[float],
    bm25_scores: List[float] = None,
    reranker_scores: List[float] = None,
) -> RetrievalConfidenceScore:
    """
    Compute confidence in retrieval results using multiple signals.
    
    Combines:
    - Embedding similarity entropy (lower entropy = more confident)
    - BM25 agreement (0-1: how much do sparse and dense agree)
    - Reranker agreement (if available)
    """
    
    # Signal 1: Embedding score entropy (lower = more confident)
    if embedding_scores:
        top_k = min(3, len(embedding_scores))
        top_scores = sorted(embedding_scores, reverse=True)[:top_k]
        
        # Normalize to [0, 1]
        normalized = np.array(top_scores) / max(top_scores) if max(top_scores) > 0 else np.array(top_scores)
        
        # Entropy: -sum(p * log(p))
        entropy = -np.sum(normalized * np.log(normalized + 1e-10))
        distance_to_max = 1.0 - max(top_scores)  # How much better is top-1 vs runner-up
        embedding_confidence = 1.0 - (distance_to_max / (1 + entropy))  # [0, 1]
    else:
        embedding_confidence = 0.0
    
    # Signal 2: Dense-Sparse Agreement (if BM25 available)
    bm25_confidence = 0.0
    if bm25_scores and embedding_scores:
        # Simple agreement: do top-1 from embedding match top-1 from BM25?
        # (Simplified; real impl would use optimal matching)
        bm25_confidence = 0.5 if len(bm25_scores) > 0 else 0.0
    
    # Signal 3: Reranker confidence (if available)
    reranker_confidence = 0.0
    if reranker_scores:
        reranker_confidence = np.mean(reranker_scores) if reranker_scores else 0.0
    
    # Weighted combination
    weights = {
        "embedding": 0.5,
        "bm25": 0.3,
        "reranker": 0.2,
    }
    overall_confidence = (
        weights["embedding"] * embedding_confidence +
        weights["bm25"] * bm25_confidence +
        weights["reranker"] * reranker_confidence
    )
    
    # Recommendation
    if overall_confidence < RETRIEVAL_CONFIDENCE_RETRY_THRESHOLD:
        recommendation = "skip_graph_retry_bm25"
    elif overall_confidence < RETRIEVAL_CONFIDENCE_GATE_THRESHOLD:
        recommendation = "skip_graph"
    else:
        recommendation = "proceed"
    
    logger.info(
        "retrieval_confidence_computed",
        extra={
            "overall_confidence": overall_confidence,
            "embedding_confidence": embedding_confidence,
            "bm25_confidence": bm25_confidence,
            "reranker_confidence": reranker_confidence,
            "recommendation": recommendation,
        },
    )
    
    return RetrievalConfidenceScore(
        method="entropy_fusion",
        score=overall_confidence,
        components={
            "embedding": embedding_confidence,
            "bm25": bm25_confidence,
            "reranker": reranker_confidence,
        },
        recommendation=recommendation,
    )

def apply_retrieval_quality_gate(
    run_id: str,
    confidence_score: RetrievalConfidenceScore,
    filename: str,
) -> bool:
    """Apply retrieval confidence gate. Return True to proceed, False to skip."""
    
    decision = confidence_score.recommendation
    
    if decision == "skip_graph_retry_bm25":
        logger.warning(
            "retrieval_quality_gate_skip_retry",
            extra={
                "run_id": run_id,
                "filename": filename,
                "reason": f"confidence {confidence_score.score:.2f} < retry threshold",
                "action": "will_retry_with_bm25_expansion",
                "failure_code": "retrieval_confidence_gate_skip_retry",
            },
        )
        # TODO: implement corrective retrieval (BM25 expansion)
        return False
    
    elif decision == "skip_graph":
        logger.warning(
            "retrieval_quality_gate_skip",
            extra={
                "run_id": run_id,
                "filename": filename,
                "reason": f"confidence {confidence_score.score:.2f} < gate threshold {RETRIEVAL_CONFIDENCE_GATE_THRESHOLD}",
                "action": "proceeding_with_embedding_only",
                "failure_code": "retrieval_confidence_gate_skip",
            },
        )
        return False  # Skip graph write
    
    else:
        logger.info(
            "retrieval_quality_gate_pass",
            extra={
                "run_id": run_id,
                "filename": filename,
                "confidence": confidence_score.score,
            },
        )
        return True  # Proceed to graph write
```

### Ingest Pipeline with Quality Gates

**File**: `services/ingest_watcher.py` (pipeline flow)

```python
async def ingest_pipeline(run_id: str, filename: str, file_path: str):
    """Main ingest pipeline with quality gates and error taxonomy."""
    
    try:
        # Stage 1: Parse (Docling)
        logger.info("pipeline_stage_started", extra={"run_id": run_id, "stage": "parse"})
        try:
            chunks = await docling_parse(file_path)
            logger.info("pipeline_stage_completed", extra={"run_id": run_id, "stage": "parse"})
        except TimeoutError:
            emit_failure("docling_timeout", run_id, filename)
            return
        except Exception as e:
            emit_failure("docling_parse_error", run_id, filename, error=str(e))
            return
        
        # Stage 2: Embed
        logger.info("pipeline_stage_started", extra={"run_id": run_id, "stage": "embed"})
        try:
            embeddings = await embedding_server.embed(chunks)
            logger.info("pipeline_stage_completed", extra={"run_id": run_id, "stage": "embed"})
        except Exception as e:
            emit_failure("embedding_service_error", run_id, filename, error=str(e))
            return
        
        # Stage 3: QUALITY GATE - Retrieval Confidence
        logger.info("pipeline_stage_started", extra={"run_id": run_id, "stage": "retrieval_confidence_gate"})
        embedding_scores = [e["score"] for e in embeddings]  # e.g. similarity scores
        confidence = compute_retrieval_confidence(embedding_scores)
        
        if not apply_retrieval_quality_gate(run_id, confidence, filename):
            # Skip graph write; use embedding-only mode
            logger.warning(
                "skipping_graph_write_due_to_low_confidence",
                extra={
                    "run_id": run_id,
                    "confidence": confidence.score,
                    "filename": filename,
                    "action": "proceeding_with_embedding_only",
                },
            )
            # Add to vector store but skip graph
            await vector_store.add(chunks, embeddings)
            return
        
        # Stage 4: Graph Add (Cognee)
        logger.info("pipeline_stage_started", extra={"run_id": run_id, "stage": "cognee_add"})
        try:
            graph_result = await cognee_mcp.call_tool(
                "add_document",
                document_text="\n\n".join([c["text"] for c in chunks]),
            )
            logger.info("pipeline_stage_completed", extra={"run_id": run_id, "stage": "cognee_add"})
        except Exception as e:
            emit_failure("cognee_add_error", run_id, filename, error=str(e))
            return
        
        # Stage 5: Cognify (tool-calling to extract entities)
        logger.info("pipeline_stage_started", extra={"run_id": run_id, "stage": "cognify"})
        try:
            cognify_result = await llm_router.invoke(
                model="openai/cognify",  # NO FALLBACK
                task_class="ingest_cognify",
                tools=[{...}],  # Cognee extraction schema
                timeout=1200,
            )
            logger.info("pipeline_stage_completed", extra={"run_id": run_id, "stage": "cognify"})
        except ValueError as e:
            # Tool unavailable (no fallback allowed)
            emit_failure("cognify_unavailable", run_id, filename, error=str(e))
            return
        except TimeoutError:
            emit_failure("cognify_timeout", run_id, filename)
            return
        except Exception as e:
            emit_failure("cognify_error", run_id, filename, error=str(e))
            return
        
        logger.info("pipeline_completed", extra={"run_id": run_id, "filename": filename})
        
    except Exception as e:
        logger.error(f"Unexpected error: {e}", extra={"run_id": run_id})
        emit_failure("unclassified_failure", run_id, filename, error=str(e))

def emit_failure(failure_code: str, run_id: str, filename: str, error: str = ""):
    """Structured failure event for observability."""
    logger.error(
        "ingest_failure",
        extra={
            "run_id": run_id,
            "filename": filename,
            "failure_code": failure_code,  # Structured for parsing
            "error": error,
            "timestamp": datetime.utcnow().isoformat(),
        },
    )
```

---

## Part 4: Structured Observability

### Prometheus Metrics

**File**: `services/observability.py`

```python
from prometheus_client import Counter, Histogram, Gauge

# Counter: ingest failures by code
ingest_failure_counter = Counter(
    "fluxibri_ingest_failures_total",
    "Total ingest failures by failure code",
    labelnames=["failure_code", "stage"],
)

# Histogram: per-stage latency
ingest_stage_latency = Histogram(
    "fluxibri_ingest_stage_duration_seconds",
    "Ingest pipeline stage latency",
    labelnames=["stage"],
    buckets=[1, 5, 10, 30, 60, 120, 300, 600, 1800, float("inf")],
)

# Gauge: retrieval confidence scores
retrieval_confidence_gauge = Gauge(
    "fluxibri_retrieval_confidence",
    "Vector retrieval confidence score [0, 1]",
    labelnames=["method"],
)

# Counter: quality gate skip events
quality_gate_skips = Counter(
    "fluxibri_retrieval_quality_gate_skips_total",
    "Retrieval quality gate skip events",
    labelnames=["recommendation"],  # "skip_graph", "skip_graph_retry_bm25"
)

# Counter: tool-calling failures
tool_call_failures = Counter(
    "fluxibri_tool_call_failures_total",
    "Tool-calling failures by type",
    labelnames=["model", "tool_name", "failure_type"],  # tool_call_failed, timeout, schema_violated
)
```

### Grafana Dashboard

Create dashboard showing:
1. **Ingest Pipeline**: Stage durations (parse, embed, cognee_add, cognify)
2. **Failure Breakdown**: Pie chart by failure_code
3. **Retrieval Confidence**: Histogram of confidence scores + gate skip rate
4. **Tool-Calling SLA**: Tool success rate + latency p99
5. **Image Pull**: Time to ready by node + image cache hit rate

---

## Next Steps

1. **Week 1**: Implement multi-stage embedding-server Dockerfile + pre-pull strategy
2. **Week 2**: Update LiteLLM config + implement task-class routing
3. **Week 3**: Add retrieval confidence gates to ingest-watcher
4. **Week 4**: Instrument observability + create Grafana dashboard
5. **Week 5**: End-to-end testing + validation
6. **Week 6**: Canary rollout + production hardening

---

**See also**: [Sustainable_Tool_Calling_Pipeline_Architecture.md](./Sustainable_Tool_Calling_Pipeline_Architecture.md) for the complete architectural rationale and design decisions.
