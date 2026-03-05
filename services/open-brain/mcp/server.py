import os
import json
import psycopg2
from litellm import embedding
from mcp.server.fastmcp import FastMCP

# Define FastMCP server
mcp = FastMCP("OpenBrain", host="0.0.0.0", port=8080)

DB_URL = os.environ.get("POSTGRES_URL", "postgresql://brain_user:brain_password@localhost:5432/open_brain")
# Use llama-box directly for embeddings (OpenAI-compatible API)
LLAMA_BOX_URL = os.environ.get("LLAMA_BOX_URL", "http://llama-box:8080")
EMBEDDING_MODEL = os.environ.get("EMBEDDING_MODEL", "qwen2.5-0.5b-instruct-q8_0")

def get_db_connection():
    return psycopg2.connect(DB_URL)

def get_embedding(text: str) -> list[float]:
    """
    Generate embeddings using llama-box directly.
    
    NOTE (March 2026): qwen2.5-0.5b-instruct does NOT support embeddings 
    (compiled without pooling layer). Returns None to fallback to PostgreSQL 
    full-text search (tsvector) only.
    
    TODO: Load a proper embedding model (e.g., nomic-embed-text.gguf) for 
    semantic search support.
    """
    try:
        response = embedding(
            model=f"openai/{EMBEDDING_MODEL}",
            api_base=f"{LLAMA_BOX_URL}/v1",
            api_key="sk-no-key-required",
            input=text
        )
        return response.data[0]['embedding']
    except Exception as e:
        # Expected: qwen2.5 doesn't have pooling layer
        # Fallback: Store without embeddings, use full-text search only
        import logging
        logger = logging.getLogger("mcp")
        logger.warning(f"Embedding failed (expected for chat-only models): {str(e)[:100]}")
        return None

@mcp.tool()
def search_knowledge(query: str, org_id: str, user_id: str, limit: int = 5) -> str:
    """
    Search the organization's Open Brain for relevant documents and chunks.
    Filters by org_id and ensures privacy (only sees public org data or own private data).
    Uses Reciprocal Rank Fusion (RRF).
    """
    try:
        query_vector = get_embedding(query)
    except Exception as e:
        return f"Error generating embedding for query: {str(e)}"
    
    # RRF Query merging pgvector and pg_trgm/tsvector, with security filters
    sql = """
    WITH filtered_chunks AS (
        SELECT id, document_id, chunk_index, content, metadata, embedding, content_tsvector,
               org_id, user_id, is_public_to_org
        FROM open_brain_chunks
        WHERE org_id = %s AND (is_public_to_org = TRUE OR user_id = %s)
    ),
    semantic_search AS (
        SELECT id, document_id, chunk_index, content, metadata,
               row_number() OVER (ORDER BY embedding <-> %s::vector) AS rank
        FROM filtered_chunks
        LIMIT 20
    ),
    keyword_search AS (
        SELECT id, document_id, chunk_index, content, metadata,
               row_number() OVER (ORDER BY ts_rank(content_tsvector, websearch_to_tsquery('english', %s)) DESC) AS rank
        FROM filtered_chunks
        WHERE content_tsvector @@ websearch_to_tsquery('english', %s)
        LIMIT 20
    ),
    rrf AS (
        SELECT
            COALESCE(s.id, k.id) as id,
            COALESCE(s.document_id, k.document_id) as document_id,
            COALESCE(s.content, k.content) as content,
            COALESCE(s.metadata, k.metadata) as metadata,
            (COALESCE(1.0 / (60 + s.rank), 0.0)) + (COALESCE(1.0 / (60 + k.rank), 0.0)) AS score
        FROM semantic_search s
        FULL OUTER JOIN keyword_search k ON s.id = k.id
    )
    SELECT document_id, content, metadata, score
    FROM rrf
    ORDER BY score DESC
    LIMIT %s;
    """

    results = []
    vector_repr = "[" + ",".join(map(str, query_vector)) + "]"
    
    try:
        with get_db_connection() as conn:
            with conn.cursor() as cur:
                cur.execute(sql, (org_id, user_id, vector_repr, query, query, limit))
                rows = cur.fetchall()
                for row in rows:
                    doc_id, content, meta, score = row
                    meta_str = json.dumps(meta) if meta else "{}"
                    results.append(
                        f"--- Document: {doc_id} (Score: {score:.3f}) ---\n"
                        f"{content}\n"
                        f"Metadata: {meta_str}\n"
                    )
    except Exception as e:
        return f"Database search failed: {str(e)}"

    if not results:
        return f"No relevant information found in the Open Brain for org '{org_id}' and user '{user_id}'."
    return "\n\n".join(results)

@mcp.tool()
def store_memory(document_id: str, content: str, org_id: str, user_id: str, is_public_to_org: bool = True, metadata: dict = None) -> str:
    """
    Instructs the Brain to remember specific content or architectural decisions.
    Associates the memory with an org_id and user_id. 
    If is_public_to_org is False, only the specific user can search it.
    
    NOTE (March 2026): Embeddings are optional. If embedding fails (e.g., chat-only model),
    stores content with NULL embedding and relies on full-text search (tsvector) only.
    """
    if metadata is None:
        metadata = {}
    
    # Try to get embedding (may return None for chat-only models)
    chunk_vector = get_embedding(content)
    
    if chunk_vector:
        vector_repr = "[" + ",".join(map(str, chunk_vector)) + "]"
    else:
        vector_repr = None  # NULL in database → full-text search only
    
    try:
        with get_db_connection() as conn:
            with conn.cursor() as cur:
                if vector_repr:
                    # Store with embedding (semantic + keyword search)
                    cur.execute(
                        """
                        INSERT INTO open_brain_chunks (document_id, chunk_index, content, embedding, metadata, org_id, user_id, is_public_to_org)
                        VALUES (%s, 1, %s, %s::vector, %s, %s, %s, %s)
                        """,
                        (document_id, content, vector_repr, json.dumps(metadata), org_id, user_id, is_public_to_org)
                    )
                else:
                    # Store without embedding (keyword search only via tsvector)
                    cur.execute(
                        """
                        INSERT INTO open_brain_chunks (document_id, chunk_index, content, metadata, org_id, user_id, is_public_to_org)
                        VALUES (%s, 1, %s, %s, %s, %s, %s)
                        """,
                        (document_id, content, json.dumps(metadata), org_id, user_id, is_public_to_org)
                    )
            conn.commit()
    except Exception as e:
        return f"Database insertion failed: {str(e)}"
        
    return f"Successfully remembered content under document '{document_id}' for {user_id}@{org_id}."

@mcp.tool()
def quick_save_to_knowledge(
    content: str,
    title: str,
    org_id: str,
    user_id: str,
    is_private: bool = False
) -> str:
    """
    DRY/KISS: Quick save from chat to knowledge base.
    
    Simple one-click memory function for chat responses and user insights.
    Automatically embeds and stores with minimal friction.
    
    is_private=False → Shared with organization (default)
    is_private=True  → Only this user sees it
    
    NOTE (March 2026): Embeddings are optional. Falls back to keyword search if embedding fails.
    """
    if not content or len(content.strip()) < 10:
        return "Error: Content must be at least 10 characters."
    
    if not title or len(title.strip()) < 3:
        return "Error: Title must be at least 3 characters."
    
    # Try to get embedding (may return None for chat-only models)
    chunk_vector = get_embedding(content)
    
    if chunk_vector:
        vector_repr = "[" + ",".join(map(str, chunk_vector)) + "]"
    else:
        vector_repr = None  # NULL in database → full-text search only
    
    try:
        with get_db_connection() as conn:
            with conn.cursor() as cur:
                metadata = json.dumps({
                    "source": "quick_save",
                    "saved_by": user_id,
                    "timestamp": str(__import__('datetime').datetime.now().isoformat())
                })
                
                if vector_repr:
                    # Store with embedding
                    cur.execute(
                        """
                        INSERT INTO open_brain_chunks 
                        (document_id, chunk_index, content, embedding, metadata, 
                         org_id, user_id, is_public_to_org)
                        VALUES (%s, 1, %s, %s::vector, %s, %s, %s, %s)
                        """,
                        (title, content, vector_repr, metadata, org_id, user_id, not is_private)
                    )
                else:
                    # Store without embedding (keyword search only)
                    cur.execute(
                        """
                        INSERT INTO open_brain_chunks 
                        (document_id, chunk_index, content, metadata, 
                         org_id, user_id, is_public_to_org)
                        VALUES (%s, 1, %s, %s, %s, %s, %s)
                        """,
                        (title, content, metadata, org_id, user_id, not is_private)
                    )
            conn.commit()
    except Exception as e:
        return f"❌ Failed to save: Database error: {str(e)}"
    
    sharing_label = "🔒 Private" if is_private else "🏢 Organization"
    return f"✅ Saved as '{title}' ({sharing_label})"

if __name__ == "__main__":
    import uvicorn
    import logging
    from starlette.routing import Route
    from starlette.responses import JSONResponse
    from starlette.requests import Request

    logger = logging.getLogger("mcp")
    app = mcp.sse_app()
    
    # Add direct HTTP REST endpoint for store_memory (for ingest_watcher)
    async def http_store_memory(request: Request):
        """Direct HTTP endpoint for store_memory tool (bypass MCP session requirement)."""
        try:
            body = await request.json()
            document_id = body.get("document_id")
            content = body.get("content")
            org_id = body.get("org_id")
            user_id = body.get("user_id")
            is_public_to_org = body.get("is_public_to_org", True)
            metadata_dict = body.get("metadata", {})
            
            # Call the actual store_memory function
            result = store_memory(document_id, content, org_id, user_id, is_public_to_org, metadata_dict)
            
            return JSONResponse({"success": True, "message": result}, status_code=200)
        except Exception as e:
            logger.error(f"HTTP store_memory error: {e}")
            return JSONResponse({"success": False, "error": str(e)}, status_code=500)
    
    # Register the REST endpoint
    app.routes.append(Route("/api/store_memory", endpoint=http_store_memory, methods=["POST"]))
    logger.info("Added HTTP REST endpoint: POST /api/store_memory")
    
    messages_endpoint = None
    for route in app.routes:
        if getattr(route, "path", None) == "/messages" and "POST" in getattr(route, "methods", []):
            messages_endpoint = route.endpoint
            break
            
    if messages_endpoint:
        app.routes.append(Route("/sse", endpoint=messages_endpoint, methods=["POST"]))
        logger.info("Injected custom POST /sse route for LiteLLM compatibility.")
    
    host = os.environ.get("HOST", "0.0.0.0")
    port = int(os.environ.get("PORT", "8080"))
    logger.info(f"Starting server on {host}:{port}")
    uvicorn.run(app, host=host, port=port)
