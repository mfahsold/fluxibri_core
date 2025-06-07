from fluxibri.common import settings


def test_orchestrator_port_from_yaml(tmp_path, monkeypatch):
    infra = tmp_path / "infra"
    infra.mkdir()
    (infra / "ports.yaml").write_text("orchestrator_grpc_port: 5555\n", encoding="utf-8")

    monkeypatch.setattr(settings, "BASE_DIR", tmp_path)
    monkeypatch.setattr(settings.Settings, "BASE_DIR", tmp_path)

    assert settings.Settings().ORCHESTRATOR_GRPC_PORT == 5555


def test_orchestrator_port_invalid_data(tmp_path, monkeypatch):
    infra = tmp_path / "infra"
    infra.mkdir()
    (infra / "ports.yaml").write_text("orchestrator_grpc_port: invalid\n", encoding="utf-8")

    monkeypatch.setattr(settings, "BASE_DIR", tmp_path)
    monkeypatch.setattr(settings.Settings, "BASE_DIR", tmp_path)

    assert settings.Settings().ORCHESTRATOR_GRPC_PORT == 50051
