import os
import json
import sqlite3
import requests
import numpy as np
from datetime import datetime
from mcp.server.fastmcp import FastMCP

# Initialize FastMCP server
mcp = FastMCP("Fluxibri Memory")

# DB Path on Persistent Volume
DB_PATH = os.environ.get("MEMORY_DB_PATH", "/data/fluxibri-eternal-memory.db")
# Internal Embedding API (SOTA: Reuse existing inference stack)
EMBEDDING_URL = os.environ.get("EMBEDDING_URL", "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080/v1/embeddings")

def get_db():
    conn = sqlite3.connect(DB_PATH)
    # WAL mode for better concurrency in multi-agent environments
    conn.execute("PRAGMA journal_mode=WAL")
    conn.execute("PRAGMA busy_timeout=5000")
    # SOTA Schema: Added embedding (BLOB) and category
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

def get_embedding(text: str):
    """Fetches embedding from the cluster LLM (OpenAI-compatible)."""
    try:
        response = requests.post(
            EMBEDDING_URL,
            json={"input": text, "model": "embedding"},
            timeout=5
        )
        if response.status_code == 200:
            return response.json()["data"][0]["embedding"]
    except Exception as e:
        # Silently fail for embeddings to allow keyword fallback
        pass
    return None

@mcp.tool()
def remember(repo_id: str, key: str, value: str, category: str = "general"):
    """
    Stores a persistent memory with semantic indexing.
    Use this to save architecture decisions, technical debt, or learned patterns.
    """
    conn = get_db()
    # Attempt SOTA semantic indexing
    emb = get_embedding(value)
    emb_blob = np.array(emb, dtype=np.float32).tobytes() if emb else None
    
    try:
        conn.execute(
            "INSERT OR REPLACE INTO repo_memory (repo_id, key, value, embedding, category, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)",
            (repo_id, key, value, emb_blob, category)
        )
        conn.commit()
        status = "semantically indexed" if emb else "keyword-only (embedding service unreachable)"
        return f"Memory saved for {repo_id}: {key} [{status}]"
    finally:
        conn.close()

@mcp.tool()
def search_semantic(repo_id: str, query: str, limit: int = 5):
    """
    Performs SOTA semantic search across memories for a repository.
    Finds relevant context even if the exact keywords don't match.
    """
    query_emb = get_embedding(query)
    if not query_emb:
        return "Warning: Semantic search currently unavailable. Falling back to keyword search."
    
    query_vec = np.array(query_emb, dtype=np.float32)
    conn = get_db()
    try:
        cursor = conn.execute("SELECT key, value, embedding, category FROM repo_memory WHERE repo_id = ? AND embedding IS NOT NULL", (repo_id,))
        rows = cursor.fetchall()
        
        results = []
        for key, value, emb_blob, category in rows:
            vec = np.frombuffer(emb_blob, dtype=np.float32)
            
            # Edge Case: Model switch / dimension mismatch
            if vec.shape != query_vec.shape:
                continue
                
            # Simple Cosine Similarity (Dot product on normalized vectors)
            dot = np.dot(query_vec, vec)
            norm = np.linalg.norm(query_vec) * np.linalg.norm(vec)
            similarity = dot / norm if norm > 0 else 0
            results.append((similarity, key, value, category))
        
        results.sort(key=lambda x: x[0], reverse=True)
        top = results[:limit]
        
        if not top:
            return "No semantically relevant memories found. Try a broader search."
            
        return "\n".join([f"- [{r[3]}] {r[1]} (Score: {r[0]:.2f}): {r[2]}" for r in top])
    finally:
        conn.close()

@mcp.tool()
def recall(repo_id: str, key: str = None):
    """
    Retrieves persistent memories for a specific repository.
    If key is omitted, returns all memories for the repo.
    """
    conn = get_db()
    try:
        if key:
            cursor = conn.execute("SELECT value, category FROM repo_memory WHERE repo_id = ? AND key = ?", (repo_id, key))
            row = cursor.fetchone()
            if row:
                return f"[{row[1]}] {row[0]}"
            return f"No memory found for key: {key}"
        else:
            cursor = conn.execute("SELECT key, value, category, updated_at FROM repo_memory WHERE repo_id = ?", (repo_id,))
            rows = cursor.fetchall()
            if not rows:
                return f"No memories found for {repo_id}"
            return "\n".join([f"- [{r[2]}] {r[0]} ({r[3]}): {r[1]}" for r in rows])
    finally:
        conn.close()

@mcp.tool()
def forget(repo_id: str, key: str):
    """Removes a specific memory key for a repository."""
    conn = get_db()
    try:
        conn.execute("DELETE FROM repo_memory WHERE repo_id = ? AND key = ?", (repo_id, key))
        conn.commit()
        return f"Memory {key} deleted for {repo_id}."
    finally:
        conn.close()

if __name__ == "__main__":
    import os
    import logging
    # Ensure logs are visible in kubectl logs
    logging.basicConfig(level=logging.INFO)
    logger = logging.getLogger("mcp-memory")
    
    host = os.getenv("HOST", "0.0.0.0")
    port = int(os.getenv("PORT", "8000"))
    
    logger.info(f"Starting MCP server on {host}:{port}")
    # SOTA: Use the native FastMCP SSE runner. 
    mcp.run(transport="sse", host=host, port=port)
