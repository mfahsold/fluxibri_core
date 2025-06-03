# llm_local/orchestrator/__main__.py

"""
Entry point, damit `python -m llm_local.orchestrator` den gRPC-Server startet.
"""
from .grpc_server import run_server

if __name__ == "__main__":
    run_server()
