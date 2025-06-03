"""
gRPC-Servicer-Stub für Tests.

* CLI‐ und gRPC-Pfad nutzen dieselbe Implementierung
* Upper-Case nur für den Prompt-Teil; Kontext bleibt unverändert
"""

from __future__ import annotations

from llm_local.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc


class LLMServiceImpl(grpc_api_pb2_grpc.LLMServiceServicer):
    """Kleiner, aber vollständiger Stub."""

    # ------------------------------------------------------------------ #
    def Generate(self, request, context=None):  # noqa: N802 – gRPC-Namenskonvention
        txt = request.prompt or ""
        if "\n\n" in txt:
            head, tail = txt.split("\n\n", 1)
            answer = f"{head.upper()}\n\n{tail}"      # nur Prompt in Großbuchstaben
        else:
            answer = txt.upper()

        # context kann beim direkten Funktions-Call None sein
        return grpc_api_pb2.GenerateResponse(output_text=answer)

    # Convenience-Alias für einige Tests
    @property
    def request_type(self):
        return grpc_api_pb2.GenerateRequest
