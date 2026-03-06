#!/usr/bin/env python3
"""
INGEST STATUS API - REST Endpoint for ingest-watcher progress tracking

Provides real-time feedback on document ingestion status:
- /api/ingest/status - List all processed/pending files
- /api/ingest/status/{filename} - Get status of specific file
- Writes .ingest-status.json beside each document
- Can be called from OpenWebUI frontend for progress bars
"""

from fastapi import FastAPI, HTTPException
from datetime import datetime
import sqlite3
import json
import logging
from pathlib import Path
from typing import Optional

logger = logging.getLogger("ingest-api")

app = FastAPI(title="Ingest Status API")

# Configuration (same as ingest-watcher / OpenWebUI mount)
UPLOAD_DIR = Path("/app/backend/data/uploads") if Path("/app/backend/data/uploads").exists() else Path("./uploads")
STATUS_DIR = UPLOAD_DIR.parent / "ingest-status"  # Dedicated status directory
PROCESSED_DB = UPLOAD_DIR / ".processed_files.db"


def get_file_status(filename: str) -> dict:
    """Get detailed status of a file from SQLite and .ingest-status.json"""
    
    # 1. Check SQLite for tracking info
    try:
        conn = sqlite3.connect(str(PROCESSED_DB))
        conn.row_factory = sqlite3.Row
        cur = conn.cursor()
        cur.execute('SELECT * FROM processed_files WHERE filename = ?', (filename,))
        db_row = cur.fetchone()
        conn.close()
    except Exception as e:
        db_row = None
        logger.warning(f"Failed to query DB for {filename}: {e}")
    
    # 2. Check for status file in dedicated directory
    status_file = STATUS_DIR / f"{filename}.status.json"
    detailed_status = {}
    
    if status_file.exists():
        try:
            with open(status_file, 'r') as f:
                detailed_status = json.load(f)
        except Exception as e:
            logger.warning(f"Failed to read status file {status_file}: {e}")
    
    # 3. Build response
    if db_row:
        return {
            "filename": filename,
            "status": db_row['status'],
            "chunk_count": db_row['chunk_count'],
            "processed_at": db_row['processed_at'],
            "percentage": detailed_status.get("percentage", 100 if db_row['status'] == "ingested" else 0),
            "error": detailed_status.get("error", None),
            "embedding_enabled": detailed_status.get("embedding_enabled", True),
            "details": detailed_status.get("details", {})
        }
    elif (UPLOAD_DIR / filename).exists():
        return {
            "filename": filename,
            "status": "pending",
            "chunk_count": 0,
            "processed_at": None,
            "percentage": detailed_status.get("percentage", 0),
            "error": None,
            "embedding_enabled": True,
            "details": {"waiting_for_processing": True}
        }
    else:
        raise HTTPException(status_code=404, detail=f"File {filename} not found")


@app.get("/health")
def health():
    """Health check endpoint"""
    return {"status": "healthy", "service": "ingest-status-api"}


@app.get("/api/ingest/status")
def list_ingest_status():
    """List all uploaded files with their ingestion status"""

    files_by_name = {}

    # Scan upload directory for pending files
    if UPLOAD_DIR.exists():
        for f in UPLOAD_DIR.iterdir():
            if (
                f.is_file()
                and f.name.endswith((".txt", ".md", ".pdf", ".json"))
                and not f.name.startswith(".")
            ):
                try:
                    files_by_name[f.name] = get_file_status(f.name)
                except Exception:
                    continue

    # Add already processed files from SQLite so users still see completion history
    if PROCESSED_DB.exists():
        try:
            conn = sqlite3.connect(str(PROCESSED_DB))
            conn.row_factory = sqlite3.Row
            cur = conn.cursor()
            cur.execute(
                "SELECT filename FROM processed_files ORDER BY processed_at DESC LIMIT 100"
            )
            for row in cur.fetchall():
                filename = row["filename"]
                if filename not in files_by_name:
                    try:
                        files_by_name[filename] = get_file_status(filename)
                    except Exception:
                        continue
            conn.close()
        except Exception as e:
            logger.warning(f"Failed to load processed file history: {e}")

    files = list(files_by_name.values())
    
    # Sort: pending first, then by date
    files.sort(key=lambda x: (
        0 if x['status'] == 'pending' else 1,
        x['processed_at'] or ''
    ), reverse=True)
    
    return {
        "total_files": len(files),
        "pending": sum(1 for f in files if f['status'] == 'pending'),
        "processed": sum(1 for f in files if f['status'] == 'ingested'),
        "failed": sum(1 for f in files if f['status'] == 'failed'),
        "files": files
    }


@app.get("/api/ingest/status/{filename}")
def get_ingest_status(filename: str):
    """Get detailed status of a specific file"""
    return get_file_status(filename)


@app.post("/api/ingest/notify/{filename}")
def notify_status(filename: str, status: str, chunk_count: int = 0, percentage: int = 0, error: Optional[str] = None):
    """
    Internal endpoint: ingest-watcher calls this to update status
    (Can be called directly or via webhook)
    """
    
    try:
        status_data = {
            "filename": filename,
            "status": status,
            "chunk_count": chunk_count,
            "percentage": percentage,
            "error": error,
            "updated_at": datetime.now().isoformat(),
            "embedding_enabled": True
        }
        
        # Write status file
        status_file = UPLOAD_DIR / f"{filename}.ingest-status.json"
        with open(status_file, 'w') as f:
            json.dump(status_data, f, indent=2)
        
        logger.info(f"✅ Recorded ingest status for {filename}: {status} ({chunk_count} chunks, {percentage}%)")
        
        return {"success": True, "message": f"Status recorded for {filename}"}
    
    except Exception as e:
        logger.error(f"❌ Failed to record status for {filename}: {e}")
        raise HTTPException(status_code=500, detail=str(e))


if __name__ == "__main__":
    import uvicorn
    
    # Configure logging
    logging.basicConfig(
        level=logging.INFO,
        format='[%(asctime)s] %(levelname)s: %(message)s'
    )
    
    logger.info(f"🚀 Starting Ingest Status API on port 8090")
    logger.info(f"   Upload directory: {UPLOAD_DIR}")
    logger.info(f"   Status endpoint: http://0.0.0.0:8090/api/ingest/status")
    
    uvicorn.run(app, host="0.0.0.0", port=8090, log_level="info")
