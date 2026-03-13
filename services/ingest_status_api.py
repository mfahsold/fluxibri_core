#!/usr/bin/env python3
import os
import json
import logging
from pathlib import Path
from flask import Flask, jsonify, abort, redirect
from flask_cors import CORS
from datetime import datetime, timezone

# Configure logging
logging.basicConfig(level=logging.INFO, format='[%(asctime)s] %(levelname)s: %(message)s')
logger = logging.getLogger("ingest_status_api")

app = Flask(__name__)
CORS(app)  # Enable CORS for OpenWebUI access

# Configuration
UPLOAD_DIR = Path(os.environ.get("UPLOAD_DIR", "/app/uploads"))
STATUS_DIR = UPLOAD_DIR / ".status"
STATUS_STALE_SECONDS = int(os.environ.get("INGEST_STATUS_STALE_SECONDS", 30))


def _to_datetime(value):
    """Parse ISO-8601 string into datetime (best effort)."""
    if not value or not isinstance(value, str):
        return None
    try:
        normalized = value.replace("Z", "+00:00")
        dt = datetime.fromisoformat(normalized)
        if dt.tzinfo is None:
            dt = dt.replace(tzinfo=timezone.utc)
        return dt
    except Exception:
        return None


def _with_live_fields(data):
    """Enrich raw status with derived, enduser-friendly live fields."""
    enriched = dict(data)
    now = datetime.now(timezone.utc)
    updated_dt = _to_datetime(enriched.get("updated_at"))
    age_seconds = None
    if updated_dt:
        age_seconds = max(0.0, (now - updated_dt).total_seconds())

    details = enriched.get("details") or {}
    stage = details.get("stage")
    substage = details.get("substage")
    status_value = enriched.get("status")

    enriched['status_age_s'] = round(age_seconds, 1) if age_seconds is not None else None
    enriched['is_live'] = bool(status_value in {'processing', 'cancelling', 'pending_resume'} and age_seconds is not None and age_seconds <= STATUS_STALE_SECONDS)
    enriched['is_stale'] = bool(status_value in {'processing', 'cancelling', 'pending_resume'} and age_seconds is not None and age_seconds > STATUS_STALE_SECONDS)
    enriched['current_step'] = substage or stage or 'unknown'
    enriched['is_resuming'] = bool(status_value == 'pending_resume')

    return enriched


@app.route('/', methods=['GET'])
def root():
    return redirect('/api/ingest/status')

@app.route('/health', methods=['GET'])
def health():
    return jsonify({"status": "healthy", "status_dir": str(STATUS_DIR), "stale_after_s": STATUS_STALE_SECONDS})

@app.route('/api/ingest/status', methods=['GET'])
def get_all_status():
    """Returns status of all files in the ingest-status directory."""
    logger.info("🔍 Fetching all ingestion statuses...")
    if not STATUS_DIR.exists():
        logger.warning(f"⚠️ Status directory not found: {STATUS_DIR}")
        return jsonify({"total_files": 0, "files": []})
    
    files_status = []
    status_files = list(STATUS_DIR.glob("*.status.json"))
    
    for sf in status_files:
        try:
            with open(sf, 'r') as f:
                data = json.load(f)
                files_status.append(_with_live_fields(data))
        except Exception as e:
            logger.error(f"❌ Failed to read status file {sf}: {e}")
            
    # Sort by updated_at descending
    files_status.sort(key=lambda x: x.get('updated_at', ''), reverse=True)
    
    logger.info(f"✅ Returning {len(files_status)} status entries.")
    return jsonify({
        "total_files": len(files_status),
        "files": files_status
    })

@app.route('/api/ingest/status/<path:filename>', methods=['GET'])
def get_file_status(filename):
    """Returns status for a specific file."""
    logger.info(f"🔍 Fetching status for: {filename}")
    status_file = STATUS_DIR / f"{filename}.status.json"
    if not status_file.exists():
        logger.warning(f"⚠️ Status file not found for {filename}")
        abort(404, description="Status for file not found")
        
    try:
        with open(status_file, 'r') as f:
            data = json.load(f)
            enriched = _with_live_fields(data)
            logger.info(f"✅ Returning status for {filename}: {data.get('status')}")
            return jsonify(enriched)
    except Exception as e:
        logger.error(f"❌ Error reading status for {filename}: {e}")
        abort(500, description="Error reading status file")

@app.route('/api/ingest/cancel/<path:filename>', methods=['POST'])
def cancel_ingest(filename):
    """Signals cancellation for a specific file."""
    logger.info(f"🛑 Received cancellation request for: {filename}")
    status_file = STATUS_DIR / f"{filename}.status.json"
    cancel_file = STATUS_DIR / f"{filename}.cancel"
    
    # Create a sentinel file for the watcher instance
    try:
        cancel_file.touch()
        logger.info(f"✅ Created cancel sentinel: {cancel_file.name}")
        
        # Try to update status file, but don't crash if it's currently locked/being written
        if status_file.exists():
            import time
            for i in range(3): # Simple retry logic for race conditions
                try:
                    with open(status_file, 'r+') as f:
                        data = json.load(f)
                        
                        # Prevent race condition: don't mark as cancelling if already finished
                        current_status = data.get("status")
                        if current_status in ("ingested", "failed", "orphaned"):
                            logger.info(f"⏩ Job {filename} is already {current_status}. Skipping status update to 'cancelling'.")
                            break

                        data["status"] = "cancelling"
                        data["updated_at"] = datetime.now().isoformat()
                        if "history" not in data: data["history"] = []
                        data["history"].append({
                            "timestamp": datetime.now().isoformat(),
                            "message": "Abbruch angefordert durch Benutzer."
                        })
                        f.seek(0)
                        json.dump(data, f, indent=2)
                        f.truncate()
                        logger.info(f"📝 Updated status to 'cancelling' for {filename}")
                        break
                except json.JSONDecodeError:
                    logger.warning(f"⚠️ Status file {filename} is busy or malformed, retrying...")
                    time.sleep(0.5)
                except Exception as ex:
                    logger.error(f"⚠️ Non-fatal error updating status file for {filename}: {ex}")
                    break
        
        return jsonify({"status": "cancelling_signaled", "filename": filename})
    except Exception as e:
        logger.error(f"❌ Error signaling cancellation for {filename}: {e}", exc_info=True)
        abort(500, description=str(e))

if __name__ == '__main__':
    port = int(os.environ.get("PORT", 8010))
    logger.info(f"🚀 Ingest Status API starting on port {port}")
    logger.info(f"📂 Status directory: {STATUS_DIR}")
    app.run(host='0.0.0.0', port=port)
