#!/usr/bin/env python3
"""Set up the Fluxibri Voice Python environment inside this checkout.

The voice runtime lives in voice/; its virtualenv is an artifact at
voice/.venv. The active chain needs no model package — only the optional local
Parakeet ASR worker needs MLX dependencies, and the optional local CPU turn
detector needs ``onnxruntime``. This command is deliberately explicit: it
creates the environment and installs the local packages, never downloads model
weights, and never touches ~/.fluxibri/powergate.env.
"""
from __future__ import annotations

import argparse
import json
import shutil
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
VOICE = REPO / "voice"
VENV = VOICE / ".venv"
PYTHON = VENV / "bin" / "python"

WORKER_DEPS = ["numpy>=1.26", "parakeet-mlx>=0.3", "trafilatura>=2", "pytest>=8"]
TURN_DETECTOR_DEPS = ["onnxruntime==1.20.1"]


def run(command, dry=False):
    print("$ " + " ".join(str(part) for part in command))
    if dry:
        return 0
    return subprocess.call([str(part) for part in command])


def _pip_install_command(python_path: Path, packages: list[str]) -> list:
    if shutil.which("uv"):
        return ["uv", "pip", "install", "--python", str(python_path), *packages]
    return [python_path, "-m", "pip", "install", *packages]


def verify_turn_models(
    *,
    backend: str = "all",
    model_dir: str = "",
) -> int:
    """Verify operator-staged offline turn-detector weights without downloading."""
    if str(REPO) not in sys.path:
        sys.path.insert(0, str(REPO))
    from voice.turn_worker_process import (
        ModelVerificationError,
        SUPPORTED_BACKENDS,
        verify_turn_model_dir,
    )

    targets = SUPPORTED_BACKENDS if backend == "all" else (backend,)
    if model_dir and len(targets) > 1:
        print(
            "Specify --turn-backend (smart_turn_v3 or atd_nano) when passing --turn-model-dir.",
            file=sys.stderr,
        )
        return 2

    all_ok = True
    results = []
    for item in targets:
        try:
            info = verify_turn_model_dir(model_dir, item)
            results.append({
                "backend": item,
                "ok": True,
                "onnx_name": info["onnx_name"],
                "onnx_bytes": info["onnx_bytes"],
                "onnx_sha256": info["onnx_sha256"],
                "manifest": info["manifest"],
            })
        except ModelVerificationError as error:
            all_ok = False
            results.append({
                "backend": item,
                "ok": False,
                "code": error.code,
                "error": str(error),
            })
    print(json.dumps({"ok": all_ok, "models": results}, indent=2))
    return 0 if all_ok else 1


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--force", action="store_true",
                        help="reinstall the local package even if it imports")
    parser.add_argument(
        "--with-turn-detector",
        action="store_true",
        help="idempotently install pinned CPU onnxruntime into voice/.venv (no weights downloaded)",
    )
    parser.add_argument(
        "--verify-turn-models",
        action="store_true",
        help="verify offline-staged turn-detector ONNX weights and SHA-256 manifests without modifying the venv",
    )
    parser.add_argument(
        "--turn-backend",
        choices=("all", "smart_turn_v3", "atd_nano"),
        default="all",
        help="backend to check with --verify-turn-models (default: all)",
    )
    parser.add_argument(
        "--turn-model-dir",
        default="",
        help="optional override directory for --verify-turn-models",
    )
    args = parser.parse_args(argv)

    if args.verify_turn_models:
        return verify_turn_models(backend=args.turn_backend, model_dir=args.turn_model_dir)

    if not PYTHON.exists():
        if shutil.which("uv"):
            command = ["uv", "venv", str(VENV), "--python", "3.12"]
        else:
            for minor in (13, 12, 11, 10):
                executable = shutil.which("python3.%d" % minor)
                if executable:
                    command = [executable, "-m", "venv", str(VENV)]
                    break
            else:
                print("Python 3.10+ is required; install uv or python3.12.", file=sys.stderr)
                return 1
        if run(command, args.dry_run):
            return 1

    # The active chain itself is standard-library Python. The local Parakeet
    # worker is optional: Pi ASR is a supported path and must not require MLX.
    # Install the old MLX runtime only for the local ear, and never install
    # Haru or its end-to-end model.
    if args.force or args.dry_run:
        needs_install = True
    else:
        probe = subprocess.run(
            [str(PYTHON), "-c", "import numpy, parakeet_mlx, trafilatura"],
            cwd=str(REPO), capture_output=True)
        needs_install = probe.returncode != 0
    if needs_install:
        if run(_pip_install_command(PYTHON, WORKER_DEPS), args.dry_run):
            return 1

    if args.with_turn_detector:
        if args.force or args.dry_run:
            needs_turn = True
        else:
            turn_probe = subprocess.run(
                [str(PYTHON), "-c", "import onnxruntime"],
                cwd=str(REPO), capture_output=True)
            needs_turn = turn_probe.returncode != 0
        if needs_turn:
            if run(_pip_install_command(PYTHON, TURN_DETECTOR_DEPS), args.dry_run):
                return 1
        print(
            "Turn-detector CPU runtime is prepared. Stage weights offline under "
            "~/.fluxibri/models/turn/<backend>/ with sha256.json or SHA256SUMS "
            "and run --verify-turn-models."
        )

    print("The Voice environment is prepared. Voice also needs a configured speech synthesis worker.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
