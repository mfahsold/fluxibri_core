#!/usr/bin/env python3
"""
Axera NPU inference bridge
--------------------------

This helper process connects the Go axera-worker gRPC server to the StackFlow /
Axera executables that run Qwen3 models on the AX630C NPU. Requests arrive over
stdin (JSON), the script streams prompts to the Axera binary, and responses are
returned as hex-encoded JSON packets on stdout.

Environment variables (see docs/how-to/deploy/Axera_NPU_Model_Onboarding.md):
  AXERA_MODEL_DIR                Base directory that contains axmodel/, tokenizer/, weights/
  AXERA_AXMODEL_DIR              Override for axmodel directory (defaults to ${AXERA_MODEL_DIR}/axmodel)
  AXERA_WEIGHTS_DIR              Override for weights directory
  AXERA_TOKENIZER_PATH           Override for tokenizer directory
  AXERA_TOKENIZER_SCRIPT         tokenizer executable (default: ${AXERA_TOKENIZER_PATH}/qwen3_tokenizer_uid.py)
  AXERA_TEMPLATE_PATTERN         Pattern for qwen3_p128_l%d_together.axmodel
    AXERA_AXMODEL_NUM              Number of axmodel shards (default: 28 for Qwen3-1.7B)
  AXERA_POST_AXMODEL             Path to qwen3_post.axmodel
  AXERA_EMBED_FILE               Path to embed_tokens weight file
    AXERA_TOKENS_EMBED_NUM         Vocabulary size (defaults to Qwen3-0.6B/1.7B value 151936)
    AXERA_TOKENS_EMBED_SIZE        Embedding dimension; auto-detected from weight file when unset
    AXERA_EMBED_DTYPE_BYTES        Bytes per embedding value (default: 2 for bfloat16)
  AXERA_EXECUTABLE               Full path to Axera runtime binary (overrides detection)
  AXERA_EXECUTABLE_DIR           Directory to search for runtime binaries
  AXERA_EXECUTABLE_CANDIDATES    Comma-separated binary names to try (default includes main_axcl_aarch64)
  AXERA_LIBRARY_PATHS            Colon-separated LD_LIBRARY_PATH additions (Axera SDK libs)
  AXERA_TOKENIZER_HOST/PORT      Where the tokenizer HTTP service should listen (default 127.0.0.1:12345)
  AXERA_TOKENIZER_URL            Override for tokenizer URL (default derived from host/port)
  AXERA_AUTOSTART_TOKENIZER      When true, start qwen3_tokenizer_uid.py inline
  AXERA_TOKENIZER_STARTUP_TIMEOUT Seconds to wait for tokenizer readiness (default: 20)
  AXERA_INIT_TIMEOUT_SECONDS     Max seconds to wait for NPU ready prompt (default: 150)
  AXERA_GENERATION_TIMEOUT_SECONDS Response timeout while collecting output (default: 45)
  AXERA_SYSTEM_PROMPT            Custom system prompt passed to runtime
  AXERA_DEVICE_IDS               Comma-separated device ids for the Axera binary (default: 0)
"""

from __future__ import annotations

import json
import logging
import os
import select
import signal
import socket
import subprocess
import sys
import threading
import time
from pathlib import Path
from typing import List, Optional, TextIO

import requests

# ------------------------------------------------------------------------------
# Logging configuration
# ------------------------------------------------------------------------------

logging.basicConfig(
    level=os.getenv("AXERA_LOG_LEVEL", "INFO").upper(),
    stream=sys.stderr,
    format="%(asctime)s - NPU_PROCESS - %(levelname)s - %(message)s",
)


# ------------------------------------------------------------------------------
# Helper utilities
# ------------------------------------------------------------------------------

def env_bool(name: str, default: bool = False) -> bool:
    if name not in os.environ:
        return default
    return os.environ[name].strip().lower() not in {"", "0", "false", "no", "off"}


def env_int(name: str, default: int) -> int:
    value = os.getenv(name)
    if value is None or not value.strip():
        return default
    try:
        return int(value)
    except ValueError:
        logging.warning("Invalid integer for %s=%s (using %d)", name, value, default)
        return default


def env_path(name: str, default: Optional[Path]) -> Optional[Path]:
    value = os.getenv(name)
    if value:
        return Path(value).expanduser()
    return default


# ------------------------------------------------------------------------------
# Filesystem + binary discovery
# ------------------------------------------------------------------------------


class AxeraPaths:
    """Resolves the on-disk layout for Qwen3 Axera artifacts."""

    def __init__(self) -> None:
        default_model_dir = Path(os.getenv("AXERA_MODEL_DEFAULT_DIR", "/models/axera/qwen3-1.7b"))
        self.model_dir = env_path("AXERA_MODEL_DIR", default_model_dir)
        self.axmodel_dir = env_path("AXERA_AXMODEL_DIR", env_path("AXERA_MODEL_PATH", self.model_dir / "axmodel"))
        self.weights_dir = env_path("AXERA_WEIGHTS_DIR", self.model_dir / "weights")
        self.tokenizer_dir = env_path("AXERA_TOKENIZER_PATH", self.model_dir / "tokenizer")
        self.tokenizer_script = env_path(
            "AXERA_TOKENIZER_SCRIPT",
            self.tokenizer_dir / "qwen3_tokenizer_uid.py" if self.tokenizer_dir else None,
        )

        self.template_pattern = os.getenv(
            "AXERA_TEMPLATE_PATTERN",
            str((self.axmodel_dir or Path(".")) / "qwen3_p128_l%d_together.axmodel"),
        )
        self.axmodel_num = env_int("AXERA_AXMODEL_NUM", 28)
        self.post_axmodel = os.getenv(
            "AXERA_POST_AXMODEL",
            str((self.axmodel_dir or Path(".")) / "qwen3_post.axmodel"),
        )
        self.embed_file = os.getenv(
            "AXERA_EMBED_FILE",
            str((self.weights_dir or Path(".")) / "model.embed_tokens.weight.bfloat16.bin"),
        )

        self.executable_override = env_path("AXERA_EXECUTABLE", None)
        self.executable_dir = env_path("AXERA_EXECUTABLE_DIR", self.model_dir)
        raw_candidates = os.getenv(
            "AXERA_EXECUTABLE_CANDIDATES",
            "main_axcl_aarch64,main_ax650,main_api_axcl_aarch64,main_api_ax650",
        )
        self.exec_candidates = [c.strip() for c in raw_candidates.split(",") if c.strip()]

        libs = os.getenv("AXERA_LIBRARY_PATHS", "")
        self.library_paths = [p for p in libs.split(":") if p.strip()]


# ------------------------------------------------------------------------------
# Tokenizer subprocess management
# ------------------------------------------------------------------------------


class TokenizerProcess:
    """Optional helper to spawn qwen3_tokenizer_uid.py inside the worker pod."""

    def __init__(self, script_path: Path, host: str, port: int) -> None:
        if not script_path or not script_path.exists():
            raise FileNotFoundError(f"Tokenizer script not found at {script_path}")

        self.host = host
        self.port = port
        self.process: Optional[subprocess.Popen[str]] = None
        self._threads: List[threading.Thread] = []

        args = [
            "python3",
            str(script_path),
            "--host",
            host,
            "--port",
            str(port),
        ]
        logging.info("Starting tokenizer service via %s", script_path)
        self.process = subprocess.Popen(
            args,
            cwd=str(script_path.parent),
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1,
        )

        for name, stream in (("stdout", self.process.stdout), ("stderr", self.process.stderr)):
            if stream:
                thread = threading.Thread(target=self._log_stream, args=(stream, f"tokenizer {name}"), daemon=True)
                thread.start()
                self._threads.append(thread)

    @staticmethod
    def _log_stream(stream: TextIO, prefix: str) -> None:
        for line in stream:
            logging.info("%s: %s", prefix, line.rstrip())

    def wait_until_ready(self, url: str, timeout: int) -> bool:
        deadline = time.time() + timeout
        while time.time() < deadline:
            if self.process and self.process.poll() is not None:
                raise RuntimeError("Tokenizer exited during startup")
            try:
                resp = requests.get(url, timeout=1)
                if resp.ok:
                    logging.info("Tokenizer ready at %s", url)
                    return True
            except Exception:
                pass
            time.sleep(0.5)
        return False

    def stop(self) -> None:
        if self.process and self.process.poll() is None:
            logging.info("Stopping tokenizer process...")
            self.process.terminate()
            try:
                self.process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.process.kill()


# ------------------------------------------------------------------------------
# Axera runtime bridge
# ------------------------------------------------------------------------------


class Qwen3NPUBridge:
    """Wraps the Axera executable and provides a simple prompt/response API."""

    def __init__(self) -> None:
        self.paths = AxeraPaths()
        self.model_name = os.getenv("AXERA_MODEL_NAME", "qwen3-1.7b")
        self.system_prompt = os.getenv(
            "AXERA_SYSTEM_PROMPT",
            "You are Qwen, created by Alibaba Cloud. You are a helpful assistant.",
        )
        self.tokens_embed_num = os.getenv("AXERA_TOKENS_EMBED_NUM", "151936")
        self.embed_dtype_bytes = env_int("AXERA_EMBED_DTYPE_BYTES", 2)

        tokens_embed_size_env = os.getenv("AXERA_TOKENS_EMBED_SIZE")
        if tokens_embed_size_env:
            self.tokens_embed_size = tokens_embed_size_env
        else:
            self.tokens_embed_size = str(self._infer_embed_size())
        self.devices = os.getenv("AXERA_DEVICE_IDS", "0")
        self.use_mmap = os.getenv("AXERA_USE_MMAP", "1")
        self.live_print = os.getenv("AXERA_LIVE_PRINT", "1")

        self.init_timeout = env_int("AXERA_INIT_TIMEOUT_SECONDS", 150)
        self.tokenizer_timeout = env_int("AXERA_TOKENIZER_STARTUP_TIMEOUT", 20)
        self.response_timeout = env_int("AXERA_GENERATION_TIMEOUT_SECONDS", 45)

        self.tokenizer_host = os.getenv("AXERA_TOKENIZER_HOST", "127.0.0.1")
        self.tokenizer_port = env_int("AXERA_TOKENIZER_PORT", 12345)
        self.tokenizer_url = os.getenv(
            "AXERA_TOKENIZER_URL",
            f"http://{self.tokenizer_host}:{self.tokenizer_port}",
        )

        self.tokenizer_process: Optional[TokenizerProcess] = None
        self.npu_process: Optional[subprocess.Popen[str]] = None
        self.initialized = False

        if env_bool("AXERA_AUTOSTART_TOKENIZER", False):
            try:
                self.tokenizer_process = TokenizerProcess(
                    script_path=self.paths.tokenizer_script, host=self.tokenizer_host, port=self.tokenizer_port
                )
                if not self.tokenizer_process.wait_until_ready(self.tokenizer_url, self.tokenizer_timeout):
                    logging.warning("Tokenizer did not respond within %ss", self.tokenizer_timeout)
            except Exception as exc:
                logging.error("Failed to autostart tokenizer: %s", exc)

        if not self._check_tokenizer_available():
            logging.warning("Tokenizer service not reachable at %s", self.tokenizer_url)

        self.executable = self._detect_executable()
        if not self.executable:
            raise RuntimeError("Unable to locate Axera runtime binary")

        self._start_npu_process()

    def _infer_embed_size(self) -> int:
        """Derive embedding dimension from the weight file size when not explicitly set."""

        fallback = 2048
        embed_file = Path(self.paths.embed_file) if self.paths.embed_file else None

        if not embed_file or not embed_file.exists():
            logging.warning(
                "AXERA_TOKENS_EMBED_SIZE not set and embed file %s missing; falling back to %s",
                embed_file,
                fallback,
            )
            return fallback

        try:
            tokens = int(self.tokens_embed_num)
            if tokens <= 0:
                raise ValueError("tokens_embed_num must be positive")

            dtype_bytes = max(self.embed_dtype_bytes, 1)
            file_size = embed_file.stat().st_size
            numerator = file_size
            denominator = tokens * dtype_bytes
            if denominator == 0:
                raise ValueError("invalid denominator while inferring embed size")

            embed_size, remainder = divmod(numerator, denominator)
            if embed_size <= 0 or remainder != 0:
                raise ValueError(
                    f"embed file size {file_size} not divisible by tokens={tokens} * dtype-bytes={dtype_bytes}"
                )

            logging.info(
                "Auto-detected tokens_embed_size=%s from %s (tokens=%s, dtype_bytes=%s)",
                embed_size,
                embed_file,
                tokens,
                dtype_bytes,
            )
            return embed_size
        except Exception as exc:  # pylint: disable=broad-except
            logging.warning(
                "Failed to infer embedding size from %s: %s; falling back to %s",
                embed_file,
                exc,
                fallback,
            )
            return fallback

    # ------------------------------------------------------------------
    # Runtime helpers
    # ------------------------------------------------------------------

    def _check_tokenizer_available(self) -> bool:
        try:
            with socket.create_connection((self.tokenizer_host, self.tokenizer_port), timeout=2):
                logging.info("Tokenizer available on %s:%s", self.tokenizer_host, self.tokenizer_port)
                return True
        except OSError:
            return False

    def _detect_executable(self) -> Optional[Path]:
        if self.paths.executable_override and self.paths.executable_override.exists():
            logging.info("Using explicit executable: %s", self.paths.executable_override)
            return self.paths.executable_override

        search_dirs = [self.paths.executable_dir]
        if self.paths.executable_dir:
            search_dirs.append(self.paths.executable_dir / "bin")

        for directory in search_dirs:
            if not directory:
                continue
            for candidate in self.paths.exec_candidates:
                match = directory / candidate
                if match.exists():
                    logging.info("Found Axera executable: %s", match)
                    return match
        return None

    def _start_npu_process(self) -> None:
        args = [
            str(self.executable),
            "--system_prompt",
            self.system_prompt,
            "--template_filename_axmodel",
            self.paths.template_pattern,
            "--axmodel_num",
            str(self.paths.axmodel_num),
            "--url_tokenizer_model",
            self.tokenizer_url,
            "--filename_post_axmodel",
            self.paths.post_axmodel,
            "--filename_tokens_embed",
            self.paths.embed_file,
            "--tokens_embed_num",
            self.tokens_embed_num,
            "--tokens_embed_size",
            self.tokens_embed_size,
            "--use_mmap_load_embed",
            self.use_mmap,
            "--live_print",
            self.live_print,
            "--devices",
            self.devices,
        ]

        env = os.environ.copy()
        if self.paths.library_paths:
            ld_path = ":".join(self.paths.library_paths)
            env["LD_LIBRARY_PATH"] = (
                ld_path + (":" + env["LD_LIBRARY_PATH"] if env.get("LD_LIBRARY_PATH") else "")
            )
            logging.info("Added Axera library paths to LD_LIBRARY_PATH: %s", ld_path)

        logging.info("Launching Axera runtime: %s", args)
        self.npu_process = subprocess.Popen(
            args,
            cwd=str(self.paths.model_dir or Path(".")),
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1,
            env=env,
        )

        start_time = time.time()
        buffered_logs: List[str] = []

        stdout = self.npu_process.stdout
        stderr = self.npu_process.stderr

        if not stdout or not stderr:
            raise RuntimeError("Failed to attach stdout/stderr to Axera runtime")

        while time.time() - start_time < self.init_timeout:
            if self.npu_process.poll() is not None:
                raise RuntimeError(
                    "Axera process exited during init. Recent output:\n" + "\n".join(buffered_logs[-20:])
                )

            readable, _, _ = select.select([stdout, stderr], [], [], 0.5)
            for stream in readable:
                line = stream.readline()
                if not line:
                    continue
                line_clean = line.strip()
                buffered_logs.append(line_clean)
                if len(buffered_logs) > 200:
                    buffered_logs.pop(0)

                if any(marker in line_clean.lower() for marker in ("tokenizer init ok", "embed_selector", "axmodel ok")):
                    logging.info("Axera runtime: %s", line_clean)
                if "prompt >>" in line_clean:
                    elapsed = time.time() - start_time
                    logging.info("Axera runtime ready in %.1fs", elapsed)
                    self.initialized = True
                    return

        raise RuntimeError(
            f"Axera runtime failed to become ready within {self.init_timeout}s. "
            f"Last output:\n{os.linesep.join(buffered_logs[-20:])}"
        )

    # ------------------------------------------------------------------
    # Public API
    # ------------------------------------------------------------------

    def run_inference(self, prompt: str, sequence_id: int = 0) -> str:
        if not self.initialized or not self.npu_process or not self.npu_process.stdin or not self.npu_process.stdout:
            raise RuntimeError("Axera runtime not initialized")

        logging.info("Sending prompt (%d chars) to Axera runtime", len(prompt))
        self.npu_process.stdin.write(f"{prompt}\n")
        self.npu_process.stdin.flush()

        ansi_escape = "\x1B"
        response_lines: List[str] = []
        start_time = time.time()

        stdout = self.npu_process.stdout
        while time.time() - start_time < self.response_timeout:
            line = stdout.readline()
            if not line:
                break

            line_stripped = line.rstrip()

            if "prompt >>" in line_stripped:
                logging.debug("Received prompt sentinel, finishing read")
                break

            if not line_stripped:
                continue

            if line_stripped.startswith("[") and "]" in line_stripped[:5]:
                # Drop Axera runtime log lines ([I], [N], etc.)
                continue

            if "http://" in line_stripped or "127.0.0.1" in line_stripped:
                continue

            # Remove ANSI escape codes
            while ansi_escape in line_stripped:
                start = line_stripped.find(ansi_escape)
                end = start + 1
                while end < len(line_stripped) and not line_stripped[end].isalpha():
                    end += 1
                line_stripped = line_stripped[:start] + line_stripped[end:]

            response_lines.append(line_stripped)

        response = "\n".join(response_lines).strip()
        if not response:
            raise RuntimeError("Empty response from Axera runtime")

        logging.info("Axera response (%d chars)", len(response))
        return response

    def close(self) -> None:
        if self.npu_process and self.npu_process.poll() is None:
            logging.info("Stopping Axera runtime...")
            self.npu_process.terminate()
            try:
                self.npu_process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.npu_process.kill()
        if self.tokenizer_process:
            self.tokenizer_process.stop()


# ------------------------------------------------------------------------------
# Main loop
# ------------------------------------------------------------------------------

BRIDGE: Optional[Qwen3NPUBridge] = None


def cleanup_processes() -> None:
    global BRIDGE
    if BRIDGE:
        BRIDGE.close()
        BRIDGE = None


def signal_handler(signum, _frame) -> None:  # type: ignore[override]
    logging.info("Received signal %s - shutting down", signum)
    cleanup_processes()
    sys.exit(0)


signal.signal(signal.SIGTERM, signal_handler)
signal.signal(signal.SIGINT, signal_handler)


def main() -> None:
    global BRIDGE
    logging.info("Starting Axera NPU bridge process...")
    try:
        BRIDGE = Qwen3NPUBridge()
    except Exception as exc:
        logging.error("Failed to initialize Axera bridge: %s", exc, exc_info=True)
        sys.exit(1)

    logging.info("Ready to process inference requests via stdin.")
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        logging.debug("Received request: %s", line[:150])
        try:
            payload = json.loads(line)
            prompt = payload.get("prompt", "")
            sequence_id = payload.get("sequence_id", 0)
            if not prompt:
                raise ValueError("Empty prompt")

            output_text = BRIDGE.run_inference(prompt, sequence_id)
            response = {
                "sequence_id": sequence_id,
                "output_data": output_text.encode("utf-8").hex(),
                "error": "",
            }
        except Exception as exc:
            logging.error("Inference error: %s", exc, exc_info=True)
            response = {
                "sequence_id": payload.get("sequence_id", 0) if "payload" in locals() else 0,
                "output_data": "",
                "error": f"Inference failed: {exc}",
            }

        print(json.dumps(response), flush=True)

    logging.info("Stdin closed, cleaning up.")
    cleanup_processes()


if __name__ == "__main__":
    main()
