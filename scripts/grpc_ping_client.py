import grpc, llm_local_pb2_grpc, llm_local_pb2
channel = grpc.insecure_channel('localhost:50051')
stub = llm_local_pb2_grpc.LLMServiceStub(channel)
print(stub.Ping(llm_local_pb2.PingRequest()).msg)
