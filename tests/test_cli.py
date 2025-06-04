import sys
import builtins

import pytest

from llm_local.prompt_composer import cli


@pytest.mark.parametrize(
    "flags",
    [["--big"], ["--langchain"], ["--big", "--langchain"]],
)
@pytest.mark.parametrize(
    "prompt_args,expect_exit",
    [
        ([""], False),
        (["x" * 200], False),
        (["--unknown"], True),
    ],
)
def test_prompt_composer_cli(monkeypatch, flags, prompt_args, expect_exit, capsys):
    """Run the CLI with edge prompts and various flag combinations."""

    def fake_response(*_a, **_kw) -> str:
        return "HALLO WELT"

    monkeypatch.setattr("llm_local.orchestrator.core.generate_response", fake_response)
    monkeypatch.setattr(cli, "generate_response", fake_response)

    argv = ["llm_local.prompt_composer.cli", *flags, *prompt_args]
    monkeypatch.setattr(sys, "argv", argv, raising=False)

    if expect_exit:
        with pytest.raises(SystemExit):
            cli.main()
        return

    if prompt_args == [""]:
        monkeypatch.setattr(builtins, "input", lambda *_: "PLACEHOLDER")

    cli.main()

    captured = capsys.readouterr()
    lines = [line for line in captured.out.splitlines() if not line.startswith("[prom_exporter]")]
    cleaned_output = "\n".join(lines).strip()
    assert cleaned_output == "HALLO WELT"
