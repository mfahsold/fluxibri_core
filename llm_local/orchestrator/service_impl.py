"""
Stub-Servicer für gRPC-Tests.

* Echo’t exakt den empfangenen Prompt – kein Upper/Lower-Case-Trick.
"""

from __future__ import annotations

from llm_local.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc


class LLMServiceImpl(grpc_api_pb2_grpc.LLMServiceServicer):
    """Extrem simpler Stub – reicht für alle Unit-Tests."""

    def Generate(self, request, context=None):
        answer = request.prompt  # oder perform real generate_response
        return grpc_api_pb2.GenerateResponse(output_text=answer)
