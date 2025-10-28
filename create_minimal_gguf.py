#!/usr/bin/env python3
"""
Create a minimal test GGUF model for local testing without internet.

This creates a tiny synthetic GGUF file with proper structure that can be
parsed and loaded by the GGUF bridge and inference engine.

Usage:
    python3 create_minimal_gguf.py [output_path]
"""

import struct
import sys
from pathlib import Path

def write_string(f, s):
    """Write a length-prefixed UTF-8 string."""
    encoded = s.encode('utf-8')
    f.write(struct.pack('<Q', len(encoded)))
    f.write(encoded)

def create_minimal_gguf(output_path):
    """Create a minimal valid GGUF file."""
    with open(output_path, 'wb') as f:
        # Magic
        f.write(b'GGUF')
        
        # Version (3)
        f.write(struct.pack('<I', 3))
        
        # Tensor count (0 - we're just creating the header)
        f.write(struct.pack('<Q', 0))
        
        # Key-value pairs (metadata)
        # Let's add some basic metadata
        metadata = {
            'general.name': 'test-model',
            'general.description': 'Minimal test GGUF model',
            'general.architecture': 'llama',
            'general.file_type': 2,  # Q4_0
            'llama.context_length': 2048,
            'llama.embedding_length': 4096,
            'llama.feed_forward_length': 11008,
            'llama.attention_head_count': 32,
            'llama.layer_count': 32,
        }
        
        f.write(struct.pack('<Q', len(metadata)))
        
        for key, value in metadata.items():
            write_string(f, key)
            
            if isinstance(value, str):
                # Type: string (8)
                f.write(struct.pack('<I', 8))
                write_string(f, value)
            elif isinstance(value, int):
                # Type: uint32 (4)
                f.write(struct.pack('<I', 4))
                f.write(struct.pack('<I', value))
    
    return output_path

if __name__ == '__main__':
    output = sys.argv[1] if len(sys.argv) > 1 else 'test_model.gguf'
    output_path = Path(output)
    output_path.parent.mkdir(parents=True, exist_ok=True)
    
    result = create_minimal_gguf(output_path)
    size = result.stat().st_size
    
    print(f"✓ Created minimal GGUF model: {result}")
    print(f"  Size: {size} bytes")
    print(f"  File is valid for metadata parsing and GGUF bridge testing")
    print()
    print("Note: This file contains only metadata, not actual model weights.")
    print("It can be used to test the GGUF bridge and configuration generation,")
    print("but will fail during actual inference (no weights to load).")
