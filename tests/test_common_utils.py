# tests/test_common_utils.py

import pytest
from llm_local.common.metrics import record_request, record_tokens_generated, get_metrics
from llm_local.common.wol import send_magic_packet

def test_metrics_update():
    """
    Testet, dass record_request() und record_tokens_generated() korrekt in die Metriken schreiben.
    """
    # Speichere aktuellen Wert
    initial = get_metrics()['requests_count']
    record_request()
    metrics = get_metrics()
    assert metrics['requests_count'] == initial + 1

    initial_tokens = metrics['total_tokens_generated']
    record_tokens_generated(10)
    assert get_metrics()['total_tokens_generated'] == initial_tokens + 10

def test_wol_invalid_mac():
    """
    Testet, dass send_magic_packet() bei ungültiger MAC-Adresse ValueError wirft.
    """
    with pytest.raises(ValueError):
        send_magic_packet("INVALID_MAC")  # 🔍 :contentReference[oaicite:20]{index=20}
