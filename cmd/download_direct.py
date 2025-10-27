#!/usr/bin/env python3
"""
Ultra-simple downloader - NO API calls, NO pre-checks.
Direct download with real-time progress using wget.
"""

import sys
import os
import subprocess
from pathlib import Path


def main():
    if len(sys.argv) < 3:
        print("Usage: python3 download_direct.py <repo_id> <filename> [output_dir]")
        print("\nExample:")
        print("  python3 download_direct.py \\")
        print("    TheBloke/Mistral-7B-Instruct-v0.1-GGUF \\")
        print("    mistral-7b-instruct-v0.1.Q4_K_M.gguf")
        sys.exit(1)
    
    repo_id = sys.argv[1]
    filename = sys.argv[2]
    output_dir = sys.argv[3] if len(sys.argv) > 3 else os.path.expanduser("~/fluxibri_models")
    
    output_path = Path(output_dir)
    output_path.mkdir(parents=True, exist_ok=True)
    
    # Build URL directly
    url = f"https://huggingface.co/{repo_id}/resolve/main/{filename}"
    
    print("\n" + "="*100)
    print("🤗 DIRECT DOWNLOADER (Using wget)")
    print("="*100)
    print(f"Repository: {repo_id}")
    print(f"File:       {filename}")
    print(f"URL:        {url}")
    print(f"Output:     {output_dir}")
    print("="*100 + "\n")
    
    local_file = output_path / filename
    
    # Use wget for robust download with progress
    # --continue = auto-resume
    # --show-progress = nice progress bar
    # -L = follow redirects
    # --tries=5 = retry on transient failures
    # --timeout=120 = long timeout for large files
    cmd = [
        "wget",
        "--continue",
        "--show-progress",
        "--no-verbose",
        "-L",  # Follow redirects
        "--tries=5",
        "--timeout=120",
        f"--output-document={local_file}",
        url,
    ]
    
    print("📥 Starting download...\n")
    
    try:
        result = subprocess.run(cmd, check=False)
        
        if result.returncode == 0:
            size = local_file.stat().st_size
            print(f"\n✅ Download Complete!")
            print(f"   File: {filename}")
            print(f"   Size: {size / (1024**3):.2f} GB")
            print(f"   Path: {local_file}")
            print("="*100 + "\n")
            return 0
        elif result.returncode == 8:
            print("\n⚠️  Server error - may be temporary, run again to retry")
            return 1
        elif result.returncode == 1:
            print("\n⚠️  Generic error - check network connection")
            return 1
        else:
            print(f"\n❌ wget error code: {result.returncode}")
            return 1
            
    except KeyboardInterrupt:
        size = local_file.stat().st_size if local_file.exists() else 0
        print(f"\n\n⏸️  Download paused at {size / (1024**2):.1f} MB")
        print(f"   Run again to resume!")
        return 1
    except FileNotFoundError:
        print("❌ wget not found - install with: apt-get install wget")
        return 1
    except Exception as e:
        print(f"❌ Error: {e}")
        return 1


if __name__ == "__main__":
    sys.exit(main())
