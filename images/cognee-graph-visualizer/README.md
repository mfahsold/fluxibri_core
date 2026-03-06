# Cognee Graph Visualizer

Interactive knowledge graph visualization service for Cognee.

## Overview

This service provides a FastAPI-based HTTP interface to visualize Cognee knowledge graphs. It wraps Cognee's `visualize_graph()` Python API to generate interactive HTML visualizations.

## Features

- **User-Scoped Graphs**: Generate visualizations for specific users (isolated via Multi-User Mode)
- **Dataset Filtering**: View graphs for specific datasets or entire user context
- **Interactive HTML**: Drag nodes, zoom/pan, hover tooltips
- **Health Monitoring**: `/health` endpoint for service monitoring
- **OpenWebUI Integration**: Embeddable iframe for chat interface

## Architecture

```
┌─────────────┐         ┌──────────────────┐         ┌──────────────┐
│  OpenWebUI  │ ──────> │ Graph Visualizer │ ──────> │  Cognee MCP  │
│  (Frontend) │  HTTP   │  (Port 8001)     │  Python │  (Backend)   │
└─────────────┘         └──────────────────┘   API   └──────────────┘
                                │
                                ▼
                        Interactive HTML Graph
                        (D3.js/Vis.js/Cytoscape)
```

## API Endpoints

### Health Check

```bash
GET /health

# Response:
{
  "status": "healthy",
  "cognee_backend": "reachable",
  "service": "cognee-graph-visualizer"
}
```

### Visualize User Graph

```bash
# Get interactive HTML (browser-ready)
GET /graphs/{user_id}?dataset_id={optional_dataset}

# Example:
curl http://localhost:8001/graphs/alice

# Returns: HTML page with interactive graph
```

### Generate Custom Visualization

```bash
POST /visualize
Content-Type: application/json

{
  "user_id": "alice",
  "dataset_id": "alice_personal",  // optional
  "graph_id": "specific_graph"     // optional
}

# Returns: HTML page with filtered graph
```

### Get Graph Metadata

```bash
GET /api/graphs/{user_id}?dataset_id={optional_dataset}

# Response:
{
  "html_url": "/graphs/alice?dataset_id=alice_personal",
  "graph_id": "users/alice/datasets/alice_personal",
  "node_count": 42,
  "edge_count": 87
}
```

## Configuration

Environment variables:

```bash
# Cognee backend URL
COGNEE_API_URL=http://cognee-mcp:8000

# Optional: Graph caching
CACHE_GRAPHS=true

# Optional: Performance limits
MAX_NODES=1000
```

## Deployment

### Docker Compose (Local Development)

```bash
# Build and start
docker-compose --profile cognee up -d cognee-graph-visualizer

# View logs
docker logs -f fluxibri-cognee-graph-visualizer

# Test endpoint
curl http://localhost:8001/health
```

### Kubernetes (Production)

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cognee-graph-visualizer
spec:
  replicas: 2
  template:
    spec:
      containers:
      - name: visualizer
        image: fluxibri/cognee-graph-visualizer:latest
        ports:
        - containerPort: 8001
        env:
        - name: COGNEE_API_URL
          value: "http://cognee-mcp:8000"
        resources:
          limits:
            cpu: "2"
            memory: "2Gi"
```

## Development

### Local Setup

```bash
# Install dependencies
pip install -r requirements.txt

# Run locally
uvicorn app:app --reload --host 0.0.0.0 --port 8001
```

### Testing

```bash
# Unit tests
pytest tests/

# Integration test with Cognee
curl -X POST http://localhost:8001/visualize \
  -H "Content-Type: application/json" \
  -d '{"user_id": "test_user"}'
```

## Integration with OpenWebUI

### Iframe Embedding

```html
<iframe 
  src="http://localhost:8001/graphs/{{ user.id }}"
  width="100%"
  height="600px"
  frameborder="0"
  sandbox="allow-scripts allow-same-origin"
></iframe>
```

### Python Plugin

```python
from fastapi import APIRouter
import httpx

router = APIRouter()

@router.get("/user/{user_id}/graph")
async def show_graph(user_id: str):
    async with httpx.AsyncClient() as client:
        response = await client.get(
            f"http://cognee-graph-visualizer:8001/graphs/{user_id}"
        )
    return {"html": response.text}
```

## Graph Features

Cognee's built-in visualization includes:

- **Interactive Nodes**: Click to expand, drag to reposition
- **Zoom/Pan**: Mouse wheel zoom, click-drag pan
- **Edge Tooltips**: Hover for relationship details
- **Search**: Find entities by name
- **Layouts**: Force-directed, hierarchical, radial
- **Export**: PNG, SVG, JSON formats

## Troubleshooting

### Graph not loading

```bash
# Check Cognee backend is reachable
curl http://cognee-mcp:8000/health

# Check visualizer logs
docker logs fluxibri-cognee-graph-visualizer

# Verify user has data
curl http://localhost:8001/api/graphs/{user_id}
```

### Performance issues with large graphs

```yaml
# Limit graph size in docker-compose.yml
environment:
  - MAX_NODES=500  # Reduce from default 1000
```

### Browser rendering slow

- Use Chrome/Firefox (better WebGL support)
- Enable hardware acceleration
- Reduce graph complexity via dataset filtering

## Security

- **User Isolation**: Graphs are filtered by Cognee's Multi-User Mode
- **No Authentication**: Assumes trusted internal network (add auth layer for production)
- **Iframe Sandboxing**: Use `sandbox` attribute for embedding

## Performance

- **Graph Caching**: Rendered graphs are cached (optional)
- **Lazy Loading**: Large graphs load nodes progressively
- **Resource Limits**: Configure CPU/memory based on expected graph size

## Roadmap

- [ ] Real-time updates via WebSocket
- [ ] Graph diff view (show changes over time)
- [ ] Collaborative editing (multi-user graph manipulation)
- [ ] Advanced filters (by entity type, relationship strength)
- [ ] Export to Gephi, Neo4j formats

## License

MIT (same as Fluxibri Core)

## References

- [Cognee Documentation](https://docs.cognee.ai/)
- [Cognee Graph Visualization](https://docs.cognee.ai/core-concepts/cognee-graph/graph-visualization)
- [Multi-User Mode](https://docs.cognee.ai/core-concepts/multi-user-mode/multi-user-mode-overview)
