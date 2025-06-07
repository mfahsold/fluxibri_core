from pathlib import Path

import pytest

from fluxibri.orchestrator.node_registry import NodeEntry, NodeRegistry


def test_load_missing_file(tmp_path: Path):
    reg = NodeRegistry(tmp_path / "nodes.yaml")
    assert reg.list_nodes() == []


def test_register_and_persist(tmp_path: Path):
    path = tmp_path / "nodes.yaml"
    reg = NodeRegistry(path)
    reg.register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")

    # reload from disk to verify persistence
    reg2 = NodeRegistry(path)
    assert reg2.list_nodes() == [NodeEntry("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")]


def test_validation(tmp_path: Path):
    reg = NodeRegistry(tmp_path / "nodes.yaml")
    with pytest.raises(
        ValueError,
        match="invalid IP address 999.1.1.1: octet 999 out of range",
    ):
        reg.register("bad", "999.1.1.1", "00:11:22:33:44:55")
    with pytest.raises(ValueError):
        reg.register("bad2", "192.168.0.3", "nope")
