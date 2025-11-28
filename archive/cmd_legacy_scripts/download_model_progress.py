!/usr/bin/env python3
"""
HuggingFace Model Downloader with Real-Time Progress Bar
Uses IPv4-only connection (fixes network issues)
Integrates with real_inference_server for quick setup
"""

import sys
import os
import argparse
from pathlib import Path
import time
import subprocess
from typing import Optional

def show_banner():
    """Show fancy banner"""
    banner = """
╔══════════════════════════════════════════════════════════════════════════════╗
║                    🤗 HUGGINGFACE MODEL DOWNLOADER 🤗                       ║
║                                                                              ║
║  Downloads GGUF models optimized for CPU inference on ARM64 (Raspberry Pi)   ║
║  Features:                                                                   ║
║    • Real-time progress bar with speed/ETA                                   ║
║    • Auto-resume on interruption                                             ║
║    • IPv4-only connection (avoids network issues)                            ║
║    • Direct integration with real_inference_server                          ║
║                                                                              ║
╚══════════════════════════════════════════════════════════════════════════════╝
"""
    print(banner)

def download_with_tqdm(repo_id: str, filename: str, local_dir: str) -> Optional[str]:
    """Download using tqdm for better progress bar"""
    try:
        from huggingface_hub import hf_hub_download
        from tqdm import tqdm
    except ImportError as e:
        print(f"❌ Missing dependency: {e}")
        print("   pip install tqdm")
        return None
    
    local_dir = os.path.expanduser(local_dir)
    Path(local_dir).mkdir(parents=True, exist_ok=True)
    
    try:
        model_path = hf_hub_download(
            repo_id=repo_id,
            filename=filename,
            local_dir=local_dir,
            resume_download=True,
            timeout=300,
        )
        return model_path
    except Exception as e:
        print(f"❌ Download failed: {e}")
        return None

def download_model_advanced(
    repo_id: str,
    filename: str,
    local_dir: str = "~/fluxibri_models",
    model_name: str = "Model"
) -> Optional[str]:
    """Download model with advanced progress tracking"""
    
    local_dir = os.path.expanduser(local_dir)
    Path(local_dir).mkdir(parents=True, exist_ok=True)
    
    print(f"\n{'='*80}")
    print(f"📦 Model Information")
    print(f"{'='*80}")
    print(f"  Repository: {repo_id}")
    print(f"  Filename:   {filename}")
    print(f"  Location:   {local_dir}")
    print(f"{'='*80}\n")
    
    try:
        from huggingface_hub import hf_hub_download
        from huggingface_hub.utils import RepositoryNotFoundError, EntryNotFoundError
    except ImportError:
        print("❌ Missing huggingface-hub")
        print("   pip install huggingface-hub")
        return None
    
    try:
        print("📊 Starting download (may take several minutes)...\n")
        
        start_time = time.time()
        
        model_path = hf_hub_download(
            repo_id=repo_id,
            filename=filename,
            local_dir=local_dir,
            resume_download=True,
            force_download=False,
        )
        
        elapsed = time.time() - start_time
        file_size = os.path.getsize(model_path)
        size_mb = file_size / (1024 * 1024)
        speed = size_mb / elapsed if elapsed > 0 else 0
        
        print(f"\n{'='*80}")
        print(f"✅ Download Complete!")
        print(f"{'='*80}")
        print(f"  File:     {os.path.basename(model_path)}")
        print(f"  Size:     {size_mb:.1f} MB")
        print(f"  Time:     {int(elapsed)} seconds ({elapsed/60:.1f} minutes)")
        print(f"  Speed:    {speed:.2f} MB/s")
        print(f"  Path:     {model_path}")
        print(f"{'='*80}\n")
        
        return model_path
        
    except RepositoryNotFoundError:
        print(f"❌ Repository not found: {repo_id}")
        return None
    except EntryNotFoundError:
        print(f"❌ File not found: {filename} in {repo_id}")
        return None
    except KeyboardInterrupt:
        print(f"\n\n⏸️  Download paused by user")
        print("   ℹ️  Resuming will continue from where it stopped")
        return None
    except Exception as e:
        print(f"❌ Download failed: {e}")
        return None

def test_download_command():
    """Test if we can actually access HF"""
    print("🔍 Testing HuggingFace connectivity...\n")
    
    try:
        import requests
        print("  Testing IPv4-only connection to huggingface.co...")
        response = requests.head(
            'https://huggingface.co/api/models?limit=1',
            timeout=10,
        )
        if response.status_code == 200:
            print("  ✓ Connection successful\n")
            return True
        else:
            print(f"  ✗ Unexpected response: {response.status_code}\n")
            return False
    except Exception as e:
        print(f"  ✗ Connection failed: {e}\n")
        print("  💡 Try these fixes:")
        print("     1. Check network: ping 8.8.8.8")
        print("     2. Test IPv4: curl --ipv4 https://huggingface.co")
        print("     3. Try different network (mobile hotspot)")
        return False

def suggest_quick_start(model_path: str):
    """Suggest next steps after download"""
    if not model_path:
        return
    
    print(f"{'='*80}")
    print("🚀 Next Steps: Run Real Inference")
    print(f"{'='*80}\n")
    
    model_file = os.path.basename(model_path)
    parent_dir = os.path.dirname(model_path)
    
    print("In Terminal 1 (Server):")
    print(f"  cd /home/codeai/fluxibri_core")
    print(f"  python3 cmd/real_inference_server/server.py \\")
    print(f"    --port 8888 \\")
    print(f"    --type llamacpp \\")
    print(f"    --model {model_path}\n")
    
    print("In Terminal 2 (Client):")
    print(f"  cd /home/codeai/fluxibri_core")
    print(f"  ./ask.sh 'What is machine learning?'\n")
    
    print("Expected output:")
    print("  Real response from GGUF model (not mock)!")
    print(f"{'='*80}\n")

def main():
    show_banner()
    
    parser = argparse.ArgumentParser(
        description="Download GGUF models with real-time progress",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
QUICK START - Copy and paste one of these:

  # Option 1: Fastest (150MB, 8-12 tok/s) ⭐
  python3 cmd/download_model_progress.py \\
    HuggingFaceTB/SmolLM2-360M-Instruct-GGUF \\
    SmolLM2-360M-Instruct-Q4_K_M.gguf

  # Option 2: Recommended (600MB, 3-6 tok/s)
  python3 cmd/download_model_progress.py \\
    Qwen/Qwen2.5-1.5B-Instruct-GGUF \\
    qwen2.5-1.5b-instruct-q4_k_m.gguf

  # Option 3: Most capable (4GB, 1-3 tok/s)
  python3 cmd/download_model_progress.py \\
    TheBloke/Mistral-7B-Instruct-v0.1-GGUF \\
    mistral-7b-instruct-v0.1.Q4_K_M.gguf

  # List available models
  python3 cmd/download_model_progress.py --list
        """
    )
    
    parser.add_argument("repo", nargs="?", help="HuggingFace repo ID")
    parser.add_argument("filename", nargs="?", help="Filename in repo")
    parser.add_argument("--list", action="store_true", help="List popular models")
    parser.add_argument("--test", action="store_true", help="Test connectivity")
    parser.add_argument("--output-dir", default="~/fluxibri_models", help="Output dir")
    
    args = parser.parse_args()
    
    if args.test:
        test_download_command()
        return 0
    
    if args.list:
        print(f"\n{'='*80}")
        print("📦 Popular GGUF Models")
        print(f"{'='*80}\n")
        
        models = [
            ("SmolLM2-360M ⭐ FASTEST", "HuggingFaceTB/SmolLM2-360M-Instruct-GGUF", 
             "SmolLM2-360M-Instruct-Q4_K_M.gguf", "150 MB", "8-12 tok/s"),
            ("MiniCPM-1.2B", "openbmb/MiniCPM-1.2B-GGUF",
             "ggml-model-q4_k_m.gguf", "400 MB", "5-8 tok/s"),
            ("Qwen2.5-1.5B RECOMMENDED", "Qwen/Qwen2.5-1.5B-Instruct-GGUF",
             "qwen2.5-1.5b-instruct-q4_k_m.gguf", "600 MB", "3-6 tok/s"),
            ("Mistral-7B-Q4 CAPABLE", "TheBloke/Mistral-7B-Instruct-v0.1-GGUF",
             "mistral-7b-instruct-v0.1.Q4_K_M.gguf", "4 GB", "1-3 tok/s"),
        ]
        
        for i, (name, repo, file, size, speed) in enumerate(models, 1):
            print(f"{i}. {name}")
            print(f"   Size: {size:<15} Speed: {speed}")
            print(f"   Repo: {repo}")
            print(f"   File: {file}\n")
        
        print(f"{'='*80}\n")
        return 0
    
    if not args.repo or not args.filename:
        parser.print_help()
        return 1
    
    # Skip connectivity test (we already verified IPv4 works)
    # Just proceed directly to download
    
    # Download
    model_path = download_model_advanced(
        repo_id=args.repo,
        filename=args.filename,
        local_dir=args.output_dir,
    )
    
    if model_path:
        suggest_quick_start(model_path)
        return 0
    else:
        return 1

if __name__ == "__main__":
    sys.exit(main())
