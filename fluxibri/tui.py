"""Friendly voice-first terminal menu for Fluxibri household users."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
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
    lines = ["", _dim(rule), _bold("Fluxibri · Dein Solar-Assistent für zuhause")]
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
    soc = summary["soc"]
    soc_part = f" · Akku: {soc:.0f} %" if soc is not None else ""
    surplus_w = summary["surplus_w"]
    surplus_part = f" · Überschuss: {surplus_w:+.0f} W" if summary["allowed"] or surplus_w > 0 else ""
    lines.append(
        f"{summary['icon']}  Sonne: {summary['pv_w']:.0f} W{soc_part}{surplus_part} · {summary['headline']}"
    )

    if summary["allowed"]:
        ready_items = []
        if summary["voice_ok"]:
            mins = summary["voice_minutes"]
            ready_items.append(f"Sprechen (bis {mins} Min.)" if mins else "Sprechen")
        if summary["tier"] == "large":
            ready_items.append("Fragen (volle Stärke)")
        else:
            ready_items.append("Kurze Fragen")
        lines.append("   Möglich: " + " · ".join(ready_items))
        if summary.get("dev_mode"):
            lines.append("   Hinweis: Testmodus (simulierte Sonne) — beenden mit 'fluxibri dev off'.")
    else:
        wait_part = f" (nächster Versuch in {summary['wait']})" if summary["wait"] else ""
        lines.append(f"   Grund: {summary['reason']}{wait_part}")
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
        wait_note = f", nächster Versuch in {summary['wait']}" if summary["wait"] else ""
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
        "  Fluxibri ist dein privater Haus-Assistent. Alles läuft auf deinen",
        "  eigenen Geräten zuhause — ohne Cloud, ohne Abo und nur dann, wenn",
        "  genug Sonnenstrom übrig ist.",
        "",
        "  Was kannst du hier tun?",
        f"    [1] Sprechen   Drücke einfach Enter und sprich mit {persona_name}.",
        "                   Ctrl+C beendet das Gespräch und führt zurück ins Menü.",
        "    [r] Fortsetzen Die letzte Unterhaltung weiterführen, wenn es eine gibt.",
        "    [2] Fragen     Stelle eine Frage per Tastatur (oder tippe sie",
        "                   direkt ins Hauptmenü ein!).",
        "    [3] Energie    Sieh auf einen Blick, was Sonne und Akku erlauben.",
        "    [4] Aufgaben   Notiere Aufgaben für später — Fluxibri erledigt sie",
        "                   automatisch, sobald die Sonne scheint.",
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


def _rate_last_turn() -> None:
    """One optional label per conversation - never one per answer."""
    from .feedback import last_turn, record
    if last_turn() is None or not sys.stdin.isatty():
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


def _voice(client: ControlClient, profile: Optional[str], resume: str = "") -> int:
    print(_dim("Sprachmodus: Ctrl+C beendet das Gespräch und bringt dich ins Menü zurück."))
    try:
        result = run_session(client, profile=profile, resume=resume)
    except (OSError, RuntimeError, ValueError) as error:
        print("Fluxibri Voice: %s" % error, file=sys.stderr)
        return 1
    if result in (0, 130):
        _rate_last_turn()
        return 0
    return result


def _saved_sessions(status: Optional[Dict[str, Any]]) -> list:
    """Finished conversations, newest first - the ones worth resuming."""
    sessions = [item for item in ((status or {}).get("sessions") or [])
                if isinstance(item, dict)
                and item.get("kind", "voice") == "voice"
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
    words = " ".join(str(text or "").split())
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


def _choose_session(saved: list) -> Optional[Dict[str, Any]]:
    """Numbered picker over the saved conversations; Enter takes the newest.

    Only shown when there is more than one - a single conversation needs no
    menu between the person and their last chat.
    """
    if not saved:
        print("Es gibt noch keine gespeicherte Unterhaltung.")
        return None
    if len(saved) == 1:
        return saved[0]
    print()
    for index, session in enumerate(saved[:10], 1):
        print("  [%d] %s" % (index, _session_title(session)))
    try:
        raw = input("Welche Unterhaltung? [1-%d, Enter = 1, q = zurück]: "
                    % min(len(saved), 10)).strip().lower()
    except (EOFError, KeyboardInterrupt):
        print()
        return None
    if raw in ("", "1"):
        return saved[0]
    if raw == "q":
        return None
    if raw.isdigit() and 2 <= int(raw) <= min(len(saved), 10):
        return saved[int(raw) - 1]
    print("Bitte eine Nummer aus der Liste wählen.")
    return None


def _text(client: ControlClient, question: Optional[str] = None) -> int:
    if question is None:
        print(_dim("Stelle eine Frage (z. B. Rezept, Solar-Rechnung, Text formulieren). "
                   "Leer + Enter = zurück."))
        question = input("Frage: ").strip()
    else:
        question = question.strip()
    if not question:
        return 0
    print(_dim("Fluxibri denkt nach …"))
    process = subprocess.Popen([sys.executable, str(REPO / "harness" / "ask.py"),
                                question], cwd=str(REPO))
    # The answer arrives as one block; count the seconds in place so the
    # wait is visible instead of looking like a hang.
    started = time.monotonic()
    interactive = sys.stdout.isatty()
    try:
        while process.poll() is None:
            time.sleep(0.5)
            if interactive:
                sys.stdout.write("\r\033[K" + _dim(
                    "Fluxibri denkt nach … (%.0f s)" % (time.monotonic() - started)))
                sys.stdout.flush()
    except KeyboardInterrupt:
        # Ctrl+C reached the child too; reap it before the menu redraws.
        process.terminate()
        try:
            process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            process.kill()
        return 130
    finally:
        if interactive:
            sys.stdout.write("\r\033[K")
            sys.stdout.flush()
    return process.returncode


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
                prompt = input("Neue Aufgabe: ").strip()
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
    return (" " in text) or text.endswith("?")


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
    while True:
        status = _fetch_status(client)
        pending, results = list_tasks(TASKS_DIR)
        print(_render_banner(status, len(pending), len(results)))
        task_badge = ""
        if pending or results:
            task_badge = f" ({len(pending)} offen, {len(results)} fertig)"
        saved = _saved_sessions(status)
        print(f"  [1] Sprechen   Mit {persona_name} reden (Standard · Enter)")
        if saved:
            last = saved[0]
            previous = last.get("last_turn") or {}
            hint = (last.get("transcript") or last.get("answer")
                    or previous.get("user") or previous.get("assistant") or "")
            print("  [r] Fortsetzen Letzte Unterhaltung weiterführen: "
                  f"„{_excerpt(hint)}“ "
                  f"({_rounds(last.get('history_turns', 0))})")
        print("  [2] Fragen     Frage eintippen und direkt Antwort bekommen")
        print("  [3] Energie    Sonne, Akku und was gerade möglich ist")
        print(f"  [4] Aufgaben   Für später vormerken & Ergebnisse lesen{task_badge}")
        print("  [5] Hilfe      Kurzanleitung & Alltagsbeispiele")
        print("  [q] Beenden")
        try:
            raw_choice = input(
                "\nAuswahl [1–5%s, Enter = Sprechen, q = Beenden]: "
                % (", r = Fortsetzen" if saved else "")).strip()
        except (EOFError, KeyboardInterrupt):
            print("\nBis bald!")
            return 0
        choice = raw_choice.lower()
        try:
            if choice in ("q", "quit", "exit", "beenden"):
                print("Bis bald!")
                return 0
            if choice in ("", "1", "s", "stimme", "sprechen", "voice"):
                result = _voice(client, profile)
                # Ctrl+C is how a voice session normally ends; it is not an
                # error the menu should report as one.
                if result in (0, 130):
                    print("\nGespräch beendet.")
                    result = 0
            elif choice in ("r", "resume", "fortsetzen", "weiter"):
                chosen = _choose_session(saved)
                if chosen is None:
                    result = 0
                else:
                    result = _voice(client, profile, resume=chosen["id"])
                    if result in (0, 130):
                        print("\nGespräch fortgesetzt und beendet.")
                        result = 0
            elif choice in ("2", "t", "text", "fragen", "frage"):
                result = _text(client)
            elif choice in ("3", "e", "energie", "status"):
                fresh = _fetch_status(client) or status
                print(_render_status_view(fresh, len(pending), len(results)))
                result = 0
            elif choice in ("4", "a", "aufgaben", "aufgabe", "task", "tasks"):
                result = _tasks_menu(TASKS_DIR)
            elif choice in ("5", "h", "?", "hilfe", "help"):
                print(_render_help(persona_name))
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
                result = _text(client, question=raw_choice)
            else:
                print("Bitte 1–5 wählen, Enter zum Sprechen drücken, direkt eine Frage "
                      "eintippen oder 'q' zum Beenden.")
                result = 0
            if result == 130:
                print("\nAbgebrochen – zurück zum Menü.")
                result = 0
            if result:
                print("Das hat gerade nicht geklappt (Status %d). Tippe 'd' für eine Prüfung."
                      % result)
        except KeyboardInterrupt:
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
