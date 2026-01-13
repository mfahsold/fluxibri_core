#!/usr/bin/env python3
import grpc
import sys
import os
import json
import logging
from concurrent import futures

# Add the generated proto files to the path
# This assumes the script is run from the root of the fluxibri_core directory
proto_path = os.path.join(os.getcwd(), 'proto/fluxibri/orchestrator')
sys.path.insert(0, proto_path)

try:
    import grpc_api_pb2
    import grpc_api_pb2_grpc
except ImportError:
    logging.error(f"Could not import generated protobuf files. Searched in: {proto_path}")
    logging.error("Please ensure you have run the protoc compiler for the orchestrator proto.")
    sys.exit(1)


# Configure logging
logging.basicConfig(level=logging.INFO, stream=sys.stdout, format='%(asctime)s - LIVE_TEST - %(levelname)s - %(message)s')

def run_test():
    """Connects to the axera-worker and sends inference requests."""
    try:
        channel = grpc.insecure_channel('localhost:9002')
        stub = grpc_api_pb2_grpc.WorkerStub(channel)
        logging.info("Successfully connected to axera-worker at localhost:9002")
    except Exception as e:
        logging.error(f"Failed to create gRPC channel or stub: {e}")
        return

    # 1. Test NPU inference
    try:
        logging.info("--- Sending NPU Inference Request ---")
        npu_request = grpc_api_pb2.InferenceRequest(model="axera-test", prompt="hello from npu")
        npu_response = stub.Process(npu_request)
        logging.info(f"✅ NPU SUCCESS: Response: '{npu_response.response}'")
    except grpc.RpcError as e:
        logging.error(f"❌ NPU FAILED: {e.code()} - {e.details()}")

    # 2. Test CPU inference (simulated)
    try:
        logging.info("--- Sending CPU Inference Request ---")
        cpu_request = grpc_api_pb2.InferenceRequest(model="cpu-test", prompt="hello from cpu")
        cpu_response = stub.Process(cpu_request)
        logging.info(f"✅ CPU SUCCESS: Response: '{cpu_response.response}'")
    except grpc.RpcError as e:
        logging.error(f"❌ CPU FAILED: {e.code()} - {e.details()}")

if __name__ == '__main__':
    logging.info("Starting live inference test harness...")
    run_test()
    logging.info("Test harness finished.")
