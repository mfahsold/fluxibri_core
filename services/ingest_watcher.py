#!/usr/bin/env python3
"""
INGEST WATCHER: Auto-ingest documents from OpenWebUI uploads → MCP Open Brain

ARCHITECTURE (March 2026 - Option 3: Hybrid Unified Knowledge):
- Watch a directory for new files
- Auto-chunk & embed them  
- Store in mcp-open-brain (single source of truth)
- Zero user interaction (other than upload button)

Single Source of Truth:
- mcp-open-brain is the ONLY knowledge store (DRY principle)
- Used by: OpenWebUI, Claude CLI, GitHub Copilot, all MCP clients
- Not pgvector (pgvector RAG in OpenWebUI is disabled)

Usage:
  python3 ingest_watcher.py
  
Environment Variables:
  UPLOAD_DIR - Directory to watch (default: /app/uploads)
  LITELLM_URL - LiteLLM endpoint (default: localhost:4000)
  MCP_BRAIN_URL - mcp-open-brain HTTP endpoint (default: localhost:8080)
  EMBEDDING_MODEL - Model to use for embeddings
  ORG_ID - Organization context (default: default_org)
"""

import os
import sys
import time
import json
import logging
import sqlite3
from pathlib import Path
from datetime import datetime
import requests

# Configure logging
logging.basicConfig(
    level=logging.DEBUG,  # Changed from INFO to DEBUG for crash debugging
    format='[%(asctime)s] %(levelname)s: %(message)s'
)
logger = logging.getLogger("ingest_watcher")

# ============================================================================
# CONFIGURATION - MARCH 2026: MCP-CENTRIC KNOWLEDGE STORE
# ============================================================================

# File paths
UPLOAD_DIR = Path(os.environ.get("UPLOAD_DIR", "/app/uploads"))
PROCESSED_DIR = UPLOAD_DIR / "processed"
FAILED_DIR = UPLOAD_DIR / "failed"
STATUS_DIR = UPLOAD_DIR.parent / "ingest-status"  # Separate dir to avoid recursion
PROCESSED_DB = UPLOAD_DIR / ".processed_files.db"

# APIs
LITELLM_URL = os.environ.get("LITELLM_URL", "http://localhost:4000")
MCP_BRAIN_URL = os.environ.get("MCP_BRAIN_URL", "http://mcp-open-brain:8080")
EMBEDDING_MODEL = os.environ.get("EMBEDDING_MODEL", "multilingual-e5-large-instruct")

# Organization context
ORG_ID = os.environ.get("ORG_ID", "default_org")
SOURCE = "openwebui_auto_ingest"

# ⚡ PERFORMANCE: Tuned parameters
# NOTE: 2048 chars ≈ 400-500 tokens (baseline per research recommendations)
CHUNK_SIZE = 2048  # Characters per chunk
CHUNK_OVERLAP = 200  # Character overlap between chunks (10% of chunk_size)
POLL_INTERVAL = 30  # Seconds between file checks
MAX_CHUNKS_PER_FILE = 500  # Safety limit
REQUEST_TIMEOUT = 30  # Timeout for embedding/MCP calls

# File types to process
SUPPORTED_FORMATS = {'.txt', '.md', '.pdf', '.json'}


# ============================================================================
# STATUS TRACKING - User Feedback (writes JSON status files)
# ============================================================================

def write_ingest_status(doc_name: str, status: str, chunk_count: int = 0, 
                        percentage: int = 0, error: str = None, details: dict = None):
    """
    Write ingest status JSON to dedicated status directory.
    Prevents recursive ingestion of status files.
    Example: document.md → ingest-status/document.md.status.json
    """
    try:
        STATUS_DIR.mkdir(parents=True, exist_ok=True)
        status_file = STATUS_DIR / f"{doc_name}.status.json"
        status_data = {
            "filename": doc_name,
            "status": status,  # pending|processing|ingested|failed
            "chunk_count": chunk_count,
            "percentage": percentage,
            "error": error,
            "updated_at": datetime.now().isoformat(),
            "embedding_enabled": True,
            "details": details or {}
        }
        
        with open(status_file, 'w') as f:
            json.dump(status_data, f, indent=2)
        
        logger.debug(f"📊 Status update for {doc_name}: {status} ({percentage}%)")
    except Exception as e:
        logger.warning(f"⚠️  Failed to write status file: {e}")


# ============================================================================
# DATABASE & TRACKING (SQLite - persistent, no memory leak)
# ============================================================================

def init_processed_db():
    """Initialize SQLite tracking database (prevents memory leak)."""
    try:
        # Note: sqlite3.enable_callback_tracebacks() removed - deprecated/requires args in newer Python
        conn = sqlite3.connect(str(PROCESSED_DB))
        cur = conn.cursor()
        cur.execute('''
            CREATE TABLE IF NOT EXISTS processed_files (
                filename TEXT PRIMARY KEY,
                processed_at TIMESTAMP,
                status TEXT,
                chunk_count INTEGER DEFAULT 0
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


def mark_file_processed(filename: str, status: str = "ingested", chunk_count: int = 0):
    """Mark file as processed in SQLite."""
    try:
        conn = sqlite3.connect(str(PROCESSED_DB))
        cur = conn.cursor()
        cur.execute(
            'INSERT OR REPLACE INTO processed_files (filename, processed_at, status, chunk_count) VALUES (?, ?, ?, ?)',
            (filename, datetime.now().isoformat(), status, chunk_count)
        )
        conn.commit()
        conn.close()
    except Exception as e:
        logger.warning(f"⚠️  Failed to mark file processed: {e}")


# ============================================================================
# EMBEDDING (Direct to llama-box with --embedding flag enabled)
# ============================================================================

def get_embedding_vector(text: str) -> list[float]:
    """Get embedding from dedicated embedding-server (sentence-transformers)."""
    max_retries = 2
    
    logger.debug(f"🔍 get_embedding_vector called (text length: {len(text)})")
    
    for attempt in range(max_retries):
        try:
            logger.debug(f"  Attempt {attempt + 1}: Calling embedding-server API...")
            # Call embedding-server /v1/embeddings endpoint (OpenAI-compatible)
            response = requests.post(
                f"http://embedding-server:8000/v1/embeddings",  # FIXED: Use embedding-server, not llama-box
                json={"input": text, "model": EMBEDDING_MODEL},
                timeout=REQUEST_TIMEOUT,
                headers={"Content-Type": "application/json"}
            )
            logger.debug(f"  HTTP {response.status_code} from embedding-server")
            
            if response.status_code == 200:
                data = response.json()
                if data.get("data") and len(data["data"]) > 0:
                    return data["data"][0]["embedding"]
                else:
                    raise ValueError("Empty embedding response")
            else:
                raise ValueError(f"HTTP {response.status_code}: {response.text[:200]}")
                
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


# ============================================================================
# TEXT CHUNKING
# ============================================================================

def chunk_text(text: str, chunk_size: int = CHUNK_SIZE, overlap: int = CHUNK_OVERLAP) -> list[dict]:
    """
    Split text into overlapping chunks.
    
    Simple sliding window approach:
    - Each chunk: chunk_size characters
    - Overlap: overlap characters (for context preservation)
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
        
        # Prevent infinite loop: if we've reached the end, or can't make progress, stop
        if end >= len(text) or start + chunk_size >= len(text):
            break
    
    return chunks


# ============================================================================
# MCP BRAIN INTEGRATION - Single Source of Truth
# ============================================================================

def call_mcp_brain_remember(doc_name: str, chunk_idx: int, chunk_text: str) -> bool:
    """
    Store a document chunk in mcp-open-brain via direct HTTP REST API.
    
    This is the NEW unified knowledge store (March 2026 - DRY principle).
    
    Direct REST endpoint (bypasses MCP session requirement):
      POST /api/store_memory
      Body: {document_id, content, org_id, user_id, is_public_to_org, metadata}
      
    Note: mcp-open-brain creates embeddings internally, we just send text.
    """
    logger.debug(f"🧠 call_mcp_brain_remember: chunk {chunk_idx}, content length {len(chunk_text)}")
    try:
        # Prepare direct REST API payload
        logger.debug(f"  Preparing REST API payload...")
        payload = {
            "document_id": f"{doc_name}#chunk{chunk_idx}",
            "content": chunk_text,
            "org_id": ORG_ID,
            "user_id": "system",
            "is_public_to_org": True,
            "metadata": {
                "source": "openwebui_upload",
                "original_document": doc_name,
                "chunk_index": chunk_idx,
                "tags": ["document", "openwebui", f"doc:{doc_name}", "auto-ingested"]
            }
        }
        
        logger.debug(f"  Calling REST API: {MCP_BRAIN_URL}/api/store_memory")
        response = requests.post(
            f"{MCP_BRAIN_URL}/api/store_memory",
            json=payload,
            timeout=REQUEST_TIMEOUT,
            headers={"Content-Type": "application/json"}
        )
        logger.debug(f"  MCP response: HTTP {response.status_code}")
        
        if response.status_code == 200:
            result = response.json()
            # REST API returns {"success": true, "message": "..."}
            if result.get("success"):
                logger.debug(f"   ✅ Stored chunk {chunk_idx}: {result.get('message', 'OK')}")
                return True
            else:
                error_msg = result.get("error", "Unknown error")
                logger.error(f"   ❌ API Error: {error_msg}")
                return False
        else:
            logger.error(f"   ❌ HTTP {response.status_code}: {response.text[:200]}")
            return False
            
    except requests.exceptions.Timeout:
        logger.error(f"   ⏱️  Timeout calling mcp-open-brain (chunk {chunk_idx})")
        return False
    except Exception as e:
        logger.error(f"   ❌ Failed to call mcp-open-brain: {e}")
        return False


# ============================================================================
# FILE INGESTION
# ============================================================================

def ingest_file(file_path: Path) -> bool:
    """
    Ingest a single file: chunk, embed, and store in mcp-open-brain.
    
    Architecture (March 2026 - Option 3):
    1. Read file content
    2. Split into chunks (200 char, 20 char overlap)
    3. Get embedding from LiteLLM (Qwen 0.5B)
    4. Store each chunk in mcp-open-brain via remember() ← SINGLE SOURCE OF TRUTH
    5. Track processed file in SQLite
    
    Returns: True if any chunks were successfully stored, False otherwise
    """
    logger.info(f"📄 Starting ingestion: {file_path.name}")
    logger.debug(f"  File path: {file_path}")
    logger.debug(f"  File size: {file_path.stat().st_size} bytes")
    
    try:
        # ========== STEP 1: READ FILE ==========
        logger.debug("  STEP 1: Reading file...")
        try:
            if file_path.suffix.lower() == '.pdf':
                # PDF support (requires pypdf)
                try:
                    from pypdf import PdfReader
                    pdf = PdfReader(file_path)
                    text = "\n".join([page.extract_text() for page in pdf.pages])
                except ImportError:
                    logger.warning(f"⚠️  PDF support not installed. Using fallback: pip install pypdf")
                    text = file_path.read_text(encoding='utf-8', errors='ignore')
            else:
                # Plain text files (.txt, .md, .json, etc.)
                text = file_path.read_text(encoding='utf-8', errors='ignore')
        except Exception as e:
            logger.error(f"❌ Failed to read file: {e}")
            return False
        
        if not text.strip():
            logger.warning(f"⚠️  File is empty: {file_path.name}")
            return False
        
        # ========== STEP 2: CHUNK TEXT ==========
        logger.debug(f"  STEP 2: Chunking text (length: {len(text)})...")
        try:
            chunks = chunk_text(text, CHUNK_SIZE, CHUNK_OVERLAP)
            logger.debug(f"  Created {len(chunks)} chunks")
        except Exception as e:
            logger.error(f"❌ Failed to chunk text: {e}")
            return False
            
        if not chunks:
            logger.warning(f"⚠️  No chunks created from: {file_path.name}")
            return False
        
        if len(chunks) > MAX_CHUNKS_PER_FILE:
            logger.warning(f"⚠️  Too many chunks ({len(chunks)}), truncating to {MAX_CHUNKS_PER_FILE}...")
            chunks = chunks[:MAX_CHUNKS_PER_FILE]
        
        logger.info(f"✂️  Created {len(chunks)} chunks from {file_path.name}")
        write_ingest_status(file_path.name, "processing", chunk_count=len(chunks), percentage=10,
                          details={"stage": "embedding", "total_chunks": len(chunks), "processed": 0})
        
        # ========== STEP 3: STORE EACH CHUNK IN MCP-BRAIN ==========
        logger.debug(f"  STEP 3: Storing {len(chunks)} chunks in mcp-open-brain...")
        stored_count = 0
        for idx, chunk_data in enumerate(chunks):
            logger.debug(f"  Processing chunk {idx + 1}/{len(chunks)}")
            try:
                # Store in mcp-open-brain (mcp-open-brain creates embeddings internally)
                success = call_mcp_brain_remember(
                    doc_name=file_path.name,
                    chunk_idx=idx,
                    chunk_text=chunk_data["text"]
                )
                
                if success:
                    stored_count += 1
                    # Update progress bar every 10 chunks or at completion
                    progress = 10 + int(80 * stored_count / len(chunks))
                    if (idx + 1) % 10 == 0 or idx == len(chunks) - 1:
                        write_ingest_status(
                            file_path.name, 
                            "processing", 
                            chunk_count=len(chunks),
                            percentage=progress,
                            details={"stage": "embedding", "processed": stored_count, "total": len(chunks)}
                        )
                        logger.info(f"  📊 Processed {idx + 1}/{len(chunks)} chunks... ({progress}%)")
                
            except Exception as e:
                logger.error(f"  ❌ Failed to process chunk {idx}: {e}")
                continue  # Skip this chunk but continue with others
        
        # ========== STEP 4: REPORT RESULTS ==========
        if stored_count > 0:
            logger.info(f"✅ Successfully ingested {file_path.name}")
            logger.info(f"   📊 Stored {stored_count}/{len(chunks)} chunks in Open Brain")
            write_ingest_status(
                file_path.name, 
                "ingested", 
                chunk_count=stored_count,
                percentage=100,
                details={"success": True, "stored": stored_count, "total": len(chunks), "embedding": "multilingual-e5-large"}
            )
            mark_file_processed(file_path.name, "ingested", chunk_count=stored_count)
            return True
        else:
            logger.error(f"❌ No chunks stored for {file_path.name}")
            write_ingest_status(
                file_path.name,
                "failed",
                percentage=0,
                error="No chunks were successfully stored"
            )
            return False
        
    except Exception as e:
        logger.error(f"❌ Ingestion failed for {file_path.name}: {e}")
        import traceback
        logger.error(traceback.format_exc())
        return False


def process_file(file_path: Path) -> bool:
    """
    Process a file: ingest it, then move to processed or failed directory.
    """
    success = ingest_file(file_path)
    
    try:
        if success:
            # Move to processed
            dest = PROCESSED_DIR / file_path.name
            file_path.rename(dest)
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


def ensure_directories():
    """Create necessary directories if they don't exist."""
    for directory in [UPLOAD_DIR, PROCESSED_DIR, FAILED_DIR]:
        directory.mkdir(parents=True, exist_ok=True)
        logger.info(f"📁 Ensured directory exists: {directory}")


# ============================================================================
# MAIN LOOP
# ============================================================================

def watch_and_ingest():
    """
    Main loop: watch directory for new files and ingest them.
    
    Architecture (March 2026 - Option 3: Hybrid/MCP-Centric):
    - Watch upload directory
    - Ingest files to mcp-open-brain (single source of truth)
    - NOT to pgvector (pgvector RAG disabled in OpenWebUI)
    - Track processed files in SQLite
    """
    logger.info("🚀 Starting ingest watcher (MCP-Brain backend)...")
    logger.info(f"📂 Watching directory: {UPLOAD_DIR}")
    logger.info(f"🧠 MCP Brain: {MCP_BRAIN_URL}")
    logger.info(f"⚡ LiteLLM: {LITELLM_URL}")
    logger.info(f"🤖 Model: {EMBEDDING_MODEL}")
    logger.info(f"🏢 Org: {ORG_ID}")
    logger.info(f"⏱️  Poll interval: {POLL_INTERVAL}s")
    logger.info("")
    
    # Initialize resources
    ensure_directories()
    if not init_processed_db():
        logger.warning("⚠️  SQLite tracking DB failed, continuing without persistent tracking...")
    
    # Track files processed in this session
    session_processed = set()
    
    while True:
        try:
            # Find all files in upload directory (excluding subdirs)
            pending_files = [
                f for f in UPLOAD_DIR.iterdir()
                if f.is_file() 
                and f.suffix.lower() in SUPPORTED_FORMATS
                and not f.name.endswith('.ingest-status.json')
                and not f.name.startswith('.')
                and not is_file_processed(f.name)  # Check SQLite persistent tracking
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
            break
        except Exception as e:
            logger.error(f"❌ Watcher error: {e}")
            time.sleep(5)  # Wait before retrying


if __name__ == "__main__":
    try:
        watch_and_ingest()
    except Exception as e:
        logger.error(f"❌ Fatal error: {e}")
        sys.exit(1)
