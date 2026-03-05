"""
Web Search Native Tool for Open WebUI
Integrates SearXNG (privacy-preserving) web search
"""
import subprocess
import os
import json
from pydantic import BaseModel, Field
import httpx


class Tools:
    class Valves(BaseModel):
        SEARXNG_URL: str = Field(
            default="http://localhost:8888",
            description="URL for SearXNG instance"
        )
        MAX_RESULTS: int = Field(
            default=5,
            description="Maximum results to return per search"
        )
        TIMEOUT: int = Field(
            default=10,
            description="Search timeout in seconds"
        )

    def __init__(self):
        self.valves = self.Valves()

    def web_search(self, query: str, language: str = "en", max_results: int = None) -> str:
        """
        Search the web using SearXNG (privacy-preserving metasearch).
        Aggregates results from Google, Bing, DuckDuckGo, and other search engines.
        
        :param query: The search query
        :param language: Language code (e.g., 'en', 'de', 'fr')
        :param max_results: Override max results (uses valve setting if not specified)
        """
        if not query or len(query.strip()) < 2:
            return "Error: Query must be at least 2 characters."
        
        max_res = max_results or self.valves.MAX_RESULTS
        if max_res > 20:
            max_res = 20
        
        try:
            # Call SearXNG API
            with httpx.Client(timeout=self.valves.TIMEOUT) as client:
                resp = client.get(
                    f"{self.valves.SEARXNG_URL}/search",
                    params={
                        "q": query,
                        "format": "json",
                        "lang": language,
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
            for i, result in enumerate(results[:max_res], 1):
                title = result.get("title", "No title")
                url = result.get("url", "No URL")
                body = result.get("content", "No description")[:150]
                source = result.get("engine", "unknown")
                formatted.append(
                    f"{i}. **{title}**\n"
                    f"   Source: {source} | [Link]({url})\n"
                    f"   {body}...\n"
                )
            
            return (
                f"🔍 **Web Search Results for '{query}' ({language})**\n\n"
                + "\n".join(formatted) +
                f"\n\n*{len(results)} total results found*"
            )
        
        except httpx.ConnectError:
            return f"❌ SearXNG is not reachable at {self.valves.SEARXNG_URL}"
        except httpx.TimeoutException:
            return f"⏱️ Search timeout after {self.valves.TIMEOUT} seconds"
        except Exception as e:
            return f"❌ Search failed: {str(e)}"

    def web_search_health(self) -> str:
        """
        Check if SearXNG service is healthy and operational.
        Returns status and available engines.
        """
        try:
            with httpx.Client(timeout=5.0) as client:
                resp = client.get(f"{self.valves.SEARXNG_URL}/")
            
            if resp.status_code == 200:
                return f"✅ SearXNG is healthy at {self.valves.SEARXNG_URL}"
            else:
                return f"⚠️ SearXNG returned HTTP {resp.status_code}"
        
        except Exception as e:
            return f"❌ SearXNG is unreachable: {str(e)}"
