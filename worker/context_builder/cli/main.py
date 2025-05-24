"""
cb CLI ░░  Build index & dry-run retrieval/compression from shell
"""
import argparse, textwrap, json
from pathlib import Path
from context_builder.indexer.minirag_indexer import build_index
from context_builder.pipeline import build_context

ap = argparse.ArgumentParser()
sp = ap.add_subparsers(dest="cmd", required=True)
idx = sp.add_parser("index"); idx.add_argument("path", type=Path)
qry = sp.add_parser("query"); qry.add_argument("prompt", nargs="+")
args = ap.parse_args()

if args.cmd == "index":
    build_index([args.path], rebuild=True)
else:
    prompt = " ".join(args.prompt)
    ctx = build_context(prompt)
    print(textwrap.indent(ctx, prefix="> "))
