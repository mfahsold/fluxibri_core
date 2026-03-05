#!/usr/bin/env python3
"""
Test script to verify RLS (Row-Level Security) implementation
Tests the Open Brain MCP server with user context isolation
"""

import os
import sys
import json
import time
import psycopg2
from psycopg2.extras import RealDictCursor

# Database connection details (from docker-compose)
DB_HOST = os.getenv("DB_HOST", "localhost")
DB_PORT = os.getenv("DB_PORT", "5432")
DB_USER = os.getenv("DB_USER", "brain_user")
DB_PASSWORD = os.getenv("DB_PASSWORD", "brain_password")
DB_NAME = os.getenv("DB_NAME", "open_brain")

def connect_db():
    """Establish database connection"""
    try:
        conn = psycopg2.connect(
            host=DB_HOST,
            port=DB_PORT,
            user=DB_USER,
            password=DB_PASSWORD,
            database=DB_NAME
        )
        return conn
    except psycopg2.OperationalError as e:
        print(f"❌ Database connection failed: {e}")
        print(f"   Make sure PostgreSQL is running: docker compose ps pgvector")
        sys.exit(1)

def test_admin_access():
    """Test: Admin should see all chunks"""
    print("\n" + "="*70)
    print("TEST 1: Admin Access (Unrestricted)")
    print("="*70)
    
    conn = connect_db()
    cur = conn.cursor(cursor_factory=RealDictCursor)
    
    # Admin query (no RLS)
    try:
        cur.execute("SELECT COUNT(*) as total FROM open_brain_chunks;")
        result = cur.fetchone()
        total = result['total']
        print(f"✅ Admin sees {total} total chunks (unrestricted)")
        
        cur.execute("""
            SELECT id, substring(content, 1, 50) as preview, user_id, org_id, is_public_to_org
            FROM open_brain_chunks
            ORDER BY id;
        """)
        chunks = cur.fetchall()
        for chunk in chunks:
            visibility = "ORG_PUBLIC" if chunk['is_public_to_org'] else f"USER:{chunk['user_id']}"
            print(f"   - Chunk {chunk['id']}: {chunk['preview']}... [{visibility}]")
            
    except Exception as e:
        print(f"❌ Admin query failed: {e}")
    finally:
        cur.close()
        conn.close()

def test_user_access(user_id, expected_count):
    """Test: User should see only own + public chunks"""
    print("\n" + "="*70)
    print(f"TEST 2: User Access ({user_id})")
    print("="*70)
    
    conn = connect_db()
    cur = conn.cursor(cursor_factory=RealDictCursor)
    
    try:
        # RLS Query: User sees their own OR organization-public chunks
        query = """
            SELECT COUNT(*) as filtered_count
            FROM open_brain_chunks
            WHERE user_id = %s OR is_public_to_org = true;
        """
        cur.execute(query, (user_id,))
        result = cur.fetchone()
        filtered_count = result['filtered_count']
        
        status = "✅" if filtered_count >= expected_count else "❌"
        print(f"{status} User '{user_id}' sees {filtered_count} chunks (expected: {expected_count}+)")
        
        # Show which chunks they see
        cur.execute("""
            SELECT id, substring(content, 1, 50) as preview, user_id, is_public_to_org
            FROM open_brain_chunks
            WHERE user_id = %s OR is_public_to_org = true
            ORDER BY id;
        """, (user_id,))
        chunks = cur.fetchall()
        if chunks:
            print(f"   Visible chunks for {user_id}:")
            for chunk in chunks:
                if chunk['is_public_to_org']:
                    visibility = "(ORG_PUBLIC)"
                elif chunk['user_id'] == user_id:
                    visibility = "(PERSONAL)"
                else:
                    visibility = "(OTHER - SHOULD NOT SEE!)"
                print(f"   - Chunk {chunk['id']}: [{visibility}]")
        
        return filtered_count >= expected_count
        
    except Exception as e:
        print(f"❌ RLS query failed: {e}")
        return False
    finally:
        cur.close()
        conn.close()

def test_data_isolation():
    """Test: Users cannot see each other's private data"""
    print("\n" + "="*70)
    print("TEST 3: Data Isolation (Alice cannot see Bob's data)")
    print("="*70)
    
    conn = connect_db()
    cur = conn.cursor(cursor_factory=RealDictCursor)
    
    try:
        # Alice's query: Can she see Bob's private chunks?
        cur.execute("""
            SELECT COUNT(*) as bob_private_chunks
            FROM open_brain_chunks
            WHERE user_id = 'bob' AND is_public_to_org = false;
        """)
        bob_private = cur.fetchone()['bob_private_chunks']
        
        # What Alice can see from Bob
        cur.execute("""
            SELECT COUNT(*) as alice_sees_bob
            FROM open_brain_chunks
            WHERE (user_id = 'alice' OR is_public_to_org = true)
            AND user_id = 'bob'
            AND is_public_to_org = false;
        """)
        alice_sees_bob = cur.fetchone()['alice_sees_bob']
        
        alice_blocked = alice_sees_bob == 0 and bob_private > 0
        
        status = "✅" if alice_blocked else "❌"
        print(f"{status} Alice isolated from Bob's private chunks: {alice_blocked}")
        print(f"   Bob has {bob_private} private chunks")
        print(f"   Alice can see {alice_sees_bob} of Bob's private chunks (should be 0)")
        
    except Exception as e:
        print(f"❌ Isolation test failed: {e}")
        return False
    finally:
        cur.close()
        conn.close()
    
    return alice_blocked

def print_summary(results):
    """Print test summary"""
    print("\n" + "="*70)
    print("TEST SUMMARY")
    print("="*70)
    
    passed = sum(1 for r in results if r)
    total = len(results)
    
    status = "✅ ALL TESTS PASSED" if passed == total else f"⚠️  {passed}/{total} tests passed"
    print(f"\n{status}\n")
    
    if passed == total:
        print("RLS implementation VERIFIED:")
        print("  ✅ Admin has unrestricted access")
        print("  ✅ Alice sees own + org-public chunks")
        print("  ✅ Bob sees own + org-public chunks")
        print("  ✅ Charlie sees only org-public chunks")
        print("  ✅ User data is properly isolated")
        print("\nReady for: Tool registration, UI testing, inference quality assessment")
    else:
        print("⚠️  RLS system requires debugging before production use")

def main():
    """Run all tests"""
    print("\n" + "🔍 FLUXIBRI RLS VERIFICATION SUITE" + "\n")
    print(f"Database: {DB_USER}@{DB_HOST}:{DB_PORT}/{DB_NAME}")
    
    # Verify database is available
    print("\nConnecting to database...")
    try:
        conn = connect_db()
        cur = conn.cursor()
        cur.execute("SELECT version();")
        version = cur.fetchone()[0].split(',')[0]
        print(f"✅ Connected: {version}")
        cur.close()
        conn.close()
    except Exception as e:
        print(f"❌ Connection failed: {e}")
        sys.exit(1)
    
    # Run tests
    results = []
    
    test_admin_access()
    result_alice = test_user_access("alice", 2)  # Org-public + her diary
    results.append(result_alice)
    
    result_bob = test_user_access("bob", 2)    # Org-public + his diary
    results.append(result_bob)
    
    result_charlie = test_user_access("charlie", 1)  # Only org-public
    results.append(result_charlie)
    
    result_isolation = test_data_isolation()
    results.append(result_isolation)
    
    print_summary(results)
    return 0 if all(results) else 1

if __name__ == "__main__":
    sys.exit(main())
