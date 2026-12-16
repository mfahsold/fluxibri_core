"""Terminal text entry and clipboard access."""

import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

from .config import repo_root
from .ui_strings import t


def saved_text(value):
    """Keep saved paragraphs and tabs while removing terminal controls."""
    return re.sub(r"[\x00-\x08\x0b-\x1f\x7f-\x9f]", "", str(value))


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
    if not text:
        return False
    if sys.platform == "darwin" and not os.environ.get("SSH_CONNECTION"):
        try:
            result = subprocess.run(["/usr/bin/pbcopy"], input=text, encoding="utf-8",
                                    stderr=subprocess.DEVNULL, timeout=3)
            if result.returncode == 0:
                return True
        except (OSError, subprocess.TimeoutExpired):
            pass
    command = _helper("copy")
    if command:
        try:
            return subprocess.run(command, input=text, encoding="utf-8", timeout=15,
                                  stderr=subprocess.DEVNULL).returncode == 0
        except (OSError, subprocess.TimeoutExpired):
            pass
    return False


def show_copy_status(text):
    if copy_text(text):
        print(t("terminal.copied"))
    else:
        print(t("terminal.no_clipboard"))


if __name__ == "__main__":
    # The read-only Pi conversation viewer uses the same clipboard path.
    raise SystemExit(0 if copy_text(sys.stdin.buffer.read().decode("utf-8")) else 1)
