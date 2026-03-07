#!/usr/bin/env python3
"""
Fluxibri Ingest Watcher v2
==========================
Watches /app/uploads for new files, processes them with Docling, 
and ingests them into Cognee GraphRAG.
"""

import os
import time
import json
import logging
import requests
import asyncio
from pathlib import Path
from datetime import datetime

# Configure logging
logging.basicConfig(level=logging.INFO, format='[%(asctime)s] %(levelname)s: %(message)s')
logger = logging.getLogger("ingest_watcher")

# Configuration
UPLOAD_DIR = Path(os.environ.get("UPLOAD_DIR", "/app/uploads"))
STATUS_DIR = UPLOAD_DIR / ".status"
DOCLING_URL = os.environ.get("DOCLING_URL", "http://docling:5000")
COGNEE_API_URL = os.environ.get("COGNEE_API_URL", "http://cognee-mcp:8000")
POLL_INTERVAL = int(os.environ.get("POLL_INTERVAL", 5))

# Supported formats
SUPPORTED_FORMATS = {'.pdf', '.docx', '.txt', '.md', '.csv'}

def write_status(filename, status, percentage=0, error=None, details=None):
    """Writes status JSON for the Ingest Status API/Plugin."""
    try:
        STATUS_DIR.mkdir(parents=True, exist_ok=True)
        status_file = STATUS_DIR / f"{filename}.status.json"
        
        # Merge existing details
        current_details = {}
        if status_file.exists():
            try:
                with open(status_file, 'r') as f:
                    current_details = json.load(f).get("details", {})
            except: pass
        
        if details:
            current_details.update(details)

        status_data = {
            "filename": filename,
            "status": status,
            "percentage": percentage,
            "error": error,
            "updated_at": datetime.now().isoformat(),
            "details": current_details
        }
        with open(status_file, 'w') as f:
            json.dump(status_data, f, indent=2)
        logger.debug(f"📝 Status updated: {filename} -> {status} ({percentage}%)")
    except Exception as e:
        logger.error(f"Failed to write status for {filename}: {e}")

async def process_file(file_path: Path):
    filename = file_path.name
    start_time = time.time()
    logger.info(f"🚀 Starting pipeline for: {filename}")
    write_status(filename, "processing", percentage=5, details={"stage": "init"})

    text_content = ""
    try:
        # 1. Parsing Stage
        if file_path.suffix.lower() in {'.pdf', '.docx'}:
            logger.info(f"🔍 Parsing: Sending {filename} to Docling at {DOCLING_URL}...")
            write_status(filename, "processing", percentage=10, details={"stage": "parsing"})
            
            p_start = time.time()
            with open(file_path, "rb") as f:
                response = requests.post(f"{DOCLING_URL}/v1/convert/file", files={"files": f}, timeout=1200)
            
            p_dur = time.time() - p_start
            if response.status_code == 200:
                result = response.json()
                text_content = result.get("content") or result.get("text") or ""
                if not text_content and "document" in result:
                    text_content = str(result["document"])
                logger.info(f"✅ Parsed {filename} in {p_dur:.2f}s ({len(text_content)} chars)")
            else:
                raise Exception(f"Docling failed (HTTP {response.status_code}): {response.text}")
        else:
            logger.info(f"📄 Reading {filename} as plain text...")
            text_content = file_path.read_text(errors='ignore')
            logger.info(f"✅ Read {len(text_content)} chars")

        if not text_content or len(text_content.strip()) < 10:
            raise Exception("No usable text extracted")

        write_status(filename, "processing", percentage=50, details={"stage": "ingesting", "chars": len(text_content)})

        # 2. Ingestion Stage
        logger.info(f"🧠 Ingesting to Cognee...")
        i_start = time.time()
        try:
            import cognee
            await cognee.add(text_content, dataset_name="main_dataset")
            logger.info("🔀 Cognifying (Graph Building)...")
            write_status(filename, "processing", percentage=75, details={"stage": "cognifying"})
            await cognee.cognify()
            i_dur = time.time() - i_start
            logger.info(f"✨ Ingested to Cognee in {i_dur:.2f}s")
            success = True
        except Exception as e_cog:
            logger.error(f"💥 Cognee SDK Error: {e_cog}")
            success = False
            error_msg = f"Cognee Error: {str(e_cog)}"

        if success:
            dur = time.time() - start_time
            logger.info(f"🏁 {filename} processed in {dur:.2f}s.")
            write_status(filename, "ingested", percentage=100, details={"total_duration": dur})
            processed_dir = UPLOAD_DIR / "processed"
            processed_dir.mkdir(exist_ok=True)
            if (processed_dir / filename).exists(): (processed_dir / filename).unlink()
            file_path.rename(processed_dir / filename)
        else:
            raise Exception(error_msg)

    except Exception as e:
        dur = time.time() - start_time
        logger.error(f"❌ Error processing {filename} after {dur:.2f}s: {e}")
        write_status(filename, "failed", error=str(e), details={"total_duration": dur})
        failed_dir = UPLOAD_DIR / "failed"
        failed_dir.mkdir(exist_ok=True)
        if (failed_dir / filename).exists(): (failed_dir / filename).unlink()
        file_path.rename(failed_dir / filename)

async def main():
    logger.info("👀 Fluxibri Ingest Watcher started.")
    logger.info(f"📁 Watching: {UPLOAD_DIR}")
    
    # Ensure directories
    STATUS_DIR.mkdir(parents=True, exist_ok=True)
    (UPLOAD_DIR / "processed").mkdir(exist_ok=True)
    (UPLOAD_DIR / "failed").mkdir(exist_ok=True)

    while True:
        # Look for new files
        for item in UPLOAD_DIR.iterdir():
            if item.is_file() and item.suffix.lower() in SUPPORTED_FORMATS:
                # Check if it's already being processed (has status file)
                status_file = STATUS_DIR / f"{item.name}.status.json"
                if not status_file.exists():
                    await process_file(item)
        
        await asyncio.sleep(POLL_INTERVAL)

if __name__ == "__main__":
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        logger.info("Bye!")
