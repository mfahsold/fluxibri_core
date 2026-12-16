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
from typing import Optional
from uuid import uuid4

from .config import repo_root
from .presentation import answer_with_sources
from .terminal import show_copy_status
from .ui_strings import t

_CONTROL = re.compile(r"[\x00-\x08\x0b-\x1f\x7f-\x9f]")
_NOTE_TYPE = "fluxibri-saved-note"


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
        less = shutil.which("less") if sys.stdout.isatty() else None
        if less:
            subprocess.run([less, "-FX"], input=text, text=True, env=dict(os.environ, LESSSECURE="1"))
        else:
            print(text)
    except OSError:
        print(t("chat_view.unreadable", path=path))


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


def show_chat(client, session_id: str) -> int:
    from harness.pi_adapter import PiProfile

    history = client.call("session.history", session_id=session_id)
    turns, notes = history.get("turns", []), history.get("notes", [])
    if history.get("unanswered"):
        turns = [*turns, history["unanswered"]]
    if not turns and not notes:
        print(t("chat_view.empty"))
        return 0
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
            print(t("chat_view.no_pi"))
            return 1
        except KeyboardInterrupt:
            return 0
        finally:
            profile.close()
