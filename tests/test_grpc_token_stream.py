# tests/test_grpc_token_stream.py

"""
Test für das gRPC-Streaming von Token-Antworten.
Erwartet einen Worker SmallLPWorker (oder ähnliches), 
der vom gRPC-Server genutzt wird.
"""

import pytest

# Korrigierter Import auf den richtigen Package-Pfad:
from llm_local.llm_service.worker_small import generate as small_generate

# Falls ihr in Zukunft eine Klasse SmallLPWorker habt, 
# würde man importieren: 
# from llm_local.llm_service.worker_small import SmallLPWorker

def test_small_roundtrip_streaming():
    """
    Simuliere eine Anfrage, die den WorkerSmall direkt anspricht 
    und erwarte, dass 'generate' mindestens etwas zurückgibt, 
    wenn der Dummy aktiv ist.
    """
    prompt = "Hello gRPC"
    response = small_generate(prompt, max_tokens=5, temperature=0.5)
    assert isinstance(response, str)
    assert len(response) > 0
