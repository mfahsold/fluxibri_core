---
title: "Cognee Persona Validation Guide"
summary: "Konkrete Nutzungsszenarien für Admins, Devs und Enduser mit Cognee"
updated: 2026-03-06
---

# Cognee Persona Validation Guide

Dieses Dokument zeigt konkrete Workflows für die drei Fluxibri User-Rollen mit der neuen Cognee-Integration.

---

## 1. Admins: Infrastructure & Operations

### 1.1 Monitoring Cognee Health

**Ziel:** Sicherstellen, dass die Knowledge Engine funktioniert und performant ist.

**Tools:**
- Docker Compose (local)
- kubectl (cluster)
- Prometheus + Grafana (monitoring)

**Workflow:**

```bash
# Local Development (Docker Compose)
# ====================================

# 1. Check Cognee Status
docker logs fluxibri-cognee-mcp --tail 50

# Expected output:
# INFO: Started server process
# INFO: Listening at: http://:::8000

# 2. Verify SSE Endpoint
curl -N http://localhost:8000/sse

# Expected: Streaming connection (Server-Sent Events)
# HTTP/1.1 200 OK
# content-type: text/event-stream

# 3. Check Resource Usage
docker stats fluxibri-cognee-mcp --no-stream

# Baseline expectations:
# - RAM: 200-500 MB (idle)
# - CPU: <5% (idle), 20-50% (active cognify)

# 4. Verify Data Persistence
docker exec fluxibri-cognee-mcp ls -lh /.cognee_data/

# Expected: SQLite database file (or Postgres connection in production)


# Production Cluster (K3s)
# ========================

# 1. Check Pod Status
kubectl get pods -n cognee -l app=cognee-mcp

# Expected: Running, 1/1 Ready

# 2. View Logs
kubectl logs -n cognee -l app=cognee-mcp --tail=100 --follow

# 3. Port-Forward for Testing
kubectl port-forward -n cognee svc/cognee-mcp 8000:8000

# Then test SSE endpoint locally
curl -N http://localhost:8000/sse

# 4. Check Persistent Volume
kubectl get pvc -n cognee

# Expected: cognee-data PVC bound
```

### 1.2 Backup & Restore Strategy

**Current Setup (SQLite):**

```bash
# Backup (Development)
# ====================

# 1. Stop Cognee temporarily (ensures clean state)
docker stop fluxibri-cognee-mcp

# 2. Create backup
docker run --rm \
  -v fluxibri_cognee-data:/.cognee_data \
  -v $(pwd)/backups:/backups \
  alpine tar czf /backups/cognee_backup_$(date +%Y%m%d_%H%M%S).tar.gz /.cognee_data

# 3. Restart Cognee
docker start fluxibri-cognee-mcp

# Restore (Development)
# ======================

# 1. Stop Cognee
docker stop fluxibri-cognee-mcp

# 2. Extract backup
docker run --rm \
  -v fluxibri_cognee-data:/.cognee_data \
  -v $(pwd)/backups:/backups \
  alpine sh -c "cd / && tar xzf /backups/cognee_backup_TIMESTAMP.tar.gz"

# 3. Restart Cognee
docker start fluxibri-cognee-mcp
```

**Production Setup (Postgres):**

```bash
# Will be added in Phase 2 (Q1 2026)
# Standard postgres backup workflow:
# - pg_dump for logical backups
# - WAL archiving for PITR (Point-in-Time Recovery)
# - Graph export via Cognee CLI
```

### 1.3 Performance Tuning

**Key Metrics to Monitor:**

| Metric | Threshold | Action |
|--------|-----------|--------|
| RAM Usage | >2GB | Scale up replicas or increase memory limit |
| CPU Usage (sustained) | >70% | Optimize chunking size or add workers |
| Cognify Duration | >5 min for 100 docs | Tune LLM provider or enable batch processing |
| Query Latency | >3s average | Add caching layer or optimize graph queries |

**Cognee Configuration Tuning:**

```python
# config/cognee_tuning.py (Example for advanced admins)

import cognee

# Adjust chunking for performance
await cognee.configure(
    chunking_strategy="semantic",  # vs. "fixed_size" (default)
    chunk_size=1024,                # Larger chunks = fewer embeddings = faster
    chunk_overlap=256,              # More overlap = better context, slower
)

# Batch processing for large ingests
await cognee.add(
    documents=large_document_list,
    batch_size=50  # Process in batches to avoid memory spikes
)
```

### 1.3 Multi-User Mode Configuration

**Ziel:** Isolierte Datensätze für OpenWebUI-Nutzer bereitstellen (Enterprise-Feature).

**Dokumentation:** [Cognee Multi-User Mode Overview](https://docs.cognee.ai/core-concepts/multi-user-mode/multi-user-mode-overview)

**Activation:**

Ab Cognee v0.5.0+ ist Multi-User Mode standardmäßig aktiviert via:

```yaml
# deploy/compose/docker-compose.yml (bereits konfiguriert)
environment:
  - ENABLE_BACKEND_ACCESS_CONTROL=true
```

**Features:**

1. **Isolated Search:** Nutzer sehen nur ihre eigenen Datensätze
2. **Dataset-Scoped Operations:** `cognee.add()`, `cognee.search()`, `cognee.prune()` arbeiten nur auf erlaubten Datasets
3. **Granular Permissions:** Read/Write Access Control per Dataset
4. **Automatic Routing:** Database/Storage selection basierend auf User+Dataset

**Integration mit OpenWebUI:**

```python
# Example: OpenWebUI webhook/plugin integration

import cognee
from openwebui.models import User

async def process_user_query(user_id: str, query: str):
    """
    Process OpenWebUI user query with isolated Cognee context.
    
    Args:
        user_id: OpenWebUI user identifier
        query: User's search query
        
    Returns:
        Search results scoped to user's datasets
    """
    
    # 1. Authenticate user context
    # Cognee automatically enforces isolation based on authenticated user
    cognee_client = cognee.Client(
        user_id=user_id,  # Pass OpenWebUI user ID
        # Dataset permissions are fetched from Cognee's permission system
    )
    
    # 2. Search only within user's accessible datasets
    results = await cognee_client.search(
        query=query,
        top_k=10,
        # Cognee filters results to only user's datasets automatically
    )
    
    return results


async def ingest_user_document(user_id: str, document_path: str):
    """
    Ingest document into user-specific dataset.
    
    Args:
        user_id: Owner of the document
        document_path: Path to document file
    """
    
    # Create user-scoped client
    cognee_client = cognee.Client(user_id=user_id)
    
    # Add to user's personal dataset
    await cognee_client.add(
        dataset_id=f"user_{user_id}_personal",
        data_source=document_path
    )
    
    # Cognify (build knowledge graph)
    await cognee_client.cognify()
```

**Testing Multi-User Isolation:**

```bash
# Test User A uploads document
curl -X POST http://localhost:8000/add \
  -H "X-User-ID: alice" \
  -F "file=@alice_private_doc.pdf" \
  -F "dataset_id=alice_personal"

# Test User B uploads different document
curl -X POST http://localhost:8000/add \
  -H "X-User-ID: bob" \
  -F "file=@bob_private_doc.pdf" \
  -F "dataset_id=bob_personal"

# Verify isolation: Alice searches
curl -X POST http://localhost:8000/search \
  -H "X-User-ID: alice" \
  -H "Content-Type: application/json" \
  -d '{"query": "confidential project"}'

# Expected: Only results from alice_private_doc.pdf
# Bob's documents should NOT appear in results

# Verify isolation: Bob searches
curl -X POST http://localhost:8000/search \
  -H "X-User-ID: bob" \
  -H "Content-Type: application/json" \
  -d '{"query": "confidential project"}'

# Expected: Only results from bob_private_doc.pdf
# Alice's documents should NOT appear
```

### 1.4 Visual Graph Deployment

**Ziel:** Interaktive Visualisierung der Knowledge Graphs für Endnutzer.

**Architecture:**

```
┌─────────────┐         ┌──────────────────┐         ┌──────────────┐
│  OpenWebUI  │ ──────> │ Cognee Graph     │ ──────> │  Cognee MCP  │
│  (Frontend) │  HTTP   │ Visualizer       │  Python │  (Backend)   │
└─────────────┘         │  (Port 8001)     │   API   └──────────────┘
                        └──────────────────┘
                                │
                                ▼
                        Interactive HTML
                        (D3.js/Vis.js Graph)
```

**Deployment:**

```bash
# Local Development (Docker Compose)
# ===================================

# 1. Build and start graph visualizer
docker-compose --profile cognee up -d cognee-graph-visualizer

# 2. Verify service
curl http://localhost:8001/health

# Expected:
# {
#   "status": "healthy",
#   "cognee_backend": "reachable",
#   "service": "cognee-graph-visualizer"
# }

# 3. View user's graph
# Open browser to: http://localhost:8001/graphs/{user_id}
# Example: http://localhost:8001/graphs/alice
```

**API Endpoints:**

```bash
# Get interactive graph HTML (for embedding in OpenWebUI)
GET /graphs/{user_id}?dataset_id={optional_dataset}

# Generate graph visualization (POST with custom filters)
POST /visualize
Content-Type: application/json

{
  "user_id": "alice",
  "dataset_id": "alice_personal",  // optional
  "graph_id": "specific_graph"     // optional
}

# Get graph metadata (node/edge counts)
GET /api/graphs/{user_id}?dataset_id={optional_dataset}

# Response:
{
  "html_url": "/graphs/alice?dataset_id=alice_personal",
  "graph_id": "users/alice/datasets/alice_personal",
  "node_count": 42,
  "edge_count": 87
}
```

**Integration Examples:**

```python
# OpenWebUI plugin: Add "View Knowledge Graph" button

from fastapi import APIRouter
import httpx

router = APIRouter()

@router.get("/user/{user_id}/graph")
async def show_user_graph(user_id: str):
    """
    Embed Cognee graph visualization in OpenWebUI interface.
    
    Returns iframe-embeddable HTML.
    """
    
    # Fetch graph HTML from visualizer service
    async with httpx.AsyncClient() as client:
        response = await client.get(
            f"http://cognee-graph-visualizer:8001/graphs/{user_id}"
        )
        
    if response.status_code == 200:
        return {
            "html_content": response.text,
            "embed_url": f"http://localhost:8001/graphs/{user_id}"
        }
    else:
        return {"error": "Graph not found or not accessible"}
```

```html
<!-- OpenWebUI Frontend: Embed graph in chat sidebar -->

<div class="knowledge-graph-panel">
  <h3>Your Knowledge Graph</h3>
  <iframe 
    src="http://localhost:8001/graphs/{{ current_user.id }}"
    width="100%"
    height="600px"
    frameborder="0"
    sandbox="allow-scripts allow-same-origin"
  ></iframe>
</div>
```

**Graph Visualization Features (Cognee Built-in):**

- **Interactive Nodes:** Click to expand, drag to reposition
- **Zoom/Pan:** Mouse wheel zoom, click-drag to pan
- **Edge Tooltips:** Hover over edges to see relationship types
- **Search Filter:** Find specific entities in the graph
- **Layout Algorithms:** Force-directed, hierarchical, radial
- **Export:** Save as PNG, SVG, or JSON

**Production Considerations:**

```yaml
# Production deployment with proper resource limits

cognee-graph-visualizer:
  deploy:
    resources:
      limits:
        cpus: '2'         # Graph rendering can be CPU-intensive
        memory: 2G        # Large graphs need more RAM
    replicas: 2           # HA for production
  environment:
    - COGNEE_API_URL=http://cognee-mcp:8000
    - CACHE_GRAPHS=true   # Cache rendered graphs for performance
    - MAX_NODES=1000      # Limit graph size for browser performance
```

---

## 2. Devs: Integration & Custom Workflows

### 2.1 Basic Python Integration

**Use Case:** Custom script zum automatischen Ingesten von Confluence Pages

```python
#!/usr/bin/env python3
"""
File: scripts/ingest_confluence.py
Purpose: Fetch Confluence pages and add to Cognee knowledge base
"""

import asyncio
import cognee
from atlassian import Confluence  # pip install atlassian-python-api

async def ingest_confluence_space(space_key: str):
    """Fetch all pages from a Confluence space and cognify them."""
    
    # 1. Setup Confluence API
    confluence = Confluence(
        url='https://your-company.atlassian.net',
        username='your-email@company.com',
        password='your-api-token'
    )
    
    # 2. Fetch all pages in space
    pages = confluence.get_all_pages_from_space(space_key, expand='body.storage')
    
    # 3. Extract text content
    documents = []
    for page in pages:
        title = page['title']
        content = page['body']['storage']['value']  # HTML content
        
        # Convert HTML to text (basic cleanup)
        from html import unescape
        import re
        text = unescape(content)
        text = re.sub('<[^<]+?>', '', text)  # Strip tags
        
        documents.append({
            'metadata': {
                'source': 'confluence',
                'space': space_key,
                'page_id': page['id'],
                'title': title,
                'url': f"https://your-company.atlassian.net/wiki/spaces/{space_key}/pages/{page['id']}"
            },
            'content': text
        })
    
    # 4. Add to Cognee
    print(f"Adding {len(documents)} Confluence pages to Cognee...")
    await cognee.add(documents)
    
    # 5. Build knowledge graph
    print("Cognifying documents (this may take a few minutes)...")
    await cognee.cognify()
    
    # 6. Apply memory algorithms
    print("Applying memory algorithms...")
    await cognee.memify()
    
    print(f"✅ Successfully ingested {len(documents)} pages from {space_key}")

# Run
if __name__ == '__main__':
    asyncio.run(ingest_confluence_space("FLUXIBRI"))
```

### 2.2 Custom Knowledge Tasks

**Use Case:** Extrahiere spezifische Entitäten (z.B. Hardware-Specs) mit Custom Pipeline

```python
#!/usr/bin/env python3
"""
File: cognee_custom_tasks/extract_hardware_specs.py
Purpose: Custom Cognee task to extract GPU/CPU specs from technical docs
"""

from cognee.tasks import Task
from typing import List, Dict
import re

class HardwareSpecsExtractor(Task):
    """Custom task to extract hardware specifications."""
    
    async def run(self, chunks: List[Dict]) -> List[Dict]:
        """
        Extract hardware info from document chunks.
        
        Args:
            chunks: List of text chunks with metadata
            
        Returns:
            List of extracted entities with relationships
        """
        entities = []
        
        for chunk in chunks:
            text = chunk['content']
            
            # Extract GPU info
            gpu_pattern = r'(AMD|NVIDIA|Qualcomm)\s+([\w\-]+)\s+(?:GPU|Graphics)'
            gpu_matches = re.finditer(gpu_pattern, text, re.IGNORECASE)
            
            for match in gpu_matches:
                vendor = match.group(1)
                model = match.group(2)
                
                entities.append({
                    'type': 'GPU',
                    'name': f"{vendor} {model}",
                    'vendor': vendor,
                    'model': model,
                    'source_chunk_id': chunk['id'],
                    'relationships': [
                        {'type': 'MENTIONED_IN', 'target': chunk['document_id']}
                    ]
                })
            
            # Extract CPU info
            cpu_pattern = r'(\d+)\s*(?:cores?|CPUs?)\s*(?:@|at)?\s*(\d+\.?\d*)\s*(?:GHz)?'
            cpu_matches = re.finditer(cpu_pattern, text, re.IGNORECASE)
            
            for match in cpu_matches:
                cores = match.group(1)
                freq = match.group(2)
                
                entities.append({
                    'type': 'CPU',
                    'name': f"{cores}-core CPU @ {freq}GHz",
                    'cores': int(cores),
                    'frequency_ghz': float(freq),
                    'source_chunk_id': chunk['id'],
                    'relationships': [
                        {'type': 'MENTIONED_IN', 'target': chunk['document_id']}
                    ]
                })
        
        return entities

# Register custom task in Cognee pipeline
# ==========================================

import cognee

async def run_custom_pipeline():
    # Add documents
    await cognee.add(["path/to/fluxibri_hardware_docs/"])
    
    # Run cognify with custom task
    await cognee.cognify(
        custom_tasks=[HardwareSpecsExtractor()]
    )
    
    # Query for hardware
    results = await cognee.search("What GPUs does Fluxibri support?")
    
    # Results will include structured hardware entities from graph
    for result in results:
        print(result)

asyncio.run(run_custom_pipeline())
```

### 2.3 MCP Integration for AI Agents

**Use Case:** Cline/Cursor Agent fragt Cognee nach Fluxibri-internem Wissen

```json
// File: .cursor/mcp_config.json (or ~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json)
{
  "mcpServers": {
    "fluxibri-cognee": {
      "command": "docker",
      "args": [
        "exec",
        "-i",
        "fluxibri-cognee-mcp",
        "python",
        "-m",
        "cognee_mcp"
      ],
      "env": {
        "COGNEE_DB_PATH": "/.cognee_data/cognee.db"
      }
    }
  }
}
```

**Agent Workflow:**

```python
# Agent uses MCP tool "cognee_search" automatically

# User prompt to Cline:
# "What is the difference between Eco and Performance tier in Fluxibri?"

# Agent internal process:
# 1. Detect knowledge query
# 2. Call MCP tool: cognee_search("Eco vs Performance tier")
# 3. Receive structured graph answer
# 4. Format response for user

# Agent response:
# """
# Based on the Fluxibri knowledge base:
# 
# Eco Tier:
# - Model: Qwen 0.5B
# - CPU: 10m request, 100m limit
# - Use case: Simple queries, fast verification
# 
# Performance Tier:
# - Model: Qwen 2B-VL (Vision-capable)
# - CPU: 1 CPU request, 16 CPU limit
# - Use case: Coding, image analysis
# 
# Relationship: Performance tier is 10x more resource-intensive but supports vision tasks.
# Source: deploy/k3s/llama-box/server-eco.yaml, server-performance.yaml
# """
```

---

## 3. Enduser: Self-Service Knowledge Access

### 3.1 Document Upload & Search (Open WebUI)

**Workflow:**

1. **Upload Document**
   - Enduser navigates to Open WebUI (http://localhost:3000)
   - Clicks "Upload File" button
   - Selects `company_policy.pdf`
   - File is uploaded to `/app/uploads/`

2. **Automatic Cognify** (Background Process)
   - Cognee detects new file
   - Extracts text, creates chunks
   - Generates embeddings
   - Builds knowledge graph
   - Progress visible in UI: "Processing... (2/5 steps complete)"

3. **Query Knowledge Base**
   - Enduser types: "What is the vacation policy for remote workers?"
   - Open WebUI sends query to Cognee via MCP
   - Cognee performs:
     - Vector search (semantic similarity)
     - Graph traversal (finds related policies)
     - Re-ranking (most relevant chunks)
   - Returns answer with sources

**Example Output:**

```
🤖 Assistant:

Based on the uploaded company policy document:

**Remote workers are entitled to:**
- 25 days of paid vacation per year (same as office workers)
- Flexible scheduling for international holidays
- Additional 5 "work-from-anywhere" days

**Related policies:**
- [Sick Leave Policy] → Remote workers must notify via Slack within 2 hours
- [Equipment Policy] → Laptop must be returned during extended leave (>2 weeks)

📄 Sources:
- company_policy.pdf (Page 12, Section 4.3)
- remote_work_addendum.pdf (Page 3)

🔗 Knowledge Graph shows these policies are connected via "APPLIES_TO: Remote Workers"
```

### 3.2 Multi-Hop Reasoning Example

**User Query:** "Which GPU nodes can run the Performance tier model?"

**Traditional RAG Response:**
```
The Performance tier uses Qwen 2B-VL model.
(Source: server-performance.yaml)
```
❌ **Problem:** Doesn't answer the GPU question

**Cognee GraphRAG Response:**
```
The following GPU nodes can run the Performance tier (Qwen 2B-VL):

1. **codeai-worker-amd64-gpu** (AMD ROCm)
   - GPU: AMD Radeon RX 6800
   - VRAM: 16GB
   - Status: ✅ Active

2. **jetson-worker** (NVIDIA Tegra)
   - GPU: NVIDIA Jetson AGX Orin
   - VRAM: 32GB
   - Status: ✅ Active

**Reasoning Path:**
server-performance.yaml → REQUIRES → GPU Support
  → SATISFIED_BY → [AMD ROCm, NVIDIA CUDA]
    → RUNS_ON → [codeai-worker-amd64-gpu, jetson-worker]

📄 Sources:
- deploy/k3s/llama-box/server-performance.yaml (resource requirements)
- deploy/k3s/CLUSTER_STATE.md (GPU node inventory)
```
✅ **Benefit:** Multi-hop graph traversal connects multiple documents

### 3.3 Graph Visualization (Future: Cognee Frontend)

**Planned for Q2 2026:**

```bash
# Deploy Cognee Frontend
docker run -d \
  --name cognee-frontend \
  -p 3001:3000 \
  -e COGNEE_API_URL=http://cognee-mcp:8000 \
  cognee/cognee-frontend:latest
```

**Enduser Benefit:**
- Visual exploration of knowledge graph
- Interactive node/edge inspection
- Filter by document type, date, relevance
- Export subgraphs for presentations

---

## 4. Cross-Persona Collaboration Scenarios

### Scenario 1: Dev writes feature → Admin deploys → Enduser uses

**Context:** New GPU node added to cluster

**Dev Workflow:**
1. Update `CLUSTER_STATE.md` with new node specs
2. Run custom Cognee pipeline to extract hardware info:
   ```python
   await cognee.add(["deploy/k3s/CLUSTER_STATE.md"])
   await cognee.cognify(custom_tasks=[HardwareSpecsExtractor()])
   ```
3. Commit changes to git

**Admin Workflow:**
1. Deploy new GPU node
2. Verify Cognee indexed the changes:
   ```bash
   curl -X POST http://localhost:8000/search \
     -H "Content-Type: application/json" \
     -d '{"query": "What is the newest GPU node?"}'
   ```
3. Monitor resource usage

**Enduser Workflow:**
1. Ask in Open WebUI: "Can I run image generation now?"
2. Cognee answers:
   ```
   Yes! The new NVIDIA A100 node (added March 5, 2026) supports image generation.
   
   Available models:
   - Stable Diffusion XL (recommended)
   - DALL-E 3 (via cloud burst)
   
   Request access: #gpu-queue channel in Slack
   ```

### Scenario 2: Enduser provides feedback → Dev adjusts → Admin monitors

**Context:** Enduser reports slow search queries

**Enduser Action:**
1. Reports in Slack: "Knowledge search takes 10+ seconds"
2. Admin investigates logs

**Dev Action:**
1. Analyzes Cognee telemetry
2. Identifies issue: Too many graph hops (default: 3, causes timeout)
3. Adjusts configuration:
   ```python
   await cognee.configure(
       retrieval_max_hops=2,  # Reduce from 3 to 2
       enable_caching=True     # Add Redis cache
   )
   ```
4. Deploys update

**Admin Action:**
1. Monitors query latency after change
2. Confirms improvement: Average 10s → 2s
3. Documents tuning in runbook

---

## 5. Validation Checklist

### Admin Validation
- [ ] Cognee container runs without errors
- [ ] SSE endpoint responds correctly
- [ ] Resource usage within acceptable limits (<1GB RAM idle)
- [ ] Backup/restore procedure documented and tested
- [ ] Prometheus metrics ingested (after production deployment)

### Dev Validation
- [ ] Python SDK integration working (>= cognee 0.5.4)
- [ ] Custom task pipeline executes successfully
- [ ] MCP integration tested with AI agent (Cline/Cursor)
- [ ] CI/CD pipeline includes Cognee health check
- [ ] Documentation updated in `docs/2_how-to/integrate/`

### Enduser Validation
- [ ] File upload in Open WebUI triggers automatic cognify
- [ ] Search queries return relevant results (<3s latency)
- [ ] Multi-hop reasoning works (tested with 5 complex queries)
- [ ] Source attribution visible (links to original documents)
- [ ] Graph visualization accessible (after frontend deployment)

---

## 6. Troubleshooting Guide

### Common Issues

#### Issue 1: Cognee not responding to MCP requests

**Symptoms:**
```bash
curl -N http://localhost:8000/sse
# Timeout or connection refused
```

**Diagnosis:**
```bash
docker logs fluxibri-cognee-mcp | tail -50

# Look for:
# - Port binding errors
# - LLM API key failures
# - Database connection issues
```

**Solution:**
```bash
# Check environment variables
docker exec fluxibri-cognee-mcp env | grep -E 'LLM|DB'

# Verify LiteLLM is reachable
docker exec fluxibri-cognee-mcp curl -s http://litellm:4000/health

# Restart with verbose logging
docker restart fluxibri-cognee-mcp
```

#### Issue 2: Cognify takes >10 minutes for 100 documents

**Diagnosis:**
```python
# Check chunking configuration
import cognee
config = await cognee.get_config()
print(config['chunking_strategy'])  # Should be 'semantic' for performance
```

**Solution:**
```python
# Optimize chunking
await cognee.configure(
    chunking_strategy="fixed_size",  # Faster than semantic
    chunk_size=1024,                 # Larger chunks = fewer embeddings
    batch_size=100                   # Process in parallel
)
```

#### Issue 3: Search returns irrelevant results

**Diagnosis:**
```bash
# Check if memify was run
docker exec fluxibri-cognee-mcp \
  python -c "import cognee; print(cognee.check_memory_algorithms())"
```

**Solution:**
```python
# Re-run memory algorithms
await cognee.memify()

# Or force rebuild
await cognee.prune()  # Clear existing graph
await cognee.add(documents)
await cognee.cognify()
await cognee.memify()
```

---

## 7. Next Steps

### For Admins
1. Review [Cognee_Integration_Strategy.md](../../4_explanation/Cognee_Integration_Strategy.md) for production deployment plan
2. Set up Prometheus monitoring for Cognee metrics
3. Configure automated backups (daily SQLite snapshots)

### For Devs
1. Explore [Cognee Custom Tasks Documentation](https://docs.cognee.ai/guides/custom-tasks-pipelines)
2. Implement hardware specs extractor (see section 2.2)
3. Integrate Cognee search into existing APIs

### For Endusers
1. Test document upload in Open WebUI
2. Provide feedback on search quality
3. Request access to graph visualization UI (Q2 2026)

---

**Version:** 1.0  
**Last Updated:** 2026-03-06  
**Validated by:** Fluxibri Core Team  
**Status:** ✅ Ready for Testing
