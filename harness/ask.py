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
import logging
import os
from pathlib import Path
import re
import shutil
import sys
import time
import threading
import urllib.error
from urllib.parse import urlsplit
import urllib.request
import uuid

_REPO = Path(__file__).resolve().parents[1]
if str(_REPO) not in sys.path:
    sys.path.insert(0, str(_REPO))

from fluxibri.api import ApiError, ControlClient
from fluxibri.answer_sources import (find_out_of_range_citations,
    SourceCollector, clean_sources, find_unbacked_work_claims, find_unverified_urls, map_places,
)
from fluxibri.config import (
    AUTO_TEXT_MODEL,
    ConfigError,
    default_gate_url,
    default_socket,
    load as load_user_config,
    qualify_model,
)
from fluxibri import documents
from fluxibri.gate_http import (
    InflightPoller,
    extract_choice_text,
    normalize_gate_url,
    parse_surplus_header,
    parse_warm_header,
    suppress_thinking,
)
from fluxibri.model_output import has_tool_protocol
from fluxibri.presentation import (
    DraftStreamFilter, explain_http_reply, format_answer_sources,
    format_live_event, is_short_draft, sanitize_out_of_range_citations,
    summarize_tool_finding,
)
from fluxibri.gate_retry import retry_action
from fluxibri.memory_capsule import (
    DEFAULT_CARRIER_BUDGET_TOKENS,
    DEFAULT_RESIDUAL_BUDGET_TOKENS,
    verify_capsule_integrity,
)
from fluxibri.memory_capture import extract_user_captures
from fluxibri.prompts import (
    ask_system_prompt,
    compose_carrier_prompt,
    compose_residual_turn_block,
    turn_instructions,
)
from fluxibri.search_core import (
    SOURCE_INSTRUCTIONS_SEPARATOR,
    assess_source_evidence,
    dated_opening_request,
    find_ungrounded_measurements,
    grounded_repair_prompt,
    read_source_blocks,
    single_page_url,
    source_quality_note,
    tool_evidence_text,
    ungrounded_fallback_answer,
)
from fluxibri.calibration import load as load_calibration
from fluxibri.routing_evidence import append_ask_event
from fluxibri.skills import for_turn as skills_for_turn
from fluxibri.task_profile import (MUTATING_TOOLS, answer_map_allowed, browser_requested, browser_target,
                                   intent_text, note_append_requested, plan_turn, prohibits_memory,
                                   prohibits_writes, rich_answer_requested, tool_prohibitions)
from fluxibri.tool_catalog import PRIVATE_RESULT_TOOLS, PUBLIC_TOOLS, WEB_READ_TOOLS
from fluxibri.tool_intent import ToolIntent
from fluxibri.tools import BROWSER_TOOL, FLUXIBRI_TOOL_NAMES, FluxibriToolbox, safe_note_name
from fluxibri.ui_strings import model_text, t
from fluxibri.work_checkpoint import (DossierLengthError, checkpoint, confirm_step, dossier_limits, dossier_progress,
                                      remaining_steps, work_prompt)
from fluxibri.work_recall import continuation_topic

from harness.conversation import conversation_block, select_conversation
from harness.memory_depth import depth_for_grant
from harness.turn_budget import (
    DEFAULT_CONSERVATIVE_CONTEXT_WINDOW,
    DEFAULT_KEEP_RECENT_TOOL_RESULTS,
    DEFAULT_PRUNE_TRIGGER_RATIO,
    TurnBudget,
    append_prompt_section,
    format_turn_meter,
    prune_stale_tool_outputs_with_stats,
    resolve_context_window,
)

DEFAULT_URL = default_gate_url()
DEFAULT_CHAT_TIMEOUT = 600.0  # match the Powergate text-channel deadline
SYSTEM_PROMPT = ask_system_prompt()
AUTO_POOL_MODELS = frozenset({AUTO_TEXT_MODEL, "fleet"})
logger = logging.getLogger("fluxibri.ask")


def _is_auto_pool_model(name: str) -> bool:
    """Return True for Powergate pool aliases that keep automatic tier/tool planning."""
    return str(name or "").strip() in AUTO_POOL_MODELS


def _default_configured_model() -> str:
    """Read ``runtime.model`` from user config, failing safe to ``AUTO_TEXT_MODEL``."""
    try:
        cfg = load_user_config()
    except (ConfigError, OSError, ValueError):
        return AUTO_TEXT_MODEL
    runtime = cfg.get("runtime") if isinstance(cfg, dict) else None
    model = str((runtime or {}).get("model") or "").strip() if isinstance(runtime, dict) else ""
    return model or AUTO_TEXT_MODEL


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


def _fetch_sessiond_capsule(
    arguments,
    question: str,
    *,
    include_private: bool = False,
    carrier_budget: int = DEFAULT_CARRIER_BUDGET_TOKENS,
    residual_budget: int = DEFAULT_RESIDUAL_BUDGET_TOKENS,
):
    """Fetch a verified sealed Context Capsule from sessiond when running against the shared store.

    Returns ``None`` when ``--no-memory`` or an explicit standalone ``--memory-dir`` /
    ``FLUXIBRI_MEMORY`` override is active, or when ``sessiond`` is unreachable.
    """
    if (arguments.no_memory or arguments.memory_dir
            or os.environ.get("FLUXIBRI_MEMORY", "").strip()):
        return None
    try:
        capsule = ControlClient(default_socket(), timeout=2.0).call(
            "capsule.get",
            user_id="default",
            scope="household",
            include_private=bool(include_private),
            query=question,
            carrier_budget_tokens=int(carrier_budget),
            residual_budget_tokens=int(residual_budget),
        )
    except (ApiError, OSError, ConnectionError):
        return None
    if not isinstance(capsule, dict) or not verify_capsule_integrity(capsule):
        return None
    return capsule


def _persist_stage1_captures(question: str, *, source_ref: str = "ask") -> None:
    """Persist deterministic Stage-1 explicit user captures via sessiond (best-effort)."""
    candidates = extract_user_captures(question, role="user", source_ref=source_ref)
    if not candidates:
        return
    try:
        client = ControlClient(default_socket(), timeout=2.0)
        for cand in candidates:
            client.call(
                "memory.facts.add",
                text=cand.text,
                scope=cand.scope,
                category=cand.category,
                source_kind=cand.source_kind,
                confidence=cand.confidence,
                source_ref=source_ref,
                source_sha256=cand.source_sha256,
                evidence_span=cand.evidence_span(source_ref=source_ref),
                pinned_carrier=cand.pinned_carrier,
                actor="user",
            )
    except (ApiError, OSError, ConnectionError):
        return


def _load_memory(arguments):
    """The shared eternal memory, unless the caller opts out. Same
    resolution as scheduler: the default dir, one place."""
    if arguments.no_memory:
        return None
    from memory import Memory, default_dir
    return Memory(os.path.expanduser(arguments.memory_dir or default_dir()))


def prepare_chat_messages(
    messages,
    *,
    context_window=None,
    tool_round: int = 0,
    max_tool_rounds: int = 0,
    headers=None,
    trigger_ratio: float = DEFAULT_PRUNE_TRIGGER_RATIO,
    keep_recent_tool_results: int = DEFAULT_KEEP_RECENT_TOOL_RESULTS,
):
    """Prune stale tool outputs deterministically and observe turn KV budget."""
    effective_window = (
        DEFAULT_CONSERVATIVE_CONTEXT_WINDOW if context_window is None else context_window
    )
    pruned, stats = prune_stale_tool_outputs_with_stats(
        messages,
        context_window=effective_window,
        trigger_ratio=trigger_ratio,
        keep_recent_tool_results=keep_recent_tool_results,
        private_tools=PRIVATE_RESULT_TOOLS,
    )
    budget = TurnBudget.observe(
        pruned,
        context_window=stats.context_window,
        tool_round=tool_round,
        max_tool_rounds=max_tool_rounds,
        headers=headers,
        pruned_count=stats.pruned_count,
        saved_tokens=stats.saved_tokens,
    )
    return pruned, budget


def post_chat(base, question, timeout=DEFAULT_CHAT_TIMEOUT, model=None,
              required_tier="", system_prompt=None, stream=False,
              max_tokens=None, thinking=None, on_headers=None, on_delta=None,
              messages=None, context_window=None, tool_round=0,
              max_tool_rounds=0, tools=None, on_budget=None,
              turn_instructions=""):
    if messages is not None:
        prepared_messages, pre_budget = prepare_chat_messages(
            messages,
            context_window=context_window,
            tool_round=tool_round,
            max_tool_rounds=max_tool_rounds,
        )
    else:
        user_content = question
        if turn_instructions:
            if isinstance(question, str):
                user_content = append_prompt_section(turn_instructions, question)
            elif isinstance(question, list):
                user_content = [*question, {"type": "text", "text": turn_instructions}]
        prepared_messages = [
            {"role": "system", "content": system_prompt or compose_carrier_prompt()},
            {"role": "user", "content": user_content},
        ]
        effective_window = (
            DEFAULT_CONSERVATIVE_CONTEXT_WINDOW if context_window is None else context_window
        )
        pre_budget = TurnBudget.observe(
            prepared_messages,
            context_window=effective_window,
            tool_round=tool_round,
            max_tool_rounds=max_tool_rounds,
        )
    payload = {"messages": prepared_messages}
    # Naming is routing (gate contract): a model the table knows rides to its
    # channel; an unnamed ask takes whatever the verdict deems affordable.
    if model:
        payload["model"] = model
    if tools:
        payload["tools"] = list(tools)
    if stream:
        payload["stream"] = True
    if max_tokens is not None:
        payload["max_tokens"] = int(max_tokens)
    if thinking is False:
        suppress_thinking(payload, enabled=False)
    body = json.dumps(payload).encode("utf-8")
    headers = {"Content-Type": "application/json"}
    if required_tier:
        # The declared floor: the gate refuses instead of silently serving a
        # weaker model when the sun cannot pay for it.
        headers["X-Required-Tier"] = required_tier
    request = urllib.request.Request(
        normalize_gate_url(base) + "/v1/chat/completions",
        data=body, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            route_headers = {
                "X-Power-Model": response.headers.get("X-Power-Model", ""),
                "X-Fluxibri-Channel": response.headers.get("X-Fluxibri-Channel", ""),
                "X-Power-Tier": response.headers.get("X-Power-Tier", ""),
                "X-Power-Tokens": response.headers.get("X-Power-Tokens", ""),
                "X-Fluxibri-Warm": response.headers.get("X-Fluxibri-Warm", ""),
                "X-Power-Surplus-W": response.headers.get("X-Power-Surplus-W", ""),
            }
            if on_headers is not None:
                on_headers(route_headers)
            if on_budget is not None:
                on_budget(TurnBudget.observe(
                    prepared_messages,
                    context_window=pre_budget.context_window,
                    tool_round=tool_round,
                    max_tool_rounds=max_tool_rounds,
                    headers=route_headers,
                    pruned_count=pre_budget.pruned_count,
                    saved_tokens=pre_budget.saved_tokens,
                ))
            if stream and response.headers.get("Content-Type", "").startswith("text/event-stream"):
                return _chat_stream(response, on_delta=on_delta)
            return response.status, json.loads(response.read().decode("utf-8")), route_headers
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


def run_chat_tool_loop(
    base,
    messages,
    *,
    execute_tool,
    tools=None,
    max_rounds: int = 3,
    context_window=None,
    channels_payload=None,
    post_fn=post_chat,
    on_budget=None,
    **post_options,
):
    """Run a multi-round OpenAI chat/tool loop with idempotent stale-tool pruning.

    Never mutates caller ``messages``; prunes oversized older tool outputs
    deterministically before dispatching each follow-up round while preserving
    recent tool results, security markers, and Powergate routing authority.
    """
    working = [dict(item) if isinstance(item, dict) else item for item in messages]
    effective_window = (
        resolve_context_window(channels_payload)
        if context_window is None
        else context_window
    )
    rounds_limit = max(0, int(max_rounds))
    last_headers = {}
    last_budget = TurnBudget.observe(
        working, context_window=effective_window, tool_round=0, max_tool_rounds=rounds_limit
    )
    status, payload, headers = 0, {}, {}
    for round_index in range(rounds_limit + 1):
        round_window = (
            resolve_context_window(
                channels_payload,
                last_headers.get("X-Fluxibri-Channel", ""),
                fallback=effective_window,
            )
            if channels_payload is not None and context_window is None
            else effective_window
        )
        pruned, pre_budget = prepare_chat_messages(
            working,
            context_window=round_window,
            tool_round=round_index,
            max_tool_rounds=rounds_limit,
            headers=last_headers,
        )
        working = pruned
        call_kwargs = dict(post_options)
        call_kwargs.update(
            messages=working,
            context_window=round_window,
            tool_round=round_index,
            max_tool_rounds=rounds_limit,
            tools=(tools if tools and round_index < rounds_limit else None),
        )
        status, payload, headers = post_fn(base, "", **call_kwargs)
        last_headers = headers if isinstance(headers, dict) else {}
        last_budget = TurnBudget.observe(
            working,
            context_window=pre_budget.context_window,
            tool_round=round_index,
            max_tool_rounds=rounds_limit,
            headers=last_headers,
            pruned_count=pre_budget.pruned_count,
            saved_tokens=pre_budget.saved_tokens,
        )
        if on_budget is not None:
            on_budget(last_budget)
        if status != 200 or round_index >= rounds_limit:
            break
        choice = ((payload or {}).get("choices") or [{}])[0]
        assistant = choice.get("message") if isinstance(choice, dict) else None
        tool_calls = (assistant or {}).get("tool_calls") if isinstance(assistant, dict) else None
        if not isinstance(tool_calls, list) or not tool_calls:
            break
        working.append(dict(assistant))
        for call in tool_calls:
            if not isinstance(call, dict):
                continue
            fn = call.get("function") if isinstance(call.get("function"), dict) else {}
            name = str(fn.get("name") or "").strip()
            raw_args = fn.get("arguments")
            if isinstance(raw_args, dict):
                parsed_args = raw_args
            elif isinstance(raw_args, str) and raw_args.strip():
                try:
                    parsed_args = json.loads(raw_args)
                except ValueError:
                    parsed_args = {}
            else:
                parsed_args = {}
            output = execute_tool(name, parsed_args if isinstance(parsed_args, dict) else {})
            tool_msg = {
                "role": "tool",
                "tool_call_id": str(call.get("id") or ""),
                "name": name,
                "content": output if isinstance(output, str) else str(output),
            }
            if name in PRIVATE_RESULT_TOOLS:
                tool_msg["private_result"] = True
            working.append(tool_msg)
    return status, payload, headers, working, last_budget


def _chat_stream(response, *, on_delta=None):
    """Collect a single streamed answer without a whole-response idle timeout."""
    parts = []
    model = response.headers.get("X-Power-Model", "")
    channel = response.headers.get("X-Fluxibri-Channel", "")
    tier = response.headers.get("X-Power-Tier", "")
    tokens = response.headers.get("X-Power-Tokens", "")
    warm = response.headers.get("X-Fluxibri-Warm", "")
    surplus_w = response.headers.get("X-Power-Surplus-W", "")
    reason = None
    for line in response:
        if not line.startswith(b"data:"):
            continue
        data = line[5:].strip()
        if data == b"[DONE]":
            message = {"role": "assistant", "content": "".join(parts)}
            return response.status, {"model": model, "choices": [
                {"message": message, "finish_reason": reason}]}, {
                    "X-Power-Model": model,
                    "X-Fluxibri-Channel": channel,
                    "X-Power-Tier": tier,
                    "X-Power-Tokens": tokens,
                    "X-Fluxibri-Warm": warm,
                    "X-Power-Surplus-W": surplus_w,
                }
        try:
            event = json.loads(data)
        except ValueError:
            break
        if not isinstance(event, dict):
            break
        if event.get("error"):
            return 502, event, {}
        model = model or event.get("model", "")
        choice = (event.get("choices") or [{}])[0]
        content = (choice.get("delta") or {}).get("content")
        if isinstance(content, str):
            parts.append(content)
            if on_delta is not None and content:
                on_delta(content)
        reason = choice.get("finish_reason") or reason
    return 502, {"error": {"type": "upstream", "message": t("ask.vision_stream_ended")}}, {}


def _InflightPoller(gate_url: str, *, emit_live, show_cli: bool, interval_s: float = 0.7):
    """Wrap the shared passive Powergate ``/channels`` observer for Ask turns."""
    return InflightPoller(
        gate_url,
        emit=lambda event: emit_live(**event),
        interval_s=interval_s,
        on_stage_text=(lambda line: print(line, file=sys.stderr, flush=True)) if show_cli else None,
    )


def _post_chat_retry(base, content, *, timeout, progress, **options):
    """POST through the gate and retry bounded transient/loading refusals."""
    attempt = 0
    loading_started = None
    while True:
        status, payload, headers = post_chat(base, content, timeout=timeout, **options)
        if status == 200:
            return status, payload, headers
        action = retry_action(status, payload, headers, attempt=attempt,
                              loading_started=loading_started, now=time.monotonic())
        if action is None:
            return status, payload, headers
        loading_started = action["loading_started"]
        attempt += 1
        if progress:
            if action["loading"]:
                print(t("ask.retry_model_loading", seconds=int(action["delay"])),
                      file=sys.stderr, flush=True)
            else:
                print(t("ask.retry_transient", status=status, seconds=int(action["delay"])),
                      file=sys.stderr, flush=True)
        time.sleep(action["delay"])


def friendly(status, payload, headers):
    """One honest sentence per gate refusal, in the language of the house."""
    return explain_http_reply(status, payload, headers)


def _stdout_is_tty() -> bool:
    try:
        return bool(sys.stdout.isatty())
    except Exception:
        return False


def _format_answer_for_stdout(answer: str) -> str:
    """Render valid ```openui blocks on interactive TTY stdout only.

    Piped stdout, --result-receipt JSON, and persisted session history always
    retain the exact raw Markdown + ```openui block so GUI clients render it
    natively.
    """
    if (
        not answer
        or "```" not in answer
        or "openui" not in answer.lower()
        or not _stdout_is_tty()
    ):
        return answer
    from fluxibri.openui import render_answer_terminal
    from fluxibri.terminal import saved_text

    cols = shutil.get_terminal_size((78, 24)).columns
    width = max(44, min(96, cols)) if cols >= 44 else max(28, cols)
    use_color = not (os.environ.get("NO_COLOR") or os.environ.get("TERM") == "dumb")
    return render_answer_terminal(saved_text(answer), width=width, color=use_color)


class WorkUnavailable(Exception):
    pass


@contextmanager
def _text_work_session(question, turn, enabled, report, *, required=False, context_session="",
                       memory_only=False):
    if not enabled:
        yield None
        return
    client = ControlClient(default_socket())
    try:
        if memory_only and not client.call("system.capabilities").get("ask_memory_only"):
            raise WorkUnavailable
        options = {"context_session": context_session} if context_session else {}
        sid = client.call("session.create", kind="text", **options)["id"]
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
            fields = {"memory_only": True} if memory_only else {}
            call("session.transcript", transcript=question, **fields)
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
    memory_mode = parser.add_mutually_exclusive_group()
    memory_mode.add_argument("--no-memory", action="store_true",
                             help="Ask without saved memory or work state")
    memory_mode.add_argument("--memory-only", action="store_true",
                             help="Use saved local memories as the only evidence")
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
    parser.add_argument("--answer-previews", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("--context-session", default="", metavar="SESSION_ID",
                        help="Continue a saved conversation, including its last confirmed document")
    arguments = parser.parse_args(argv)
    receipt = {}

    def report(**fields):
        if arguments.result_receipt is not None:
            receipt.update(fields)
            return True
        return False

    result = _run(arguments, parser, report)
    if path := arguments.result_receipt:
        pending = path.with_suffix(".tmp")
        try:
            pending.write_text(json.dumps(receipt, ensure_ascii=False), encoding="utf-8")
            pending.replace(path)
        except OSError as error:
            for name in receipt.get("notes", ()):
                print(name)
            print(t("ask.result_receipt_failed"), file=sys.stderr, flush=True)
            logger.warning("Ask result receipt write failed (%s)", type(error).__name__)
            return 1
    return result


def _record_answer(owner, report, answer, **fields):
    if owner is None:
        return True
    try:
        owner("session.answer", answer=answer, **fields)
    except WorkUnavailable as error:
        message = t("ask.conversation_save_failed")
        report(answer=answer, error=message, error_type="conversation_save_failed")
        logger.warning("Ask could not record the answer (%s)", type(error.__cause__).__name__)
        print(message, file=sys.stderr, flush=True)
        return False
    return True


def _run(arguments, parser, report):
    if arguments.question_stdin and arguments.question:
        parser.error("--question-stdin cannot be combined with a positional question")
    question = (sys.stdin.read() if arguments.question_stdin
                else " ".join(arguments.question)).strip()
    if not question and arguments.resume is None:
        parser.error('Add a question: python3 harness/ask.py "..."')
    if arguments.resume is not None and question:
        parser.error("Give a question or use --resume with a topic.")
    if arguments.memory_only and arguments.resume is not None:
        parser.error("--memory-only requires a question")
    if arguments.context_session and (arguments.resume is not None or arguments.no_memory
            or not re.fullmatch(r"s_[a-f0-9]{12}", arguments.context_session)):
        parser.error("--context-session requires a question and a conversation ID")
    if arguments.memory_only and prohibits_memory(intent_text(question)):
        error = t("ask.memory_scope_conflict")
        report(error=error, error_type="memory_disabled")
        print(error)
        return 1
    context_turns = ()
    if arguments.context_session and not arguments.memory_only:
        try:
            history = ControlClient(default_socket()).call("session.context",
                                                          session_id=arguments.context_session)
        except (ApiError, OSError):
            print(t("ask.context_missing"))
            return 1
        context_turns = history.get("turns", ())
    requested_browser_url = "" if arguments.memory_only else browser_target(question)
    if not arguments.memory_only and browser_requested(question) and not requested_browser_url:
        print(t("ask.browser_which"))
        return 0
    if requested_browser_url and arguments.runner != "pi":
        print(t("ask.browser_use_cli"))
        return 1
    topic = arguments.resume
    if topic is None and not arguments.memory_only:
        topic = continuation_topic(question)
    if topic is not None and (arguments.no_memory or arguments.runner != "pi"):
        print(t("ask.work_requires_pi"))
        return 1
    tool_names = ()
    if requested_browser_url:
        tool_names = (BROWSER_TOOL,)
    elif not arguments.memory_only:
        tool_names = tuple(name for name in FLUXIBRI_TOOL_NAMES
                           if name != BROWSER_TOOL
                           and (not arguments.no_memory or not name.startswith("memory_")))
    intent = ToolIntent()
    named_document = "" if arguments.memory_only else documents.document_path(question)
    if Path(named_document).suffix.lower() in documents.OFFICE_SUFFIXES and not documents.configured_converter():
        error = t("ask.document_converter_required")
        report(error=error, error_type="document_converter_missing")
        print(error)
        return 1
    previous_document = ""
    previous_version = ""
    if (not arguments.memory_only and not named_document and arguments.context_session
            and documents.refers_to_document(question)):
        previous_document, previous_version = documents.previous_reference(context_turns)
        if not previous_document:
            print(t("ask.document_context_missing"))
            return 1
        tool_names = ()
    lowered = question.lower()
    explicit_model = (
        (arguments.model or "").strip()
        or (os.environ.get("FLUXIBRI_ASK_MODEL") or "").strip()
    )
    configured_model = "" if explicit_model else _default_configured_model()
    selected_model = explicit_model or configured_model
    operator_model = (
        "" if not selected_model or _is_auto_pool_model(selected_model) else selected_model
    )
    has_context = bool(context_turns)
    required_tool = ""
    capability_only = False
    permission_text = question
    if not arguments.memory_only:
        required_tool = (BROWSER_TOOL if requested_browser_url
                         else intent._tool_for_turn(lowered, has_context=has_context))
        capability_only = intent.capability_only(lowered)
        if not required_tool and not capability_only and has_context and context_turns:
            from fluxibri.task_profile import assistant_offered_note_tool, is_short_confirmation
            if is_short_confirmation(question):
                prev_reply = str((context_turns[-1] or {}).get("assistant") or "") if isinstance(context_turns[-1], dict) else ""
                offered = assistant_offered_note_tool(prev_reply)
                if offered == "workspace_write" and "workspace_write" in tool_names:
                    required_tool = "workspace_write"
                    permission_text = f"{question} edgeever notiz erstellen"
                elif offered == "note_write" and "note_write" in tool_names:
                    required_tool = "note_write"
                    permission_text = f"{question} {model_text('ask.permission_note_write')}"
    plan = plan_turn(question, calibration=load_calibration(),
                     operator_model=operator_model,
                     tools=tool_names if arguments.runner == "pi" else (),
                     required_tool=required_tool,
                     capability_only=capability_only,
                     infer_work=not arguments.memory_only,
                     permission_text=permission_text,
                     has_context=has_context)
    # Keep multi-turn planning/research conversations on a capable model instead
    # of dropping back to the smallest edge worker on a short reply.
    if (has_context and not operator_model and not capability_only
            and plan.floor == "small" and context_turns):
        from dataclasses import replace as _replace
        from fluxibri.task_profile import Requirement as _Requirement, required_tier as _req_tier
        recent = [item for item in context_turns[-2:] if isinstance(item, dict)]
        needs_continuation_large = False
        for prev in recent:
            prev_user = str(prev.get("user") or "")
            prev_assistant = str(prev.get("assistant") or "")
            has_source_refs = bool(
                prev.get("sources")
                or re.search(r"\[\d{1,2}(?:\s*,\s*\d{1,2})*\]|https?://|Quelle:", prev_assistant)
            )
            if (has_source_refs or len(prev_assistant) >= 240
                    or _req_tier(prev_user).tier == "large"):
                needs_continuation_large = True
                break
        if needs_continuation_large:
            upgraded = _Requirement("large", "context_continuation",
                                    plan.requirement.features + ("context_continuation",))
            plan = _replace(
                plan,
                requirement=upgraded,
                floor="large",
                model="",
                tool_budget=max(plan.tool_budget, 2 if plan.access.available else 0),
            )
    local_file = named_document or previous_document
    visual_document = (local_file if local_file and topic is None and not requested_browser_url
                       and not plan.work_steps and documents.visual_request(question, local_file) else "")
    turn = "t_" + uuid.uuid4().hex[:12]
    persist = arguments.record_conversation or (
        not arguments.no_memory and bool(arguments.context_session or named_document or plan.work_steps
                                         or topic is not None))
    try:
        with _text_work_session(question or topic or "Fahre fort.", turn, persist, report,
                                required=arguments.record_conversation or bool(arguments.context_session),
                                context_session=arguments.context_session,
                                memory_only=arguments.memory_only) as owner:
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
                    if not (path.is_file() and report(notes=[path.name])):
                        print(answer)
                    saved = _record_answer(owner, report, answer)
                    return 0 if saved and path.is_file() else 1
                plan = plan_turn(work["request"], tools=tool_names,
                                 operator_model=operator_model,
                                 work_steps=remaining_steps(work))
            elif plan.work_steps:
                try:
                    size = dossier_limits(question)
                except DossierLengthError as error:
                    if error.reason == "inverted_range":
                        print(t("work.dossier_range_inverted"))
                    elif error.reason == "exceeds_max" and error.limit:
                        print(t("work.dossier_length_exceeds", requested=error.requested,
                                limit=error.limit, unit=error.unit))
                    else:
                        print(t("work.dossier_length_unsupported"))
                    return 1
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
            dossier_requested = plan.work_steps == ("dossier",) or (
                isinstance(work, dict) and "dossier" in work)
            if dossier_requested:
                floor = 1800.0
                dossier = (work or {}).get("dossier") if isinstance(work, dict) else None
                count = int(((dossier or {}).get("plan") or {}).get("count") or 0)
                if count > 10:
                    floor = min(max(floor, count * 120.0), 6 * 3600.0)
                arguments.timeout = max(float(arguments.timeout), floor)
                if (arguments.progress or topic is not None) and isinstance(work, dict):
                    from fluxibri.presentation import format_work_status
                    status = format_work_status(work)
                    if status:
                        print(status, file=sys.stderr, flush=True)
            return _answer(arguments, question, tool_names, plan, work, owner, topic is not None, report,
                           previous_document=previous_document, previous_version=previous_version,
                           visual_document=visual_document,
                           context_turns=context_turns,
                           turn_id=turn,
                           default_model=selected_model or AUTO_TEXT_MODEL)
    except WorkUnavailable:
        print(t("ask.work_state_down"))
        return 1


_TOOL_PROGRESS_KEYS = {
    "web_search": "ask.tool_web_search",
    "web_fetch": "ask.tool_web_fetch",
    "document_read": "ask.tool_document_read",
    "power_status": "ask.tool_power_status",
    "system_status": "ask.tool_system_status",
    "memory_search": "ask.tool_memory_search",
    "memory_save": "ask.tool_memory_save",
    "note_write": "ask.tool_note_write",
    "note_read": "ask.tool_note_read",
    "note_list": "ask.tool_note_list",
    "current_time": "ask.tool_current_time",
    "document_export": "ask.tool_document_export",
    "dossier_settings": "ask.tool_dossier_settings",
    "workspace_list": "ask.tool_note_list",
    "workspace_read": "ask.tool_note_read",
    "workspace_write": "ask.tool_note_write",
    BROWSER_TOOL: "ask.tool_browser",
}


def _workspace_system_note() -> str:
    """Tell the model truthfully when the optional EdgeEver workspace is connected."""
    try:
        from fluxibri.edgeever_bridge import workspace_system_note
        return workspace_system_note()
    except Exception:
        return ""


_MAX_TOOL_DIAGNOSTICS = 24
_SAFE_TOKEN_RE = re.compile(r"^[a-zA-Z0-9_.-]{1,40}$")
_EXC_NAME_RE = re.compile(r"^([A-Za-z_][A-Za-z0-9_]{0,39})\(")


def _safe_domain(raw_url) -> str:
    """Extract only a public-looking hostname (never path, query, or userinfo)."""
    if not isinstance(raw_url, str) or not raw_url.strip():
        return ""
    try:
        host = (urlsplit(raw_url.strip()).hostname or "").strip().lower().rstrip(".")
    except ValueError:
        return ""
    if not host or host == "localhost" or host.endswith((".local", ".lan", ".internal", ".home.arpa")):
        return ""
    if host.startswith("www."):
        host = host[4:]
    return host[:80]


def _safe_error_type(fields: dict) -> str:
    code = fields.get("error_code")
    if isinstance(code, str) and _SAFE_TOKEN_RE.fullmatch(code.strip()):
        return code.strip()
    raw = fields.get("error")
    if isinstance(raw, str) and raw.strip():
        cleaned = raw.strip()
        match = _EXC_NAME_RE.match(cleaned)
        if match:
            return match.group(1)
        low = cleaned.casefold()
        if low.startswith(("werkzeug-fehler:", "tool-error:")):
            return "tool_error"
        return "error"
    return ""


class _AskToolDiagnosticsLogger:
    """Bounded, prompt-free diagnostics adapter for FluxibriToolbox in Ask.

    Records only structural operational metadata (event, tool name, hostname,
    status, numeric counts, duration, error class/code) — never prompts,
    queries, tool arguments, raw tool text, full URLs, or secrets.
    """

    def __init__(self, *, max_entries: int = _MAX_TOOL_DIAGNOSTICS):
        self._lock = threading.Lock()
        self._max_entries = max(1, int(max_entries))
        self.entries: list[dict] = []

    def log(self, level: int, _message: str, *args, extra=None, **_kwargs) -> None:
        del args
        if level < logging.INFO:
            return
        payload = extra if isinstance(extra, dict) else {}
        event = str(payload.get("event") or "").strip()[:64]
        if not event or event == "tool.result":
            return
        fields = payload.get("fields") if isinstance(payload.get("fields"), dict) else {}
        entry: dict = {"event": event}
        tool = fields.get("tool")
        if isinstance(tool, str) and _SAFE_TOKEN_RE.fullmatch(tool.strip()):
            entry["tool"] = tool.strip()
        domain = _safe_domain(fields.get("url"))
        if not domain and isinstance(fields.get("source_host"), str):
            domain = _safe_domain("https://" + fields["source_host"].strip())
        if domain:
            entry["domain"] = domain
        raw_status = fields.get("status")
        if type(raw_status) is int and 100 <= raw_status <= 599:
            entry["status"] = raw_status
        elif isinstance(raw_status, str) and _SAFE_TOKEN_RE.fullmatch(raw_status.strip()):
            entry["status"] = raw_status.strip()
        elif type(fields.get("ok")) is bool:
            entry["status"] = "ok" if fields["ok"] else "error"
        elif event.endswith("failed") or level >= logging.ERROR:
            entry["status"] = "error"
        elif event == "tool.search_unmatched":
            entry["status"] = "unmatched"
        elif event == "tool.source_fetched":
            entry["status"] = "fetched"
        elif event == "tool.complete":
            entry["status"] = "ok"
        for key in ("duration_ms", "result_chars", "chars", "raw_chars", "anchors"):
            value = fields.get(key)
            if type(value) is int and value >= 0:
                entry[key] = value
        coverage = fields.get("coverage")
        if type(coverage) in (int, float) and 0.0 <= float(coverage) <= 1.0:
            entry["coverage"] = round(float(coverage), 2)
        err_type = _safe_error_type(fields)
        if err_type:
            entry["error_type"] = err_type
        with self._lock:
            if len(self.entries) < self._max_entries:
                self.entries.append(entry)
        summary = " ".join(f"{k}={v}" for k, v in entry.items())
        logger.log(level, "%s", summary)


def _maybe_run_burst_swarm(arguments, question, prompt, plan, sources, system_prompt, *,
                           work, resuming, previous_document, allowed_browser_url,
                           context_private, context_turns, emit_live, report, sink,
                           turn_instructions=""):
    from burst_swarm import decompose_search_queries, run_burst_swarm, should_use_burst_swarm
    op_model = (plan.model or (arguments.model or "").strip() or "").strip()
    if _is_auto_pool_model(op_model):
        op_model = ""
    if not should_use_burst_swarm(
        plan_floor=plan.floor,
        features=plan.requirement.features,
        tools=plan.tools,
        denied_tools=plan.denied_tools,
        operator_model=op_model,
        memory_only=bool(arguments.memory_only),
        has_work=bool(work),
        resuming=bool(resuming),
        previous_document=previous_document,
        allowed_browser_url=allowed_browser_url,
        context_private=context_private,
        has_writes=bool(MUTATING_TOOLS.intersection(plan.tools)),
    ):
        return False
    search_question = question
    if not decompose_search_queries(question) and context_turns:
        prev = context_turns[-1] if isinstance(context_turns[-1], dict) else {}
        prev_user = str(prev.get("user") or "").strip()
        if prev_user:
            search_question = prev_user
    if arguments.progress:
        print("Solar surplus burst: checking heterogeneous swarm workers…",
              file=sys.stderr, flush=True)
    result = run_burst_swarm(
        arguments.url,
        prompt,
        sources=sources,
        post_chat_fn=lambda base, content, **kw: _post_chat_retry(
            base, content, progress=arguments.progress, **kw),
        search_question=search_question,
        emit_live=emit_live,
        system_prompt=system_prompt,
        turn_instructions=turn_instructions,
        timeout_s=min(float(arguments.timeout or 120.0), 120.0),
    )
    if result is None:
        return False
    sink["result"] = result
    return True


def _answer(arguments, question, tool_names, plan, work, owner, resuming, report, *,
            previous_document="", previous_version="", visual_document="", context_turns=(),
            turn_id="", default_model=AUTO_TEXT_MODEL):
    turn_started = time.monotonic()
    live_events = bool(arguments.progress and os.environ.get("FLUXIBRI_ASK_LIVE_EVENTS") == "1")
    emit_lock = threading.Lock()
    budget_lock = threading.Lock()
    active_context_window = DEFAULT_CONSERVATIVE_CONTEXT_WINDOW

    def emit_live(payload_dict=None, **fields):
        nonlocal active_context_window
        data = dict(payload_dict or {})
        data.update(fields)
        if data.get("kind") == "route":
            cw = data.get("context_window")
            if type(cw) is int and cw > 0:
                with budget_lock:
                    active_context_window = cw
        if not live_events:
            return
        with emit_lock:
            print(format_live_event(**data), file=sys.stderr, flush=True)

    default_route = (default_model or "").strip() or AUTO_TEXT_MODEL
    chosen_model = plan.model or default_route
    allowed_browser_url = "" if arguments.memory_only else browser_target(question)
    memory = (None if allowed_browser_url or visual_document
              or prohibits_memory(intent_text(question)) else _load_memory(arguments))
    task = work["request"] if work else question
    sources = SourceCollector(rich=not work and rich_answer_requested(
        task, has_context=bool(context_turns)), previews=arguments.answer_previews)
    tracked_dossier = work is not None and "dossier" in work
    confirmed_document = ""
    vision_version = ""
    document_evidence = None
    depth = depth_for_grant(_granted_tokens(arguments)) if not visual_document and (
        memory is not None or previous_document or arguments.runner == "pi") else None
    requested_dates = dated_opening_request(task)
    if arguments.progress:
        if resuming and work["evidence"]:
            message = t("ask.work_reuse_source")
        elif plan.prepare and work:
            message = t("ask.work_prepare_fetch" if plan.tools[0] == "web_fetch"
                        else "ask.work_prepare_search")
        elif visual_document:
            message = t("ask.vision_thinking")
        else:
            message = t("ask.thinking")
        print(message, file=sys.stderr, flush=True)
        emit_live(kind="stage", stage="vision" if visual_document else "gate",
                  label=message, requested_tier=plan.floor or ("vision" if visual_document else ""))
    append_note = not work and note_append_requested(intent_text(task))
    prompt = work_prompt(work) if resuming else question
    capsule = None
    capsule_carrier = ""
    capsule_residual = ""
    if not allowed_browser_url and not visual_document and not prohibits_memory(intent_text(question)):
        cap_budget = (
            min(DEFAULT_CARRIER_BUDGET_TOKENS, max(120, depth.budget_tokens // 2))
            if depth is not None else DEFAULT_CARRIER_BUDGET_TOKENS
        )
        res_budget = (
            max(0, depth.budget_tokens - cap_budget)
            if depth is not None else DEFAULT_RESIDUAL_BUDGET_TOKENS
        )
        include_private = bool(arguments.memory_only)
        capsule = _fetch_sessiond_capsule(
            arguments,
            "" if (resuming or plan.tools) else question,
            include_private=include_private,
            carrier_budget=cap_budget,
            residual_budget=0 if (resuming or plan.tools) else res_budget,
        )
        if capsule is not None:
            if capsule.get("carrier_fact_ids"):
                capsule_carrier = str(capsule.get("carrier_text") or "")
            capsule_residual = str(((capsule.get("residual") or {}).get("residual_text")) or "")
    system_prompt = compose_carrier_prompt(
        mode="ask",
        workspace_note=_workspace_system_note(),
        capsule_carrier=capsule_carrier,
        extra_static_sections=(model_text("memory.scope"),) if arguments.memory_only else (),
    )
    def _turn_is_private(item) -> bool:
        return bool(item.get("memory_only") or item.get("document") or item.get("private_context"))

    context = ""
    context_private = False
    recalled = ""
    if (depth and context_turns and not (work or resuming or allowed_browser_url or documents.document_path(question)
                                         or previous_document or arguments.memory_only)):
        eligible_turns = ([item for item in context_turns if not _turn_is_private(item)]
                          if PUBLIC_TOOLS.intersection(plan.tools) else context_turns)
        context, selected_turns = select_conversation(
            eligible_turns, depth.budget_tokens // 2, query=question,
            excerpt_latest_assistant=True)
        context_private = any(_turn_is_private(item) for item in selected_turns)
    if context:
        prompt = context + "\n" + question
    if arguments.memory_only:
        if capsule is not None:
            residual_hits = (capsule.get("residual") or {}).get("hits") or []
            if not residual_hits and not capsule.get("carrier_fact_ids"):
                answer = t("ask.memory_scope_no_evidence")
                report(answer=answer)
                print(answer)
                return 0 if _record_answer(owner, report, answer) else 1
            recalled = capsule_residual or capsule_carrier
            if capsule_residual:
                prompt = capsule_residual + "\n\n---\n\n" + question
        else:
            try:
                hits = FluxibriToolbox(memory=memory).memory_evidence(
                    question, question, k=depth.recall_k, max_tokens=max(0, depth.budget_tokens - 2))
            except (OSError, ValueError):
                answer = t("ask.memory_scope_unavailable")
                report(error=answer, error_type="memory_unavailable")
                print(answer)
                return 1
            if not hits:
                answer = t("ask.memory_scope_no_evidence")
                report(answer=answer)
                print(answer)
                return 0 if _record_answer(owner, report, answer) else 1
            recalled = "\n".join(hit.render() for hit in hits)
            prompt = recalled + "\n\n---\n\n" + question
    elif capsule is not None and not resuming and not plan.tools:
        if capsule_residual:
            recalled = capsule_residual
    elif memory is not None and not resuming and not plan.tools:
        # Conversation and recall share one byte-derived context budget.
        # Reserve separators too; the current question itself is never cut.
        budget = (max(0, depth.budget_tokens - ((len(context.encode("utf-8")) + 3) // 4) - 3)
                  if context else max(0, depth.budget_tokens - 2))
        recall_plan = memory.context_plan(question, budget_tokens=budget,
                                          fact_share=depth.fact_share, k=depth.recall_k)
        # In the tool-enabled Pi harness, unverified episodic prompt echoes
        # (facts_selected == 0) must not taint private_context and strip web
        # tools or leak stale unrelated prompts into an active session.
        if recall_plan["text"] and (
            arguments.runner != "pi"
            or not PUBLIC_TOOLS.intersection(plan.access.allowed())
            or recall_plan["facts_selected"] > 0
        ):
            recalled = recall_plan["text"]
            prompt = recalled + "\n\n---\n\n" + prompt
    plan.access.private_context = bool(recalled or previous_document or context_private)
    if arguments.memory_only or previous_document:
        plan.access.closed = True
    if previous_document and not visual_document:
        try:
            extracted = documents.extract(previous_document, pages_limit=depth.document_pages,
                                          char_limit=depth.document_chars, version=previous_version,
                                          query=question)
        except documents.DocumentChanged:
            error = t("ask.document_changed")
            report(error=error, error_type="document_changed")
            print(error)
            return 1
        except documents.DocumentError:
            print(t("ask.document_context_missing"))
            return 1
        prompt = "[Lokaler Dokumentauszug]\n" + documents.render(extracted, depth.name) + "\n\n" + question
        confirmed_document = previous_document
        document_evidence = extracted
    loaded_skills = (None if arguments.memory_only else
                     skills_for_turn(task, plan.requirement,
                                     forced_tool=plan.tools[0] if plan.tools else ""))
    instructions = compose_residual_turn_block(
        writing_note=work is not None and not tracked_dossier,
        append_note=not arguments.memory_only and append_note and arguments.runner == "pi",
        skills=loaded_skills.text if loaded_skills else "",
        document_grounding=bool(previous_document and not visual_document),
        residual_recall=(
            capsule_residual
            if capsule is not None and not arguments.memory_only and not resuming and not plan.tools
            else ""
        ),
    )
    incomplete = False
    served_model = ""
    served_channel = ""
    served_tier = ""
    simulated_power = False
    unconfirmed_date = False
    browser_receipt = ""
    shown_by_terminal = False
    burst_result = None
    workspace_note_meta = None
    tools_ran = []
    tools_ok = []
    written = []
    unbacked_claims = []
    web_evidence_texts = []
    ungrounded_measurements_count = 0
    tool_diagnostics = _AskToolDiagnosticsLogger()
    turn_budget = None
    if visual_document:
        try:
            content, vision_version = documents.vision_content(question, visual_document,
                                                               version=previous_version)
        except documents.VisionInputError as error:
            answer = t(str(error))
            report(error=answer, **({"error_type": "document_changed"}
                                    if str(error) == "ask.document_changed" else {}))
            print(answer)
            return 1
        # Images choose the channel by content. The text-tier model and
        # memory settings do not take part in the vision request.
        options = {"model": arguments.model} if arguments.model else {}
        if live_events:
            vision_draft = DraftStreamFilter()

            def on_vision_headers(hdrs):
                emit_live(kind="route", model=hdrs.get("X-Power-Model", ""),
                          channel=hdrs.get("X-Fluxibri-Channel", ""),
                          tier=hdrs.get("X-Power-Tier", "") or "vision",
                          warm=parse_warm_header(hdrs.get("X-Fluxibri-Warm")),
                          surplus_w=parse_surplus_header(hdrs.get("X-Power-Surplus-W")),
                          tokens=0)

            def on_vision_delta(delta):
                visible = vision_draft.feed(delta)
                if visible:
                    emit_live(kind="draft", text=visible)

            options["on_headers"] = on_vision_headers
            options["on_delta"] = on_vision_delta
        with (_InflightPoller(arguments.url, emit_live=emit_live, show_cli=arguments.progress)
              if arguments.progress else ExitStack()):
            status, payload, headers = _post_chat_retry(
                arguments.url, content, timeout=arguments.timeout,
                progress=arguments.progress, stream=True, **options)
        if status == 200:
            served_model = headers.get("X-Power-Model", "") or payload.get("model", "")
            served_channel = headers.get("X-Fluxibri-Channel", "")
            served_tier = headers.get("X-Power-Tier", "") or "vision"
            content_text = extract_choice_text(payload)
            if not content_text or has_tool_protocol(content_text):
                kind = "tool_protocol_output" if content_text else "empty_assistant"
                status, payload = 502, {"error": {"type": kind}}
            else:
                confirmed_document = visual_document
    elif (not visual_document and _maybe_run_burst_swarm(
            arguments, question, prompt, plan, sources, system_prompt,
            work=work, resuming=resuming, previous_document=previous_document,
            allowed_browser_url=allowed_browser_url, context_private=context_private,
            context_turns=context_turns, emit_live=emit_live, report=report,
            sink=(burst_sink := {}), turn_instructions=instructions)):
        burst_result = burst_sink["result"]
        burst = burst_result
        status = 200
        payload = {"choices": [{"message": {"content": burst.answer}, "finish_reason": "stop"}]}
        headers = {}
        served_model = burst.model
        served_channel = burst.channel
        served_tier = "large"
        report(swarm_burst={
            "workers": burst.workers_used,
            "queries": burst.queries,
            "verified_by": burst.verified_by,
            "verifier_skipped": burst.verifier_skipped,
            "evidence_count": burst.evidence_count,
            "surplus_w": burst.surplus_w,
            "elapsed_ms": burst.elapsed_ms,
        })
        if arguments.progress:
            stages = ", ".join(f"{w['stage']}={qualify_model(w['channel'], w['model'])}" for w in burst.workers_used)
            print(f"Swarm burst: {stages} ({len(burst.queries)} queries, {burst.evidence_count} sources)",
                  file=sys.stderr, flush=True)
    elif arguments.runner == "pi":
        from pi_adapter import PiAborted, PiError, PiRpcSession, PiTimeout, retry_pi_prompt
        from pi_tool_bridge import PiToolBridge, make_socket_dir
        from harness.dossier import DossierError, write_dossier
        from harness.pi_adapter import PiError as WriterPiError, PiTimeout as WriterPiTimeout
        # Text Q&A may search, read a source and write a note in one turn;
        # managed voice keeps the single-round latency budget.
        os.environ.setdefault("FLUXIBRI_PI_TOOL_ROUNDS", "3")  # reported, see pi_adapter
        use_sessiond_memory = (
            not arguments.no_memory
            and not arguments.memory_dir
            and not os.environ.get("FLUXIBRI_MEMORY", "").strip()
        )
        toolbox = FluxibriToolbox(gate_url=arguments.url, memory=memory,
                                  source_label="ask", source_instructions=True,
                                  browser_enabled=bool(allowed_browser_url),
                                  document_depth_fn=lambda: depth,
                                  control_socket=default_socket() if use_sessiond_memory else None,
                                  include_private=bool(arguments.memory_only),
                                  logger_obj=tool_diagnostics)
        pending = list(plan.tools)
        source_failed = False
        tool_executed = False
        document_result = None
        named_document = documents.document_path(task)
        requested_url = single_page_url(task) if not work and plan.tools == ("web_fetch",) else ""
        tool_lock = threading.Lock()
        finished = threading.Event()
        pi_turn_messages = [
            {"role": "system", "content": system_prompt},
            {"role": "user", "content": prompt},
        ]
        pi_budget_headers = {}
        pi_pruned_total = 0
        pi_saved_total = 0
        pi_tool_rounds = 0
        pi_max_rounds = int(plan.pi_options().get("tool_budget") or 3)

        def _record_pi_budget():
            nonlocal turn_budget
            with budget_lock:
                budget = TurnBudget.observe(
                    pi_turn_messages,
                    context_window=active_context_window,
                    tool_round=pi_tool_rounds,
                    max_tool_rounds=pi_max_rounds,
                    headers=pi_budget_headers,
                    pruned_count=pi_pruned_total,
                    saved_tokens=pi_saved_total,
                )
                turn_budget = budget
            emit_live(kind="budget", **budget.to_dict(), meter=format_turn_meter(budget))
            return budget

        def execute_tool(name, args, _heard, private_context):
            nonlocal work, simulated_power, browser_receipt, source_failed, tool_executed
            nonlocal confirmed_document, document_result, document_evidence, workspace_note_meta
            with tool_lock:
                if finished.is_set():
                    return model_text("ask.tool_turn_finished")
                plan.access.private_context |= private_context
                bindings = None
                if append_note and name == "note_write":
                    bindings = {"operation": "append"}
                if name == "web_fetch" and requested_url:
                    bindings = {"url": requested_url}
                if name == BROWSER_TOOL:
                    if not allowed_browser_url or browser_receipt:
                        return model_text("ask.browser_tool_already_opened")
                    bindings = {"url": allowed_browser_url}
                if name == "document_read" and named_document:
                    bindings = {"path": named_document}
                try:
                    args = plan.access.prepare(name, args, next_tool=pending[0] if pending else "",
                                               work=work, durable=owner is not None, bindings=bindings)
                except ValueError as error:
                    return str(error)
                if name == "document_read" and named_document:
                    if document_result is not None:
                        return document_result
                if arguments.progress:
                    key = _TOOL_PROGRESS_KEYS.get(name)
                    label = t(key) if key else ""
                    if label:
                        print(label, file=sys.stderr, flush=True)
                    emit_live(kind="stage", stage="tool", tool=name,
                              label=label or t("ask.thinking"))
                tool_executed = True
                tools_ran.append(name)
                if name in WEB_READ_TOOLS and not work:
                    output = toolbox.run_tool(name, args, heard=task, sources=sources)
                else:
                    output = toolbox.run_tool(name, args, heard=task)
                if name == "document_read" and named_document:
                    document_result = output
                from fluxibri.i18n import is_tool_error, wrap_tool_error
                if is_tool_error(output):
                    if name in WEB_READ_TOOLS:
                        source_failed = True
                    return output
                tools_ok.append(name)
                if name in WEB_READ_TOOLS:
                    ev_text = tool_evidence_text(output)
                    if ev_text.strip():
                        if not work:
                            eval_query = str(args.get("query") or task)
                            blocks = read_source_blocks(output)
                            flagged_blocks = []
                            substantive_blocks = []
                            for idx_b, blk in enumerate(blocks, 1):
                                lines_b = blk.splitlines()
                                label_b = f"Beleg [{idx_b}]"
                                body_start = 1
                                if len(lines_b) > 1 and re.match(r"^Beleg\s+\[\d+\]\s*$", lines_b[1].strip()):
                                    label_b = lines_b[1].strip()
                                    body_start = 2
                                body_b = "\n".join(lines_b[body_start:]).strip()
                                assessment = assess_source_evidence(body_b, eval_query)
                                if not assessment.substantive or assessment.evergreen_overview:
                                    flagged_blocks.append((label_b, assessment))
                                if assessment.substantive:
                                    substantive_blocks.append(blk)
                            if substantive_blocks:
                                web_evidence_texts.append("\n\n".join(substantive_blocks))
                            elif not blocks:
                                web_evidence_texts.append(ev_text)
                            q_note = source_quality_note(flagged_blocks)
                            if q_note:
                                if SOURCE_INSTRUCTIONS_SEPARATOR in output:
                                    head_out, tail_out = output.split(SOURCE_INSTRUCTIONS_SEPARATOR, 1)
                                    output = (
                                        head_out.rstrip() + "\n\n" + q_note
                                        + SOURCE_INSTRUCTIONS_SEPARATOR + tail_out
                                    )
                                else:
                                    output = output.rstrip() + "\n\n" + q_note
                        else:
                            web_evidence_texts.append(ev_text)
                if name == BROWSER_TOOL:
                    sep = "\nVisible page text:\n" if "\nVisible page text:\n" in output else "\nSichtbarer Seitentext:\n"
                    browser_receipt = output.split(sep, 1)[0]
                if name == "document_read" and toolbox.document_result:
                    document_evidence = toolbox.document_result
                    confirmed_document = named_document
                if name == "power_status":
                    simulated_power = toolbox.power_source in ("simulated", "development")
                if arguments.progress:
                    finding = summarize_tool_finding(
                        name, args, output,
                        document_result=toolbox.document_result if name == "document_read" else None,
                    )
                    if finding:
                        print(finding, file=sys.stderr, flush=True)
                        emit_live(kind="finding", tool=name, text=finding,
                                  finding=finding, summary=finding)
                if work:
                    try:
                        confirmed = confirm_step(work, name, args, output)
                    except ValueError as error:
                        return wrap_tool_error(error)
                    if isinstance(confirmed, dict):
                        confirmed.pop("last_error", None)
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
                elif name == "workspace_write":
                    from fluxibri.edgeever_bridge import parse_workspace_receipt
                    parsed_ws = parse_workspace_receipt(output)
                    if parsed_ws is not None:
                        workspace_note_meta = parsed_ws
                        report(workspace_note=parsed_ws)
                if work and name in WEB_READ_TOOLS and arguments.progress:
                    print(t("ask.source_read"), file=sys.stderr, flush=True)
                    emit_live(kind="stage", stage="writing", label=t("ask.source_read"))
                nonlocal pi_turn_messages, pi_pruned_total, pi_saved_total, pi_tool_rounds
                tool_entry = {"role": "tool", "name": name, "content": output}
                if name in PRIVATE_RESULT_TOOLS:
                    tool_entry["private_result"] = True
                with budget_lock:
                    pi_tool_rounds += 1
                    pi_turn_messages.append(tool_entry)
                    pi_turn_messages, step_budget = prepare_chat_messages(
                        pi_turn_messages,
                        context_window=active_context_window,
                        tool_round=pi_tool_rounds,
                        max_tool_rounds=pi_max_rounds,
                        headers=pi_budget_headers,
                    )
                    pi_pruned_total += step_budget.pruned_count
                    pi_saved_total += step_budget.saved_tokens
                _record_pi_budget()
                return output

        bridge_dir = make_socket_dir("flx-ask-")
        bridge = PiToolBridge(bridge_dir / "t.sock", execute_tool)
        route_sink = {}
        try:
            bridge.start()
            pi_options = plan.pi_options()
            if instructions:
                pi_options["turn_instructions"] = instructions
            if work and plan.tools[-1:] == ("note_write",):
                pi_options["finish_after_tool"] = "note_write"
            deadline = time.monotonic() + arguments.timeout

            def ask_model(model, options, *, prompt_text=None):
                draft_filter = DraftStreamFilter()
                writing_announced = False

                def on_pi_event(event):
                    nonlocal writing_announced
                    etype = event.get("type")
                    if etype == "fluxibri_route":
                        route_model = str(event.get("model") or "")
                        route_channel = str(event.get("channel") or "")
                        route_tier = str(event.get("tier") or "")
                        if route_model:
                            route_sink["served_model"] = route_model
                        if route_channel:
                            route_sink["served_channel"] = route_channel
                        if route_tier:
                            route_sink["served_tier"] = route_tier
                        with budget_lock:
                            pi_budget_headers.update({
                                "X-Power-Tier": route_tier,
                                "X-Power-Tokens": int(event.get("tokens") or 0),
                                "X-Power-Surplus-W": event.get("surplus_w"),
                            })
                        route_fields = {
                            "kind": "route",
                            "model": route_model,
                            "channel": route_channel,
                            "tier": route_tier,
                            "tokens": int(event.get("tokens") or 0),
                        }
                        warm = parse_warm_header(event.get("warm"))
                        if warm is not None:
                            route_fields["warm"] = warm
                        surplus_w = parse_surplus_header(event.get("surplus_w"))
                        if surplus_w is not None:
                            route_fields["surplus_w"] = surplus_w
                        emit_live(**route_fields)
                        _record_pi_budget()
                        emit_live(kind="stage", stage="writing" if tool_executed else "thinking",
                                  label=t("ask.thinking"))
                    elif etype in ("message_start", "tool_execution_start"):
                        draft_filter.reset()
                        writing_announced = False
                        emit_live(kind="draft_reset")
                    elif etype == "tool_execution_end":
                        draft_filter.reset()
                        writing_announced = False
                        emit_live(kind="draft_reset")
                        emit_live(kind="stage", stage="writing", label=t("ask.thinking"))
                    elif etype == "message_update":
                        # Never stream provisional prose while a required tool
                        # (e.g. web_search) has not executed yet; a small model
                        # skipping tool_choice would otherwise flash hallucinated text.
                        if pending and not tool_executed:
                            return
                        ame = event.get("assistantMessageEvent") or {}
                        if isinstance(ame, dict) and ame.get("type") == "text_delta":
                            visible = draft_filter.feed(str(ame.get("delta") or ""))
                            if visible:
                                if not writing_announced:
                                    writing_announced = True
                                    emit_live(kind="stage", stage="writing", label=t("ask.thinking"))
                                emit_live(kind="draft", text=visible)

                call_options = {**options, "on_event": on_pi_event} if live_events else options

                def run_attempt(remaining):
                    draft_filter.reset()
                    with budget_lock:
                        attempt_window = active_context_window
                    with (_InflightPoller(arguments.url, emit_live=emit_live, show_cli=arguments.progress)
                          if arguments.progress else ExitStack()):
                        with PiRpcSession(gate_url=arguments.url, job_class="interactive", model=model,
                                          tools=tool_names, tool_socket=bridge.path, system_prompt=system_prompt,
                                          binary=arguments.pi_bin, timeout=remaining,
                                          context_window=attempt_window) as session:
                            return session.prompt(
                                prompt if prompt_text is None else prompt_text,
                                **call_options,
                            )

                def on_retry(action, error, delay):
                    if arguments.progress:
                        key = ("ask.retry_model_loading" if action["loading"]
                               else "ask.retry_transient")
                        retry_msg = (t(key, seconds=int(delay)) if action["loading"]
                                     else t(key, status=error.status, seconds=int(delay)))
                        print(retry_msg, file=sys.stderr, flush=True)
                        emit_live(kind="stage", stage="gate", label=retry_msg)

                return retry_pi_prompt(run_attempt, deadline=deadline, on_retry=on_retry)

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

                        write_dossier(
                            work, save_dossier, gate_url=arguments.url,
                            model=chosen_model, binary=arguments.pi_bin, deadline=deadline,
                            notes_dir=toolbox.notes_dir,
                            progress=(lambda line: print(line, file=sys.stderr, flush=True)) if arguments.progress else None,
                            live_event=emit_live if live_events else None,
                            route_sink=route_sink,
                        )
                        if isinstance(route_sink.get("workspace_note"), dict):
                            workspace_note_meta = route_sink["workspace_note"]
                            report(workspace_note=workspace_note_meta)
                        pending.clear()
                    result = {"text": "", **route_sink}
                else:
                    result = ask_model(chosen_model, pi_options)
            except PiError as error:
                if error.error_type != "output_limit":
                    raise
                limit_error = error
                result = {"stop_reason": "length"}
            if (result.get("stop_reason") == "length" and plan.floor == "small"
                    and not allowed_browser_url and not work and not tool_executed
                    and not MUTATING_TOOLS.intersection(plan.access.allowed())
                    and time.monotonic() < deadline):
                emit_live(kind="draft_reset")
                if arguments.progress:
                    print(t("ask.retry_larger"),
                          file=sys.stderr, flush=True)
                    emit_live(kind="stage", stage="gate", label=t("ask.retry_larger"))
                retry_options = {**pi_options, "required_tier": "large", "prefer_small": False}
                try:
                    result = ask_model(default_route, retry_options)
                except PiError:
                    if not result.get("text", "").strip():
                        raise
            elif limit_error is not None:
                raise limit_error
            if (not tracked_dossier and not work and not allowed_browser_url
                    and result.get("stop_reason") != "length"
                    and any(tool_name in WEB_READ_TOOLS for tool_name in tools_ran)
                    and str(result.get("text") or "").strip()):
                evidence_blob = "\n\n".join(web_evidence_texts)
                grounding_context = "\n\n".join(part for part in (question, context, recalled) if part)
                ungrounded = find_ungrounded_measurements(
                    str(result.get("text") or ""), evidence_blob, grounding_context)
                if ungrounded:
                    ungrounded_measurements_count = len(ungrounded)
                    repaired = False
                    if time.monotonic() < deadline:
                        emit_live(kind="draft_reset")
                        repair_prompt = grounded_repair_prompt(
                            question, ungrounded,
                            evidence=evidence_blob,
                            source_count=len(sources.cards),
                        )
                        repair_options = {
                            "required_tier": plan.floor or "small",
                            "disable_tools": True,
                        }
                        if instructions:
                            repair_options["turn_instructions"] = instructions
                        repair_model = (
                            (arguments.model or "").strip()
                            or (os.environ.get("FLUXIBRI_ASK_MODEL") or "").strip()
                            or default_route
                        )
                        try:
                            repair_result = ask_model(
                                repair_model,
                                repair_options,
                                prompt_text=repair_prompt,
                            )
                        except PiError:
                            repair_result = None
                        if isinstance(repair_result, dict):
                            repaired_text = str(repair_result.get("text") or "").strip()
                            if repaired_text and not find_ungrounded_measurements(
                                    repaired_text, evidence_blob, grounding_context):
                                result = repair_result
                                repaired = True
                    if not repaired:
                        result = {
                            **result,
                            "text": ungrounded_fallback_answer(
                                ungrounded, has_sources=bool(sources.cards)),
                            "stop_reason": "stop",
                        }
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
            served_model = result.get("served_model", "") or route_sink.get("served_model", "")
            served_channel = result.get("served_channel", "") or route_sink.get("served_channel", "")
            served_tier = result.get("served_tier", "") or route_sink.get("served_tier", "")
            pi_result_budget = result.get("turn_budget")
            with budget_lock:
                if served_tier and not pi_budget_headers.get("X-Power-Tier"):
                    pi_budget_headers["X-Power-Tier"] = served_tier
                if isinstance(pi_result_budget, dict):
                    if pi_result_budget.get("power_tokens") and not pi_budget_headers.get("X-Power-Tokens"):
                        pi_budget_headers["X-Power-Tokens"] = pi_result_budget["power_tokens"]
                    if "power_surplus_w" in pi_result_budget and pi_budget_headers.get("X-Power-Surplus-W") is None:
                        pi_budget_headers["X-Power-Surplus-W"] = pi_result_budget["power_surplus_w"]
                should_record = turn_budget is None or bool(pi_result_budget)
            if should_record:
                _record_pi_budget()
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
            message = ("ask.note_pending" if work else
                       "ask.document_read_failed" if pending[0] == "document_read" and document_result is not None
                       else "ask.tool_failed")
            payload = {"choices": [{"message": {
                "content": t(message)}}]}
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
        chat_options = {
            "model": chosen_model,
            "required_tier": plan.floor,
            "system_prompt": system_prompt,
            "turn_instructions": instructions,
        }
        if live_events:
            chat_draft = DraftStreamFilter()

            def on_chat_headers(hdrs):
                emit_live(kind="route", model=hdrs.get("X-Power-Model", ""),
                          channel=hdrs.get("X-Fluxibri-Channel", ""),
                          tier=hdrs.get("X-Power-Tier", ""),
                          warm=parse_warm_header(hdrs.get("X-Fluxibri-Warm")),
                          surplus_w=parse_surplus_header(hdrs.get("X-Power-Surplus-W")),
                          tokens=int(hdrs.get("X-Power-Tokens") or 0) if str(hdrs.get("X-Power-Tokens") or "").isdigit() else 0)

            def on_chat_delta(delta):
                visible = chat_draft.feed(delta)
                if visible:
                    emit_live(kind="draft", text=visible)

            chat_options["stream"] = True
            chat_options["on_headers"] = on_chat_headers
            chat_options["on_delta"] = on_chat_delta
        with (_InflightPoller(arguments.url, emit_live=emit_live, show_cli=arguments.progress)
              if arguments.progress else ExitStack()):
            status, payload, headers = _post_chat_retry(
                arguments.url, prompt, timeout=arguments.timeout,
                progress=arguments.progress, **chat_options)
        if status == 200:
            served_model = headers.get("X-Power-Model", "")
            served_channel = headers.get("X-Fluxibri-Channel", "")
            served_tier = headers.get("X-Power-Tier", "")
            observed_user = (
                append_prompt_section(instructions, prompt)
                if instructions and isinstance(prompt, str)
                else prompt
            )
            turn_budget = TurnBudget.observe(
                [{"role": "system", "content": system_prompt}, {"role": "user", "content": observed_user}],
                context_window=active_context_window,
                tool_round=0,
                max_tool_rounds=0,
                headers=headers,
            )
            emit_live(kind="budget", **turn_budget.to_dict(), meter=format_turn_meter(turn_budget))
        if status == 200:
            if has_tool_protocol(extract_choice_text(payload, strip_think=False)):
                status, payload = 502, {"error": {"type": "tool_protocol_output"}}
    elapsed_ms = max(1, int(round((time.monotonic() - turn_started) * 1000)))
    if served_model:
        route_report = {"served_model": served_model, "elapsed_ms": elapsed_ms}
        if served_channel:
            route_report["served_channel"] = served_channel
        if served_tier:
            route_report["served_tier"] = served_tier
        report(**route_report)
        if arguments.progress:
            if served_channel:
                print(t("ask.served_route", model=served_model, channel=served_channel),
                      file=sys.stderr, flush=True)
            else:
                print(t("ask.served_model", model=served_model), file=sys.stderr, flush=True)
    if arguments.progress and status == 200 and turn_budget is not None:
        print(format_turn_meter(turn_budget), file=sys.stderr, flush=True)
    answer = friendly(status, payload, headers)
    if browser_receipt:
        answer = browser_receipt + "\n\n" + answer
    if status != 200 and isinstance(work, dict) and not work.get("note"):
        err = ((payload or {}).get("error") or {})
        work["last_error"] = {
            "type": str(err.get("type") or "error")[:80],
            "message": str(answer)[:300],
        }
        if owner is not None:
            try:
                saved = checkpoint(owner("session.work_checkpoint", checkpoint=work).get("work"))
                if isinstance(saved, dict):
                    work = saved
            except (WorkUnavailable, ApiError, OSError, ValueError, TypeError):
                pass
        work_id = str(work.get("id") or "").strip()
        if work_id:
            answer = answer + "\n" + t("cli.chats.resume_hint", command=f"fluxibri ask --resume {work_id}")
    if unconfirmed_date:
        answer = (t("ask.unconfirmed_date")
                  + ("\n\n" + answer if work or status >= 400 else ""))
    if status == 200 and simulated_power:
        answer = t("ask.simulated_power") + "\n\n" + answer
    truncated = (status == 200 and
                 (payload.get("choices") or [{}])[0].get("finish_reason") == "length")
    cards = sources.for_answer(answer) if status == 200 and not incomplete else []
    sanitized_out_of_range = []
    if status == 200 and not incomplete and not truncated:
        valid_card_numbers = {
            int(card["number"]) for card in cards
            if isinstance(card, dict) and type(card.get("number")) is int
        }
        cleaned_answer, sanitized_out_of_range = sanitize_out_of_range_citations(
            answer, len(cards), valid_numbers=valid_card_numbers,
        )
        if sanitized_out_of_range:
            answer = cleaned_answer or t("http.empty_assistant")
            report(out_of_range_citations=sanitized_out_of_range)
    unverified_urls = []
    unverified_note = ""
    if status == 200 and not incomplete and not truncated:
        allowed_urls_text = "\n".join([str(question or ""), str(browser_receipt or "")])
        unverified_urls = find_unverified_urls(
            answer, verified_sources=sources.cards, allowed_text=allowed_urls_text)
        if unverified_urls:
            key = ("ask.unverified_urls_no_media"
                   if sources.rich and not cards else "ask.unverified_urls")
            unverified_note = t(key, urls=", ".join(unverified_urls[:4]))
            answer = answer.rstrip() + "\n\n" + unverified_note
            report(unverified_urls=unverified_urls[:8])
    if status == 200 and not incomplete and not truncated:
        document_sources = documents.citations(answer, document_evidence)
        if document_sources:
            report(document_sources=document_sources)
            answer = documents.citation_text(answer, document_sources)
    claim_note = ""
    if status == 200 and not incomplete and not truncated:
        backed_tools = set(tools_ok)
        if written or (work and work.get("note")):
            backed_tools.add("note_write")
        if workspace_note_meta:
            backed_tools.add("workspace_write")
        unbacked = find_unbacked_work_claims(answer, backed_tools)
        if unbacked:
            unbacked_claims = unbacked
            claim_note = t("ask.claim_without_tool")
            answer = answer.rstrip() + "\n\n" + claim_note
            report(claim_without_tool=unbacked)
    if not shown_by_terminal or unconfirmed_date or simulated_power:
        print(_format_answer_for_stdout(answer), flush=truncated)
    elif unverified_note or claim_note:
        for note in (unverified_note, claim_note):
            if note:
                print("\n" + note, flush=truncated)
    if cards:
        print("\n" + format_answer_sources(cards))
        places = (map_places(cards, answer)
                  if answer_map_allowed(question) and answer_map_allowed(task) else [])
        report(sources=cards, **({"map_places": places} if places else {}))
    workspace_note_exported = bool(workspace_note_meta)
    if status == 200 and not incomplete and not truncated and burst_result is not None:
        from burst_swarm import export_to_edgeever
        note_meta = export_to_edgeever(question, burst_result, cards)
        if note_meta:
            workspace_note_meta = note_meta
            workspace_note_exported = True
            report(workspace_note=note_meta)
            print(f"\nWorkspace note: {note_meta['url']}", flush=True)
    elif status == 200 and not incomplete and not truncated and tracked_dossier and workspace_note_meta:
        print(f"\nWorkspace note: {workspace_note_meta['url']}", flush=True)
    if status == 200 and not incomplete and not truncated and (not shown_by_terminal or unverified_note or claim_note):
        report(answer=answer)
    if incomplete or status != 200:
        report(error=answer, error_type=(payload.get("error") or {}).get("type", ""),
               http_status=status)
    if truncated:
        report(partial_answer=answer)
        print(t("ask.output_limit"), file=sys.stderr, flush=True)
    if owner is not None and status == 200 and not incomplete and not truncated:
        fields = {"document": confirmed_document} if confirmed_document else {}
        if document_evidence:
            fields["document_version"] = document_evidence["version"]
        elif vision_version:
            fields["document_version"] = vision_version
        if cards:
            fields["sources"] = clean_sources(cards)
        if plan.access.private_context:
            fields["private_context"] = True
        if not _record_answer(owner, report, answer, **fields):
            return 1
        if confirmed_document:
            report(document_context=True)
    if (not arguments.memory_only and memory is not None and status == 200 and not incomplete and not truncated
            and "memory_search" not in plan.tools and not prohibits_writes(intent_text(question))):
        # Keep new user input. An answer derived from recalled evidence would
        # duplicate that evidence under a new timestamp.
        memory.append({"kind": "ask", "prompt": question or task,
                       "summary": "" if recalled or document_evidence else answer[:300]})
    if (capsule is not None and not arguments.memory_only and not arguments.no_memory
            and status == 200 and not incomplete and not truncated
            and "memory_save" not in tools_ok
            and not prohibits_memory(intent_text(question))
            and not prohibits_writes(intent_text(question))):
        _persist_stage1_captures(question, source_ref=f"ask:{turn_id}" if turn_id else "ask")
    burst_meta = None
    if burst_result is not None:
        if burst_result.queries and "web_search" not in tools_ran:
            tools_ran.append("web_search")
        burst_meta = {
            "worker_count": len(burst_result.workers_used),
            "stages": [
                {
                    "stage": str(w.get("stage") or ""),
                    "channel": str(w.get("channel") or ""),
                    "duration_ms": int(w.get("duration_ms") or 0),
                }
                for w in burst_result.workers_used
            ],
            "verified_by": burst_result.verified_by,
            "verifier_skipped": bool(burst_result.verifier_skipped),
            "evidence_count": int(burst_result.evidence_count),
            "surplus_w": burst_result.surplus_w,
            "elapsed_ms": int(burst_result.elapsed_ms),
        }
    out_of_range = (
        sorted(set(sanitized_out_of_range))
        if sanitized_out_of_range
        else (find_out_of_range_citations(answer, len(cards)) if status == 200 else [])
    )
    if turn_id:
        append_ask_event({
            "turn_id": turn_id,
            "features": list(plan.requirement.features),
            "required_tier": plan.floor or "",
            "served_model": served_model,
            "served_channel": served_channel,
            "served_tier": served_tier,
            "elapsed_ms": elapsed_ms,
            "http_status": int(status),
            "error_type": str((payload.get("error") or {}).get("type") or "") if status != 200 else "",
            "incomplete": bool(incomplete),
            "truncated": bool(truncated),
            "tools_ran": list(tools_ran),
            "sources_count": len(cards),
            "unverified_urls_count": len(unverified_urls),
            "out_of_range_citations": out_of_range,
            "ungrounded_measurements_count": ungrounded_measurements_count,
            "workspace_note": bool(workspace_note_exported),
            "claim_without_tool": list(unbacked_claims),
            **({"tool_diagnostics": list(tool_diagnostics.entries)}
               if tool_diagnostics.entries else {}),
            **({"turn_budget": turn_budget.to_dict()} if turn_budget is not None else {}),
            **({"swarm_burst": burst_meta} if burst_meta is not None else {}),
        })
    return 0 if status == 200 and not incomplete and not truncated else 1


if __name__ == "__main__":
    sys.exit(main())
