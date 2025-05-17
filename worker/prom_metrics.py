# llama_local/worker/prom_metrics.py
import os
from prometheus_client import Counter, start_http_server

def init_prometheus(worker_name: str, default_port: int) -> Counter:
    port = int(os.getenv("PROM_PORT_BASE", default_port))
    while True:
        try:
            start_http_server(port)
            break
        except OSError:
            port += 1                         # nächsten freien Port probieren
    return Counter(
        "llm_jobs_total",
        "Zahl erfolgreich verarbeiteter Jobs",
        ["worker"],
    ).labels(worker=worker_name)
