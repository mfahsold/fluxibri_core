"""
title: Knowledge Monitor
author: Fluxibri AI Agent
version: 1.1.0
description: Tracks background document ingestion status in Cognee GraphRAG.
"""

import os
import time
import json
import logging
from typing import Optional, List, Dict, Any
from pydantic import BaseModel, Field

# Mocking cognee SDK if not present in the runtime to avoid import errors during registration
try:
    import cognee
except ImportError:
    cognee = None

class Tools:
    def __init__(self):
        self.cognee_url = os.environ.get("COGNEE_API_URL", "http://cognee-mcp.default.svc.cluster.local:8000")

    class Valves(BaseModel):
        COGNEE_API_URL: str = Field(
            default="http://cognee-mcp.default.svc.cluster.local:8000",
            description="The URL for the Cognee API"
        )
        SHOW_DETAILED_LOGS: bool = Field(
            default=False,
            description="Whether to show internal processing logs in the chat"
        )

    async def check_knowledge_readiness(
        self,
        query: Optional[str] = Field(None, description="Optional search query or filename to filter for"),
        __user__: dict = {}
    ) -> str:
        """
        Polls the Cognee knowledge graph for the status of recent document ingestions.
        Call this when the user asks about the progress of their uploaded files.
        """
        user_id = __user__.get("id", "anonymous")
        dataset_name = f"user_{user_id}"
        
        try:
            # In a real Open WebUI environment, we should use httpx to query Cognee
            # or use the SDK if it's installed in the container.
            # For robustness, we'll try to reach the Cognee metadata via search.
            
            import httpx
            
            # Search for IngestionTask nodes in the user's dataset
            # We use the /search endpoint of Cognee
            search_url = f"{self.cognee_url}/search"
            
            search_payload = {
                "query": query if query else "IngestionTask",
                "dataset_name": dataset_name,
                "search_type": "GRAPH"
            }
            
            headers = {
                "X-User-ID": user_id,
                "Content-Type": "application/json"
            }
            
            async with httpx.AsyncClient(timeout=10.0) as client:
                response = await client.post(search_url, json=search_payload, headers=headers)
                
                if response.status_code != 200:
                    return f"⚠️ Could not reach Knowledge Graph (Status {response.status_code}). Check if Cognee is online."
                
                results = response.json()
                
            # Parse results and format as Markdown table
            # Cognee search results structure varies, but we expect a list of nodes/entities
            tasks = []
            
            # Simple heuristic to find task metadata in the response
            if isinstance(results, list):
                for item in results:
                    if isinstance(item, dict) and (item.get("status") or "task_id" in item):
                        tasks.append(item)
            elif isinstance(results, dict) and "results" in results:
                 tasks = results["results"]

            if not tasks:
                return f"🔍 No active ingestion tasks found for your account in dataset `{dataset_name}`."

            table = "| Document | Status | Progress | Updated |\n| :--- | :--- | :--- | :--- |\n"
            for t in tasks:
                name = t.get("filename") or t.get("task_id") or "Unknown"
                status = t.get("status", "UNKNOWN")
                progress = f"{t.get('percentage', 0)}%"
                updated = t.get("updated_at", "").split("T")[1][:5] if "T" in t.get("updated_at", "") else "N/A"
                
                status_emoji = "⏳"
                if status == "COMPLETED": status_emoji = "✅"
                elif status == "FAILED": status_emoji = "❌"
                elif "PROGRESS" in status: status_emoji = "⚙️"
                
                table += f"| {name} | {status_emoji} {status} | {progress} | {updated} |\n"

            return f"### 📚 Knowledge Ingestion Status\n\n{table}\n\n*Dataset: `{dataset_name}`*"

        except Exception as e:
            return f"❌ Error querying knowledge status: {str(e)}"

    async def get_ingestion_logs(self, filename: str, __user__: dict = {}) -> str:
        """
        Fetches detailed processing logs for a specific document.
        """
        # This will be implemented in the next iteration using the ingest-status-api
        return "Detailed logs coming soon via `ingest-status-api` integration."
