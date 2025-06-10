import sys

import pytest
from hypothesis import given, strategies as st, settings, HealthCheck

from fluxibri import __main__ as main_mod


@given(
    prompt=st.text(min_size=1, max_size=20),
    host=st.one_of(st.none(), st.sampled_from(["127.0.0.1", "example.com"])),
    port=st.one_of(st.none(), st.integers(min_value=1000, max_value=65000)),
)
@settings(max_examples=5, suppress_health_check=[HealthCheck.function_scoped_fixture])
@pytest.mark.cli
def test_run_stream_cli(monkeypatch, capsys, prompt, host, port):
    calls = {}

    def fake_channel(target: str):
        calls["target"] = target

        class DummyChannel:
            pass

        return DummyChannel()

    def fake_generate_stream(self, request):
        calls["prompt"] = request.prompt
        yield main_mod.grpc_api_pb2.GenerateResponse(output_text="TOK", eos=False)
        yield main_mod.grpc_api_pb2.GenerateResponse(output_text="", eos=True)

    class DummyStub:
        def __init__(self, channel):
            calls["channel"] = channel

        GenerateStream = fake_generate_stream

    monkeypatch.setattr(main_mod.grpc, "insecure_channel", fake_channel)
    monkeypatch.setattr(main_mod.grpc_api_pb2_grpc, "LLMServiceStub", DummyStub)

    argv = ["fluxibri", "run"]
    if host is not None:
        argv.extend(["--host", host])
    if port is not None:
        argv.extend(["--port", str(port)])
    argv.append(prompt)
    monkeypatch.setattr(sys, "argv", argv, raising=False)

    main_mod.main()

    captured = capsys.readouterr().out
    assert "TOK" in captured

    expected_host = host or "localhost"
    expected_port = port or main_mod.Settings().ORCHESTRATOR_GRPC_PORT
    assert calls["target"] == f"{expected_host}:{expected_port}"
    assert calls["prompt"] == prompt
