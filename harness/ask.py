#!/usr/bin/env python3
"""Ask the household one question — the friendly front door for people who
do not want to learn curl.

    python3 harness/ask.py "Was ist der Plan für heute?"
    python3 harness/ask.py --voice          # one voice turn (needs a running voice stack)

Everything the gate refuses is translated into one honest sentence instead
of an HTTP error. Display messages are English. The model speaks the
household language.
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
import time
import threading
import urllib.error
import urllib.request
import uuid

_REPO = Path(__file__).resolve().parents[1]
if str(_REPO) not in sys.path:
    sys.path.insert(0, str(_REPO))

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import AUTO_TEXT_MODEL, default_gate_url, default_socket
from fluxibri.model_output import has_tool_protocol
from fluxibri.presentation import explain_http_reply, is_short_draft
from fluxibri.prompts import ask_system_prompt, capability_prompt, note_instructions
from fluxibri.search_core import dated_opening_request, single_page_url
from fluxibri.calibration import load as load_calibration
from fluxibri.skills import for_turn as skills_for_turn
from fluxibri.task_profile import (MUTATING_TOOLS, browser_requested, browser_target, intent_text, note_append_requested, plan_turn,
                                   prohibits_writes, tool_prohibitions, weather_needs_location)
from fluxibri.tool_catalog import WEB_READ_TOOLS
from fluxibri.tool_intent import ToolIntent
from fluxibri.tools import BROWSER_TOOL, FLUXIBRI_TOOL_NAMES, FluxibriToolbox, safe_note_name
from fluxibri.ui_strings import model_text, t
from fluxibri.work_checkpoint import (checkpoint, confirm_step, dossier_limits, dossier_progress,
                                      prepare_step, remaining_steps, work_prompt)
from fluxibri.work_recall import continuation_topic

from harness.memory_depth import depth_for_grant

DEFAULT_URL = default_gate_url()
DEFAULT_CHAT_TIMEOUT = 600.0  # match the Powergate text-channel deadline
SYSTEM_PROMPT = ask_system_prompt()


def _granted_tokens(arguments):
    """The completion budget behind this turn, which sizes the memory block.

    One cheap read of the verdict the gate is about to give anyway; the
    sampler caches its sample, so this spends no second measurement. A gate
    that is down or refuses returns None and the default depth applies: the
    answer path reports the refusal itself.
    """
    from fluxibri.power import PowerClient
    status = PowerClient(arguments.url, timeout=2.0).status()
    decision = status.get("decision") or {}
    return decision.get("max_tokens") if decision.get("allowed") else None


def _load_memory(arguments):
    """The shared eternal memory, unless the caller opts out. Same
    resolution as scheduler: the default dir, one place."""
    if arguments.no_memory:
        return None
    from memory import Memory, default_dir
    return Memory(os.path.expanduser(arguments.memory_dir or default_dir()))


def post_chat(base, question, timeout=DEFAULT_CHAT_TIMEOUT, model=None,
              required_tier="", system_prompt=None):
    payload = {"messages": [
        {"role": "system", "content": system_prompt or ask_system_prompt()},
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
            return response.status, json.loads(response.read().decode("utf-8")), {
                "X-Power-Model": response.headers.get("X-Power-Model", "")}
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
def _text_work_session(question, turn, enabled, report, *, required=False):
    if not enabled:
        yield None
        return
    client = ControlClient(default_socket())
    try:
        sid = client.call("session.create", kind="text")["id"]
    except (FileNotFoundError, ConnectionRefusedError) as error:
        if required:
            raise WorkUnavailable from error
        yield None
        return
    except ApiError as error:
        if not required and error.code == "bad_request" and "only voice sessions" in error.message:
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
            report(session_id=sid)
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
        print(t("ask.work_choose"))
        for choice in result["choices"]:
            print(f"  {choice['request']} [{choice['id']}]")
    elif result["status"] == "busy":
        print(t("ask.work_busy"))
    else:
        print(t("ask.work_missing"))
    return None


def _report_note(path, progress):
    if not path.is_file():
        return t("ask.saved_note_missing", name=path.name)
    if progress:
        try:
            words = len(path.read_text(encoding="utf-8").split())
            print(t("ask.saved_note_words", words=words, path=path), file=sys.stderr, flush=True)
        except (OSError, UnicodeError):
            pass
    return t("work.draft_saved" if is_short_draft(path) else "work.note_saved") + f"\n{path}"


def main(argv=None):
    parser = argparse.ArgumentParser(description="Ask Fluxibri a question.")
    parser.add_argument("question", nargs="*", help="Your question")
    parser.add_argument("--url", default=DEFAULT_URL)
    parser.add_argument("--model", default=None,
                        help="Choose a model (default: Powergate selects one)")
    parser.add_argument("--timeout", type=float, default=DEFAULT_CHAT_TIMEOUT,
                        help="Seconds to wait for an answer (default: %(default)s)")
    parser.add_argument("--memory-dir", default=None,
                        help="Journal and facts (default: $FLUXIBRI_MEMORY or tasks/memory)")
    parser.add_argument("--no-memory", action="store_true",
                        help="Ask without saved memory or work state")
    parser.add_argument("--runner", choices=("pi", "chat"),
                        default=os.environ.get("FLUXIBRI_ASK_RUNNER", "pi"),
                        help="Use the shared Pi harness (default) or call the OpenAI API directly")
    parser.add_argument("--pi-bin", default=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                        help="Path to the optional Pi executable")
    parser.add_argument("--progress", action="store_true",
                        help="Show progress and generated notes on stderr")
    parser.add_argument("--resume", nargs="?", const="", metavar="TOPIC_OR_ID",
                        help="Continue a saved task")
    parser.add_argument("--result-receipt", type=Path, help=argparse.SUPPRESS)
    parser.add_argument("--question-stdin", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("--record-conversation", action="store_true", help=argparse.SUPPRESS)
    arguments = parser.parse_args(argv)
    receipt = {}

    def report(**fields):
        path = arguments.result_receipt
        if path is not None:
            receipt.update(fields)
            pending = path.with_suffix(".tmp")
            try:
                pending.write_text(json.dumps(receipt, ensure_ascii=False), encoding="utf-8")
                pending.replace(path)
                return True
            except OSError:
                pass  # The answer and the durable workflow can still be used.
        return False

    if arguments.question_stdin and arguments.question:
        parser.error("--question-stdin cannot be combined with a positional question")
    question = (sys.stdin.read() if arguments.question_stdin
                else " ".join(arguments.question)).strip()
    if not question and arguments.resume is None:
        parser.error('Add a question: python3 harness/ask.py "..."')
    if arguments.resume is not None and question:
        parser.error("Give a question or use --resume with a topic.")
    if weather_needs_location(question):
        prompt = t("ask.weather_where")
        if not report(clarification={"prompt": prompt, "field": "Ort"}):
            print(prompt + t("ask.weather_where_hint"))
        return 0
    requested_browser_url = browser_target(question)
    if browser_requested(question) and not requested_browser_url:
        print(t("ask.browser_which"))
        return 0
    if requested_browser_url and arguments.runner != "pi":
        print(t("ask.browser_use_cli"))
        return 1
    topic = arguments.resume if arguments.resume is not None else continuation_topic(question)
    if topic is not None and (arguments.no_memory or arguments.runner != "pi"):
        print(t("ask.work_requires_pi"))
        return 1
    tool_names = ((BROWSER_TOOL,) if requested_browser_url else
                  tuple(name for name in FLUXIBRI_TOOL_NAMES
                        if name != BROWSER_TOOL
                        and (not arguments.no_memory or not name.startswith("memory_"))))
    intent = ToolIntent()
    lowered = question.lower()
    operator_model = (arguments.model or os.environ.get("FLUXIBRI_ASK_MODEL") or "").strip()
    if operator_model == AUTO_TEXT_MODEL:
        operator_model = ""
    plan = plan_turn(question, calibration=load_calibration(),
                     operator_model=operator_model,
                     tools=tool_names if arguments.runner == "pi" else (),
                     required_tool=BROWSER_TOOL if requested_browser_url else intent._tool_for_turn(lowered),
                     capability_only=intent.capability_only(lowered))
    turn = "t_" + uuid.uuid4().hex[:12]
    persist = arguments.record_conversation or (
        not arguments.no_memory and bool(plan.work_steps or topic is not None))
    try:
        with _text_work_session(question or topic or "Fahre fort.", turn, persist, report,
                                required=arguments.record_conversation) as owner:
            if topic is not None:
                work = _select_work(owner, topic)
                if work is None:
                    return 1
                if not question:
                    owner("session.transcript", transcript="Auftrag fortsetzen · " + work["request"])
                if tool_prohibitions(question).intersection(remaining_steps(work)):
                    print(t("ask.work_prohibited_step"))
                    return 1
                if not remaining_steps(work):
                    path = Path(FluxibriToolbox().notes_dir) / work["note"]
                    answer = _report_note(path, arguments.progress)
                    with suppress(WorkUnavailable):
                        owner("session.answer", answer=answer)
                    if not (path.is_file() and report(notes=[path.name])):
                        print(answer)
                    return 0 if path.is_file() else 1
                plan = plan_turn(work["request"], tools=tool_names,
                                 operator_model=operator_model,
                                 work_steps=remaining_steps(work))
            elif plan.work_steps:
                try:
                    size = dossier_limits(question)
                except ValueError:
                    print(t("work.dossier_length_unsupported"))
                    return 1
                if size and owner is None and not arguments.no_memory:
                    raise WorkUnavailable
                work = checkpoint({"origin_turn": turn, "request": question,
                                   "steps": plan.work_steps})
                if owner is not None:
                    work = checkpoint(owner("session.work_checkpoint", checkpoint=work).get("work"))
                if work is None or (size and owner is not None and "dossier" not in work):
                    raise WorkUnavailable
            else:
                work = None
            return _answer(arguments, question, tool_names, plan, work, owner, topic is not None, report)
    except WorkUnavailable:
        print(t("ask.work_state_down"))
        return 1


def _answer(arguments, question, tool_names, plan, work, owner, resuming, report):
    chosen_model = plan.model or AUTO_TEXT_MODEL
    allowed_browser_url = browser_target(question)
    memory = None if allowed_browser_url else _load_memory(arguments)
    task = work["request"] if work else question
    tracked_dossier = work is not None and "dossier" in work
    requested_dates = dated_opening_request(task)
    if arguments.progress:
        if resuming and work["evidence"]:
            message = t("ask.work_reuse_source")
        elif plan.prepare and work:
            message = t("ask.work_prepare_fetch" if plan.tools[0] == "web_fetch"
                        else "ask.work_prepare_search")
        else:
            message = t("ask.thinking")
        print(message, file=sys.stderr, flush=True)
    append_note = not work and note_append_requested(intent_text(task))
    prompt = work_prompt(work) if resuming else question
    system_prompt = ask_system_prompt()
    if plan.tools_disabled:
        system_prompt += "\n\n" + capability_prompt(tool_names if arguments.runner == "pi" else ())
    if memory is not None and not resuming:
        depth = depth_for_grant(_granted_tokens(arguments))
        block = memory.context_block(question, budget_tokens=depth.budget_tokens,
                                     fact_share=depth.fact_share, k=depth.recall_k)
        if block:
            prompt = block + "\n\n---\n\n" + question
    loaded_skills = skills_for_turn(task, plan.requirement,
                                  forced_tool=plan.tools[0] if plan.tools else "")
    if work and not tracked_dossier and (instructions := note_instructions(task)):
        prompt += "\n\n" + instructions
    if append_note and arguments.runner == "pi":
        prompt += "\n\n" + model_text("voice.note_append")
    incomplete = False
    served_model = ""
    simulated_power = False
    unconfirmed_date = False
    browser_receipt = ""
    shown_by_terminal = False
    if arguments.runner == "pi":
        from pi_adapter import PiAborted, PiError, PiRpcSession, PiTimeout
        from pi_tool_bridge import PiToolBridge
        from harness.dossier import DossierError, write_dossier
        from harness.pi_adapter import PiError as WriterPiError, PiTimeout as WriterPiTimeout
        # Text Q&A may search, read a source and write a note in one turn;
        # managed voice keeps the single-round latency budget.
        os.environ.setdefault("FLUXIBRI_PI_TOOL_ROUNDS", "3")  # reported, see pi_adapter
        # The same household tools as voice, from the same catalog. The Pi
        # extension registers them; this bridge executes them in Python.
        # Same grounding rule as voice after a web tool: the model must not
        # turn snippets into invented facts just because the medium is text.
        # The same depth mapping as the memory block and the scheduler: one
        # grant, one shape. document_read reads more of a file on a deep turn.
        turn_depth = depth_for_grant(_granted_tokens(arguments))
        toolbox = FluxibriToolbox(gate_url=arguments.url, memory=memory,
                                  source_label="ask", source_instructions=True,
                                  browser_enabled=bool(allowed_browser_url),
                                  document_depth_fn=lambda: turn_depth)
        written = []
        pending = list(plan.tools)
        source_failed = False
        tool_executed = False
        requested_url = single_page_url(task) if not work and plan.tools == ("web_fetch",) else ""
        tool_lock = threading.Lock()
        finished = threading.Event()

        def execute_tool(name, args, _heard):
            nonlocal work, simulated_power, browser_receipt, source_failed, tool_executed
            with tool_lock:
                if plan.tools_disabled or name in plan.denied_tools or name not in tool_names:
                    return model_text("voice.tool_unavailable")
                if finished.is_set():
                    return "werkzeug-fehler: Die Aufgabe ist abgeschlossen."
                if append_note and name == "note_write":
                    args = {**args, "operation": "append"}
                if name == "web_fetch" and requested_url:
                    args = {**args, "url": requested_url}
                if name == BROWSER_TOOL:
                    if not allowed_browser_url or browser_receipt:
                        return model_text("ask.browser_tool_already_opened")
                    args = {"url": allowed_browser_url}
                if work:
                    try:
                        args = prepare_step(work, name, args, durable=owner is not None)
                    except ValueError as error:
                        return "werkzeug-fehler: " + str(error)
                elif pending and name != pending[0]:
                    return model_text("ask.tool_step_required", tool=pending[0])
                if arguments.progress:
                    key = {"web_search": "ask.tool_web_search", "web_fetch": "ask.tool_web_fetch",
                           "note_write": "ask.tool_note_write", BROWSER_TOOL: "ask.tool_browser"}.get(name)
                    if key:
                        print(t(key), file=sys.stderr, flush=True)
                tool_executed = True
                output = toolbox.run_tool(name, args, heard=task)
                if output.startswith("werkzeug-fehler:"):
                    if name in WEB_READ_TOOLS:
                        source_failed = True
                    return output
                if name == BROWSER_TOOL:
                    browser_receipt = output.split("\nSichtbarer Seitentext:\n", 1)[0]
                if name == "power_status":
                    simulated_power = "Testmodus: AKTIV" in output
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
                                return model_text("ask.work_checkpoint_failed")
                            print(t("ask.note_saved_without_checkpoint"),
                                  file=sys.stderr, flush=True)
                    work = confirmed
                if pending and name == pending[0]:
                    pending.pop(0)
                if name == "note_write" and output.startswith("geschrieben: "):
                    note = work["note"] if work else safe_note_name(args.get("name", ""))
                    written.append(Path(toolbox.notes_dir) / note)
                    report(notes=list(dict.fromkeys(path.name for path in written)))
                if work and name in WEB_READ_TOOLS and arguments.progress:
                    print(t("ask.source_read"), file=sys.stderr, flush=True)
                return output

        bridge_dir = Path(tempfile.mkdtemp(prefix="fluxibri-ask-tools-"))
        bridge = PiToolBridge(bridge_dir / "tools.sock", execute_tool)
        try:
            bridge.start()
            pi_options = plan.pi_options()
            if loaded_skills.text:
                pi_options["turn_instructions"] = loaded_skills.text
            if work and plan.tools[-1:] == ("note_write",):
                pi_options["finish_after_tool"] = "note_write"
            deadline = time.monotonic() + arguments.timeout

            def ask_model(model, options):
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    raise PiTimeout("prompt deadline reached")
                with PiRpcSession(gate_url=arguments.url, job_class="interactive", model=model,
                                  tools=tool_names, tool_socket=bridge.path, system_prompt=system_prompt,
                                  binary=arguments.pi_bin, timeout=remaining) as session:
                    return session.prompt(prompt, **options)

            limit_error = None
            try:
                if tracked_dossier:
                    if pending and pending[0] in WEB_READ_TOOLS:
                        pi_options.pop("followup_tool", None)
                        pi_options["finish_after_tool"] = pending[0]
                        try:
                            ask_model(chosen_model, pi_options)
                        except PiAborted:
                            if not work["evidence"]:
                                raise
                    if work["evidence"] or work["steps"] == ("note_write",):
                        def save_dossier(updated):
                            nonlocal work
                            saved = checkpoint(owner("session.work_checkpoint",
                                                     checkpoint=updated).get("work"))
                            if saved is None:
                                raise WorkUnavailable
                            work = saved
                            return work

                        write_dossier(work, save_dossier, gate_url=arguments.url,
                                      model=chosen_model, binary=arguments.pi_bin, deadline=deadline,
                                      notes_dir=toolbox.notes_dir)
                        pending.clear()
                    result = {"text": ""}
                else:
                    result = ask_model(chosen_model, pi_options)
            except PiError as error:
                if error.error_type != "output_limit":
                    raise
                limit_error = error
                result = {"stop_reason": "length"}
            if (result.get("stop_reason") == "length" and plan.floor == "small"
                    and not allowed_browser_url and not work and not tool_executed
                    and (MUTATING_TOOLS.intersection(tool_names) <= set(plan.denied_tools)
                         or plan.tools_disabled)
                    and time.monotonic() < deadline):
                if arguments.progress:
                    print(t("ask.retry_larger"),
                          file=sys.stderr, flush=True)
                retry_options = {**pi_options, "required_tier": "large", "prefer_small": False}
                try:
                    result = ask_model(AUTO_TEXT_MODEL, retry_options)
                except PiError:
                    if not result.get("text", "").strip():
                        raise
            elif limit_error is not None:
                raise limit_error
            status, payload, headers = 200, {
                "choices": [{"message": {"content": result["text"]},
                             "finish_reason": result.get("stop_reason")}]}, {}
        except DossierError as error:
            status, payload, headers = 200, {"choices": [{"message": {
                "content": t(str(error))}}]}, {}
            incomplete = True
            result = {}
        except (PiError, WriterPiError) as error:
            status = error.status if error.status >= 400 else 0
            kind = error.error_type or (
                "timeout" if isinstance(error, (PiTimeout, WriterPiTimeout)) else
                "empty_assistant" if 200 <= error.status < 300 else
                "capacity" if status == 429 else "power" if status == 503 else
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
        if status == 200:
            served_model = result.get("served_model", "")
        if arguments.progress:
            if arguments.result_receipt is None:
                for path in dict.fromkeys(written):
                    _report_note(path, arguments.progress)
        unconfirmed_date = (bool(requested_dates) and source_failed and bool(pending)
                            and pending[0] in WEB_READ_TOOLS)
        if work and work["note"]:
            path = Path(toolbox.notes_dir) / work["note"]
            status, payload, headers = 200, {"choices": [{"message": {
                "content": _report_note(path, False)}}]}, {}
            incomplete = not path.is_file()
            shown_by_terminal = not incomplete and report(notes=[path.name])
        elif status == 200 and pending and not incomplete:
            incomplete = True
            payload = {"choices": [{"message": {
                "content": t("ask.note_pending" if work else "ask.tool_failed")}}]}
        if tracked_dossier and pending:
            done, total = dossier_progress(work)
            print(t("work.dossier_progress", done=done, total=total),
                  file=sys.stderr, flush=True)
        elif work and owner is not None and pending:
            print(t("ask.source_stored" if work["evidence"] else "ask.task_stored"),
                  file=sys.stderr, flush=True)
        elif work and work["evidence"] and pending and arguments.progress:
            print(t("ask.source_in_memory"), file=sys.stderr, flush=True)
    else:
        if loaded_skills.text:
            system_prompt += "\n\n" + loaded_skills.text
        status, payload, headers = post_chat(arguments.url, prompt,
                                             timeout=arguments.timeout,
                                             model=chosen_model,
                                             required_tier=plan.floor,
                                             system_prompt=system_prompt)
        if status == 200:
            served_model = headers.get("X-Power-Model", "")
        if status == 200:
            message = (payload.get("choices") or [{}])[0].get("message") or {}
            if has_tool_protocol(str(message.get("content") or "")):
                status, payload = 502, {"error": {"type": "tool_protocol_output"}}
    if served_model:
        report(served_model=served_model)
        if arguments.progress:
            print(t("ask.served_model", model=served_model), file=sys.stderr, flush=True)
    answer = friendly(status, payload, headers)
    if browser_receipt:
        answer = browser_receipt + "\n\n" + answer
    if unconfirmed_date:
        answer = (t("ask.unconfirmed_date")
                  + ("\n\n" + answer if work or status >= 400 else ""))
    if status == 200 and simulated_power:
        answer = t("ask.simulated_power") + "\n\n" + answer
    truncated = (status == 200 and
                 (payload.get("choices") or [{}])[0].get("finish_reason") == "length")
    if not shown_by_terminal or unconfirmed_date or simulated_power:
        print(answer, flush=truncated)
    if status == 200 and not incomplete and not truncated and not shown_by_terminal:
        report(answer=answer)
    if truncated:
        report(partial_answer=answer)
        print(t("ask.output_limit"), file=sys.stderr, flush=True)
    if owner is not None and status == 200 and not truncated:
        with suppress(WorkUnavailable):
            owner("session.answer", answer=answer)
    if (memory is not None and status == 200 and not incomplete and not truncated
            and not prohibits_writes(intent_text(question))):
        # One episode per answered question; refusals teach nothing worth
        # recalling. The journal keeps the human's words, not the injected
        # block — recall must return what was asked, not what was reminded.
        memory.append({"kind": "ask", "prompt": question or task,
                       "summary": answer[:300]})
    return 0 if status == 200 and not incomplete and not truncated else 1


if __name__ == "__main__":
    sys.exit(main())
