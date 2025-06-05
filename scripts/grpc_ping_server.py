"""Tiny gRPC server used for ping tests against Redis-backed workers."""

import grpc
import logging
from concurrent import futures
from redis import Redis
from . import grpc_api_pb2 as pb2, grpc_api_pb2_grpc as pb2_grpc  # auto-gen

class LLMServicer(pb2_grpc.LLMServiceServicer):
    """Minimal service implementing ``Ping`` and ``Generate`` RPCs."""

    def __init__(self, redis: Redis) -> None:
        self.r = redis

    def Ping(self, request, context):
        return pb2.PingReply(msg="pong")

    def Generate(self, request, context):
        job_id = self.r.incr("seq.job")
        self.r.lpush("jobs.small", {"id": job_id, "prompt": request.prompt})
        # block bis Ergebnis da ist (max 10 s)
        res = self.r.blpop(f"result:{job_id}", timeout=10)
        text = res[1].decode() if res else "[timeout]"
        return pb2.TextResponse(text=text)

def serve_grpc(redis: Redis, host="0.0.0.0", port: int = 50051) -> None:
    """Run a small gRPC server for manual testing."""

    server = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    pb2_grpc.add_LLMServiceServicer_to_server(LLMServicer(redis), server)
    server.add_insecure_port(f"{host}:{port}")
    server.start()
    logging.info("gRPC ready on %s:%s", host, port)
    server.wait_for_termination()
