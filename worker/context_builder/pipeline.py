from __future__ import annotations
from typing import List
from .retriever import Retriever
from .compressor import compress

_retriever: Retriever | None = None

def _get_retriever() -> Retriever:
    global _retriever
    if _retriever is None:
        _retriever = Retriever()
    return _retriever

def build_context(user_prompt: str) -> str:
    chunks: List[str] = _get_retriever().query(user_prompt)
    summary = compress(chunks)
    return (
        "### Kontext (komprimiert) ###\n"
        f"{summary}\n"
        "### Ende Kontext ###\n\n"
    )
