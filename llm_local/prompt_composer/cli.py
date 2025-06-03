# llm_local/prompt_composer/cli.py
"""
Einfaches CLI für llm_local (ohne Selbst-Import!).
– Ruft generate_response() aus orchestrator.core auf.
– Kann Flags --big / --langchain entgegennehmen.
"""

import argparse
import sys
from typing import List

from llm_local.orchestrator.core import generate_response


def _parse_args(argv: List[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="llm_local CLI")
    parser.add_argument("-b", "--big", action="store_true", help="Nutze Big-Model")
    parser.add_argument(
        "--langchain",
        action="store_true",
        help="LangChain-Retriever statt LlamaIndex nutzen",
    )
    parser.add_argument("prompt", nargs="*", help="Prompt-Text")
    return parser.parse_args(argv[1:])


def main() -> None:
    args = _parse_args(sys.argv)
    prompt = " ".join(args.prompt) if args.prompt else input("Prompt: ")

    answer = generate_response(
        prompt, use_big_model=args.big, use_langchain=args.langchain
    )
    print(answer)


if __name__ == "__main__":
    main()
