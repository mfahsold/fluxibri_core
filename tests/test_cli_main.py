import sys

from fluxibri import __main__ as flux_main


def test_cleanup_invokes_script(monkeypatch):
    """CLI should pass flags to ``cleanup_env.main``."""

    captured = {}

    def fake_cleanup(args=None):
        captured["args"] = args

    monkeypatch.setattr(flux_main.cleanup_env, "main", fake_cleanup)
    monkeypatch.setattr(sys, "argv", ["fluxibri", "cleanup", "-f", "--prune-volumes"], raising=False)

    flux_main.main()

    assert captured["args"] == ["--force", "--prune-volumes"]
