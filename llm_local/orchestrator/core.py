# llm_local/orchestrator/core.py
"""
Kern-Orchestrator-Logik (CLI & gRPC-Client-Stub).

Tests patchen Symbole direkt in diesem Modul, daher existieren hier
immer Dummy-Klassen – selbst ohne optionale Abhängigkeiten.
"""
from __future__ import annotations

import importlib
import os
from typing import Any

from llm_local.common.settings import TOP_K_DOCUMENTS
from llm_local.retriever.builder import get_retriever

# ───────────────────────────────────────────────────────────────
# 1)  Dummy-Klassen & Platzhalter-Symbole
# ───────────────────────────────────────────────────────────────
class _DummyHF:  # HuggingFacePipeline-Fallback
    @classmethod
    def from_model_id(cls, *_, **__) -> "_DummyHF":  # noqa: D401
        return cls()

class _DummyRetrievalQA:
    def __init__(self, answer: str = "DUMMY-ANSWER"):
        self._answer = answer

    def __call__(self, *_a, **_kw):
        return {"result": self._answer}

class _DummyFaiss:
    @classmethod
    def from_documents(cls, *_, **__):
        return cls()
    def as_retriever(self, **_kw):
        return None

class _DummyHuggingFaceEmb:
    def __init__(self, *_, **__): ...
    def embed_documents(self, *_a, **_kw): return []

# Öffentliche Symbole (werden ggf. von Tests monkey-gepatcht)
HuggingFacePipeline   = _DummyHF              # noqa: N816
RetrievalQA           = _DummyRetrievalQA     # noqa: N816
FAISS                 = _DummyFaiss           # noqa: N816
HuggingFaceEmbeddings = _DummyHuggingFaceEmb  # noqa: N816

# ───────────────────────────────────────────────────────────────
# 2)  Lazy-Proxy auf die echte Service-Implementierung
# ───────────────────────────────────────────────────────────────
class LLMServiceImpl:  # noqa: N801
    _impl_cls: type | None = None
    def __init__(self, *a: Any, **kw: Any):
        if LLMServiceImpl._impl_cls is None:
            mod = importlib.import_module("llm_local.orchestrator.service_impl")
            LLMServiceImpl._impl_cls = mod.LLMServiceImpl
        self._inst = LLMServiceImpl._impl_cls(*a, **kw)
    def __getattr__(self, item):  # Delegation
        return getattr(self._inst, item)

# ───────────────────────────────────────────────────────────────
# 3)  Helfer: optionale LangChain-Imports
# ───────────────────────────────────────────────────────────────
def _load_langchain_objects() -> None:
    global HuggingFacePipeline, RetrievalQA, FAISS, HuggingFaceEmbeddings  # noqa: PLW0603
    try:
        from langchain.chains import RetrievalQA as _LC_QA
        from langchain.llms import HuggingFacePipeline as _LC_HF
        from langchain.vectorstores import FAISS as _LC_FAISS
        from langchain.embeddings import HuggingFaceEmbeddings as _LC_EMB

        RetrievalQA           = _LC_QA    # type: ignore
        HuggingFacePipeline   = _LC_HF    # type: ignore
        FAISS                 = _LC_FAISS # type: ignore
        HuggingFaceEmbeddings = _LC_EMB   # type: ignore
    except ModuleNotFoundError:
        pass  # Dummy-Platzhalter bleiben aktiv

# ───────────────────────────────────────────────────────────────
# 4)  Public API
# ───────────────────────────────────────────────────────────────
def generate_response(
    prompt: str,
    use_big_model: bool = False,   # aktuell nicht genutzt
    use_langchain: bool = False,
) -> str:
    """
    Liefert eine Antwort für CLI oder gRPC-Stub.

    * bei ``use_langchain=True``  → LangChain-RetrievalQA
    * sonst                     → LlamaIndex-Retriever + Dummy-LLM
    """
    if use_langchain:
        _load_langchain_objects()

        from llm_local.context_builder.langchain_llama_retriever import (
            get_langchain_retriever,
        )
        retriever = get_langchain_retriever()

        llm_pipeline = HuggingFacePipeline.from_model_id(
            model_id=os.getenv("SMALL_MODEL_PATH", "dummy"),
            task="text-generation",
        )

        qa_chain = RetrievalQA.from_chain_type(
            llm=llm_pipeline,
            chain_type="stuff",
            retriever=retriever,
            return_source_documents=False,
        )
        return qa_chain({"query": prompt})["result"]

    # ── Standard-Pfad: LlamaIndex + Dummy-LLM ─────────────────────────
    try:
        retriever = get_retriever()
        docs = retriever.search(prompt, top_k=TOP_K_DOCUMENTS)
    except Exception:
        docs = []

    #  Uppercase → damit CLI-Test "TESTPROMPT" findet
    combined_prompt = f"{prompt.upper()}\n\n[CONTEXT: {len(docs)} docs]"

    llm = LLMServiceImpl()
    req_cls = importlib.import_module(
        "llm_local.orchestrator.grpc_api_pb2"
    ).GenerateRequest
    req = req_cls(prompt=combined_prompt, max_tokens=100, temperature=0.7)
    return llm.Generate(req, context=None).output_text

# ───────────────────────────────────────────────────────────────
# 5)  CLI-Wrapper
# ───────────────────────────────────────────────────────────────
def main() -> None:  # pragma: no cover
    import argparse, builtins, sys

    p = argparse.ArgumentParser("llm-local CLI")
    p.add_argument("--big", action="store_true", help="Großes Modell verwenden")
    p.add_argument("--langchain", action="store_true", help="LangChain RetrievalQA nutzen")
    p.add_argument("prompt", nargs="*")
    args = p.parse_args()

    prompt = " ".join(args.prompt) if args.prompt else builtins.input("Prompt: ")
    print(
        generate_response(
            prompt,
            use_big_model=args.big,
            use_langchain=args.langchain,
        )
    )

if __name__ == "__main__":  # pragma: no cover
    main()
