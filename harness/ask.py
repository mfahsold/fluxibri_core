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
from contextlib import ExitStack, contextmanager, suppress
import json
import os
from pathlib import Path
import re
import shutil
import sys
import tempfile
import threading
import urllib.error
import urllib.request
import uuid

_REPO = Path(__file__).resolve().parents[1]
if str(_REPO) not in sys.path:
    sys.path.insert(0, str(_REPO))

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import default_gate_url, default_socket
from fluxibri.presentation import explain_http_reply
from fluxibri.prompts import ask_system_prompt
from fluxibri.calibration import load as load_calibration
from fluxibri.skills import for_turn as skills_for_turn
from fluxibri.task_profile import plan_turn
from fluxibri.tool_intent import ToolIntent
from fluxibri.tools import FLUXIBRI_TOOL_NAMES, FluxibriToolbox, safe_note_name
from fluxibri.work_checkpoint import (checkpoint, confirm_step, prepare_step, remaining_steps,
                                      work_prompt)
from fluxibri.work_recall import continuation_topic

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


class WorkUnavailable(Exception):
    pass


@contextmanager
def _text_work_session(question, turn, enabled):
    if not enabled:
        yield None
        return
    client = ControlClient(default_socket())
    try:
        sid = client.call("session.create", kind="text")["id"]
    except (FileNotFoundError, ConnectionRefusedError):
        yield None
        return
    except ApiError as error:
        if error.code == "bad_request" and "only voice sessions" in error.message:
            yield None
            return
        raise WorkUnavailable from error
    except OSError as error:
        raise WorkUnavailable from error

    def call(method, **params):
        try:
            return client.call(method, session_id=sid, turn=turn, **params)
        except (ApiError, OSError) as error:
            raise WorkUnavailable from error

    try:
        state = call("session.start")
        if state["lifecycle"] != "active":
            raise WorkUnavailable
        with ExitStack() as stack:
            try:
                stack.enter_context(client.attach(sid))
            except (ApiError, OSError) as error:
                raise WorkUnavailable from error
            call("session.transcript", transcript=question)
            yield call
    finally:
        with suppress(WorkUnavailable):
            call("session.end")


def _select_work(owner, topic):
    if owner is None:
        raise WorkUnavailable
    params = ({"topic": "", "candidate_ids": [topic]}
              if re.fullmatch(r"s_[a-f0-9]{12}/[\w-]{1,64}", topic) else {"topic": topic})
    result = owner("session.work_recall", **params)
    if result["status"] == "match":
        work = checkpoint(result.get("work"))
        if work is not None:
            return work
        raise WorkUnavailable
    if result["status"] == "ambiguous":
        print("Welche Aufgabe möchtest du fortsetzen? Nenne das Thema oder die Aufgaben-ID.")
        for choice in result["choices"]:
            print(f"  {choice['request']} [{choice['id']}]")
    elif result["status"] == "busy":
        print("Diese Aufgabe läuft gerade in einer anderen Unterhaltung.")
    else:
        print("Ich finde dazu keinen gespeicherten Arbeitsstand. Nenne mir das Thema.")
    return None


def _report_note(path, progress):
    if not path.is_file():
        return f"Für diese Aufgabe wurde {path.name} gespeichert. Ich finde die Datei gerade nicht."
    if progress:
        try:
            words = len(path.read_text(encoding="utf-8").split())
            print(f"Gespeicherte Notiz mit {words} Wörtern\n{path}", file=sys.stderr, flush=True)
        except (OSError, UnicodeError):
            pass
    return f"Die Notiz ist gespeichert.\n{path}"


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
                        help="ohne gespeichertes Gedächtnis oder Arbeitsstand fragen")
    parser.add_argument("--runner", choices=("pi", "chat"),
                        default=os.environ.get("FLUXIBRI_ASK_RUNNER", "pi"),
                        help="pi (Standard): gemeinsamer Pi-Harness; chat: direkter OpenAI-Aufruf")
    parser.add_argument("--pi-bin", default=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                        help="Pfad zum optionalen Pi-Programm")
    parser.add_argument("--progress", action="store_true",
                        help="Arbeitsschritte und erzeugte Notizen auf stderr anzeigen")
    parser.add_argument("--resume", nargs="?", const="", metavar="THEMA_ODER_ID",
                        help="eine gespeicherte Aufgabe fortsetzen")
    arguments = parser.parse_args(argv)
    question = " ".join(arguments.question).strip()
    if not question and arguments.resume is None:
        parser.error("Frage fehlt: python3 harness/ask.py \"...\"")
    if arguments.resume is not None and question:
        parser.error("Gib entweder eine Frage oder --resume mit einem Thema an.")
    topic = arguments.resume if arguments.resume is not None else continuation_topic(question)
    if topic is not None and (arguments.no_memory or arguments.runner != "pi"):
        print("Zum Fortsetzen brauchst du den Pi-Assistenten mit eingeschaltetem Gedächtnis.")
        return 1
    tool_names = tuple(name for name in FLUXIBRI_TOOL_NAMES
                       if not arguments.no_memory or not name.startswith("memory_"))
    intent = ToolIntent()
    lowered = question.lower()
    plan = plan_turn(question, calibration=load_calibration(),
                     operator_model=arguments.model or "",
                     tools=tool_names if arguments.runner == "pi" else (),
                     required_tool=intent._tool_for_turn(lowered),
                     capability_only=intent.capability_only(lowered))
    turn = "t_" + uuid.uuid4().hex[:12]
    persist = not arguments.no_memory and bool(plan.work_steps or topic is not None)
    try:
        with _text_work_session(question or topic or "Fahre fort.", turn, persist) as owner:
            if topic is not None:
                work = _select_work(owner, topic)
                if work is None:
                    return 1
                if not remaining_steps(work):
                    path = Path(FluxibriToolbox().notes_dir) / work["note"]
                    answer = _report_note(path, arguments.progress)
                    with suppress(WorkUnavailable):
                        owner("session.answer", answer=answer)
                    print(answer)
                    return 0 if path.is_file() else 1
                plan = plan_turn(work["request"], tools=tool_names,
                                 operator_model=arguments.model or "",
                                 work_steps=remaining_steps(work))
            elif plan.work_steps:
                work = checkpoint({"origin_turn": turn, "request": question,
                                   "steps": plan.work_steps})
                if owner is not None:
                    work = checkpoint(owner("session.work_checkpoint", checkpoint=work).get("work"))
                if work is None:
                    raise WorkUnavailable
            else:
                work = None
            return _answer(arguments, question, tool_names, plan, work, owner, topic is not None)
    except WorkUnavailable:
        print("Der Arbeitsstand ist gerade nicht verfügbar. Versuche es später noch einmal.")
        return 1


def _answer(arguments, question, tool_names, plan, work, owner, resuming):
    chosen_model = arguments.model or os.environ.get("FLUXIBRI_ASK_MODEL") or plan.model
    if arguments.progress:
        if resuming and work["evidence"]:
            message = "Fluxibri verwendet die vorhandenen Quellen …"
        elif plan.prepare and work:
            message = "Fluxibri bereitet die Websuche vor …"
        else:
            message = "Fluxibri denkt nach …"
        print(message, file=sys.stderr, flush=True)
    memory = _load_memory(arguments)
    task = work["request"] if work else question
    prompt = work_prompt(work) if resuming else question
    if memory is not None and not resuming:
        block = memory.context_block(question, budget_tokens=MEMORY_BUDGET_TOKENS)
        if block:
            prompt = block + "\n\n---\n\n" + question
    loaded_skills = skills_for_turn(task, plan.requirement,
                                  forced_tool=plan.tools[0] if plan.tools else "")
    if loaded_skills.text:
        prompt += "\n\n" + loaded_skills.text
    incomplete = False
    if arguments.runner == "pi":
        from pi_adapter import PiError, PiRpcSession, PiTimeout
        from pi_tool_bridge import PiToolBridge
        # Text Q&A may search, read a source and write a note in one turn;
        # managed voice keeps the single-round latency budget.
        os.environ.setdefault("FLUXIBRI_PI_TOOL_ROUNDS", "3")
        # The same household tools as voice, from the same catalog. The Pi
        # extension registers them; this bridge executes them in Python.
        # Same grounding rule as voice after a web tool: the model must not
        # turn snippets into invented facts just because the medium is text.
        toolbox = FluxibriToolbox(gate_url=arguments.url, memory=memory,
                                  source_label="ask", grounded_web=True)
        written = []
        pending = list(plan.tools)
        tool_lock = threading.Lock()
        finished = threading.Event()

        def execute_tool(name, args, heard):
            nonlocal work
            with tool_lock:
                if plan.tools_disabled or name not in tool_names:
                    return "werkzeug-fehler: Dieses Werkzeug ist für die Anfrage nicht verfügbar."
                if finished.is_set():
                    return "werkzeug-fehler: Die Aufgabe ist abgeschlossen."
                if work:
                    try:
                        args = prepare_step(work, name, args, durable=owner is not None)
                    except ValueError as error:
                        return "werkzeug-fehler: " + str(error)
                elif pending and name != pending[0]:
                    return "werkzeug-fehler: Der nächste Schritt ist %s." % pending[0]
                if arguments.progress:
                    label = {"web_search": "sucht im Netz", "web_fetch": "liest eine Quelle",
                             "note_write": "speichert die Notiz"}.get(name)
                    if label:
                        print("Fluxibri " + label + " …", file=sys.stderr, flush=True)
                output = toolbox.run_tool(name, args, heard=task if work else heard)
                if output.startswith("werkzeug-fehler:"):
                    return output
                if work:
                    try:
                        confirmed = confirm_step(work, name, args, output)
                    except ValueError as error:
                        return "werkzeug-fehler: " + str(error)
                    if owner is not None:
                        try:
                            saved = checkpoint(owner("session.work_checkpoint",
                                                     checkpoint=confirmed).get("work"))
                            if saved is None:
                                raise WorkUnavailable
                            confirmed = saved
                        except WorkUnavailable:
                            if not confirmed["note"]:
                                return "werkzeug-fehler: Der Arbeitsstand konnte nicht gesichert werden."
                            print("Die Notiz wurde gespeichert. Der Arbeitsstand konnte nicht gesichert werden.",
                                  file=sys.stderr, flush=True)
                    work = confirmed
                if pending and name == pending[0]:
                    pending.pop(0)
                if name == "note_write" and output.startswith("geschrieben: "):
                    note = work["note"] if work else safe_note_name(args.get("name", ""))
                    written.append(Path(toolbox.notes_dir) / note)
                if work and name == "web_search" and arguments.progress:
                    print("Fluxibri wertet die Suchergebnisse aus …", file=sys.stderr, flush=True)
                return output

        bridge_dir = Path(tempfile.mkdtemp(prefix="fluxibri-ask-tools-"))
        bridge = PiToolBridge(bridge_dir / "tools.sock", execute_tool)
        try:
            bridge.start()
            with PiRpcSession(
                    gate_url=arguments.url, job_class="interactive",
                    model=chosen_model or "agent",
                    tools=tool_names, tool_socket=bridge.path,
                    system_prompt=ask_system_prompt(),
                    binary=arguments.pi_bin, timeout=arguments.timeout) as session:
                options = plan.pi_options()
                if chosen_model != plan.model:
                    options.pop("prefer_small", None)
                result = session.prompt(prompt, **options)
            status, payload, headers = 200, {
                "choices": [{"message": {"content": result["text"]}}]}, {}
        except PiError as error:
            status = error.status if error.status >= 400 else 0
            kind = ("timeout" if isinstance(error, PiTimeout) else
                    "power" if status == 503 else
                    "unavailable" if status == 0 else "upstream")
            payload = {"error": {"type": kind, "message": str(error)}}
            headers = {"Retry-After": error.retry_after} if error.retry_after else {}
        finally:
            finished.set()
            bridge.close()
            # Keep the attachment/claim until any tool already in flight has finished.
            with tool_lock:
                pass
            shutil.rmtree(bridge_dir, ignore_errors=True)
        if arguments.progress:
            if status == 200 and result.get("served_model"):
                print("Antwortmodell: " + result["served_model"],
                      file=sys.stderr, flush=True)
            for path in dict.fromkeys(written):
                _report_note(path, arguments.progress)
        if work and work["note"]:
            path = Path(toolbox.notes_dir) / work["note"]
            status, payload, headers = 200, {"choices": [{"message": {
                "content": _report_note(path, False)}}]}, {}
            incomplete = not path.is_file()
        elif status == 200 and pending:
            incomplete = True
            payload = {"choices": [{"message": {
                "content": ("Die Notiz wurde noch nicht gespeichert." if work else
                            "Ich konnte das erforderliche Werkzeug nicht erfolgreich ausführen.")}}]}
        if work and owner is not None and pending:
            message = ("Die Quellen sind gespeichert." if work["evidence"] else
                       "Der Auftrag ist gespeichert.")
            print(message + " Du kannst später fortfahren.", file=sys.stderr, flush=True)
        elif work and work["evidence"] and pending and arguments.progress:
            print("Die Suche ist abgeschlossen. Die Notiz wurde noch nicht gespeichert.",
                  file=sys.stderr, flush=True)
    else:
        status, payload, headers = post_chat(arguments.url, prompt,
                                             timeout=arguments.timeout,
                                             model=chosen_model or None,
                                             required_tier=plan.floor)
    answer = friendly(status, payload, headers)
    print(answer)
    if owner is not None and status == 200:
        with suppress(WorkUnavailable):
            owner("session.answer", answer=answer)
    if memory is not None and status == 200 and not incomplete:
        # One episode per answered question; refusals teach nothing worth
        # recalling. The journal keeps the human's words, not the injected
        # block — recall must return what was asked, not what was reminded.
        memory.append({"kind": "ask", "prompt": question or task,
                       "summary": answer[:300]})
    return 0 if status == 200 and not incomplete else 1


if __name__ == "__main__":
    sys.exit(main())
