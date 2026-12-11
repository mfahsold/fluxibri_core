"""Friendly voice-first terminal menu for Fluxibri household users."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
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
from .presentation import (
    explain_api_error,
    summarize_power_state,
)
from .prompts import persona_display_name
from .tasks import (
    create_task,
    find_result,
    list_tasks,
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
    """Build a compact, plain-German solar status header for the main menu."""
    rule = "─" * 58
    lines = ["", _dim(rule), _bold("Fluxibri · Lokale KI mit Solarstrom")]
    if not status or not isinstance(status.get("power"), dict):
        lines.append("ℹ️  Der lokale Dienst liefert gerade keine Statusdaten.")
        lines.append(_dim(rule))
        return "\n".join(lines)

    power = status["power"]
    if power.get("reachable") is False or power.get("error"):
        lines.append("⚠️  Energiemessung gerade nicht erreichbar.")
        lines.append("   Tipp: Tippe '3' für Details oder 'd' für die Systemprüfung.")
        lines.append(_dim(rule))
        return "\n".join(lines)

    summary = summarize_power_state(power)
    ready = []
    if summary["voice_ok"]:
        ready.append("Sprechen möglich")
    elif summary["voice_busy"]:
        ready.append("Gespräch läuft")
    if summary["allowed"]:
        ready.append("Fragen möglich" if summary["tier"] == "large" else "Kurze Fragen möglich")
    lines.append(f"{summary['icon']}  " + (" · ".join(ready) or "Gerade Pause"))
    if summary["dev_mode"]:
        lines.append("   Testmodus (simulierte Sonne) · Details unter [3] Energie")
    if not ready:
        wait_part = f" · erneut prüfen in {summary['wait']}" if summary["wait"] else ""
        lines.append(f"   {summary['reason']}{wait_part}")
        lines.append("   Tipp: Unter [4] Aufgaben kannst du trotzdem schon etwas für später vormerken.")

    if pending_count or result_count:
        parts = []
        if pending_count:
            parts.append(f"{pending_count} wartet auf Sonne" if pending_count == 1
                         else f"{pending_count} warten auf Sonne")
        if result_count:
            parts.append(f"{result_count} fertiges Ergebnis" if result_count == 1
                         else f"{result_count} fertige Ergebnisse")
        lines.append("   Aufgaben: " + " · ".join(parts))

    lines.append(_dim(rule))
    return "\n".join(lines)


def _render_status_view(status: Optional[Dict[str, Any]],
                        pending_count: int = 0,
                        result_count: int = 0) -> str:
    """Build a friendly, jargon-free energy and household status report."""
    lines = ["", _bold("Energie & Status")]
    if not status or not isinstance(status.get("power"), dict):
        lines.append("  Keine aktuellen Energiedaten vom Dienst erhalten.")
        lines.append("  Tipp: Tippe 'd' für eine vollständige Systemprüfung.")
        return "\n".join(lines)

    power = status["power"]
    if power.get("reachable") is False or power.get("error"):
        err = power.get("error") or "Energie-Tor nicht erreichbar"
        lines.append(f"  ⚠️  Energiemessung: {err}")
        lines.append("  Fluxibri antwortet sicherheitshalber mit Pause, bis wieder Daten ankommen.")
        lines.append("  Tipp: Tippe 'd' für eine Systemprüfung.")
        return "\n".join(lines)

    summary = summarize_power_state(power)
    lines.append("")
    lines.append("  Solaranlage & Haus:")
    lines.append(f"    Sonnenstrom:     {summary['pv_w']:6.0f} W")
    lines.append(f"    Hausverbrauch:   {summary['load_w']:6.0f} W")
    if summary["charge_w"] > 0:
        lines.append(f"    Akku lädt mit:   {summary['charge_w']:6.0f} W")
    lines.append(f"    Freier Überschuss:{summary['surplus_w']:5.0f} W")
    if summary["soc"] is not None:
        lines.append(f"    Akku-Stand:      {summary['soc']:6.0f} %")

    lines.append("")
    lines.append("  Was geht gerade?")
    if summary["allowed"]:
        strength = "volle Stärke (großes Modell)" if summary["tier"] == "large" else "schnelles Modell"
        lines.append(f"    [2] Fragen:      ✓ Ja — {strength}")
    else:
        wait_note = f", erneut prüfen in {summary['wait']}" if summary["wait"] else ""
        lines.append(f"    [2] Fragen:      ✗ Pause ({summary['reason']}{wait_note})")

    if summary["voice_ok"]:
        mins = summary["voice_minutes"] or 1
        lines.append(f"    [1] Sprechen:    ✓ Ja — bis {mins} Minuten am Stück")
    else:
        lines.append(f"    [1] Sprechen:    ✗ Pause ({summary['voice_reason']})")

    lines.append(f"    [4] Aufgaben:    {pending_count} offen · {result_count} fertig")

    if summary["budget_wh"]:
        lines.append(f"    Heute verbraucht:{float(summary['used_wh'] or 0):.2f} von "
                     f"{float(summary['budget_wh']):.0f} Wh für Hintergrundaufgaben genutzt")

    sessions = [s for s in (status.get("sessions") or [])
                if s.get("lifecycle") not in ("closed", "failed")]
    if sessions:
        lines.append("")
        lines.append(f"  Gerade im Gespräch: {len(sessions)}")

    lines.append("")
    if summary.get("dev_mode"):
        lines.append("  🧪 Hinweis: Testmodus (simulierte Sonne) — zurück zum echten "
                     "Sonnenstrom mit 'fluxibri dev off'.")
    lines.append(_dim("  Tipp: Tippe 'f' für Geräte-Übersicht, 'd' für Technik-Prüfung oder 'j' für Rohdaten."))
    return "\n".join(lines)


def _render_help(persona_name: str) -> str:
    return "\n".join([
        "",
        _bold("Kurzanleitung — So funktioniert Fluxibri"),
        "",
        "  Fluxibri verteilt deine Anfragen auf lokale KI-Modelle und Geräte.",
        "  Die Energieprüfung entscheidet, welche Anfrage gerade möglich ist.",
        "",
        "  Was kannst du hier tun?",
        f"    [1] Sprechen   Drücke einfach Enter und sprich mit {persona_name}.",
        "                   Ctrl+C beendet das Gespräch und führt zurück ins Menü.",
        "    [r] Fortsetzen Öffnet den passenden nächsten Schritt für eine gespeicherte Anfrage.",
        "    [v] Chat ansehen  Gespräche und ihre gespeicherten Notizen in Pi lesen.",
        "    [2] Fragen     Stelle eine Frage per Tastatur (oder tippe sie",
        "                   direkt ins Hauptmenü ein!).",
        "    [3] Energie    Sieh auf einen Blick, was Sonne und Akku erlauben.",
        "    [4] Aufgaben   Notiere Aufgaben für später — Fluxibri erledigt sie",
        "                   automatisch, sobald die Sonne scheint.",
        "    [m] Erinnerungen  Prüfe Vorschläge aus einem Gespräch, einer Notiz",
        "                      oder einer fertigen Erinnerungsaufgabe.",
        "    [d] Prüfen     Prüft alle Geräte im Haus (System-Check).",
        "",
        "  Beispiele für den Alltag:",
        '    • "Was kann ich abends schnell mit Zucchini, Eiern und Feta kochen?"',
        '    • "Soll ich zuerst die Spülmaschine oder die Waschmaschine starten?"',
        '    • Aufgabe anlegen: "Erstelle eine vegetarische Einkaufsliste für 3 Tage"',
        "",
        "  Wenn die Sonne nicht reicht, sagt Fluxibri ehrlich Pause statt",
        "  Netzstrom zu verbrauchen. Das ist kein Fehler, sondern Absicht.",
    ])


def _rate_last_turn(since: float = 0.0) -> None:
    """One optional label per conversation - never one per answer."""
    from .feedback import last_turn, record
    turn = last_turn()
    if not sys.stdin.isatty() or turn is None or (since and (turn.get("at") or 0) < since):
        return
    try:
        raw = input("\nWar die letzte Antwort gut? "
                    "[Enter = überspringen, g = gut, s = schlecht]: ").strip().lower()
    except (EOFError, KeyboardInterrupt):
        print()
        return
    label = {"g": "gut", "gut": "gut",
             "s": "schlecht", "schlecht": "schlecht"}.get(raw)
    if not label:
        return
    try:
        record(label)
    except ValueError as error:
        print("Feedback nicht gespeichert: %s" % error)
        return
    print("Danke – als %s notiert." % label)


def _voice(client: ControlClient, profile: Optional[str], resume: str = "", *, on_answer=None) -> int:
    print(_dim("Sprachmodus: Ctrl+C beendet das Gespräch und bringt dich ins Menü zurück."))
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
    """A conversation's turns, in German: 1 Runde, 3 Runden."""
    try:
        number = int(count)
    except (TypeError, ValueError):
        number = 0
    return "1 Runde" if number == 1 else "%d Runden" % number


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
        print("Es gibt noch keine gespeicherte Unterhaltung.")
        return None
    if len(saved) == 1 and not explicit:
        return saved[0]
    print()
    for index, session in enumerate(saved[:10], 1):
        print("  [%d] %s" % (index, _session_title(session)))
    try:
        default = "zurück" if explicit else "1"
        raw = input("Welche Unterhaltung? [1-%d, Enter = %s, q = zurück]: "
                    % (min(len(saved), 10), default)).strip().lower()
    except (EOFError, KeyboardInterrupt):
        print()
        return None
    if raw == "1" or (not raw and not explicit):
        return saved[0]
    if raw in ("", "q"):
        return None
    if raw.isdigit() and 2 <= int(raw) <= min(len(saved), 10):
        return saved[int(raw) - 1]
    print("Bitte eine Nummer aus der Liste wählen.")
    return None


def _read_history(client, session_id: str) -> dict:
    if not session_id:
        return {}
    try:
        return client.call("session.history", session_id=session_id)
    except (ApiError, OSError):
        return {}


def _offer_notes(names, continue_voice=None) -> bool:
    if not names:
        return False
    from .chat_view import note_path, note_title, notes_dir, read_or_open_note

    root = notes_dir()
    paths = []
    for name in dict.fromkeys(names):
        path = note_path(root, name)
        if path is None:
            print(f"Gespeicherte Notiz gerade nicht auffindbar: {_excerpt(name)}")
        else:
            paths.append(path)
    if not paths:
        return bool(names)
    if len(paths) == 1:
        print(f"\nNotiz gespeichert · {note_title(paths[0])}")
    else:
        for number, path in enumerate(paths, 1):
            print(f"  [{number}] {note_title(path)}")
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        return True
    try:
        if len(paths) > 1:
            choice = input("Welche Notiz? [Nummer, leer = zurück]: ").strip()
            if not choice.isdigit() or not 1 <= int(choice) <= len(paths):
                return True
            paths = [paths[int(choice) - 1]]
        voice_action = " · [s] Weiterreden" if continue_voice else ""
        action = input(f"[Enter] Lesen · [o] Öffnen · [k] Kopieren{voice_action} · [q] Zurück: ").strip().lower()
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
    if work.get("stage") == "researched":
        return "Eine Quelle ist gespeichert. Die Notiz steht noch aus."
    return "Der Auftrag ist gespeichert. Die Notiz steht noch aus."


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
    if work.get("stage") in ("requested", "researched"):
        print(_work_status(work) + " Wähle [r], um den Auftrag fortzusetzen.")
        return True
    if unanswered.get("turn_id") in fresh:
        print("Deine Frage ist erhalten. Wähle [r], um es erneut zu versuchen.")
        return True
    return False


def _continue_chat(client, chosen: dict, profile: Optional[str], *, on_answer=None) -> int:
    from .chat_view import show_chat

    session_id = chosen["id"]
    history = _read_history(client, session_id)
    work = history.get("work_checkpoint") or {}
    unanswered = history.get("unanswered") or {}
    last = history.get("turns", [])[-1:]
    turn_id = (unanswered or (last[0] if last else {})).get("turn_id")
    notes = [item["file"] for item in history.get("notes", ()) if item["turn_id"] == turn_id]
    if not notes and work.get("stage") == "saved" and work.get("note"):
        if not unanswered or work.get("note_turn") == turn_id:
            notes = [work["note"]]
    is_voice = chosen.get("kind", "voice") == "voice"
    continue_voice = (lambda: _voice(client, profile, resume=session_id, on_answer=on_answer)) if is_voice else None
    if _offer_notes(notes, continue_voice):
        return 0
    if work.get("stage") in ("requested", "researched") and work.get("id"):
        print(_work_status(work))
        if input("[a] Auftrag fortsetzen · [q] Zurück: ").strip().lower() == "a":
            return _text(client, work_id=work["id"], on_answer=on_answer)
        return 0
    if unanswered.get("user"):
        print("Deine Frage ist erhalten. Die Antwort steht noch aus.")
        print(f"  „{_excerpt(unanswered['user'], 150)}“")
        action = input("[e] Erneut versuchen · [v] Chat ansehen · [q] Zurück: ").strip().lower()
        if action == "e":
            revised = read_text("Frage anpassen [Enter = unverändert, q = abbrechen]: ").strip()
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
        print(_dim("Stelle eine Frage (z. B. Rezept, Solar-Rechnung, Text formulieren). "
                   "Leer + Enter = zurück."))
        question = read_text("Frage: ").strip()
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
        reply = read_text(f"{clarification['prompt']} [Leer = abbrechen]: ").strip()
        if reply.lower() in ("", "q", "zurück", "zurueck"):
            return 0
        return _text(client, f"{question}\n{clarification['field']}: {reply}", on_answer=on_answer)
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


def _tasks_menu(tasks_dir: Path = TASKS_DIR) -> int:
    """Interactive household task list: add tasks for later and read results."""
    while True:
        pending, results = list_tasks(tasks_dir)
        print()
        print(_bold("Aufgaben (laufen automatisch bei genug Sonne)"))
        if pending:
            print("  Warten auf Sonne:")
            for item in pending:
                print(f"    • [{item['id']}] {_truncate(item['prompt'])}")
        else:
            print("  Warten auf Sonne: keine offenen Aufgaben.")

        if results:
            print("  Fertige Ergebnisse (Nummer eingeben zum Lesen):")
            for item in results[:8]:
                label = item["prompt"] or item["answer"]
                print(f"    ✓ [{item['id']}] {_truncate(label)}")
            if len(results) > 8:
                print(_dim(f"    … und {len(results) - 8} weitere unter {tasks_dir / 'results'}"))
        else:
            print("  Fertige Ergebnisse: noch keine vorhanden.")

        print()
        print("  [n] Neue Aufgabe für später anlegen")
        if results:
            print("  [Nummer] Fertiges Ergebnis lesen (z. B. 001)")
        print("  [Enter] Zurück zum Hauptmenü")
        try:
            sub = input("Aufgaben > ").strip()
        except (EOFError, KeyboardInterrupt):
            print()
            return 0

        low = sub.lower()
        if low in ("", "z", "zurück", "zurueck", "b", "back", "q"):
            return 0

        if low in ("n", "neu", "new", "+"):
            print(_dim("Beschreibe kurz, was Fluxibri erledigen soll. Leer + Enter = abbrechen."))
            try:
                prompt = read_text("Neue Aufgabe: ").strip()
            except (EOFError, KeyboardInterrupt):
                print()
                return 0
            if not prompt:
                print("Abgebrochen.")
                continue
            path = create_task(prompt, tasks_dir=tasks_dir)
            print(f"✓ Aufgabe {path.stem} gespeichert. Sie startet automatisch, "
                  "sobald genug Sonnenstrom da ist.")
            continue

        match = find_result(sub, results)
        if match:
            print()
            print(_bold(f"Ergebnis [{match['id']}]"))
            if match["prompt"]:
                print("Aufgabe: " + match["prompt"])
            if match["seconds"] is not None:
                print(_dim(f"Bearbeitet in {float(match['seconds']):.1f} Sek."))
            print()
            print(match["answer"] or "(Keine Antwort gespeichert.)")
            continue

        print("Unbekannte Eingabe — tippe 'n' für eine neue Aufgabe, eine Ergebnis-Nummer "
              "oder Enter für zurück.")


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
    print("\n  Erinnerungen prüfen")
    print("  [1] Gespeichertes Gespräch")
    print("  [2] Haushaltsnotiz")
    if reflections:
        print("  [3] Fertige Erinnerungsaufgabe")
    choice = input("Quelle wählen [Enter = zurück]: ").strip()
    if choice == "1":
        session = _choose_session(saved, explicit=True)
        if session:
            return memory_main(["review", "--session", session["id"]], client=client)
    elif choice == "2":
        notes = sorted(path.name for path in notes_dir().glob("*.md")
                       if not path.is_symlink() and path.is_file())
        for name in notes[:8]:
            print("  " + terminal_text(name))
        name = input("Dateiname der Notiz [Enter = zurück]: ").strip()
        if name:
            return memory_main(["review", f"--note={name}"])
    elif choice == "3" and reflections:
        print("  Fertige Erinnerungsaufgaben: " + ", ".join(map(terminal_text, reflections[:8])))
        result = input("Nummer der Aufgabe [Enter = zurück]: ").strip()
        if result:
            return memory_main(["review", f"--task={result}", "--tasks-dir", str(TASKS_DIR)])
    return 0


def run(socket_path: Path, profile: Optional[str] = None) -> int:
    client = _client(socket_path)
    try:
        hello = client.call("system.hello")
    except (OSError, ConnectionError) as error:
        print("Der lokale Fluxibri-Dienst läuft gerade nicht.", file=sys.stderr)
        print("So startest du ihn:  fluxibri service start", file=sys.stderr)
        print(_dim(f"(Technischer Hinweis: {error})"), file=sys.stderr)
        return 1
    if hello.get("protocol") != 1:
        print("Nicht unterstützte Session-API-Version.", file=sys.stderr)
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
        print(f"  [1] Sprechen   Enter startet das Mikrofon für {persona_name}")
        if saved_chats:
            last = saved_chats[0]
            previous = last.get("last_turn") or {}
            hint = (last.get("transcript") or last.get("answer")
                    or previous.get("user") or previous.get("assistant") or "")
            turn_id = (last.get("metadata") or {}).get("turn_id")
            unanswered = last.get("transcript") and (
                turn_id != previous.get("turn_id") if turn_id else not last.get("answer"))
            label = "Antwort offen" if unanswered else _rounds(last.get("history_turns", 0))
            print(f"  [r] Fortsetzen  „{_excerpt(hint)}“ ({label})")
        print("  [2] Fragen     Frage eintippen")
        print("  [3] Energie    Sonne, Akku und was gerade möglich ist")
        print("  [4] Aufgaben   Für später vormerken & Ergebnisse lesen")
        print("  [5] Hilfe      Kurzanleitung & Alltagsbeispiele")
        print("  [m] Erinnerungen  Vorschläge prüfen")
        if saved_chats:
            print("  [v] Chat ansehen  Gespräche und Notizen lesen")
        if answer_to_copy:
            print("  [k] Antwort kopieren")
        print("  [q] Beenden")
        try:
            raw_choice = read_text(
                "\nAuswahl oder Frage: ").strip()
        except (EOFError, KeyboardInterrupt):
            print("\nBis bald!")
            return 0
        choice = raw_choice.lower()
        try:
            if choice in ("q", "quit", "exit", "beenden"):
                print("Bis bald!")
                return 0
            if choice in ("", "1", "s", "stimme", "sprechen", "voice"):
                result = _voice(client, profile, on_answer=remember_answer)
                # Ctrl+C is how a voice session normally ends; it is not an
                # error the menu should report as one.
                if result in (0, 130):
                    print("\nGespräch beendet.")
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
                result = _tasks_menu(TASKS_DIR)
            elif choice in ("m", "erinnerungen", "memory"):
                result = _memory_menu(client, saved_chats, results)
            elif choice in ("5", "h", "?", "hilfe", "help"):
                print(_render_help(persona_name))
                result = 0
            elif choice in ("v", "chat", "ansehen"):
                from .chat_view import show_chat
                chosen = _choose_session(saved_chats)
                result = show_chat(client, chosen["id"]) if chosen else 0
            elif choice == "k" and answer_to_copy:
                show_copy_status(answer_to_copy)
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
                print("Bitte 1–5 wählen, Enter zum Sprechen drücken, direkt eine Frage "
                      "eintippen oder 'q' zum Beenden.")
                result = 0
            if result == 130:
                print("\nAbgebrochen – zurück zum Menü.")
                result = 0
            if result:
                print("Zurück im Menü · [d] Systemprüfung")
        except (EOFError, KeyboardInterrupt):
            print("\nAbgebrochen – zurück zum Menü.")
        except ApiError as error:
            headline, tip = explain_api_error(error.code, error.message)
            print(f"\n⚠️  {headline}")
            if tip:
                print(f"   Tipp: {tip}")
            print(_dim(f"   (Code: {error.code})"))
        except (OSError, ConnectionError) as error:
            print("\n⚠️  Verbindung zum lokalen Fluxibri-Dienst verloren.")
            print("   Tipp: Starte ihn neu mit 'fluxibri service start'.")
            print(_dim(f"   ({error})"))


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Fluxibri Terminal-Menü")
    parser.add_argument("--socket", default=str(default_socket()))
    parser.add_argument("--profile", default=None)
    args = parser.parse_args(argv)
    return run(Path(args.socket).expanduser(), profile=args.profile)


if __name__ == "__main__":
    sys.exit(main())
