import os
import json
import psycopg2
from litellm import embedding
from mcp.server.fastmcp import FastMCP

# Define FastMCP server
mcp = FastMCP("OpenBrain", host="0.0.0.0", port=8080)

DB_URL = os.environ.get("POSTGRES_URL", "postgresql://brain_user:brain_password@localhost:5432/open_brain")
LITELLM_URL = os.environ.get("LITELLM_URL", "http://localhost:4000")
EMBEDDING_MODEL = os.environ.get("EMBEDDING_MODEL", "qwen2.5-0.5b-instruct-q8_0")

def get_db_connection():
    return psycopg2.connect(DB_URL)

def get_embedding(text: str) -> list[float]:
    response = embedding(
        model=EMBEDDING_MODEL,
        api_base=f"{LITELLM_URL}/v1",
        input=text
    )
    return response.data[0]['embedding']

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
    """
    if metadata is None:
        metadata = {}
    
    try:
        chunk_vector = get_embedding(content)
    except Exception as e:
        return f"Failed to memorize (embedding error): {str(e)}"
    
    vector_repr = "[" + ",".join(map(str, chunk_vector)) + "]"
    
    try:
        with get_db_connection() as conn:
            with conn.cursor() as cur:
                cur.execute(
                    """
                    INSERT INTO open_brain_chunks (document_id, chunk_index, content, embedding, metadata, org_id, user_id, is_public_to_org)
                    VALUES (%s, 1, %s, %s::vector, %s, %s, %s, %s)
                    """,
                    (document_id, content, vector_repr, json.dumps(metadata), org_id, user_id, is_public_to_org)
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
    """
    if not content or len(content.strip()) < 10:
        return "Error: Content must be at least 10 characters."
    
    if not title or len(title.strip()) < 3:
        return "Error: Title must be at least 3 characters."
    
    try:
        chunk_vector = get_embedding(content)
    except Exception as e:
        return f"❌ Failed to save: Embedding error: {str(e)}"
    
    vector_repr = "[" + ",".join(map(str, chunk_vector)) + "]"
    
    try:
        with get_db_connection() as conn:
            with conn.cursor() as cur:
                cur.execute(
                    """
                    INSERT INTO open_brain_chunks 
                    (document_id, chunk_index, content, embedding, metadata, 
                     org_id, user_id, is_public_to_org)
                    VALUES (%s, 1, %s, %s::vector, %s, %s, %s, %s)
                    """,
                    (
                        title,
                        content,
                        vector_repr,
                        json.dumps({
                            "source": "quick_save",
                            "saved_by": user_id,
                            "timestamp": str(__import__('datetime').datetime.now().isoformat())
                        }),
                        org_id,
                        user_id,
                        not is_private  # is_public_to_org = opposite of is_private
                    )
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

    logger = logging.getLogger("mcp")
    app = mcp.sse_app()
    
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
