import http.server
import socketserver
import threading
import time
import pytest

from llm_local.orchestrator.prom_exporter import start_prometheus_exporter


def test_start_prometheus_exporter_port_in_use(capsys):
    try:
        srv = socketserver.TCPServer(("0.0.0.0", 8000), http.server.SimpleHTTPRequestHandler)
    except OSError:
        pytest.skip("Port 8000 already in use")

    thread = threading.Thread(target=srv.serve_forever, daemon=True)
    thread.start()
    try:
        time.sleep(0.1)
        start_prometheus_exporter(8000)
    finally:
        srv.shutdown()
        srv.server_close()
        thread.join()

    captured = capsys.readouterr().out
    assert "kann Port 8000 nicht binden" in captured