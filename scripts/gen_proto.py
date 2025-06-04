#!/usr/bin/env python
"""
Generiert Python-Artefakte (pb2 / pb2_grpc) aus dem Protobuf-File.

Usage:
    poetry run build-proto
    oder
    python scripts/gen_proto.py

Erzeugt:
    llm_local/orchestrator/grpc_api_pb2.py
    llm_local/orchestrator/grpc_api_pb2_grpc.py
"""

import subprocess
import pathlib
import sys

# 1) Pfad zur .proto-Datei relativ zum Projekt-Root
PROTO_PATH = pathlib.Path("proto/llm_local/orchestrator/grpc_api.proto")

# 2) protoc-Argumente:
#    -I "proto" sagt protoc: "Unter proto/ sind alle .proto-Dateien".
#    --python_out=... / --grpc_python_out=... schreibt exakt in den Ordner llm_local/orchestrator
ARGS = [
    "-m", "grpc_tools.protoc",
    "-I", "proto",
    "--python_out=llm_local/orchestrator",
    "--grpc_python_out=llm_local/orchestrator",
    str(PROTO_PATH),
]

def cli() -> None:
    print("🔧 Protobuf-Code wird generiert …")
    try:
        subprocess.check_call([sys.executable, *ARGS])
        print("✓ Protobuf-Code erfolgreich generiert in:", PROTO_PATH.parent.resolve())
    except subprocess.CalledProcessError as e:
        print("❌ Fehler: Protobuf-Code konnte nicht generiert werden.", file=sys.stderr)
        sys.exit(e.returncode)

if __name__ == "__main__":
    cli()
