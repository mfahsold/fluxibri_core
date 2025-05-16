# llama_local/worker/prom_metrics.py
from prometheus_client import Counter, start_http_server
from importlib import import_module

def init_prometheus(worker_name: str, port: int) -> Counter:
    start_http_server(port)
    return Counter(
        "llm_jobs_total",
        "Zahl erfolgreich verarbeiteter Jobs",
        ["worker"],
    ).labels(worker=worker_name)
