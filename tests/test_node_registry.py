from pathlib import Path

from fluxibri.orchestrator.node_registry import NodeRegistry


def test_load_missing_file(tmp_path: Path):
    reg = NodeRegistry(tmp_path / "nodes.yaml")
    assert reg.list_nodes() == []


def test_register_and_persist(tmp_path: Path):
    path = tmp_path / "nodes.yaml"
    reg = NodeRegistry(path)
    reg.register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")
    # reload from disk
    reg2 = NodeRegistry(path)
    assert len(reg2.list_nodes()) == 1
    entry = reg2.list_nodes()[0]
    assert entry.name == "n1"
    assert entry.ip == "192.168.0.2"
    assert entry.mac == "AA:BB:CC:DD:EE:FF"


def test_validation(tmp_path: Path):
    reg = NodeRegistry(tmp_path / "nodes.yaml")
    try:
        reg.register("bad", "999.1.1.1", "00:11:22:33:44:55")
    except ValueError:
        pass
    else:
        assert False, "invalid IP should raise"
    try:
        reg.register("bad2", "192.168.0.3", "nope")
    except ValueError:
        pass
    else:
        assert False, "invalid MAC should raise"
