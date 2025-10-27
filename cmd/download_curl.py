#!/usr/bin/env python3
"""
Ultra-robust downloader using curl with extreme patience.
No timeouts, no retries - just wait for it to finish.
"""

import sys
import os
import subprocess
from pathlib import Path
import time


def main():
    if len(sys.argv) < 3:
        print("Usage: python3 download_curl.py <repo_id> <filename> [output_dir]")
        sys.exit(1)
    
    repo_id = sys.argv[1]
    filename = sys.argv[2]
    output_dir = sys.argv[3] if len(sys.argv) > 3 else os.path.expanduser("~/fluxibri_models")
    
    output_path = Path(output_dir)
    output_path.mkdir(parents=True, exist_ok=True)
    local_file = output_path / filename
    
    url = f"https://huggingface.co/{repo_id}/resolve/main/{filename}"
    
    print("\n" + "="*100)
    print("🤗 CURL-BASED DOWNLOADER (Maximum Patience)")
    print("="*100)
    print(f"URL:    {url}")
    print(f"Output: {local_file}")
    print("="*100 + "\n")
    
    # curl with:
    # -L = follow redirects
    # --max-time 0 = NO timeout!
    # --progress-bar = show progress
    # -C - = resume from where it left off
    cmd = [
        "curl",
        "-L",
        "-C", "-",
        "--progress-bar",
        "--output", str(local_file),
        url,
    ]
    
    print("📥 Starting download with NO timeout...\n")
    
    try:
        result = subprocess.run(cmd, check=False)
        
        if result.returncode == 0:
            size = local_file.stat().st_size if local_file.exists() else 0
            print(f"\n✅ Download Complete!")
            print(f"   Size: {size / (1024**3):.2f} GB ({size:,} bytes)")
            print(f"   Path: {local_file}\n")
            return 0
        elif result.returncode == 23 or result.returncode == 26:
            print("\n⚠️ Partial download - file may be corrupted, try again")
            return 1
        else:
            print(f"\n❌ curl error code: {result.returncode}")
            return 1
            
    except KeyboardInterrupt:
        size = local_file.stat().st_size if local_file.exists() else 0
        print(f"\n\n⏸️  Download paused at {size / (1024**2):.1f} MB")
        print(f"   Run again to resume!\n")
        return 1
    except Exception as e:
        print(f"❌ Error: {e}")
        return 1


if __name__ == "__main__":
    sys.exit(main())
