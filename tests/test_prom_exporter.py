import http.server
import socketserver
import threading
import time

from llm_local.orchestrator.prom_exporter import start_prometheus_exporter
from llm_local.common.metrics_init import init_metrics


def test_start_prometheus_exporter_port_in_use(capsys, free_port):
    port = free_port
    srv = socketserver.TCPServer(("0.0.0.0", port), http.server.SimpleHTTPRequestHandler)

    thread = threading.Thread(target=srv.serve_forever, daemon=True)
    thread.start()
    try:
        time.sleep(0.1)
        start_prometheus_exporter(port)
    finally:
        srv.shutdown()
        srv.server_close()
        thread.join()

    captured = capsys.readouterr().out
    assert f"kann Port {port} nicht binden" in captured


def test_start_prometheus_exporter_env_var(monkeypatch, capsys, free_port):
    monkeypatch.setenv("PROM_PORT", str(free_port))
    import importlib

    import llm_local

    importlib.reload(llm_local)
    init_metrics()
    captured = capsys.readouterr().out
    assert f"Port {free_port}" in captured
