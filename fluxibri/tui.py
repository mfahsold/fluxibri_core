"""Friendly voice-first terminal menu for Fluxibri household users."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
from typing import Any, Dict, Optional

from .api import ApiError, ControlClient
from .config import (
    active_persona,
    default_gate_url,
    default_socket,
    default_tasks_dir,
    repo_root,
)
from .ui_strings import t
from .presentation import (
    explain_api_error,
    scheduler_summary,
    summarize_power_state,
)
from .prompts import persona_display_name
from .tasks import (
    create_task,
    find_result,
    list_tasks,
    scheduler_status,
)
from .terminal import read_text, show_copy_status
from .fleet import collect_fleet, render_fleet
from .voice_client import run_session

REPO = repo_root()
TASKS_DIR = default_tasks_dir()


def _use_color() -> bool:
    if os.environ.get("NO_COLOR"):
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


def _action(key: str, label: str, detail: str = "") -> str:
    prefix = f"  {_key(key)}  "
    room = _width() - len(key) - 6 - len(label) - 3
    return prefix + _bold(label) + (_dim(" · " + _truncate(detail, room)) if detail and room > 5 else "")


def _client(socket_path: Path) -> ControlClient:
    return ControlClient(socket_path, timeout=10.0)


def _fetch_status(client: ControlClient) -> Optional[Dict[str, Any]]:
    try:
        data = client.call("status.get")
    except Exception:
        return None
    if isinstance(data, dict) and ("power" in data or "sessions" in data):
        return data
    return None


def _resolve_persona_name(profile: Optional[str] = None) -> str:
    return persona_display_name(active_persona(profile))


def _truncate(text: str, limit: int = 64) -> str:
    clean = " ".join((text or "").split())
    if len(clean) <= limit:
        return clean
    return clean[: limit - 1].rstrip() + "…"


def _render_banner(status: Optional[Dict[str, Any]],
                   pending_count: int = 0,
                   result_count: int = 0) -> str:
    """Build a compact solar status header for the main menu."""
    rule = _dim("─" * _width())
    lines = ["", _style("☀  Fluxibri", "1;36") + _dim("  /  " + t("tui.product")), rule]
    if not status or not isinstance(status.get("power"), dict):
        lines.append(t("tui.no_status"))
        return "\n".join(lines)

    power = status["power"]
    if power.get("reachable") is False or power.get("error"):
        lines.append(t("tui.power_down"))
        lines.append(t("tui.power_down.tip"))
        return "\n".join(lines)

    summary = summarize_power_state(power)
    ready = []
    if summary["voice_ok"]:
        ready.append(t("tui.ready.voice"))
    elif summary["voice_busy"]:
        ready.append(t("tui.ready.voice_busy"))
    if summary["allowed"]:
        ready.append(t("tui.ready.questions") if summary["tier"] == "large"
                     else t("tui.ready.short_questions"))
    available = " · ".join(ready) or t("tui.ready.pause")
    color = "1;35" if summary["dev_mode"] else "1;32" if ready else "1;33"
    lines.append("  " + _style(available, color))
    if summary["dev_mode"]:
        lines.append(t("tui.dev_hint"))
    else:
        lines.append("  " + _dim(t("tui.energy_summary", solar=summary["pv_w"], surplus=summary["surplus_w"])))
    if not ready:
        wait_part = t("tui.wait_suffix", wait=summary["wait"]) if summary["wait"] else ""
        lines.append(f"   {summary['reason']}{wait_part}")
        lines.append(t("tui.pause.tip"))

    if pending_count or result_count:
        parts = []
        if pending_count:
            parts.append(t("tui.tasks.pending", count=pending_count) if pending_count == 1
                         else t("tui.tasks.pending_many", count=pending_count))
        if result_count:
            parts.append(t("tui.tasks.result", count=result_count) if result_count == 1
                         else t("tui.tasks.result_many", count=result_count))
        lines.append(t("tui.tasks", parts=" · ".join(parts)))

    return "\n".join(lines)


def _render_status_view(status: Optional[Dict[str, Any]],
                        pending_count: int = 0,
                        result_count: int = 0) -> str:
    """Build a friendly, jargon-free energy and household status report."""
    lines = ["", _bold(t("status.title"))]
    if not status or not isinstance(status.get("power"), dict):
        lines.append(t("status.no_data"))
        lines.append(t("status.no_data.tip"))
        return "\n".join(lines)

    power = status["power"]
    if power.get("reachable") is False or power.get("error"):
        err = power.get("error") or t("status.power_down.fallback")
        lines.append(t("status.power_down", error=err))
        lines.append(t("status.power_down.pause"))
        lines.append(t("status.power_down.tip"))
        return "\n".join(lines)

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
    if summary["allowed"]:
        lines.append(t("status.questions.full") if summary["tier"] == "large"
                     else t("status.questions.small"))
    else:
        wait_note = t("tui.wait_suffix", wait=summary["wait"]) if summary["wait"] else ""
        lines.append(t("status.questions.pause", reason=summary["reason"], wait=wait_note))

    if summary["voice_ok"]:
        mins = summary["voice_minutes"] or 1
        lines.append(t("status.voice.ok", minutes=mins))
    else:
        lines.append(t("status.voice.pause", reason=summary["voice_reason"]))

    lines.append(t("status.tasks", pending=pending_count, done=result_count))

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
    lines.append(_dim(t("status.tip")))
    return "\n".join(lines)


def _render_help(persona_name: str) -> str:
    lines = [
        "",
        _bold(t("tui.help.title")),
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
    return "\n".join(lines)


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


def _voice(client: ControlClient, profile: Optional[str], resume: str = "", *, on_answer=None) -> int:
    print(_dim(t("tui.voice_mode")))
    previous = _read_history(client, resume) if resume else {}
    started = time.time()
    sessions = []
    try:
        result = run_session(client, profile=profile, resume=resume, on_session=sessions.append)
    except (OSError, RuntimeError, ValueError) as error:
        print("Fluxibri Voice: %s" % error, file=sys.stderr)
        return 1
    has_outcome = bool(sessions) and _show_outcome(
        client, sessions[0], after=started, previous=previous, on_answer=on_answer)
    if result in (0, 130):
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
    clean = "".join(ch for ch in str(text or "") if ch.isprintable() or ch.isspace())
    words = " ".join(clean.split())
    return words if len(words) <= limit else words[:limit - 1] + "…"


def _session_title(session: Dict[str, Any]) -> str:
    """One line a household member can recognise a conversation by."""
    previous = session.get("last_turn") or {}
    hint = (session.get("transcript") or session.get("answer")
            or previous.get("user") or previous.get("assistant") or "")
    stamp = ""
    if session.get("updated_at"):
        stamp = time.strftime(" %d.%m.", time.localtime(session["updated_at"]))
    return "%s%s · %s" % (_excerpt(hint, 56), stamp,
                         _rounds(session.get("history_turns", 0)))


def _choose_session(saved: list, *, explicit: bool = False) -> Optional[Dict[str, Any]]:
    """Choose a saved conversation, with an explicit choice for memory review."""
    if not saved:
        print(t("tui.no_conversation"))
        return None
    if len(saved) == 1 and not explicit:
        return saved[0]
    print()
    for index, session in enumerate(saved[:10], 1):
        print("  [%d] %s" % (index, _session_title(session)))
    try:
        default = t("tui.back") if explicit else "1"
        raw = input(t("tui.choose_conversation",
                       last=min(len(saved), 10), default=default)).strip().lower()
    except (EOFError, KeyboardInterrupt):
        print()
        return None
    if raw == "1" or (not raw and not explicit):
        return saved[0]
    if raw in ("", "q"):
        return None
    if raw.isdigit() and 2 <= int(raw) <= min(len(saved), 10):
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
                return turn["assistant"]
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
    if work.get("stage") == "writing":
        from .work_checkpoint import dossier_progress
        done, total = dossier_progress(work)
        return t("work.dossier_progress", done=done, total=total)
    if work.get("stage") == "researched":
        return t("work.source_stored")
    return t("work.task_stored")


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
                on_answer(turn["assistant"])
                break
    if _offer_notes([*names, *recent_notes]):
        return True
    work = history.get("work_checkpoint") or {}
    if work.get("stage") in ("requested", "researched", "writing"):
        print(t("tui.work_continue", status=_work_status(work)))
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
    turn_id = (unanswered or (last[0] if last else {})).get("turn_id")
    notes = [item["file"] for item in history.get("notes", ()) if item["turn_id"] == turn_id]
    if not notes and work.get("stage") == "saved" and work.get("note"):
        if not unanswered or work.get("note_turn") == turn_id:
            notes = [work["note"]]
    is_voice = chosen.get("kind", "voice") == "voice"
    continue_voice = (lambda: _voice(client, profile, resume=session_id, on_answer=on_answer)) if is_voice else None
    if _offer_notes(notes, continue_voice):
        return 0
    if work.get("stage") in ("requested", "researched", "writing") and work.get("id"):
        print(_work_status(work))
        if input(t("tui.work_menu")).strip().lower() == "a":
            return _text(client, work_id=work["id"], on_answer=on_answer)
        return 0
    if not unanswered and failed_turn and not failed_turn.get("work_id"):
        failure = failed_turn["failure"]
        print(t("chat_view.failed_turn", message=failure["message"]))
        if failure.get("retryable"):
            unanswered = failed_turn
    if unanswered.get("user"):
        print(t("tui.question_kept"))
        print(f"  „{_excerpt(unanswered['user'], 150)}“")
        action = input(t("tui.retry_menu")).strip().lower()
        if action == "e":
            revised = read_text(t("tui.revise")).strip()
            return 0 if revised.lower() == "q" else _text(
                client, revised or unanswered["user"], on_answer=on_answer)
        if action == "v":
            return show_chat(client, session_id)
        return 0
    if is_voice:
        return _voice(client, profile, resume=session_id, on_answer=on_answer)
    return show_chat(client, session_id)


def _text(client: ControlClient, question: Optional[str] = None, *, work_id: str = "",
          on_answer=None) -> int:
    if question is None and not work_id:
        print(_dim(t("tui.ask")))
        question = read_text(t("tui.ask.prompt")).strip()
    question = (question or "").strip()
    if not question and not work_id:
        return 0
    started = time.time()
    with tempfile.TemporaryDirectory(prefix="fluxibri-result-") as temporary:
        receipt_path = Path(temporary) / "result.json"
        command = [sys.executable, str(REPO / "harness" / "ask.py"),
                   "--progress", "--result-receipt", str(receipt_path)]
        command += ["--resume", work_id] if work_id else ["--", question]
        process = subprocess.Popen(command, cwd=str(REPO))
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
        try:
            receipt = json.loads(receipt_path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            receipt = {}
    clarification = receipt.get("clarification")
    if clarification:
        reply = read_text(t("tui.clarification", prompt=clarification["prompt"])).strip()
        if reply.lower() in ("", "q", "back", "zurück", "zurueck"):
            return 0
        from .task_profile import with_weather_location
        return _text(client, with_weather_location(question, reply), on_answer=on_answer)
    partial = receipt.get("partial_answer")
    answer = receipt.get("answer") or partial
    if on_answer and answer:
        on_answer(answer)
    _show_outcome(client, receipt.get("session_id", ""), after=started, names=receipt.get("notes", ()))
    return 0 if result == 1 and partial else result


def _doctor() -> int:
    try:
        return subprocess.call(
            [sys.executable, str(REPO / "scripts" / "doctor.py"),
             "--url", default_gate_url()],
            cwd=str(REPO),
        )
    except KeyboardInterrupt:
        return 130


def _tasks_menu(tasks_dir: Path = TASKS_DIR, *, on_answer=None) -> int:
    """Interactive household task list: add tasks for later and read results."""
    answer_to_copy = ""
    while True:
        pending, results = list_tasks(tasks_dir)
        print()
        print(_style(t("tasks.title"), "1;36"))
        print(_dim("─" * _width()))
        print(_dim(scheduler_summary(scheduler_status(tasks_dir))))
        if pending:
            print(_bold(t("tasks.waiting")))
            for item in pending:
                print(_action(item["id"], _truncate(item["prompt"], _width() - len(item["id"]) - 7)))
        else:
            print(t("tasks.waiting.none"))

        if results:
            print(_bold(t("tasks.done")))
            for item in results[:8]:
                label = item["prompt"] or item["answer"]
                print(_action(item["id"], _truncate(label, _width() - len(item["id"]) - 7)))
            if len(results) > 8:
                print(_dim(t("tasks.done.more", count=len(results) - 8, path=tasks_dir / "results")))
        else:
            print(t("tasks.done.none"))

        print()
        print(t("tasks.create"))
        if results:
            print(t("tasks.read"))
        if answer_to_copy:
            print(_action("k", t("tasks.copy")))
        print(t("tasks.back"))
        try:
            sub = input(t("tasks.prompt")).strip()
        except (EOFError, KeyboardInterrupt):
            print()
            return 0

        low = sub.lower()
        if low in ("", "z", "zurück", "zurueck", "b", "back", "q"):
            return 0
        if low == "k" and answer_to_copy:
            show_copy_status(answer_to_copy)
            continue

        if low in ("n", "neu", "new", "+"):
            print(_dim(t("tasks.describe")))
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
            continue

        match = find_result(sub, results)
        if match:
            print()
            print(_bold(t("tasks.result.title", id=match["id"])))
            if match["prompt"]:
                print(t("tasks.result.task", prompt=match["prompt"]))
            if match["seconds"] is not None:
                print(_dim(t("tasks.result.seconds", seconds=float(match["seconds"]))))
            print()
            answer_to_copy = match["answer"]
            if answer_to_copy and on_answer:
                on_answer(answer_to_copy)
            print(answer_to_copy or t("tasks.result.empty"))
            continue

        print(t("tasks.unknown"))


def _looks_like_question(raw: str) -> bool:
    """Detect when a non-technical user types a question directly at the menu."""
    text = raw.strip()
    if len(text) < 4:
        return False
    return len(text.split()) > 1 or text.endswith("?")


def _memory_menu(client, saved, results) -> int:
    from .chat_view import notes_dir
    from harness.memory_cli import main as memory_main, terminal_text

    reflections = [item["id"] for item in results if item["raw"].get("kind") == "reflect"
                   and "memory_proposals" in item["raw"]]
    print(t("memory.title"))
    print(t("memory.source.conversation"))
    print(t("memory.source.note"))
    if reflections:
        print(t("memory.source.task"))
    choice = input(t("memory.source.choose")).strip()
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


def run(socket_path: Path, profile: Optional[str] = None) -> int:
    client = _client(socket_path)
    try:
        hello = client.call("system.hello")
    except (OSError, ConnectionError) as error:
        print(t("tui.service_down"), file=sys.stderr)
        print(t("tui.service_down.start"), file=sys.stderr)
        print(_dim(t("tui.service_down.detail", error=error)), file=sys.stderr)
        return 1
    if hello.get("protocol") != 1:
        print(t("tui.api_version"), file=sys.stderr)
        return 1

    persona_name = _resolve_persona_name(profile)
    answer_to_copy = ""

    def remember_answer(answer):
        nonlocal answer_to_copy
        answer_to_copy = answer

    while True:
        status = _fetch_status(client)
        pending, results = list_tasks(TASKS_DIR)
        print(_render_banner(status, len(pending), len(results)))
        saved_chats = _saved_sessions(status, voice_only=False)
        print("\n" + _bold(t("menu.section.talk")))
        print(_action("1", t("menu.voice"), t("menu.voice_start", persona=persona_name)))
        print(_action("2", t("menu.ask"), t("menu.ask.tip")))
        print("\n" + _bold(t("menu.section.workspace")))
        print(_action("v", t("menu.chat"), t("menu.chat.tip")))
        if saved_chats:
            last = saved_chats[0]
            previous = last.get("last_turn") or {}
            hint = (last.get("transcript") or last.get("answer")
                    or previous.get("user") or previous.get("assistant") or "")
            turn_id = (last.get("metadata") or {}).get("turn_id")
            unanswered = last.get("transcript") and (
                turn_id != previous.get("turn_id") if turn_id else not last.get("answer"))
            label = t("tui.resume.unanswered") if unanswered else _rounds(last.get("history_turns", 0))
            print(_action("r", t("menu.resume"), t("menu.resume.tip", excerpt=_excerpt(hint), label=label)))
        print(_action("4", t("menu.tasks"), t("menu.tasks.tip")))
        if answer_to_copy or any(chat.get("history_turns") or chat.get("last_turn") for chat in saved_chats):
            print(_action("k", t("menu.copy")))
        print("\n" + _dim("─" * _width()))
        if _width() >= 60:
            print("  " + "   ".join(
                f"{_key(key)} {t(label)}" for key, label in
                (("3", "menu.energy"), ("m", "menu.memory"), ("d", "menu.doctor"),
                 ("5", "menu.help"), ("q", "menu.quit"))))
        else:
            print(f"  {_key('3')} {t('menu.energy')}   {_key('m')} {t('menu.memory')}")
            print(f"  {_key('d')} {t('menu.doctor')}   {_key('5')} {t('menu.help')}   {_key('q')} {t('menu.quit')}")
        try:
            raw_choice = read_text(
                t("tui.menu.prompt")).strip()
        except (EOFError, KeyboardInterrupt):
            print(t("tui.bye_line"))
            return 0
        choice = raw_choice.lower()
        try:
            if choice in ("q", "quit", "exit", "beenden"):
                print(t("tui.bye"))
                return 0
            if choice in ("", "1", "s", "stimme", "sprechen", "voice"):
                result = _voice(client, profile, on_answer=remember_answer)
                # Ctrl+C is how a voice session normally ends; it is not an
                # error the menu should report as one.
                if result in (0, 130):
                    print(t("tui.conversation_ended"))
                    result = 0
            elif choice in ("r", "resume", "fortsetzen", "weiter"):
                chosen = _choose_session(saved_chats)
                result = _continue_chat(client, chosen, profile, on_answer=remember_answer) if chosen else 0
            elif choice in ("2", "t", "text", "fragen", "frage"):
                result = _text(client, on_answer=remember_answer)
            elif choice in ("3", "e", "energie", "status"):
                fresh = _fetch_status(client) or status
                print(_render_status_view(fresh, len(pending), len(results)))
                result = 0
            elif choice in ("4", "a", "aufgaben", "aufgabe", "task", "tasks"):
                result = _tasks_menu(TASKS_DIR, on_answer=remember_answer)
            elif choice in ("m", "erinnerungen", "memory"):
                result = _memory_menu(client, saved_chats, results)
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
            elif choice in ("j", "json"):
                raw_status = client.call("status.get")
                print(json.dumps(raw_status, ensure_ascii=False, indent=2))
                result = 0
            elif _looks_like_question(raw_choice):
                result = _text(client, question=raw_choice, on_answer=remember_answer)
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
    args = parser.parse_args(argv)
    return run(Path(args.socket).expanduser(), profile=args.profile)


if __name__ == "__main__":
    sys.exit(main())
