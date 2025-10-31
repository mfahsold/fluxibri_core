#!/usr/bin/env python3
"""
Axera NPU Inference Process - Qwen3-1.7B Integration

This script bridges the Go axera-worker with the real Qwen3 NPU implementation.
It manages:
1. Tokenizer service (HTTP on port 12345)
2. Native Axera executable invocation
3. stdin/stdout JSON protocol with Go

Architecture:
    Go axera-worker (gRPC) → npu_process.py (stdin/stdout) → Qwen3 Tokenizer + Executable

Expected JSON format from Go:
    {"model": "qwen3-1.7b", "prompt": "user question here"}

Response JSON format to Go:
    {"sequence_id": 0, "output_data": "hex_encoded_response", "error": ""}
"""

import json
import logging
import sys
import os
import subprocess
import signal
import time
import threading
import requests
import socket
from pathlib import Path

# Configure logging to stderr (stdout is for JSON responses)
logging.basicConfig(
    level=logging.INFO,
    stream=sys.stderr,
    format='%(asctime)s - NPU_PROCESS - %(levelname)s - %(message)s'
)

# Global process reference for cleanup (inference only, tokenizer runs externally)
inference_process = None

def cleanup_processes():
    """Gracefully shutdown inference process (tokenizer managed externally)"""
    global inference_process
    
    if inference_process:
        logging.info("Shutting down inference process...")
        inference_process.terminate()
        try:
            inference_process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            inference_process.kill()

def signal_handler(signum, frame):
    """Handle termination signals"""
    logging.info(f"Received signal {signum}, cleaning up...")
    cleanup_processes()
    sys.exit(0)

# Register signal handlers
signal.signal(signal.SIGTERM, signal_handler)
signal.signal(signal.SIGINT, signal_handler)

class Qwen3NPUBridge:
    """Bridge to Axera NPU for Qwen3-1.7B INT8 inference - uses persistent subprocess"""
    
    def __init__(self):
        self.qwen3_dir = Path(__file__).parent.parent.parent / "Qwen3-1.7B"
        self.tokenizer_url = "http://127.0.0.1:12345"
        self.executable = self._detect_executable()
        self.npu_process = None
        self.initialized = False
        
        if not self._check_tokenizer_available():
            logging.warning("Tokenizer service not available - NPU may fail")
        
        # Start persistent NPU process
        self._start_npu_process()
        
    def _detect_executable(self):
        """Detect which Axera executable to use based on platform"""
        executables = [
            "main_axcl_aarch64",      # ARM64 standard (PREFERRED for stdin/stdout)
            "main_ax650",             # AX650 standard
        ]
        
        for exe in executables:
            exe_path = self.qwen3_dir / exe
            if exe_path.exists():
                logging.info(f"Found executable: {exe_path}")
                return exe_path
        
        logging.error(f"No Axera executable found in {self.qwen3_dir}")
        return None
    
    def _check_tokenizer_available(self):
        """Check if tokenizer service is running on port 12345"""
        try:
            sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            sock.settimeout(2)
            result = sock.connect_ex(('127.0.0.1', 12345))
            sock.close()
            
            if result == 0:
                logging.info("Tokenizer service is available on port 12345")
                return True
            else:
                logging.error("Tokenizer service not listening on port 12345")
                return False
        except Exception as e:
            logging.error(f"Failed to check tokenizer availability: {e}")
            return False
    
    def _start_npu_process(self):
        """Start persistent NPU process (matches run_qwen3_1.7b_int8_ctx_axcl_aarch64.sh)"""
        if not self.executable or not self.executable.exists():
            raise RuntimeError(f"NPU executable not found: {self.executable}")
        
        args = [
            str(self.executable),
            "--system_prompt", "You are Qwen, created by Alibaba Cloud. You are a helpful assistant.",
            "--template_filename_axmodel", "qwen3-1.7b-ax650/qwen3_p128_l%d_together.axmodel",
            "--axmodel_num", "28",
            "--url_tokenizer_model", self.tokenizer_url,
            "--filename_post_axmodel", "qwen3-1.7b-ax650/qwen3_post.axmodel",
            "--filename_tokens_embed", "qwen3-1.7b-ax650/model.embed_tokens.weight.bfloat16.bin",
            "--tokens_embed_num", "151936",
            "--tokens_embed_size", "2048",
            "--use_mmap_load_embed", "1",
            "--live_print", "1",  # CRITICAL: enables interactive mode
            "--devices", "0"
        ]
        
        logging.info(f"Starting persistent NPU process: {self.executable.name}")
        self.npu_process = subprocess.Popen(
            args,
            cwd=str(self.qwen3_dir),
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1  # Line buffered
        )
        
        # Wait for "prompt >>" which indicates NPU is ready for input
        # Initialization sequence: tokenizer init ok → embed_selector init ok → 
        # loading axmodels (progress bar) → prompt >>
        logging.info("Waiting for NPU initialization (may take 90+ seconds on first run)...")
        init_timeout = 120  # Increased for cold start
        start_time = time.time()
        init_lines = []
        
        import select
        while time.time() - start_time < init_timeout:
            if self.npu_process.poll() is not None:
                stderr_output = '\n'.join(init_lines[-20:])
                raise RuntimeError(f"NPU process crashed during init. Recent output:\n{stderr_output}")
            
            # Use select to read from stdout/stderr without blocking
            readable, _, _ = select.select([self.npu_process.stdout, self.npu_process.stderr], [], [], 0.5)
            
            for stream in readable:
                line = stream.readline()
                if line:
                    line_stripped = line.strip()
                    init_lines.append(line_stripped)
                    
                    # Log significant milestones
                    if any(marker in line_stripped for marker in ["tokenizer init ok", "embed_selector init ok", "axmodel ok"]):
                        logging.info(f"NPU: {line_stripped[:80]}")
                    
                    # Ready marker
                    if "prompt >>" in line_stripped:
                        elapsed = time.time() - start_time
                        logging.info(f"✅ NPU ready! Initialization took {elapsed:.1f}s")
                        self.initialized = True
                        return
        
        # Timeout - check if we got close
        recent = '\n'.join(init_lines[-10:])
        if "axmodel ok" in recent.lower():
            logging.warning(f"Init timeout but saw 'axmodel ok'. Proceeding (init took {init_timeout}s)")
            self.initialized = True
            return
        
        raise RuntimeError(f"NPU initialization timeout after {init_timeout}s. Last output:\n{recent}")
        
    def _detect_executable(self):
        """Detect which Axera executable to use based on platform"""
        # Check for available executables in order of preference
        # NOTE: Use non-API versions for stdin/stdout interaction
        executables = [
            "main_axcl_aarch64",      # ARM64 standard (PREFERRED for stdin/stdout)
            "main_ax650",             # AX650 standard
        ]
        
        for exe in executables:
            exe_path = self.qwen3_dir / exe
            if exe_path.exists():
                logging.info(f"Found executable: {exe_path}")
                return exe_path
        
        logging.error(f"No Axera executable found in {self.qwen3_dir}")
        return None
    
    def _check_tokenizer_available(self):
        """Check if tokenizer service is running on port 12345"""
        try:
            sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            sock.settimeout(2)
            result = sock.connect_ex(('127.0.0.1', 12345))
            sock.close()
            
            if result == 0:
                logging.info("Tokenizer service is available on port 12345")
                return True
            else:
                logging.error("Tokenizer service not listening on port 12345")
                return False
        except Exception as e:
            logging.error(f"Failed to check tokenizer availability: {e}")
            return False
    
    def run_inference(self, prompt, model="qwen3-1.7b"):
        """
        Run inference using persistent NPU process
        
        Args:
            prompt: User's text prompt
            model: Model identifier (currently only qwen3-1.7b supported)
        
        Returns:
            Generated text response or error message
        """
        if not self.initialized:
            return "ERROR: NPU not initialized"
        
        if self.npu_process.poll() is not None:
            return "ERROR: NPU process died unexpectedly"
        
        try:
            # Send prompt to NPU process stdin
            logging.info(f"Sending prompt to NPU: {prompt[:50]}...")
            self.npu_process.stdin.write(f"{prompt}\n")
            self.npu_process.stdin.flush()
            
            # Helper to strip ANSI codes
            import re
            ansi_escape = re.compile(r'\x1B(?:[@-Z\\-_]|\[[0-?]*[ -/]*[@-~])')
            
            # Read response until next "prompt >>" marker
            # The NPU outputs: [I] logs mixed with actual answer text
            # We need to filter OUT the [I]/[N]/[W] lines and keep only the answer
            response_lines = []
            response_timeout = 30  # 30 seconds for generation
            start_time = time.time()
            
            while time.time() - start_time < response_timeout:
                line = self.npu_process.stdout.readline()
                if not line:
                    break
                
                line_clean = ansi_escape.sub('', line.rstrip())
                
                # Stop at next "prompt >>" marker (signals ready for next input)
                if "prompt >>" in line_clean:
                    logging.debug("Found prompt marker, stopping read")
                    break
                
                # Skip empty lines
                if not line_clean.strip():
                    continue
                
                # Skip system log lines - these start with [X] where X is I, N, W, E
                # Example: "[I][                            Init][ 221]: max_token_len : 2047"
                if line_clean.startswith('[') and len(line_clean) > 3 and line_clean[2] == ']':
                    continue
                
                # Skip HTTP/tokenizer logs
                if "127.0.0.1" in line_clean or "POST" in line_clean or "GET" in line_clean:
                    continue
                
                # The rest should be actual model output
                response_lines.append(line_clean)
            
            response = "\n".join(response_lines).strip()
            
            if not response:
                logging.warning("No response captured from NPU")
                return "ERROR: Empty response from NPU"
            
            logging.info(f"NPU response ({len(response)} chars): {response[:100]}...")
            return response
            
        except Exception as e:
            logging.error(f"Inference error: {e}", exc_info=True)
            return f"ERROR: {str(e)}"
    
    def __del__(self):
        """Cleanup: terminate NPU process"""
        if self.npu_process and self.npu_process.poll() is None:
            logging.info("Terminating NPU process")
            self.npu_process.terminate()
            try:
                self.npu_process.wait(timeout=5)
            except:
                self.npu_process.kill()

def main():
    """Main process loop - reads stdin, runs inference, writes stdout"""
    logging.info("Qwen3 NPU process started. Initializing...")
    
    try:
        # Initialize NPU bridge (assumes tokenizer is already running)
        bridge = Qwen3NPUBridge()
        
        logging.info("Ready to process inference requests on stdin")
        
        # Process requests from stdin
        for line in sys.stdin:
            try:
                line = line.strip()
                if not line:
                    continue
                
                logging.info(f"Received request: {line[:100]}")
                request_data = json.loads(line)
                
                # Extract fields (Go sends "model" and "prompt")
                model = request_data.get('model', 'qwen3-1.7b')
                prompt = request_data.get('prompt', '')
                sequence_id = request_data.get('sequence_id', 0)
                
                if not prompt:
                    raise ValueError("Empty prompt received")
                
                # Run inference
                logging.info(f"Running inference for model={model}, prompt_len={len(prompt)}")
                output_text = bridge.run_inference(prompt, model)
                
                # Prepare response
                response_data = {
                    "sequence_id": sequence_id,
                    "output_data": output_text.encode('utf-8').hex(),
                    "error": ""
                }
                
                response_json = json.dumps(response_data)
                print(response_json, flush=True)
                
                logging.info(f"Sent response: {output_text[:100]}")
                
            except json.JSONDecodeError as e:
                logging.error(f"JSON decode error: {e}. Invalid input: '{line}'")
                error_response = json.dumps({
                    "sequence_id": 0,
                    "output_data": "",
                    "error": f"Invalid JSON format: {str(e)}"
                })
                print(error_response, flush=True)
                
            except Exception as e:
                logging.error(f"Inference error: {e}", exc_info=True)
                error_response = json.dumps({
                    "sequence_id": 0,
                    "output_data": "",
                    "error": f"Inference failed: {str(e)}"
                })
                print(error_response, flush=True)
        
        logging.info("Stdin closed, shutting down gracefully")
        
    except Exception as e:
        logging.error(f"Fatal error during initialization: {e}", exc_info=True)
        sys.exit(1)
    finally:
        cleanup_processes()

if __name__ == "__main__":
    main()
