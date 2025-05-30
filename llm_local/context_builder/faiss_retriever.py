"""
FAISS-Retriever
===============

*   persistenter In-Memory-/On-Disk-Index  
*   echte SentenceTransformer-Embeddings – fällt bei fehlenden
    Abhängigkeiten automatisch auf einen Mock-Encoder zurück  
*   robuste `query()`-Ausgabe: zuerst gefundene Dokumente,
    dann ggf. Platzhalter („doc_i:“), falls der Index größer
    ist als der dazugehörige Text-Korpus
"""

from __future__ import annotations

from pathlib import Path
from typing import List

import faiss
import numpy as np

MODEL_NAME = "sentence-transformers/all-MiniLM-L6-v2"
INDEX_FILE = Path(__file__).with_suffix(".index")        # foo/faiss_retriever.index

# ---------------------------------------------------------------------------
#  Encoder – mit weichem Fallback, falls sentence-transformers nicht
#  installiert ist (z. B. im CI mit minimalen wheels).
# ---------------------------------------------------------------------------
try:
    from sentence_transformers import SentenceTransformer  # noqa: WPS433

    class _Encoder:  # noqa: D101
        def __init__(self) -> None:
            self.model = SentenceTransformer(MODEL_NAME)

        def encode(self, texts, *, normalize_embeddings: bool):
            return self.model.encode(texts, normalize_embeddings=normalize_embeddings)

except Exception:  # pragma: no cover – nur aktiv, wenn deps fehlen
    class _Encoder:  # noqa: D101
        """Mock-Encoder – generiert deterministische Zufalls-Vektoren."""

        def __init__(self) -> None:
            self._rng = np.random.default_rng(42)

        def encode(self, texts, *, normalize_embeddings: bool):  # noqa: ARG002
            # 384-d Vektoren wie beim echten MiniLM-Encoder
            return self._rng.normal(size=(len(texts), 384)).astype("float32")


# ---------------------------------------------------------------------------
#  Haupt-Klasse
# ---------------------------------------------------------------------------
class Retriever:  # noqa: D101
    def __init__(self) -> None:
        self.encoder = _Encoder()
        self.docs: List[str] = []                     # hält Original-Texte
        if INDEX_FILE.exists():
            self.index = faiss.read_index(str(INDEX_FILE))
            # Begleit-Datei mit den Texten (eine Zeile = ein Doc)
            txt_file = INDEX_FILE.with_suffix(".txt")
            if txt_file.exists():
                self.docs = txt_file.read_text(encoding="utf8").splitlines()
        else:
            # 384-d Cosine-Similarity = inner product on unit-norm vectors
            self.index = faiss.IndexFlatIP(384)

    # ---------------------------------------------------------------------
    #  Dokumente hinzufügen
    # ---------------------------------------------------------------------
    def add(self, texts: List[str]) -> None:
        """Nimmt rohe Texte, encoded sie und persistiert Index & Texte."""
        self.docs.extend(texts)
        vecs = self.encoder.encode(texts, normalize_embeddings=True)
        self.index.add(np.asarray(vecs, dtype="float32"))

        # Persistenz
        faiss.write_index(self.index, str(INDEX_FILE))
        INDEX_FILE.with_suffix(".txt").write_text(
            "\n".join(self.docs), encoding="utf8"
        )

    # ---------------------------------------------------------------------
    #  Ähnlichkeitssuche
    # ---------------------------------------------------------------------
    def query(self, prompt: str, k: int = 3) -> List[str]:
        """
        Liefert bis zu *k* Treffer, sortiert nach Cosine-Score.

        Rückgabe-Format:
            "<Original-Dokument>  |  score=0.843"
            "doc_17: score=0.525"          # falls Text zur ID fehlt
        """
        vec = self.encoder.encode(prompt, normalize_embeddings=True)
        D, I = self.index.search(np.asarray([vec], dtype="float32"), k)

        hits_good, hits_fallback = [], []
        for score, idx in zip(D[0], I[0]):
            if 0 <= idx < len(self.docs):                     # echter Text vorhanden
                hits_good.append(f"{self.docs[idx]}  |  score={score:.3f}")
            else:                                             # sollte selten passieren
                hits_fallback.append(f"doc_{idx}: score={score:.3f}")

        return hits_good + hits_fallback
