# src/context_builder/cli/main.py
#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
cb-CLI ░░  (Re)Build Index ⟷ Dry-Run Retrieval/Komp. aus der Shell
"""

from __future__ import annotations
import argparse, textwrap, sys
from pathlib import Path

# interne Imports
from context_builder.index_builder.auto import build_index_auto
from context_builder.pipeline           import build_context


def _run() -> None:
    """Einstiegspunkt für das Setuptools-Script `cb`."""
    ap   = argparse.ArgumentParser(prog="cb", description="Context-Builder CLI")
    sp   = ap.add_subparsers(dest="cmd", required=True)

    idx  = sp.add_parser("index",  help="(re)build index")
    idx.add_argument("path", type=Path, help="Datei oder Verzeichnis")
    idx.add_argument("--rebuild", action="store_true")

    qry  = sp.add_parser("query",  help="dry-run retrieval+compression")
    qry.add_argument("prompt", nargs="+", help="freie Frage")

    args = ap.parse_args()

    if args.cmd == "index":
        build_index_auto([args.path.resolve()], rebuild=args.rebuild)
    else:                              # query-Modus
        prompt = " ".join(args.prompt)
        ctx    = build_context(prompt)
        print(textwrap.indent(ctx, prefix="> "))


# ----------------------------------------------------------------------
# ❶ Expose als `main` für Setuptools:
main = _run

# ❷ Direktes Ausführen funktioniert weiter:
if __name__ == "__main__":            # pragma: no cover
    sys.exit(_run())
