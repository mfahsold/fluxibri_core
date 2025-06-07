import sys

import pytest

from fluxibri.workshop import __main__ as ws_main


@pytest.mark.parametrize("args,expect_stream", [([], False), (["--stream"], True)])
@pytest.mark.cli
def test_workshop_entry(monkeypatch, args, expect_stream):
    called = {
        "simple": False,
        "stream": False,
    }

    def fake_simple(*_a, **_kw):
        called["simple"] = True

    async def fake_stream(*_a, **_kw):
        called["stream"] = True

    monkeypatch.setattr(ws_main, "run_simple_workshop", fake_simple)
    monkeypatch.setattr(ws_main, "run_stream_workshop", fake_stream)

    monkeypatch.setattr(sys, "argv", ["fluxibri.workshop", *args], raising=False)
    ws_main.main()

    assert called["stream"] is expect_stream
    assert called["simple"] is not expect_stream
