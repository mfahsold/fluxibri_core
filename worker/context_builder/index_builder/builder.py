#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
Universal Index-Builder · v1.2  (FAISS-Fallback solange kein MiniRAG-Graph existiert)
→ baut / erweitert klassischen FAISS-Index, setzt Redis-Flag  «llm:ctx:index_loaded»
"""

from __future__ import annotations
import argparse, itertools, json, logging, os, re
from pathlib import Path
from typing import Iterable, List

import faiss            # type: ignore
import numpy as np      # type: ignore
import pathspec         # type: ignore
import redis            # type: ignore
from sentence_transformers import SentenceTransformer   # type: ignore
from tqdm import tqdm
from transformers import AutoTokenizer                  # optional semchunk

from orchestrator.settings import CFG
from context_builder import INDEX_DIR                   # ← EIN Import genügt

# ───────── optionale Abhängigkeit: semchunk ─────────
try:
    import semchunk
    _SEMCHUNK = True
except ImportError:
    _SEMCHUNK = False

# ───────── Runtime-Konstanten ─────────
EMB_MODEL  = os.getenv("EMB_MODEL", CFG.embedding_model)
DEF_CHUNK  = int(os.getenv("IDX_CHUNK", "300"))
DEF_BATCH  = int(os.getenv("IDX_BATCH", "64"))
REDIS_URL  = os.getenv("REDIS_URL",  CFG.redis_url)

ALLOWED_EXT = (
    ".py .rs .go .kt .swift .java .c .cpp .h "
    ".js .ts .jsx .tsx .html .css .scss "
    ".md .rst .txt .toml .yaml .yml .json"
).split()
HNSW_M, HNSW_EF = 32, 200

LOG = logging.getLogger("ctx.index_builder")
logging.basicConfig(
    level=logging.INFO,
    format="[%(asctime)s] %(levelname)-7s %(name)s: %(message)s",
)

# ───────── Hilfsfunktionen ─────────
def _token_windows(text: str, size: int) -> Iterable[str]:
    toks = re.split(r"(\s+)", text)
    for i in range(0, len(toks), size):
        chunk = "".join(toks[i : i + size]).strip()
        if chunk:
            yield chunk

def _sem_chunks(text: str, size: int) -> List[str]:
    if not _SEMCHUNK:
        return list(_token_windows(text, size))
    try:
        tok = AutoTokenizer.from_pretrained("sentence-transformers/all-MiniLM-L6-v2")
        return semchunk.chunkerify(tok, size).chunk(text)
    except Exception as exc:
        LOG.warning("semchunk-fallback (%s)", exc)
        return list(_token_windows(text, size))

def _ignore_spec(root: Path) -> pathspec.PathSpec:
    globs = ["venv/**", "**/site-packages/**", ".git/**", "**/__pycache__/**"]
    ig = root / ".cbignore"
    if ig.exists():
        globs.extend(ig.read_text().splitlines())
    return pathspec.PathSpec.from_lines("gitwildmatch", globs)

def _collect(root: Path, ignore: pathspec.PathSpec) -> List[Path]:
    return [
        p for p in root.rglob("*")
        if p.suffix.lower() in ALLOWED_EXT and p.is_file()
        and not ignore.match_file(p.relative_to(root))
    ]

def _flush(enc: SentenceTransformer,
           buf_txt: List[str], buf_ids: List[int],
           acc_emb: List[np.ndarray], acc_ids: List[int]) -> None:
    acc_emb.append(
        enc.encode(buf_txt, convert_to_numpy=True,
                   normalize_embeddings=True, show_progress_bar=False)
    )
    acc_ids.extend(buf_ids)

# ───────── Haupt-Routine ─────────
def build_index(root: Path,
                *, chunk: int = DEF_CHUNK,
                batch: int = DEF_BATCH,
                rebuild: bool = False) -> None:
    """Baut FAISS-Index, wenn (noch) kein MiniRAG-Graph vorhanden ist."""
    if (INDEX_DIR / "lightrag.graph").exists():
        LOG.info("MiniRAG-Graph vorhanden – FAISS-Builder übersprungen.")
        return

    INDEX_DIR.mkdir(parents=True, exist_ok=True)
    idx_path, meta_path = INDEX_DIR / "faiss.index", INDEX_DIR / "meta.jsonl"

    if idx_path.exists() and not rebuild:
        index = faiss.read_index(str(idx_path))
        next_id = index.ntotal
        LOG.info("↻  FAISS-Index anhängen (%d Chunks)", next_id)
    else:
        index, next_id = None, 0
        LOG.info("🆕  Neuer FAISS-Index wird erzeugt")

    ignore = _ignore_spec(root)
    files  = _collect(root, ignore)
    if not files:
        LOG.error("Keine passenden Dateien unter %s", root); return

    enc = SentenceTransformer(EMB_MODEL, device="cpu")
    buf_txt: List[str] = []
    buf_ids: List[int] = []
    acc_emb, acc_ids = [], []
    id_gen = itertools.count(start=next_id)

    LOG.info("⚙️  Embedding-Pass (%s)…", EMB_MODEL)
    for fp in tqdm(files, desc="embed", unit="file"):
        try:
            txt = fp.read_text(encoding="utf-8", errors="ignore")
        except Exception as exc:
            LOG.warning("⏭️  %s (%s)", fp, exc); continue
        for chunk_txt in _sem_chunks(txt, chunk):
            cid = next(id_gen); buf_txt.append(chunk_txt); buf_ids.append(cid)
            if len(buf_txt) >= batch:
                _flush(enc, buf_txt, buf_ids, acc_emb, acc_ids)
                buf_txt, buf_ids = [], []

    if buf_txt:
        _flush(enc, buf_txt, buf_ids, acc_emb, acc_ids)

    if not acc_emb:
        LOG.error("Keine Embeddings erzeugt – Abbruch."); return

    vecs = np.vstack(acc_emb)
    if index is None:
        base = faiss.IndexHNSWFlat(vecs.shape[1], HNSW_M)
        base.hnsw.efConstruction = HNSW_EF
        index = faiss.IndexIDMap2(base)
    index.add_with_ids(vecs, np.asarray(acc_ids, dtype=np.int64))
    faiss.write_index(index, str(idx_path))

    with meta_path.open("w" if rebuild else "a", encoding="utf-8") as fh:
        for cid, snippet in zip(acc_ids, buf_txt):
            fh.write(json.dumps({"id": cid, "text": snippet[:512]}, ensure_ascii=False) + "\n")

    LOG.info("✅  FAISS-Index fertig – %d Chunks", index.ntotal)
    try:
        redis.Redis.from_url(REDIS_URL, decode_responses=True)\
              .set("llm:ctx:index_loaded", "1")
    except Exception as exc:
        LOG.warning("Redis-Flag fehlgeschlagen: %s", exc)

# CLI ---------------------------------------------------------
if __name__ == "__main__":
    ap = argparse.ArgumentParser(description="Build FAISS index (fallback)")
    ap.add_argument("root", type=Path)
    ap.add_argument("--chunk", type=int, default=DEF_CHUNK)
    ap.add_argument("--batch", type=int, default=DEF_BATCH)
    ap.add_argument("--rebuild", action="store_true")
    build_index(**vars(ap.parse_args()))
