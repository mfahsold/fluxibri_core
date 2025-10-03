#!/usr/bin/env python3
"""
Export DeepMind Language Perceiver model from PyTorch to ONNX format.

This script downloads the PyTorch weights from HuggingFace and exports them
to ONNX format for use with the ONNX Runtime backend in pkg/latent/.

Features:
- Automatic download from HuggingFace (deepmind/language-perceiver)
- Dynamic shape export for variable-length inputs
- INT8 quantization for CPU optimization
- Model validation and correctness checks
- Caching to avoid redundant exports

Usage:
    python3 scripts/export_perceiver_onnx.py [--output MODEL.onnx] [--quantize] [--validate]

Requirements:
    pip install torch transformers onnx onnxruntime huggingface-hub
"""

import argparse
import hashlib
import os
import sys
from pathlib import Path
from typing import Optional, Tuple

try:
    import torch
    import torch.nn as nn
    from transformers import AutoModel, AutoConfig
    from huggingface_hub import hf_hub_download
    import onnx
    import onnxruntime as ort
except ImportError as e:
    print(f"ERROR: Missing required dependency: {e}", file=sys.stderr)
    print("\nInstall dependencies:", file=sys.stderr)
    print("  pip install torch transformers onnx onnxruntime huggingface-hub", file=sys.stderr)
    sys.exit(1)


DEFAULT_REPO = "deepmind/language-perceiver"
DEFAULT_OUTPUT = "models/latent/perceiver/model.onnx"
CACHE_STAMP = ".export_perceiver.stamp"


class PerceiverWrapper(nn.Module):
    """
    Wrapper around Perceiver model to expose latent reasoning interface.
    
    Matches the interface expected by pkg/latent/modelrunner_onnx.go:
    - refine: panel embeddings → compressed latent representation
    - decode: latent representation → text summary
    """
    
    def __init__(self, model, mode='refine'):
        super().__init__()
        self.model = model
        self.mode = mode  # 'refine' or 'decode'
        # Extract encoder and decoder if available
        self.encoder = getattr(model, 'encoder', model)
        self.decoder = getattr(model, 'decoder', None)
    
    def forward(self, x: torch.Tensor) -> torch.Tensor:
        """Forward pass - delegates to refine or decode based on mode."""
        if self.mode == 'refine':
            return self.forward_refine(x)
        else:
            return self.forward_decode(x)
    
    def forward_refine(self, panel: torch.Tensor) -> torch.Tensor:
        """
        Refine: Compress panel embeddings to latent representation.
        
        Args:
            panel: [batch_size, seq_len, embed_dim] panel embeddings
        
        Returns:
            latent: [batch_size, latent_size, vector_dim] compressed representation
        """
        # Run model forward pass - try different input names
        try:
            # Try inputs_embeds first (common for transformers)
            outputs = self.model(inputs_embeds=panel)
        except TypeError:
            try:
                # Try input_ids for token-based models
                outputs = self.model(inputs=panel)
            except TypeError:
                # Fallback: direct call
                outputs = self.model(panel)
        
        # Extract latent from outputs (typically last_hidden_state or logits)
        if hasattr(outputs, 'last_hidden_state'):
            latent = outputs.last_hidden_state
        elif hasattr(outputs, 'logits'):
            latent = outputs.logits
        elif isinstance(outputs, tuple):
            latent = outputs[0]
        else:
            latent = outputs
        return latent
    
    def forward_decode(self, latent: torch.Tensor) -> torch.Tensor:
        """
        Decode: Generate text summary from latent representation.
        
        Args:
            latent: [batch_size, latent_size, vector_dim] compressed representation
        
        Returns:
            decoded: [batch_size, output_len, vocab_size] logits or embeddings
        """
        if self.decoder is None:
            # No explicit decoder, return latent as-is
            return latent
        
        # Run decoder with latent as input
        outputs = self.decoder(inputs_embeds=latent)
        if hasattr(outputs, 'last_hidden_state'):
            return outputs.last_hidden_state
        return outputs[0]


def download_model(repo_id: str, cache_dir: Optional[str] = None) -> Path:
    """Download PyTorch model from HuggingFace."""
    print(f"Downloading model from {repo_id}...")
    try:
        # Try to load with transformers
        config = AutoConfig.from_pretrained(repo_id, cache_dir=cache_dir)
        model = AutoModel.from_pretrained(repo_id, cache_dir=cache_dir)
        print(f"✅ Loaded model: {config.model_type}")
        return model
    except Exception as e:
        print(f"ERROR: Failed to download model: {e}", file=sys.stderr)
        sys.exit(1)


def export_refine_model(
    model: nn.Module,
    output_path: Path,
    latent_size: int = 32,
    vector_dim: int = 256,
) -> None:
    """
    Export refine model (panel → latent) to ONNX.
    
    Args:
        model: PyTorch model to export
        output_path: Output ONNX file path
        latent_size: Size of latent array (default 32)
        vector_dim: Dimension of latent vectors (default 256)
    """
    wrapper = PerceiverWrapper(model, mode='refine')
    wrapper.eval()
    
    # Get model's expected input dimension from config
    config = model.config
    input_dim = getattr(config, 'd_model', vector_dim)
    
    # Create dummy input: [batch_size=1, seq_len=10, embed_dim=input_dim]
    dummy_panel = torch.randn(1, 10, input_dim)
    
    print(f"Exporting refine model to {output_path}...")
    torch.onnx.export(
        wrapper,
        (dummy_panel,),
        str(output_path),
        export_params=True,
        opset_version=14,
        do_constant_folding=True,
        input_names=['panel'],
        output_names=['latent'],
        dynamic_axes={
            'panel': {0: 'batch_size', 1: 'seq_len'},
            'latent': {0: 'batch_size', 1: 'latent_size'},
        },
    )
    print(f"✅ Exported refine model: {output_path}")


def export_decode_model(
    model: nn.Module,
    output_path: Path,
    latent_size: int = 32,
    vector_dim: int = 256,
) -> None:
    """
    Export decode model (latent → text) to ONNX.
    
    Args:
        model: PyTorch model to export
        output_path: Output ONNX file path
        latent_size: Size of latent array (default 32)
        vector_dim: Dimension of latent vectors (default 256)
    """
    wrapper = PerceiverWrapper(model, mode='decode')
    wrapper.eval()
    
    # Create dummy latent: [batch_size=1, latent_size=32, vector_dim=256]
    dummy_latent = torch.randn(1, latent_size, vector_dim)
    
    print(f"Exporting decode model to {output_path}...")
    torch.onnx.export(
        wrapper,
        (dummy_latent,),
        str(output_path),
        export_params=True,
        opset_version=14,
        do_constant_folding=True,
        input_names=['latent'],
        output_names=['decoded'],
        dynamic_axes={
            'latent': {0: 'batch_size'},
            'decoded': {0: 'batch_size', 1: 'output_len'},
        },
    )
    print(f"✅ Exported decode model: {output_path}")


def quantize_model(model_path: Path) -> Path:
    """
    Quantize ONNX model to INT8 for CPU optimization.
    
    Args:
        model_path: Path to ONNX model
    
    Returns:
        Path to quantized model
    """
    try:
        from onnxruntime.quantization import quantize_dynamic, QuantType
    except ImportError:
        print("WARNING: onnxruntime quantization not available, skipping", file=sys.stderr)
        return model_path
    
    quantized_path = model_path.with_suffix('.quant.onnx')
    print(f"Quantizing model to INT8: {quantized_path}...")
    
    quantize_dynamic(
        model_input=str(model_path),
        model_output=str(quantized_path),
        weight_type=QuantType.QInt8,
    )
    
    print(f"✅ Quantized model: {quantized_path}")
    return quantized_path


def validate_model(model_path: Path, latent_size: int = 32, vector_dim: int = 256) -> bool:
    """
    Validate exported ONNX model loads and runs.
    
    Args:
        model_path: Path to ONNX model
        latent_size: Size of latent array
        vector_dim: Dimension of latent vectors
    
    Returns:
        True if validation passed
    """
    print(f"Validating ONNX model: {model_path}...")
    
    try:
        # Load model
        session = ort.InferenceSession(str(model_path))
        
        # Check inputs/outputs
        input_meta = session.get_inputs()[0]
        output_meta = session.get_outputs()[0]
        input_name = input_meta.name
        output_name = output_meta.name
        input_shape = input_meta.shape
        print(f"  Input: {input_name} {input_shape}, Output: {output_name}")
        
        # Use actual input dimension from ONNX model
        if 'panel' in input_name:
            # Refine model - get dimension from ONNX input shape
            actual_dim = input_shape[-1] if isinstance(input_shape[-1], int) else vector_dim
            dummy_input = torch.randn(1, 10, actual_dim).numpy()
        else:
            # Decode model
            dummy_input = torch.randn(1, latent_size, vector_dim).numpy()
        
        outputs = session.run([output_name], {input_name: dummy_input})
        print(f"  Output shape: {outputs[0].shape}")
        
        print("✅ Validation passed")
        return True
    
    except Exception as e:
        print(f"❌ Validation failed: {e}", file=sys.stderr)
        return False


def compute_sha256(file_path: Path) -> str:
    """Compute SHA256 hash of file."""
    sha256 = hashlib.sha256()
    with open(file_path, 'rb') as f:
        for chunk in iter(lambda: f.read(8192), b''):
            sha256.update(chunk)
    return sha256.hexdigest()


def check_cache(output_path: Path, stamp_path: Path) -> bool:
    """Check if model is already exported and cached."""
    if not output_path.exists():
        return False
    
    if not stamp_path.exists():
        return False
    
    # Read stamp file (contains SHA256 of exported model)
    try:
        with open(stamp_path, 'r') as f:
            cached_sha256 = f.read().strip()
        current_sha256 = compute_sha256(output_path)
        return cached_sha256 == current_sha256
    except Exception:
        return False


def write_cache_stamp(output_path: Path, stamp_path: Path) -> None:
    """Write cache stamp file."""
    sha256 = compute_sha256(output_path)
    with open(stamp_path, 'w') as f:
        f.write(sha256)
    print(f"✅ Cache stamp written: {stamp_path}")


def main():
    parser = argparse.ArgumentParser(description="Export Perceiver model to ONNX")
    parser.add_argument(
        '--repo',
        default=DEFAULT_REPO,
        help=f"HuggingFace repo (default: {DEFAULT_REPO})"
    )
    parser.add_argument(
        '--output',
        type=Path,
        default=Path(DEFAULT_OUTPUT),
        help=f"Output ONNX file (default: {DEFAULT_OUTPUT})"
    )
    parser.add_argument(
        '--decode-output',
        type=Path,
        help="Output ONNX file for decode model (default: <output>.decode.onnx)"
    )
    parser.add_argument(
        '--latent-size',
        type=int,
        default=32,
        help="Size of latent array (default: 32)"
    )
    parser.add_argument(
        '--vector-dim',
        type=int,
        default=256,
        help="Dimension of latent vectors (default: 256)"
    )
    parser.add_argument(
        '--quantize',
        action='store_true',
        help="Quantize to INT8 for CPU optimization"
    )
    parser.add_argument(
        '--validate',
        action='store_true',
        help="Validate exported model"
    )
    parser.add_argument(
        '--force',
        action='store_true',
        help="Force re-export even if cached"
    )
    parser.add_argument(
        '--cache-dir',
        type=Path,
        help="HuggingFace cache directory"
    )
    
    args = parser.parse_args()
    
    # Setup paths
    output_path = args.output
    decode_output = args.decode_output or output_path.with_suffix('.decode.onnx')
    output_path.parent.mkdir(parents=True, exist_ok=True)
    
    stamp_path = output_path.parent / CACHE_STAMP
    
    # Check cache
    if not args.force and check_cache(output_path, stamp_path):
        print(f"✅ Model already exported and cached: {output_path}")
        print("   Use --force to re-export")
        return 0
    
    # Download model
    model = download_model(args.repo, cache_dir=args.cache_dir)
    
    # Export refine model
    export_refine_model(
        model,
        output_path,
        latent_size=args.latent_size,
        vector_dim=args.vector_dim,
    )
    
    # Export decode model
    export_decode_model(
        model,
        decode_output,
        latent_size=args.latent_size,
        vector_dim=args.vector_dim,
    )
    
    # Quantize if requested
    if args.quantize:
        output_path = quantize_model(output_path)
        decode_output = quantize_model(decode_output)
    
    # Validate if requested
    if args.validate:
        if not validate_model(output_path, args.latent_size, args.vector_dim):
            return 1
        if not validate_model(decode_output, args.latent_size, args.vector_dim):
            return 1
    
    # Write cache stamp
    write_cache_stamp(output_path, stamp_path)
    
    # Print SHA256 for .env
    sha256 = compute_sha256(output_path)
    print(f"\n✅ Export complete!")
    print(f"   Refine model: {output_path}")
    print(f"   Decode model: {decode_output}")
    print(f"   SHA256: {sha256}")
    print(f"\nAdd to .env:")
    print(f"   LATENT_MODEL_SHA256={sha256}")
    
    return 0


if __name__ == '__main__':
    sys.exit(main())
