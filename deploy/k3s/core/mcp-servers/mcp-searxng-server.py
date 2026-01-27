#!/usr/bin/env python3
"""
MCP Server for SearXNG - Local Web Search Integration
Enables AI agents to perform private web searches using locally-hosted SearXNG
Protocol: Model Context Protocol (MCP) over stdio  
"""

import asyncio
import httpx
import logging
import os
import sys
from mcp.server import Server
from mcp.server.stdio import stdio_server
from mcp.types import Tool, TextContent

# SearXNG Configuration (defaults to cross-namespace FQDN)
SEARXNG_HOST = os.getenv("SEARXNG_HOST", "http://searxng.search.svc.cluster.local")
SEARXNG_TIMEOUT = int(os.getenv("SEARXNG_TIMEOUT", "30"))
LOG_LEVEL = os.getenv("LOG_LEVEL", "INFO").upper()

# Configure logging
logging.basicConfig(
    level=LOG_LEVEL,
    format='[%(asctime)s] %(name)s - %(levelname)s - %(message)s',
    stream=sys.stderr
)
logger = logging.getLogger(__name__)


def create_app():
    """Create and configure the MCP server"""
    server = Server("mcp-searxng")
    
    @server.list_tools()
    async def list_tools():
        search_tool = Tool(
            name="search",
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
        )
        return [
            search_tool,
            Tool(
                name="web_search",
                description="Search the web using SearXNG (privacy-preserving, local search)",
                inputSchema=search_tool.inputSchema,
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
    async def call_tool(name: str, arguments: dict):
        """Handle tool calls"""
        try:
            if name in ["search", "web_search"]:
                return await handle_web_search(arguments)
            elif name == "search_health":
                return await handle_search_health(arguments)
            else:
                return [TextContent(type="text", text=f"Unknown tool: {name}")]
        except Exception as e:
            logger.error(f"Tool error: {str(e)}", exc_info=True)
            return [TextContent(type="text", text=f"Error: {str(e)}")]
    
    return server


async def handle_web_search(arguments: dict):
    """Perform web search using SearXNG"""
    try:
        query = arguments.get("query", "").strip()
        if not query:
            return [TextContent(type="text", text="Error: query parameter is required")]
        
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
        
        return [TextContent(type="text", text=text)]
        
    except Exception as e:
        logger.error(f"Search error: {str(e)}", exc_info=True)
        return [TextContent(type="text", text=f"Search error: {str(e)}")]


async def handle_search_health(arguments: dict):
    """Check SearXNG health status"""
    try:
        async with httpx.AsyncClient(timeout=5) as client:
            response = await client.get(
                f"{SEARXNG_HOST}/search",
                params={"q": "healthcheck", "format": "json", "lang": "en", "safesearch": 0},
            )
            response.raise_for_status()
            data = response.json()

        engines = len(data.get("results", []))
        text = """# SearXNG Status ✓

- **Status**: Healthy (search endpoint reachable)
- **Sample results**: {engines} items returned
"""
        return [TextContent(type="text", text=text)]

    except Exception as e:
        logger.error(f"Health check error: {str(e)}", exc_info=True)
        return [TextContent(type="text", text=f"SearXNG unavailable: {str(e)}")]


async def main():
    """Main entry point for stdio transport"""
    logger.info("Starting SearXNG MCP Server")
    logger.info(f"SearXNG endpoint: {SEARXNG_HOST}")
    
    server = create_app()
    
    # Use stdio_server to handle stdin/stdout properly
    async with stdio_server() as (read_stream, write_stream):
        logger.info("MCP Server ready (listening on stdio)")
        await server.run(read_stream, write_stream, server.create_initialization_options())


if __name__ == "__main__":
    asyncio.run(main())
