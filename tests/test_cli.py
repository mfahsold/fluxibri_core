import sys
import builtins

import pytest

from fluxibri.prompt_composer import cli
from fluxibri.workshop import load_tagline
from hypothesis import given, strategies as st, settings, HealthCheck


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
@pytest.mark.cli
def test_prompt_composer_cli(monkeypatch, flags, prompt_args, expect_exit, capsys):
    """Run the CLI with edge prompts and various flag combinations."""

    def fake_response(*_a, **_kw) -> str:
        return "HALLO WELT"

    monkeypatch.setattr("fluxibri.orchestrator.core.generate_response", fake_response)
    monkeypatch.setattr(cli, "generate_response", fake_response)

    argv = ["fluxibri.prompt_composer.cli", *flags, *prompt_args]
    monkeypatch.setattr(sys, "argv", argv, raising=False)

    if expect_exit:
        with pytest.raises(SystemExit):
            cli.main()
        return

    if prompt_args == [""]:
        monkeypatch.setattr(builtins, "input", lambda *_: "PLACEHOLDER")

    cli.main()

    captured = capsys.readouterr()
    lines = [
        line
        for line in captured.out.splitlines()
        if not line.startswith("[prom_exporter]")
    ]
    cleaned_output = "\n".join(lines).strip()
    assert cleaned_output == "HALLO WELT"


@given(
    prompt=st.text(min_size=0, max_size=50),
    flags=st.lists(st.sampled_from(["--big", "--langchain"]), unique=True, max_size=2),
)
@settings(
    max_examples=10,
    suppress_health_check=[HealthCheck.function_scoped_fixture],
)
@pytest.mark.cli
def test_prompt_composer_cli_property(monkeypatch, prompt, flags, capsys):
    """Fuzz CLI with random prompts and flag combinations."""

    monkeypatch.setattr(
        "fluxibri.orchestrator.core.generate_response",
        lambda *_a, **_kw: "DUMMY",
    )
    monkeypatch.setattr(cli, "generate_response", lambda *_a, **_kw: "DUMMY")

    argv = ["fluxibri.prompt_composer.cli", *flags]
    if prompt:
        argv.append(prompt)
    monkeypatch.setattr(sys, "argv", argv, raising=False)

    if not prompt:
        monkeypatch.setattr(builtins, "input", lambda *_: "x")

    cli.main()
    captured = capsys.readouterr()
    assert "DUMMY" in captured.out


@pytest.mark.cli
def test_load_tagline_repo_fallback(monkeypatch, tmp_path):
    """``load_tagline`` should locate the README outside the CWD."""

    monkeypatch.chdir(tmp_path)
    tagline = load_tagline()
    assert "Cloudless by default" in tagline
