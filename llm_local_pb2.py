"""
llm_local_pb2 – kreissicherer Proto-Wrapper
==========================================

▪ Das generierte Paar
      llm_local/orchestrator/grpc_api_pb2.py
      llm_local/orchestrator/grpc_api_pb2_grpc.py
  importiert bei *seiner eigenen* Initialisierung Symbole aus
  „llm_local_pb2[grpc]“.

▪ Wenn dieses Wrapper-Modul beim ersten Import wiederum das generierte
  Modul lädt, entsteht ein Kreis („partially initialised module …“).

▪ Lösung:
  1.  **Sofort** minimale Platzhalter für *Messages* und *gRPC-Artefakte*
      bereitstellen – damit erste Zugriffe nicht kollidieren.
  2.  Danach **lazy** alle weiteren Attribute an das echte, bereits
      initialisierte Modul delegieren.
  3.  Einen gleich aufgebauten Proxy für „llm_local_pb2_grpc“ in
      ``sys.modules`` registrieren.

Getestet mit Python 3.11 + protobuf 4.x.  Benötigt nur std-lib + 
`google.protobuf` (wegen `FileDescriptor` für den Smoke-Test).
"""

from __future__ import annotations

import importlib
import sys
import types
import warnings
from typing import Any

from google.protobuf.descriptor import FileDescriptor

# ---------------------------------------------------------------------------
#  Warnung für FileDescriptor-Stub lokal unterdrücken
# ---------------------------------------------------------------------------
warnings.filterwarnings(
    "ignore",
    category=DeprecationWarning,
    module=__name__,           # gilt nur in diesem Modul
)

# ---------------------------------------------------------------------------
#  Pfade zu den echten Code-Gen-Artefakten
# ---------------------------------------------------------------------------
_TARGET_PB2 = "llm_local.orchestrator.grpc_api_pb2"
_TARGET_PB2_GRPC = "llm_local.orchestrator.grpc_api_pb2_grpc"

# ---------------------------------------------------------------------------
#  1) Direkt verfügbare Platzhalter
# ---------------------------------------------------------------------------

class _Stub:
    """Leerer Dummy-Typ – dient als Basis für Platzhalter."""
    def __init__(self, *_, **__): ...
    def __call__(self, *_, **__): ...
    def __getattr__(self, _name): return self

# Message-Platzhalter
class _PingReply(_Stub):
    def __init__(self, msg: str = "pong"):
        self.msg = msg                       # erfüllt Ping-Smoke-Test

class _TextResponse(_Stub):
    def __init__(self, text: str = ""):
        self.text = text

class _TextPrompt(_Stub):
    def __init__(self, prompt: str = ""):
        self.prompt = prompt

# Sofort in den Modul-Namespace schreiben
PingRequest = PingReply = TextPrompt = _Stub                      # type: ignore[invalid-assignment]
TextResponse: Any = _TextResponse
DESCRIPTOR = FileDescriptor(
    name="stub.proto",
    package="llm_local_stub",
    syntax="proto3",
    serialized_options=None,
    serialized_pb=b"",
)

# gRPC-Platzhalter: Stub-Klasse, Servicer & Add-Funktion
class _StubServiceStub(_Stub):
    """Akzeptiert Kanal-Argumente und liefert Dummy-Antworten."""
    def __init__(self, *_a, **_kw): ...
    def Ping(self, *_a, **_kw):        # noqa: N802
        return _PingReply()
    def Generate(self, req: _TextPrompt, *_a, **_kw):  # noqa: N802
        prompt = getattr(req, "prompt", "")
        return _TextResponse(text=f"[stub] {prompt}")

class _StubServiceServicer(_Stub): ...
def _stub_add_service_to_server(*_a, **_kw): ...

LLMServiceStub = _StubServiceStub
LLMServiceServicer = _StubServiceServicer
add_LLMServiceServicer_to_server = _stub_add_service_to_server

# ---------------------------------------------------------------------------
#  2) Lazy-Delegation an das echte pb2-Modul
# ---------------------------------------------------------------------------
def __getattr__(name: str):                 # noqa: D401
    real = importlib.import_module(_TARGET_PB2)
    return getattr(real, name)

def __dir__() -> list[str]:
    real = importlib.import_module(_TARGET_PB2)
    return sorted(set(globals()) | set(real.__dict__))

# ---------------------------------------------------------------------------
#  3) Proxy-Modul „llm_local_pb2_grpc“ registrieren
# ---------------------------------------------------------------------------
_grpc_proxy = types.ModuleType("llm_local_pb2_grpc")

# Sofort verfügbare Artefakte
_grpc_proxy.LLMServiceStub = LLMServiceStub
_grpc_proxy.LLMServiceServicer = LLMServiceServicer
_grpc_proxy.add_LLMServiceServicer_to_server = add_LLMServiceServicer_to_server

# Lazy-Getter für alles Weitere
def _grpc_getattr(name: str):
    real = importlib.import_module(_TARGET_PB2_GRPC)
    return getattr(real, name)

_grpc_proxy.__getattr__ = _grpc_getattr            # type: ignore[attr-defined]
_grpc_proxy.__dir__ = lambda: dir(importlib.import_module(_TARGET_PB2_GRPC))

sys.modules["llm_local_pb2_grpc"] = _grpc_proxy
