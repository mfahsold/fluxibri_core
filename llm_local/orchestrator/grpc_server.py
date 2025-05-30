"""
Lauf-fähiger Stub-gRPC-Server.
Antwortet auf Ping & Generate, blockiert im CLI-Modus,
gibt aber das Server-Objekt zurück (hilfreich für Tests).
"""
import logging
from concurrent import futures
import grpc

from . import grpc_api_pb2 as pb2
from . import grpc_api_pb2_grpc as pb2_grpc

# --------------------------------------------------------------------
# Servicer
# --------------------------------------------------------------------
class _LLMServicer(pb2_grpc.LLMServiceServicer):
    def Ping(self, request, context):                       # noqa: N802
        return pb2.PingReply(msg="pong")

    def Generate(self, request, context):                   # noqa: N802
            job_id = str(uuid4())
            queue = "jobs.big" if request.use_big else "jobs.small"
            r.rpush(queue, json.dumps({"id": job_id, "prompt": request.prompt}))
            # busy-poll – später via Pub/Sub; jetzt simpel
            t0 = time.time()
            while (resp := r.get(f"result:{job_id}")) is None:
                time.sleep(0.05)
                if time.time() - t0 > 5:
                    context.abort(grpc.StatusCode.DEADLINE_EXCEEDED, "LLM timeout")
            return llm_local_pb2.GenerateReply(text=resp.decode())

# --------------------------------------------------------------------
# Bootstrap-Funktion
# --------------------------------------------------------------------
def serve_grpc(
    redis_client=None,
    host: str = "0.0.0.0",
    port: int = 50051,
    wait: bool = True,
):
    """
    Startet den gRPC-Server.
    • wait=True   →  sofort starten & blockierend warten   (CLI / Produktiv)
    • wait=False  →  nur Server-Objekt zurückgeben; das Test-Skript
                     entscheidet selbst, wann .start() und .stop() aufgerufen
                     werden.
    """
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    pb2_grpc.add_LLMServiceServicer_to_server(_LLMServicer(), server)
    server.add_insecure_port(f"{host}:{port}")

    if wait:                                   # ❶ neu / geändert
        server.start()
        logging.info("gRPC-Stub läuft auf %s:%d", host, port)
        server.wait_for_termination()
    else:
        logging.info(
            "gRPC-Stub initialisiert (wait=False) – Aufrufer muss .start() "
            "selbst ausführen",
        )
    return server

