"""Friendly voice-first terminal menu for Fluxibri household users."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from typing import Any, Dict, List, Optional, Tuple

from .api import ApiError, ControlClient
from .config import default_socket
from .voice_client import run_session

REPO = Path(__file__).resolve().parents[1]
TASKS_DIR = REPO / "tasks"

_ANSI_ENABLED_CACHE: Optional[bool] = None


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


def _format_wait(seconds: Any) -> str:
    try:
        sec = int(round(float(seconds)))
    except (TypeError, ValueError):
        return ""
    if sec <= 0:
        return ""
    if sec < 90:
        return f"ca. {sec} Sek."
    minutes = max(1, round(sec / 60))
    return f"ca. {minutes} Min."


def _explain_reason(reason: str) -> str:
    """Translate technical Powergate policy reasons into plain German."""
    text = (reason or "").strip()
    low = text.lower()
    if not low:
        return "Unbekannter Zustand"
    if "development mode" in low or "phantom" in low:
        return "Testmodus aktiv (simulierte Sonne)"
    if "no production" in low and "battery below floor" in low:
        return "Keine Solarproduktion und der Akku ist unter der Schutzgrenze"
    if "no production" in low:
        return "Gerade keine Solarproduktion"
    if "battery below floor" in low:
        return "Der Akku ist unter seiner Schutzgrenze"
    if "stale power signal" in low or "missing" in low or "unreachable" in low:
        return "Die Energiemessung liefert gerade keine aktuellen Werte"
    if "does not cover" in low and "voice" in low:
        return "Für ein Sprachgespräch reicht der Solar-Überschuss gerade nicht"
    if "busy" in low:
        return "Es läuft bereits ein anderes Sprachgespräch"
    if "background" in low and "budget" in low:
        return "Das heutige Energiebudget für Hintergrundaufgaben ist aufgebraucht"
    if "background" in low:
        return "Hintergrundaufgaben warten auf mehr Solar-Überschuss"
    if "not enough surplus" in low or "below" in low:
        return "Gerade noch zu wenig Solar-Überschuss"
    if "large" in low and ("cover" in low or "surplus" in low):
        return "Viel Sonne — volle Leistung für alle Funktionen"
    if "battery buffer" in low:
        return "Akku-Puffer aktiv — schnelle Antworten sind möglich"
    if "cheap" in low or "tariff" in low or "price" in low:
        return "Günstiger Stromtarif — Antworten sind erlaubt"
    if "small" in low and ("cover" in low or "surplus" in low):
        return "Genug Sonne für schnelle Antworten"
    if "allowed" in low or "granted" in low or "ok" in low:
        return "Genug Sonnenstrom vorhanden"
    return text


def _explain_api_error(code: str, message: str) -> Tuple[str, str]:
    """Return a plain-German explanation and actionable tip for API errors."""
    mapping = {
        "power_insufficient": (
            "Gerade reicht der Sonnenstrom nicht aus.",
            "Warte auf mehr Sonne oder merke deine Aufgabe unter [4] Aufgaben für später vor.",
        ),
        "power_busy": (
            "Es läuft bereits ein Sprachgespräch.",
            "Beende zuerst das laufende Gespräch und versuche es dann erneut.",
        ),
        "power_unavailable": (
            "Das Energie-Tor (Powergate) antwortet gerade nicht.",
            "Prüfe mit 'd' (Systemprüfung), ob alle Dienste laufen.",
        ),
        "asr_unreachable": (
            "Die Spracherkennung ist gerade nicht erreichbar.",
            "Tippe deine Frage stattdessen über [2] Fragen ein oder prüfe mit 'd'.",
        ),
        "tts_unreachable": (
            "Die Sprachausgabe ist gerade nicht erreichbar.",
            "Nutze vorübergehend [2] Fragen oder prüfe den Pi mit 'd'.",
        ),
        "brain_unreachable": (
            "Das Sprachmodell ist gerade nicht erreichbar.",
            "Prüfe mit 'd' (Systemprüfung), welcher Rechner offline ist.",
        ),
    }
    if code in mapping:
        return mapping[code]
    return (message or "Es ist ein Problem aufgetreten.",
            "Tippe 'd' für eine Systemprüfung.")


def _fetch_status(client: ControlClient) -> Optional[Dict[str, Any]]:
    try:
        data = client.call("status.get")
    except Exception:
        return None
    if isinstance(data, dict) and ("power" in data or "sessions" in data):
        return data
    return None


def _list_tasks(tasks_dir: Path = TASKS_DIR) -> Tuple[List[Dict[str, Any]], List[Dict[str, Any]]]:
    """Return (pending_tasks, completed_results) sorted by filename."""
    pending: List[Dict[str, Any]] = []
    results: List[Dict[str, Any]] = []
    if tasks_dir.is_dir():
        for path in sorted(tasks_dir.glob("*.json")):
            try:
                obj = json.loads(path.read_text(encoding="utf-8"))
                if isinstance(obj, dict):
                    pending.append({
                        "id": path.stem,
                        "file": path.name,
                        "prompt": str(obj.get("prompt", "")).strip(),
                        "tier": str(obj.get("min_tier", "small")),
                    })
            except (OSError, ValueError):
                continue
    results_dir = tasks_dir / "results"
    if results_dir.is_dir():
        for path in sorted(results_dir.glob("*.json"), reverse=True):
            try:
                obj = json.loads(path.read_text(encoding="utf-8"))
                if isinstance(obj, dict):
                    prompt = str(obj.get("prompt", "")).strip()
                    if not prompt:
                        done_file = tasks_dir / "done" / path.name
                        if done_file.is_file():
                            try:
                                done_obj = json.loads(done_file.read_text(encoding="utf-8"))
                                prompt = str(done_obj.get("prompt", "")).strip()
                            except (OSError, ValueError):
                                pass
                    results.append({
                        "id": path.stem,
                        "file": path.name,
                        "prompt": prompt,
                        "answer": str(obj.get("answer", "")).strip(),
                        "tier": str(obj.get("tier", "")),
                        "model": str(obj.get("model", "")),
                        "seconds": obj.get("seconds"),
                    })
            except (OSError, ValueError):
                continue
    return pending, results


def _create_task(tasks_dir: Path, prompt: str, tier: str = "small") -> Path:
    """Create the next numbered task file without reusing done/result IDs."""
    tasks_dir.mkdir(parents=True, exist_ok=True)
    used = {
        p.stem
        for folder in (tasks_dir, tasks_dir / "done", tasks_dir / "results")
        if folder.is_dir()
        for p in folder.glob("*.json")
    }
    name = "9999"
    for number in range(1, 10000):
        candidate = "%03d" % number
        if candidate not in used:
            name = candidate
            break
    path = tasks_dir / (name + ".json")
    path.write_text(
        json.dumps({"prompt": prompt.strip(), "min_tier": tier},
                   ensure_ascii=False) + "\n",
        encoding="utf-8",
    )
    return path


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
        lines.append("ℹ️  Verbindung zum lokalen Dienst steht.")
        lines.append(_dim(rule))
        return "\n".join(lines)

    power = status["power"]
    if power.get("reachable") is False or power.get("error"):
        lines.append("⚠️  Energiemessung gerade nicht erreichbar.")
        lines.append("   Tipp: Tippe '3' für Details oder 'd' für die Systemprüfung.")
        lines.append(_dim(rule))
        return "\n".join(lines)

    signals = power.get("signals") or {}
    decision = power.get("decision") or {}
    voice = power.get("voice") or {}

    pv_w = float(signals.get("pv_w", 0) or 0)
    soc = signals.get("battery_soc")
    surplus_w = float(decision.get("surplus_w", 0) or 0)
    allowed = bool(decision.get("allowed"))
    tier = str(decision.get("tier", "idle"))
    voice_ok = bool(voice.get("allowed"))

    soc_part = f" · Akku: {soc:.0f} %" if soc is not None else ""
    if allowed and voice_ok:
        icon = "☀️"
        state = "Volle Sonne — bereit"
    elif allowed:
        icon = "⛅"
        state = "Bereit für Fragen"
    else:
        icon = "🌙"
        state = "Gerade Pause (spart Netzstrom)"

    surplus_part = f" · Überschuss: {surplus_w:+.0f} W" if allowed or surplus_w > 0 else ""
    lines.append(f"{icon}  Sonne: {pv_w:.0f} W{soc_part}{surplus_part} · {state}")

    if allowed:
        ready_items = []
        if voice_ok:
            mins = max(1, int(voice.get("seconds", 0) or 0) // 60)
            ready_items.append(f"Sprechen (bis {mins} Min.)" if mins else "Sprechen")
        if tier == "large":
            ready_items.append("Fragen (volle Stärke)")
        else:
            ready_items.append("Kurze Fragen")
        lines.append("   Möglich: " + " · ".join(ready_items))
    else:
        reason = _explain_reason(str(decision.get("reason", "")))
        wait = _format_wait(decision.get("retry_after_s"))
        wait_part = f" (nächster Versuch in {wait})" if wait else ""
        lines.append(f"   Grund: {reason}{wait_part}")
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

    signals = power.get("signals") or {}
    decision = power.get("decision") or {}
    voice = power.get("voice") or {}
    energy = power.get("energy") or {}

    pv_w = float(signals.get("pv_w", 0) or 0)
    load_w = float(signals.get("load_w", 0) or 0)
    surplus_w = float(decision.get("surplus_w", 0) or 0)
    soc = signals.get("battery_soc")
    charge_w = float(signals.get("battery_charge_w", 0) or 0)

    lines.append("")
    lines.append("  Solaranlage & Haus:")
    lines.append(f"    Sonnenstrom:     {pv_w:6.0f} W")
    lines.append(f"    Hausverbrauch:   {load_w:6.0f} W")
    if charge_w > 0:
        lines.append(f"    Akku lädt mit:   {charge_w:6.0f} W")
    lines.append(f"    Freier Überschuss:{surplus_w:5.0f} W")
    if soc is not None:
        lines.append(f"    Akku-Stand:      {soc:6.0f} %")

    allowed = bool(decision.get("allowed"))
    tier = str(decision.get("tier", "idle"))
    voice_ok = bool(voice.get("allowed"))
    reason = _explain_reason(str(decision.get("reason", "")))
    voice_reason = _explain_reason(str(voice.get("reason", "")))

    lines.append("")
    lines.append("  Was geht gerade?")
    if allowed:
        strength = "volle Stärke (großes Modell)" if tier == "large" else "schnelles Modell"
        lines.append(f"    [2] Fragen:      ✓ Ja — {strength}")
    else:
        wait = _format_wait(decision.get("retry_after_s"))
        wait_note = f", nächster Versuch in {wait}" if wait else ""
        lines.append(f"    [2] Fragen:      ✗ Pause ({reason}{wait_note})")

    if voice_ok:
        mins = max(1, int(voice.get("seconds", 0) or 0) // 60)
        lines.append(f"    [1] Sprechen:    ✓ Ja — bis {mins} Minuten am Stück")
    else:
        lines.append(f"    [1] Sprechen:    ✗ Pause ({voice_reason})")

    lines.append(f"    [4] Aufgaben:    {pending_count} offen · {result_count} fertig")

    budget_wh = energy.get("budget_wh")
    used_wh = energy.get("used_wh")
    if budget_wh:
        lines.append(f"    Tagesbudget:     {float(used_wh or 0):.2f} von {float(budget_wh):.0f} Wh "
                     "für Hintergrundaufgaben genutzt")

    sessions = [s for s in (status.get("sessions") or [])
                if s.get("lifecycle") not in ("closed", "failed")]
    if sessions:
        lines.append("")
        lines.append(f"  Aktive Sprachsitzung: {len(sessions)}")

    lines.append("")
    lines.append(_dim("  Tipp: Tippe 'd' für die Technik-Prüfung (Doctor) oder 'j' für Rohdaten."))
    return "\n".join(lines)


def _render_help() -> str:
    return "\n".join([
        "",
        _bold("Kurzanleitung — So funktioniert Fluxibri"),
        "",
        "  Fluxibri ist dein privater Haus-Assistent. Alles läuft auf deinen",
        "  eigenen Geräten zuhause — ohne Cloud, ohne Abo und nur dann, wenn",
        "  genug Sonnenstrom übrig ist.",
        "",
        "  Was kannst du hier tun?",
        "    [1] Sprechen   Drücke einfach Enter und sprich mit Günther.",
        "    [2] Fragen     Stelle eine Frage per Tastatur (oder tippe sie",
        "                   direkt ins Hauptmenü ein!).",
        "    [3] Energie    Sieh auf einen Blick, was Sonne und Akku erlauben.",
        "    [4] Aufgaben   Notiere Aufgaben für später — Fluxibri erledigt sie",
        "                   automatisch, sobald die Sonne scheint.",
        "    [d] Prüfen     Prüft alle Geräte im Haus (System-Check).",
        "",
        "  Beispiele für den Alltag:",
        "    • \"Was kann ich abends schnell mit Zucchini, Eiern und Feta kochen?\"",
        "    • \"Soll ich zuerst die Spülmaschine oder die Waschmaschine starten?\"",
        "    • Aufgabe anlegen: \"Erstelle eine vegetarische Einkaufsliste für 3 Tage\"",
        "",
        "  Wenn die Sonne nicht reicht, sagt Fluxibri ehrlich Pause statt",
        "  Netzstrom zu verbrauchen. Das ist kein Fehler, sondern Absicht.",
    ])


def _display_session(session: Dict[str, Any]) -> None:
    profile = session.get("profile") or {}
    voice = profile.get("voice") or {}
    audio = profile.get("audio") or {}
    power = session.get("power", "unknown")
    activity = session.get("activity", "idle")
    print("Fluxibri · {} · {} · {}".format(
        profile.get("persona", "Günther"), voice.get("name", "DE-F"),
        voice.get("mode", "half_duplex")))
    print("Energie: {}{}".format(power,
          " · {} min".format(max(1, session.get("seconds_left", 0) // 60))
          if session.get("seconds_left") else ""))
    if audio.get("input") or audio.get("output"):
        print("Audio: {} → {}".format(audio.get("input") or "Systemeingang",
                                      audio.get("output") or "Systemausgang"))
    if session.get("failure"):
        failure = session["failure"]
        print("⚠ [{}] {}".format(failure.get("code"), failure.get("message")))
        if failure.get("hint"):
            print("  Tipp: " + failure["hint"])
    else:
        print("Status: {} · {}".format(session.get("lifecycle"), activity))
    if session.get("transcript"):
        print("du: " + session["transcript"])
    if session.get("answer"):
        print("Günther: " + session["answer"])


def _voice(client: ControlClient, profile: Optional[str]) -> int:
    try:
        return run_session(client, profile=profile)
    except (OSError, RuntimeError, ValueError) as error:
        print("Fluxibri Voice: %s" % error, file=sys.stderr)
        return 1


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
    # Text goes through the existing power-gated harness entry point. Invoke
    # the script as the CLI does so harness-local imports (for example,
    # ``memory``) resolve when Fluxibri itself was launched from any directory.
    return subprocess.call([sys.executable, str(REPO / "harness" / "ask.py"),
                            question], cwd=str(REPO))


def _doctor() -> int:
    return subprocess.call(
        [sys.executable, str(REPO / "scripts" / "doctor.py"),
         "--url", os.environ.get("FLUXIBRI_URL", "http://127.0.0.1:8091")],
        cwd=str(REPO),
    )


def _tasks_menu(tasks_dir: Path = TASKS_DIR) -> int:
    """Interactive household task list: add tasks for later and read results."""
    while True:
        pending, results = _list_tasks(tasks_dir)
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
                print(_dim(f"    … und {len(results) - 8} weitere unter tasks/results/"))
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
            path = _create_task(tasks_dir, prompt)
            print(f"✓ Aufgabe {path.stem} gespeichert. Sie startet automatisch, "
                  "sobald genug Sonnenstrom da ist.")
            continue

        # Look up a finished result by ID (accepts "1" or "001")
        cleaned = re.sub(r"\.json$", "", sub)
        match = None
        for item in results:
            if item["id"] == cleaned or (cleaned.isdigit() and item["id"] == "%03d" % int(cleaned)):
                match = item
                break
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

    while True:
        status = _fetch_status(client)
        pending, results = _list_tasks(TASKS_DIR)
        print(_render_banner(status, len(pending), len(results)))
        task_badge = ""
        if pending or results:
            task_badge = f" ({len(pending)} offen, {len(results)} fertig)"
        print("  [1] Sprechen   Mit Günther reden (Standard · Enter)")
        print("  [2] Fragen     Frage eintippen und direkt Antwort bekommen")
        print("  [3] Energie    Sonne, Akku und was gerade möglich ist")
        print(f"  [4] Aufgaben   Für später vormerken & Ergebnisse lesen{task_badge}")
        print("  [5] Hilfe      Kurzanleitung & Alltagsbeispiele")
        print("  [q] Beenden")
        try:
            raw_choice = input("\nAuswahl [1–5, Enter = Sprechen, q = Beenden]: ").strip()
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
                if result == 0:
                    print("\nGespräch beendet.")
            elif choice in ("2", "t", "text", "fragen", "frage"):
                result = _text(client)
            elif choice in ("3", "e", "energie", "status"):
                fresh = _fetch_status(client) or status
                print(_render_status_view(fresh, len(pending), len(results)))
                result = 0
            elif choice in ("4", "a", "aufgaben", "aufgabe", "task", "tasks"):
                result = _tasks_menu(TASKS_DIR)
            elif choice in ("5", "h", "?", "hilfe", "help"):
                print(_render_help())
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
                continue
            if result:
                print("Aktion beendet mit Status %s." % result)
        except ApiError as error:
            friendly, tip = _explain_api_error(error.code, error.message)
            print(f"⚠ {friendly}", file=sys.stderr)
            print(f"  Tipp: {tip}", file=sys.stderr)
            print(_dim(f"  (Code: {error.code})"), file=sys.stderr)
        except (OSError, ValueError) as error:
            print("Fluxibri: %s" % error, file=sys.stderr)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--socket", type=Path, default=default_socket())
    parser.add_argument("--profile")
    args = parser.parse_args(argv)
    return run(args.socket, args.profile)


if __name__ == "__main__":
    raise SystemExit(main())
