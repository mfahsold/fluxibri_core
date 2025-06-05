import http.server
import socketserver
import threading
import time
from urllib.request import urlopen

from llm_local.orchestrator.prom_exporter import start_prometheus_exporter


def test_start_prometheus_exporter_port_in_use(capsys, free_port):
    port = free_port
    srv = socketserver.TCPServer(
        ("0.0.0.0", port), http.server.SimpleHTTPRequestHandler
    )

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

    from llm_local import init_logging_and_metrics

    init_logging_and_metrics()

    captured = capsys.readouterr().out
    assert captured.count(f"[prom_exporter] Stub läuft auf Port {free_port}") >= 1


def test_exporter_restarts_on_new_port(capsys, free_port):
    port1 = free_port
    start_prometheus_exporter(port1)
    out1 = capsys.readouterr().out
    assert f"[prom_exporter] Stub läuft auf Port {port1}" in out1

    import socket

    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("", 0))
        port2 = s.getsockname()[1]

    start_prometheus_exporter(port2)
    out2 = capsys.readouterr().out
    assert f"[prom_exporter] Stub läuft auf Port {port2}" in out2


def test_metrics_endpoint_returns_values(free_port):
    start_prometheus_exporter(free_port)

    from llm_local.common import metrics

    metrics.reset_metrics()
    metrics.record_request()
    metrics.record_error()
    body = urlopen(f"http://127.0.0.1:{free_port}/metrics").read().decode()
    assert "requests_count" in body
    assert "errors_count" in body
