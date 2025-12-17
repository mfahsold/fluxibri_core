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
  AXERA_LIBRARY_PATHS            Colon-separated LD_LIBRARY_PATH additions (default: ${AXERA_MODEL_DIR}/lib)
  AXERA_LOG_LEVEL               Python bridge log level (default: INFO)
  AXERA_DIAGNOSTICS             Emit detailed startup diagnostics (default: 0)
  AXERA_DEBUG_SLEEP_SECONDS     Optional sleep before launching runtime (default: 0)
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
import re
import select
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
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

        default_libs = str((self.model_dir or Path("/model")) / "lib")
        libs = os.getenv("AXERA_LIBRARY_PATHS", default_libs)
        self.library_paths = [p for p in libs.split(":") if p.strip()]

    def diagnostic_paths(self) -> dict[str, Optional[Path]]:
        return {
            "model_dir": self.model_dir,
            "axmodel_dir": self.axmodel_dir,
            "weights_dir": self.weights_dir,
            "tokenizer_dir": self.tokenizer_dir,
            "tokenizer_script": self.tokenizer_script,
            "post_axmodel": Path(self.post_axmodel) if self.post_axmodel else None,
            "embed_file": Path(self.embed_file) if self.embed_file else None,
        }

    def axmodel_shard_glob(self) -> str:
        pattern = Path(self.template_pattern).name if self.template_pattern else "*.axmodel"
        if "%" in pattern:
            pattern = re.sub(r"%0?\d*d", "*", pattern)
        return pattern or "*.axmodel"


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
        self.diagnostics_enabled = env_bool("AXERA_DIAGNOSTICS", False)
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

        self.init_timeout = env_int("AXERA_INIT_TIMEOUT_SECONDS", 150)
        self.tokenizer_timeout = env_int("AXERA_TOKENIZER_STARTUP_TIMEOUT", 20)
        self.response_timeout = env_int("AXERA_GENERATION_TIMEOUT_SECONDS", 45)

        self.tokenizer_host = os.getenv("AXERA_TOKENIZER_HOST", "127.0.0.1")
        self.tokenizer_port = env_int("AXERA_TOKENIZER_PORT", 12345)
        self.tokenizer_url = os.getenv(
            "AXERA_TOKENIZER_URL",
            f"http://{self.tokenizer_host}:{self.tokenizer_port}",
        )
        self.tokenizer_uid = ""
        self._log_startup_diagnostics()
        self.runtime_env, self.runtime_ld_path = self._build_runtime_env()

        self.tokenizer_process: Optional[TokenizerProcess] = None
        self.npu_process: Optional[subprocess.Popen[str]] = None
        self.initialized = False

        self.initializer: Optional[AxeraInitializer] = None
        try:
            self.initializer = AxeraInitializer()
            self.initializer.ensure_ready()
        except Exception as exc:  # pylint: disable=broad-except
            if self.initializer and self.initializer.strict:
                raise
            logging.warning("Axera preflight failed (%s); continuing without it", exc)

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
        else:
            self._init_tokenizer_uid()

        self.executable = self._detect_executable()
        if not self.executable:
            raise RuntimeError("Unable to locate Axera runtime binary")
        if self.diagnostics_enabled:
            self._log_ldd(self.runtime_env)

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

    def _log_startup_diagnostics(self) -> None:
        missing = []
        for name, path in self.paths.diagnostic_paths().items():
            if not path:
                missing.append(f"{name}=<unset>")
            elif not path.exists():
                missing.append(f"{name}={path}")

        if missing:
            logging.warning("Axera asset check: missing %s", ", ".join(missing))

        if not self.diagnostics_enabled:
            return

        logging.info("Axera diagnostics: model=%s devices=%s", self.model_name, self.devices)
        logging.info("Tokenizer endpoint: %s", self.tokenizer_url)
        logging.info("AXERA_LIBRARY_PATHS=%s", ":".join(self.paths.library_paths) or "<unset>")
        logging.info("AXERA_EXECUTABLE_DIR=%s", self.paths.executable_dir)

        for name, path in self.paths.diagnostic_paths().items():
            logging.info("Path %s: %s", name, path or "<unset>")

        self._log_axmodel_inventory()
        self._log_tokenizer_inventory()
        self._log_library_inventory()
        self._log_device_inventory()

    def _log_axmodel_inventory(self) -> None:
        axmodel_dir = self.paths.axmodel_dir
        if not axmodel_dir or not axmodel_dir.exists():
            return

        shard_glob = self.paths.axmodel_shard_glob()
        shards = list(axmodel_dir.glob(shard_glob))
        expected = self.paths.axmodel_num
        if len(shards) < expected:
            logging.warning(
                "Axmodel shards: %d found (expected %d). Pattern: %s",
                len(shards),
                expected,
                shard_glob,
            )
        else:
            logging.info("Axmodel shards: %d found (expected %d).", len(shards), expected)

        post_axmodel = Path(self.paths.post_axmodel) if self.paths.post_axmodel else None
        if post_axmodel and not post_axmodel.exists():
            logging.warning("Missing post axmodel: %s", post_axmodel)

    def _log_tokenizer_inventory(self) -> None:
        tokenizer_dir = self.paths.tokenizer_dir
        if not tokenizer_dir or not tokenizer_dir.exists():
            return

        required_dirs = ["qwen3_tokenizer", "qwen2.5_tokenizer"]
        for required in required_dirs:
            candidate = tokenizer_dir / required
            if not candidate.exists():
                logging.warning("Tokenizer assets missing: %s", candidate)

        if self.paths.tokenizer_script and not self.paths.tokenizer_script.exists():
            logging.warning("Tokenizer script missing: %s", self.paths.tokenizer_script)

    def _log_library_inventory(self) -> None:
        if not self.paths.library_paths:
            logging.info("No AXERA_LIBRARY_PATHS configured")
            return

        for path_str in self.paths.library_paths:
            path = Path(path_str)
            if not path.exists() or not path.is_dir():
                logging.warning("Library path missing or not a directory: %s", path)
                continue

            try:
                libs = sorted({p.name for p in path.glob("libax*.so*")})
                if libs:
                    logging.info("Axera libs in %s: %s", path, libs)
            except Exception as exc:
                logging.warning("Failed to inspect %s: %s", path, exc)

    def _log_device_inventory(self) -> None:
        dev_root = Path("/dev")
        if not dev_root.exists():
            logging.warning("Device directory missing: /dev")
            return

        patterns = ("axcl*", "axera*", "npu*", "accel*")
        devices = []
        for pattern in patterns:
            devices.extend(sorted(dev_root.glob(pattern)))

        if devices:
            logging.info(
                "Axera device nodes: %s",
                ", ".join(str(device) for device in devices),
            )
            return

        logging.warning(
            "No Axera device nodes found under /dev (expected axcl*/axera*). "
            "Check privileged mode, /dev hostPath mounts, or device plugin setup."
        )

    def _build_runtime_env(self) -> tuple[dict[str, str], Optional[str]]:
        env = os.environ.copy()
        ld_path = None
        if self.paths.library_paths:
            ld_path = ":".join(self.paths.library_paths)
            env["LD_LIBRARY_PATH"] = (
                ld_path + (":" + env["LD_LIBRARY_PATH"] if env.get("LD_LIBRARY_PATH") else "")
            )
        return env, ld_path

    def _log_ldd(self, env: dict[str, str]) -> None:
        if not self.executable:
            return
        if not shutil.which("ldd"):
            logging.info("ldd not available; skipping shared library check")
            return

        result = subprocess.run(  # noqa: S603
            ["ldd", str(self.executable)],
            capture_output=True,
            text=True,
            env=env,
        )
        if result.returncode != 0:
            logging.warning("ldd failed for %s: %s", self.executable, result.stderr.strip())
            return

        missing = [line.strip() for line in result.stdout.splitlines() if "not found" in line]
        if missing:
            logging.error("Missing shared libraries for %s: %s", self.executable, "; ".join(missing))
        else:
            logging.info("Shared library check (ldd) OK for %s", self.executable)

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

    def _init_tokenizer_uid(self) -> None:
        """Fetch a new UID from the tokenizer service."""
        try:
            resp = requests.get(f"{self.tokenizer_url}/get_uid", timeout=5)
            if resp.ok:
                data = resp.json()
                self.tokenizer_uid = data.get("uid", "")
                logging.info("Obtained tokenizer UID: %s", self.tokenizer_uid)
            else:
                logging.warning("Failed to get UID from tokenizer: %s", resp.text)
        except Exception as exc:
            logging.warning("Error fetching tokenizer UID: %s", exc)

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

    def _ensure_executable(self, path: Path) -> None:
        if path and path.exists():
            try:
                st = os.stat(path)
                os.chmod(path, st.st_mode | 0o111)
                logging.info("Added execute permission to %s", path)
            except Exception as e:
                logging.warning("Failed to chmod %s: %s", path, e)

    def _start_npu_process(self) -> None:
        self._ensure_executable(self.executable)
        args = [
            str(self.executable),
            "--system_prompt",
            self.system_prompt,
            "--template_filename_axmodel",
            self.paths.template_pattern,
            "--axmodel_num",
            str(self.paths.axmodel_num),
            "--url_tokenizer_model",
            f"{self.tokenizer_url}?uid={self.tokenizer_uid}",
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
            "--devices",
            self.devices,
        ]

        env = dict(self.runtime_env)
        if self.runtime_ld_path:
            logging.info("Added Axera library paths to LD_LIBRARY_PATH: %s", self.runtime_ld_path)

        logging.info("Launching Axera runtime: %s", args)
        
        debug_sleep = env_int("AXERA_DEBUG_SLEEP_SECONDS", 0)
        if debug_sleep > 0:
            logging.info("Debug sleep %ss before launch (PID: %s)", debug_sleep, os.getpid())
            time.sleep(debug_sleep)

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
                    f"Axera process exited during init. Exit code: {self.npu_process.poll()}. "
                    f"Recent output:\n" + "\n".join(buffered_logs[-20:])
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
            f"Exit code: {self.npu_process.poll()}. "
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
        if self.initializer:
            self.initializer.stop()


# ------------------------------------------------------------------------------
# Axera preflight (mirrors cmd/axera_gguf_inference AxeraEngine strategies)
# ------------------------------------------------------------------------------


class AxeraInitializer:
    """Best-effort NPU preflight modeled after the standalone AxeraEngine example."""

    def __init__(self) -> None:
        self.enabled = env_bool("AXERA_INIT_PRECHECK", True)
        self.strict = env_bool("AXERA_INIT_PRECHECK_STRICT", False)
        sdk_default = Path(os.getenv("AXERA_SDK_ROOT", "/axera-sdk"))
        self.sdk_root = env_path("AXERA_SDK_ROOT", sdk_default)
        self.include_dir = (self.sdk_root / "include") if self.sdk_root else None
        self.lib_dir = (self.sdk_root / "lib") if self.sdk_root else None
        self.exec_timeout = env_int("AXERA_INIT_EXEC_TIMEOUT", 5)
        self.worker_cmd = env_path("AXERA_USRWORKER_CMD", Path("/usr/bin/axcl/axcl_run_usrworker"))
        self.worker_binary = env_path(
            "AXERA_USRWORKER_BINARY",
            Path("/usr/bin/axcl/usrworker/sample_usrworker"),
        )
        self.worker_wait = env_int("AXERA_USRWORKER_WAIT_SECONDS", 2)
        self.worker_process: Optional[subprocess.Popen[str]] = None

    def ensure_ready(self) -> None:
        if not self.enabled:
            logging.info("Axera preflight disabled via AXERA_INIT_PRECHECK=0")
            return

        if not self._can_compile():
            message = "g++ or Axera SDK headers not available; skipping preflight"
            if self.strict:
                raise RuntimeError(message)
            logging.warning(message)
            return

        strategies = [
            ("worker", self._strategy_worker),
            ("direct", self._strategy_direct),
            ("reset", self._strategy_reset),
        ]

        for name, strategy in strategies:
            try:
                logging.info("Axera preflight: attempting %s strategy", name)
                if strategy():
                    logging.info("Axera preflight %s strategy succeeded", name)
                    return
            except Exception as exc:  # pylint: disable=broad-except
                logging.debug("Axera preflight %s strategy failed: %s", name, exc)

        message = "All Axera preflight strategies failed"
        if self.strict:
            raise RuntimeError(message)
        logging.warning("%s; continuing without preflight", message)

    def stop(self) -> None:
        if self.worker_process and self.worker_process.poll() is None:
            logging.info("Stopping Axera usrworker helper")
            self.worker_process.terminate()
            try:
                self.worker_process.wait(timeout=2)
            except subprocess.TimeoutExpired:
                self.worker_process.kill()

    # ------------------------------------------------------------------
    # Strategies
    # ------------------------------------------------------------------

    def _strategy_worker(self) -> bool:
        if not self.worker_cmd or not self.worker_binary:
            return False
        if not self.worker_cmd.exists() or not self.worker_binary.exists():
            logging.debug(
                "Usrworker binary (%s) or helper (%s) missing", self.worker_binary, self.worker_cmd
            )
            return False

        cmd = [
            str(self.worker_cmd),
            "--usrworker",
            str(self.worker_binary),
        ]
        self.worker_process = subprocess.Popen(  # noqa: S603
            cmd,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            text=True,
        )
        time.sleep(max(self.worker_wait, 1))
        return self._call_npu_init()

    def _strategy_direct(self) -> bool:
        return self._call_npu_init()

    def _strategy_reset(self) -> bool:
        if self._call_npu_reset() != 0:
            return False
        time.sleep(1)
        return self._call_npu_init()

    # ------------------------------------------------------------------
    # Low-level helpers
    # ------------------------------------------------------------------

    def _call_npu_init(self) -> bool:
        code = r"""
#include <cstring>
#include "ax_engine_api.h"
#include "ax_sys_api.h"

int main() {
    AX_S32 sys_ret = AX_SYS_Init();
    if (sys_ret != 0) {
        return sys_ret;
    }

    AX_ENGINE_NPU_ATTR_T attr;
    memset(&attr, 0, sizeof(attr));
    attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;

    AX_S32 ret = AX_ENGINE_Init(&attr);
    AX_ENGINE_Deinit();
    AX_SYS_Deinit();
    return ret;
}
"""
        return self._compile_and_run(code, ["-lax_engine", "-lax_sys"]) == 0

    def _call_npu_reset(self) -> int:
        code = r"""
#include "ax_engine_api.h"
int main() {
    AX_ENGINE_NPUReset();
    return 0;
}
"""
        return self._compile_and_run(code, ["-lax_engine"])

    def _compile_and_run(self, code: str, libs: List[str]) -> int:
        if not self.include_dir or not self.lib_dir:
            return -1

        include_dir = self.include_dir
        lib_dir = self.lib_dir

        with tempfile.NamedTemporaryFile("w", suffix=".cpp", delete=False) as tmp_cpp:
            tmp_cpp.write(code)
            cpp_path = Path(tmp_cpp.name)

        bin_path = cpp_path.with_suffix("")
        compile_cmd = [
            "g++",
            "-std=c++14",
            "-O2",
            "-o",
            str(bin_path),
            str(cpp_path),
            f"-I{include_dir}",
            f"-L{lib_dir}",
            f"-Wl,-rpath,{lib_dir}",
        ] + libs

        try:
            subprocess.run(compile_cmd, capture_output=True, check=True, text=True)  # noqa: S603
        except subprocess.CalledProcessError as exc:
            logging.debug("Axera preflight compile failed: %s", exc.stderr)
            cpp_path.unlink(missing_ok=True)
            bin_path.unlink(missing_ok=True)
            return -1

        env = os.environ.copy()
        existing_ld = env.get("LD_LIBRARY_PATH", "")
        env["LD_LIBRARY_PATH"] = f"{lib_dir}:{existing_ld}" if existing_ld else str(lib_dir)

        try:
            result = subprocess.run(  # noqa: S603
                [str(bin_path)],
                capture_output=True,
                text=True,
                timeout=self.exec_timeout,
                env=env,
            )
            if result.stdout.strip():
                logging.debug("Axera preflight stdout: %s", result.stdout.strip())
            if result.stderr.strip():
                logging.debug("Axera preflight stderr: %s", result.stderr.strip())
            return result.returncode
        except subprocess.SubprocessError as exc:
            logging.debug("Axera preflight helper failed: %s", exc)
            return -1
        finally:
            cpp_path.unlink(missing_ok=True)
            bin_path.unlink(missing_ok=True)

    def _can_compile(self) -> bool:
        if not shutil.which("g++"):
            return False
        if not self.sdk_root or not self.include_dir or not self.lib_dir:
            return False
        return self.include_dir.exists() and self.lib_dir.exists()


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
        logging.info("Entering debug sleep mode (infinity) to allow investigation...")
        while True:
            time.sleep(3600)
        # sys.exit(1)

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
