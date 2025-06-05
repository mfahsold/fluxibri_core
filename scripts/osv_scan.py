#!/usr/bin/env python
"""Run osv-scanner with the repo config."""
import shutil
import subprocess
import sys
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parents[1]
CONFIG = BASE_DIR / ".osv-scanner.toml"
OUTPUT = BASE_DIR / "osv-report.json"


def main() -> None:
    """Run ``osv-scanner`` and write the JSON report to ``OUTPUT``."""
    osv_bin = shutil.which("osv-scanner")
    if not osv_bin:
        print(

            "❌ osv-scanner not found. Install via 'brew install osv-scanner'"
            " or 'go install github.com/google/osv-scanner/cmd/osv-scanner@v1.9.2'.",

            file=sys.stderr,
        )
        sys.exit(1)

    cmd = [
        osv_bin,
        "--format=json",
        f"--config={CONFIG}",
        "--recursive",
        str(BASE_DIR),
    ]
    with open(OUTPUT, "w", encoding="utf-8") as fh:
        subprocess.check_call(cmd, stdout=fh)
    print(f"✓ osv-scanner report written to {OUTPUT}")


if __name__ == "__main__":
    main()
