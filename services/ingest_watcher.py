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
import multiprocessing as mp
from queue import Empty
from pathlib import Path
from datetime import datetime
from pydantic import BaseModel, Field
from typing import Optional

class IngestionTask(BaseModel):
    """
    Represents an ingestion task in the Cognee Knowledge Graph.
    Used for tracking document processing status for the LLM.
    """
    task_id: str = Field(..., description="Unique ID for the ingestion task (usually filename)")
    filename: str = Field(..., description="Original filename")
    status: str = Field(..., description="Current status: PENDING, PARSING, COGNIFYING, COMPLETED, FAILED")
    percentage: float = Field(default=0.0, description="Processing percentage")
    owner: str = Field(default="anonymous", description="User ID who uploaded the file")
    updated_at: str = Field(default_factory=lambda: datetime.now().isoformat())
    error: Optional[str] = None

# Configure multiprocessing to use spawn instead of fork (critical for LanceDB fork-safety)
try:
    mp.set_start_method('spawn', force=True)
except RuntimeError:
    pass

# Configure logging
logging.basicConfig(level=logging.INFO, format='[%(asctime)s] %(levelname)s: %(message)s')
logger = logging.getLogger("ingest_watcher")

# Configuration
UPLOAD_DIR = Path(os.environ.get("UPLOAD_DIR", "/app/uploads"))
STATUS_DIR = UPLOAD_DIR / ".status"
DOCLING_URL = os.environ.get("DOCLING_URL", "http://docling:5001")
POLL_INTERVAL = int(os.environ.get("POLL_INTERVAL", 30))
DOCLING_HEARTBEAT_INTERVAL = int(os.environ.get("DOCLING_HEARTBEAT_INTERVAL", 15))
DEFAULT_USER_ID = os.environ.get("DEFAULT_INGEST_USER", "anonymous")
ORG_DATASET = os.environ.get("ORG_DATASET_NAME", "org_shared")
OPENWEBUI_OWNER_LOOKUP_URL = os.environ.get(
    "OPENWEBUI_OWNER_LOOKUP_URL",
    "http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/owner",
).strip()

canonical_llm_base = os.environ.get("OPENAI_BASE_URL") or os.environ.get("LLM_BASE_URL")
if canonical_llm_base:
    if not os.environ.get("OPENAI_API_BASE"):
        os.environ["OPENAI_API_BASE"] = canonical_llm_base
    if not os.environ.get("LLM_API_BASE"):
        os.environ["LLM_API_BASE"] = canonical_llm_base

if os.environ.get("OPENAI_API_KEY") and not os.environ.get("LLM_API_KEY"):
    os.environ["LLM_API_KEY"] = os.environ["OPENAI_API_KEY"]
if os.environ.get("LLM_API_KEY") and not os.environ.get("OPENAI_API_KEY"):
    os.environ["OPENAI_API_KEY"] = os.environ["LLM_API_KEY"]

if not os.environ.get("STRUCTURED_OUTPUT_FRAMEWORK"):
    os.environ["STRUCTURED_OUTPUT_FRAMEWORK"] = "instructor"

model_name = os.environ.get("LLM_MODEL")
provider_name = (os.environ.get("LLM_PROVIDER") or "").strip().lower()
if model_name and "/" not in model_name and provider_name == "openai":
    os.environ["LLM_MODEL"] = f"openai/{model_name}"
    logger.info("🔧 Normalized LLM_MODEL to %s for LiteLLM provider resolution", os.environ["LLM_MODEL"])

# Supported formats
SUPPORTED_FORMATS = {'.pdf', '.docx', '.txt', '.md', '.csv'}


def resolve_owner(filename: str) -> str:
    """Resolve the uploading user from a .owner sidecar file or filename pattern.

    Lookup order:
    1. .status/{filename}.owner  (written by upload API with user context)
    2. OpenWebUI file lookup API  (maps file UUID prefix -> actual user UUID)
    3. UUID prefix in filename    (fallback for manual UUID-prefixed uploads)
    4. DEFAULT_USER_ID fallback
    """
    owner_file = STATUS_DIR / f"{filename}.owner"
    if owner_file.exists():
        uid = owner_file.read_text().strip()
        if uid:
            return uid

    if OPENWEBUI_OWNER_LOOKUP_URL:
        try:
            response = requests.get(
                OPENWEBUI_OWNER_LOOKUP_URL,
                params={"filename": filename},
                timeout=5,
            )
            if response.status_code == 200:
                payload = response.json() if response.content else {}
                uid = str(payload.get("user_id") or "").strip()
                if uid:
                    logger.info("Resolved ingest owner via status-api: %s -> %s", filename, uid)
                    return uid
            elif response.status_code != 404:
                logger.warning(
                    "Owner lookup API returned %s for %s",
                    response.status_code,
                    filename,
                )
        except Exception as error:
            logger.warning("Owner lookup API failed for %s: %s", filename, error)

    # OpenWebUI stores files as {file_uuid}_{original}; retain UUID fallback for manual uploads.
    if "_" in filename:
        prefix = filename.split("_", 1)[0]
        # UUIDs are 36 chars (with dashes) or 32 chars (without)
        if len(prefix) in (32, 36):
            return prefix

    return DEFAULT_USER_ID


def dataset_for_user(user_id: str) -> str:
    """Return the personal dataset name for a user."""
    return f"user_{user_id}"


class CancelledByUserError(Exception):
    """Raised when a user cancellation signal is detected."""


def is_cancelled_sync(filename):
    """Checks if a cancellation request exists for the file."""
    cancel_file = STATUS_DIR / f"{filename}.cancel"
    if cancel_file.exists():
        logger.info(f"🛑 Cancellation signal detected for {filename}")
        return True
    return False


def _read_process_snapshot(pid):
    """Return best-effort telemetry for a running process from /proc."""
    try:
        stat_parts = Path(f"/proc/{pid}/stat").read_text().split()
        clock_ticks = os.sysconf(os.sysconf_names["SC_CLK_TCK"])
        user_ticks = float(stat_parts[13])
        system_ticks = float(stat_parts[14])
        cpu_seconds = round((user_ticks + system_ticks) / clock_ticks, 2)
        process_state = stat_parts[2]
    except Exception:
        cpu_seconds = None
        process_state = None

    rss_mb = None
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmRSS:"):
                parts = line.split()
                if len(parts) >= 2 and parts[1].isdigit():
                    rss_mb = round(int(parts[1]) / 1024.0, 2)
                break
    except Exception:
        rss_mb = None

    return {
        "docling_worker_cpu_s": cpu_seconds,
        "docling_worker_rss_mb": rss_mb,
        "docling_worker_state": process_state,
    }


def _docling_convert_worker(file_path, docling_url, result_queue):
    """Runs Docling conversion in a child process so cancellation can terminate the request wait."""
    started = time.time()
    try:
        with open(file_path, "rb") as source_file:
            response = requests.post(
                f"{docling_url}/v1/convert/file",
                files={"files": source_file},
                timeout=1200,
            )

        duration = time.time() - started
        if response.status_code != 200:
            result_queue.put({
                "ok": False,
                "error": f"Docling failed (HTTP {response.status_code}): {response.text}",
                "duration": duration,
            })
            return

        result_queue.put({
            "ok": True,
            "result": response.json(),
            "duration": duration,
        })
    except Exception as error:
        result_queue.put({
            "ok": False,
            "error": f"Docling request error: {error}",
            "duration": time.time() - started,
        })


def parse_with_docling_interruptible(file_path: Path, filename: str, file_size_bytes=0, heartbeat_callback=None):
    """Parses with Docling but allows immediate cancellation and emits wait heartbeats."""
    result_queue = mp.Queue(maxsize=1)
    process = mp.Process(
        target=_docling_convert_worker,
        args=(str(file_path), DOCLING_URL, result_queue),
        daemon=True,
    )
    process.start()

    wait_started = time.time()
    last_heartbeat = 0.0
    last_log_entry = 0.0

    while True:
        if is_cancelled_sync(filename):
            process.terminate()
            process.join(timeout=2)
            raise CancelledByUserError("Abgebrochen durch Benutzer")

        try:
            payload = result_queue.get(timeout=0.5)
            break
        except Empty:
            if not process.is_alive() and result_queue.empty():
                raise Exception("Docling worker exited unexpectedly without result")

            now = time.time()
            if heartbeat_callback and (now - last_heartbeat) >= DOCLING_HEARTBEAT_INTERVAL:
                elapsed = now - wait_started
                progress = min(35, 10 + int(elapsed / 8))
                heartbeat_details = {
                    "stage": "parsing",
                    "substage": "docling_request_inflight",
                    "parsing_elapsed_s": round(elapsed, 1),
                    "docling_worker_pid": process.pid,
                    "docling_worker_alive": process.is_alive(),
                    "source_file_bytes": file_size_bytes,
                }
                heartbeat_details.update(_read_process_snapshot(process.pid))

                log_entry = None
                if (now - last_log_entry) >= 30:
                    log_entry = f"Docling verarbeitet Datei seit {int(elapsed)}s..."
                    last_log_entry = now

                heartbeat_callback(progress, heartbeat_details, log_entry)
                last_heartbeat = now

    process.join(timeout=2)

    if not payload.get("ok"):
        raise Exception(payload.get("error", "Docling conversion failed"))

    return payload.get("result", {}), payload.get("duration", 0)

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

def remove_cancel_signal(filename):
    """Cleanup the cancel sentinel file."""
    cancel_file = STATUS_DIR / f"{filename}.cancel"
    if cancel_file.exists():
        cancel_file.unlink()


async def update_cognee_task(filename, status, owner, percentage=0.0, error=None):
    """Register ingestion task metadata in the Cognee Knowledge Graph."""
    try:
        import cognee
        task = IngestionTask(
            task_id=filename,
            filename=filename,
            status=status,
            percentage=float(percentage),
            owner=owner,
            updated_at=datetime.now().isoformat(),
            error=error
        )
        # Add the task metadata to the user's dataset
        await cognee.add(task, dataset_name=f"user_{owner}")
        # We don't trigger cognify() here for every status update to save resources,
        # but the final completion will trigger it.
    except Exception as e:
        logger.warning(f"Could not update Cognee task metadata for {filename}: {e}")


async def await_with_status_heartbeat(filename, coro, stage, substage, percentage, heartbeat_label, owner="anonymous"):
    """Await an async stage while emitting periodic status updates for transparency."""
    task = asyncio.create_task(coro)
    started = time.time()
    last_log_entry = 0.0

    while True:
        if is_cancelled_sync(filename):
            task.cancel()
            raise CancelledByUserError("Abgebrochen durch Benutzer")

        try:
            return await asyncio.wait_for(asyncio.shield(task), timeout=DOCLING_HEARTBEAT_INTERVAL)
        except asyncio.TimeoutError:
            now = time.time()
            elapsed = now - started
            log_entry = None
            if (now - last_log_entry) >= 30:
                log_entry = f"{heartbeat_label} läuft seit {int(elapsed)}s..."
                last_log_entry = now

                write_status(
                    filename,
                    "processing",
                    percentage=percentage,
                    details={
                        "stage": stage,
                        "substage": substage,
                        f"{substage}_elapsed_s": round(elapsed, 1),
                    },
                    log_entry=log_entry,
                )
                await update_cognee_task(filename, f"IN_PROGRESS: {stage}", owner, percentage=percentage)
        except asyncio.CancelledError:
            raise CancelledByUserError("Abgebrochen durch Benutzer")


async def process_file(file_path: Path):
    filename = file_path.name
    owner = resolve_owner(filename)
    user_dataset = dataset_for_user(owner)
    start_time = time.time()
    logger.info(f"Starting pipeline for: {filename} (owner={owner}, dataset={user_dataset})")
    write_status(filename, "processing", percentage=5, details={"stage": "init", "owner": owner, "dataset": user_dataset})
    await update_cognee_task(filename, "STARTING", owner, percentage=5.0)

    text_content = ""
    try:
        if is_cancelled_sync(filename):
            raise CancelledByUserError("Abgebrochen durch Benutzer")

        # 1. Parsing Stage
        if file_path.suffix.lower() in {'.pdf', '.docx'}:
            file_size_bytes = file_path.stat().st_size
            write_status(
                filename,
                "processing",
                percentage=10,
                details={
                    "stage": "parsing",
                    "substage": "docling_request_started",
                    "source_file_bytes": file_size_bytes,
                },
                log_entry="Layout-Analyse gestartet (Docling)...",
            )

            def on_docling_heartbeat(progress, details, log_entry=None):
                write_status(filename, "processing", percentage=progress, details=details, log_entry=log_entry)

            result, p_dur = parse_with_docling_interruptible(
                file_path,
                filename,
                file_size_bytes=file_size_bytes,
                heartbeat_callback=on_docling_heartbeat,
            )
            if result:
                pages_raw = result.get("pages")
                page_count = len(pages_raw) if isinstance(pages_raw, list) else result.get("page_count")
                write_status(
                    filename,
                    "processing",
                    percentage=40,
                    details={
                        "stage": "parsing",
                        "substage": "docling_response_received",
                        "parse_duration_s": round(p_dur, 2),
                        "detected_pages": page_count,
                    },
                    log_entry=f"Dokumenten-Struktur erfolgreich extrahiert ({p_dur:.1f}s).",
                )
                text_content = result.get("content") or result.get("text") or ""
                if not text_content and "document" in result:
                    text_content = str(result["document"])
                logger.info(f"✅ Parsed {filename} in {p_dur:.2f}s ({len(text_content)} chars)")

                # Content Peek after parsing
                if text_content:
                    clean_peek = " ".join(text_content[:200].split())
                    snippet = clean_peek[:80] + "..." if len(clean_peek) > 80 else clean_peek
                    write_status(filename, "processing", percentage=45, details={"extracted_chars": len(text_content)}, log_entry="Text analysiert, bereite Vektorisierung vor...", snippet=snippet)
        else:
            logger.info(f"📄 Reading {filename} as plain text...")
            text_content = file_path.read_text(errors='ignore')
            logger.info(f"✅ Read {len(text_content)} chars")
            if text_content:
                clean_peek = " ".join(text_content[:200].split())
                snippet = clean_peek[:80] + "..." if len(clean_peek) > 80 else clean_peek
                write_status(filename, "processing", percentage=45, log_entry="Text geladen.", snippet=snippet)

        if is_cancelled_sync(filename):
            raise CancelledByUserError("Abgebrochen durch Benutzer")

        if not text_content or len(text_content.strip()) < 10:
            raise Exception("No usable text extracted")

        write_status(filename, "processing", percentage=50, details={"stage": "ingesting", "chars": len(text_content)})

        # 2. Ingestion Stage
        logger.info(f"🧠 Ingesting to Cognee...")
        write_status(filename, "processing", percentage=55, details={"stage": "ingesting"}, log_entry="Text-Vektorisierung und semantisches Chunking...")
        i_start = time.time()
        try:
            if is_cancelled_sync(filename):
                raise CancelledByUserError("Abgebrochen durch Benutzer")

            import cognee
            await await_with_status_heartbeat(
                filename,
                cognee.add(text_content, dataset_name=user_dataset),
                stage="ingesting",
                substage="cognee_add_inflight",
                percentage=60,
                heartbeat_label="Vektorisierung",
                owner=owner,
            )

            logger.info(f"🔀 Cognifying dataset {user_dataset} (Graph Building)...")
            write_status(filename, "processing", percentage=75, details={"stage": "cognifying", "substage": "cognify_started"}, log_entry="Knowledge Graph Mapping (Extraktion von Entitäten & Relationen)...")

            if is_cancelled_sync(filename):
                raise CancelledByUserError("Abgebrochen durch Benutzer")

            active_model = os.environ.get("LLM_MODEL") or "openai/heavy"
            allow_secondary = os.environ.get("COGNIFY_ALLOW_SECONDARY", "false").strip().lower() in {"1", "true", "yes", "on"}
            secondary_model = os.environ.get("COGNIFY_MODEL_SECONDARY", "").strip()
            if not secondary_model:
                # Backward compatibility for older env names.
                secondary_model = os.environ.get("COGNIFY_MODEL_FALLBACK", "").strip()

            retry_models = []
            for candidate in [os.environ.get("COGNIFY_MODEL_PRIMARY", "").strip()]:
                if candidate and candidate not in retry_models:
                    retry_models.append(candidate)

            if allow_secondary and secondary_model and secondary_model not in retry_models:
                retry_models.append(secondary_model)

            if active_model and active_model not in retry_models:
                retry_models.append(active_model)

            last_cognify_error = None
            for attempt, retry_model in enumerate(retry_models, start=1):
                os.environ["LLM_MODEL"] = retry_model
                try:
                    if attempt > 1:
                        logger.warning("♻️ Retrying cognify with fallback model %s", retry_model)
                        write_status(
                            filename,
                            "processing",
                            percentage=82,
                            details={"stage": "cognifying", "substage": "cognify_retry"},
                            log_entry=f"Schema-Retry mit Modell {retry_model}...",
                        )

                    await await_with_status_heartbeat(
                        filename,
                        cognee.cognify(datasets=[user_dataset]),
                        stage="cognifying",
                        substage="cognee_cognify_inflight",
                        percentage=85,
                        heartbeat_label="Knowledge-Graph-Mapping",
                        owner=owner,
                    )
                    last_cognify_error = None
                    break
                except Exception as retry_error:
                    last_cognify_error = retry_error
                    logger.warning("⚠️ Cognify attempt %s with model %s failed: %s", attempt, retry_model, retry_error)

            if last_cognify_error is not None:
                raise last_cognify_error

            i_dur = time.time() - i_start
            logger.info(f"✨ Ingested to Cognee in {i_dur:.2f}s")
            # Final peek before completion
            last_peek = " ".join(text_content[-300:].split())
            final_snippet = "..." + last_peek[-120:] if len(last_peek) > 120 else last_peek
            write_status(filename, "processing", percentage=95, log_entry="Gedächtnis-Integration abgeschlossen.", snippet=final_snippet)
            success = True
        except CancelledByUserError:
            raise
        except Exception as e_cog:
            logger.error(f"💥 Cognee SDK Error: {e_cog}")
            success = False
            error_msg = f"Cognee Error: {str(e_cog)}"

        remove_cancel_signal(filename)
    
        if success:
            dur = time.time() - start_time
            logger.info(f"🏁 {filename} processed in {dur:.2f}s.")
            write_status(filename, "ingested", percentage=100, details={"total_duration": dur})
            await update_cognee_task(filename, "COMPLETED", owner, percentage=100.0)
            processed_dir = UPLOAD_DIR / "processed"
            processed_dir.mkdir(exist_ok=True)
            if (processed_dir / filename).exists(): (processed_dir / filename).unlink()
            file_path.rename(processed_dir / filename)
        else:
            raise Exception(error_msg)

    except CancelledByUserError as e:
        remove_cancel_signal(filename)
        dur = time.time() - start_time
        logger.info(f"🛑 Processing cancelled for {filename} after {dur:.2f}s")
        write_status(filename, "failed", error=str(e), details={"total_duration": dur}, log_entry="Vorgang durch Benutzer abgebrochen.")
        await update_cognee_task(filename, "CANCELLED", owner, error=str(e))
        failed_dir = UPLOAD_DIR / "failed"
        failed_dir.mkdir(exist_ok=True)
        if file_path.exists():
            if (failed_dir / filename).exists():
                (failed_dir / filename).unlink()
            file_path.rename(failed_dir / filename)
    except Exception as e:
        remove_cancel_signal(filename)
        dur = time.time() - start_time
        logger.error(f"❌ Error processing {filename} after {dur:.2f}s: {e}")
        write_status(filename, "failed", error=str(e), details={"total_duration": dur})
        await update_cognee_task(filename, "FAILED", owner, error=str(e))
        failed_dir = UPLOAD_DIR / "failed"
        failed_dir.mkdir(exist_ok=True)
        if (failed_dir / filename).exists(): (failed_dir / filename).unlink()
        file_path.rename(failed_dir / filename)


def resume_interrupted_files():
    """Scan for unfinished jobs from previous watcher instance and mark them for reprocessing."""
    if not STATUS_DIR.exists():
        return []

    resumed = []
    for status_file in STATUS_DIR.glob("*.status.json"):
        try:
            with open(status_file, 'r') as f:
                data = json.load(f)

            # Only resume jobs that were interrupted mid-processing
            if data.get("status") in ("processing", "cancelling"):
                filename = data.get("filename")

                # Search for the file in common locations
                file_found = False
                for search_dir in [UPLOAD_DIR, UPLOAD_DIR / "processed", UPLOAD_DIR / "failed"]:
                    file_path = search_dir / filename
                    if file_path.exists():
                        file_found = True
                        # Move file back to /uploads if it was archived
                        if search_dir != UPLOAD_DIR:
                            file_path.rename(UPLOAD_DIR / filename)
                            logger.info(f"🔄 Restored {filename} from {search_dir.name} for reprocessing")

                        # Reset status to pending for reprocessing, but mark as resumed
                        data["status"] = "pending_resume"
                        data["updated_at"] = datetime.now().isoformat()
                        if "history" not in data:
                            data["history"] = []
                        data["history"].append({
                            "timestamp": datetime.now().isoformat(),
                            "message": "Watcher-Neustart erkannt; Verarbeitung wird fortgesetzt.",
                        })
                        with open(status_file, 'w') as f:
                            json.dump(data, f, indent=2)
                        resumed.append(filename)
                        logger.info(f"✅ Resumed job: {filename}")
                        break

                if not file_found:
                    # File disappeared; mark as orphaned
                    data["status"] = "orphaned"
                    data["error"] = "Datei nach Watcher-Neustart nicht gefunden"
                    data["updated_at"] = datetime.now().isoformat()
                    with open(status_file, 'w') as f:
                        json.dump(data, f, indent=2)
                    logger.warning(f"⚠️ Orphaned job (file not found): {filename}")

        except Exception as e:
            logger.error(f"Error scanning resume candidate {status_file}: {e}")

    if resumed:
        logger.info(f"🔄 Resumed {len(resumed)} interrupted job(s): {resumed}")
    return resumed


async def main():
    logger.info("👀 Fluxibri Ingest Watcher started.")
    logger.info(f"📁 Watching: {UPLOAD_DIR}")

    # Ensure directories
    STATUS_DIR.mkdir(parents=True, exist_ok=True)
    (UPLOAD_DIR / "processed").mkdir(exist_ok=True)
    (UPLOAD_DIR / "failed").mkdir(exist_ok=True)

    # Resume any interrupted jobs from previous watcher instance
    logger.info("🔄 Checking for interrupted jobs from previous watcher instance...")
    resumed_files = resume_interrupted_files()

    while True:
        # Look for new files and resume pending jobs
        for item in UPLOAD_DIR.iterdir():
            if item.is_file() and item.suffix.lower() in SUPPORTED_FORMATS:
                status_file = STATUS_DIR / f"{item.name}.status.json"
                # Process if no status file exists, or if it's marked as pending_resume
                should_process = False
                if not status_file.exists():
                    should_process = True
                else:
                    try:
                        with open(status_file, 'r') as f:
                            data = json.load(f)
                            if data.get("status") == "pending_resume":
                                should_process = True
                    except Exception:
                        pass

                if should_process:
                    await process_file(item)
        
        await asyncio.sleep(POLL_INTERVAL)

if __name__ == "__main__":
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        logger.info("Bye!")
