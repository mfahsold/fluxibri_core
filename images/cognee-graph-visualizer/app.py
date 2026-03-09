"""
Cognee Graph Visualizer - FastAPI Service

Provides HTTP endpoints for visualizing Cognee knowledge graphs.
Integrates with Cognee's visualize_graph() API.

Endpoints:
- GET /health - Health check
- POST /visualize - Generate interactive graph HTML
- GET /graphs/{user_id} - Get user's graph visualization
"""

from fastapi import FastAPI, HTTPException, Request
from fastapi.responses import HTMLResponse, JSONResponse, RedirectResponse
from pydantic import BaseModel
from typing import Optional
from fastapi.middleware.cors import CORSMiddleware
import logging
import time
import os
import httpx

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s - %(name)s - %(levelname)s - %(message)s'
)
logger = logging.getLogger("graph-visualizer")

app = FastAPI(
    title="Cognee Graph Visualizer",
    description="Visual graph interface for Cognee knowledge base",
    version="1.0.1"
)

# Add CORS for local development
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

@app.middleware("http")
async def log_requests(request: Request, call_next):
    start_time = time.time()
    response = await call_next(request)
    duration = time.time() - start_time
    logger.info(f"Method: {request.method} Path: {request.url.path} Status: {response.status_code} Duration: {duration:.4f}s")
    return response

@app.on_event("startup")
async def startup_event():
    logger.info("Cognee Graph Visualizer starting up...")
    logger.info(f"COGNEE_API_URL: {os.getenv('COGNEE_API_URL', 'undetermined')}")

# Configuration
COGNEE_API_URL = os.getenv("COGNEE_API_URL", "http://cognee-mcp:8000")


class GraphRequest(BaseModel):
    """Request model for graph visualization"""
    user_id: str
    dataset_id: Optional[str] = None
    graph_id: Optional[str] = None


class GraphResponse(BaseModel):
    """Response model for graph data"""
    html_url: str
    graph_id: str
    node_count: int
    edge_count: int


@app.get("/")
async def root_redirect():
    """Redirect root to the default graph view instead of health check."""
    return RedirectResponse(url="/graphs/anonymous")


@app.get("/health")
async def health_check():
    """Health check endpoint"""
    try:
        async with httpx.AsyncClient() as client:
            response = await client.get(f"{COGNEE_API_URL}/health", timeout=5.0)
            cognee_healthy = response.status_code == 200
    except Exception as e:
        logger.error(f"Cognee health check failed: {e}")
        cognee_healthy = False
    
    return {
        "status": "healthy" if cognee_healthy else "degraded",
        "cognee_backend": "reachable" if cognee_healthy else "unreachable",
        "service": "cognee-graph-visualizer"
    }


@app.post("/visualize", response_class=HTMLResponse)
async def visualize_graph(request: GraphRequest):
    """
    Generate interactive graph visualization HTML.
    
    This endpoint uses Cognee's visualize_graph() API to create
    an interactive HTML visualization of the user's knowledge graph.
    
    Args:
        request: Graph request with user_id and optional dataset/graph filters
        
    Returns:
        HTML page with interactive graph visualization
    """
    try:
        # Import cognee SDK (lazy import to handle connection issues)
        try:
            from cognee.api.v1.visualize import visualize_graph
        except ImportError:
            raise HTTPException(
                status_code=500,
                detail="Cognee SDK not properly installed"
            )
        
        # Construct graph path based on user and dataset
        graph_path = f"users/{request.user_id}"
        if request.dataset_id:
            graph_path += f"/datasets/{request.dataset_id}"
        if request.graph_id:
            graph_path += f"/graphs/{request.graph_id}"
        
        logger.info(f"Generating graph visualization for path: {graph_path}")
        
        # Generate visualization (this returns HTML string)
        # Note: This is an async call in Cognee v0.5.0+
        html_content = await visualize_graph(graph_path)
        
        if not html_content:
            raise HTTPException(
                status_code=404,
                detail=f"No graph found for path: {graph_path}"
            )
        
        return HTMLResponse(content=html_content)
        
    except HTTPException:
        raise
    except Exception as e:
        logger.error(f"Graph visualization failed: {e}", exc_info=True)
        raise HTTPException(
            status_code=500,
            detail=f"Failed to generate graph visualization: {str(e)}"
        )


@app.get("/graphs/{user_id}", response_class=HTMLResponse)
async def get_user_graph(user_id: str, dataset_id: Optional[str] = None):
    """
    Get graph visualization for a specific user.
    
    Simplified endpoint that accepts user_id as path parameter.
    
    Args:
        user_id: User identifier from OpenWebUI
        dataset_id: Optional dataset filter
        
    Returns:
        HTML page with interactive graph visualization
    """
    request = GraphRequest(user_id=user_id, dataset_id=dataset_id)
    return await visualize_graph(request)


@app.get("/api/graphs/{user_id}", response_model=GraphResponse)
async def get_user_graph_metadata(user_id: str, dataset_id: Optional[str] = None):
    """
    Get metadata about user's graph without rendering HTML.
    
    Useful for API clients that want to check graph stats before fetching visualization.
    
    Args:
        user_id: User identifier
        dataset_id: Optional dataset filter
        
    Returns:
        JSON with graph metadata (node/edge counts, URLs)
    """
    try:
        # Connect to Cognee API to get graph stats
        graph_path = f"users/{user_id}"
        if dataset_id:
            graph_path += f"/datasets/{dataset_id}"
        
        # TODO: Implement actual Cognee API call to get graph stats
        # For now, return placeholder data
        return GraphResponse(
            html_url=f"/graphs/{user_id}{'?dataset_id=' + dataset_id if dataset_id else ''}",
            graph_id=graph_path,
            node_count=0,  # Placeholder
            edge_count=0   # Placeholder
        )
        
    except Exception as e:
        logger.error(f"Failed to get graph metadata: {e}")
        raise HTTPException(
            status_code=500,
            detail=f"Failed to fetch graph metadata: {str(e)}"
        )


@app.api_route("/{path_name:path}", methods=["GET", "POST", "PUT", "DELETE"])
async def catch_all(request: Request, path_name: str):
    logger.warning(f"CATCH-ALL: Unmatched request to path: {path_name} (Full URL: {request.url})")
    return JSONResponse(
        status_code=404,
        content={
            "detail": "Path not found in Cognee Graph Visualizer",
            "path": path_name,
            "suggestion": "Check available routes at /docs"
        }
    )

if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8001)
