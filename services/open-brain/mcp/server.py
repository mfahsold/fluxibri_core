import os
import json
import psycopg2
from litellm import embedding
from mcp.server.fastmcp import FastMCP

# Define FastMCP server
mcp = FastMCP("OpenBrain", description="Fluxibri Hybrid RAG & Memory Server (SOTA 2026)")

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
def search_knowledge(query: str, limit: int = 5) -> str:
    """
    Search the organization's Open Brain for relevant documents and chunks.
    Uses Reciprocal Rank Fusion (RRF) combining dense Vector Search and sparse BM25 text search.
    """
    try:
        query_vector = get_embedding(query)
    except Exception as e:
        return f"Error generating embedding for query: {str(e)}"
    
    # RRF Query merging pgvector and pg_trgm/tsvector
    sql = """
    WITH semantic_search AS (
        SELECT id, document_id, chunk_index, content, metadata,
               row_number() OVER (ORDER BY embedding <-> %s::vector) AS rank
        FROM open_brain_chunks
        LIMIT 20
    ),
    keyword_search AS (
        SELECT id, document_id, chunk_index, content, metadata,
               row_number() OVER (ORDER BY ts_rank(content_tsvector, websearch_to_tsquery('english', %s)) DESC) AS rank
        FROM open_brain_chunks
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
                cur.execute(sql, (vector_repr, query, query, limit))
                rows = cur.fetchall()
                for row in rows:
                    doc_id, content, meta, score = row
                    results.append(
                        f"--- Document: {doc_id} (Score: {score:.3f}) ---\n"
                        f"{content}\n"
                        f"Metadata: {json.dumps(meta)}\n"
                    )
    except Exception as e:
        return f"Database search failed: {str(e)}"

    if not results:
        return "No relevant information found in the Open Brain."
    return "\n\n".join(results)

@mcp.tool()
def store_memory(document_id: str, content: str, metadata: dict = None) -> str:
    """
    Instructs the Brain to remember specific content or architectural decisions.
    Generates a local embedding and persists it via pgvector.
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
                    INSERT INTO open_brain_chunks (document_id, chunk_index, content, embedding, metadata)
                    VALUES (%s, 1, %s, %s::vector, %s)
                    """,
                    (document_id, content, vector_repr, json.dumps(metadata))
                )
            conn.commit()
    except Exception as e:
        return f"Database insertion failed: {str(e)}"
        
    return f"Successfully remembered content under document '{document_id}'."

if __name__ == "__main__":
    mcp.run(transport='sse', host='0.0.0.0', port=8080)
