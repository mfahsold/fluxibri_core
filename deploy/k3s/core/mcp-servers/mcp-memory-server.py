import os
import json
import sqlite3
import requests
import numpy as np
import logging
import uvicorn
from datetime import datetime
from mcp.server.fastmcp import FastMCP
from mcp.server.transport_security import TransportSecuritySettings

# SOTA 2026: Mandatory security monkeypatch for local cluster mesh
# Fixes 421 Misdirected Request errors in K3s/Traefik environments
TransportSecuritySettings.is_allowed_origin = lambda self, origin: True

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s - %(name)s - %(levelname)s - %(message)s'
)
logger = logging.getLogger("fluxibri-memory")

# Initialize FastMCP
mcp = FastMCP(
    "fluxibri_memory",
    transport_security=TransportSecuritySettings(enable_dns_rebinding_protection=False)
)

# Constants
DB_PATH = os.environ.get("MEMORY_DB_PATH", "/data/fluxibri-eternal-memory.db")
EMBEDDING_URL = os.environ.get("EMBEDDING_URL", "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080/v1/embeddings")

def get_db():
    conn = sqlite3.connect(DB_PATH)
    conn.row_factory = sqlite3.Row
    conn.execute("PRAGMA journal_mode=WAL")
    conn.execute("PRAGMA busy_timeout=5000")
    conn.execute("""
        CREATE TABLE IF NOT EXISTS memories (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            repo_id TEXT,
            category TEXT,
            key TEXT,
            content TEXT NOT NULL,
            metadata TEXT,
            embedding BLOB,
            timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
        )
    """)
    conn.commit()
    return conn

def get_embedding(text: str):
    try:
        response = requests.post(EMBEDDING_URL, json={"input": text, "model": "embedding"}, timeout=5)
        if response.status_code == 200:
            return response.json()["data"][0]["embedding"]
    except Exception as e:
        logger.warning(f"Embedding service unreachable: {e}")
    return None

@mcp.tool()
def remember(content: str, repo_id: str = "default", category: str = "general", key: str = None, metadata: dict = None) -> str:
    """Store information in eternal memory with semantic indexing."""
    try:
        conn = get_db()
        emb = get_embedding(content)
        emb_blob = np.array(emb, dtype=np.float32).tobytes() if emb else None
        meta_json = json.dumps(metadata) if metadata else None
        conn.execute(
            "INSERT INTO memories (repo_id, category, key, content, metadata, embedding) VALUES (?, ?, ?, ?, ?, ?)",
            (repo_id, category, key, content, meta_json, emb_blob)
        )
        conn.commit()
        conn.close()
        return f"Successfully remembered for {repo_id}: {content[:50]}..."
    except Exception as e:
        return f"Error: {e}"

@mcp.tool()
def recall(query: str, repo_id: str = "default", category: str = None, limit: int = 5) -> str:
    """Keyword search in eternal memory."""
    try:
        conn = get_db()
        sql = "SELECT timestamp, category, content FROM memories WHERE (content LIKE ? OR key LIKE ?) AND repo_id = ?"
        params = [f"%{query}%", f"%{query}%", repo_id]
        if category:
            sql += " AND category = ?"
            params.append(category)
        sql += " ORDER BY timestamp DESC LIMIT ?"
        params.append(limit)
        cursor = conn.execute(sql, params)
        rows = cursor.fetchall()
        conn.close()
        if not rows: return "No matches."
        return "\n---\n".join([f"[{r[0]}] ({r[1]}): {r[2]}" for r in rows])
    except Exception as e:
        return f"Error: {e}"

@mcp.tool()
def search_semantic(query: str, repo_id: str = "default", limit: int = 3) -> str:
    """Semantic search in eternal memory."""
    query_emb = get_embedding(query)
    if not query_emb: return recall(query, repo_id, limit=limit)
    query_vec = np.array(query_emb, dtype=np.float32)
    try:
        conn = get_db()
        rows = conn.execute("SELECT timestamp, category, content, embedding FROM memories WHERE repo_id = ? AND embedding IS NOT NULL", (repo_id,)).fetchall()
        conn.close()
        results = []
        for r in rows:
            vec = np.frombuffer(r[3], dtype=np.float32)
            if vec.shape != query_vec.shape: continue
            sim = np.dot(query_vec, vec) / (np.linalg.norm(query_vec) * np.linalg.norm(vec))
            results.append((sim, r))
        results.sort(key=lambda x: x[0], reverse=True)
        return "\n---\n".join([f"[Score: {sim:.2f}] {r[2]}" for sim, r in results[:limit]])
    except Exception as e:
        return f"Error: {e}"

if __name__ == "__main__":
    logger.info("Starting Fluxibri Eternal Memory Server (v1.1.1)...")
    app = mcp.sse_app()
    
    # Locate the /messages route app (ASGI handler)
    msg_handler = None
    for route in app.routes:
        if route.path == "/messages":
            msg_handler = route.app
            break
            
    if msg_handler:
        # Proper proxy handler for LiteLLM handshake
        # Wraps the ASGI app 'msg_handler' so Starlette correctly delegates scope/receive/send
        async def handle_sse_post(request):
            await msg_handler(request.scope, request.receive, request.send)
        
        # Add the route properly to handle LiteLLM's standard tool calls at /sse
        app.add_route("/sse", handle_sse_post, methods=["POST"])
        logger.info("Mounted POST /sse handshake fixer")
    else:
        logger.error("Could not find /messages handler to mount /sse proxy!")

    port = int(os.environ.get("PORT", 8000))
    uvicorn.run(app, host="0.0.0.0", port=port)
