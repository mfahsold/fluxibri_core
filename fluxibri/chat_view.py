"""Open a saved conversation in Pi's terminal UI from a private snapshot."""

from __future__ import annotations

from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
from typing import Any, Mapping, Optional
from uuid import uuid4

from .config import repo_root
from .openui import render_answer_terminal
from .presentation import answer_with_sources, format_work_status
from .terminal import show_copy_status
from .ui_strings import t

_CONTROL = re.compile(r"[\x00-\x08\x0b-\x1f\x7f-\x9f]")
_NOTE_TYPE = "fluxibri-saved-note"


def _terminal_width() -> int:
    cols = shutil.get_terminal_size((78, 24)).columns
    return max(44, min(96, cols)) if cols >= 44 else max(28, cols)


def _use_color() -> bool:
    if os.environ.get("NO_COLOR") or os.environ.get("TERM") == "dumb":
        return False
    try:
        return bool(sys.stdout.isatty())
    except Exception:
        return False


def _render_terminal_text(text: str, *, width: Optional[int] = None,
                          color: Optional[bool] = None) -> str:
    """Render valid ```` ```openui ```` blocks for terminal viewing without altering plain Markdown."""
    cleaned = _CONTROL.sub("", str(text or ""))
    if not cleaned or "```" not in cleaned or "openui" not in cleaned.lower():
        return cleaned
    resolved_width = _terminal_width() if width is None else width
    resolved_color = _use_color() if color is None else color
    return render_answer_terminal(cleaned, width=resolved_width, color=resolved_color)


def _display_terminal_text(text: str) -> None:
    less = shutil.which("less") if sys.stdout.isatty() else None
    if less:
        subprocess.run([less, "-FRX"], input=text, text=True,
                       env=dict(os.environ, LESSSECURE="1"))
    else:
        print(text)


def notes_dir() -> Path:
    return Path(os.environ.get("NOTES_DIR", "~/.fluxibri/notes")).expanduser().resolve()


def note_title(path: Path) -> str:
    title = re.sub(r"-[0-9a-f]{10}$", "", path.stem).replace("-", " ")
    try:
        if path.is_file() and not path.is_symlink():
            with path.open(encoding="utf-8", errors="replace") as handle:
                heading = re.search(r"^#{1,6}[ \t]+([^\n]+)", handle.read(4096), re.M)
                if heading:
                    title = heading.group(1).strip()
    except OSError:
        pass
    return _CONTROL.sub("", title)[:100] or path.name


def note_path(root: Path, name: str) -> Optional[Path]:
    if not isinstance(name, str) or Path(name).name != name or "\\" in name or not name.endswith(".md"):
        return None
    path = root / name
    return path if path.is_file() and not path.is_symlink() else None


def read_or_open_note(path: Path, open_in_app: bool = False, *, copy: bool = False) -> None:
    try:
        if open_in_app:
            opener = "open" if sys.platform == "darwin" else "xdg-open"
            if subprocess.call([opener, str(path)]) != 0:
                print(t("chat_view.open_failed", path=path))
            return
        text = _CONTROL.sub("", path.read_text(encoding="utf-8", errors="replace"))
        if copy:
            show_copy_status(text)
            return
        _display_terminal_text(_render_terminal_text(text))
    except OSError:
        print(t("chat_view.unreadable", path=path))


def render_chat_terminal(history: Mapping[str, Any], *, width: Optional[int] = None,
                         color: Optional[bool] = None) -> str:
    """Render a saved conversation for terminal viewing, including OpenUI blocks."""
    lines: list[str] = []
    for turn in history.get("turns") or ():
        if not isinstance(turn, Mapping):
            continue
        user = _CONTROL.sub("", str(turn.get("user") or ""))
        if failure := turn.get("failure"):
            msg = _CONTROL.sub("", str((failure or {}).get("message") or ""))
            lines.append(t("cli.chats.failed_turn", user=user, message=msg).rstrip())
            continue
        raw_assistant = str(turn.get("assistant") or "")
        assistant = answer_with_sources(raw_assistant, turn.get("sources"))
        rendered_assistant = _render_terminal_text(assistant, width=width, color=color)
        lines.append(t("cli.chats.turn", user=user, assistant=rendered_assistant).rstrip())
    if unanswered := history.get("unanswered"):
        if isinstance(unanswered, Mapping) and unanswered.get("user"):
            lines.append(t("cli.chats.unanswered",
                           user=_CONTROL.sub("", str(unanswered["user"]))))
    if work := history.get("work_checkpoint"):
        if isinstance(work, Mapping):
            status = format_work_status(work)
            if status:
                lines.append(_CONTROL.sub("", status))
    for note in history.get("notes") or ():
        if isinstance(note, Mapping) and note.get("file"):
            lines.append(t("cli.chats.note", file=_CONTROL.sub("", str(note["file"]))))
    return "\n\n".join(part for part in lines if part)


def _snapshot(path: Path, turns: list, notes: list, notes_dir: Path) -> None:
    timestamp = datetime.now(timezone.utc).isoformat()
    entries = [{"type": "session", "version": 3, "id": uuid4().hex,
                "timestamp": timestamp, "cwd": str(path.parent)}]
    usage = {"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0,
             "totalTokens": 0,
             "cost": dict.fromkeys(("input", "output", "cacheRead", "cacheWrite", "total"), 0)}

    def add(kind, **fields):
        parent = entries[-1]["id"] if len(entries) > 1 else None
        entries.append({"type": kind, "id": uuid4().hex[:8], "parentId": parent,
                        "timestamp": timestamp, **fields})

    by_turn = {}
    for note in notes:
        name = note["file"]
        if Path(name).name != name or "\\" in name or not name.endswith(".md"):
            continue
        refs = by_turn.setdefault(note["turn_id"], {})
        refs[name] = {"file": name, "title": note_title(notes_dir / name)}

    for turn in turns:
        milliseconds = int(turn.get("at", 0) * 1000)
        for role in ("user", "assistant"):
            body = _CONTROL.sub("", str(turn.get(role) or ""))
            if not body:
                continue
            if role == "assistant":
                body = answer_with_sources(body, turn.get("sources"), markdown=True)
            message = {"role": role, "content": [{"type": "text", "text": body}],
                       "timestamp": milliseconds}
            if role == "assistant":
                message.update(api="openai-completions", provider="fluxibri", model="agent",
                               usage=usage, stopReason="stop")
            add("message", message=message)
        if failure := turn.get("failure"):
            add("custom_message", customType="fluxibri-turn-failure", display=True,
                content=_CONTROL.sub("", t("chat_view.failed_turn", message=failure["message"])))
        for note in by_turn.pop(turn.get("turn_id"), {}).values():
            add("custom", customType=_NOTE_TYPE, data=note)
    # A note can be committed before the final spoken reply is delivered.
    for refs in by_turn.values():
        for note in refs.values():
            add("custom", customType=_NOTE_TYPE, data=note)

    path.write_text("".join(json.dumps(entry, ensure_ascii=False) + "\n" for entry in entries),
                    encoding="utf-8")
    path.chmod(0o600)


def show_chat(client, session_id: str, *, plain: bool = False) -> int:
    history = client.call("session.history", session_id=session_id)
    turns, notes = history.get("turns", []), history.get("notes", [])
    if history.get("unanswered"):
        turns = [*turns, history["unanswered"]]
    if not turns and not notes:
        print(t("chat_view.empty"))
        return 0
    if plain:
        _display_terminal_text(render_chat_terminal(history))
        return 0
    from harness.pi_adapter import PiProfile

    root = notes_dir()
    extension = repo_root() / "harness" / "pi" / "fluxibri-chat.ts"
    with tempfile.TemporaryDirectory(prefix="fluxibri-chat-") as directory:
        snapshot = Path(directory) / "chat.jsonl"
        _snapshot(snapshot, turns, notes, root)
        profile = PiProfile(gate_url="http://127.0.0.1:0", job_class="interactive", model="agent",
                            binary=os.environ.get("FLUXIBRI_PI_BIN", "pi"), extension=extension,
                            runtime_dir=snapshot.parent)
        try:
            command = profile.command(rpc=False, session_file=snapshot)
            env = dict(profile.environment(), FLUXIBRI_CHAT_NOTES=str(root),
                       FLUXIBRI_CHAT_PYTHON=sys.executable, FLUXIBRI_CHAT_ROOT=str(repo_root()),
                       FLUXIBRI_CHAT_CWD=os.getcwd())
            if getattr(client, "path", None) is not None:
                env["FLUXIBRI_SESSION_SOCKET"] = str(client.path)
            return subprocess.call(command, cwd=directory, env=env)
        except FileNotFoundError:
            _display_terminal_text(render_chat_terminal(history))
            return 0
        except KeyboardInterrupt:
            return 0
        finally:
            profile.close()
