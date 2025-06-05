"""Minimal client sending a Ping RPC to a running gRPC server."""

import grpc
import llm_local_pb2_grpc
import llm_local_pb2
channel = grpc.insecure_channel('localhost:50051')
stub = llm_local_pb2_grpc.LLMServiceStub(channel)
print(stub.Ping(llm_local_pb2.PingRequest()).msg)
