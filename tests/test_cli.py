import sys

import pytest

from llm_local.prompt_composer import cli


@pytest.mark.parametrize("flag", ["--big", "--langchain"])
def test_prompt_composer_cli(monkeypatch, flag, capsys):
    """Run the CLI with different flags and a stubbed response."""

    def fake_response(*_a, **_kw) -> str:
        return "HALLO WELT"

    monkeypatch.setattr("llm_local.orchestrator.core.generate_response", fake_response)
    monkeypatch.setattr(cli, "generate_response", fake_response)

    monkeypatch.setattr(
        sys,
        "argv",
        ["llm_local.prompt_composer.cli", flag, "Hallo", "Welt"],
        raising=False,
    )

    cli.main()

    captured = capsys.readouterr()
    lines = [line for line in captured.out.splitlines() if not line.startswith("[prom_exporter]")]
    cleaned_output = "\n".join(lines).strip()
    assert cleaned_output == "HALLO WELT"
