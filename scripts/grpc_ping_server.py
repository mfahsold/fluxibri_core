import grpc, llm_local_pb2_grpc, llm_local_pb2
from concurrent.futures import ThreadPoolExecutor

class PingServicer(llm_local_pb2_grpc.LLMServiceServicer):
    def Ping(self, request, context):
        return llm_local_pb2.PingReply(msg="pong from gRPC")

def serve():
    server = grpc.server(ThreadPoolExecutor(max_workers=2))
    llm_local_pb2_grpc.add_LLMServiceServicer_to_server(PingServicer(), server)
    server.add_insecure_port('[::]:50051')
    server.start(); server.wait_for_termination()

if __name__ == "__main__":
    serve()
