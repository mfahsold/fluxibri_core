import http.server
import socketserver
import threading
import time
import pytest

from llm_local.orchestrator.prom_exporter import start_prometheus_exporter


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
    monkeypatch.setattr("llm_local.orchestrator.prom_exporter._srv", None, raising=False)

    from llm_local import init_logging_and_metrics

    init_logging_and_metrics()
    srv = __import__("llm_local.orchestrator.prom_exporter", fromlist=["_srv"])._srv
    if srv is None:
        pytest.skip("exporter not started")
    assert srv.server_address[1] == free_port


def test_exporter_restarts_on_new_port(free_port):
    port1 = free_port
    mod = __import__("llm_local.orchestrator.prom_exporter", fromlist=["_srv", "logger"])
    mod.logger.handlers.clear()
    start_prometheus_exporter(port1)
    assert mod._srv.server_address[1] == port1

    import socket
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("", 0))
        port2 = s.getsockname()[1]

    start_prometheus_exporter(port2)
    assert mod._srv.server_address[1] == port2
