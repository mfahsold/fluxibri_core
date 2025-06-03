"""
Sehr schlanker Prometheus-Exporter-Stub.

* Singleton-Server auf Port 8000
* Gibt immer einen Gauge-Dummy zurück
"""

from __future__ import annotations

import http.server
import socket
import socketserver
import threading
import time
from urllib.request import urlopen

__all__ = ["start_prometheus_exporter"]

_METRICS_BODY = b"# HELP dummy Always 1\n# TYPE dummy gauge\ndummy 1\n"
_srv: socketserver.TCPServer | None = None   # Singleton-Handle


class _MetricsHandler(http.server.BaseHTTPRequestHandler):  # noqa: D101
    def do_GET(self):  # noqa: N802
        if self.path != "/metrics":
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.send_header("Content-Length", str(len(_METRICS_BODY)))
        self.end_headers()
        self.wfile.write(_METRICS_BODY)

    def log_message(self, *_a, **_kw):  # quiet
        pass


def _port_alive(port: int) -> bool:
    """Kurzer Self-Test: antwortet etwas auf /metrics?"""
    try:
        with urlopen(f"http://127.0.0.1:{port}/metrics", timeout=0.5) as resp:
            return resp.status == 200
    except Exception:
        return False


def start_prometheus_exporter(port: int = 8000):
    """
    Startet genau einen Exporter.  Wenn der Port bereits belegt ist,
    aber ein valider Exporter antwortet, wird nichts weiter getan.
    """
    global _srv
    if _srv and _port_alive(port):
        print("[prom_exporter] bereits aktiv", flush=True)
        return

    class _TCP(socketserver.TCPServer):
        allow_reuse_address = True

    try:
        _srv = _TCP(("0.0.0.0", port), _MetricsHandler)
    except OSError:
        # Port belegt, aber noch kein gültiger Exporter → Warten & Test
        time.sleep(0.2)
        if _port_alive(port):
            print("[prom_exporter] bereits aktiv", flush=True)
            return
        raise  # wirklicher Fehler – lässt Tests scheitern

    threading.Thread(target=_srv.serve_forever, daemon=True).start()
    print(f"[prom_exporter] Stub läuft auf Port {port}", flush=True)
