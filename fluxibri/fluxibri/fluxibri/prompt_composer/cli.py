# fluxibri/prompt_composer/cli.py
"""Command line interface for Fluxibri.

* Parses the ``-b``/``--big`` and ``--langchain`` flags.
* Reads the prompt either from the remaining CLI arguments or interactively via
  ``input()``.
* Prints the answer from ``orchestrator.core.generate_response``.
"""

from __future__ import annotations

import argparse
import sys
from typing import List

from fluxibri.orchestrator.core import generate_response


def _parse_args(argv: List[str]) -> argparse.Namespace:
    """Parse CLI flags and prompt text and return the resulting namespace.

    The command line supports ``--big``/``-b`` to use the large model and
    ``--langchain`` to enable the LangChain retriever. Any additional arguments
    are treated as the prompt text.

    Returns an :class:`argparse.Namespace` with ``big`` and ``langchain``
    booleans as well as ``prompt`` containing the remaining tokens.
    """

    parser = argparse.ArgumentParser("fluxibri CLI")
    parser.add_argument(
        "-b",
        "--big",
        action="store_true",
        help="Use the large model (worker_big)",
    )
    parser.add_argument(
        "--langchain",
        action="store_true",
        help="Use the LangChain retriever instead of LlamaIndex",
    )
    parser.add_argument("prompt", nargs="*", help="Prompt text")
    return parser.parse_args(argv[1:])


def main() -> None:
    """Run the CLI and print the generated response."""

    args = _parse_args(sys.argv)
    prompt = " ".join(args.prompt) if args.prompt else input("Prompt: ")

    answer = generate_response(
        prompt,
        _use_big_model=args.big,
        use_langchain=args.langchain,
    )
    print(answer, flush=True)


if __name__ == "__main__":  # pragma: no cover
    main()
