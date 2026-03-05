"""
Secure RAG RLS Native Tool for Open WebUI
Searches organizational knowledge with strict org/user scoping.
"""
import json
from pydantic import BaseModel, Field
import psycopg2


class Tools:
    class Valves(BaseModel):
        POSTGRES_URL: str = Field(
            default="postgresql://brain_user:brain_password@pgvector:5432/open_brain",
            description="PostgreSQL URL for Open Brain"
        )
        DEFAULT_ORG_ID: str = Field(
            default="group-acme-corp",
            description="Default organization id"
        )
        DEFAULT_LIMIT: int = Field(
            default=5,
            description="Default maximum number of chunks"
        )

    def __init__(self):
        self.valves = self.Valves()

    def secure_rag_search(
        self,
        query: str,
        user_id: str,
        org_id: str = None,
        limit: int = None
    ) -> str:
        """
        Search organization knowledge base with RLS-style filtering.

        :param query: Search query
        :param user_id: Authenticated user id (e.g., alice, bob)
        :param org_id: Organization id (defaults to valve)
        :param limit: Max result count
        """
        if not query or len(query.strip()) < 2:
            return "Error: Query must be at least 2 characters."
        if not user_id or len(user_id.strip()) < 1:
            return "Error: user_id is required."

        scoped_org = org_id or self.valves.DEFAULT_ORG_ID
        max_results = limit or self.valves.DEFAULT_LIMIT
        if max_results < 1:
            max_results = 1
        if max_results > 20:
            max_results = 20

        sql = """
            SELECT document_id, content, metadata, is_public_to_org, user_id
            FROM open_brain_chunks
            WHERE org_id = %s
              AND (is_public_to_org = TRUE OR user_id = %s)
              AND (
                  content ILIKE %s
                  OR content_tsvector @@ websearch_to_tsquery('english', %s)
              )
            ORDER BY created_at DESC
            LIMIT %s
        """

        like_query = f"%{query}%"
        rows = []

        try:
            with psycopg2.connect(self.valves.POSTGRES_URL) as conn:
                with conn.cursor() as cur:
                    cur.execute(sql, (scoped_org, user_id, like_query, query, max_results))
                    rows = cur.fetchall()
        except Exception as exc:
            return f"❌ Secure RAG query failed: {exc}"

        if not rows:
            return (
                f"No matching knowledge found for user '{user_id}' in org '{scoped_org}'. "
                "RLS scope enforced."
            )

        formatted = []
        for idx, row in enumerate(rows, 1):
            doc_id, content, metadata, is_public, owner = row
            content_preview = (content or "").strip().replace("\n", " ")[:220]
            meta_str = json.dumps(metadata) if metadata else "{}"
            visibility = "org-public" if is_public else f"private:{owner}"
            formatted.append(
                f"{idx}. [{visibility}] {doc_id}\n"
                f"   {content_preview}\n"
                f"   metadata: {meta_str}"
            )

        return (
            f"🔒 Secure RAG results for '{query}' (user={user_id}, org={scoped_org})\n\n"
            + "\n\n".join(formatted)
        )
