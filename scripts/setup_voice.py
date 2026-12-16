#!/usr/bin/env python3
"""Set up the Fluxibri Voice Python environment inside this checkout.

The voice runtime lives in voice/; its virtualenv is an artifact at
voice/.venv. The active chain needs no model package — only the optional local
Parakeet ASR worker needs MLX dependencies. This command is deliberately explicit: it
creates the environment and installs the local packages, but it does not
download a model and it does not touch ~/.fluxibri/powergate.env.
"""
from __future__ import annotations

import argparse
import shutil
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
VOICE = REPO / "voice"
VENV = VOICE / ".venv"
PYTHON = VENV / "bin" / "python"


def run(command, dry=False):
    print("$ " + " ".join(str(part) for part in command))
    if dry:
        return 0
    return subprocess.call([str(part) for part in command])


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--force", action="store_true",
                        help="reinstall the local package even if it imports")
    args = parser.parse_args(argv)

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
    worker_deps = ["numpy>=1.26", "parakeet-mlx>=0.3", "trafilatura>=2",
                   "pytest>=8"]
    if args.force or args.dry_run:
        needs_install = True
    else:
        probe = subprocess.run(
            [str(PYTHON), "-c", "import numpy, parakeet_mlx, trafilatura"],
            cwd=str(REPO), capture_output=True)
        needs_install = probe.returncode != 0
    if needs_install:
        if shutil.which("uv"):
            command = ["uv", "pip", "install", "--python", str(PYTHON), *worker_deps]
        else:
            command = [PYTHON, "-m", "pip", "install", *worker_deps]
        if run(command, args.dry_run):
            return 1
    print("The Voice environment is prepared. Voice also needs a configured speech synthesis worker.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
