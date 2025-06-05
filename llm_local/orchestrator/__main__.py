# llm_local/orchestrator/__main__.py

"""
Entry point, damit `python -m llm_local.orchestrator` den gRPC-Server startet.
"""
from .grpc_server import run_server
from llm_local import init_logging_and_metrics

if __name__ == "__main__":
    init_logging_and_metrics()
    run_server()
