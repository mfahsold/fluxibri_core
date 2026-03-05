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
from pathlib import Path
from datetime import datetime
import psycopg2
from litellm import embedding as litellm_embedding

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

# Chunk settings (DRY/KISS: simple approach)
CHUNK_SIZE = 500  # Characters per chunk
CHUNK_OVERLAP = 50  # Overlap between chunks for context
POLL_INTERVAL = 10  # Seconds between checks

# File types to process
SUPPORTED_FORMATS = {'.txt', '.md', '.pdf', '.json'}

# Directories
PROCESSED_DIR = UPLOAD_DIR / "processed"
FAILED_DIR = UPLOAD_DIR / "failed"


def ensure_directories():
    """Create necessary directories if they don't exist."""
    for directory in [UPLOAD_DIR, PROCESSED_DIR, FAILED_DIR]:
        directory.mkdir(parents=True, exist_ok=True)
        logger.info(f"📁 Ensured directory exists: {directory}")


def get_embedding_vector(text: str) -> list[float]:
    """Get embedding from LiteLLM."""
    try:
        response = litellm_embedding(
            model=EMBEDDING_MODEL,
            api_base=f"{LITELLM_URL}/v1",
            input=text
        )
        return response.data[0]['embedding']
    except Exception as e:
        logger.error(f"❌ Embedding failed: {e}")
        raise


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
    
    Returns: True if successful, False otherwise
    """
    logger.info(f"📄 Starting ingestion: {file_path.name}")
    
    try:
        # Read file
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
        
        if not text.strip():
            logger.warning(f"⚠️  File is empty: {file_path.name}")
            return False
        
        # Chunk the text
        chunks = chunk_text(text)
        if not chunks:
            logger.warning(f"⚠️  No chunks created from: {file_path.name}")
            return False
        
        logger.info(f"✂️  Created {len(chunks)} chunks from {file_path.name}")
        
        # Connect to database
        conn = psycopg2.connect(POSTGRES_URL)
        cur = conn.cursor()
        
        # Insert each chunk
        inserted_count = 0
        for idx, chunk_data in enumerate(chunks):
            try:
                # Get embedding
                embedding_vec = get_embedding_vector(chunk_data["text"])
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
                continue
        
        conn.commit()
        cur.close()
        conn.close()
        
        logger.info(f"✅ Successfully ingested {file_path.name}")
        logger.info(f"   📊 Inserted {inserted_count}/{len(chunks)} chunks")
        
        return inserted_count > 0
        
    except Exception as e:
        logger.error(f"❌ Ingestion failed for {file_path.name}: {e}")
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
            logger.warning(f"⚠️  Moved to failed: {file_path.name}")
    except Exception as e:
        logger.error(f"❌ Failed to move file: {e}")
        return False
    
    return success


def watch_and_ingest():
    """
    Main loop: watch directory for new files and ingest them.
    
    DRY/KISS: Simple polling approach (no external dependencies).
    """
    logger.info("🚀 Starting ingest watcher...")
    logger.info(f"📂 Watching directory: {UPLOAD_DIR}")
    logger.info(f"🔗 PostgreSQL: {POSTGRES_URL.split('@')[1] if '@' in POSTGRES_URL else '...'}")
    logger.info(f"⚡ LiteLLM: {LITELLM_URL}")
    logger.info(f"🤖 Model: {EMBEDDING_MODEL}")
    logger.info(f"⏱️  Poll interval: {POLL_INTERVAL}s")
    logger.info("")
    
    ensure_directories()
    
    processed_files = set()  # Track what we've already processed
    
    while True:
        try:
            # Find all files in upload directory (excluding subdirs)
            pending_files = [
                f for f in UPLOAD_DIR.iterdir()
                if f.is_file() 
                and f.suffix.lower() in SUPPORTED_FORMATS
                and f.name not in processed_files
            ]
            
            if pending_files:
                logger.info(f"🔍 Found {len(pending_files)} pending file(s)")
                for file_path in pending_files:
                    logger.info(f"   Processing: {file_path.name}")
                    if process_file(file_path):
                        processed_files.add(file_path.name)
                logger.info("")
            
            # Wait before next check
            time.sleep(POLL_INTERVAL)
            
        except KeyboardInterrupt:
            logger.info("\n👋 Shutting down gracefully...")
            break
        except Exception as e:
            logger.error(f"❌ Watcher error: {e}")
            time.sleep(POLL_INTERVAL)


if __name__ == "__main__":
    watch_and_ingest()
