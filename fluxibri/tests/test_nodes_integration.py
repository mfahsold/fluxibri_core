import subprocess
from pathlib import Path

import pytest
import yaml

from fluxibri.orchestrator import grpc_api_pb2
from fluxibri.orchestrator import service_impl
from fluxibri.energy import hooks

NODES_FILE = Path(__file__).with_name("nodes.yaml")


@pytest.fixture(scope="session")
def nodes() -> dict:
    return yaml.safe_load(NODES_FILE.read_text())


def _ping(ip: str) -> bool:
    cmd = ["ping", "-c", "1", "-W", "1", ip]
    return subprocess.run(cmd, stdout=subprocess.DEVNULL).returncode == 0


@pytest.mark.integration
def test_nodes_reachable(nodes):
    for name, data in nodes.items():
        assert _ping(data["ip"]), f"{name} not reachable"


@pytest.mark.integration
def test_wakeworker_rpc(nodes, monkeypatch):
    impl = service_impl.LLMServiceImpl()
    called: list[tuple[str, str]] = []

    def fake_wake(ip: str, mac: str, port: int = 9) -> bool:
        called.append((ip, mac))
        return True

    monkeypatch.setattr(hooks, "wake_worker", fake_wake)

    for _, data in nodes.items():
        req = grpc_api_pb2.WakeWorkerRequest(ip=data["ip"], mac=data["mac"])
        resp = impl.WakeWorker(req)
        assert resp.awake is True
        assert called[-1] == (data["ip"], data["mac"])
