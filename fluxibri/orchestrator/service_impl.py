"""gRPC service implementation forwarding jobs to Redis.

The former test version simply returned the prompt. Now jobs are queued in Redis
and tokens from ``stream:<job_id>`` are streamed to the client. The prompt is
augmented with context from the retriever.
"""

from __future__ import annotations


from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc
from fluxibri.energy import hooks

import time
import uuid
import json
from typing import Iterable

import redis
import grpc
from fluxibri.common.settings import Settings
from fluxibri.retriever.builder import get_retriever
from fluxibri.orchestrator import core


class LLMServiceImpl(grpc_api_pb2_grpc.LLMServiceServicer):
    """gRPC servicer forwarding jobs via Redis to workers."""

    def __init__(self) -> None:
        self._cfg = Settings()
        self._redis = redis.Redis(
            host=self._cfg.REDIS_HOST,
            port=self._cfg.REDIS_PORT,
            decode_responses=True,
        )

    # ------------------------------------------------------------------
    def _assemble_prompt(self, prompt: str) -> str:
        return core.assemble_prompt(prompt, top_k=self._cfg.CTX_TOP_K)

    # ------------------------------------------------------------------
    def _enqueue_job(self, job: dict, use_big: bool) -> None:
        queue = "jobs.big" if use_big else "jobs.small"
        self._redis.xadd(queue, {"data": json.dumps(job)})

    # ------------------------------------------------------------------
    def _await_result(self, job_id: str, timeout: float = 5.0) -> str:
        key = f"result:{job_id}"
        try:
            item = self._redis.brpop(key, timeout=timeout)
        except redis.ResponseError:
            return ""
        if not item:
            return ""
        _, payload = item
        try:
            return json.loads(payload).get("output", "")
        except Exception:
            return ""

    # ------------------------------------------------------------------
    def Generate(self, request, context=None):
        """Produce a complete answer for a single prompt.

        The prompt is combined with context retrieved from the
        :class:`RetrieverServiceImpl` and routed to either the small or
        large worker depending on the current energy mode.
        The worker writes tokens to ``stream:<job_id>`` in Redis and stores the
        final result under ``result:<job_id>``.

        Parameters
        ----------
        request : :class:`~fluxibri.orchestrator.grpc_api_pb2.GenerateRequest`
            Prompt and decoding options from the client.
        context : :class:`grpc.ServicerContext`, optional
            gRPC context passed by the server runtime.

        Returns
        -------
        :class:`~fluxibri.orchestrator.grpc_api_pb2.GenerateResponse`
            Contains ``output_text`` with the full answer and ``eos`` set to
            ``True``.
        """

        job_id = uuid.uuid4().hex
        combined = self._assemble_prompt(request.prompt)
        job = {"job_id": job_id, "prompt": combined}

        mode = hooks.current_mode()
        use_big = mode == "performance"
        if use_big and self._cfg.BIG_MODEL_WOL_MAC:
            hooks.wake_worker(
                self._cfg.BIG_MODEL_WOL_IP,
                self._cfg.BIG_MODEL_WOL_MAC,
                self._cfg.BIG_MODEL_WOL_PORT,
            )

        self._enqueue_job(job, use_big=use_big)
        answer = self._await_result(job_id)
        return grpc_api_pb2.GenerateResponse(output_text=answer, eos=True)

    def GenerateStream(self, request, context=None) -> Iterable[grpc_api_pb2.GenerateResponse]:
        """Yield tokens for a prompt as soon as they are available.

        Parameters
        ----------
        request : :class:`~fluxibri.orchestrator.grpc_api_pb2.GenerateRequest`
            Prompt and decoding options from the client.
        context : :class:`grpc.ServicerContext`, optional
            gRPC context passed by the server runtime.

        Yields
        ------
        :class:`~fluxibri.orchestrator.grpc_api_pb2.GenerateResponse`
            Partial output tokens with ``eos=False`` until the final response
            where ``eos`` is ``True``. The routing logic mirrors
            :py:meth:`Generate` and selects the big worker only in
            performance mode.
        """
        job_id = uuid.uuid4().hex
        combined = self._assemble_prompt(request.prompt)
        job = {"job_id": job_id, "prompt": combined}

        mode = hooks.current_mode()
        use_big = mode == "performance"
        if use_big and self._cfg.BIG_MODEL_WOL_MAC:
            hooks.wake_worker(
                self._cfg.BIG_MODEL_WOL_IP,
                self._cfg.BIG_MODEL_WOL_MAC,
                self._cfg.BIG_MODEL_WOL_PORT,
            )

        self._enqueue_job(job, use_big=use_big)

        pubsub = self._redis.pubsub()
        pubsub.subscribe(f"stream:{job_id}")

        timeout = self._cfg.REDIS_PUBSUB_TIMEOUT
        last_msg = time.monotonic()
        end_received = False
        while not end_received:
            if context and not context.is_active():
                break
            message = pubsub.get_message(ignore_subscribe_messages=True, timeout=timeout)
            if message and message["type"] == "message":
                yield grpc_api_pb2.GenerateResponse(output_text=message["data"], eos=False)
                last_msg = time.monotonic()
            elif time.monotonic() - last_msg >= timeout:
                if context is not None:
                    context.abort(grpc.StatusCode.DEADLINE_EXCEEDED, "worker timeout")
                break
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
        """Fetch documents relevant to a query.

        Parameters
        ----------
        request : :class:`~fluxibri.orchestrator.grpc_api_pb2.RetrievalRequest`
            Contains ``query_text`` and optional ``top_k``.
        context : :class:`grpc.ServicerContext`, optional
            gRPC context passed by the server runtime.

        Returns
        -------
        :class:`~fluxibri.orchestrator.grpc_api_pb2.RetrievalResponse`
            A list of matching :class:`~fluxibri.orchestrator.grpc_api_pb2.Document`
            objects selected by the active retriever.
        """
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
            results.append(grpc_api_pb2.Document(doc_id=doc_id, content=text, metadata=str(meta)))

        return grpc_api_pb2.RetrievalResponse(results=results)


class BackchannelService(grpc_api_pb2_grpc.BackchannelServiceServicer):
    """Stream additional context snippets to workers.

    The service reads backchannel requests from Redis (channel
    ``backchannel.requests``) and responds via a bidirectional gRPC
    stream. Each published request must be a JSON object containing
    ``job_id`` and ``query_text``.
    """

    def __init__(self) -> None:
        self._cfg = Settings()
        self._redis = redis.Redis(
            host=self._cfg.REDIS_HOST,
            port=self._cfg.REDIS_PORT,
            decode_responses=True,
        )

    def Backchannel(self, request_iterator, context=None):
        pubsub = self._redis.pubsub()
        pubsub.subscribe("backchannel.requests")

        timeout = self._cfg.REDIS_PUBSUB_TIMEOUT
        last_msg = time.monotonic()

        # ignore incoming messages; loop over Redis events
        while True:
            if context and not context.is_active():
                break
            msg = pubsub.get_message(ignore_subscribe_messages=True, timeout=timeout)
            if not msg:
                if time.monotonic() - last_msg >= timeout:
                    if context is not None:
                        context.abort(grpc.StatusCode.DEADLINE_EXCEEDED, "backchannel timeout")
                    break
                continue
            last_msg = time.monotonic()
            if msg.get("type") != "message":
                continue
            try:
                payload = json.loads(msg["data"])
                job_id = payload.get("job_id", "")
                query = payload.get("query_text", "")
                top_k = int(payload.get("top_k", self._cfg.CTX_TOP_K))
            except Exception:
                continue

            try:
                retriever = get_retriever()
                docs = retriever.search(query, top_k=top_k)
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

            yield grpc_api_pb2.BackchannelResponse(job_id=job_id, results=results)


class NodeRegistryService(grpc_api_pb2_grpc.NodeRegistryServicer):
    """Expose registered worker nodes via gRPC."""

    def __init__(self) -> None:
        self._cfg = Settings()
        from .node_registry import NodeRegistry

        self._registry = NodeRegistry(self._cfg.NODES_FILE)

    def RegisterNode(self, request, context=None):
        """Register a worker node.

        Parameters
        ----------
        request : :class:`~fluxibri.orchestrator.grpc_api_pb2.RegisterNodeRequest`
            Includes ``name``, ``ip`` and ``mac`` of the worker.
        context : :class:`grpc.ServicerContext`, optional
            gRPC context passed by the server runtime.

        Returns
        -------
        :class:`~fluxibri.orchestrator.grpc_api_pb2.RegisterNodeReply`
            ``ok`` is ``True`` if the node was added successfully.
        """
        try:
            self._registry.register(request.name, request.ip, request.mac)
        except ValueError as exc:
            if context is not None:
                context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(exc))
            return grpc_api_pb2.RegisterNodeReply(ok=False)
        return grpc_api_pb2.RegisterNodeReply(ok=True)

    def ListNodes(self, request, context=None):
        nodes = [
            grpc_api_pb2.NodeInfo(name=n.name, ip=n.ip, mac=n.mac)
            for n in self._registry.list_nodes()
        ]
        return grpc_api_pb2.ListNodesReply(nodes=nodes)

    def Heartbeat(self, request, context=None):
        ok = self._registry.update_heartbeat(request.name)
        return grpc_api_pb2.NodeHeartbeatReply(ok=ok)
