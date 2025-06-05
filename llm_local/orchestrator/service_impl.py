"""
Stub-Servicer für gRPC-Tests.

* Echo’t exakt den empfangenen Prompt – kein Upper/Lower-Case-Trick.
"""

from __future__ import annotations

from llm_local.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc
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
    def Ping(self, request=None, context=None):
        """Dummy-Ping: gibt stets 'pong' zurück."""
        return {"message": "pong"}

    def WakeWorker(self, request=None, context=None):
        """Dummy Wake-on-LAN RPC – sendet noch kein echtes Paket."""
        return {"awake": False}
