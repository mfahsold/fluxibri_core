"""Friendly voice-first terminal menu for Fluxibri household users."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import tempfile
import time
from typing import Any, Dict, Mapping, Optional
from unicodedata import category, east_asian_width

from .api import ApiError, ControlClient
from .config import (
    active_persona,
    default_socket,
    default_tasks_dir,
    repo_root,
)
from .ui_strings import t
from .map_cli import shortcut as map_shortcut, show as show_map
from .model3d import FINISHED as DESIGN_TERMINAL
from .photo_booth import is_shortcut as photo_shortcut, main as photo_booth
from .presentation import (
    answer_with_sources,
    explain_api_error,
    scheduler_summary,
    summarize_power_state,
)
from .prompts import persona_display_name
from .tasks import (
    create_receipt_task,
    create_task,
    list_tasks,
    task_queue_summary,
    task_snapshot,
)
from .terminal import read_text, saved_text, show_copy_status
from .openui import render_answer_terminal
from .fleet import collect_fleet, render_fleet
from .system_status import render_system_devices_summary
from .voice_client import run_session

REPO = repo_root()
TASKS_DIR = default_tasks_dir()
RECENT_CONVERSATIONS = 10
RECENT_RESULTS = 8


def _use_color() -> bool:
    if os.environ.get("NO_COLOR") or os.environ.get("TERM") == "dumb":
        return False
    try:
        return sys.stdout.isatty()
    except Exception:
        return False


def _style(text: str, code: str) -> str:
    if not _use_color():
        return text
    return f"\033[{code}m{text}\033[0m"


def _bold(text: str) -> str:
    return _style(text, "1")


def _dim(text: str) -> str:
    return _style(text, "2")


def _key(key: str) -> str:
    return _style(f"[{key}]", "1;36")


def _width() -> int:
    return max(24, min(76, shutil.get_terminal_size().columns))


def _render_answer(text: str, *, width: Optional[int] = None,
                   color: Optional[bool] = None) -> str:
    """Render saved or interactive answers, including OpenUI blocks, for the TUI."""
    cleaned = saved_text(text)
    if not cleaned:
        return ""
    term_width = _width() if width is None else width
    use_color = _use_color() if color is None else color
    return render_answer_terminal(cleaned, width=term_width, color=use_color)


def _cells(text: str) -> int:
    return sum(0 if category(char) in {"Cf", "Mn", "Me"} else
               2 if east_asian_width(char) in {"F", "W"} else 1 for char in text)


def _take_cells(text: str, width: int) -> str:
    end = 0
    for char in text:
        width -= _cells(char)
        if width < 0:
            break
        end += 1
    return text[:end]


def _one_line(value: Any) -> str:
    return " ".join(saved_text(value or "").split())


def _clip(text: str, width: int) -> str:
    if _cells(text) <= width:
        return text
    if width <= 0:
        return ""
    prefix = _take_cells(text, width - 1)
    if len(prefix) < len(text) and not text[len(prefix)].isspace() and " " in prefix:
        whole_words = prefix.rsplit(" ", 1)[0]
        if _cells(whole_words) >= width * 0.6:
            prefix = whole_words
    return prefix.rstrip(" ·\u200d") + "…"


def _wrap(text: str) -> str:
    """Keep terminal chrome inside the same column at narrow window sizes."""
    limit = _width()
    lines = []
    for paragraph in saved_text(text).expandtabs(4).split("\n"):
        if _cells(paragraph) <= limit:
            lines.append(paragraph.rstrip())
            continue
        indent = " " * min(limit - 2, len(paragraph) - len(paragraph.lstrip(" ")))
        line = indent
        for word in paragraph.strip().split():
            space = " " if line != indent else ""
            if _cells(line + space + word) <= limit:
                line += space + word
                continue
            if line != indent:
                lines.append(line)
            while _cells(indent + word) > limit:
                part = _take_cells(word, limit - len(indent))
                lines.append(indent + part)
                word = word[len(part):]
            line = indent + word
        lines.append(line.rstrip())
    return "\n".join(lines)


def _action(key: str, label: str, detail: str = "") -> str:
    room = _width() - _cells(key) - 5
    title = _clip(_one_line(label), room)
    remaining = room - _cells(title) - 3
    hint = _one_line(detail)
    if _cells(hint) > remaining:
        hint = _clip(hint, remaining) if remaining >= 8 else ""
    return f"  {_key(key)} " + _bold(title) + (_dim(" · " + hint) if hint else "")


def _command_bar(*commands: tuple[str, str]) -> str:
    """Wrap between controls so a shortcut never breaks away from its label."""
    lines = []
    line = "  "
    used = 2
    for key, label in commands:
        cells = len(key) + 3 + _cells(label)
        gap = "  " if used > 2 else ""
        if used + len(gap) + cells > _width() and used > 2:
            lines.append(line)
            line, used, gap = "  ", 2, ""
        line += f"{gap}{_key(key)} {label}"
        used += len(gap) + cells
    return "\n".join([*lines, line])


def _list_row(key: str, title: str, detail: str = "") -> str:
    """Show an addressable record with its status, even on a narrow terminal."""
    key, title, detail = map(_one_line, (key, title, detail))
    available = _width() - _cells(key) - 5
    if available < 12:
        return _style(key, "1;36") + "\n" + _bold(_wrap("  " + title)) + (
            "\n" + _dim(_wrap("  " + detail)) if detail else "")
    prefix = f"  {_key(key)} "
    if detail and available - 3 - _cells(detail) >= 14:
        return prefix + _bold(_clip(title, available - 3 - _cells(detail))) + _dim(" · " + detail)
    return prefix + _bold(_clip(title, available)) + ("\n" + _dim(_wrap("    " + detail)) if detail else "")


def _client(socket_path: Path) -> ControlClient:
    return ControlClient(socket_path, timeout=10.0)


def _fetch_status(client: ControlClient, profile: Optional[str] = None) -> Optional[Dict[str, Any]]:
    try:
        options = {"profile": profile} if profile is not None else {}
        data = client.workspace_status(
            recent_sessions=RECENT_CONVERSATIONS,
            include_queue=True,
            include_system=True,
            **options,
        )
    except Exception:
        return None
    if isinstance(data, dict) and ("power" in data or "sessions" in data):
        return data
    return None


def _resolve_persona_name(profile: Optional[str] = None) -> str:
    return persona_display_name(active_persona(profile))


def _pi_missing(status: Mapping[str, Any]) -> bool:
    setup = status.get("setup")
    return isinstance(setup, dict) and setup.get("pi_runner_available") is False


def _render_banner(status: Optional[Dict[str, Any]]) -> str:
    """Build a compact solar status header for the main menu."""
    rule = _dim("─" * _width())
    title = "☀  Fluxibri"
    product = " · " + t("tui.product")
    lines = ["", _style(title, "1;36") + (_dim(product) if _cells(title + product) <= _width() else ""),
             rule]
    if not status or not isinstance(status.get("power"), dict):
        lines.append(_wrap(t("tui.no_status")))
        return "\n".join(lines)

    power = status["power"]
    if power.get("reachable") is False:
        lines.append(_wrap(t("tui.gate_down")))
        return "\n".join(lines)
    if power.get("error"):
        lines.append(_wrap(t("tui.power_down")))
        return "\n".join(lines)

    summary = summarize_power_state(power)
    ready = []
    if summary["allowed"]:
        ready.append(t("tui.ready.questions") if summary["tier"] == "large"
                     else t("tui.ready.short_questions"))
    if summary["voice_ok"]:
        ready.append(t("tui.ready.voice"))
    available = ready or [t("tui.ready.pause")]
    if summary["voice_busy"]:
        available.append(t("tui.ready.voice_busy"))
    elif summary["voice_image_busy"]:
        available.append(t("tui.ready.voice_image_busy"))
    elif not summary["voice_configured"]:
        available.append(t("tui.setup.voice"))
    missing = _pi_missing(status)
    color = "1;35" if summary["dev_mode"] else "1;32" if ready and not missing else "1;33"
    lines.append(_style(_wrap("  " + " · ".join(available)), color))
    if missing:
        lines.append(_wrap(t("tui.setup.pi")))
    if summary["dev_mode"]:
        lines.append(_dim(_wrap(t("tui.dev_hint"))))
    else:
        readings = t("tui.energy_summary", solar=summary["pv_w"], surplus=summary["surplus_w"])
        lines.append(_dim(_wrap("  " + readings)))
        if summary["simulated"]:
            lines.append(_dim(_wrap("  " + t("power.source.simulated"))))
    if not ready:
        reason = "  " + summary["reason"]
        wait = t("tui.wait.short", wait=summary["wait"]) if summary["wait"] else ""
        if wait and _cells(reason + " · " + wait) <= _width():
            lines.append(reason + " · " + wait)
        else:
            lines.append(_wrap(reason))
            if wait:
                lines.append(_dim(_wrap("  " + wait)))
    system = status.get("system")
    if isinstance(system, Mapping):
        devices_summary = render_system_devices_summary(system)
        if devices_summary:
            lines.append(_dim(_wrap("  " + devices_summary)))

    return "\n".join(lines)


def _render_status_view(status: Optional[Dict[str, Any]],
                        pending_count: int = 0,
                        result_count: int = 0) -> str:
    """Build a friendly, jargon-free energy and household status report."""
    heading = "\n" + _bold(t("status.title")) + "\n"
    lines = []
    queue_lines = [t("status.tasks", pending=pending_count, done=result_count)]
    scheduler = ((status or {}).get("queue") or {}).get("scheduler")
    if scheduler:
        queue_lines.append(scheduler_summary(scheduler))
    if not status or not isinstance(status.get("power"), dict):
        lines.append(t("status.no_data"))
        lines.append(t("status.no_data.tip"))
        lines.extend(queue_lines)
        return heading + _wrap("\n".join(lines))

    power = status["power"]
    if power.get("reachable") is False or power.get("error"):
        err = power.get("error") or t("status.power_down.fallback")
        lines.append(t("status.power_down", error=err))
        lines.append(t("status.power_down.pause"))
        lines.append(t("status.power_down.tip"))
        lines.extend(queue_lines)
        return heading + _wrap("\n".join(lines))

    summary = summarize_power_state(power)
    lines.append("")
    lines.append(t("status.plant"))
    lines.append(t("status.pv", watts=summary["pv_w"]))
    lines.append(t("status.load", watts=summary["load_w"]))
    if summary["charge_w"] > 0:
        lines.append(t("status.charge", watts=summary["charge_w"]))
    lines.append(t("status.surplus", watts=summary["surplus_w"]))
    if summary["soc"] is not None:
        lines.append(t("status.soc", percent=summary["soc"]))

    lines.append("")
    lines.append(t("status.possible"))
    if _pi_missing(status):
        lines.append(t("tui.setup.pi"))
    if summary["allowed"]:
        lines.append(t("status.questions.full") if summary["tier"] == "large"
                     else t("status.questions.small"))
    else:
        wait_note = t("tui.wait_suffix", wait=summary["wait"]) if summary["wait"] else ""
        lines.append(t("status.questions.pause", reason=summary["reason"], wait=wait_note))

    if not summary["voice_configured"]:
        lines.append(t("status.voice.setup"))
    elif summary["voice_ok"]:
        mins = summary["voice_minutes"] or 1
        lines.append(t("status.voice.ok", minutes=mins))
    else:
        lines.append(t("status.voice.pause", reason=summary["voice_reason"]))

    if summary["vision_configured"]:
        if summary["vision_ok"]:
            lines.append(t("status.vision.ok"))
        else:
            wait_note = (t("tui.wait_suffix", wait=summary["vision_wait"])
                         if summary["vision_wait"] else "")
            lines.append(t("status.vision.pause",
                           reason=summary["vision_reason"] + wait_note))

    lines.extend(queue_lines)

    if summary["budget_wh"]:
        lines.append(t("status.budget", used=float(summary["used_wh"] or 0),
                        budget=float(summary["budget_wh"])))

    sessions = [s for s in (status.get("sessions") or [])
                if s.get("lifecycle") not in ("closed", "failed")]
    if sessions:
        lines.append("")
        lines.append(t("status.sessions", count=len(sessions)))

    lines.append("")
    if summary.get("dev_mode"):
        lines.append(t("status.dev_hint"))
    elif summary["simulated"]:
        lines.append("  " + t("power.source.simulated"))
    lines.append(t("status.tip"))
    return heading + _wrap("\n".join(lines))


def _render_help(persona_name: str) -> str:
    lines = [
        "",
        t("tui.help.intro"),
        t("tui.help.decides"),
        "",
        t("tui.help.what"),
        t("tui.help.speak", persona=persona_name),
        t("tui.help.speak_stop"),
        t("tui.help.resume"),
        t("tui.help.chat"),
        t("tui.help.ask"),
        t("tui.help.photo"),
        t("tui.help.ask_2"),
        t("tui.help.energy"),
        t("tui.help.tasks"),
        t("tui.help.tasks_2"),
        t("tui.help.memory"),
        t("tui.help.memory_2"),
        t("tui.help.check"),
        "",
        t("tui.help.examples"),
        t("tui.help.example.1"),
        t("tui.help.example.2"),
        t("tui.help.example.3"),
        "",
        t("tui.help.honest"),
        t("tui.help.honest_2"),
    ]
    return "\n" + _bold(t("tui.help.title")) + "\n" + _wrap("\n".join(lines))


def _rate_last_turn(since: float = 0.0) -> None:
    """One optional label per conversation - never one per answer."""
    from .feedback import last_turn, record
    turn = last_turn()
    if not sys.stdin.isatty() or turn is None or (since and (turn.get("at") or 0) < since):
        return
    try:
        raw = input(t("tui.rating")).strip().lower()
    except (EOFError, KeyboardInterrupt):
        print()
        return
    label = {"g": "gut", "gut": "gut", "good": "gut",
             "s": "schlecht", "schlecht": "schlecht", "poor": "schlecht"}.get(raw)
    if not label:
        return
    try:
        record(label)
    except ValueError as error:
        print(t("tui.rating_failed", error=error))
        return
    print(t("tui.rating_saved", label=t("tui.rating.good" if label == "gut" else "tui.rating.poor")))


def _voice(client: ControlClient, profile: Optional[str], resume: str = "", *, on_answer=None,
           context_session="", on_context=None) -> int:
    print(_dim(t("tui.voice_mode")))
    previous = _read_history(client, resume) if resume else {}
    started = time.time()
    sessions = []
    try:
        options = {"context_session": context_session} if context_session else {}
        result = run_session(client, profile=profile, resume=resume, on_session=sessions.append, **options)
    except (OSError, RuntimeError, ValueError) as error:
        print("Fluxibri Voice: %s" % error, file=sys.stderr)
        return 1
    has_outcome = bool(sessions) and _show_outcome(
        client, sessions[0], after=started, previous=previous, on_answer=on_answer)
    if result in (0, 130):
        if sessions and on_context:
            on_context(sessions[0])
        if not has_outcome:
            _rate_last_turn(since=started)
        return 0
    return result


def _saved_sessions(status: Optional[Dict[str, Any]], *, voice_only: bool = True) -> list:
    """Finished conversations, newest first."""
    sessions = [item for item in ((status or {}).get("sessions") or [])
                if isinstance(item, dict)
                and (not voice_only or item.get("kind", "voice") == "voice")
                and item.get("lifecycle") in ("closed", "failed")]
    sessions.sort(key=lambda item: item.get("updated_at") or 0, reverse=True)
    return sessions


def _rounds(count: Any) -> str:
    """A conversation's turns with the correct singular or plural label."""
    try:
        number = int(count)
    except (TypeError, ValueError):
        number = 0
    return t("tui.rounds", count=number) if number == 1 else t("tui.rounds_many", count=number)


def _excerpt(text: Any, limit: int = 48) -> str:
    return _clip(_one_line(text), limit)


def _session_title(session: Dict[str, Any]) -> str:
    previous = session.get("last_turn") or {}
    return (session.get("title") or session.get("transcript") or session.get("answer")
            or previous.get("user") or previous.get("assistant") or t("tui.conversation"))


def _session_detail(session: Dict[str, Any]) -> str:
    parts = []
    if session.get("updated_at"):
        parts.append(time.strftime("%d.%m.", time.localtime(session["updated_at"])))
    parts.append(_rounds(session.get("history_turns", 0)))
    return " · ".join(parts)


def _choose_session(saved: list, *, explicit: bool = False) -> Optional[Dict[str, Any]]:
    """Choose a saved conversation, with an explicit choice for memory review."""
    if not saved:
        print(t("tui.no_conversation"))
        return None
    if len(saved) == 1 and not explicit:
        return saved[0]
    print("\n" + _bold(t("menu.chat")))
    for index, session in enumerate(saved[:RECENT_CONVERSATIONS], 1):
        print(_list_row(str(index), _session_title(session), _session_detail(session)))
    try:
        default = t("tui.back") if explicit else "1"
        prompt = t("tui.choose_conversation", last=min(len(saved), RECENT_CONVERSATIONS), default=default)
        raw = input(_wrap(prompt) + " ").strip().lower()
    except (EOFError, KeyboardInterrupt):
        print()
        return None
    if raw == "1" or (not raw and not explicit):
        return saved[0]
    if raw in ("", "q"):
        return None
    if raw.isdigit() and 2 <= int(raw) <= min(len(saved), RECENT_CONVERSATIONS):
        return saved[int(raw) - 1]
    print(t("tui.pick_number"))
    return None


def _read_history(client, session_id: str) -> dict:
    if not session_id:
        return {}
    try:
        return client.call("session.history", session_id=session_id)
    except (ApiError, OSError):
        return {}


def _latest_saved_answer(client, saved: list) -> str:
    for chat in saved:
        history = _read_history(client, chat.get("id", ""))
        for turn in reversed(history.get("turns", ())):
            if turn.get("assistant"):
                return answer_with_sources(turn["assistant"], turn.get("sources"))
    return ""


def _offer_notes(names, continue_voice=None) -> bool:
    if not names:
        return False
    from .chat_view import note_path, note_title, notes_dir, read_or_open_note

    root = notes_dir()
    paths = []
    for name in dict.fromkeys(names):
        path = note_path(root, name)
        if path is None:
            print(t("tui.note_missing", name=_excerpt(name)))
        else:
            paths.append(path)
    if not paths:
        return bool(names)
    if len(paths) == 1:
        print(t("tui.note_saved", title=note_title(paths[0])))
    else:
        for number, path in enumerate(paths, 1):
            print(f"  [{number}] {note_title(path)}")
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        return True
    try:
        if len(paths) > 1:
            choice = input(t("tui.choose_note")).strip()
            if not choice.isdigit() or not 1 <= int(choice) <= len(paths):
                return True
            paths = [paths[int(choice) - 1]]
        voice_action = t("tui.note_actions.continue") if continue_voice else ""
        action = input(t("tui.note_actions", voice=voice_action)).strip().lower()
        if action in ("", "o"):
            read_or_open_note(paths[0], open_in_app=(action == "o"))
        elif action == "k":
            read_or_open_note(paths[0], copy=True)
        elif action == "s" and continue_voice:
            continue_voice()
    except (EOFError, KeyboardInterrupt):
        print()
    return True


def _work_status(work: dict) -> str:
    from .presentation import format_work_status
    return format_work_status(work)


def _show_outcome(client, session_id: str, *, after: float, names=(), previous=None,
                  on_answer=None) -> bool:
    history = _read_history(client, session_id)
    unanswered = history.get("unanswered") or {}
    old_unanswered = ((previous or {}).get("unanswered") or {}).get("turn_id")
    fresh = {turn["turn_id"] for turn in [*history.get("turns", ()), unanswered]
             if (turn.get("at") or 0) >= after and turn.get("turn_id")
             and turn["turn_id"] != old_unanswered}
    recent_notes = [item["file"] for item in history.get("notes", ()) if item["turn_id"] in fresh]
    if on_answer:
        for turn in reversed(history.get("turns", ())):
            if turn.get("turn_id") in fresh and turn.get("assistant"):
                on_answer(answer_with_sources(turn["assistant"], turn.get("sources")))
                break
    if _offer_notes([*names, *recent_notes]):
        return True
    work = history.get("work_checkpoint") or {}
    if work.get("stage") in ("requested", "researched", "writing"):
        status = _work_status(work)
        if status:
            print(status)
        print(t("tui.work_continue"))
        return True
    if unanswered.get("turn_id") in fresh:
        print(t("tui.question_kept_retry"))
        return True
    return False


def _continue_chat(client, chosen: dict, profile: Optional[str], *, on_answer=None) -> int:
    from .chat_view import show_chat

    session_id = chosen["id"]
    history = _read_history(client, session_id)
    work = history.get("work_checkpoint") or {}
    unanswered = history.get("unanswered") or {}
    last = history.get("turns", [])[-1:]
    failed_turn = last[0] if last and last[0].get("failure") else {}
    scoped_retry = unanswered.get("memory_only") is True or (
        not unanswered and failed_turn.get("memory_only") is True and not failed_turn.get("work_id")
        and failed_turn["failure"].get("retryable") is True)
    turn_id = (unanswered or (last[0] if last else {})).get("turn_id")
    notes = [item["file"] for item in history.get("notes", ()) if item["turn_id"] == turn_id]
    if not notes and work.get("stage") == "saved" and work.get("note"):
        if not unanswered or work.get("note_turn") == turn_id:
            notes = [work["note"]]
    is_voice = chosen.get("kind", "voice") == "voice"
    continue_voice = (lambda: _voice(client, profile, resume=session_id, on_answer=on_answer)) if is_voice else None
    if _offer_notes(notes, continue_voice):
        return 0
    if not scoped_retry and work.get("stage") in ("requested", "researched", "writing") and work.get("id"):
        status = _work_status(work)
        if status:
            print(status)
        if input(t("tui.work_menu")).strip().lower() == "a":
            return _text(client, work_id=work["id"], on_answer=on_answer)
        return 0
    if not unanswered and failed_turn and not failed_turn.get("work_id"):
        failure = failed_turn["failure"]
        print(t("chat_view.failed_turn", message=failure["message"]))
        if failure.get("retryable"):
            unanswered = failed_turn
    if unanswered.get("user"):
        memory_only = unanswered.get("memory_only") is True
        print(t("memory.question_kept" if memory_only else "tui.question_kept"))
        print(_wrap(f"  „{_excerpt(unanswered['user'], 150)}“"))
        action = input(t("tui.retry_menu")).strip().lower()
        if action == "e":
            revised = read_text(t("tui.revise")).strip()
            scope = {"context_session": session_id, "memory_only": True} if memory_only else {}
            return 0 if revised.lower() == "q" else _text(
                client, revised or unanswered["user"], on_answer=on_answer, **scope)
        if action == "v":
            return show_chat(client, session_id)
        return 0
    if is_voice:
        return _voice(client, profile, resume=session_id, on_answer=on_answer)
    return show_chat(client, session_id)


def _text(client: ControlClient, question: Optional[str] = None, *, work_id: str = "",
          on_answer=None, context_session: str = "", on_context=None, memory_only: bool = False) -> int:
    if question is None and not work_id:
        print(_dim(t("memory.ask.help" if memory_only else "tui.ask")))
        question = read_text(t("memory.ask.prompt" if memory_only else "tui.ask.prompt")).strip()
    question = (question or "").strip()
    if not work_id and not memory_only and photo_shortcut(question):
        return photo_booth([], socket_path=getattr(client, "path", None))
    if not work_id and not memory_only and (places := map_shortcut(question)) is not None:
        return show_map(places, client=client)
    if not question and not work_id:
        return 0
    started = time.time()
    from .text_runtime import read_ask_receipt

    with tempfile.TemporaryDirectory(prefix="fluxibri-result-") as temporary:
        receipt_path = Path(temporary) / "result.json"
        command = [sys.executable, str(REPO / "harness" / "ask.py"),
                   "--progress", "--result-receipt", str(receipt_path)]
        if memory_only:
            command.append("--memory-only")
        if context_session and not work_id:
            command += ["--context-session", context_session]
        if on_context and not work_id:
            command += ["--record-conversation"]
        command += ["--resume", work_id] if work_id else ["--", question]
        env = os.environ.copy()
        if isinstance(client, ControlClient):
            env["FLUXIBRI_SESSION_SOCKET"] = str(client.path)
        process = subprocess.Popen(command, cwd=str(REPO), env=env)
        try:
            result = process.wait()
        except KeyboardInterrupt:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
            result = 130
        result, receipt = read_ask_receipt(receipt_path, result)
    clarification = receipt.get("clarification")
    if clarification and not memory_only:
        reply = read_text(t("tui.clarification", prompt=clarification["prompt"])).strip()
        if reply.lower() in ("", "q", "back", "zurück", "zurueck"):
            return 0
        field = str(clarification.get("field") or "").strip()
        clarified = f"{question.strip()}\n{field}: {reply}" if field else f"{question.strip()}\n{reply}"
        return _text(client, clarified, on_answer=on_answer,
                     context_session=context_session, on_context=on_context)
    partial = receipt.get("partial_answer")
    answer = receipt.get("answer") or partial
    if on_answer and answer:
        on_answer(answer_with_sources(answer, receipt.get("sources")))
    if on_context and result == 0 and not work_id and receipt.get("session_id"):
        on_context(receipt["session_id"])
    _show_outcome(client, receipt.get("session_id", ""), after=started, names=receipt.get("notes", ()))
    return 0 if result == 1 and partial else result


def _doctor() -> int:
    try:
        return subprocess.call(
            [sys.executable, str(REPO / "scripts" / "doctor.py")],
            cwd=str(REPO),
        )
    except KeyboardInterrupt:
        return 130


def _task_detail(item: dict) -> str:
    if item.get("kind") == "model3d" and item["state"] != "queued":
        return t("model3d.state." + item["state"])
    return item.get("detail", "")


def _render_task_list(snapshot: dict) -> str:
    designs = snapshot.get("model3d", [])
    pending = snapshot["pending"] + [row for row in designs if row["state"] not in DESIGN_TERMINAL]
    results = snapshot["finished"] + [row for row in designs if row["state"] in DESIGN_TERMINAL]
    lines = ["", _style(t("tasks.title"), "1;36"), _dim(_wrap(snapshot["scheduler"]["message"]))]
    sections = ((t("tasks.waiting"), pending, None), (t("tasks.done"), results, RECENT_RESULTS))
    for label, rows, limit in sections:
        if not rows:
            continue
        lines.extend(("", _bold(f"{label} · {len(rows)}")))
        visible = rows[:limit]
        lines.extend(_list_row(row["id"], row["prompt"], _task_detail(row)) for row in visible)
        if len(visible) < len(rows):
            lines.append(_dim(_wrap(t("tasks.done.more", count=len(rows) - len(visible)))))
    if not (pending or results):
        lines.extend(("", _wrap(t("cli.tasks.empty"))))
    return "\n".join(lines)


def _tasks_menu(tasks_dir: Path = TASKS_DIR, *, on_answer=None) -> int:
    """Interactive household task list: add tasks for later and read results."""
    answer_to_copy = ""
    show_list = True
    while True:
        if show_list:
            print(_render_task_list(task_snapshot(tasks_dir)))
        commands = [("n", t("tasks.create")), ("r", t("receipts.menu"))]
        if answer_to_copy:
            commands.append(("k", t("tasks.copy")))
        if not show_list:
            commands.append(("l", t("tasks.list")))
        commands.append(("Enter", t("tasks.back")))
        print("\n" + _command_bar(*commands))
        try:
            sub = input(t("tasks.prompt")).strip()
        except (EOFError, KeyboardInterrupt):
            print()
            return 0

        low = sub.lower()
        if low in ("", "z", "zurück", "zurueck", "b", "back", "q"):
            return 0
        if low == "l":
            show_list = True
            continue
        if low == "k" and answer_to_copy:
            show_copy_status(answer_to_copy)
            continue

        if low == "r":
            try:
                paths = []
                for index in (1, 2):
                    value = input(t("receipts.pick_path", index=index)).strip()
                    if value and not os.path.exists(os.path.expanduser(value)):
                        parts = shlex.split(value)
                        if len(parts) == 1:
                            value = parts[0]
                    paths.append(value)
                if all(paths):
                    path = create_receipt_task([os.path.abspath(os.path.expanduser(value)) for value in paths],
                                               tasks_dir=tasks_dir)
                    print(t("tasks.saved", id=path.stem))
                    show_list = True
            except (EOFError, KeyboardInterrupt):
                print()
                return 0
            except (OSError, ValueError) as error:
                print(_wrap(saved_text(error)))
            continue

        if low in ("n", "neu", "new", "+"):
            print(_dim(_wrap(t("tasks.describe"))))
            try:
                prompt = read_text(t("tasks.new_prompt")).strip()
            except (EOFError, KeyboardInterrupt):
                print()
                return 0
            if not prompt:
                print(t("tasks.cancelled"))
                continue
            path = create_task(prompt, tasks_dir=tasks_dir)
            print(t("tasks.saved", id=path.stem))
            show_list = True
            continue

        try:
            match = task_snapshot(tasks_dir, sub)
        except KeyError:
            match = None
        if match is not None:
            print()
            show_list = False
            answer_to_copy = ""
            if match.get("kind") == "model3d":
                from .model3d_cli import show
                show(match)
                continue
            print(_bold(t("tasks.result.title", id=match["id"])))
            if match["prompt"]:
                print(_wrap("  " + _one_line(match["prompt"])))
            if match.get("seconds") is not None:
                print(_dim(t("tasks.result.seconds", seconds=float(match["seconds"]))))
            if match.get("detail"):
                print(_dim(_wrap(match["detail"])))
            if match["state"] == "pending":
                print(_dim(_wrap(match["scheduler"]["message"])))
                continue
            print()
            answer_to_copy = saved_text(match.get("answer", ""))
            if answer_to_copy and on_answer:
                on_answer(answer_to_copy)
            print(_render_answer(answer_to_copy) if answer_to_copy else t("tasks.result.empty"))
            continue

        print(_wrap(t("tasks.unknown")))


def _looks_like_question(raw: str) -> bool:
    """Detect when a non-technical user types a question directly at the menu."""
    text = raw.strip()
    if len(text) < 4:
        return False
    return len(text.split()) > 1 or text.endswith("?")


def _memory_menu(client, saved, results, *, on_answer=None, context_session="", on_context=None) -> int:
    from .chat_view import notes_dir
    from harness.memory_cli import main as memory_main, terminal_text

    reflections = [item["id"] for item in results if item["raw"].get("kind") == "reflect"
                   and "memory_proposals" in item["raw"]]
    print(t("memory.title"))
    print(t("memory.ask"))
    print(t("memory.source.conversation"))
    print(t("memory.source.note"))
    if reflections:
        print(t("memory.source.task"))
    choice = input(t("memory.source.choose")).strip()
    if choice.lower() == "a":
        return _text(client, on_answer=on_answer, context_session=context_session,
                     on_context=on_context, memory_only=True)
    if choice == "1":
        session = _choose_session(saved, explicit=True)
        if session:
            return memory_main(["review", "--session", session["id"]], client=client)
    elif choice == "2":
        notes = sorted(path.name for path in notes_dir().glob("*.md")
                       if not path.is_symlink() and path.is_file())
        for name in notes[:8]:
            print("  " + terminal_text(name))
        name = input(t("memory.note.filename")).strip()
        if name:
            return memory_main(["review", f"--note={name}"])
    elif choice == "3" and reflections:
        print(t("memory.task.results", names=", ".join(map(terminal_text, reflections[:8]))))
        result = input(t("memory.task.number")).strip()
        if result:
            return memory_main(["review", f"--task={result}", "--tasks-dir", str(TASKS_DIR)])
    return 0


def _render_menu(status, queue, chats, persona, conversation, has_copy):
    lines = [_render_banner(status), "", _bold(t("menu.section.talk")),
             _action("1", t("menu.voice_start"), persona),
             _action("2", t("menu.ask"), t("menu.ask.tip"))]
    if not conversation and not chats and status and not _pi_missing(status):
        power = status.get("power") or {}
        if power.get("reachable") and not power.get("error"):
            allowed = (power.get("decision") or {}).get("allowed")
            if isinstance(allowed, bool):
                lines.append(_dim(_wrap(t("tui.first_question" if allowed else "tui.first_task"))))
    if conversation:
        lines.append(_action("n", t("menu.new_conversation"), t("menu.new_conversation.tip")))
    lines.extend(("", _bold(t("menu.section.workspace")), _action("v", t("menu.chat"))))
    if chats:
        last = chats[0]
        previous = last.get("last_turn") or {}
        turn_id = (last.get("metadata") or {}).get("turn_id")
        unanswered = last.get("unanswered", last.get("transcript") and (
            turn_id != previous.get("turn_id") if turn_id else not last.get("answer")))
        hint = t("tui.resume.unanswered") if unanswered else (
            _excerpt(_session_title(last)) + " · " + _rounds(last.get("history_turns", 0)))
        lines.append(_action("r", t("menu.resume"), hint))
    counts = [t(name, count=queue[key]) for key, name in
              (("pending", "tui.tasks.pending"), ("finished", "tui.tasks.finished")) if queue.get(key)]
    lines.append(_list_row("4", t("menu.tasks"), " · ".join(counts)))
    if (status or {}).get("model3d"):
        lines.append(_action("b", t("model3d.title")))
    if has_copy:
        lines.append(_action("k", t("menu.copy")))
    def _menu_label(key: str, fallback: str) -> str:
        try:
            return t(key)
        except KeyError:
            return t(fallback)

    lines.extend(("", _command_bar(*[(key, _menu_label(label, fallback)) for key, label, fallback in
                 (("3", "menu.energy", "menu.energy"),
                  ("f", "menu.fleet", "system.cluster.heading"),
                  ("m", "menu.memory", "menu.memory"),
                  ("d", "menu.doctor", "menu.doctor"),
                  ("w", "menu.network", "menu.network"),
                  ("5", "menu.help", "menu.help"),
                  ("q", "menu.quit", "menu.quit"))])))
    return "\n".join(lines)


def run(socket_path: Path, profile: Optional[str] = None) -> int:
    client = _client(socket_path)
    try:
        hello = client.call("system.hello")
    except (OSError, ConnectionError) as error:
        print(t("tui.service_down"), file=sys.stderr)
        print(t("tui.service_down.start"), file=sys.stderr)
        print(t("network.tui_offline"), file=sys.stderr)
        print(_dim(t("tui.service_down.detail", error=error)), file=sys.stderr)
        return 1
    if hello.get("protocol") != 1:
        print(t("tui.api_version"), file=sys.stderr)
        return 1

    persona_name = _resolve_persona_name(profile)
    answer_to_copy = ""
    conversation = ""

    def remember_answer(answer):
        nonlocal answer_to_copy
        answer_to_copy = answer

    def remember_context(session_id):
        nonlocal conversation
        conversation = session_id

    while True:
        status = _fetch_status(client, profile)
        configured_name = (status or {}).get("persona_name")
        if isinstance(configured_name, str) and configured_name.strip():
            persona_name = configured_name.strip()
        queue = (status or {}).get("queue") or task_queue_summary(TASKS_DIR)
        saved_chats = _saved_sessions(status, voice_only=False)
        has_copy = answer_to_copy or any(chat.get("history_turns") or chat.get("last_turn") for chat in saved_chats)
        print(_render_menu(status, queue, saved_chats, persona_name, conversation, has_copy))
        try:
            raw_choice = read_text(t("tui.menu.prompt")).strip()
        except (EOFError, KeyboardInterrupt):
            print(t("tui.bye_line"))
            return 0
        choice = raw_choice.lower()
        try:
            if photo_shortcut(choice):
                result = photo_booth([], socket_path=socket_path)
            elif (places := map_shortcut(raw_choice)) is not None:
                result = show_map(places, client=client)
            elif choice in ("q", "quit", "exit", "beenden"):
                print(t("tui.bye"))
                return 0
            elif choice in ("", "1", "s", "stimme", "sprechen", "voice"):
                result = _voice(client, profile, on_answer=remember_answer, context_session=conversation,
                                on_context=remember_context)
                # Ctrl+C is how a voice session normally ends; it is not an
                # error the menu should report as one.
                if result in (0, 130):
                    print(t("tui.conversation_ended"))
                    result = 0
            elif choice in ("r", "resume", "fortsetzen", "weiter"):
                chosen = _choose_session(saved_chats)
                result = _continue_chat(client, chosen, profile, on_answer=remember_answer) if chosen else 0
            elif choice in ("2", "t", "text", "fragen", "frage"):
                result = _text(client, on_answer=remember_answer, context_session=conversation,
                               on_context=remember_context)
            elif choice in ("n", "new"):
                conversation = ""
                answer_to_copy = ""
                result = 0
            elif choice in ("3", "e", "energie", "status"):
                fresh = _fetch_status(client, profile) or status
                counts = (fresh or {}).get("queue") or queue
                print(_render_status_view(fresh, counts["pending"], counts["finished"]))
                result = 0
            elif choice in ("4", "a", "aufgaben", "aufgabe", "task", "tasks"):
                result = _tasks_menu(TASKS_DIR, on_answer=remember_answer)
            elif choice in ("b", "3d") and (status or {}).get("model3d"):
                from .model3d_cli import menu as model3d_menu
                result = model3d_menu(ControlClient(socket_path, timeout=20), conversation)
            elif choice in ("m", "erinnerungen", "memory"):
                result = _memory_menu(client, saved_chats, list_tasks(TASKS_DIR)[1],
                                      on_answer=remember_answer, context_session=conversation,
                                      on_context=remember_context)
            elif choice in ("5", "h", "?", "hilfe", "help"):
                print(_render_help(persona_name))
                result = 0
            elif choice in ("v", "chat", "ansehen"):
                from .chat_view import show_chat
                chosen = _choose_session(saved_chats)
                result = show_chat(client, chosen["id"]) if chosen else 0
            elif choice == "k":
                latest_copy = answer_to_copy or _latest_saved_answer(client, saved_chats)
                if latest_copy:
                    show_copy_status(latest_copy)
                else:
                    print(t("menu.copy.empty"))
                result = 0
            elif choice in ("f", "fleet", "geräte", "geraete", "nodes"):
                snap = collect_fleet()
                print()
                print(render_fleet(snap))
                result = 0
            elif choice in ("d", "doctor", "prüfen", "pruefen", "check"):
                result = _doctor()
            elif choice in ("w", "network"):
                from .network import menu
                result = menu(read_text)
            elif choice in ("j", "json"):
                raw_status = client.workspace_status(**({"profile": profile} if profile is not None else {}))
                print(json.dumps(raw_status, ensure_ascii=False, indent=2))
                result = 0
            elif _looks_like_question(raw_choice):
                result = _text(client, question=raw_choice, on_answer=remember_answer,
                               context_session=conversation, on_context=remember_context)
            else:
                print(t("tui.choose"))
                result = 0
            if result == 130:
                print(t("tui.cancelled"))
                result = 0
            if result:
                print(t("tui.back_in_menu"))
        except (EOFError, KeyboardInterrupt):
            print(t("tui.cancelled"))
        except ApiError as error:
            headline, tip = explain_api_error(error.code, error.message)
            print(t("tui.error.headline", headline=headline))
            if tip:
                print(t("tui.error.tip", tip=tip))
            print(_dim(t("tui.error.code", code=error.code)))
        except (OSError, ConnectionError) as error:
            print(t("tui.service_lost"))
            print(t("tui.service_lost.tip"))
            print(_dim(f"   ({error})"))


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=t("tui.help.command"))
    parser.add_argument("--socket", default=str(default_socket()))
    parser.add_argument("--profile", default=None)
    parser.add_argument("--network", action="store_true", help=t("network.help"))
    args = parser.parse_args(argv)
    if args.network:
        from .network import menu
        try:
            return menu(read_text)
        except (EOFError, KeyboardInterrupt):
            return 0
    return run(Path(args.socket).expanduser(), profile=args.profile)


if __name__ == "__main__":
    sys.exit(main())
