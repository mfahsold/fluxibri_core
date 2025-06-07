import sys

import pytest

from fluxibri import __main__ as main_mod


@pytest.mark.cli
def test_agent_entry(monkeypatch, capsys):
    calls = {}

    def fake_response(prompt: str, conversation_id: str) -> str:
        calls["prompt"] = prompt
        calls["conversation_id"] = conversation_id
        return "MOCKED"

    monkeypatch.setattr("fluxibri.agent.generate_agent_response", fake_response)
    monkeypatch.setattr(
        sys,
        "argv",
        ["fluxibri", "agent", "--conversation-id", "test", "hello"],
        raising=False,
    )

    main_mod.main()

    out = capsys.readouterr().out.strip()
    assert out == "MOCKED"
    assert calls == {"prompt": "hello", "conversation_id": "test"}
