"""Locust load test hitting the gRPC orchestrator.

The test spawns lightweight users that call the ``GenerateStream`` RPC of the
LLMService to measure streaming latency and memory usage.  After the run it
prints a small report containing the p95 latency and current RSS of the test
process.
"""

from locust import User, task, events, between
import grpc
import time
import os
import psutil
from llm_local.orchestrator import grpc_api_pb2_grpc, grpc_api_pb2
from llm_local.common.settings import Settings


class GRPCUser(User):
    wait_time = between(0.1, 0.3)

    def on_start(self):
        """Create the gRPC stub once per user."""
        settings = Settings()  # load orchestrator defaults
        host = os.getenv("GRPC_HOST", "127.0.0.1")
        port = int(os.getenv("GRPC_PORT", settings.ORCHESTRATOR_GRPC_PORT))
        self._target = f"{host}:{port}"
        self.channel = grpc.insecure_channel(self._target)  # connect to ORC
        self.stub = grpc_api_pb2_grpc.LLMServiceStub(self.channel)

    @task
    def generate_stream(self):
        """Call the streaming RPC and fire Locust events."""
        request = grpc_api_pb2.GenerateRequest(
            prompt="loadtest",
            max_tokens=5,
            temperature=0.0,
        )
        start = time.time()  # measure latency
        try:
            for _ in self.stub.GenerateStream(request):
                pass  # discard tokens
            total = (time.time() - start) * 1000
            events.request_success.fire(
                request_type="grpc",
                name="GenerateStream",
                response_time=total,
                response_length=0,
            )
        except grpc.RpcError as err:
            total = (time.time() - start) * 1000
            events.request_failure.fire(
                request_type="grpc",
                name="GenerateStream",
                response_time=total,
                response_length=0,
                exception=err,
            )


@events.test_stop.add_listener
def report(environment, **_kw):
    """Output aggregated latency and memory usage after the test."""
    p95 = environment.stats.total.get_current_response_time_percentile(0.95)  # 95th percentile
    rss = psutil.Process().memory_info().rss / 1024 ** 2  # Resident set size in MB
    print(f"p95 latency: {p95:.2f} ms, memory usage: {rss:.1f} MB")
