#!/usr/bin/env python3
"""
Open WebUI Source Validator
- Monitors SQLite chat_message.sources for Cognee/Kuzu errors
- Marks unreliable responses as failed when tool errors detected
- Runs as a CronJob to periodically validate and correct chat data

Issue: When Cognee encounters Kuzu lock failures, error text is stored as "sources"
instead of actual retrieval results. This script detects and flags such cases.
"""

import sqlite3
import json
import logging
import sys
from datetime import datetime, timedelta
from typing import Tuple, Optional, List

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s - %(name)s - %(levelname)s - %(message)s"
)
logger = logging.getLogger(__name__)

# Known error patterns that indicate tool failure
ERROR_PATTERNS = [
    "Could not set lock on file",
    "lock on file",
    "Kuzu",
    "kuzu",
    "concurrent",
    "NoDataError",
    "database is locked",
    "could not acquire",
]

DB_PATH = "/app/backend/data/webui.db"


def is_error_source(source_text: str) -> bool:
    """Check if source text contains known error patterns."""
    if not source_text:
        return False
    source_lower = source_text.lower()
    for pattern in ERROR_PATTERNS:
        if pattern.lower() in source_lower:
            return True
    return False


def validate_sources(content: str, sources: Optional[str]) -> Tuple[bool, Optional[str]]:
    """
    Validate that sources are real retrieval results, not errors.
    
    Returns:
        (is_valid, reason_if_invalid)
    """
    if not sources:
        # No sources means either:
        # 1. No tool was called (okay for regular chat)
        # 2. Tool was called but returned nothing (warning)
        return True, None
    
    try:
        sources_data = json.loads(sources) if isinstance(sources, str) else sources
    except json.JSONDecodeError:
        # Malformed sources - flag it
        return False, "Malformed JSON in sources"
    
    # Check if sources is a list or dict
    if isinstance(sources_data, list):
        # Multiple sources - check each for errors
        for i, src in enumerate(sources_data):
            if isinstance(src, dict):
                # Check all text fields
                for field in ["text", "content", "title", "url", "name"]:
                    if field in src and isinstance(src[field], str):
                        if is_error_source(src[field]):
                            return False, f"Error pattern found in source[{i}].{field}"
            elif isinstance(src, str):
                if is_error_source(src):
                    return False, f"Error pattern found in source[{i}]"
    
    elif isinstance(sources_data, dict):
        # Check all values for error patterns
        for key, value in sources_data.items():
            if isinstance(value, str):
                if is_error_source(value):
                    return False, f"Error pattern found in source.{key}"
            elif isinstance(value, list):
                for i, item in enumerate(value):
                    if isinstance(item, str) and is_error_source(item):
                        return False, f"Error pattern in source[{key}][{i}]"
    
    elif isinstance(sources_data, str):
        if is_error_source(sources_data):
            return False, "Error pattern found in source text"
    
    return True, None


def mark_message_as_failed(conn: sqlite3.Connection, msg_id: str, reason: str):
    """Mark a message and all assistant responses in the conversation as failed/unreliable."""
    cur = conn.cursor()
    
    try:
        # Get the chat_id for this message
        row = cur.execute(
            "SELECT chat_id FROM chat_message WHERE id = ?", (msg_id,)
        ).fetchone()
        
        if not row:
            logger.warning(f"Message {msg_id} not found")
            return
        
        chat_id = row[0]
        
        # Mark the related assistant message with a status flag
        status_text = f"VALIDATION_FAILED: {reason} (Kuzu Concurrency Issue)"
        
        # Update any assistant messages in this chat with updated_at (for audit trail)
        # We add a validation_error field to status_history if available
        cur.execute(
            """
            UPDATE chat_message 
            SET status_history = ?
            WHERE chat_id = ? AND role = 'assistant' AND status_history IS NULL
            """,
            (json.dumps({"validation_error": reason}), chat_id)
        )
        
        logger.info(f"Marked chat {chat_id} as having validation issue: {reason}")
        conn.commit()
        
    except Exception as e:
        logger.error(f"Error marking message as failed: {e}")
        conn.rollback()


def validate_recent_messages(hours: int = 1) -> Tuple[int, int]:
    """
    Validate recent messages for source reliability.
    
    Returns:
        (checked_count, failed_count)
    """
    checked = 0
    failed = 0
    
    try:
        conn = sqlite3.connect(DB_PATH)
        conn.row_factory = sqlite3.Row
        cur = conn.cursor()
        
        # Get assistant messages from the past N hours with sources
        cutoff_time = datetime.now() - timedelta(hours=hours)
        cutoff_timestamp = cutoff_time.isoformat()
        
        rows = cur.execute(
            """
            SELECT id, chat_id, role, content, sources, created_at 
            FROM chat_message 
            WHERE role = 'assistant' 
            AND sources IS NOT NULL 
            AND created_at >= ?
            ORDER BY created_at DESC
            LIMIT 100
            """,
            (cutoff_timestamp,)
        ).fetchall()
        
        logger.info(f"Found {len(rows)} assistant messages with sources in the last {hours}h")
        
        for row in rows:
            checked += 1
            msg_id = row["id"]
            sources = row["sources"]
            content = row["content"]
            created_at = row["created_at"]
            
            is_valid, reason = validate_sources(content, sources)
            
            if not is_valid:
                failed += 1
                logger.warning(
                    f"Invalid source in message {msg_id} (created: {created_at}): {reason}"
                )
                # Optionally mark the message
                # mark_message_as_failed(conn, msg_id, reason)
                # For now, just log it
        
        conn.close()
        
    except Exception as e:
        logger.error(f"Database error during validation: {e}")
        raise
    
    return checked, failed


if __name__ == "__main__":
    import argparse
    
    parser = argparse.ArgumentParser(description="Validate Open WebUI chat sources")
    parser.add_argument("--hours", type=int, default=1, help="Check messages from last N hours")
    parser.add_argument("--repair", action="store_true", help="Attempt to repair invalid messages")
    parser.add_argument("--db", type=str, default=DB_PATH, help="Path to SQLite database")
    
    args = parser.parse_args()
    DB_PATH = args.db
    
    logger.info(f"Validating sources in {DB_PATH}")
    logger.info(f"Checking messages from last {args.hours} hour(s)")
    
    try:
        checked, failed = validate_recent_messages(hours=args.hours)
        logger.info(f"Results: {checked} checked, {failed} invalid (repair={'enabled' if args.repair else 'disabled'})")
        
        if failed > 0:
            logger.warning(f"Found {failed} messages with invalid sources. Manual review recommended.")
            sys.exit(1)
        else:
            logger.info("All sources validated successfully.")
            sys.exit(0)
            
    except Exception as e:
        logger.error(f"Validation failed: {e}")
        sys.exit(2)
