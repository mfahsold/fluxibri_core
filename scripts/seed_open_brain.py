import os
import sys
import psycopg2
import json

DB_URL = "postgresql://brain_user:brain_password@localhost:5432/open_brain"

try:
    conn = psycopg2.connect(DB_URL)
    cur = conn.cursor()
except Exception as e:
    print(f"Could not connect to DB: {e}")
    sys.exit(1)

# Ensure the pgvector extension and table are ready.
# Note: The schema should exist, but let's just make sure.
cur.execute("CREATE EXTENSION IF NOT EXISTS vector;")
cur.execute("""
    CREATE TABLE IF NOT EXISTS open_brain_chunks (
        id SERIAL PRIMARY KEY,
        document_id VARCHAR(255) NOT NULL,
        chunk_index INTEGER NOT NULL,
        content TEXT NOT NULL,
        embedding vector(1536), 
        content_tsvector tsvector GENERATED ALWAYS AS (to_tsvector('english', content)) STORED,
        metadata JSONB DEFAULT '{}'::jsonb,
        org_id VARCHAR(100) DEFAULT 'default_org',
        user_id VARCHAR(100) DEFAULT 'system',
        is_public_to_org BOOLEAN DEFAULT TRUE,
        created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
    );
""")
conn.commit()

# Fake Vectors (mock dimension length to prevent embedding errors on insert if not null, 
# although we should really grab a real vector. Since the server uses 1536, we'll mock 1536 zeros).
dummy_vector = "[" + ",".join(["0.01"] * 1536) + "]"

inserts = [
    # 1. Public Info for Acme Corp (Both Alice and Bob can see this)
    ("doc-acme-guidelines", "This is the Acme Corp standard AI policy. We only use Fluxibri local LLMs for privacy reasons. No public APIs.", 
     "group-acme-corp", "system", True),
     
    # 2. Private Info for Alice (Only Alice can see this)
    ("doc-alice-diary", "Alice's secret plan for the Q3 promotion: I will present the new Python FastMCP implementation and ask for a 20% raise.", 
     "group-acme-corp", "alice", False),

    # 3. Private Info for Bob (Only Bob can see this)
    ("doc-bob-diary", "Bob's secret note: I accidentally deleted the production database yesterday but blamed it on a cosmic ray.", 
     "group-acme-corp", "bob", False),
]

for doc_id, text, org_id, user_id, is_public in inserts:
    cur.execute("""
        INSERT INTO open_brain_chunks (document_id, chunk_index, content, embedding, metadata, org_id, user_id, is_public_to_org)
        VALUES (%s, %s, %s, %s::vector, %s, %s, %s, %s)
    """, (doc_id, 1, text, dummy_vector, json.dumps({}), org_id, user_id, is_public))

conn.commit()
cur.close()
conn.close()
print("Test data cleanly seeded into Open Brain!")
