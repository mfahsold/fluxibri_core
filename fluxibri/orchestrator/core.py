# fluxibri/orchestrator/core.py
"""
Kern-Orchestrator-Logik – wird von CLI **und** gRPC-Stub genutzt.

Alle optionalen Dependencies (LangChain, FAISS, HuggingFace …) werden
lazy geladen; solange sie fehlen, stellen Dummy-Klassen sicher, dass
die Unit-Tests trotzdem Symbols monkeypatchen können.
"""

from __future__ import annotations

import importlib
from typing import Any

from fluxibri.common.settings import Settings
from fluxibri.retriever.builder import get_retriever


def sanitize_text(text: str) -> str:
    return text.replace("{", "").replace("}", "")


# ───────────────────────────────────────────────────────────────
# 1) Dummy-Fallbacks (werden von Tests ggf. überschrieben)
# ───────────────────────────────────────────────────────────────
class _DummyHF:
    """Fallback HuggingFace pipeline used when the real library is missing."""

    @classmethod
    def from_model_id(cls, *_, **__) -> "_DummyHF":
        return cls()


class _DummyRetrievalQA:
    """Simplistic RetrievalQA stub for scenarios without LangChain."""

    def __init__(self, answer: str = "DUMMY-ANSWER"):
        self._answer = answer

    def __call__(self, *_a, **_kw):
        return {"result": self._answer}


class _DummyFaiss:
    """Minimal FAISS stand-in ensuring predictable behavior."""

    @classmethod
    def from_documents(cls, *_, **__):
        return cls()

    def as_retriever(self, **_kw):
        return None


class _DummyEmb:
    """Placeholder embeddings model for test environments."""

    def __init__(self, *_, **__): ...
    def embed_documents(self, *_a, **_kw):
        return []


# Öffentliche Symbole – können in Tests überschrieben werden
HuggingFacePipeline = _DummyHF  # noqa: N816
RetrievalQA = _DummyRetrievalQA  # noqa: N816
FAISS = _DummyFaiss  # noqa: N816
HuggingFaceEmbeddings = _DummyEmb  # noqa: N816


# ───────────────────────────────────────────────────────────────
# 2) Lazy-Proxy auf echten LLM-Servicer (gRPC-Stub)
# ───────────────────────────────────────────────────────────────
class LLMServiceImpl:  # noqa: N801
    _impl_cls: type | None = None

    def __init__(self, *a: Any, **kw: Any):
        if LLMServiceImpl._impl_cls is None:
            mod = importlib.import_module("fluxibri.orchestrator.service_impl")
            LLMServiceImpl._impl_cls = mod.LLMServiceImpl
        self._inst = LLMServiceImpl._impl_cls(*a, **kw)

    def __getattr__(self, name: str):  # Delegation
        return getattr(self._inst, name)


# Globale Singleton-Instanz für den gRPC-Servicer
LLM_SERVICE: LLMServiceImpl | None = None


def _get_llm_service() -> LLMServiceImpl:
    """Lazily instantiate and return ``LLMServiceImpl``."""
    global LLM_SERVICE  # noqa: PLW0603
    if LLM_SERVICE is None:
        LLM_SERVICE = LLMServiceImpl()
    return LLM_SERVICE


# ───────────────────────────────────────────────────────────────
# 3) optionale LangChain-Imports nachladen
# ───────────────────────────────────────────────────────────────
def _load_langchain_objects() -> None:
    global HuggingFacePipeline, RetrievalQA, FAISS, HuggingFaceEmbeddings  # noqa: PLW0603
    try:
        from langchain.chains import RetrievalQA as _LC_QA
        from langchain.llms import HuggingFacePipeline as _LC_HF
        from langchain.vectorstores import FAISS as _LC_FAISS
        from langchain.embeddings import HuggingFaceEmbeddings as _LC_EMB

        RetrievalQA = _LC_QA  # type: ignore
        HuggingFacePipeline = _LC_HF  # type: ignore
        FAISS = _LC_FAISS  # type: ignore
        HuggingFaceEmbeddings = _LC_EMB  # type: ignore
    except ModuleNotFoundError:
        pass  # Dummy-Implementierungen bleiben aktiv


# ───────────────────────────────────────────────────────────────
# 4) Public API
# ───────────────────────────────────────────────────────────────


def assemble_prompt(prompt: str, *, top_k: int | None = None) -> str:
    """Build combined prompt with retrieved context snippets."""
    cfg = Settings()
    if top_k is None:
        top_k = cfg.CTX_TOP_K

    try:
        retriever = get_retriever()
        docs = retriever.search(prompt, top_k=top_k)
    except Exception:
        docs = []

    snippets: list[str] = []
    for d in docs:
        text = getattr(d, "text", getattr(getattr(d, "node", None), "text", str(d)))
        snippets.append(sanitize_text(text.strip()))

    joined = "\n".join(snippets)
    system_prompt = "Antworte präzise anhand der Dokumente."
    clean_prompt = sanitize_text(prompt)
    return f"{system_prompt}\n\n[KONTEXT]\n{joined}\n\n[FRAGE]\n{clean_prompt}"


def generate_response(
    prompt: str,
    *,
    _use_big_model: bool = False,  # reserved for future big model
    use_langchain: bool = False,
) -> str:
    """Generiert eine Antwort für CLI oder interne Aufrufer.

    Die Funktion kapselt den Kern der Retrieval-Logik.  Sie kann optional
    über LangChain laufen – dann wird ein ``RetrievalQA``-Chain mit
    HuggingFace-Pipeline aufgebaut.  Ohne LangChain greifen wir auf einen
    einfachen Retriever zurück und schicken den kombinierten Prompt per
    In-Process-Stub an den gRPC-Servicer.

    Der kombinierte Prompt folgt dem Schema::

        Antworte präzise anhand der Dokumente.

        [KONTEXT]
        <top_snippets>

        [FRAGE]
        <user_prompt>


    """
    cfg = Settings()
    from fluxibri.energy.manager import get_energy_status

    if get_energy_status() == "performance":
        _use_big_model = True
    # 4a) LangChain-Pfad -------------------------------------------------
    if use_langchain:
        _load_langchain_objects()
        from fluxibri.context_builder.langchain_llama_retriever import (
            get_langchain_retriever,
        )

        retriever = get_langchain_retriever()

        llm_pipeline = HuggingFacePipeline.from_model_id(
            model_id=cfg.SMALL_MODEL_PATH,
            task="text-generation",
        )
        qa_chain = RetrievalQA.from_chain_type(
            llm=llm_pipeline,
            chain_type="stuff",
            retriever=retriever,
            return_source_documents=False,
        )
        return qa_chain({"query": prompt})["result"]

    # 4b) Standard-Pfad --------------------------------------------------
    combined_prompt = assemble_prompt(prompt, top_k=cfg.CTX_TOP_K)

    if _use_big_model:
        from fluxibri.llm_service.worker_big import generate as big_generate

        return big_generate(combined_prompt)

    # Für CLI-Aufrufe nutzen wir den gRPC-Servicer direkt im gleichen
    # Prozess.  Dadurch vermeiden wir Netzwerk-Overhead und können dennoch
    # die gleiche API wie im produktiven Setup verwenden.
    llm_service = _get_llm_service()
    pb = importlib.import_module("fluxibri.orchestrator.grpc_api_pb2")
    req: Any = pb.GenerateRequest(
        prompt=combined_prompt,
        max_tokens=100,
        temperature=0.7,
    )
    # context is optional when calling the stub directly
    return llm_service.Generate(req).output_text


# ───────────────────────────────────────────────────────────────
# 5) CLI-Wrapper
# ───────────────────────────────────────────────────────────────
def main() -> None:  # pragma: no cover
    import argparse
    import builtins

    parser = argparse.ArgumentParser("fluxibri CLI")
    parser.add_argument("--big", action="store_true")
    parser.add_argument("--langchain", action="store_true")
    parser.add_argument("prompt", nargs="*")
    args = parser.parse_args()

    prompt = " ".join(args.prompt) if args.prompt else builtins.input("Prompt: ")
    print(
        generate_response(
            prompt,
            _use_big_model=args.big,
            use_langchain=args.langchain,
        )
    )


if __name__ == "__main__":  # pragma: no cover
    main()
