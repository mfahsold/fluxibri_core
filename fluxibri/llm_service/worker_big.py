# fluxibri/llm_service/worker_big.py
"""
Großer Worker: versucht Transformers-Pipeline, fällt sonst
auf vorhersehbaren Dummy-Generator zurück (liefert immer
'DUMMY_BIG_RESPONSE :: <prompt>').
Verarbeitet Jobs aus ``jobs.big`` und schreibt ``result:<job_id>``.
"""

from __future__ import annotations

import json
import time
from typing import Any, Callable
import os
import atexit

import logging
import grpc
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc

try:
    import redis
except ImportError:  # pragma: no cover - optional dependency
    redis = None  # type: ignore
from fluxibri.common.settings import Settings
from fluxibri import init_logging_and_metrics
from fluxibri.common.health import start_heartbeat

_LOG = logging.getLogger("worker.big")

_CFG = Settings()
_MODEL_NAME = _CFG.BIG_MODEL_NAME
_MAX_NEW_TOKENS = _CFG.MAX_NEW_TOKENS


_retriever_channel: grpc.Channel | None = None
_retriever_stub: grpc_api_pb2_grpc.RetrieverStub | None = None


def _close_retriever_channel() -> None:
    if _retriever_channel is not None:
        _retriever_channel.close()


atexit.register(_close_retriever_channel)


def _create_retriever_stub() -> grpc_api_pb2_grpc.RetrieverStub:
    """Return a new Retriever stub based on :class:`Settings`."""
    host = _CFG.ORCHESTRATOR_HOST
    port = _CFG.ORCHESTRATOR_GRPC_PORT
    channel = grpc.insecure_channel(f"{host}:{port}")
    global _retriever_channel  # noqa: PLW0603
    _retriever_channel = channel
    return grpc_api_pb2_grpc.RetrieverStub(channel)


def _get_retriever_stub() -> grpc_api_pb2_grpc.RetrieverStub:
    global _retriever_channel, _retriever_stub  # noqa: PLW0603
    if _retriever_stub is None:
        _retriever_stub = _create_retriever_stub()
    return _retriever_stub


def request_context(query_text: str, top_k: int) -> list[grpc_api_pb2.Document]:
    """Return contextual documents for the given query."""
    stub = _get_retriever_stub()
    req = grpc_api_pb2.RetrievalRequest(query_text=query_text, top_k=top_k)
    resp = stub.Retrieve(req)
    return list(resp.results)


def request_additional_context(query_text: str):
    return request_context(query_text, _CFG.CTX_TOP_K)


def _dummy_generator() -> Callable[[str], list[dict[str, str]]]:
    """Build a fallback generator returning 'DUMMY_BIG_RESPONSE :: <prompt>'."""

    def _gen(prompt: str, **_kw):
        return [{"generated_text": f"DUMMY_BIG_RESPONSE :: {prompt}"}]

    return _gen


try:
    from transformers import pipeline
except Exception:  # pragma: no cover
    pipeline = None  # type: ignore

try:
    from llama_cpp import Llama
except ImportError:  # pragma: no cover
    Llama = None  # type: ignore


def _load_generator() -> Callable[..., Any]:
    """Initialise a text-generation callable from multiple backends."""

    # 1) Lokales llama.cpp-Modell bevorzugen, wenn vorhanden.
    if Llama is not None and os.path.isfile(_CFG.BIG_MODEL_PATH):
        _LOG.info("Loading local model from %s", _CFG.BIG_MODEL_PATH)
        try:
            model = Llama(model_path=_CFG.BIG_MODEL_PATH)

            def _gen(prompt: str, **_kw):
                out = model.create_completion(
                    prompt=prompt,
                    max_tokens=_MAX_NEW_TOKENS,
                    temperature=0.7,
                )
                return [{"generated_text": out["choices"][0]["text"]}]

            return _gen
        except Exception:  # pragma: no cover - fallback if model fails
            _LOG.exception("Failed to init local model, falling back to pipeline")

    if pipeline is not None:
        try:
            _LOG.info("Loading HF pipeline for %s on device 0", _MODEL_NAME)
            return pipeline("text-generation", model=_MODEL_NAME, device=0)
        except Exception:
            try:
                _LOG.info("Pipeline device 0 failed, trying CPU")
                return pipeline("text-generation", model=_MODEL_NAME, device=-1)
            except Exception:
                # Auch das kann scheitern (z.B. fehlendes Model). In dem Fall
                # greifen wir auf einen trivialen Dummy-Generator zurück, der
                # eine deterministische Antwort liefert.
                _LOG.exception("Pipeline init failed, using dummy generator")

    return _dummy_generator()


_generator: Callable[..., Any] = _load_generator()


def generate(prompt: str) -> str:  # noqa: D401
    """Nutzt ``_generator``; Fehler → ``_dummy_generator``.

    Das Objekt ``_generator`` wird beim Import entweder mit
    ``transformers.pipeline`` oder mit ``_dummy_generator`` belegt. Sollte
    während der Textgenerierung ein Fehler auftreten, wird ein neuer
    ``_dummy_generator`` aufgerufen, sodass immer ein String zurückgegeben
    wird.
    """

    try:
        out = _generator(prompt, max_new_tokens=_MAX_NEW_TOKENS, do_sample=True)
        return out[0]["generated_text"]
    except Exception:
        return _dummy_generator()(prompt)[0]["generated_text"]


def worker_big_main(
    stream_name: str = "jobs.big",
    *,
    group_name: str = "wrk-big",
    consumer_name: str | None = None,
) -> None:
    """Process jobs from Redis using the big model worker."""
    init_logging_and_metrics()

    if redis is None:  # pragma: no cover - import failed
        raise RuntimeError("redis package not available")

    cfg = Settings()
    redis_client = redis.Redis(
        host=cfg.REDIS_HOST,
        port=cfg.REDIS_PORT,
        decode_responses=True,
    )
    consumer_name = consumer_name or f"{os.getpid()}"
    try:
        redis_client.xgroup_create(stream_name, group_name, id="0", mkstream=True)
    except redis.ResponseError as exc:  # group exists
        if "BUSYGROUP" not in str(exc):
            raise
    start_heartbeat("worker_big:alive")
    _LOG.info("bereit – wartet auf Jobs …")

    while True:
        entries = redis_client.xreadgroup(
            group_name,
            consumer_name,
            {stream_name: ">"},
            count=1,
            block=1000,
        )
        if not entries:
            continue
        _, messages = entries[0]
        msg_id, fields = messages[0]
        payload = fields.get("data", "{}")
        try:
            job = json.loads(payload)
            prompt = job.get("prompt", "")
            if "[CTX]" in prompt:
                docs = request_context(prompt.replace("[CTX]", ""), cfg.CTX_TOP_K)
                redis_client.set(
                    f"ctx:{job['job_id']}",
                    json.dumps([d.content for d in docs]),
                )
                joined = "\n".join(d.content for d in docs)
                prompt = prompt.replace("[CTX]", joined)
            answer = generate(prompt)
            redis_client.set(
                f"result:{job['job_id']}",
                json.dumps({"output": answer}),
            )
            redis_client.xack(stream_name, group_name, msg_id)
        except Exception:
            continue
        time.sleep(0.05)


def main() -> None:  # pragma: no cover
    """Minimal CLI entry point used by tests.

    ``python -m fluxibri.llm_service.worker_big`` only initializes logging
    and logs a stub message. The production loop is implemented in
    :func:`worker_big_main`.
    """
    from fluxibri import init_logging_and_metrics

    init_logging_and_metrics()
    _LOG.info("bereit – wartet auf gRPC-Calls (Stub).")


if __name__ == "__main__":
    main()
