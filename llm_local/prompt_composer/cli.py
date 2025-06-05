# llm_local/prompt_composer/cli.py
"""
Kommando-Zeilen-Interface für llm_local.

* Parst Flags  –b/--big  und  --langchain
* Holt den Prompt entweder aus den restlichen CLI-Args
  oder interaktiv via  input()
* Gibt die Antwort von  orchestrator.core.generate_response  aus.
"""

from __future__ import annotations

import argparse
import sys
from typing import List

from llm_local.orchestrator.core import generate_response
from llm_local.common.metrics_init import init_metrics


def _parse_args(argv: List[str]) -> argparse.Namespace:
    """Parse CLI flags and prompt text and return the resulting namespace.

    The command line supports ``--big``/``-b`` to use the large model and
    ``--langchain`` to enable the LangChain retriever. Any additional arguments
    are treated as the prompt text.

    Returns an :class:`argparse.Namespace` with ``big`` and ``langchain``
    booleans as well as ``prompt`` containing the remaining tokens.
    """

    p = argparse.ArgumentParser("llm_local CLI")
    p.add_argument("-b", "--big", action="store_true",
                   help="Großes Modell (worker_big) verwenden")
    p.add_argument("--langchain", action="store_true",
                   help="LangChain-Retriever statt LlamaIndex nutzen")
    p.add_argument("prompt", nargs="*", help="Prompt-Text")
    return p.parse_args(argv[1:])


def main() -> None:
    args = _parse_args(sys.argv)
    init_metrics()
    prompt = " ".join(args.prompt) if args.prompt else input("Prompt: ")

    answer = generate_response(
        prompt,
        use_big_model=args.big,
        use_langchain=args.langchain,
    )
    print(answer, flush=True)


if __name__ == "__main__":  # pragma: no cover
    main()
