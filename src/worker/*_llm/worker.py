# ─────────────────────────────────────────────────────────────
# Prometheus – expose ‘jobs_total’ Counter per Worker
# ─────────────────────────────────────────────────────────────
from prometheus_client import Counter, start_http_server
from pydantic_settings import BaseSettings  

JOBS_CTR = Counter(
    "llm_jobs_total",
    "Zahl erfolgreich verarbeiteter Jobs",
    ["worker"],
)
# jeder Worker bekommt eigenen Metrics-Port (groß = 9201, klein = 9200)
METRICS_PORT = 9201 if __name__.endswith("big_llm") else 9200
start_http_server(METRICS_PORT)
