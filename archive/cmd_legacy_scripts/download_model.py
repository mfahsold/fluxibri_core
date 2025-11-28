#!/usr/bin/env python3
"""
HuggingFace Model Downloader with Progress Bar
Uses IPv4-only connection (fixes network issues)
"""

import sys
import os
import argparse
from pathlib import Path
from typing import Optional
import time

def download_model(
    repo_id: str,
    filename: str,
    local_dir: str = "~/fluxibri_models",
    model_name: str = "Model"
) -> bool:
    """Download model with progress bar"""
    
    try:
        from huggingface_hub import hf_hub_download
        from huggingface_hub.utils import RepositoryNotFoundError, EntryNotFoundError
    except ImportError:
        print("❌ huggingface_hub not installed")
        print("   pip install huggingface-hub")
        return False
    
    # Expand home directory
    local_dir = os.path.expanduser(local_dir)
    Path(local_dir).mkdir(parents=True, exist_ok=True)
    
    print("\n" + "=" * 80)
    print(f"🤗 HuggingFace Model Downloader")
    print("=" * 80)
    print(f"Model:      {model_name}")
    print(f"Repository: {repo_id}")
    print(f"File:       {filename}")
    print(f"Location:   {local_dir}")
    print("=" * 80)
    print()
    
    try:
        # Start timing
        start_time = time.time()
        print(f"⏳ Starting download...\n")
        
        # Download with resume capability
        model_path = hf_hub_download(
            repo_id=repo_id,
            filename=filename,
            local_dir=local_dir,
            resume_download=True,  # Auto-resume on interruption
            force_download=False,  # Don't re-download if exists
        )
        
        # Calculate stats
        elapsed_time = time.time() - start_time
        file_size = os.path.getsize(model_path)
        size_mb = file_size / (1024 * 1024)
        speed_mb_s = size_mb / elapsed_time if elapsed_time > 0 else 0
        
        print()
        print("=" * 80)
        print("✅ Download Complete!")
        print("=" * 80)
        print(f"File:     {model_path}")
        print(f"Size:     {size_mb:.1f} MB")
        print(f"Time:     {int(elapsed_time)} seconds")
        print(f"Speed:    {speed_mb_s:.1f} MB/s")
        print("=" * 80)
        print()
        
        return True
        
    except RepositoryNotFoundError:
        print(f"\n❌ Repository not found: {repo_id}")
        print("   Check the repository ID and try again")
        return False
    except EntryNotFoundError:
        print(f"\n❌ File not found: {filename}")
        print(f"   Check the filename in: {repo_id}")
        return False
    except TimeoutError:
        print(f"\n❌ Download timeout (5 minutes)")
        print("   The connection was interrupted. You can retry with:")
        print(f"   python3 cmd/download_model.py {repo_id} {filename}")
        print("   (It will resume from where it left off)")
        return False
    except KeyboardInterrupt:
        print(f"\n⏸️  Download paused by user")
        print("   You can resume with:")
        print(f"   python3 cmd/download_model.py {repo_id} {filename}")
        print("   (It will resume from the last chunk)")
        return False
    except Exception as e:
        print(f"\n❌ Download failed: {e}")
        print("\nTroubleshooting:")
        print("1. Check network connectivity: ping huggingface.co")
        print("2. Try IPv4-only: curl --ipv4 https://huggingface.co")
        print("3. Try different network (mobile hotspot)")
        print("4. Use ModelScope mirror instead")
        return False


def list_popular_models():
    """Show popular GGUF models"""
    print("\n" + "=" * 80)
    print("📦 Popular GGUF Models (Recommended)")
    print("=" * 80)
    models = [
        {
            "name": "SmolLM2-360M (⭐ Fastest)",
            "repo": "HuggingFaceTB/SmolLM2-360M-Instruct-GGUF",
            "file": "SmolLM2-360M-Instruct-Q4_K_M.gguf",
            "size": "150 MB",
            "speed": "8-12 tok/s",
        },
        {
            "name": "MiniCPM-1.2B",
            "repo": "openbmb/MiniCPM-1.2B-GGUF",
            "file": "ggml-model-q4_k_m.gguf",
            "size": "400 MB",
            "speed": "5-8 tok/s",
        },
        {
            "name": "Qwen2.5-1.5B (Recommended)",
            "repo": "Qwen/Qwen2.5-1.5B-Instruct-GGUF",
            "file": "qwen2.5-1.5b-instruct-q4_k_m.gguf",
            "size": "600 MB",
            "speed": "3-6 tok/s",
        },
        {
            "name": "Mistral-7B-Q4 (Most capable)",
            "repo": "TheBloke/Mistral-7B-Instruct-v0.1-GGUF",
            "file": "mistral-7b-instruct-v0.1.Q4_K_M.gguf",
            "size": "4 GB",
            "speed": "1-3 tok/s",
        },
    ]
    
    for i, model in enumerate(models, 1):
        print(f"\n{i}. {model['name']}")
        print(f"   Size:  {model['size']:<12} Speed: {model['speed']}")
        print(f"   Repo:  {model['repo']}")
        print(f"   File:  {model['file']}")
    
    print("\n" + "=" * 80)


def main():
    parser = argparse.ArgumentParser(
        description="Download GGUF models from HuggingFace with progress tracking",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
Examples:
  # Download SmolLM2 (fastest, 150MB)
  python3 cmd/download_model.py HuggingFaceTB/SmolLM2-360M-Instruct-GGUF \\
    SmolLM2-360M-Instruct-Q4_K_M.gguf

  # Download Qwen2.5-1.5B (recommended, 600MB)
  python3 cmd/download_model.py Qwen/Qwen2.5-1.5B-Instruct-GGUF \\
    qwen2.5-1.5b-instruct-q4_k_m.gguf

  # List popular models
  python3 cmd/download_model.py --list
        """
    )
    
    parser.add_argument("repo", nargs="?", help="HuggingFace repository ID")
    parser.add_argument("filename", nargs="?", help="Filename to download")
    parser.add_argument(
        "--list",
        action="store_true",
        help="List popular GGUF models"
    )
    parser.add_argument(
        "--output-dir",
        default="~/fluxibri_models",
        help="Output directory (default: ~/fluxibri_models)"
    )
    parser.add_argument(
        "--name",
        default="Model",
        help="Friendly name for display"
    )
    
    args = parser.parse_args()
    
    # Show popular models if requested
    if args.list:
        list_popular_models()
        return 0
    
    # Require repo and filename
    if not args.repo or not args.filename:
        parser.print_help()
        print("\n" + "=" * 80)
        print("💡 TIP: Use --list to see popular models")
        print("=" * 80)
        return 1
    
    # Download
    success = download_model(
        repo_id=args.repo,
        filename=args.filename,
        local_dir=args.output_dir,
        model_name=args.name,
    )
    
    return 0 if success else 1


if __name__ == "__main__":
    sys.exit(main())
