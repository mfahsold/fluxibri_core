#!/usr/bin/env python3
"""
Simple, direct model downloader using huggingface_hub
No timeouts, no connectivity tests - just download!
"""

import sys
import os
from pathlib import Path

def main():
    """Download model with minimal overhead"""
    
    if len(sys.argv) < 3:
        print("Usage: python3 simple_download.py <repo_id> <filename> [output_dir]")
        print("\nExample:")
        print("  python3 simple_download.py \\")
        print("    HuggingFaceTB/SmolLM2-360M-Instruct-GGUF \\")
        print("    SmolLM2-360M-Instruct-Q4_K_M.gguf")
        sys.exit(1)
    
    repo_id = sys.argv[1]
    filename = sys.argv[2]
    output_dir = sys.argv[3] if len(sys.argv) > 3 else "~/fluxibri_models"
    
    output_dir = os.path.expanduser(output_dir)
    Path(output_dir).mkdir(parents=True, exist_ok=True)
    
    print("\n" + "="*80)
    print("🤗 SIMPLE MODEL DOWNLOADER")
    print("="*80)
    print(f"Repository: {repo_id}")
    print(f"File:       {filename}")
    print(f"Output:     {output_dir}")
    print("="*80 + "\n")
    
    try:
        from huggingface_hub import hf_hub_download
    except ImportError:
        print("❌ huggingface-hub not installed")
        print("   pip install huggingface-hub")
        return 1
    
    try:
        print("⏳ Starting download (may take several minutes)...\n")
        
        # This will show progress directly from huggingface_hub
        model_path = hf_hub_download(
            repo_id=repo_id,
            filename=filename,
            local_dir=output_dir,
            resume_download=True,
            force_download=False,
        )
        
        print("\n✅ Download Complete!")
        print(f"   File: {os.path.basename(model_path)}")
        print(f"   Size: {os.path.getsize(model_path) / (1024**2):.1f} MB")
        print(f"   Path: {model_path}")
        print("="*80 + "\n")
        
        return 0
        
    except KeyboardInterrupt:
        print("\n\n⏸️  Download paused")
        print("   Run again to resume from where it stopped!")
        return 1
    except Exception as e:
        print(f"\n❌ Error: {e}")
        return 1

if __name__ == "__main__":
    sys.exit(main())
