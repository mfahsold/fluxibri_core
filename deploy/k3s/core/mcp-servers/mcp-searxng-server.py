#!/usr/bin/env python3
"""
MCP Server for SearXNG - Local Web Search Integration
Enables AI agents to perform private web searches using locally-hosted SearXNG
Protocol: Model Context Protocol (MCP) over stdio
"""

import asyncio
import httpx
import logging
import sys
from mcp.server import Server
from mcp.types import Tool, TextContent, ToolResult

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='[%(asctime)s] %(name)s - %(levelname)s - %(message)s',
    stream=sys.stderr
)
logger = logging.getLogger(__name__)

# SearXNG Configuration
SEARXNG_HOST = "http://searxng.search.svc.cluster.local:8888"
SEARXNG_TIMEOUT = 30


def create_app():
    """Create and configure the MCP server"""
    server = Server("mcp-searxng")
    
    @server.list_tools()
    async def list_tools():
        return [
            Tool(
                name="web_search",
                description="Search the web using SearXNG (privacy-preserving, local search)",
                inputSchema={
                    "type": "object",
                    "properties": {
                        "query": {
                            "type": "string",
                            "description": "Search query",
                        },
                        "lang": {
                            "type": "string",
                            "description": "Language code (default: 'en')",
                            "default": "en",
                        },
                        "safesearch": {
                            "type": "integer",
                            "description": "Safe search level 0-2 (default: 0)",
                            "default": 0,
                            "minimum": 0,
                            "maximum": 2,
                        },
                    },
                    "required": ["query"],
                },
            ),
            Tool(
                name="search_health",
                description="Check SearXNG service health and status",
                inputSchema={
                    "type": "object",
                    "properties": {},
                },
            ),
        ]
    
    @server.call_tool()
    async def call_tool(name: str, arguments: dict) -> ToolResult:
        """Handle tool calls"""
        if name == "web_search":
            return await handle_web_search(arguments)
        elif name == "search_health":
            return await handle_search_health(arguments)
        else:
            return ToolResult(
                content=[TextContent(type="text", text=f"Unknown tool: {name}")],
                is_error=True,
            )
    
    return server


async def handle_web_search(arguments: dict) -> ToolResult:
    """Perform web search using SearXNG"""
    try:
        query = arguments.get("query", "").strip()
        if not query:
            return ToolResult(
                content=[
                    TextContent(
                        type="text", text="Error: query parameter is required"
                    )
                ],
                is_error=True,
            )
        
        lang = arguments.get("lang", "en")
        safesearch = arguments.get("safesearch", 0)
        
        params = {
            "q": query,
            "format": "json",
            "lang": lang,
            "safesearch": safesearch,
        }
        
        logger.info(f"Searching: {query} (lang={lang}, safesearch={safesearch})")
        
        async with httpx.AsyncClient(timeout=SEARXNG_TIMEOUT) as client:
            response = await client.get(
                f"{SEARXNG_HOST}/search",
                params=params,
            )
            response.raise_for_status()
            data = response.json()
        
        # Format results
        results = data.get("results", [])[:10]
        
        if not results:
            text = f"No results found for '{query}'"
        else:
            lines = [f"# Search Results for '{query}'", ""]
            for i, result in enumerate(results, 1):
                title = result.get("title", "Untitled")
                url = result.get("url", "")
                snippet = result.get("content", "")[:200]
                lines.append(f"{i}. **[{title}]({url})**")
                if snippet:
                    lines.append(f"   _{snippet}..._")
                lines.append("")
            text = "\n".join(lines)
        
        return ToolResult(
            content=[TextContent(type="text", text=text)],
            is_error=False,
        )
        
    except Exception as e:
        logger.error(f"Search error: {str(e)}", exc_info=True)
        return ToolResult(
            content=[TextContent(type="text", text=f"Search error: {str(e)}")],
            is_error=True,
        )


async def handle_search_health(arguments: dict) -> ToolResult:
    """Check SearXNG health status"""
    try:
        async with httpx.AsyncClient(timeout=5) as client:
            response = await client.get(f"{SEARXNG_HOST}/status")
            response.raise_for_status()
            data = response.json()
        
        text = f"""# SearXNG Status ✓

- **Status**: Healthy
- **Uptime**: {data.get('uptime', 'N/A')}s
- **Threads**: {data.get('threads', 'N/A')}
- **Engines**: {len(data.get('engines', []))} configured
"""
        return ToolResult(
            content=[TextContent(type="text", text=text)],
            is_error=False,
        )
        
    except Exception as e:
        logger.error(f"Health check error: {str(e)}", exc_info=True)
        return ToolResult(
            content=[TextContent(type="text", text=f"SearXNG unavailable: {str(e)}")],
            is_error=True,
        )


async def main():
    """Main entry point for stdio transport"""
    logger.info("Starting SearXNG MCP Server")
    logger.info(f"SearXNG endpoint: {SEARXNG_HOST}")
    
    server = create_app()
    async with server:
        logger.info("MCP Server ready (listening on stdio)")
        await server.wait_for_shutdown()


if __name__ == "__main__":
    asyncio.run(main())
