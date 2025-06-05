# fluxibri/orchestrator/__init__.py

"""LLM Local Orchestrator package initialization."""
# This package orchestrates the retrieval-augmented generation workflow using local LLMs.


# Expose generated gRPC modules at the package level so tests can import them via
# ``fluxibri.orchestrator``.
from . import grpc_api_pb2, grpc_api_pb2_grpc

__all__ = [
    "grpc_api_pb2",
    "grpc_api_pb2_grpc",
]

