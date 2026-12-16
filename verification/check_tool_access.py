"""Compare Lean's authorization predicate with the interactive executor."""

import argparse
from itertools import product
import json
from pathlib import Path
import subprocess

from fluxibri.tool_access import ToolAccess
from fluxibri.tool_catalog import ALLOWED_TOOLS, PRIVATE_RESULT_TOOLS, PUBLIC_TOOLS


def cases():
    for name, valid in (("web_search", {"query": "fixture"}), ("current_time", {}),
                        ("note_read", {"name": "fixture"}), ("browser_open", {"url": "https://example.test/"}),
                        ("unknown", {})):
        names = frozenset({name})
        for available, granted, offered, next_step, valid_args, privacy, closed in product((False, True), repeat=7):
            fixture = {"privacy": privacy, "closed": closed, "action": {
                "available": available and name in ALLOWED_TOOLS, "granted": granted,
                "offered": offered, "atNextStep": next_step, "validArguments": valid_args,
                "outbound": name in PUBLIC_TOOLS, "privateResult": name in PRIVATE_RESULT_TOOLS}}
            scope = ToolAccess(names if available else frozenset(), names if granted else frozenset(),
                               private_context=privacy, closed=closed)
            try:
                scope.prepare(name, valid if valid_args else [],
                              offered=names if offered else frozenset(),
                              next_tool="" if next_step else "web_fetch")
            except ValueError:
                accepted = False
            else:
                accepted = True
                assert scope.private_context == (privacy or name in PRIVATE_RESULT_TOOLS)
            yield fixture, accepted


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean")
    args = parser.parse_args()
    fixtures = list(cases())
    result = subprocess.run(
        [args.lean, "--error=warning", "--run", "ToolAccess.lean"],
        cwd=Path(__file__).resolve().parent,
        input="".join(json.dumps(item) + "\n" for item, _ in fixtures),
        text=True, stdout=subprocess.PIPE, timeout=60, check=False,
    )
    if result.returncode:
        raise SystemExit(result.stdout or result.returncode)
    outcomes = [json.loads(line) for line in result.stdout.splitlines()]
    if outcomes != [expected for _, expected in fixtures]:
        raise SystemExit("Lean and Python disagree on tool authorization")
    print(f"Lean tool authorization proofs checked. Python agreed on {len(fixtures)} cases.")


if __name__ == "__main__":
    main()
