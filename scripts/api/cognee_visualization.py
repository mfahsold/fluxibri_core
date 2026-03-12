"""
title: Cognee Graph Visualizer
author: Fluxibri AI Agent
version: 1.1
description: A native Open WebUI Tool to visualize Cognee Knowledge Graphs.
"""

import json
import requests
from pydantic import BaseModel, Field

class Tools:
    def __init__(self):
        pass

    class Valves(BaseModel):
        COGNEE_API_URL: str = Field(
            default="https://cognee.fluxibri.lan",
            description="The URL for the Cognee Graph API"
        )

    async def visualize_graph(
        self,
        node_id: str = "anonymous",
        __user__: dict = {}
    ) -> str:
        """
        Returns a link to the Cognee knowledge graph visualization.
        """
        graph_url = f"{self.valves.COGNEE_API_URL}/graphs/{node_id}"
        return f"### 🧠 Cognee Knowledge Graph\n\n[Hier klicken, um den Knowledge Graph für '{node_id}' zu öffnen]({graph_url})"
