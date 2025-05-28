#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
cb-CLI ░░  (re)Build Index ⟷ Dry-Run Retrieval/Komp. aus der Shell
"""
from __future__ import annotations
import argparse, textwrap, sys
from pathlib import Path

from context_builder.index_builder.auto import build_index_auto
from context_builder.pipeline           import build_context


def _run() -> None:
    ap = argparse.ArgumentParser(prog="cb", description="Context-Builder CLI")
    sp = ap.add_subparsers(dest="cmd", required=True)

    p_idx = sp.add_parser("index", help="(re)build index")
    p_idx.add_argument("path", type=Path, help="Datei oder Verzeichnis")
    p_idx.add_argument("--rebuild", action="store_true")

    p_qry = sp.add_parser("query", help="dry-run retrieval+compression")
    p_qry.add_argument("prompt", nargs="+", help="freie Frage")

    args = ap.parse_args()

    if args.cmd == "index":
        build_index_auto([args.path.resolve()], rebuild=args.rebuild)
    else:
        ctx = build_context(" ".join(args.prompt))
        print(textwrap.indent(ctx, prefix="> "))

# setuptools-Entry-Point
main = _run
if __name__ == "__main__":             # pragma: no cover
    sys.exit(_run())