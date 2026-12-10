#!/usr/bin/env python3
"""Ask the household one question — the friendly front door for people who
do not want to learn curl.

    python3 harness/ask.py "Was ist der Plan für heute?"
    python3 harness/ask.py --voice          # one voice turn (needs a running voice stack)

Everything the gate refuses is translated into one honest sentence instead
of an HTTP error. Only the standard library; German by choice — this is the
message a person in this house reads.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import sys
import tempfile
import urllib.error
import urllib.request

_REPO = Path(__file__).resolve().parents[1]
if str(_REPO) not in sys.path:
    sys.path.insert(0, str(_REPO))

from fluxibri.config import default_gate_url
from fluxibri.presentation import explain_http_reply
from fluxibri.prompts import ask_system_prompt
from fluxibri.calibration import choose_tier, load as load_calibration
from fluxibri.skills import for_turn as skills_for_turn
from fluxibri.task_profile import exceeds, required_tier
from fluxibri.tools import FLUXIBRI_TOOL_NAMES, FluxibriToolbox

DEFAULT_URL = default_gate_url()
MEMORY_BUDGET_TOKENS = 600  # ask is a front door, not a document: facts+recall fit beside it
DEFAULT_CHAT_TIMEOUT = 600.0  # match the Powergate text-channel deadline
SYSTEM_PROMPT = ask_system_prompt()


def _load_memory(arguments):
    """The shared eternal memory, unless the caller opts out. Same
    resolution as scheduler: the default dir, one place."""
    if arguments.no_memory:
        return None
    from memory import Memory, default_dir
    return Memory(os.path.expanduser(arguments.memory_dir or default_dir()))


def gate_decision(base):
    """The gate's current text verdict, or {} when it cannot be read."""
    try:
        with urllib.request.urlopen(base.rstrip("/") + "/power", timeout=8) as response:
            return (json.loads(response.read()) or {}).get("decision") or {}
    except (OSError, ValueError):
        return {}


def post_chat(base, question, timeout=DEFAULT_CHAT_TIMEOUT, model=None,
              required_tier=""):
    payload = {"messages": [
        {"role": "system", "content": ask_system_prompt()},
        {"role": "user", "content": question},
    ]}
    # Naming is routing (gate contract): a model the table knows rides to its
    # channel; an unnamed ask takes whatever the verdict deems affordable.
    if model:
        payload["model"] = model
    body = json.dumps(payload).encode("utf-8")
    headers = {"Content-Type": "application/json"}
    if required_tier:
        # The declared floor: the gate refuses instead of silently serving a
        # weaker model when the sun cannot pay for it.
        headers["X-Required-Tier"] = required_tier
    request = urllib.request.Request(
        base.rstrip("/") + "/v1/chat/completions",
        data=body, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, json.loads(response.read().decode("utf-8")), {}
    except urllib.error.HTTPError as error:
        try:
            payload = json.loads(error.read().decode("utf-8"))
        except ValueError:
            payload = {}
        retry = error.headers.get("Retry-After") if error.headers else None
        return error.code, payload, {"Retry-After": retry}
    except (urllib.error.URLError, OSError, TimeoutError) as error:
        # A missing local Powergate is an expected operational failure, not a
        # traceback. Distinguish a slow local model from a dead gate.
        reason = getattr(error, "reason", error)
        reason_text = str(reason).casefold()
        kind = ("timeout" if isinstance(reason, TimeoutError)
                or "timed out" in reason_text or "timeout" in reason_text
                else "unavailable")
        return 0, {"error": {"type": kind, "message": str(reason)}}, {}


def friendly(status, payload, headers):
    """One honest sentence per gate refusal, in the language of the house."""
    return explain_http_reply(status, payload, headers)


def main(argv=None):
    parser = argparse.ArgumentParser(description="Frag das Haus eine Frage.")
    parser.add_argument("question", nargs="*", help="deine Frage")
    parser.add_argument("--url", default=DEFAULT_URL)
    parser.add_argument("--model", default=None,
                        help="Routing erzwingen, z.B. omarchy:qwen3-4b-llamacpp "
                             "(Default: das Tor lässt sich das Modell aussuchen)")
    parser.add_argument("--timeout", type=float, default=DEFAULT_CHAT_TIMEOUT,
                        help="Sekunden auf die Antwort warten (Standard: 600, "
                             "entspricht dem lokalen Powergate-Textlimit)")
    parser.add_argument("--memory-dir", default=None,
                        help="Journal + Fakten (Default: $FLUXIBRI_MEMORY oder "
                             "tasks/memory, derselbe Speicher wie der Loop)")
    parser.add_argument("--no-memory", action="store_true",
                        help="ohne Gedächtnis fragen: weder abrufen noch anhängen")
    parser.add_argument("--runner", choices=("pi", "chat"),
                        default=os.environ.get("FLUXIBRI_ASK_RUNNER", "pi"),
                        help="pi (Standard): gemeinsamer Pi-Harness; chat: direkter OpenAI-Aufruf")
    parser.add_argument("--pi-bin", default=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                        help="Pfad zum optionalen Pi-Programm")
    arguments = parser.parse_args(argv)
    question = " ".join(arguments.question).strip()
    if not question:
        parser.error("Frage fehlt: python3 harness/ask.py \"...\"")
    # Task prior, then the gate's own verdict: an explicit --model is an
    # operator override and carries no declared floor. Otherwise a heavy task
    # gets the gate's model when the sun pays for it, and says so honestly when
    # it does not.
    requirement = choose_tier(required_tier(question), load_calibration())
    chosen_model = arguments.model
    gate_required = "" if arguments.model else requirement.tier
    if not arguments.model and requirement.tier == "large":
        decision = gate_decision(arguments.url)
        granted = str(decision.get("tier") or "")
        if granted and not exceeds(requirement.tier, granted):
            chosen_model = str(decision.get("model") or "") or None
        elif granted:
            print("Hinweis: Für diese Aufgabe wäre das große Modell nötig; "
                  "die Sonne erlaubt gerade nur %s. Die Antwort bleibt kurz."
                  % granted, file=sys.stderr)
            gate_required = ""
    memory = _load_memory(arguments)
    prompt = question
    if memory is not None:
        block = memory.context_block(question, budget_tokens=MEMORY_BUDGET_TOKENS)
        if block:
            prompt = block + "\n\n---\n\n" + question
    loaded_skills = skills_for_turn(question, requirement)
    if loaded_skills.text:
        prompt += "\n\n" + loaded_skills.text
    if arguments.runner == "pi":
        from pi_adapter import PiError, PiRpcSession
        from pi_tool_bridge import PiToolBridge
        # Text Q&A may search, read a source and write a note in one turn;
        # managed voice keeps the single-round latency budget.
        os.environ.setdefault("FLUXIBRI_PI_TOOL_ROUNDS", "3")
        # The same household tools as voice, from the same catalog. The Pi
        # extension registers them; this bridge executes them in Python.
        tool_names = FLUXIBRI_TOOL_NAMES
        if arguments.no_memory:
            tool_names = tuple(name for name in tool_names
                               if not name.startswith("memory_"))
        # Same grounding rule as voice after a web tool: the model must not
        # turn snippets into invented facts just because the medium is text.
        toolbox = FluxibriToolbox(gate_url=arguments.url, memory=memory,
                                  source_label="ask", grounded_web=True)
        bridge_dir = Path(tempfile.mkdtemp(prefix="fluxibri-ask-tools-"))
        bridge = PiToolBridge(
            bridge_dir / "tools.sock",
            lambda name, args, heard: toolbox.run_tool(name, args, heard=heard))
        try:
            bridge.start()
            with PiRpcSession(
                    gate_url=arguments.url, job_class="interactive",
                    model=(chosen_model
                           or os.environ.get("FLUXIBRI_ASK_MODEL", "agent")),
                    tools=tool_names, tool_socket=bridge.path,
                    system_prompt=ask_system_prompt(),
                    binary=arguments.pi_bin, timeout=arguments.timeout) as session:
                result = session.prompt(prompt, required_tier=gate_required)
            status, payload, headers = 200, {
                "choices": [{"message": {"content": result["text"]}}]}, {}
        except PiError as error:
            status = error.status
            kind = ("power" if status == 503 else
                    "unavailable" if status == 0 else "upstream")
            payload = {"error": {"type": kind, "message": str(error)}}
            headers = {"Retry-After": error.retry_after} if error.retry_after else {}
        finally:
            bridge.close()
            shutil.rmtree(bridge_dir, ignore_errors=True)
    else:
        status, payload, headers = post_chat(arguments.url, prompt,
                                             timeout=arguments.timeout,
                                             model=chosen_model,
                                             required_tier=gate_required)
    answer = friendly(status, payload, headers)
    print(answer)
    if memory is not None and status == 200:
        # One episode per answered question; refusals teach nothing worth
        # recalling. The journal keeps the human's words, not the injected
        # block — recall must return what was asked, not what was reminded.
        memory.append({"kind": "ask", "prompt": question,
                       "summary": answer[:300]})
    return 0 if status == 200 else 1


if __name__ == "__main__":
    sys.exit(main())
