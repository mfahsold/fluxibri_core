"""
Prometheus-Helper – ein Counter + Mini-HTTP-Server pro Worker.
Wird von allen Worker-Modulen importiert.
"""
import os
from prometheus_client import Counter, start_http_server

def init_prometheus(worker_name: str, default_port: int):
    """Initialisiert Counter & HTTP-Endpoint (erstes freies Port ≥ default_port)."""
    port = int(os.getenv("PROM_PORT_BASE", default_port))
    while True:
        try:
            start_http_server(port)
            break
        except OSError:            # Port belegt → nächsten probieren
            port += 1
    return Counter(
        "llm_jobs_total",
        "Zahl erfolgreich verarbeiteter Jobs",
        ["worker"],
    ).labels(worker=worker_name)
