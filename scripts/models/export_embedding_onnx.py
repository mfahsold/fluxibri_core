#!/usr/bin/env python3
"""
Export sentence-transformers embedding model to ONNX format.

This script exports a HuggingFace sentence-transformers model to ONNX,
optimized for ARM64 deployment with Qualcomm Snapdragon processors.

Usage:
    python3 scripts/export_embedding_onnx.py \\
        --model sentence-transformers/all-MiniLM-L6-v2 \\
        --output models/embeddings/all-MiniLM-L6-v2.onnx \\
        --opset 14 \\
        --quantize arm64

Requirements:
    pip install transformers optimum[exporters,onnxruntime] onnx onnxruntime
"""

import argparse
import logging
import os
import sys
from pathlib import Path

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
logger = logging.getLogger(__name__)

def check_dependencies():
    """Check if required Python packages are installed."""
    try:
        import transformers
        import optimum
        import onnx
        import onnxruntime
        logger.info("✓ All dependencies installed")
        return True
    except ImportError as e:
        logger.error(f"✗ Missing dependency: {e}")
        logger.error("Install with: pip install transformers optimum[exporters,onnxruntime] onnx onnxruntime")
        return False

def export_to_onnx(model_name, output_path, opset_version=14):
    """
    Export sentence-transformers model to ONNX format.
    
    Args:
        model_name: HuggingFace model identifier
        output_path: Path to save ONNX model
        opset_version: ONNX opset version (14 recommended for ARM64)
    """
    try:
        from transformers import AutoModel, AutoTokenizer
        from optimum.exporters.onnx import main_export
        
        logger.info(f"Loading model: {model_name}")
        output_dir = Path(output_path).parent
        output_dir.mkdir(parents=True, exist_ok=True)
        
        # Export using Optimum
        logger.info(f"Exporting to ONNX (opset={opset_version})...")
        main_export(
            model_name,
            output=str(output_dir),
            task="feature-extraction",
            opset=opset_version,
            device="cpu",
            fp16=False  # ARM64 works better with FP32 → INT8 quantization
        )
        
        # Rename to desired output path
        exported_file = output_dir / "model.onnx"
        if exported_file.exists() and exported_file != Path(output_path):
            exported_file.rename(output_path)
        
        logger.info(f"✓ ONNX export successful: {output_path}")
        logger.info(f"  File size: {Path(output_path).stat().st_size / 1024 / 1024:.2f} MB")
        return True
        
    except Exception as e:
        logger.error(f"✗ ONNX export failed: {e}")
        return False

def quantize_model(onnx_path, output_path, target="arm64"):
    """
    Quantize ONNX model for target architecture.
    
    Args:
        onnx_path: Path to input ONNX model
        output_path: Path to save quantized model
        target: Target architecture (arm64, avx2, avx512, avx512_vnni)
    """
    try:
        from optimum.onnxruntime import ORTQuantizer
        from optimum.onnxruntime.configuration import AutoQuantizationConfig
        
        logger.info(f"Quantizing for {target} architecture...")
        
        # Create quantizer
        quantizer = ORTQuantizer.from_pretrained(Path(onnx_path).parent)
        
        # Configure quantization based on target
        if target == "arm64":
            qconfig = AutoQuantizationConfig.arm64(is_static=False, per_channel=True)
        elif target == "avx512_vnni":
            qconfig = AutoQuantizationConfig.avx512_vnni(is_static=False, per_channel=True)
        elif target == "avx2":
            qconfig = AutoQuantizationConfig.avx2(is_static=False, per_channel=True)
        else:
            logger.warning(f"Unknown target '{target}', using arm64")
            qconfig = AutoQuantizationConfig.arm64(is_static=False, per_channel=True)
        
        # Quantize
        output_dir = Path(output_path).parent
        quantizer.quantize(
            save_dir=str(output_dir),
            quantization_config=qconfig,
        )
        
        # Rename if needed
        quantized_file = output_dir / "model_quantized.onnx"
        if quantized_file.exists() and quantized_file != Path(output_path):
            quantized_file.rename(output_path)
        
        logger.info(f"✓ Quantization successful: {output_path}")
        logger.info(f"  File size: {Path(output_path).stat().st_size / 1024 / 1024:.2f} MB")
        logger.info(f"  Compression: {Path(onnx_path).stat().st_size / Path(output_path).stat().st_size:.2f}x")
        return True
        
    except Exception as e:
        logger.error(f"✗ Quantization failed: {e}")
        return False

def validate_model(onnx_path):
    """Validate ONNX model can be loaded and run inference."""
    try:
        import onnxruntime as ort
        import numpy as np
        
        logger.info("Validating ONNX model...")
        
        # Load model
        session = ort.InferenceSession(str(onnx_path), providers=['CPUExecutionProvider'])
        
        # Get input/output info
        input_name = session.get_inputs()[0].name
        input_shape = session.get_inputs()[0].shape
        output_name = session.get_outputs()[0].name
        
        logger.info(f"  Input: {input_name}, shape: {input_shape}")
        logger.info(f"  Output: {output_name}")
        
        # Run dummy inference
        dummy_input = np.random.randint(0, 1000, size=(1, 128)).astype(np.int64)
        result = session.run([output_name], {input_name: dummy_input})
        
        logger.info(f"  Output shape: {result[0].shape}")
        logger.info("✓ Model validation successful")
        return True
        
    except Exception as e:
        logger.error(f"✗ Model validation failed: {e}")
        return False

def main():
    parser = argparse.ArgumentParser(description="Export sentence-transformers model to ONNX")
    parser.add_argument("--model", required=True, help="HuggingFace model identifier")
    parser.add_argument("--output", required=True, help="Output ONNX file path")
    parser.add_argument("--opset", type=int, default=14, help="ONNX opset version (default: 14)")
    parser.add_argument("--quantize", choices=["arm64", "avx2", "avx512", "avx512_vnni", "none"], 
                        default="none", help="Quantization target architecture")
    parser.add_argument("--validate", action="store_true", help="Validate exported model")
    
    args = parser.parse_args()
    
    # Check dependencies
    if not check_dependencies():
        sys.exit(1)
    
    # Export to ONNX
    success = export_to_onnx(args.model, args.output, args.opset)
    if not success:
        sys.exit(1)
    
    # Quantize if requested
    if args.quantize != "none":
        quantized_path = str(Path(args.output).with_suffix("")) + f"-{args.quantize}-q8.onnx"
        success = quantize_model(args.output, quantized_path, args.quantize)
        if success:
            # Use quantized model for validation
            validation_path = quantized_path
        else:
            validation_path = args.output
    else:
        validation_path = args.output
    
    # Validate if requested
    if args.validate:
        validate_model(validation_path)
    
    logger.info("✓ Export complete!")
    logger.info(f"To use this model, set: EMBED_ONNX_MODEL={validation_path}")

if __name__ == "__main__":
    main()
