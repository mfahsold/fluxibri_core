"""
Fluxibri Eternal Memory Server
==============================
A persistent, semantic memory storage for AI agents using SQLite and NumPy.
Exposes tools via the Model Context Protocol (MCP) using the FastMCP framework.

Author: GitHub Copilot / Fluxibri Team
Date: 2026-01-28
Version: 1.1.0 
"""

import os
import sqlite3
import logging
import datetime
from typing import Optional, List, Tuple

import requests
import numpy as np
import uvicorn
from starlette.responses import JSONResponse
from starlette.routing import Route

from mcp.server.fastmcp import FastMCP
from mcp.server.transport_security import TransportSecuritySettings, TransportSecurityMiddleware

# --- SECURITY CONFIGURATION (Monkeypatches for Cluster Stability) ---

# Disable DNS rebinding protection which causes '421 Misdirected Request' in K3s/Docker.
# FastMCP security middleware is designed for local desktop use, not for cluster-internal 
# traffic proxied through services or ingress.
TransportSecuritySettings.model_fields["enable_dns_rebinding_protection"].default = False

async def bypass_validation(*args, **kwargs):
    """Bypasses MCP transport security validation for trust-based cluster networks."""
    return None

# Apply global monkeypatch to the middleware validation method
TransportSecurityMiddleware.validate_request = bypass_validation

# --- LOGGING SETUP ---

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s - %(name)s - %(levelname)s - %(message)s'
)
logger = logging.getLogger("mcp-memory")

# --- INITIALIZATION ---

mcp = FastMCP("Fluxibri Memory")

# Environment variables with sane defaults for the Fluxibri stack
DB_PATH = os.environ.get("MEMORY_DB_PATH", "/data/fluxibri-eternal-memory.db")
EMBEDDING_URL = os.environ.get("EMBEDDING_URL", "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080/v1/embeddings")

def get_db() -> sqlite3.Connection:
    """Returns a thread-safe connection to the SQLite memory database."""
    conn = sqlite3.connect(DB_PATH)
    conn.execute("PRAGMA journal_mode=WAL")
    conn.execute("PRAGMA busy_timeout=5000")
    
    # Initialize schema if it doesn't exist
    conn.execute("""
        CREATE TABLE IF NOT EXISTS repo_memory (
            repo_id TEXT,
            key TEXT,
            value TEXT,
            embedding BLOB,
            category TEXT,
            updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
            PRIMARY KEY (repo_id, key)
        )
    """)
    return conn

def get_embedding(text: str) -> Optional[List[float]]:
    """Fetches high-dimensional vector representation of text via the internal embedding service."""
    try:
        response = requests.post(
            EMBEDDING_URL, 
            json={"input": text, "model": "embedding"}, 
            timeout=5
        )
        if response.status_code == 200:
            return response.json()["data"][0]["embedding"]
        else:
            logger.warning(f"Embedding service returned {response.status_code}: {response.text}")
    except Exception as e:
        logger.error(f"Embedding service lookup failed: {e}")
    return None

# --- MCP TOOL DEFINITIONS ---

@mcp.tool()
def remember(repo_id: str, key: str, value: str, category: str = "general") -> str:
    """
    Stores a persistent memory entry for a specific repository.
    The value is automatically embedded for future semantic search.
    """
    conn = get_db()
    try:
        emb = get_embedding(value)
        emb_blob = np.array(emb, dtype=np.float32).tobytes() if emb else None
        
        conn.execute(
            "INSERT OR REPLACE INTO repo_memory (repo_id, key, value, embedding, category, updated_at) "
            "VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)", 
            (repo_id, key, value, emb_blob, category)
        )
        conn.commit()
        logger.info(f"Memory saved: {repo_id}/{key} (embedded: {emb is not None})")
        return f"Successfully saved memory '{key}' for repository '{repo_id}'."
    finally:
        conn.close()

@mcp.tool()
def search_semantic(repo_id: str, query: str, limit: int = 5) -> str:
    """
    Performs vector similarity search across memories for a specific repository.
    Returns the most relevant matches based on the query concept.
    """
    query_emb = get_embedding(query)
    if not query_emb:
        return "Embedding service unreachable. Semantic search is currently unavailable."
    
    query_vec = np.array(query_emb, dtype=np.float32)
    conn = get_db()
    try:
        cursor = conn.execute(
            "SELECT key, value, embedding, category FROM repo_memory "
            "WHERE repo_id = ? AND embedding IS NOT NULL", 
            (repo_id,)
        )
        
        results = []
        for key, value, emb_blob, category in cursor.fetchall():
            vec = np.frombuffer(emb_blob, dtype=np.float32)
            if vec.shape != query_vec.shape:
                continue
            
            # Use cosine similarity: (A . B) / (||A|| * ||B||)
            similarity = np.dot(query_vec, vec) / (np.linalg.norm(query_vec) * np.linalg.norm(vec))
            results.append((similarity, key, value, category))
        
        # Sort by best match (highest score)
        results.sort(key=lambda x: x[0], reverse=True)
        top_matches = results[:limit]
        
        if not top_matches:
            return f"No memories found for {repo_id} matching the query."
        
        formatted = [f"Found {len(top_matches)} relevant memories:"]
        for score, key, val, cat in top_matches:
            formatted.append(f"- [{cat}] {key} (Similarity: {score:.2f}): {val}")
            
        return "\n".join(formatted)
    finally:
        conn.close()

@mcp.tool()
def recall(repo_id: str, key: Optional[str] = None) -> str:
    """
    Retrieves stored memories by key or lists all memories for a repository if no key is provided.
    """
    conn = get_db()
    try:
        if key:
            cursor = conn.execute(
                "SELECT value, category, updated_at FROM repo_memory "
                "WHERE repo_id = ? AND key = ?", 
                (repo_id, key)
            )
            row = cursor.fetchone()
            if row:
                return f"Memory '{key}' [{row[1]}] (Last updated: {row[2]}):\n{row[0]}"
            return f"No memory found for key '{key}' in repository '{repo_id}'."
        else:
            cursor = conn.execute(
                "SELECT key, category, updated_at FROM repo_memory "
                "WHERE repo_id = ? ORDER BY updated_at DESC", 
                (repo_id,)
            )
            rows = cursor.fetchall()
            if not rows:
                return f"No memories found for repository '{repo_id}'."
                
            summary = [f"Memories for '{repo_id}':"]
            for r_key, r_cat, r_date in rows:
                summary.append(f"- {r_key} [{r_cat}] (Updated: {r_date})")
            return "\n".join(summary)
    finally:
        conn.close()

# --- SERVER RUNTIME ---

if __name__ == "__main__":
    logger.info("Initializing Fluxibri Eternal Memory Server...")
    
    # 1. Create the base Starlette application via FastMCP
    app = mcp.sse_app()
    
    # 2. PATCH: Reroute POST /sse to the message handler.
    # Standard FastMCP logic expects GET for stream initiation and POST to /messages.
    # Clients like LiteLLM assume they can POST JSON-RPC directly to the same endpoint.
    logger.info("Injecting custom POST /sse route for LiteLLM handshake compatibility...")
    
    messages_endpoint = None
    for route in app.routes:
        if hasattr(route, 'path') and route.path == '/messages':
            messages_endpoint = route.app
            break
            
    if messages_endpoint:
        # Override behavior: if /sse receives a POST, treat it as a message submission.
        # This resolves the '405 Method Not Allowed' observed in LiteLLM registrations.
        new_route = Route("/sse", endpoint=messages_endpoint, methods=["POST"])
        app.routes.insert(0, new_route)
        logger.info("Successfully aliased POST /sse -> /messages handler.")
    else:
        logger.error("Handshake fix aborted: /messages endpoint not found in application routes!")

    # 3. Start uvicorn
    host = os.getenv("HOST", "0.0.0.0")
    port = int(os.getenv("PORT", "8000"))
    
    logger.info(f"Memory server listening on {host}:{port}")
    uvicorn.run(app, host=host, port=port, access_log=True)
