# tests/orchestrator/test_prometheus_exporter.py

import threading
import time
import requests
import pytest

# Annahme: prom_exporter.py startet einen HTTP-Server auf Port 8000 (oder konfigurierbar)
from llm_local.orchestrator.prom_exporter import start_prometheus_exporter

@pytest.fixture(scope="module")
def prometheus_server():
    """
    Startet den Prometheus-Exporter in einem Background-Thread.
    Standard-Port: 8000
    """
    t = threading.Thread(target=start_prometheus_exporter, kwargs={"port":8000}, daemon=True)
    t.start()
    # Kurz warten, bis der Server läuft
    time.sleep(1)
    yield
    # Der Thread ist daemon, endet automatisch beim Beenden des Tests

def test_metrics_endpoint(prometheus_server):
    """
    Prüft, dass der Prometheus-Exporter unter /metrics zumindest
    einen Text mit Metric-Header liefert.
    """
    r = requests.get("http://localhost:8000/metrics")
    assert r.status_code == 200
    text = r.text
    assert "# HELP" in text or "# TYPE" in text
