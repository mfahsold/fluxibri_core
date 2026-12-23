#!/usr/bin/env python3
"""Loopback OpenAI-compatible worker entry point for Unsloth Core MLX.

This owner script wires the vendor-neutral Fluxibri contract in
``worker_contract.py`` to the Unsloth/MLX adapter in ``unsloth_mlx.py``. The
adapter owns all third-party imports; the contract owns request validation,
SSE/HTTP behavior and structured errors. It runs on 127.0.0.1, serves one
loaded model and never downloads weights at request time.
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import sys
from typing import Optional, Sequence

WORKER_DIR = Path(__file__).resolve().parent
if str(WORKER_DIR) not in sys.path:
    sys.path.insert(0, str(WORKER_DIR))

from worker_contract import (  # noqa: E402,F401 - re-exported for compatibility
    ContextLengthError,
    Completion,
    DEFAULT_HOST,
    DEFAULT_MAX_KV_SIZE,
    DEFAULT_MAX_OUTPUT_TOKENS,
    DEFAULT_MAX_REQUEST_BYTES,
    DEFAULT_MAX_SEQ_LENGTH,
    DEFAULT_MODEL,
    DEFAULT_MODEL_NAME,
    DEFAULT_PORT,
    DEFAULT_PREFILL_STEP_SIZE,
    Handler,
    RequestError,
    StreamUpdate,
    UnsupportedContent,
    WorkerServer,
    normalize_logit_bias,
    normalize_messages,
    normalize_stop,
    normalize_template_kwargs,
    normalize_tools,
    parse_tool_calls,
)
from unsloth_mlx import UnslothEngine  # noqa: E402


def configure_offline_environment():
    """Never let a serving worker download weights or emit telemetry."""
    os.environ.setdefault("HF_HUB_OFFLINE", "1")
    os.environ.setdefault("TRANSFORMERS_OFFLINE", "1")
    os.environ.setdefault("HF_HUB_DISABLE_TELEMETRY", "1")
    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    os.environ.setdefault(
        "UNSLOTH_COMPILE_LOCATION",
        str(Path.home() / ".cache" / "fluxibri" / "unsloth-compiled"),
    )


def parse_args(argv: Optional[Sequence[str]] = None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--host", default=os.environ.get("UNSLOTH_HOST", DEFAULT_HOST))
    parser.add_argument("--port", type=int,
                        default=int(os.environ.get("UNSLOTH_PORT", str(DEFAULT_PORT))))
    parser.add_argument("--model", default=os.environ.get("UNSLOTH_MODEL", DEFAULT_MODEL),
                        help="local model directory or cached MLX/Unsloth repo id")
    parser.add_argument("--model-name", default=os.environ.get("UNSLOTH_MODEL_NAME", DEFAULT_MODEL_NAME),
                        help="OpenAI model alias served by this worker")
    parser.add_argument("--max-seq-length", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_SEQ_LENGTH",
                                                   str(DEFAULT_MAX_SEQ_LENGTH))))
    parser.add_argument("--max-kv-size", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_KV_SIZE",
                                                   os.environ.get("MLX_MAX_KV_SIZE",
                                                                  str(DEFAULT_MAX_KV_SIZE)))))
    parser.add_argument("--prefill-step-size", type=int,
                        default=int(os.environ.get("UNSLOTH_PREFILL_STEP_SIZE",
                                                   os.environ.get("PREFILL_STEP_SIZE",
                                                                  str(DEFAULT_PREFILL_STEP_SIZE)))))
    parser.add_argument("--max-request-bytes", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_REQUEST_BYTES",
                                                   str(DEFAULT_MAX_REQUEST_BYTES))))
    parser.add_argument("--max-output-tokens", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_OUTPUT_TOKENS",
                                                   str(DEFAULT_MAX_OUTPUT_TOKENS))))
    parser.add_argument("--quiet", action="store_true")
    return parser.parse_args(argv)


def main(argv: Optional[Sequence[str]] = None):
    args = parse_args(argv)
    if args.max_seq_length <= 0 or args.max_request_bytes <= 0 or args.max_output_tokens <= 0 \
            or args.max_kv_size <= 0 or args.prefill_step_size <= 0:
        print("limits must be positive", file=sys.stderr)
        return 2
    configure_offline_environment()
    try:
        engine = UnslothEngine(
            args.model, max_seq_length=args.max_seq_length,
            max_kv_size=args.max_kv_size,
            prefill_step_size=args.prefill_step_size,
        )
    except Exception as error:
        print("unsloth-text failed to load model %r: %s: %s"
              % (args.model, type(error).__name__, error), file=sys.stderr)
        return 1
    server = WorkerServer(
        (args.host, args.port), engine, model_name=args.model_name,
        max_request_bytes=args.max_request_bytes,
        max_output_tokens=args.max_output_tokens, quiet=args.quiet,
    )
    print("unsloth-text on http://%s:%d/v1 model=%s alias=%s backend=unsloth-core-mlx"
          % (args.host, args.port, args.model, args.model_name), flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
