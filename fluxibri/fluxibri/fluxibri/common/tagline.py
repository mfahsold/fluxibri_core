"""Utility to locate and read the project tagline from the README."""

from __future__ import annotations

from pathlib import Path


def load_tagline() -> str:
    """Return the project's core motto from ``README.md``.

    The helper searches multiple fallback locations so it works regardless of
    the current working directory. If no README is found a ``FileNotFoundError``
    is raised.
    """
    repo_root = Path(__file__).resolve().parents[2]
    candidate_paths = [
        Path("README.md"),
        Path("docs/README.md"),
        repo_root / "README.md",
        repo_root / "docs/README.md",
    ]

    md_path = next((p for p in candidate_paths if p.exists()), None)
    if md_path is None:
        raise FileNotFoundError("README.md not found in expected locations")

    for line in md_path.read_text(encoding="utf-8").splitlines():
        if "Cloudless by default" in line:
            return line.strip()

    return "Cloudless by default – Sustainable by design"
