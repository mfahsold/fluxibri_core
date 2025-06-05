"""gRPC service implementation forwarding jobs to Redis.

Die frühere Test-Variante hat lediglich den Prompt zurückgegeben. Ab sofort
werden Jobs in Redis eingereiht und Token aus ``stream:<job_id>`` zum Client
gestreamt.  Der Prompt wird dabei um Kontext aus dem Retriever ergänzt.
"""

from __future__ import annotations


from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc
from fluxibri.energy import hooks

import time
import uuid
import json
from typing import Iterable

import redis
from fluxibri.common.settings import Settings
from fluxibri.retriever.builder import get_retriever
from fluxibri.orchestrator import core


class LLMServiceImpl(grpc_api_pb2_grpc.LLMServiceServicer):
    """gRPC-Servicer, der Jobs über Redis an Worker weiterreicht."""

    def __init__(self) -> None:
        self._cfg = Settings()
        self._redis = redis.Redis(
            host=self._cfg.REDIS_HOST,
            port=self._cfg.REDIS_PORT,
            decode_responses=True,
        )

    # ------------------------------------------------------------------
    def _assemble_prompt(self, prompt: str) -> str:
        try:
            retriever = get_retriever()
            docs = retriever.search(prompt, top_k=self._cfg.CTX_TOP_K)
        except Exception:
            docs = []

        snippets = []
        for d in docs:
            text = getattr(d, "text", getattr(getattr(d, "node", None), "text", str(d)))
            snippets.append(core._sanitize(text.strip()))  # noqa: SLF001

        joined = "\n".join(snippets)
        system_prompt = "Antworte präzise anhand der Dokumente."
        clean_prompt = core._sanitize(prompt)  # noqa: SLF001
        return f"{system_prompt}\n\n[KONTEXT]\n{joined}\n\n[FRAGE]\n{clean_prompt}"

    # ------------------------------------------------------------------
    def _enqueue_job(self, job: dict, use_big: bool) -> None:
        queue = "jobs.big" if use_big else "jobs.small"
        self._redis.xadd(queue, {"data": json.dumps(job)})

    # ------------------------------------------------------------------
    def _await_result(self, job_id: str, timeout: float = 5.0) -> str:
        key = f"result:{job_id}"
        deadline = time.time() + timeout
        while time.time() < deadline:
            payload = self._redis.get(key)
            if payload:
                try:
                    return json.loads(payload).get("output", "")
                except Exception:
                    return ""
            time.sleep(0.05)
        return ""

    # ------------------------------------------------------------------
    def Generate(self, request, context=None):
        job_id = uuid.uuid4().hex
        combined = self._assemble_prompt(request.prompt)
        job = {"job_id": job_id, "prompt": combined}
        self._enqueue_job(job, use_big=False)
        answer = self._await_result(job_id)
        return grpc_api_pb2.GenerateResponse(output_text=answer, eos=True)

    def GenerateStream(
        self, request, context=None
    ) -> Iterable[grpc_api_pb2.GenerateResponse]:
        job_id = uuid.uuid4().hex
        combined = self._assemble_prompt(request.prompt)
        job = {"job_id": job_id, "prompt": combined}
        self._enqueue_job(job, use_big=False)

        pubsub = self._redis.pubsub()
        pubsub.subscribe(f"stream:{job_id}")

        end_received = False
        while not end_received:
            message = pubsub.get_message(ignore_subscribe_messages=True, timeout=0.1)
            if message and message["type"] == "message":
                yield grpc_api_pb2.GenerateResponse(
                    output_text=message["data"], eos=False
                )
            if self._redis.exists(f"result:{job_id}"):
                end_received = True

        yield grpc_api_pb2.GenerateResponse(output_text="", eos=True)

    # ------------------------------------------------------------------
    #  Experimentelle RPC-Stubs (noch ohne echtes Proto)
    # ------------------------------------------------------------------
    def Ping(self, request, context=None):
        """Simple Ping response for health checks."""
        return grpc_api_pb2.PingReply(msg="pong")

    def WakeWorker(self, request, context=None):
        """Trigger Wake-on-LAN for the big worker."""
        success = hooks.wake_worker(request.ip, request.mac)
        return grpc_api_pb2.WakeWorkerReply(awake=success)


class RetrieverServiceImpl(grpc_api_pb2_grpc.RetrieverServicer):
    """gRPC servicer exposing the document retriever."""

    def __init__(self) -> None:
        self._cfg = Settings()

    def Retrieve(self, request, context=None):
        top_k = request.top_k or self._cfg.CTX_TOP_K
        try:
            retriever = get_retriever()
            docs = retriever.search(request.query_text, top_k=top_k)
        except Exception:
            docs = []

        results = []
        for d in docs:
            text = getattr(d, "text", getattr(getattr(d, "node", None), "text", str(d)))
            meta = getattr(d, "metadata", "")
            doc_id = str(getattr(d, "doc_id", getattr(meta, "source", "")))
            results.append(
                grpc_api_pb2.Document(doc_id=doc_id, content=text, metadata=str(meta))
            )

        return grpc_api_pb2.RetrievalResponse(results=results)
