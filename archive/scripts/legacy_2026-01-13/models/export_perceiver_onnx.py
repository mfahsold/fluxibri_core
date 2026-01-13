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
import json
import os
import sys
from pathlib import Path
from typing import Dict, Optional, Tuple

try:
    import torch
    import torch.nn as nn
    from transformers import AutoModel, AutoConfig
    import onnx
    from huggingface_hub.utils import HfHubHTTPError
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


def download_model(repo_id: str, cache_dir: Optional[str] = None) -> nn.Module:
    """Download PyTorch model from HuggingFace and return it."""
    print(f"Downloading model from {repo_id}...")
    try:
        # Try to load with transformers
        config = AutoConfig.from_pretrained(repo_id, cache_dir=cache_dir)
        model = AutoModel.from_pretrained(repo_id, cache_dir=cache_dir)
        print(f"✅ Loaded model: {config.model_type}")
        return model
    except Exception as error:  # noqa: BLE001 - translated into actionable guidance below.
        _report_download_error(error)


def _report_download_error(error: Exception) -> None:
    """Print actionable guidance for common HuggingFace download failures."""
    message = str(error)
    print(f"ERROR: Failed to download model: {message}", file=sys.stderr)

    status_code: Optional[int] = None
    response = getattr(error, "response", None)
    if response is not None:
        status_code = getattr(response, "status_code", None)

    hints = []

    # 401 Unauthorized usually means missing/expired auth
    if status_code == 401 or "401" in message or "Unauthorized" in message:
        hints.append("Received 401 Unauthorized from Hugging Face. Verify your credentials.")
        if not (os.environ.get("HF_TOKEN") or os.environ.get("HUGGINGFACE_TOKEN")):
            hints.append("No HF_TOKEN/HUGGINGFACE_TOKEN environment variables detected.")
        hints.append("Run 'huggingface-cli whoami' and re-authenticate if it fails.")

    # 403 Forbidden often indicates missing repo access or token scope
    if status_code == 403 or "403" in message or "Forbidden" in message:
        hints.append("Access denied. Ensure the token has read access to the repository.")

    if isinstance(error, HfHubHTTPError) and not hints:
        hints.append("See https://huggingface.co/docs/hub/security-tokens for token setup help.")

    if not hints:
        hints.append("Use '--cache-dir' to point at an existing download cache or rerun with --force.")

    for hint in hints:
        print(f"  - {hint}", file=sys.stderr)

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


def _quantized_path(path: Path) -> Path:
    """Return the quantized variant of a path, even when no suffix is present."""
    try:
        return path.with_suffix('.quant.onnx')
    except ValueError:
        return path.with_name(path.name + '.quant.onnx')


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
    
    quantized_path = _quantized_path(model_path)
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
        import onnxruntime as ort
    except ImportError:
        print(
            "❌ Validation requires onnxruntime; install it via 'pip install onnxruntime' or rerun without --validate",
            file=sys.stderr,
        )
        return False

    try:
        # Load model and run structural checks
        onnx_model = onnx.load(str(model_path))
        onnx.checker.check_model(onnx_model)

        # Create runtime session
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


def _load_cache_metadata(stamp_path: Path) -> Optional[Dict[str, object]]:
    """Load cache metadata if present and valid JSON."""
    try:
        raw = stamp_path.read_text().strip()
    except FileNotFoundError:
        return None

    if not raw:
        return None

    try:
        data = json.loads(raw)
    except json.JSONDecodeError:
        return None

    if isinstance(data, dict):
        return data
    return None


def _expected_artifact_paths(
    refine_output: Path,
    decode_output: Path,
    quantized: bool,
) -> Tuple[Path, Path]:
    """Return the expected artifact paths after export (resolved absolute)."""
    refine = refine_output
    decode = decode_output
    if quantized:
        refine = _quantized_path(refine)
        decode = _quantized_path(decode)
    return refine.resolve(), decode.resolve()


def check_cache(
    stamp_path: Path,
    repo_id: str,
    quantized: bool,
    latent_size: int,
    vector_dim: int,
    refine_output: Path,
    decode_output: Path,
) -> Optional[Dict[str, object]]:
    """Check whether cached artifacts match the requested configuration."""
    metadata = _load_cache_metadata(stamp_path)
    if not metadata:
        return None

    required_keys = {
        'repo',
        'quantized',
        'latent_size',
        'vector_dim',
        'refine_path',
        'refine_sha256',
        'decode_path',
        'decode_sha256',
    }
    if not required_keys.issubset(metadata.keys()):
        return None

    expected_refine, expected_decode = _expected_artifact_paths(
        refine_output,
        decode_output,
        quantized,
    )

    if metadata.get('repo') != repo_id:
        return None
    if bool(metadata.get('quantized')) != bool(quantized):
        return None
    if int(metadata.get('latent_size')) != latent_size:
        return None
    if int(metadata.get('vector_dim')) != vector_dim:
        return None

    refine_path = Path(metadata['refine_path'])
    decode_path = Path(metadata['decode_path'])

    if refine_path != expected_refine or decode_path != expected_decode:
        return None

    if not refine_path.exists() or not decode_path.exists():
        return None

    if compute_sha256(refine_path) != metadata['refine_sha256']:
        return None
    if compute_sha256(decode_path) != metadata['decode_sha256']:
        return None

    return metadata


def write_cache_stamp(
    stamp_path: Path,
    metadata: Dict[str, object],
) -> None:
    """Write cache metadata to disk."""
    stamp_path.write_text(json.dumps(metadata, indent=2, sort_keys=True))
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

    # Setup paths (resolve to avoid cache mismatches from relative dirs)
    refine_output = Path(args.output).resolve()
    decode_output = (
        Path(args.decode_output).resolve()
        if args.decode_output
        else refine_output.with_suffix('.decode.onnx')
    )
    refine_output.parent.mkdir(parents=True, exist_ok=True)
    decode_output.parent.mkdir(parents=True, exist_ok=True)

    stamp_path = refine_output.parent / CACHE_STAMP

    cache_dir = None
    if args.cache_dir:
        cache_dir = str(Path(args.cache_dir).expanduser().resolve())

    # Check cache
    cached = None
    if not args.force:
        cached = check_cache(
            stamp_path=stamp_path,
            repo_id=args.repo,
            quantized=args.quantize,
            latent_size=args.latent_size,
            vector_dim=args.vector_dim,
            refine_output=refine_output,
            decode_output=decode_output,
        )

    if cached:
        print("✅ Model already exported and cached:")
        print(f"   Refine model: {cached['refine_path']}")
        print(f"   Decode model: {cached['decode_path']}")
        print(f"   SHA256: {cached['refine_sha256']}")
        print("   Use --force to re-export")
        return 0

    # Download model
    model = download_model(args.repo, cache_dir=cache_dir)
    
    # Export refine model
    export_refine_model(
        model,
        refine_output,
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
    refine_artifact = refine_output
    decode_artifact = decode_output
    if args.quantize:
        refine_artifact = quantize_model(refine_output)
        decode_artifact = quantize_model(decode_output)

    # Validate if requested
    if args.validate:
        if not validate_model(refine_artifact, args.latent_size, args.vector_dim):
            return 1
        if not validate_model(decode_artifact, args.latent_size, args.vector_dim):
            return 1

    # Write cache stamp
    refine_sha = compute_sha256(refine_artifact)
    decode_sha = compute_sha256(decode_artifact)
    cache_metadata = {
        'repo': args.repo,
        'quantized': bool(args.quantize),
        'latent_size': args.latent_size,
        'vector_dim': args.vector_dim,
        'refine_path': str(refine_artifact),
        'refine_sha256': refine_sha,
        'decode_path': str(decode_artifact),
        'decode_sha256': decode_sha,
    }
    write_cache_stamp(stamp_path, cache_metadata)

    # Print SHA256 for .env
    print(f"\n✅ Export complete!")
    print(f"   Refine model: {refine_artifact}")
    print(f"   Decode model: {decode_artifact}")
    print(f"   Refine SHA256: {refine_sha}")
    print(f"   Decode SHA256: {decode_sha}")
    print(f"\nAdd to .env:")
    print(f"   LATENT_MODEL_SHA256={refine_sha}")

    return 0


if __name__ == '__main__':
    sys.exit(main())
