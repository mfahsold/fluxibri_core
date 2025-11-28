#!/usr/bin/env python3
"""
High-visibility model downloader with real-time progress bars.
Uses streaming to show exactly what's happening, byte by byte.
"""

import sys
import os
from pathlib import Path
from typing import Optional
import time


def download_with_progress(
    repo_id: str,
    filename: str,
    output_dir: str,
) -> Optional[str]:
    """
    Download model file with real-time progress bar.
    
    Args:
        repo_id: HuggingFace repo ID (e.g., "TheBloke/Mistral-7B-Instruct-v0.1-GGUF")
        filename: File to download (e.g., "mistral-7b-instruct-v0.1.Q4_K_M.gguf")
        output_dir: Where to save the file
    
    Returns:
        Path to downloaded file, or None on error
    """
    
    try:
        from huggingface_hub import HfApi
        import urllib.request
        from tqdm import tqdm
    except ImportError as e:
        print(f"❌ Missing dependency: {e}")
        print("   Install with: pip install huggingface-hub tqdm")
        return None
    
    # Create output directory
    output_path = Path(output_dir)
    output_path.mkdir(parents=True, exist_ok=True)
    
    # Full file path
    local_file = output_path / filename
    
    # Get file size from HuggingFace API
    print("🔍 Checking file size...")
    try:
        api = HfApi()
        info = api.model_info(repo_id=repo_id)
        
        # Find the file in the repo
        file_size = None
        for sibling in info.siblings:
            if sibling.rfilename == filename:
                file_size = sibling.size
                break
        
        if file_size is None:
            print(f"❌ File not found: {filename}")
            print(f"   Repository: {repo_id}")
            return None
        
        print(f"✓ File size: {file_size / (1024**3):.2f} GB")
        
    except Exception as e:
        print(f"⚠️  Could not check file size: {e}")
        file_size = None
    
    # Build download URL
    url = f"https://huggingface.co/{repo_id}/resolve/main/{filename}"
    
    print(f"\n📥 Downloading from HuggingFace CDN...")
    print(f"   URL: {url}\n")
    
    # Resume if file partially exists
    resume_header = {}
    if local_file.exists():
        current_size = local_file.stat().st_size
        if file_size and current_size >= file_size:
            print(f"✓ File already complete! ({current_size / (1024**3):.2f} GB)")
            return str(local_file)
        
        print(f"📝 Resuming from: {current_size / (1024**2):.1f} MB")
        resume_header = {"Range": f"bytes={current_size}-"}
    
    try:
        # Create request with resume support
        req = urllib.request.Request(url, headers=resume_header)
        
        with urllib.request.urlopen(req, timeout=60) as response:
            # Get content length from response
            content_length_str = response.headers.get("Content-Length")
            if content_length_str:
                total_size = int(content_length_str)
            else:
                total_size = file_size or None
            
            # Open mode: append if resuming, write if new
            mode = "ab" if (local_file.exists() and resume_header) else "wb"
            
            with open(local_file, mode) as f:
                # Use tqdm for progress bar
                with tqdm(
                    total=total_size,
                    unit="B",
                    unit_scale=True,
                    unit_divisor=1024,
                    desc=filename,
                    ncols=100,
                    bar_format="{desc}\n{percentage:3.0f}% |{bar}| {n_fmt}/{total_fmt} [{elapsed}<{remaining}]",
                ) as pbar:
                    chunk_size = 1024 * 1024  # 1MB chunks
                    bytes_downloaded = 0
                    
                    while True:
                        chunk = response.read(chunk_size)
                        if not chunk:
                            break
                        
                        f.write(chunk)
                        bytes_downloaded += len(chunk)
                        pbar.update(len(chunk))
        
        # Verify file
        final_size = local_file.stat().st_size
        print(f"\n✅ Download Complete!")
        print(f"   File: {filename}")
        print(f"   Size: {final_size / (1024**3):.2f} GB ({final_size:,} bytes)")
        print(f"   Path: {local_file}")
        
        return str(local_file)
        
    except urllib.error.HTTPError as e:
        print(f"\n❌ HTTP Error {e.code}: {e.reason}")
        if e.code == 404:
            print(f"   File not found in repository")
            print(f"   Repository: {repo_id}")
            print(f"   File: {filename}")
        return None
    
    except KeyboardInterrupt:
        current_size = local_file.stat().st_size if local_file.exists() else 0
        print(f"\n\n⏸️  Download paused at {current_size / (1024**2):.1f} MB")
        print(f"   Run again to resume from where it stopped!")
        return None
    
    except Exception as e:
        print(f"\n❌ Error during download: {e}")
        import traceback
        traceback.print_exc()
        return None


def main():
    if len(sys.argv) < 3:
        print("Usage: python3 download_with_progress.py <repo_id> <filename> [output_dir]")
        print("\nExamples:")
        print("  python3 download_with_progress.py \\")
        print("    TheBloke/Mistral-7B-Instruct-v0.1-GGUF \\")
        print("    mistral-7b-instruct-v0.1.Q4_K_M.gguf")
        print()
        print("  python3 download_with_progress.py \\")
        print("    teknium/OpenHermes-2.5-Mistral-7B-GGUF \\")
        print("    OpenHermes-2.5-Mistral-7B.Q4_K_M.gguf")
        sys.exit(1)
    
    repo_id = sys.argv[1]
    filename = sys.argv[2]
    output_dir = sys.argv[3] if len(sys.argv) > 3 else os.path.expanduser("~/fluxibri_models")
    
    print("\n" + "="*100)
    print("🤗 MODEL DOWNLOADER WITH PROGRESS")
    print("="*100)
    print(f"Repository: {repo_id}")
    print(f"File:       {filename}")
    print(f"Output:     {output_dir}")
    print("="*100 + "\n")
    
    result = download_with_progress(repo_id, filename, output_dir)
    
    if result:
        print("\n" + "="*100)
        print("Ready to use! Next steps:")
        print(f"  1. Install llama-cpp-python: pip install llama-cpp-python")
        print(f"  2. Start inference server:")
        print(f"     python3 cmd/real_inference_server/server.py \\")
        print(f"       --type llamacpp \\")
        print(f"       --model {result}")
        print("="*100 + "\n")
        return 0
    else:
        return 1


if __name__ == "__main__":
    sys.exit(main())
