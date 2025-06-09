import grpc
from pathlib import Path

import pytest

from fluxibri import init_logging_and_metrics
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc
from fluxibri.orchestrator.grpc_server import run_server
from tests.conftest import bg_process


def test_register_and_list(monkeypatch, tmp_path: Path, free_port):
    nodes_file = tmp_path / "nodes.yaml"
    monkeypatch.setenv("NODES_FILE", str(nodes_file))

    host = "127.0.0.1"
    port = free_port

    init_logging_and_metrics()
    with bg_process(run_server, host=host, port=port):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = grpc_api_pb2_grpc.NodeRegistryStub(channel)
        req = grpc_api_pb2.RegisterNodeRequest(name="n1", ip="192.168.0.2", mac="AA:BB:CC:DD:EE:FF")
        resp = stub.RegisterNode(req)
        assert resp.ok is True

        list_resp = stub.ListNodes(grpc_api_pb2.ListNodesRequest())
        assert any(
            n.name == "n1" and n.ip == "192.168.0.2" and n.mac == "AA:BB:CC:DD:EE:FF"
            for n in list_resp.nodes
        )


def test_invalid_ip(monkeypatch, tmp_path: Path, free_port):
    nodes_file = tmp_path / "nodes.yaml"
    monkeypatch.setenv("NODES_FILE", str(nodes_file))

    host = "127.0.0.1"
    port = free_port

    init_logging_and_metrics()
    with bg_process(run_server, host=host, port=port):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = grpc_api_pb2_grpc.NodeRegistryStub(channel)
        with pytest.raises(grpc.RpcError) as exc:
            stub.RegisterNode(
                grpc_api_pb2.RegisterNodeRequest(
                    name="bad", ip="999.1.1.1", mac="AA:BB:CC:DD:EE:FF"
                )
            )
        assert exc.value.code() == grpc.StatusCode.INVALID_ARGUMENT


def test_heartbeat(monkeypatch, tmp_path: Path, free_port):
    nodes_file = tmp_path / "nodes.yaml"
    monkeypatch.setenv("NODES_FILE", str(nodes_file))

    host = "127.0.0.1"
    port = free_port

    init_logging_and_metrics()
    with bg_process(run_server, host=host, port=port):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = grpc_api_pb2_grpc.NodeRegistryStub(channel)

        stub.RegisterNode(
            grpc_api_pb2.RegisterNodeRequest(
                name="n1", ip="192.168.0.2", mac="AA:BB:CC:DD:EE:FF"
            )
        )

        resp = stub.Heartbeat(grpc_api_pb2.NodeHeartbeatRequest(name="n1"))
        assert resp.ok is True

        missing = stub.Heartbeat(grpc_api_pb2.NodeHeartbeatRequest(name="nope"))
        assert missing.ok is False
