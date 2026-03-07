# SearXNG MCP Server - Privacy-First Web Search Integration
# Wraps SearXNG (public metasearch engine) as an MCP tool for Open WebUI

import os
import json
from mcp.server.fastmcp import FastMCP
import httpx

# Initialize FastMCP server
mcp = FastMCP("SearXNG", host=os.environ.get("MCP_HOST", "0.0.0.0"), port=int(os.environ.get("MCP_PORT", 8081)))

SEARXNG_URL = os.environ.get("SEARXNG_URL", "http://localhost:8080")
SEARXNG_HEADERS = {
    "X-Forwarded-For": "127.0.0.1",
    "X-Real-IP": "127.0.0.1",
}

@mcp.tool()
def web_search(query: str, language: str = "en", pageno: int = 1, limit: int = 10) -> str:
    """
    Search the web using SearXNG (privacy-preserving metasearch).
    Aggregates results from multiple search engines: Google, Bing, DuckDuckGo, etc.
    
    :param query: The search query string.
    :param language: Language for search (default: 'en').
    :param pageno: Page number for pagination (default: 1).
    :param limit: Max results to return (default: 10, max 20).
    """
    if not query or len(query.strip()) < 2:
        return "Error: Query must be at least 2 characters."
    
    if limit > 20:
        limit = 20
    
    try:
        # Call SearXNG API
        with httpx.Client(timeout=10.0) as client:
            resp = client.get(
                f"{SEARXNG_URL}/search",
                headers=SEARXNG_HEADERS,
                params={
                    "q": query,
                    "format": "json",
                    "lang": language,
                    "pageno": pageno,
                    "results_on_new_tab": False,
                }
            )
            
        if resp.status_code != 200:
            return f"Search error: HTTP {resp.status_code}"
        
        data = resp.json()
        results = data.get("results", [])
        
        if not results:
            return f"No results found for '{query}'."
        
        # Format results
        formatted = []
        for i, result in enumerate(results[:limit], 1):
            title = result.get("title", "")
            url = result.get("url", "")
            body = result.get("content", "")[:200]  # Truncate to 200 chars
            formatted.append(f"{i}. **{title}**\n   URL: {url}\n   {body}...\n")
        
        return f"**Web Search Results for '{query}' (Page {pageno})**\n\n" + "\n".join(formatted)
    
    except Exception as e:
        return f"Search failed: {str(e)}"


@mcp.tool()
def searxng_health() -> str:
    """
    Check if SearXNG service is healthy and available.
    """
    try:
        with httpx.Client(timeout=5.0) as client:
            resp = client.get(f"{SEARXNG_URL}/", headers=SEARXNG_HEADERS)  # Use / instead of /health
        
        if resp.status_code == 200:
            return "✅ SearXNG is healthy and operational."
        else:
            return f"⚠️ SearXNG returned HTTP {resp.status_code}."
    
    except Exception as e:
        return f"❌ SearXNG is unreachable: {str(e)}"


if __name__ == "__main__":
    import uvicorn
    import logging
    
    logging.basicConfig(level=logging.INFO)
    logger = logging.getLogger("mcp-searxng")
    
    host = os.environ.get("MCP_HOST", "0.0.0.0")
    port = int(os.environ.get("MCP_PORT", 8081))
    
    logger.info(f"Starting SearXNG MCP Server on {host}:{port}")
    logger.info(f"SearXNG backend: {SEARXNG_URL}")
    
    # Create SSE app (Starlette, not FastAPI)
    app = mcp.sse_app()
    
    uvicorn.run(app, host=host, port=port, log_level="info")
