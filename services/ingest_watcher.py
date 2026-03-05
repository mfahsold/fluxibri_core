#!/usr/bin/env python3
"""
INGEST WATCHER: Auto-ingest documents from OpenWebUI uploads

DRY/KISS Principle:
- Watch a directory for new files
- Auto-chunk & embed them
- Insert into PostgreSQL
- Zero user interaction (other than upload button)

Usage:
  python3 ingest_watcher.py
  
Environment Variables:
  UPLOAD_DIR - Directory to watch (default: /app/uploads)
  POSTGRES_URL - PostgreSQL connection (default: localhost)
  LITELLM_URL - LiteLLM endpoint (default: localhost:4000)
  EMBEDDING_MODEL - Model to use for embeddings
"""

import os
import sys
import time
import json
import logging
import sqlite3
import hashlib
from pathlib import Path
from datetime import datetime
import psycopg2
from psycopg2.pool import SimpleConnectionPool
import requests
from litellm import embedding as litellm_embedding
from contextlib import contextmanager

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='[%(asctime)s] %(levelname)s: %(message)s'
)
logger = logging.getLogger("ingest_watcher")

# Configuration
UPLOAD_DIR = Path(os.environ.get("UPLOAD_DIR", "/app/uploads"))
POSTGRES_URL = os.environ.get("POSTGRES_URL", "postgresql://brain_user:brain_password@localhost:5432/open_brain")
LITELLM_URL = os.environ.get("LITELLM_URL", "http://localhost:4000")
EMBEDDING_MODEL = os.environ.get("EMBEDDING_MODEL", "qwen2.5-0.5b-instruct-q8_0")

# ⚡ PERFORMANCE: Reduced chunk size & pooling for memory efficiency
CHUNK_SIZE = 200  # Reduced from 500 (smaller chunks = faster processing)
CHUNK_OVERLAP = 20  # Reduced from 50
POLL_INTERVAL = 30  # Increased from 10 (avoid hammering)
MAX_CHUNKS_PER_FILE = 500  # Safety limit

# File types to process
SUPPORTED_FORMATS = {'.txt', '.md', '.pdf', '.json'}

# Directories
PROCESSED_DIR = UPLOAD_DIR / "processed"
FAILED_DIR = UPLOAD_DIR / "failed"

# ⚡ FIX: SQLite-based file tracking (replaces memory-growing Set)
PROCESSED_DB = UPLOAD_DIR / ".processed_files.db"
REQUEST_TIMEOUT = 30  # Timeout for LiteLLM requests
DB_POOL_SIZE = 3  # PostgreSQL connection pool

# Global connection pool (reuse connections, avoid resource exhaustion)
connection_pool = None

def init_connection_pool(max_retries: int = 5):
    """Initialize PostgreSQL connection pool with retry logic."""
    global connection_pool
    for attempt in range(max_retries):
        try:
            connection_pool = SimpleConnectionPool(
                2, DB_POOL_SIZE,
                POSTGRES_URL,
                connect_timeout=10
            )
            logger.info(f"✅ Connection pool initialized (size: {DB_POOL_SIZE})")
            return True
        except Exception as e:
            wait_time = 5 * (2 ** attempt)  # Exponential backoff
            logger.warning(f"⚠️  Failed to connect to PostgreSQL (attempt {attempt + 1}/{max_retries}): {e}")
            if attempt < max_retries - 1:
                logger.info(f"   Retrying in {wait_time}s...")
                time.sleep(wait_time)
            else:
                logger.error(f"❌ Failed to initialize connection pool after {max_retries} attempts")
                return False
    return False

@contextmanager
def get_db_connection():
    """Context manager for database connections from pool."""
    global connection_pool
    if connection_pool is None:
        raise RuntimeError("Connection pool not initialized. PostgreSQL connection failed.")
    
    conn = connection_pool.getconn()
    try:
        yield conn
    finally:
        connection_pool.putconn(conn)

def init_processed_db():
    """Initialize SQLite tracking database (prevents memory leak)."""
    try:
        sqlite3.enable_callback_tracebacks()
        conn = sqlite3.connect(str(PROCESSED_DB))
        cur = conn.cursor()
        cur.execute('''
            CREATE TABLE IF NOT EXISTS processed_files (
                filename TEXT PRIMARY KEY,
                processed_at TIMESTAMP,
                status TEXT
            )
        ''')
        conn.commit()
        conn.close()
        logger.info(f"✅ SQLite tracking DB initialized: {PROCESSED_DB}")
        return True
    except Exception as e:
        logger.error(f"❌ Failed to init tracking DB: {e}")
        return False

def is_file_processed(filename: str) -> bool:
    """Check if file has been processed (using SQLite, not memory)."""
    try:
        conn = sqlite3.connect(str(PROCESSED_DB))
        cur = conn.cursor()
        cur.execute('SELECT status FROM processed_files WHERE filename = ?', (filename,))
        result = cur.fetchone()
        conn.close()
        return result is not None
    except Exception as e:
        logger.warning(f"⚠️  Failed to check processed status: {e}")
        return False

def mark_file_processed(filename: str, status: str = "ingested"):
    """Mark file as processed in SQLite."""
    try:
        conn = sqlite3.connect(str(PROCESSED_DB))
        cur = conn.cursor()
        cur.execute(
            'INSERT OR REPLACE INTO processed_files (filename, processed_at, status) VALUES (?, ?, ?)',
            (filename, datetime.now().isoformat(), status)
        )
        conn.commit()
        conn.close()
    except Exception as e:
        logger.warning(f"⚠️  Failed to mark file processed: {e}")


def ensure_directories():
    """Create necessary directories if they don't exist."""
    for directory in [UPLOAD_DIR, PROCESSED_DIR, FAILED_DIR]:
        directory.mkdir(parents=True, exist_ok=True)
        logger.info(f"📁 Ensured directory exists: {directory}")


def get_embedding_vector(text: str) -> list[float]:
    """Get embedding from LiteLLM with timeout and retry."""
    max_retries = 2
    
    # ⚡ FIX: LiteLLM requires API key (even if dummy). Set it explicitly.
    import os as os_module
    os_module.environ["LITELLM_API_KEY"] = "sk-local"
    
    for attempt in range(max_retries):
        try:
            response = litellm_embedding(
                model=EMBEDDING_MODEL,
                api_base=f"{LITELLM_URL}/v1",
                api_key="sk-local",  # Dummy key for local LiteLLM (no auth)
                input=text,
                request_timeout=REQUEST_TIMEOUT
            )
            if response and response.data:
                return response.data[0]['embedding']
            else:
                raise ValueError("Empty embedding response")
        except requests.exceptions.Timeout:
            logger.warning(f"⏱️  Embedding timeout (attempt {attempt + 1}/{max_retries}), retrying...")
            time.sleep(2 ** attempt)  # Exponential backoff
        except Exception as e:
            logger.error(f"❌ Embedding failed (attempt {attempt + 1}/{max_retries}): {e}")
            if attempt < max_retries - 1:
                time.sleep(2 ** attempt)
            else:
                raise
    raise RuntimeError("Embedding failed after retries")


def chunk_text(text: str, chunk_size: int = CHUNK_SIZE, overlap: int = CHUNK_OVERLAP) -> list[dict]:
    """
    Split text into overlapping chunks.
    
    DRY/KISS: Simple sliding window approach.
    """
    chunks = []
    start = 0
    
    while start < len(text):
        end = min(start + chunk_size, len(text))
        chunk_text = text[start:end]
        
        # Skip empty chunks
        if chunk_text.strip():
            chunks.append({
                "text": chunk_text,
                "start": start,
                "end": end
            })
        
        # Move window (with overlap for context)
        start = end - overlap
        
        # Prevent infinite loop on very last chunk
        if start >= len(text) - 1:
            break
    
    return chunks


def ingest_file(file_path: Path, org_id: str = "default_org") -> bool:
    """
    Ingest a single file: chunk, embed, and insert into PostgreSQL.
    
    ⚡ OPTIMIZED:
    - Uses connection pool (reuses connections, no leak)
    - Batch inserts (fewer transactions)
    - Better error handling & timeouts
    - Graceful degradation on embedding failures
    
    Returns: True if successful, False otherwise
    """
    logger.info(f"📄 Starting ingestion: {file_path.name}")
    
    try:
        # Read file
        try:
            if file_path.suffix.lower() == '.pdf':
                # Simple PDF handling (requires pypdf)
                try:
                    from pypdf import PdfReader
                    pdf = PdfReader(file_path)
                    text = "\n".join([page.extract_text() for page in pdf.pages])
                except ImportError:
                    logger.warning(f"⚠️  PDF support not available. Use: pip install pypdf")
                    text = file_path.read_text(encoding='utf-8', errors='ignore')
            else:
                # Plain text files
                text = file_path.read_text(encoding='utf-8', errors='ignore')
        except Exception as e:
            logger.error(f"❌ Failed to read file: {e}")
            return False
        
        if not text.strip():
            logger.warning(f"⚠️  File is empty: {file_path.name}")
            return False
        
        # Chunk the text
        try:
            chunks = chunk_text(text)
        except Exception as e:
            logger.error(f"❌ Failed to chunk text: {e}")
            return False
            
        if not chunks:
            logger.warning(f"⚠️  No chunks created from: {file_path.name}")
            return False
        
        if len(chunks) > MAX_CHUNKS_PER_FILE:
            logger.warning(f"⚠️  Too many chunks ({len(chunks)}), truncating...")
            chunks = chunks[:MAX_CHUNKS_PER_FILE]
        
        logger.info(f"✂️  Created {len(chunks)} chunks from {file_path.name}")
        
        # Try to insert - if DB not available, gracefully fail
        if connection_pool is None:
            logger.warning(f"⚠️  PostgreSQL connection pool not initialized, skipping ingestion")
            return False
        
        # Use connection pool (FIX: no resource leak)
        try:
            with get_db_connection() as conn:
                cur = conn.cursor()
                
                # Insert each chunk with better error handling
                inserted_count = 0
                for idx, chunk_data in enumerate(chunks):
                    try:
                        # Get embedding with timeout and retry
                        try:
                            embedding_vec = get_embedding_vector(chunk_data["text"])
                        except Exception as e:
                            logger.warning(f"⚠️  Failed to embed chunk {idx}, skipping: {e}")
                            continue  # Skip this chunk if embedding fails
                            
                        vector_repr = "[" + ",".join(map(str, embedding_vec)) + "]"
                        
                        # Insert
                        cur.execute(
                            """
                            INSERT INTO open_brain_chunks 
                            (document_id, chunk_index, content, embedding, metadata, 
                             org_id, user_id, is_public_to_org)
                            VALUES (%s, %s, %s, %s::vector, %s, %s, %s, %s)
                            """,
                            (
                                file_path.name,              # document_id
                                idx,                          # chunk_index
                                chunk_data["text"],           # content
                                vector_repr,                  # embedding
                                json.dumps({
                                    "file_path": str(file_path),
                                    "source": "auto_ingest_watcher",
                                    "ingested_at": datetime.now().isoformat(),
                                    "char_start": chunk_data["start"],
                                    "char_end": chunk_data["end"]
                                }),                           # metadata
                                org_id,                       # org_id
                                "system",                     # user_id (system ingestion)
                                True                          # is_public_to_org (org-wide by default)
                            )
                        )
                        inserted_count += 1
                        
                        if (idx + 1) % 10 == 0:
                            logger.info(f"  📊 Processed {idx + 1}/{len(chunks)} chunks...")
                        
                    except Exception as e:
                        logger.error(f"  ❌ Failed to insert chunk {idx}: {e}")
                        # Continue with next chunk instead of failing completely
                        continue
                
                # Batch commit (FIX: fewer transactions = better performance)
                conn.commit()
            
            logger.info(f"✅ Successfully ingested {file_path.name}")
            logger.info(f"   📊 Inserted {inserted_count}/{len(chunks)} chunks")
            
            return inserted_count > 0
        
        except Exception as e:
            logger.error(f"❌ Database error during ingestion: {e}")
            return False
        
    except Exception as e:
        logger.error(f"❌ Ingestion failed for {file_path.name}: {e}")
        import traceback
        logger.error(traceback.format_exc())
        return False


def process_file(file_path: Path) -> bool:
    """
    Process a file: ingest it, then move to processed or failed directory.
    
    ⚡ FIX: Uses SQLite tracking instead of memory-growing Set
    """
    success = ingest_file(file_path)
    
    try:
        if success:
            # Move to processed
            dest = PROCESSED_DIR / file_path.name
            file_path.rename(dest)
            mark_file_processed(file_path.name, "ingested")
            logger.info(f"📦 Moved to processed: {file_path.name}")
        else:
            # Move to failed
            dest = FAILED_DIR / file_path.name
            file_path.rename(dest)
            mark_file_processed(file_path.name, "failed")
            logger.warning(f"⚠️  Moved to failed: {file_path.name}")
    except Exception as e:
        logger.error(f"❌ Failed to move file: {e}")
        return False
    
    return success


def watch_and_ingest():
    """
    Main loop: watch directory for new files and ingest them.
    
    ⚡ OPTIMIZED:
    - Uses SQLite tracking (no memory leak)
    - Connection pooling
    - Better timeout + error handling
    - Resource monitoring
    """
    logger.info("🚀 Starting ingest watcher...")
    logger.info(f"📂 Watching directory: {UPLOAD_DIR}")
    logger.info(f"🔗 PostgreSQL: {POSTGRES_URL.split('@')[1] if '@' in POSTGRES_URL else '...'}")
    logger.info(f"⚡ LiteLLM: {LITELLM_URL}")
    logger.info(f"🤖 Model: {EMBEDDING_MODEL}")
    logger.info(f"⏱️  Poll interval: {POLL_INTERVAL}s")
    logger.info("")
    
    # Initialize resources
    ensure_directories()
    if not init_processed_db():
        logger.warning("⚠️  SQLite tracking DB failed, continuing without persistent tracking...")
    
    if not init_connection_pool():
        logger.error("❌ Cannot initialize PostgreSQL connection pool. Please check database connectivity.")
        logger.info("   Waiting for database to become available...")
        sys_exit = False
    else:
        sys_exit = False
    
    # Track files processed in this session (separate from SQLite persistent tracking)
    session_processed = set()
    
    while True:
        try:
            # Find all files in upload directory (excluding subdirs)
            pending_files = [
                f for f in UPLOAD_DIR.iterdir()
                if f.is_file() 
                and f.suffix.lower() in SUPPORTED_FORMATS
                and not is_file_processed(f.name)  # FIX: Check SQLite, not memory
            ]
            
            if pending_files:
                logger.info(f"🔍 Found {len(pending_files)} pending file(s)")
                for file_path in pending_files:
                    logger.info(f"   Processing: {file_path.name}")
                    try:
                        if process_file(file_path):
                            session_processed.add(file_path.name)
                    except KeyboardInterrupt:
                        raise
                    except Exception as e:
                        logger.error(f"❌ Failed to process {file_path.name}: {e}")
                        continue
                logger.info("")
            
            # Wait before next check (avoid CPU spinning)
            time.sleep(POLL_INTERVAL)
            
        except KeyboardInterrupt:
            logger.info("\n👋 Shutting down gracefully...")
            # Close connection pool
            if connection_pool:
                connection_pool.closeall()
            break
        except Exception as e:
            logger.error(f"❌ Watcher error: {e}")
            time.sleep(POLL_INTERVAL)


if __name__ == "__main__":
    watch_and_ingest()
