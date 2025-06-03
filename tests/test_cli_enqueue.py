# tests/test_cli_enqueue.py

import sys
import pytest
from io import StringIO

import builtins

from llm_local.prompt_composer.cli import main as cli_main

def test_cli_no_args(monkeypatch, capsys):
    """
    Wenn kein Prompt per CLI-Args übergeben, fragt main() via input() nach.
    Wir simulieren input() und prüfen die Ausgabe.
    """
    # Simuliere user input → "TestPrompt"
    monkeypatch.setattr(builtins, "input", lambda _: "TestPrompt")
    # Stelle sicher, dass sys.argv nur das Programm selbst enthält (keine zusätzlichen Args)
    monkeypatch.setattr(sys, "argv", ["pytest"])
    # CLI starten – gibt per print Ausgabe
    cli_main()
    captured = capsys.readouterr()
    # Erwartung: Der Rückgabewert (generate_response) wurde in uppercase ausgegeben
    assert "TESTPROMPT" in captured.out

def test_cli_with_args(monkeypatch, capsys):
    """
    Wenn ein Prompt via CLI-Args übergeben wird, soll keine input()-Abfrage erfolgen.
    Wir patchen generate_response(), damit nur ein bekanntes Ergebnis kommt.
    """
    from llm_local.orchestrator.core import generate_response

    # Patch generate_response, damit es <prompt> zur Uppercase umwandelt
    monkeypatch.setattr("llm_local.orchestrator.core.generate_response",
                        lambda prompt, use_big_model=False: prompt.upper())

    # Simuliere sys.argv mit CLI-Arg: ["pytest", "hello world"]
    monkeypatch.setattr(sys, "argv", ["pytest", "hello", "world"])
    cli_main()
    captured = capsys.readouterr()
    assert "HELLO WORLD" in captured.out
