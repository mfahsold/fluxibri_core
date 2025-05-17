#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
Universal Index-Builder v0.6
---------------------------
* erkennt vorhandenen FAISS-Index und hängt neue Vektoren an
* vermeidet ID-Kollisionen (Offset = index.ntotal)
* `--rebuild` erzwingt vollständigen Neuaufbau
"""
from __future__ import annotations

import argparse, itertools, json, logging, os, re, sys
from pathlib import Path
from typing import Iterable, List

import faiss                          # type: ignore
import numpy as np                    # type: ignore
import pathspec                       # type: ignore
from sentence_transformers import SentenceTransformer  # type: ignore
from tqdm import tqdm

from orchestrator.settings import CFG           # global settings
from . import INDEX_DIR                          # context-index dir

# ───────────────────────── Defaults ─────────────────────────
EMB_MODEL   = os.getenv("EMB_MODEL", CFG.embedding_model)
DEF_CHUNK   = int(os.getenv("IDX_CHUNK", "300"))
DEF_BATCH   = int(os.getenv("IDX_BATCH", "64"))
ALLOWED_EXT = """
    .py .rs .go .kt .swift .java .c .cpp .h
    .js .ts .jsx .tsx .html .css .scss
    .md .rst .txt .toml .yaml .yml .json
""".split()

HNSW_M         = int(os.getenv("HNSW_M", "32"))
HNSW_EF_CONSTR = int(os.getenv("HNSW_EF_CONSTR", "200"))

logging.basicConfig(level=logging.INFO,
    format="[%(asctime)s] %(levelname)-7s %(name)s: %(message)s")
LOG = logging.getLogger("worker.context.index_builder")

# ───────────────────── Helpers ──────────────────────
def _token_windows(text: str, size: int) -> Iterable[str]:
    toks = re.split(r"(\s+)", text)
    for i in range(0, len(toks), size):
        chunk = "".join(toks[i : i + size]).strip()
        if chunk:
            yield chunk

def _build_ignore(root: Path) -> pathspec.PathSpec:
    pats = ["venv/**", "**/site-packages/**", ".git/**", "**/__pycache__/**"]
    ig = root / ".cbignore"
    if ig.exists():
        pats.extend(ig.read_text().splitlines())
    return pathspec.PathSpec.from_lines("gitwildmatch", pats)

def _collect_files(root: Path, ignore: pathspec.PathSpec) -> List[Path]:
    return [p for p in root.rglob("*")
            if p.suffix.lower() in ALLOWED_EXT and p.is_file()
            and not ignore.match_file(p.relative_to(root))]

# ───────────────────── Core ─────────────────────────
def build_index(root: Path,
                chunk_sz: int = DEF_CHUNK,
                batch_sz: int = DEF_BATCH,
                rebuild: bool = False) -> None:
    """Erstellt oder erweitert den FAISS-HNSW-Index."""
    INDEX_DIR.mkdir(parents=True, exist_ok=True)
    idx_file  = INDEX_DIR / "faiss.index"
    meta_file = INDEX_DIR / "meta.jsonl"

    # ---- evtl. vorhandenen Index laden --------------------------
    if idx_file.exists() and not rebuild:
        index = faiss.read_index(str(idx_file))
        next_id = index.ntotal                     # Offset für neue IDs
        LOG.info("↻  Anhängen an bestehenden Index (chunks=%d)", next_id)
    else:
        index = None
        next_id = 0
        LOG.info("🆕 Neuaufbau – alter Index wird überschrieben")

    ignore = _build_ignore(root)
    files  = _collect_files(root, ignore)
    LOG.info("📁  %d Kandidatdateien gefunden", len(files))
    if not files:
        sys.exit("❌ 0 Dateien – Abbruch")

    model = SentenceTransformer(EMB_MODEL, device="cpu")
    buf_txt, buf_ids = [], []
    embs, ids, meta = [], [], {}
    id_gen = itertools.count(start=next_id)

    LOG.info("⚙️  Embedding mit '%s' …", EMB_MODEL)
    for fp in tqdm(files, desc="Embedding", unit="file"):
        try:
            text = fp.read_text(encoding="utf-8", errors="ignore")
        except Exception as exc:
            LOG.warning("⏭️  %s übersprungen (%s)", fp, exc); continue

        for chunk in _token_windows(text, chunk_sz):
            cid = next(id_gen)
            buf_txt.append(chunk); buf_ids.append(cid)
            meta[cid] = {"id": cid, "file": str(fp.relative_to(root))}
            if len(buf_txt) >= batch_sz:
                _flush(model, buf_txt, buf_ids, embs, ids)
                buf_txt, buf_ids = [], []

    if buf_txt:
        _flush(model, buf_txt, buf_ids, embs, ids)

    vecs = np.vstack(embs)
    LOG.info("🔢  Neue Chunks: %d  (dim=%d)", vecs.shape[0], vecs.shape[1])

    # ---- Index schreiben / anhängen -----------------------------
    if index is None:
        base = faiss.IndexHNSWFlat(vecs.shape[1], HNSW_M)
        base.hnsw.efConstruction = HNSW_EF_CONSTR
        index = faiss.IndexIDMap2(base)
    index.add_with_ids(vecs, np.asarray(ids, dtype=np.int64))
    faiss.write_index(index, str(idx_file))

    # ---- Meta-Datei anhängen / neu schreiben --------------------
    mode = "w" if rebuild else "a"         
    with meta_file.open(mode, encoding="utf-8") as fh:
        for cid in ids:
            fh.write(json.dumps(meta[cid], ensure_ascii=False) + "\n")

    LOG.info("✅  Index jetzt gesamt: %d Chunks → %s", index.ntotal, INDEX_DIR)

def _flush(model: SentenceTransformer,
           texts: List[str],
           ids_buf: List[int],
           embs_acc: List[np.ndarray],
           ids_acc: List[int]) -> None:
    embs_acc.append(
        model.encode(texts,
                     convert_to_numpy=True,
                     normalize_embeddings=True,
                     show_progress_bar=False)
    )
    ids_acc.extend(ids_buf)

# ────────────────── CLI ──────────────────
def _cli() -> None:
    ap = argparse.ArgumentParser(description="Baue oder erweitere Kontext-Index")
    ap.add_argument("root", type=Path, help="Projekt-Root")
    ap.add_argument("--chunk", type=int, default=DEF_CHUNK,
                    help="Tokens pro Chunk (Default 300)")
    ap.add_argument("--batch", type=int, default=DEF_BATCH,
                    help="Embedding-Batch (Default 64)")
    ap.add_argument("--rebuild", action="store_true",
                    help="Vorhandenen Index verwerfen und neu bauen")
    args = ap.parse_args()
    build_index(args.root.resolve(), args.chunk, args.batch, args.rebuild)

if __name__ == "__main__":
    _cli()
