#!/usr/bin/env python3
import os
import json
import logging
from pathlib import Path
from flask import Flask, jsonify, abort
from flask_cors import CORS
from datetime import datetime

# Configure logging
logging.basicConfig(level=logging.INFO, format='[%(asctime)s] %(levelname)s: %(message)s')
logger = logging.getLogger("ingest_status_api")

app = Flask(__name__)
CORS(app)  # Enable CORS for OpenWebUI access

# Configuration
UPLOAD_DIR = Path(os.environ.get("UPLOAD_DIR", "/app/uploads"))
STATUS_DIR = UPLOAD_DIR / ".status"

@app.route('/health', methods=['GET'])
def health():
    return jsonify({"status": "healthy", "status_dir": str(STATUS_DIR)})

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
                files_status.append(data)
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
            logger.info(f"✅ Returning status for {filename}: {data.get('status')}")
            return jsonify(data)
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
    port = int(os.environ.get("PORT", 8090))
    logger.info(f"🚀 Ingest Status API starting on port {port}")
    logger.info(f"📂 Status directory: {STATUS_DIR}")
    app.run(host='0.0.0.0', port=port)
