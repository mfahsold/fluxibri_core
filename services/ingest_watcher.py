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

def write_status(filename, status, percentage=0, error=None, details=None, log_entry=None, snippet=None):
    """Writes status JSON for the Ingest Status API/Plugin."""
    try:
        STATUS_DIR.mkdir(parents=True, exist_ok=True)
        status_file = STATUS_DIR / f"{filename}.status.json"
        
        # Load existing data
        existing_data = {}
        if status_file.exists():
            try:
                with open(status_file, 'r') as f:
                    existing_data = json.load(f)
            except: pass
        
        # Extract display name (original filename) if not already set
        # Open WebUI pattern: UUID_original.pdf
        display_name = existing_data.get("display_name")
        if not display_name:
            if "_" in filename and len(filename.split("_")[0]) == 36: # Simple UUID check
                display_name = filename.split("_", 1)[1]
            else:
                display_name = filename

        data = {
            "filename": filename,
            "display_name": display_name,
            "status": status,
            "percentage": percentage,
            "error": error,
            "updated_at": datetime.now().isoformat(),
            "details": existing_data.get("details", {}),
            "history": existing_data.get("history", [])
        }
        
        if details:
            data["details"].update(details)
        
        if log_entry:
            data["history"].append({
                "timestamp": datetime.now().isoformat(),
                "message": log_entry,
                "snippet": snippet # Content peek
            })
            # Keep only last 20 entries
            data["history"] = data["history"][-20:]

        with open(status_file, 'w') as f:
            json.dump(data, f, indent=2)
    except Exception as e:
        logger.error(f"Failed to write status for {filename}: {e}")

async def is_cancelled(filename):
    """Checks if a cancellation request exists for the file."""
    cancel_file = STATUS_DIR / f"{filename}.cancel"
    if cancel_file.exists():
        logger.info(f"🛑 Cancellation signal detected for {filename}")
        return True
    return False

def remove_cancel_signal(filename):
    """Cleanup the cancel sentinel file."""
    cancel_file = STATUS_DIR / f"{filename}.cancel"
    if cancel_file.exists():
        cancel_file.unlink()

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
            write_status(filename, "processing", percentage=10, details={"stage": "parsing"}, log_entry="Layout-Analyse gestartet (Docling)...")
            
            p_start = time.time()
            with open(file_path, "rb") as f:
                response = requests.post(f"{DOCLING_URL}/v1/convert/file", files={"files": f}, timeout=1200)
            
            p_dur = time.time() - p_start
            if response.status_code == 200:
                write_status(filename, "processing", percentage=40, log_entry=f"Dokumenten-Struktur erfolgreich extrahiert ({p_dur:.1f}s).")
                result = response.json()
                text_content = result.get("content") or result.get("text") or ""
                if not text_content and "document" in result:
                    text_content = str(result["document"])
                logger.info(f"✅ Parsed {filename} in {p_dur:.2f}s ({len(text_content)} chars)")
                
                # Content Peek after parsing
                if text_content:
                    clean_peek = " ".join(text_content[:200].split())
                    snippet = clean_peek[:80] + "..." if len(clean_peek) > 80 else clean_peek
                    write_status(filename, "processing", percentage=45, log_entry="Text analysiert, bereite Vektorisierung vor...", snippet=snippet)
            else:
                raise Exception(f"Docling failed (HTTP {response.status_code}): {response.text}")
        else:
            logger.info(f"📄 Reading {filename} as plain text...")
            text_content = file_path.read_text(errors='ignore')
            logger.info(f"✅ Read {len(text_content)} chars")
            if text_content:
                clean_peek = " ".join(text_content[:200].split())
                snippet = clean_peek[:80] + "..." if len(clean_peek) > 80 else clean_peek
                write_status(filename, "processing", percentage=45, log_entry="Text geladen.", snippet=snippet)

        if await is_cancelled(filename):
            logger.info(f"🛑 Aborting {filename} after parsing due to cancellation.")
            write_status(filename, "failed", error="Abgebrochen durch Benutzer", log_entry="Vorgang nach Parsing abgebrochen.")
            remove_cancel_signal(filename)
            return

        if not text_content or len(text_content.strip()) < 10:
            raise Exception("No usable text extracted")

        write_status(filename, "processing", percentage=50, details={"stage": "ingesting", "chars": len(text_content)})

        # 2. Ingestion Stage
        logger.info(f"🧠 Ingesting to Cognee...")
        write_status(filename, "processing", percentage=55, details={"stage": "ingesting"}, log_entry="Text-Vektorisierung und semantisches Chunking...")
        i_start = time.time()
        try:
            import cognee
            await cognee.add(text_content, dataset_name="main_dataset")
            
            logger.info("🔀 Cognifying (Graph Building)...")
            write_status(filename, "processing", percentage=75, details={"stage": "cognifying"}, log_entry="Knowledge Graph Mapping (Extraktion von Entitäten & Relationen)...")
            
            await cognee.cognify()
            i_dur = time.time() - i_start
            logger.info(f"✨ Ingested to Cognee in {i_dur:.2f}s")
            # Final peek before completion
            last_peek = " ".join(text_content[-300:].split())
            final_snippet = "..." + last_peek[-120:] if len(last_peek) > 120 else last_peek
            write_status(filename, "processing", percentage=95, log_entry="Gedächtnis-Integration abgeschlossen.", snippet=final_snippet)
            success = True
        except Exception as e_cog:
            logger.error(f"💥 Cognee SDK Error: {e_cog}")
            success = False
            error_msg = f"Cognee Error: {str(e_cog)}"

        remove_cancel_signal(filename)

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
        remove_cancel_signal(filename)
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
