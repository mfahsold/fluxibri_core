import requests
import json
import psycopg2

DB_URL = "postgresql://brain_user:brain_password@localhost:5432/open_brain"

# Wir umgehen hier kurz LiteLLM, um einfach Dummy-Embeddings einzusetzen
# da der pgvector auf localhost publiziert wird (port 5432)
def get_dummy_embedding(text):
    # Dummy embedding with size 1536
    import copy
    v = [0.0] * 1536
    v[0] = len(text) / 100.0  # Just something unique
    return v

def seed_data():
    conn = psycopg2.connect(DB_URL)
    cur = conn.cursor()
    
    org_id = "acme_corp"
    user_1 = "alice_dev"
    user_2 = "bob_sales"
    
    test_data = [
        {
            "doc_id": "doc_org_public_1",
            "content": "Acme Corp uses Fluxibri Core for all AI deployments. This is public knowledge within the org.",
            "org_id": org_id,
            "user_id": "system",
            "is_public_to_org": True,
            "metadata": {"type": "org_wiki"}
        },
        {
            "doc_id": "doc_alice_private",
            "content": "Alice's secret development note: The FastMCP routing bug was fixed by injecting POST /sse into Starlette.",
            "org_id": org_id,
            "user_id": user_1,
            "is_public_to_org": False,
            "metadata": {"type": "private_note"}
        },
        {
            "doc_id": "doc_bob_private",
            "content": "Bob's sales numbers for Q1: $5M revenue, hitting all targets.",
            "org_id": org_id,
            "user_id": user_2,
            "is_public_to_org": False,
            "metadata": {"type": "private_note"}
        }
    ]
    
    try:
        cur.execute("TRUNCATE TABLE open_brain_chunks RESTART IDENTITY;")
        print("Truncated old data.")
    except:
        pass
    
    for item in test_data:
        vec = get_dummy_embedding(item["content"])
        vector_repr = "[" + ",".join(map(str, vec)) + "]"
        
        cur.execute(
            """
            INSERT INTO open_brain_chunks 
            (document_id, chunk_index, content, embedding, metadata, org_id, user_id, is_public_to_org)
            VALUES (%s, 1, %s, %s::vector, %s, %s, %s, %s)
            """,
            (item["doc_id"], item["content"], vector_repr, json.dumps(item["metadata"]), 
             item["org_id"], item["user_id"], item["is_public_to_org"])
        )
    conn.commit()
    cur.close()
    conn.close()
    
    print(f"✅ Eingefuegt: Organisation '{org_id}' mit Users '{user_1}' und '{user_2}'")
    print("Test-Daten:")
    print(" - 1x Org-Public (Für alle in acme_corp)")
    print(" - 1x Private-Dev (Nur für Alice sichtbar)")
    print(" - 1x Private-Sales (Nur für Bob sichtbar)")

if __name__ == "__main__":
    seed_data()
