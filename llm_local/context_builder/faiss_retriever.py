# ⬅ Datei komplett ersetzen oder die markierten Zeilen einfügen
from __future__ import annotations
from pathlib import Path
import numpy as np, faiss

MODEL_NAME = "sentence-transformers/all-MiniLM-L6-v2"
INDEX_FILE = Path(__file__).with_suffix(".index")

# ---------------- fallback-toleranter Encoder ------------------------
try:
    from sentence_transformers import SentenceTransformer  # noqa: WPS433
    class _Encoder:
        def __init__(self) -> None:
            self.model = SentenceTransformer(MODEL_NAME)
        def encode(self, x, *, normalize_embeddings: bool):
            return self.model.encode(x, normalize_embeddings=normalize_embeddings)
except Exception:                            # ⇢ Fallback, keine externen Deps
    class _Encoder:                          # noqa: D101
        def encode(self, x, *, normalize_embeddings: bool):  # noqa: ARG002
            rng = np.random.default_rng(42)
            return rng.normal(size=(len(x), 384)).astype("float32")

# ---------------- Retriever -----------------------------------------
class Retriever:  # noqa: D101
    def __init__(self) -> None:
        self.encoder = _Encoder()
        self.docs: list[str] = []                           # ❶ neu
        self.index = (
            faiss.read_index(str(INDEX_FILE))
            if INDEX_FILE.exists()
            else faiss.IndexFlatIP(384)
        )

    def add(self, texts: list[str]) -> None:                # noqa: D401
        self.docs.extend(texts)                             # ❷ neu
        vecs = self.encoder.encode(texts, normalize_embeddings=True)
        self.index.add(np.asarray(vecs, dtype="float32"))
        faiss.write_index(self.index, str(INDEX_FILE))

# llm_local/context_builder/faiss_retriever.py  (nur query() ersetzen)

    def query(self, prompt: str, k: int = 3) -> list[str]:
        """Ähnlichkeits­suche – echte Treffer zuerst."""
        vec = self.encoder.encode(prompt, normalize_embeddings=True)
        D, I = self.index.search(np.asarray([vec], dtype="float32"), k)

        good, bad = [], []
        for score, idx in zip(D[0], I[0]):
            txt = (
                f"{self.docs[idx]}  |  score={score:.3f}"
                if 0 <= idx < len(self.docs)
                else f"doc_{idx}: score={score:.3f}"
            )
            (good if 0 <= idx < len(self.docs) else bad).append(txt)

        return good + bad

