#!/usr/bin/env python
"""
Generiert Python-Artefakte (pb2 / pb2_grpc) aus dem Protobuf-File.

Usage:
    poetry run build-proto
    oder
    python scripts/gen_proto.py

Erzeugt:
    fluxibri/orchestrator/grpc_api_pb2.py
    fluxibri/orchestrator/grpc_api_pb2_grpc.py
"""

import subprocess
from pathlib import Path
import sys
import importlib.util

if importlib.util.find_spec("grpc_tools") is None:
    print("grpc_tools is missing. Run 'poetry install' first.", file=sys.stderr)
    sys.exit(1)

# 1) Projektbasis ermitteln (Ordner über scripts/)
BASE_DIR = Path(__file__).resolve().parents[1]


# 2) Absolute Pfade für Protobuf-Dateien und Ausgabeordner
PROTO_DIR = BASE_DIR / "proto"
OUTPUT_DIR = BASE_DIR  # pb2 liegen direkt im Package-Pfad
PROTO_PATH = PROTO_DIR / "fluxibri" / "orchestrator" / "grpc_api.proto"

# 3) protoc-Argumente:
#    -I "proto" sagt protoc: "Unter proto/ sind alle .proto-Dateien".
#    --python_out=... / --grpc_python_out=... schreibt exakt in den Ordner fluxibri/orchestrator
ARGS = [
    "-m",
    "grpc_tools.protoc",
    f"-I{PROTO_DIR}",
    f"--python_out={OUTPUT_DIR}",
    f"--grpc_python_out={OUTPUT_DIR}",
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
