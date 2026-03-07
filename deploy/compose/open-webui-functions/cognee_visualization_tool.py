"""
title: Cognee Graph Visualizer
author: Fluxibri AI Agent
version: 1.0
description: A native Open WebUI Tool to fetch and visualize Cognee Knowledge Graphs directly in the chat stream, replacing the legacy Svelte DOM UI-injection hacks.
"""

import json
import urllib.request
from pydantic import BaseModel, Field

# This is an example scaffolding for an Open WebUI Tool.
# In Open WebUI, Tools are uploaded via Admin Panel -> Workspace -> Tools.
# They allow LLMs to return complex data or HTML natively inside the chat window.

class Tools:
    def __init__(self):
        self.val = 0

    class Valves(BaseModel):
        COGNEE_API_URL: str = Field(
            default="http://host.docker.internal:8002",
            description="The URL for the local Cognee Graph API"
        )

    async def visualize_cognee_graph(
        self,
        node_id: str = Field(description="The specific node or user ID to visualize in the graph"),
        __user__: dict = {}
    ) -> str:
        """
        Fetches the current Cognee knowledge graph for the given node and returns an HTML visualization.
        The LLM decides when to call this tool based on the user's prompt.
        """
        try:
            # Example API fetch (mocked for this scaffold)
            # Response would typically be nodes and edges.
            graph_data = {"nodes": [{"id": node_id}], "edges": []}
            
            # Instead of hacking the global Open WebUI DOM with MutationObservers,
            # we return HTML/Markdown here. Open WebUI natively sanitizes and renders
            # this inside the standard Chat Bubble.
            html_output = f"""
            <div class="fluxibri-cognee-widget" style="padding: 10px; border: 1px solid #444; border-radius: 8px;">
                <h4>🧠 Cognee Knowledge Graph: {node_id}</h4>
                <p>Status: Active</p>
                <a href="http://localhost:8002/graphs/{node_id}" target="_blank">
                    View Interactive Graph 🌐
                </a>
            </div>
            """
            return html_output
        except Exception as e:
            return f"❌ Failed to load Cognee Graph: {str(e)}"
