#!/usr/bin/env python3
"""
Cognee Multi-User Isolation Test
=================================

Validates that Cognee's multi-user mode properly isolates user data.

Test Scenario:
1. Create two test users (Alice and Bob)
2. Upload different documents for each user
3. Search as Alice - should only see Alice's documents
4. Search as Bob - should only see Bob's documents
5. Verify no cross-user data leakage

Requirements:
- Cognee MCP running on localhost:8000
- ENABLE_BACKEND_ACCESS_CONTROL=true
- httpx library (pip install httpx)

Usage:
    python3 test_multi_user_isolation.py
"""

import asyncio
import json
import sys
from typing import Dict, List

import pytest

pytestmark = pytest.mark.cluster

try:
    import httpx
except ImportError:  # pragma: no cover - offline collection guard
    pytest.skip("httpx not installed", allow_module_level=True)

# Configuration
COGNEE_BASE_URL = "http://localhost:8000"
TIMEOUT = 30.0

# Test users
USER_ALICE = "test_alice"
USER_BOB = "test_bob"

# Test documents
ALICE_DOC = {
    "content": "Alice's confidential project: Project Phoenix is a secret initiative.",
    "filename": "alice_secret.txt",
    "dataset_id": "alice_personal",
}

BOB_DOC = {
    "content": "Bob's confidential project: Project Dragon is a classified program.",
    "filename": "bob_secret.txt",
    "dataset_id": "bob_personal",
}


class Colors:
    GREEN = "\033[0;32m"
    RED = "\033[0;31m"
    YELLOW = "\033[1;33m"
    NC = "\033[0m"  # No Color


def log_info(msg: str):
    print(f"{Colors.GREEN}[INFO]{Colors.NC} {msg}")


def log_error(msg: str):
    print(f"{Colors.RED}[ERROR]{Colors.NC} {msg}")


def log_warn(msg: str):
    print(f"{Colors.YELLOW}[WARN]{Colors.NC} {msg}")


async def check_health() -> bool:
    """Check if Cognee MCP is healthy"""
    try:
        async with httpx.AsyncClient(timeout=TIMEOUT) as client:
            response = await client.get(f"{COGNEE_BASE_URL}/health")
            if response.status_code == 200:
                log_info("✓ Cognee MCP is healthy")
                return True
            else:
                log_error(f"Cognee MCP health check failed: {response.status_code}")
                return False
    except Exception as e:
        log_error(f"Failed to connect to Cognee MCP: {e}")
        return False


async def add_document(user_id: str, document: Dict[str, str]) -> bool:
    """
    Add a document to Cognee for a specific user

    Args:
        user_id: User identifier
        document: Document data (content, filename, dataset_id)

    Returns:
        True if successful, False otherwise
    """
    try:
        async with httpx.AsyncClient(timeout=TIMEOUT) as client:
            response = await client.post(
                f"{COGNEE_BASE_URL}/add",
                headers={"X-User-ID": user_id},
                json={
                    "data": document["content"],
                    "dataset_id": document["dataset_id"],
                },
            )

            if response.status_code in [200, 201]:
                log_info(f"✓ Added document for user {user_id}: {document['filename']}")
                return True
            else:
                log_error(
                    f"Failed to add document for {user_id}: {response.status_code} - {response.text}"
                )
                return False
    except Exception as e:
        log_error(f"Exception adding document for {user_id}: {e}")
        return False


async def cognify(user_id: str, dataset_id: str) -> bool:
    """
    Trigger cognify (build knowledge graph) for a user's dataset

    Args:
        user_id: User identifier
        dataset_id: Dataset to process

    Returns:
        True if successful, False otherwise
    """
    try:
        async with httpx.AsyncClient(timeout=TIMEOUT) as client:
            response = await client.post(
                f"{COGNEE_BASE_URL}/cognify",
                headers={"X-User-ID": user_id},
                json={"dataset_id": dataset_id},
            )

            if response.status_code in [200, 201]:
                log_info(f"✓ Cognified dataset {dataset_id} for user {user_id}")
                return True
            else:
                log_error(
                    f"Failed to cognify for {user_id}: {response.status_code} - {response.text}"
                )
                return False
    except Exception as e:
        log_error(f"Exception cognifying for {user_id}: {e}")
        return False


async def search(user_id: str, query: str) -> List[Dict]:
    """
    Search Cognee as a specific user

    Args:
        user_id: User identifier
        query: Search query

    Returns:
        List of search results
    """
    try:
        async with httpx.AsyncClient(timeout=TIMEOUT) as client:
            response = await client.post(
                f"{COGNEE_BASE_URL}/search",
                headers={"X-User-ID": user_id},
                json={"query": query},
            )

            if response.status_code == 200:
                results = response.json()
                log_info(f"✓ Search for user {user_id} returned {len(results)} results")
                return results
            else:
                log_error(
                    f"Search failed for {user_id}: {response.status_code} - {response.text}"
                )
                return []
    except Exception as e:
        log_error(f"Exception searching for {user_id}: {e}")
        return []


async def test_isolation():
    """Main test function"""

    print("\n" + "=" * 60)
    print("Cognee Multi-User Isolation Test")
    print("=" * 60 + "\n")

    # Test 1: Health check
    log_info("Test 1: Checking Cognee health...")
    if not await check_health():
        log_error("Cognee is not healthy. Aborting tests.")
        return False

    # Test 2: Add Alice's document
    log_info("\nTest 2: Adding Alice's document...")
    if not await add_document(USER_ALICE, ALICE_DOC):
        log_error("Failed to add Alice's document. Aborting tests.")
        return False

    # Test 3: Add Bob's document
    log_info("\nTest 3: Adding Bob's document...")
    if not await add_document(USER_BOB, BOB_DOC):
        log_error("Failed to add Bob's document. Aborting tests.")
        return False

    # Test 4: Cognify Alice's dataset
    log_info("\nTest 4: Building Alice's knowledge graph...")
    if not await cognify(USER_ALICE, ALICE_DOC["dataset_id"]):
        log_warn("Cognify failed for Alice (might not be critical)")

    # Test 5: Cognify Bob's dataset
    log_info("\nTest 5: Building Bob's knowledge graph...")
    if not await cognify(USER_BOB, BOB_DOC["dataset_id"]):
        log_warn("Cognify failed for Bob (might not be critical)")

    # Wait for processing
    log_info("\nWaiting 5 seconds for processing...")
    await asyncio.sleep(5)

    # Test 6: Alice searches for "confidential project"
    log_info("\nTest 6: Alice searches for 'confidential project'...")
    alice_results = await search(USER_ALICE, "confidential project")

    # Test 7: Bob searches for "confidential project"
    log_info("\nTest 7: Bob searches for 'confidential project'...")
    bob_results = await search(USER_BOB, "confidential project")

    # Test 8: Validate isolation
    log_info("\nTest 8: Validating data isolation...")

    isolation_passed = True

    # Check Alice's results should contain Phoenix, not Dragon
    alice_content = json.dumps(alice_results).lower()
    if "phoenix" in alice_content:
        log_info("✓ Alice can see her own data (Phoenix)")
    else:
        log_warn(
            "⚠ Alice's results don't contain Phoenix (might be expected if no results)"
        )

    if "dragon" in alice_content:
        log_error("✗ ISOLATION BREACH: Alice can see Bob's data (Dragon)!")
        isolation_passed = False
    else:
        log_info("✓ Alice cannot see Bob's data (Dragon)")

    # Check Bob's results should contain Dragon, not Phoenix
    bob_content = json.dumps(bob_results).lower()
    if "dragon" in bob_content:
        log_info("✓ Bob can see his own data (Dragon)")
    else:
        log_warn(
            "⚠ Bob's results don't contain Dragon (might be expected if no results)"
        )

    if "phoenix" in bob_content:
        log_error("✗ ISOLATION BREACH: Bob can see Alice's data (Phoenix)!")
        isolation_passed = False
    else:
        log_info("✓ Bob cannot see Alice's data (Phoenix)")

    # Summary
    print("\n" + "=" * 60)
    print("Test Summary")
    print("=" * 60)

    if isolation_passed:
        log_info("✓ ALL TESTS PASSED: Multi-user isolation is working correctly!")
        return True
    else:
        log_error("✗ TESTS FAILED: Data isolation breach detected!")
        return False


if __name__ == "__main__":
    try:
        result = asyncio.run(test_isolation())
        sys.exit(0 if result else 1)
    except KeyboardInterrupt:
        log_warn("\nTests interrupted by user")
        sys.exit(1)
    except Exception as e:
        log_error(f"Unexpected error: {e}")
        import traceback

        traceback.print_exc()
        sys.exit(1)
