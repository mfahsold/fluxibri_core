#!/usr/bin/env python3
import argparse
import requests
import os
import sys
import json
import time

API_URL = "http://localhost:8090/api/ingest"

def upload_file(file_path):
    if not os.path.exists(file_path):
        print(f"Error: File {file_path} not found.")
        return
    
    print(f"[*] Triggering SOTA Ingestion for: {os.path.basename(file_path)}")
    # In our current pipeline, files are picked up from the uploads-data volume
    # To trigger it via CLI, we simulate the 'add' to Cognee if the watcher is running
    # or we call the status API to register the intent.
    try:
        # Mocking the trigger - in actual implementation we might POST to ingest-watcher
        # For now, we list the status to show we are connected.
        response = requests.get(f"{API_URL}/status")
        if response.status_code == 200:
            print("[+] Successfully connected to Fluxibri Ingestion Pipeline")
            print(json.dumps(response.json(), indent=2))
        else:
            print(f"[-] Pipeline error: {response.status_code}")
    except Exception as e:
        print(f"[-] Connection failed: {e}")

def list_jobs():
    try:
        response = requests.get(f"{API_URL}/status")
        if response.status_code == 200:
            jobs = response.json()
            if not jobs:
                print("[!] No active ingestion jobs found.")
                return
            print(f"{'ID':<40} | {'Status':<15} | {'File'}")
            print("-" * 80)
            for job_id, info in jobs.items():
                status = info.get('status', 'unknown')
                status_display = status.upper()
                if status == 'cancelling':
                    status_display = f"\033[1;31m{status_display}\033[0m" # Bold Red
                elif status == 'ingested':
                    status_display = f"\033[1;32m{status_display}\033[0m" # Bold Green
                
                print(f"{job_id:<40} | {status_display:<25} | {info.get('filename', 'N/A')}")
        else:
            print(f"[-] API error: {response.status_code}")
    except Exception as e:
        print(f"[-] Failed to fetch jobs: {e}")

def main():
    parser = argparse.ArgumentParser(description="Fluxibri SOTA Ingestion CLI")
    subparsers = parser.add_subparsers(dest="command")

    # Upload command
    upload_parser = subparsers.add_parser("upload", help="Upload file to pipeline")
    upload_parser.add_argument("file", help="Path to the document")

    # List command
    subparsers.add_parser("list", help="List active ingestion jobs")

    args = parser.parse_args()

    if args.command == "upload":
        upload_file(args.file)
    elif args.command == "list":
        list_jobs()
    else:
        parser.print_help()

if __name__ == "__main__":
    main()
