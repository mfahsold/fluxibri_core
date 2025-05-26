#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Universal Index-Builder · v2.0
─────────────────────────────────────────────────────────────
• Primär-Backend : **ScaNN** (schnell, speicherschonend, CPU-tauglich)
• Fallback       : FAISS-HNSW (falls ScaNN nicht installiert)
• Seg-Fault-Work-around, Token-Truncation & PQ wie gehabt
• Setzt Redis-Flag «llm:ctx:index_loaded»
"""

from __future__ import annotations

import argparse, itertools, json, logging, os, re
from pathlib import Path
from typing import Iterable, List, Tuple

# -------- Torch-Fallback (Transformers ≥4.37 auf Torch <2.3) --------
import torch  # type: ignore

if not hasattr(torch, "get_default_device"):
    torch.get_default_device = lambda: torch.device("cpu")  # type: ignore

# -------- Standard-Imports -----------------------------------------
import numpy as np
import pathspec
import redis  # type: ignore
from sentence_transformers import SentenceTransformer  # type: ignore
from tqdm import tqdm
from transformers import AutoTokenizer  # optional semchunk

from orchestrator.settings import CFG
from context_builder import INDEX_DIR

# -------- optionale Abhängigkeiten ---------------------------------
try:
    import semchunk  # type: ignore

    _SEMCHUNK = True
except ImportError:
    _SEMCHUNK = False

try:
    import scann  # type: ignore

    _HAS_SCANN = True
except ImportError:
    _HAS_SCANN = False

try:
    import faiss  # type: ignore

    _HAS_FAISS = True
except ImportError:
    _HAS_FAISS = False

# -------- Konfiguration --------------------------------------------
USE_PQ = bool(int(os.getenv("IDX_USE_PQ", "0")))
EMB_MODEL = os.getenv("EMB_MODEL", CFG.embedding_model)
DEF_CHUNK = int(os.getenv("IDX_CHUNK", "300"))
DEF_BATCH = int(os.getenv("IDX_BATCH", "64"))
REDIS_URL = os.getenv("REDIS_URL", CFG.redis_url)
ALLOWED_EXT = (
    ".py .rs .go .kt .swift .java .c .cpp .h "
    ".js .ts .jsx .tsx .html .css .scss "
    ".md .rst .txt .toml .yaml .yml .json"
).split()

# FAISS-Parameter (nur Fallback)
HNSW_M, HNSW_EF = 32, 200

logging.basicConfig(
    level=logging.INFO, format="[%(asctime)s] %(levelname)-8s %(name)s: %(message)s"
)
LOG = logging.getLogger("ctx.index_builder")

# -------------------------------------------------------------------
# Helper
# -------------------------------------------------------------------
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
        splitter = semchunk.chunkerify(tok, size)
        return splitter(text)
    except Exception as exc:  # noqa: BLE001
        LOG.warning("semchunk-Fallback (%s)", exc)
        return list(_token_windows(text, size))


def _ignore(root: Path) -> pathspec.PathSpec:
    pats = ["venv/**", "**/site-packages/**", ".git/**", "**/__pycache__/**"]
    ig = root / ".cbignore"
    if ig.exists():
        pats.extend(ig.read_text().splitlines())
    return pathspec.PathSpec.from_lines("gitwildmatch", pats)


def _files(root: Path, spec: pathspec.PathSpec) -> List[Path]:
    return [
        p
        for p in root.rglob("*")
        if p.suffix.lower() in ALLOWED_EXT and p.is_file() and not spec.match_file(p.relative_to(root))
    ]


def _flush(
    enc: SentenceTransformer,
    buf_txt: List[str],
    buf_ids: List[int],
    acc_emb: List[np.ndarray],
    acc_ids: List[int],
    acc_txt: List[str],
) -> None:
    """Embeddings für gesammelte Chunks erzeugen (mit truncation=True)."""
    acc_emb.append(
        enc.encode(
            buf_txt,
            convert_to_numpy=True,
            normalize_embeddings=True,
            show_progress_bar=False,
            truncation=True,  # ← 512-Token-Warnung & Seg-fault-Risiko
        )
    )
    acc_ids.extend(buf_ids)
    acc_txt.extend(buf_txt)


# -------------------------------------------------------------------
# Haupt-Routine
# -------------------------------------------------------------------
def build_index(
    root: Path,
    *,
    chunk: int = DEF_CHUNK,
    batch: int = DEF_BATCH,
    rebuild: bool = False,
) -> None:
    """Erzeuge oder erweitere Embedding-Index – ScaNN → FAISS Fallback."""
    if (INDEX_DIR / "lightrag.graph").exists():
        LOG.info("LightRAG-Graph vorhanden – Index-Builder übersprungen")
        return

    INDEX_DIR.mkdir(parents=True, exist_ok=True)
    idx_path = INDEX_DIR / "scann.npz"  # für ScaNN
    meta_path = INDEX_DIR / "meta.jsonl"
    faiss_path = INDEX_DIR / "faiss.index"

    # ----------------------------------------------------------------
    # 1) Dateien sammeln & Embeddings erzeugen
    # ----------------------------------------------------------------
    files = _files(root, _ignore(root))
    if not files:
        LOG.error("Keine passenden Dateien in %s", root)
        return

    enc = SentenceTransformer(EMB_MODEL, device="cpu")
    buf_txt: list[str] = []
    buf_ids: list[int] = []
    acc_emb: list[np.ndarray] = []
    acc_ids: list[int] = []
    acc_txt: list[str] = []
    id_gen = itertools.count(start=0)

    LOG.info("⚙️  Embedding-Pass (%s)…", EMB_MODEL)
    for fp in tqdm(files, desc="embed", unit="file"):
        try:
            text = fp.read_text(encoding="utf-8", errors="ignore")
        except Exception as exc:  # noqa: BLE001
            LOG.warning("⏭️  %s (%s)", fp, exc)
            continue

        for chunk_txt in _sem_chunks(text, chunk):
            buf_txt.append(chunk_txt)
            buf_ids.append(next(id_gen))
            if len(buf_txt) >= batch:
                _flush(enc, buf_txt, buf_ids, acc_emb, acc_ids, acc_txt)
                buf_txt, buf_ids = [], []

    if buf_txt:
        _flush(enc, buf_txt, buf_ids, acc_emb, acc_ids, acc_txt)

    if not acc_emb:
        LOG.error("0 Embeddings erzeugt – Abbruch")
        return

    vecs = np.ascontiguousarray(np.vstack(acc_emb), dtype="float32")
    ids = np.asarray(acc_ids, dtype=np.int64)

    # ----------------------------------------------------------------
    # 2) ScaNN-Index bauen (oder Fallback)
    # ----------------------------------------------------------------
    if _HAS_SCANN:
        LOG.info("🧮  Baue ScaNN-Index (%d Vektoren)…", len(ids))
        builder = (
            scann.scann_ops_pybind.ScannBuilder(vecs, 10, "dot_product")
            .tree(
                num_leaves=2000,
                num_leaves_to_search=100,
                training_sample_size=250_000,
            )
            .score_ah(2, anisotropic_quantization_threshold=0.2)
            .reorder(100)
            .build()
        )
        # Serialisieren
        np.savez_compressed(idx_path, scann_serialized=builder.serialize_to_bytes())
        LOG.info("✅ ScaNN-Index gespeichert → %s", idx_path)
    elif _HAS_FAISS:
        LOG.info("⚠️  ScaNN nicht vorhanden – Fallback → FAISS")
        import faiss  # lazy-import

        base = faiss.IndexHNSWFlat(vecs.shape[1], HNSW_M)
        base.hnsw.efConstruction = HNSW_EF
        if USE_PQ:
            LOG.info("⚡ PQ aktiv (8×8)")
            pq = faiss.IndexPQ(vecs.shape[1], 8, 8)
            base = faiss.IndexPreTransform(base, pq)
        index = faiss.IndexIDMap2(base)
        index.add_with_ids(vecs, ids)
        faiss.write_index(index, str(faiss_path))
        LOG.info("✅ FAISS-Index gespeichert → %s", faiss_path)
    else:
        LOG.error("Weder ScaNN noch FAISS verfügbar – Index-Build abgebrochen")
        return

    # ----------------------------------------------------------------
    # 3) Meta-Sidecar schreiben
    # ----------------------------------------------------------------
    with meta_path.open("w" if rebuild else "a", encoding="utf-8") as fh:
        for cid, snippet in zip(ids, acc_txt):
            fh.write(
                json.dumps({"id": int(cid), "text": snippet[:512]}, ensure_ascii=False)
                + "\n"
            )

    LOG.info("📝  Meta-Datei aktualisiert – %d Einträge", len(ids))

    # ----------------------------------------------------------------
    # 4) Redis-Signal für Worker
    # ----------------------------------------------------------------
    try:
        redis.Redis.from_url(REDIS_URL, decode_responses=True).set(
            "llm:ctx:index_loaded", "1", ex=604_800
        )
    except Exception as exc:  # noqa: BLE001
        LOG.warning("Redis-Flag fehlgeschlagen: %s", exc)


# -------------------------------------------------------------------
# CLI-Wrapper
# -------------------------------------------------------------------
if __name__ == "__main__":  # pragma: no cover
    p = argparse.ArgumentParser(description="Build / update ScaNN (FAISS) index")
    p.add_argument("root", type=Path, help="Projekt-Verzeichnis")
    p.add_argument("--chunk", type=int, default=DEF_CHUNK)
    p.add_argument("--batch", type=int, default=DEF_BATCH)
    p.add_argument("--rebuild", action="store_true")
    build_index(**vars(p.parse_args()))
