import psycopg2

DB_URL = "postgresql://brain_user:brain_password@localhost:5432/open_brain"

def simulate_search(org_id, user_id, query_str="%"):
    sql = """
    SELECT id, document_id, is_public_to_org, user_id, content
    FROM open_brain_chunks
    WHERE org_id = %s AND (is_public_to_org = TRUE OR user_id = %s)
    """
    try:
        conn = psycopg2.connect(DB_URL)
        cur = conn.cursor()
        cur.execute(sql, (org_id, user_id))
        rows = cur.fetchall()
        print(f"Results for {user_id}@{org_id}:")
        for r in rows:
            print(f"  - Doc: {r[1]} | Public: {r[2]} | Owner: {r[3]} | Content: {r[4][:30]}...")
        print("")
        conn.close()
    except Exception as e:
        print(f"DB Error: {e}")

print("--- Testing RLS ---")
simulate_search("group-acme-corp", "alice")
simulate_search("group-acme-corp", "bob")
simulate_search("group-acme-corp", "charlie")
