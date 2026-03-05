import os
import json
import requests
import psycopg2
from litellm import embedding

# SOTA: IBM Docling Headless endpoint (usually /v1/parse)
DOCLING_URL = os.environ.get("DOCLING_URL", "http://localhost:5000")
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

def ingest_document(file_path: str, doc_name: str):
    print(f"[*] Ingesting {file_path} via Docling layout-aware parsing...")
    
    # In a full setup, you POST the file to docling-serve.
    # Currently scoping this to be completed as part of Task 2.2 using the real docling JSON format.
    # Placeholder for the actual docling-serve POST request:
    # response = requests.post(f"{DOCLING_URL}/v1/extract", files={"file": open(file_path, "rb")})
    # chunks = response.json().get("chunks", [])

    print("[*] (Simulated Docling parsing... replacing with mock chunks for scaffold)")
    chunks = [
        {"text": f"Simulated parsed content of {doc_name}. Header 1.", "metadata": {"level": "heading_1"}},
        {"text": f"Sub-content paragraph. Retained context.", "metadata": {"level": "paragraph"}}
    ]

    with get_db_connection() as conn:
        with conn.cursor() as cur:
            for idx, chunk in enumerate(chunks):
                text = chunk["text"]
                meta = chunk["metadata"]
                
                print(f"[*] Embedding chunk {idx}...")
                vector = get_embedding(text)
                vector_repr = "[" + ",".join(map(str, vector)) + "]"
                
                cur.execute(
                    """
                    INSERT INTO open_brain_chunks (document_id, chunk_index, content, embedding, metadata)
                    VALUES (%s, %s, %s, %s::vector, %s)
                    """,
                    (doc_name, idx, text, vector_repr, json.dumps(meta))
                )
        conn.commit()
    print("[+] Ingestion complete.")

if __name__ == "__main__":
    import sys
    if len(sys.argv) < 3:
        print("Usage: python ingest_docling.py <file_path> <document_id>")
        sys.exit(1)
    
    ingest_document(sys.argv[1], sys.argv[2])
