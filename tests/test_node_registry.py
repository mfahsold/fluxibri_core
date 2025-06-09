from pathlib import Path
import logging
import os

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


def test_load_invalid_yaml(tmp_path: Path, caplog):
    """Invalid nodes in YAML should be skipped with a warning."""
    path = tmp_path / "nodes.yaml"
    path.write_text(
        "\n".join(
            [
                "good:",
                "  ip: 192.168.0.2",
                "  mac: AA:BB:CC:DD:EE:FF",
                "bad_ip:",
                "  ip: 999.1.1.1",
                "  mac: 00:11:22:33:44:55",
                "bad_mac:",
                "  ip: 192.168.0.3",
                "  mac: invalid",
                "junk: some text",
                "bad_obj:",
                "  ip: 192.168.0.4",
                "  nonsense: 123",
            ]
        ),
        encoding="utf-8",
    )

    with caplog.at_level(logging.WARNING):
        reg = NodeRegistry(path)

    nodes = reg.list_nodes()
    assert nodes == [NodeEntry("good", "192.168.0.2", "AA:BB:CC:DD:EE:FF")]
    assert any("Ignoring invalid node" in r.getMessage() for r in caplog.records)


def test_malformed_yaml_warning(tmp_path: Path, caplog) -> None:
    """Parsing errors should trigger a warning."""
    path = tmp_path / "nodes.yaml"
    path.write_text("foo: [\nbar: baz\n", encoding="utf-8")

    with caplog.at_level(logging.WARNING):
        reg = NodeRegistry(path)

    assert reg.list_nodes() == []
    assert any(
        "Failed to parse YAML" in r.getMessage() and str(path) in r.getMessage()
        for r in caplog.records
    )


def test_save_error_cleanup(tmp_path: Path, monkeypatch, caplog):
    path = tmp_path / "nodes.yaml"
    reg = NodeRegistry(path)
    reg.register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")

    def boom(_src, _dst):
        raise OSError("boom")

    monkeypatch.setattr(os, "replace", boom)
    tmp = path.with_suffix(".tmp")
    with caplog.at_level(logging.ERROR):
        reg.save()
    assert not tmp.exists()
    assert any("unable to save node registry" in r.getMessage() for r in caplog.records)
