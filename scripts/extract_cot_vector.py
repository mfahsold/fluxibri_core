#!/usr/bin/env python3
"""
Extract Chain-of-Thought steering vectors from language models.

This script uses the "mean difference" method from the 2024-2025 latent steering
research to extract activation vectors that promote step-by-step reasoning.

Research basis:
- Energy-Driven Steering (arXiv:2510.08646)
- CASAL (arXiv:2510.02324)
- RepIt (arXiv:2509.13281)

Usage:
    python scripts/extract_cot_vector.py \\
        --model TinyLlama/TinyLlama-1.1B-Chat-v1.0 \\
        --output /models/cot_steering_vector.bin \\
        --layer 16 \\
        --device cuda
"""

import argparse
import json
import logging
import struct
import sys
from pathlib import Path
from typing import List, Tuple

import numpy as np
import torch
from transformers import AutoModelForCausalLM, AutoTokenizer

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='[%(asctime)s] %(levelname)s: %(message)s',
    datefmt='%Y-%m-%d %H:%M:%S'
)
logger = logging.getLogger(__name__)


# Contrastive prompt pairs: (CoT prompt, direct prompt)
CONTRASTIVE_PAIRS = [
    # Math reasoning
    (
        "Let's solve this step by step:\nIf I have 15 apples and give away 7, then buy 23 more, how many apples do I have?",
        "If I have 15 apples and give away 7, then buy 23 more, how many apples do I have?"
    ),
    (
        "Think carefully and solve step by step:\nWhat is 17 * 23?",
        "What is 17 * 23?"
    ),
    (
        "Let's break this down:\nIf a train travels 60 mph for 2.5 hours, how far does it go?",
        "If a train travels 60 mph for 2.5 hours, how far does it go?"
    ),
    
    # Logic puzzles
    (
        "Let's reason through this carefully:\nIf all cats are animals, and some animals are pets, are all cats pets?",
        "If all cats are animals, and some animals are pets, are all cats pets?"
    ),
    (
        "Think step by step:\nIn a race, you pass the person in 2nd place. What place are you in now?",
        "In a race, you pass the person in 2nd place. What place are you in now?"
    ),
    
    # Code reasoning
    (
        "Let's analyze this code step by step:\ndef fibonacci(n): return fibonacci(n-1) + fibonacci(n-2) if n > 1 else n\nWhat's the time complexity?",
        "def fibonacci(n): return fibonacci(n-1) + fibonacci(n-2) if n > 1 else n\nWhat's the time complexity?"
    ),
    
    # Factual reasoning
    (
        "Let's think through this:\nWhy does ice float on water?",
        "Why does ice float on water?"
    ),
    (
        "Let me reason about this:\nWhat causes seasons on Earth?",
        "What causes seasons on Earth?"
    ),
]


def extract_activations(
    model: AutoModelForCausalLM,
    tokenizer: AutoTokenizer,
    prompt: str,
    layer_idx: int,
    device: str
) -> torch.Tensor:
    """
    Extract hidden state activations for a given prompt at a specific layer.
    
    Args:
        model: HuggingFace model
        tokenizer: HuggingFace tokenizer
        prompt: Input text
        layer_idx: Layer index to extract from
        device: Device to run on (cuda/cpu)
    
    Returns:
        Hidden state tensor (shape: [seq_len, hidden_size])
    """
    # Tokenize
    inputs = tokenizer(prompt, return_tensors="pt", padding=True, truncation=True, max_length=512)
    inputs = {k: v.to(device) for k, v in inputs.items()}
    
    # Forward pass with output_hidden_states
    with torch.no_grad():
        outputs = model(**inputs, output_hidden_states=True)
    
    # Extract hidden states from specified layer
    # outputs.hidden_states is a tuple of (n_layers + 1) tensors
    # Index 0 is embeddings, Index 1 is layer 0, etc.
    hidden_states = outputs.hidden_states[layer_idx + 1]  # +1 because index 0 is embeddings
    
    # Shape: [batch_size, seq_len, hidden_size]
    # We take the mean over sequence length to get a single vector per sample
    mean_hidden = hidden_states.mean(dim=1)  # [batch_size, hidden_size]
    
    return mean_hidden.squeeze(0)  # [hidden_size]


def extract_cot_vector(
    model_name: str,
    layer_idx: int,
    device: str,
    contrastive_pairs: List[Tuple[str, str]]
) -> np.ndarray:
    """
    Extract CoT steering vector using mean difference method.
    
    Algorithm:
    1. For each (cot_prompt, direct_prompt) pair:
       - Extract activations for both prompts at specified layer
       - Compute difference: delta = h_cot - h_direct
    2. Average all deltas to get steering vector
    3. Normalize to unit norm
    
    Args:
        model_name: HuggingFace model identifier
        layer_idx: Layer to extract from (typically middle layers, e.g., 16 for 32-layer models)
        device: Device to run on
        contrastive_pairs: List of (cot_prompt, direct_prompt) tuples
    
    Returns:
        Steering vector as numpy array (shape: [hidden_size])
    """
    logger.info(f"Loading model: {model_name}")
    tokenizer = AutoTokenizer.from_pretrained(model_name)
    model = AutoModelForCausalLM.from_pretrained(
        model_name,
        torch_dtype=torch.float16 if device == "cuda" else torch.float32,
        device_map=device,
        low_cpu_mem_usage=True
    )
    model.eval()
    
    logger.info(f"Extracting activations from layer {layer_idx}")
    logger.info(f"Model has {model.config.num_hidden_layers} layers")
    
    if layer_idx >= model.config.num_hidden_layers:
        raise ValueError(f"Layer index {layer_idx} exceeds model layers ({model.config.num_hidden_layers})")
    
    # Collect activation differences
    deltas = []
    
    for i, (cot_prompt, direct_prompt) in enumerate(contrastive_pairs):
        logger.info(f"Processing pair {i+1}/{len(contrastive_pairs)}")
        
        # Extract activations
        h_cot = extract_activations(model, tokenizer, cot_prompt, layer_idx, device)
        h_direct = extract_activations(model, tokenizer, direct_prompt, layer_idx, device)
        
        # Compute difference
        delta = h_cot - h_direct
        deltas.append(delta.cpu().numpy())
    
    # Average and normalize
    logger.info("Computing mean difference vector")
    steering_vec = np.mean(deltas, axis=0)
    
    # Normalize to unit norm (L2)
    norm = np.linalg.norm(steering_vec)
    if norm > 1e-8:
        steering_vec = steering_vec / norm
        logger.info(f"Normalized vector (original norm: {norm:.4f})")
    else:
        logger.warning("Vector norm near zero! Using unnormalized vector.")
    
    logger.info(f"Final steering vector shape: {steering_vec.shape}")
    logger.info(f"Vector stats: mean={steering_vec.mean():.4f}, std={steering_vec.std():.4f}, "
                f"min={steering_vec.min():.4f}, max={steering_vec.max():.4f}")
    
    return steering_vec


def save_vector(vector: np.ndarray, output_path: Path, format: str = "bin"):
    """
    Save steering vector to file.
    
    Supports formats:
    - bin: Raw binary float32 array
    - npy: NumPy .npy format
    - safetensors: SafeTensors format (requires safetensors library)
    
    Args:
        vector: Steering vector (1D numpy array)
        output_path: Output file path
        format: Output format (bin, npy, safetensors)
    """
    output_path = Path(output_path)
    output_path.parent.mkdir(parents=True, exist_ok=True)
    
    if format == "bin":
        # Raw binary format (float32 little-endian)
        logger.info(f"Saving as binary format: {output_path}")
        vector_f32 = vector.astype(np.float32)
        with open(output_path, 'wb') as f:
            f.write(vector_f32.tobytes())
    
    elif format == "npy":
        # NumPy format
        logger.info(f"Saving as NumPy format: {output_path}")
        vector_f32 = vector.astype(np.float32)
        np.save(output_path, vector_f32)
    
    elif format == "safetensors":
        # SafeTensors format
        try:
            from safetensors.numpy import save_file
        except ImportError:
            logger.error("safetensors library not installed. Install with: pip install safetensors")
            sys.exit(1)
        
        logger.info(f"Saving as SafeTensors format: {output_path}")
        vector_f32 = vector.astype(np.float32)
        save_file({"steering_vector": vector_f32}, output_path)
    
    else:
        raise ValueError(f"Unknown format: {format}. Supported: bin, npy, safetensors")
    
    # Verify file size
    file_size = output_path.stat().st_size
    expected_size = vector.size * 4  # float32 = 4 bytes
    logger.info(f"Saved {file_size} bytes (expected ~{expected_size} for {vector.size} float32 values)")


def main():
    parser = argparse.ArgumentParser(
        description="Extract Chain-of-Thought steering vectors from language models",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog=__doc__
    )
    
    parser.add_argument(
        "--model",
        type=str,
        required=True,
        help="HuggingFace model name (e.g., TinyLlama/TinyLlama-1.1B-Chat-v1.0)"
    )
    parser.add_argument(
        "--output",
        type=str,
        required=True,
        help="Output file path (e.g., /models/cot_steering_vector.bin)"
    )
    parser.add_argument(
        "--layer",
        type=int,
        required=True,
        help="Layer index to extract from (typically middle layers, e.g., 16 for 32-layer models)"
    )
    parser.add_argument(
        "--format",
        type=str,
        default="bin",
        choices=["bin", "npy", "safetensors"],
        help="Output format (default: bin)"
    )
    parser.add_argument(
        "--device",
        type=str,
        default="cuda" if torch.cuda.is_available() else "cpu",
        choices=["cuda", "cpu"],
        help="Device to run on (default: cuda if available, else cpu)"
    )
    parser.add_argument(
        "--custom-pairs",
        type=str,
        help="Path to JSON file with custom contrastive pairs (optional)"
    )
    
    args = parser.parse_args()
    
    # Load custom pairs if provided
    contrastive_pairs = CONTRASTIVE_PAIRS
    if args.custom_pairs:
        logger.info(f"Loading custom contrastive pairs from {args.custom_pairs}")
        with open(args.custom_pairs, 'r') as f:
            custom_data = json.load(f)
            contrastive_pairs = [(p["cot"], p["direct"]) for p in custom_data]
        logger.info(f"Loaded {len(contrastive_pairs)} custom pairs")
    else:
        logger.info(f"Using {len(contrastive_pairs)} default contrastive pairs")
    
    # Extract vector
    try:
        vector = extract_cot_vector(
            model_name=args.model,
            layer_idx=args.layer,
            device=args.device,
            contrastive_pairs=contrastive_pairs
        )
        
        # Save to file
        save_vector(vector, args.output, format=args.format)
        
        logger.info("✅ Extraction complete!")
        logger.info(f"Steering vector saved to: {args.output}")
        logger.info(f"Vector dimension: {vector.shape[0]}")
        logger.info("")
        logger.info("Next steps:")
        logger.info("1. Copy vector to /models/ directory in Docker container")
        logger.info("2. Set LATENT_REASONER_ENABLED=1 in .env")
        logger.info("3. Restart workers with steering enabled")
        logger.info("4. Test with: ./fluxibri ask 'If I have 15 apples and give away 7, then buy 23 more, how many do I have?'")
        
    except Exception as e:
        logger.error(f"❌ Extraction failed: {e}")
        import traceback
        traceback.print_exc()
        sys.exit(1)


if __name__ == "__main__":
    main()
