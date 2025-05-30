# scripts/build_faiss_index.py
from pathlib import Path, PurePath
from llm_local.context_builder.faiss_retriever import Retriever

txt_dir = Path("data/docs")  # beliebiges lokales Verzeichnis
texts = [p.read_text() for p in txt_dir.glob("*.txt")]
Retriever().add(texts)
print(f"✓ indexed {len(texts)} documents")
