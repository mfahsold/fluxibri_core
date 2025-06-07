import sys
from types import ModuleType

from tests.helpers.cli_runner import run_cli


def test_run_cli_capture_and_restore(monkeypatch):
    module = ModuleType("dummy")

    def main():
        print("ARG:" + " ".join(sys.argv[1:]))

    module.main = main

    original = sys.argv.copy()
    out = run_cli(module, ["a", "b"])

    assert out.strip() == "ARG:a b"
    assert sys.argv == original


def test_run_cli_passes_arguments():
    module = ModuleType("dummy2")
    received = []

    def main():
        received.extend(sys.argv[1:])

    module.main = main

    run_cli(module, ["x", "y"])

    assert received == ["x", "y"]
