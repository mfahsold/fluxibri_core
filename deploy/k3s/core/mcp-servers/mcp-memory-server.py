import os
import sqlite3
import requests
import numpy as np
import logging
import uvicorn
from mcp.server.fastmcp import FastMCP
from mcp.server.transport_security import TransportSecuritySettings

# Logging
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger("mcp-memory")

# FastMCP Instance
mcp = FastMCP(
    "Fluxibri Memory",
    transport_security=TransportSecuritySettings(enable_dns_rebinding_protection=False),
)

# Constants
DB_PATH = os.environ.get("MEMORY_DB_PATH", "/data/fluxibri-eternal-memory.db")
EMBEDDING_URL = os.environ.get("EMBEDDING_URL", "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080/v1/embeddings")

# DB Utils
def get_db():
    conn = sqlite3.connect(DB_PATH)
    conn.execute("PRAGMA journal_mode=WAL")
    conn.execute("CREATE TABLE IF NOT EXISTS repo_memory (repo_id TEXT, key TEXT, value TEXT, embedding BLOB, category TEXT, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY (repo_id, key))")
    return conn

def get_embedding(text: str):
    try:
        r = requests.post(EMBEDDING_URL, json={"input": text, "model": "embedding"}, timeout=5)
        return r.json()["data"][0]["embedding"] if r.status_code == 200 else None
    except: return None

@mcp.tool()
def remember(repo_id: str, key: str, value: str, category: str = "general"):
    conn = get_db()
    emb = get_embedding(value)
    emb_blob = np.array(emb, dtype=np.float32).tobytes() if emb else None
    conn.execute("INSERT OR REPLACE INTO repo_memory (repo_id, key, value, embedding, category, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)", (repo_id, key, value, emb_blob, category))
    conn.commit()
    conn.close()
    return f"Saved {key}"

@mcp.tool()
def search_semantic(repo_id: str, query: str, limit: int = 5):
    query_emb = get_embedding(query)
    if not query_emb: return "Semantic search unavailable."
    query_vec = np.array(query_emb, dtype=np.float32)
    conn = get_db()
    rows = conn.execute("SELECT key, value, embedding, category FROM repo_memory WHERE repo_id = ?", (repo_id,)).fetchall()
    results = []
    for r in rows:
        if not r[2]: continue
        vec = np.frombuffer(r[2], dtype=np.float32)
        sim = np.dot(query_vec, vec) / (np.linalg.norm(query_vec) * np.linalg.norm(vec))
        results.append((sim, r[0], r[1], r[3]))
    results.sort(key=lambda x: x[0], reverse=True)
    conn.close()
    return "\n".join([f"- [{r[3]}] {r[1]} ({r[0]:.2f}): {r[2]}" for r in results[:limit]])

@mcp.tool()
def recall(repo_id: str, key: str = None):
    conn = get_db()
    if key:
        row = conn.execute("SELECT value, category FROM repo_memory WHERE repo_id = ? AND key = ?", (repo_id, key)).fetchone()
        conn.close()
        return f"[{row[1]}] {row[0]}" if row else "Not found"
    rows = conn.execute("SELECT key, value, category FROM repo_memory WHERE repo_id = ?", (repo_id,)).fetchall()
    conn.close()
    return "\n".join([f"- [{r[2]}] {r[0]}: {r[1]}" for r in rows])

@mcp.tool()
def forget(repo_id: str, key: str):
    conn = get_db()
    conn.execute("DELETE FROM repo_memory WHERE repo_id = ? AND key = ?", (repo_id, key))
    conn.commit()
    conn.close()
    return f"Deleted {key}"

# LiteLLM Workaround: ASGI Middleware
from starlette.types import ASGIApp, Scope, Receive, Send

class LiteLLMWorkaroundMiddleware:
    def __init__(self, app: ASGIApp):
        self.app = app
        self.sid = "litellm-default-session"

    async def __call__(self, scope: Scope, receive: Receive, send: Send):
        if scope["type"] == "http":
            method = scope.get("method", "")
            path = scope.get("path", "")
            
            if method == "GET" and path == "/sse":
                # Inject fixed session ID into query if missing
                query = scope.get("query_string", b"").decode()
                if "session_id=" not in query:
                    scope["query_string"] = f"session_id={self.sid}".encode()

            if method == "POST":
                # Normalize path and inject session ID
                if path in ["/sse", "/messages"]:
                    scope["path"] = "/messages/"
                    scope["raw_path"] = b"/messages/"
                
                query = scope.get("query_string", b"").decode()
                if "session_id=" not in query:
                    scope["query_string"] = f"session_id={self.sid}".encode()

        await self.app(scope, receive, send)

if __name__ == "__main__":
    mcp_app = mcp.sse_app()
    app = LiteLLMWorkaroundMiddleware(mcp_app)
    uvicorn.run(app, host="0.0.0.0", port=8000)
