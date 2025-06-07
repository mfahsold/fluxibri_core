import sys

import pytest

from fluxibri import __main__ as flux_main


def test_main_unknown_command(monkeypatch, capsys):
    """Unknown command should print usage and exit."""
    monkeypatch.setattr(sys, "argv", ["fluxibri", "unknown"], raising=False)
    with pytest.raises(SystemExit):
        flux_main.main()
    captured = capsys.readouterr()
    assert "usage:" in captured.err
    assert "fluxibri" in captured.err
