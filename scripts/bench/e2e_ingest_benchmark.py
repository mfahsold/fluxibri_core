#!/usr/bin/env python3
"""
E2E Ingest Benchmark
====================
Measures end-to-end latency for document ingestion:
1. Upload file to shared PVC (upload directory)
2. Watcher triggers Docling parsing
3. Cognee cognifies and indexes
4. Verify in Open WebUI (optional)

Usage:
    python3 scripts/bench/e2e_ingest_benchmark.py --runs 3 --file /path/to/test.pdf
    python3 scripts/bench/e2e_ingest_benchmark.py --runs 5 --poll-only
"""

import argparse
import csv
import os
import sys
import time
import uuid
import requests
import subprocess
from datetime import datetime
from pathlib import Path
from typing import Optional, List, Dict

INGEST_API_URL = os.environ.get("INGEST_STATUS_API_URL", "http://localhost:18090")
OPEN_WEBUI_URL = os.environ.get("OPEN_WEBUI_URL", "http://localhost:18080")
OPEN_WEBUI_API_KEY = os.environ.get("WEBUI_API_KEY", "")
PVC_UPLOAD_PATH = "/var/lib/k3s/server/manifests/directPV/cognee-data-pvc-uploads"


def get_pvc_mount() -> Path:
    """Find the PVC upload directory on the local node."""
    possible_paths = [
        Path("/var/lib/k3s/server/manifests/directPV/cognee-data-pvc-uploads"),
        Path("/var/lib/k3s/server/manifests/directPV/cognee-data-pvc"),
        Path("/tmp/cognee-uploads"),
    ]
    
    for p in possible_paths:
        if p.exists():
            return p / "uploads"
    
    print("[*] No local PVC found - using kubectl cp mode")
    return Path("/tmp/bench_uploads")


def create_test_pdf(output_path: Path, size_kb: int = 100) -> Path:
    """Create a minimal test PDF file."""
    output_path.parent.mkdir(parents=True, exist_ok=True)
    
    pdf_header = b"""%PDF-1.4
1 0 obj
<< /Type /Catalog /Pages 2 0 R >>
endobj
2 0 obj
<< /Type /Pages /Kids [3 0 R] /Count 1 >>
endobj
3 0 obj
<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << >> >>
endobj
4 0 obj
<< /Length 44 >>
stream
BT /F1 12 Tf 100 700 Td (Fluxibri Benchmark Test Document) Tj ET
endstream
endobj
xref
0 5
0000000000 65535 f 
0000000009 00000 n 
0000000058 00000 n 
0000000115 00000 n 
0000000214 00000 n 
trailer
<< /Size 5 /Root 1 0 R >>
startxref
308
%%EOF
"""
    
    padding = b"X" * (size_kb * 1024 - len(pdf_header))
    full_pdf = pdf_header + padding
    
    with open(output_path, "wb") as f:
        f.write(full_pdf)
    
    return output_path


def get_ingest_pod() -> Optional[str]:
    """Get the running ingest-watcher pod name."""
    try:
        result = subprocess.run(
            ["kubectl", "get", "pods", "-n", "default", "-o", "json"],
            check=True,
            capture_output=True,
            text=True
        )
        import json
        pods = json.loads(result.stdout)
        for pod in pods.get("items", []):
            labels = pod.get("metadata", {}).get("labels", {})
            if labels.get("app") == "ingest-watcher" and pod.get("status", {}).get("phase") == "Running":
                return pod["metadata"]["name"]
    except Exception as e:
        print(f"[!] Error finding pod: {e}")
    return None


def trigger_ingest_via_kubectl(source_file: Path, filename: str) -> bool:
    """Copy file to PVC via kubectl cp."""
    target_pod = get_ingest_pod()
    if not target_pod:
        print("[!] Could not find running ingest-watcher pod")
        return False
    
    target_path = f"/app/uploads/{filename}"
    
    try:
        result = subprocess.run(
            ["kubectl", "cp", str(source_file), f"default/{target_pod}:{target_path}"],
            check=True,
            capture_output=True,
            text=True
        )
        print(f"[*] Uploaded to {target_pod}:{target_path}")
        return True
    except subprocess.CalledProcessError as e:
        print(f"[!] kubectl cp failed: {e.stderr}")
        return False


def trigger_ingest_via_local(source_file: Path, upload_dir: Path) -> bool:
    """Copy file directly to local PVC mount."""
    try:
        import shutil
        target = upload_dir / source_file.name
        shutil.copy2(source_file, target)
        return True
    except Exception as e:
        print(f"[!] Local copy failed: {e}")
        return False


def poll_status(filename: str, timeout: int = 300, poll_interval: int = 5) -> Dict:
    """Poll ingest status API until completion or timeout."""
    start_time = time.time()
    base_name = Path(filename).stem
    
    while time.time() - start_time < timeout:
        try:
            response = requests.get(f"{INGEST_API_URL}/api/ingest/status", timeout=10)
            if response.status_code == 200:
                data = response.json()
                for f in data.get("files", []):
                    if base_name in f.get("filename", ""):
                        status = f.get("status")
                        details = f.get("details", {})
                        elapsed = time.time() - start_time
                        
                        if status == "completed":
                            return {
                                "status": "completed",
                                "elapsed_s": round(elapsed, 2),
                                "stage": details.get("stage"),
                                "success": True
                            }
                        elif status in ("failed", "error"):
                            return {
                                "status": status,
                                "elapsed_s": round(elapsed, 2),
                                "error": details.get("error"),
                                "success": False
                            }
        except requests.RequestException as e:
            print(f"[!] Status poll error: {e}")
        
        time.sleep(poll_interval)
    
    return {
        "status": "timeout",
        "elapsed_s": timeout,
        "success": False
    }


def verify_open_webui(filename: str) -> bool:
    """Verify document is accessible via Open WebUI."""
    if not OPEN_WEBUI_API_KEY:
        print("[*] No WEBUI_API_KEY - skipping Open WebUI verification")
        return False
    
    try:
        headers = {
            "Authorization": f"Bearer {OPEN_WEBUI_API_KEY}",
            "Content-Type": "application/json"
        }
        
        response = requests.get(
            f"{OPEN_WEBUI_URL}/api/v1/knowledge",
            headers=headers,
            verify=False,
            timeout=30
        )
        
        if response.status_code == 200:
            knowledge = response.json()
            for item in knowledge.get("data", []):
                if filename in item.get("name", ""):
                    return True
    except requests.RequestException as e:
        print(f"[!] Open WebUI verification error: {e}")
    
    return False


def run_benchmark(runs: int, test_file: Optional[Path], output_csv: str) -> None:
    """Run the E2E ingest benchmark."""
    results = []
    
    upload_dir = get_pvc_mount()
    use_kubectl = not upload_dir.exists() or os.environ.get("KUBECTL_ACTIVE") == "true"
    
    print(f"[*] Upload directory: {upload_dir}")
    print(f"[*] Using kubectl mode: {use_kubectl}")
    
    test_pdf = test_file
    if not test_pdf or not test_pdf.exists():
        test_pdf = Path(f"/tmp/bench_test_{uuid.uuid4().hex[:8]}.pdf")
        create_test_pdf(test_pdf)
        print(f"[*] Created test PDF: {test_pdf} ({test_pdf.stat().st_size} bytes)")
    
    for run in range(1, runs + 1):
        print(f"\n{'='*50}")
        print(f"RUN {run}/{runs}")
        print(f"{'='*50}")
        
        run_id = uuid.uuid4().hex[:8]
        filename = f"e2e_bench_{run_id}_{run}.pdf"
        
        start_epoch = int(time.time())
        
        print(f"[*] Triggering ingest: {filename}")
        
        if use_kubectl:
            success = trigger_ingest_via_kubectl(test_pdf, filename)
        else:
            success = trigger_ingest_via_local(test_pdf, upload_dir)
        
        if not success:
            print(f"[!] Upload failed for run {run}")
            results.append({
                "run": run,
                "filename": filename,
                "start_epoch": start_epoch,
                "end_epoch": int(time.time()),
                "duration_s": 0,
                "status": "upload_failed",
                "openwebui_status": 0
            })
            continue
        
        print(f"[*] Polling status...")
        result = poll_status(filename)
        
        end_epoch = int(time.time())
        duration = result.get("elapsed_s", 0)
        
        print(f"[*] Status: {result.get('status')} after {duration}s")
        
        openwebui_verified = 0
        if result.get("success"):
            print(f"[*] Verifying in Open WebUI...")
            openwebui_verified = 1 if verify_open_webui(filename) else 0
            print(f"[*] Open WebUI verified: {openwebui_verified}")
        
        results.append({
            "run": run,
            "filename": filename,
            "start_epoch": start_epoch,
            "end_epoch": end_epoch,
            "duration_s": duration,
            "status": result.get("status", "unknown"),
            "openwebui_status": openwebui_verified
        })
        
        time.sleep(2)
    
    print(f"\n{'='*50}")
    print("RESULTS SUMMARY")
    print(f"{'='*50}")
    
    with open(output_csv, "w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=["run", "filename", "start_epoch", "end_epoch", "duration_s", "status", "openwebui_status"])
        writer.writeheader()
        writer.writerows(results)
    
    successful = sum(1 for r in results if r["status"] == "completed")
    avg_duration = sum(r["duration_s"] for r in results) / len(results) if results else 0
    
    print(f"Total runs: {runs}")
    print(f"Successful: {successful}/{runs}")
    print(f"Average duration: {avg_duration:.2f}s")
    print(f"Results saved to: {output_csv}")


def main():
    parser = argparse.ArgumentParser(description="E2E Ingest Benchmark")
    parser.add_argument("--runs", type=int, default=3, help="Number of benchmark runs")
    parser.add_argument("--file", type=Path, help="Path to test PDF file")
    parser.add_argument("--output", default="/tmp/e2e_ingest_benchmark.csv", help="Output CSV file")
    parser.add_argument("--poll-only", action="store_true", help="Only run polling phase")
    
    args = parser.parse_args()
    
    run_benchmark(args.runs, args.file, args.output)


if __name__ == "__main__":
    main()
