#!/usr/bin/env python
"""
Generiert die Python-Artefakte (pb2 / pb2_grpc) aus dem Proto-File.
Aufruf:

    poetry run build-proto          # via pyproject-Script
    # oder
    python scripts/gen_proto.py     # direkt

Die Dateien werden im Projekt-Root erzeugt:
    ./llm_local_pb2.py
    ./llm_local_pb2_grpc.py
"""

import subprocess, pathlib, sys

PROTO = pathlib.Path("llm_local/orchestrator/grpc_api.proto")

ARGS = [
    "-m",
    "grpc_tools.protoc",
    "-I",
    str(PROTO.parent),
    "--python_out=.",          # Artefakte ins Projekt-Root
    "--grpc_python_out=.",     # dito
    str(PROTO),
]


def cli() -> None:
    """Entry-Point für poetry-Script `build-proto`."""
    subprocess.check_call([sys.executable, *ARGS])
    print("✓ proto regenerated")


if __name__ == "__main__":
    cli()
