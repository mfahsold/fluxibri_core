"""
Stub-Servicer für gRPC-Tests.

* Echo’t exakt den empfangenen Prompt – kein Upper/Lower-Case-Trick.
"""

from __future__ import annotations

from llm_local.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc
from llm_local.energy import hooks
import time


class LLMServiceImpl(grpc_api_pb2_grpc.LLMServiceServicer):
    """Extrem simpler Stub – reicht für alle Unit-Tests."""

    def Generate(self, request, context=None):
        answer = request.prompt  # oder perform real generate_response
        return grpc_api_pb2.GenerateResponse(output_text=answer, eos=True)

    def GenerateStream(self, request, context=None):
        """Einfaches Token-Streaming der Generate-Antwort."""
        full = self.Generate(request, context).output_text
        for tok in full.split():
            yield grpc_api_pb2.GenerateResponse(output_text=tok, eos=False)
            time.sleep(0.01)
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
