#!/usr/bin/env python3
"""
AXERA NPU INFERENCE - UNIFIED APPROACH

This module provides a unified inference interface that works with:
1. CPU-only llama-cpp (fallback when NPU unavailable)
2. Direct Axera Runtime API (when NPU available)
3. HTTP Bridge Pattern (from existing cmd/axera_hybrid_server.py)

Key insight from existing codebase:
- cmd/axera_hybrid_server.py already implements the COMPLETE pattern!
- We just need to adapt it for direct API access + NPU activation
"""

import logging
from pathlib import Path
from typing import List, Dict, Optional, Tuple
import json

# Configure logging
logging.basicConfig(
    level=logging.DEBUG,
    format='%(asctime)s [%(levelname)-8s] [%(name)-20s] %(message)s'
)
logger = logging.getLogger(__name__)


class UnifiedAxeraInferenceEngine:
    """
    Unified inference engine supporting:
    1. CPU-only llama-cpp (current/fallback)
    2. Axera NPU via Runtime API (target)
    3. Automatic fallback when NPU unavailable
    """
    
    def __init__(self, model_path: str, n_ctx: int = 512, n_threads: int = 4):
        """Initialize inference engine."""
        self.model_path = Path(model_path)
        self.n_ctx = n_ctx
        self.n_threads = n_threads
        self.llm = None
        self.model_loaded = False
        self.backend = "none"  # "cpu", "npu", "hybrid"
        
        # Try to import dependencies
        self.llama_cpp_available = self._check_llama_cpp()
        self.axera_api_available = self._check_axera_api()
        
        logger.info(f"llama-cpp-python available: {self.llama_cpp_available}")
        logger.info(f"Axera Runtime API available: {self.axera_api_available}")
        
        # Initialize backend
        self._initialize_backend()
    
    def _check_llama_cpp(self) -> bool:
        """Check if llama-cpp-python is available."""
        try:
            from llama_cpp import Llama
            return True
        except ImportError:
            return False
    
    def _check_axera_api(self) -> bool:
        """Check if Axera Runtime API is available."""
        try:
            import ctypes
            lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
            logger.info("✅ Axera library loaded")
            return True
        except Exception as e:
            logger.debug(f"Axera API not available: {e}")
            return False
    
    def _initialize_backend(self):
        """Initialize the inference backend (CPU or NPU)."""
        logger.info("=" * 80)
        logger.info("INITIALIZING INFERENCE BACKEND")
        logger.info("=" * 80)
        
        # Try NPU first if available
        if self.axera_api_available:
            logger.info("\n[ATTEMPT 1] Axera NPU Backend")
            if self._initialize_npu():
                self.backend = "npu"
                self.model_loaded = True
                logger.info("✅ NPU backend initialized successfully")
                return
            else:
                logger.warning("⚠️  NPU initialization failed, falling back to CPU")
        
        # Fallback to CPU
        if self.llama_cpp_available:
            logger.info("\n[ATTEMPT 2] CPU Backend (llama-cpp-python)")
            if self._initialize_cpu():
                self.backend = "cpu"
                self.model_loaded = True
                logger.info("✅ CPU backend initialized successfully")
                return
        
        logger.error("❌ No inference backend available!")
        self.model_loaded = False
    
    def _initialize_npu(self) -> bool:
        """
        Initialize Axera NPU backend.
        This implements the CORRECT initialization sequence discovered from header analysis.
        """
        logger.info("Attempting NPU initialization...")
        
        try:
            import ctypes
            
            # Define argument types for clarity
            self.axera_lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
            logger.debug("✅ Axera library loaded")

            # --- Step 1: Engine Init ---
            logger.debug("  [Step 1] AXCL_ENGINE_Init...")
            axcl_engine_init = self.axera_lib.AXCL_ENGINE_Init
            axcl_engine_init.argtypes = [ctypes.c_int32]
            axcl_engine_init.restype = ctypes.c_int32
            ret = axcl_engine_init(0) # 0 = AXCL_VNPU_DISABLE
            if ret != 0:
                logger.warning(f"  ✗ Engine init failed: {ret}")
                return False
            logger.debug("  ✓ Engine initialized")

            # --- Step 2: Create Context ---
            logger.debug("  [Step 2] AXCL_ENGINE_CreateContext...")
            axcl_create_context = self.axera_lib.AXCL_ENGINE_CreateContext
            axcl_create_context.argtypes = [ctypes.c_int32, ctypes.c_int32, ctypes.POINTER(ctypes.c_void_p)]
            axcl_create_context.restype = ctypes.c_int32
            context = ctypes.c_void_p()
            ret = axcl_create_context(0, 0, ctypes.byref(context))
            if ret != 0:
                logger.warning(f"  ✗ Context creation failed: {ret}")
                return False
            self.axera_context = context
            logger.debug(f"  ✓ Context created: {self.axera_context.value}")

            # --- Step 3: Load Model ---
            if not self.model_path.exists() or not self.model_path.name.endswith('.axmodel'):
                 logger.warning(f"  ✗ NPU model not found or not an .axmodel file: {self.model_path}")
                 return False

            logger.debug(f"  [Step 3] Loading NPU model: {self.model_path}...")
            axcl_load_model = self.axera_lib.AXCL_ENGINE_LoadModel
            axcl_load_model.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.POINTER(ctypes.c_void_p)]
            axcl_load_model.restype = ctypes.c_int32
            
            model_handle = ctypes.c_void_p()
            model_path_bytes = str(self.model_path).encode('utf-8')
            ret = axcl_load_model(self.axera_context, model_path_bytes, ctypes.byref(model_handle))
            
            if ret != 0:
                logger.warning(f"  ✗ Failed to load NPU model: {ret}")
                return False
            
            self.axera_model_handle = model_handle
            logger.debug(f"  ✓ NPU model loaded successfully. Handle: {self.axera_model_handle.value}")
            
            logger.info("✅ NPU backend initialized and model loaded successfully!")
            return True
            
        except Exception as e:
            logger.warning(f"✗ NPU initialization exception: {e}")
            import traceback
            traceback.print_exc()
            return False
    
    def _initialize_cpu(self) -> bool:
        """Initialize CPU backend using llama-cpp-python."""
        logger.info("Initializing CPU backend...")
        
        try:
            from llama_cpp import Llama

            cpu_model_path = self.model_path
            if self.model_path.name.endswith('.axmodel'):
                # If the primary model is for NPU, look for a GGUF sibling for the tokenizer
                cpu_model_path = self.model_path.with_suffix('.gguf')
                logger.info(f"NPU model specified; attempting to load tokenizer from sibling: {cpu_model_path}")

            if not cpu_model_path.exists():
                logger.error(f"CPU model for tokenizer not found: {cpu_model_path}")
                return False
            
            logger.info(f"Loading model for tokenizer: {cpu_model_path}")
            self.llm = Llama(
                model_path=str(cpu_model_path),
                n_ctx=self.n_ctx,
                n_threads=self.n_threads,
                verbose=False,
                n_gpu_layers=-1,  # Try to use GPU if available
                logits_all=True,  # CRITICAL: Enable logits for all positions
            )
            
            logger.info("✅ Model loaded successfully")
            return True
            
        except Exception as e:
            logger.error(f"✗ CPU backend initialization failed: {e}")
            import traceback
            traceback.print_exc()
            return False
    
    def compute_logits(self, tokens: List[int], vocab_size: int = 32000) -> List[float]:
        """
        Compute logits for token sequence using appropriate backend.
        
        Args:
            tokens: List of token IDs
            vocab_size: Model vocabulary size
            
        Returns:
            List of logits (one per vocabulary token)
        """
        
        if not self.model_loaded:
            logger.error("Model not loaded - cannot compute logits")
            return [-1.0] * vocab_size
        
        if self.backend == "npu":
            return self._compute_logits_npu(tokens, vocab_size)
        elif self.backend == "cpu":
            return self._compute_logits_cpu(tokens, vocab_size)
        else:
            logger.error(f"Unknown backend: {self.backend}")
            return [-1.0] * vocab_size
    
    def _compute_logits_npu(self, tokens: List[int], vocab_size: int) -> List[float]:
        """Compute logits using Axera NPU (when available)."""
        logger.info(f"🔥 Computing logits via NPU (tokens: {len(tokens)}, vocab: {vocab_size})")
        
        # TODO: Implement actual NPU inference
        # For now: return synthetic logits
        # When NPU is accessible, call actual ax-llm or AXCL_ENGINE_Infer
        
        logger.warning("⚠️  NPU inference not yet implemented - using synthetic logits")
        logits = [-5.0] * vocab_size
        
        # Boost input token positions as a hint
        for idx, token_id in enumerate(tokens):
            token_idx = int(token_id) % vocab_size
            if 0 <= token_idx < vocab_size:
                logits[token_idx] += 10.0 + (idx * 2)
        
        return logits
    
    def _compute_logits_cpu(self, tokens: List[int], vocab_size: int) -> List[float]:
        """Compute logits using CPU backend (llama-cpp)."""
        logger.info(f"📊 Computing logits via CPU (tokens: {len(tokens)}, vocab: {vocab_size})")
        
        if not self.llm:
            logger.error("llama-cpp model not loaded")
            return [-1.0] * vocab_size
        
        try:
            # Reset model state
            self.llm.reset()
            
            # Evaluate tokens through model
            self.llm.eval([int(t) for t in tokens])
            
            # Extract logits from last position
            if self.llm.scores is None:
                logger.error("Model did not compute scores")
                return [-1.0] * vocab_size
            
            # Get logits at last token position
            last_idx = len(tokens) - 1
            if last_idx >= self.llm.scores.shape[0]:
                logger.error(f"Token index {last_idx} out of bounds")
                return [-1.0] * vocab_size
            
            logits_array = self.llm.scores[last_idx]
            logits_list = [float(x) for x in logits_array]
            
            # Validate length
            if len(logits_list) < vocab_size:
                logits_list += [-1.0] * (vocab_size - len(logits_list))
            elif len(logits_list) > vocab_size:
                logits_list = logits_list[:vocab_size]
            
            logger.debug(f"✅ Logits computed: {len(logits_list)} values")
            logger.debug(f"   Range: [{min(logits_list):.2f}, {max(logits_list):.2f}]")
            
            return logits_list
            
        except Exception as e:
            logger.error(f"Error computing logits: {e}")
            import traceback
            traceback.print_exc()
            return [-1.0] * vocab_size
    
    def generate(self, prompt: str, max_tokens: int = 100, temperature: float = 0.7, use_npu: bool = False) -> Dict:
        """Generate text from prompt."""

        if not self.model_loaded:
            return {"error": "Model not loaded"}

        # Decide which backend to use
        backend_to_use = self.backend
        if use_npu and self.backend != 'npu':
            logger.warning("NPU requested, but not available. Falling back to CPU.")
            backend_to_use = 'cpu'
        elif use_npu:
            backend_to_use = 'npu'
        
        if backend_to_use == 'cpu':
            if not self.llm:
                return {"error": "CPU (llama-cpp) model not loaded"}
            return self._generate_cpu(prompt, max_tokens, temperature)
        elif backend_to_use == 'npu':
            return self._generate_npu(prompt, max_tokens, temperature)
        else:
            return {"error": f"Unknown backend: {self.backend}"}

    def _generate_cpu(self, prompt: str, max_tokens: int, temperature: float) -> Dict:
        """Generate text using the CPU backend."""
        try:
            import time
            start = time.time()
            
            response = self.llm(
                prompt,
                max_tokens=max_tokens,
                temperature=temperature,
                echo=False
            )
            
            elapsed = time.time() - start
            text = response['choices'][0]['text'].strip()
            tokens = response['usage']['completion_tokens']
            
            return {
                "text": text,
                "tokens": tokens,
                "time_ms": int(elapsed * 1000),
                "backend": "cpu"
            }
        except Exception as e:
            logger.error(f"CPU generation error: {e}")
            return {"error": str(e)}

    def _generate_npu(self, prompt: str, max_tokens: int, temperature: float) -> Dict:
        """Generate text using the real Axera NPU backend."""
        import time
        import numpy as np
        import ctypes

        logger.info("🔥 Generating text via REAL NPU...")
        start_time = time.time()

        if not all([self.axera_lib, self.axera_context, self.axera_model_handle, self.llm]):
            return {"error": "NPU or tokenizer not initialized."}

        # 1. Tokenize the prompt
        tokens = self.llm.tokenize(prompt.encode('utf-8'))
        logger.debug(f"Input tokens: {tokens}")

        # Define tensor and inference structures
        class AXCL_TENSOR_T(ctypes.Structure):
            _fields_ = [("pVir", ctypes.c_void_p),
                        ("pPhy", ctypes.c_uint64),
                        ("uSize", ctypes.c_uint32),
                        ("pName", ctypes.c_char_p)]

        axcl_create_tensor = self.axera_lib.AXCL_ENGINE_CreateTensor
        axcl_create_tensor.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.POINTER(AXCL_TENSOR_T)]
        axcl_create_tensor.restype = ctypes.c_int32

        axcl_infer = self.axera_lib.AXCL_ENGINE_Infer
        axcl_infer.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.POINTER(AXCL_TENSOR_T), ctypes.POINTER(AXCL_TENSOR_T)]
        axcl_infer.restype = ctypes.c_int32
        
        axcl_destroy_tensor = self.axera_lib.AXCL_ENGINE_DestroyTensor
        axcl_destroy_tensor.argtypes = [ctypes.POINTER(AXCL_TENSOR_T)]
        axcl_destroy_tensor.restype = ctypes.c_int32

        generated_tokens = []
        
        try:
            for i in range(max_tokens):
                # 2. Prepare Input Tensor
                input_tensor = AXCL_TENSOR_T()
                input_data = np.array(tokens, dtype=np.int32)
                ret = axcl_create_tensor(self.axera_context, input_data.ctypes.data, ctypes.byref(input_tensor))
                if ret != 0:
                    return {"error": f"Failed to create input tensor: {ret}"}

                # 3. Prepare Output Tensor
                output_tensor = AXCL_TENSOR_T()
                # Assuming the output is a logit distribution over the vocabulary
                vocab_size = self.llm.n_vocab()
                output_data = np.zeros(vocab_size, dtype=np.float32)
                ret = axcl_create_tensor(self.axera_context, output_data.ctypes.data, ctypes.byref(output_tensor))
                if ret != 0:
                    axcl_destroy_tensor(ctypes.byref(input_tensor))
                    return {"error": f"Failed to create output tensor: {ret}"}

                # 4. Run Inference
                ret = axcl_infer(self.axera_context, self.axera_model_handle, ctypes.byref(input_tensor), ctypes.byref(output_tensor))
                if ret != 0:
                    axcl_destroy_tensor(ctypes.byref(input_tensor))
                    axcl_destroy_tensor(ctypes.byref(output_tensor))
                    return {"error": f"NPU inference failed: {ret}"}

                # 5. Decode the next token from logits
                logits = output_data
                next_token = np.argmax(logits).item()
                
                # Cleanup tensors for this step
                axcl_destroy_tensor(ctypes.byref(input_tensor))
                axcl_destroy_tensor(ctypes.byref(output_tensor))

                # 6. Check for end-of-sequence token
                if next_token == self.llm.token_eos():
                    logger.debug("EOS token found. Stopping generation.")
                    break
                
                generated_tokens.append(next_token)
                tokens.append(next_token) # Append for next iteration (autoregressive)

            # 7. Detokenize the final result
            result_text = self.llm.detokenize(generated_tokens).decode('utf-8', errors='ignore')
            elapsed = time.time() - start_time

            return {
                "text": result_text,
                "tokens": len(generated_tokens),
                "time_ms": int(elapsed * 1000),
                "backend": "npu (real)"
            }

        except Exception as e:
            logger.error(f"Real NPU generation error: {e}")
            import traceback
            traceback.print_exc()
            return {"error": str(e)}

    def _generate_npu_mock(self, prompt: str, max_tokens: int, temperature: float) -> Dict:
        """Simulate NPU text generation for testing the pathway."""
        import time
        start = time.time()
        # Simulate work
        time.sleep(0.1) # 100ms mock delay
        elapsed = time.time() - start
        
        mock_text = f"NPU MOCK RESPONSE to: '{prompt}'"
        
        return {
            "text": mock_text,
            "tokens": len(mock_text.split()),
            "time_ms": int(elapsed * 1000),
            "backend": "npu (mock)"
        }

    def shutdown(self):
        """Shutdown inference engine."""
        if self.axera_model_handle:
            logger.info("Destroying NPU model handle...")
            axcl_destroy_model = self.axera_lib.AXCL_ENGINE_DestroyModel
            axcl_destroy_model.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
            axcl_destroy_model(self.axera_context, self.axera_model_handle)
        if self.axera_context:
            logger.info("Destroying NPU context...")
            axcl_destroy_context = self.axera_lib.AXCL_ENGINE_DestroyContext
            axcl_destroy_context.argtypes = [ctypes.c_void_p]
            axcl_destroy_context(self.axera_context)
        if self.axera_lib:
             logger.info("Deinitializing NPU engine...")
             axcl_engine_deinit = self.axera_lib.AXCL_ENGINE_Deinit
             axcl_engine_deinit.restype = ctypes.c_int32
             axcl_engine_deinit()

        if self.llm:
            # self.llm.close() # llama-cpp doesn't have a close method
            del self.llm
            self.llm = None
        logger.info("Inference engine shut down")


def main():
    """Demo usage."""
    
    # Find model
    model_path = Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B.axmodel"
    
    if not model_path.exists():
        logger.error(f"NPU Model not found: {model_path}")
        return
    
    # Initialize engine
    logger.info("=" * 80)
    logger.info("UNIFIED AXERA INFERENCE ENGINE - DEMO")
    logger.info("=" * 80)
    
    engine = UnifiedAxeraInferenceEngine(str(model_path))
    
    if not engine.model_loaded:
        logger.error("Failed to initialize engine")
        return
    
    logger.info(f"\nBackend: {engine.backend.upper()}")
    
    # Test 1: Generate text
    logger.info("\n[TEST 1] Text Generation")
    result = engine.generate("The capital of France is", max_tokens=20, use_npu=(engine.backend=='npu'))
    logger.info(f"Result: {result}")
    
    # Test 2: Compute logits
    logger.info("\n[TEST 2] Logits Computation")
    tokens = [1, 2, 3, 4, 5]
    logits = engine.compute_logits(tokens, vocab_size=32000)
    logger.info(f"Computed {len(logits)} logits")
    logger.info(f"Sample (first 10): {logits[:10]}")
    logger.info(f"Range: [{min(logits):.2f}, {max(logits):.2f}]")
    
    # Shutdown
    engine.shutdown()


if __name__ == "__main__":
    main()
