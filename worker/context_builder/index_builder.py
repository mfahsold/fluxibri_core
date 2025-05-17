#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
Universal Index-Builder v0.4
---------------------------
* Chunk-, Batch- & Worker-Größen sind CLI-Flags
* .cbignore mit gitwildmatch blendet Packages/venv aus
* MiniLM-Embeddings in Batches   (CPU-freundlich)
* FAISS  IndexIDMap2( IndexHNSWFlat )  → add_with_ids OK
* Meta  als  NDJSON-Stream  (1 Chunk = 1 Zeile)
"""
from __future__ import annotations
import argparse, itertools, json, logging, os, re, sys
from pathlib import Path
from typing import Dict, Iterable, List

import faiss                         # type: ignore
import numpy as np                   # type: ignore
import pathspec                      # type: ignore
from sentence_transformers import SentenceTransformer  # type: ignore
from tqdm import tqdm

from . import INDEX_DIR                                # = .llama_local/.cb_index

# ───────────────────────── Defaults ─────────────────────────
EMB_MODEL   = "sentence-transformers/all-MiniLM-L6-v2"
DEF_CHUNK   = 300
DEF_BATCH   = 64
DEF_WORKERS = os.cpu_count() or 1
ALLOWED_EXT = """
    .py .rs .go .kt .swift .java .c .cpp .h
    .js .ts .jsx .tsx .html .css .scss
    .md .rst .txt .toml .yaml .yml .json
""".split()

HNSW_M         = int(os.getenv("HNSW_M", "32"))
HNSW_EF_CONSTR = int(os.getenv("HNSW_EF_CONSTR", "200"))

logging.basicConfig(level=logging.INFO, format="%(levelname)s %(message)s")
LOG = logging.getLogger("context.index_builder")

# ───────────────────── Helpers ──────────────────────
def _token_windows(text: str, size: int) -> Iterable[str]:
    toks = re.split(r"(\s+)", text)
    for i in range(0, len(toks), size):
        yield "".join(toks[i : i + size]).strip()

def _build_ignore(root: Path) -> pathspec.PathSpec:
    patterns = ["venv/**", "**/site-packages/**", ".git/**", "**/__pycache__/**"]
    ig_file = root / ".cbignore"
    if ig_file.exists():
        patterns.extend(ig_file.read_text().splitlines())
    return pathspec.PathSpec.from_lines("gitwildmatch", patterns)

def _collect_files(root: Path, ignore: pathspec.PathSpec, exts: List[str]) -> List[Path]:
    return [
        p for p in root.rglob("*")
        if p.suffix.lower() in exts and p.is_file() and not ignore.match_file(p.relative_to(root))
    ]

# ───────────────────── Core ─────────────────────────
def build_index(root: Path, chunk_sz: int, batch_sz: int) -> None:
    ignore = _build_ignore(root)
    files  = _collect_files(root, ignore, ALLOWED_EXT)
    LOG.info("Found %d candidate files", len(files))
    if not files:
        sys.exit("❌ 0 files – abort")

    model   = SentenceTransformer(EMB_MODEL, device="cpu")
    ids, meta, embs = [], {}, []
    buf_txt, buf_ids = [], []
    id_gen = itertools.count()

    LOG.info("Embedding with %s …", EMB_MODEL)
    for fp in tqdm(files, desc="Embedding", unit="file"):
        try:
            text = fp.read_text(encoding="utf-8", errors="ignore")
        except Exception as exc:
            LOG.warning("Skip %s (%s)", fp, exc); continue

        for chunk in _token_windows(text, chunk_sz):
            cid = next(id_gen)
            buf_txt.append(chunk); buf_ids.append(cid)
            meta[cid] = {"file": str(fp.relative_to(root)), "text": chunk}

            if len(buf_txt) >= batch_sz:
                embs.append(model.encode(buf_txt, convert_to_numpy=True,
                                         normalize_embeddings=True,
                                         show_progress_bar=False))
                ids.extend(buf_ids)
                buf_txt, buf_ids = [], []

    if buf_txt:                       # Reste
        embs.append(model.encode(buf_txt, convert_to_numpy=True,
                                 normalize_embeddings=True,
                                 show_progress_bar=False))
        ids.extend(buf_ids)

    vecs = np.vstack(embs)
    LOG.info("Total chunks: %d  (dim=%d)", vecs.shape[0], vecs.shape[1])

    base  = faiss.IndexHNSWFlat(vecs.shape[1], HNSW_M)
    base.hnsw.efConstruction = HNSW_EF_CONSTR
    index = faiss.IndexIDMap2(base)                 # ← add_with_ids OK

    index.add_with_ids(vecs, np.asarray(ids, dtype=np.int64))
    INDEX_DIR.mkdir(parents=True, exist_ok=True)
    faiss.write_index(index, str(INDEX_DIR / "faiss.index"))

    with (INDEX_DIR / "meta.jsonl").open("w", encoding="utf-8") as fh:
        for cid in ids:
            fh.write(json.dumps(meta[cid], ensure_ascii=False) + "\n")

    LOG.info("✅  Index ready → %s", INDEX_DIR)

# ────────────────── CLI ──────────────────
def _cli() -> None:
    ap = argparse.ArgumentParser(description="Build context index")
    ap.add_argument("root", type=Path, help="Project root directory")
    ap.add_argument("--chunk",  type=int, default=DEF_CHUNK,  help="Tokens per chunk")
    ap.add_argument("--batch",  type=int, default=DEF_BATCH,  help="Embedding batch size")
    args = ap.parse_args()
    build_index(args.root.resolve(), args.chunk, args.batch)

if __name__ == "__main__":
    _cli()
