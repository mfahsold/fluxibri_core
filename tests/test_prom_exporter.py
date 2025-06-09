import http.server
import socketserver
import threading
import time
from urllib.request import urlopen

from fluxibri.orchestrator.prom_exporter import (
    start_prometheus_exporter,
    stop_prometheus_exporter,
)


def test_start_prometheus_exporter_port_in_use(caplog, free_port):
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
    stop_prometheus_exporter()

    assert any(f"kann Port {port} nicht binden" in rec.getMessage() for rec in caplog.records)


def test_start_prometheus_exporter_env_var(monkeypatch, caplog, free_port):
    monkeypatch.setenv("PROM_PORT", str(free_port))

    from fluxibri import init_logging_and_metrics

    init_logging_and_metrics()

    assert (
        sum(1 for rec in caplog.records if f"Stub läuft auf Port {free_port}" in rec.getMessage())
        >= 1
    )
    stop_prometheus_exporter()


def test_exporter_restarts_on_new_port(caplog, free_port):
    port1 = free_port
    start_prometheus_exporter(port1)
    msgs1 = [rec.getMessage() for rec in caplog.records]
    assert any(f"Stub läuft auf Port {port1}" in msg for msg in msgs1)
    caplog.clear()

    import socket

    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("", 0))
        port2 = s.getsockname()[1]

    start_prometheus_exporter(port2)
    msgs2 = [rec.getMessage() for rec in caplog.records]
    assert any(f"Stub läuft auf Port {port2}" in msg for msg in msgs2)
    stop_prometheus_exporter()


def test_exporter_second_start_logs_running(caplog, free_port):
    """Starting the exporter twice should reuse the running instance."""
    port = free_port

    start_prometheus_exporter(port)
    threads_after_first = threading.active_count()
    caplog.clear()

    start_prometheus_exporter(port)
    msgs = [rec.getMessage() for rec in caplog.records]

    assert any("bereits aktiv" in msg for msg in msgs)
    assert not any("Stub läuft auf Port" in msg for msg in msgs)
    assert threading.active_count() == threads_after_first
    stop_prometheus_exporter()


def test_metrics_endpoint_returns_values(free_port):
    start_prometheus_exporter(free_port)

    from fluxibri.common import metrics

    metrics.reset_metrics()
    metrics.record_request()
    metrics.record_error()
    body = urlopen(f"http://127.0.0.1:{free_port}/metrics").read().decode()
    assert "requests_count" in body
    assert "errors_count" in body
    stop_prometheus_exporter()


def test_exporter_stop_frees_port(free_port):
    start_prometheus_exporter(free_port)
    stop_prometheus_exporter()
    start_prometheus_exporter(free_port)
    stop_prometheus_exporter()
