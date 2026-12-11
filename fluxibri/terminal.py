"""Use the installed Pi terminal components for text entry and clipboard access."""

import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

from .config import repo_root


def _helper(action):
    pi = shutil.which(os.environ.get("FLUXIBRI_PI_BIN", "pi"))
    node = shutil.which("node")
    if not pi or not node:
        return []
    return [node, "--experimental-import-meta-resolve",
            str(repo_root() / "harness" / "pi" / "terminal.mjs"), pi, action]


def read_text(prompt):
    """Keep normal line input for pipes and systems without the Pi editor."""
    command = _helper("compose") if sys.stdin.isatty() and sys.stdout.isatty() else []
    if command:
        with tempfile.TemporaryDirectory(prefix="fluxibri-input-") as directory:
            path = Path(directory) / "input"
            try:
                status = subprocess.run([*command, prompt.rstrip(), str(path)],
                                        stderr=subprocess.DEVNULL).returncode
                if status == 0:
                    return path.read_text(encoding="utf-8")
                if status == 130:
                    raise KeyboardInterrupt
                if status == 3:
                    raise EOFError
            except OSError:
                pass
    return input(prompt)


def copy_text(text):
    command = _helper("copy")
    if not command:
        return False
    try:
        result = subprocess.run(command, input=text, text=True, timeout=15,
                                stderr=subprocess.DEVNULL)
        return result.returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def show_copy_status(text):
    if copy_text(text):
        print("In die Zwischenablage kopiert.")
    else:
        print("Zwischenablage nicht erreichbar. Du kannst den Text im Terminal markieren.")
