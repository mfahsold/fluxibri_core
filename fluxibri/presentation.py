"""Shared plain-German presentation helpers for Fluxibri household UIs.

Used by the TUI (``fluxibri/tui.py``), the CLI (``fluxibri status``), and the
text front door (``harness/ask.py``) so Powergate decisions, wait times, and
error codes are explained consistently everywhere.
"""

from __future__ import annotations

from typing import Any, Dict, Mapping, Optional, Tuple


def format_wait(seconds: Any) -> str:
    """Format a Retry-After duration into a short human-readable German string."""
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


def explain_power_reason(reason: str) -> str:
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
    if "alongside active model requests" in low:
        return "Der Überschuss reicht gerade für die laufenden Anfragen"
    if "busy" in low:
        return "Es läuft bereits ein anderes Sprachgespräch"
    if "background" in low and "budget" in low:
        return "Das heutige Energiebudget für Hintergrundaufgaben ist aufgebraucht"
    if "background" in low:
        return "Hintergrundaufgaben warten auf mehr Solar-Überschuss"
    if "not enough surplus" in low or "below" in low:
        return "Gerade noch zu wenig Solar-Überschuss"
    if ("large" in low or "batch" in low) and ("cover" in low or "surplus" in low):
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


def explain_api_error(code: str, message: str = "") -> Tuple[str, str]:
    """Return ``(headline, actionable_tip)`` in plain German for session API errors."""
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


def explain_http_reply(status: int, payload: Any,
                       headers: Optional[Mapping[str, Any]] = None) -> str:
    """One honest German sentence per Powergate HTTP response or refusal."""
    hdrs = headers or {}
    if status == 200:
        message = (payload.get("choices") or [{}])[0].get("message", {})
        return str(message.get("content") or "").strip() or "(leere Antwort)"
    error = (payload or {}).get("error", {}) if isinstance(payload, dict) else {}
    kind = error.get("type", "")
    retry = hdrs.get("Retry-After")
    minutes = ""
    if retry:
        try:
            minutes = " — frage in %d Minuten wieder" % max(1, int(retry) // 60)
        except ValueError:
            minutes = ""
    if kind == "capacity":
        return "🔌 Die passenden lokalen Modelle sind gerade belegt. Versuche es gleich noch einmal."
    if kind == "power_busy":
        return "☀️ Der Überschuss reicht gerade für die laufenden Anfragen und Gespräche. Versuche es gleich noch einmal."
    if status == 429:
        return "🎙️ Es spricht schon jemand mit dem Haus.%s" % minutes
    if kind == "power":
        return ("☀️ Zu wenig Sonnenstrom gerade%s. Das Tor leiht keinen "
                "Netzstrom — versuch es später nochmal." % minutes)
    if kind == "power_budget":
        return "🔋 Das Tages-Budget für Hintergrundarbeiten ist aufgebraucht (%s).%s" % (
            error.get("message", ""), minutes)
    if kind == "session":
        return "🎙️ Sprachanfrage: %s" % error.get("message", "gerade nicht möglich.")
    if kind == "unavailable":
        return ("🔌 Das lokale Powergate ist nicht erreichbar (%s). "
                "Prüfe den lokalen Powergate- und Energie-Dienst; es gibt "
                "keinen Cloud-Fallback." % error.get("message", "Verbindung fehlgeschlagen"))
    if kind == "timeout":
        return "⏱️ Die Antwort hat zu lange gedauert. Du kannst es erneut versuchen."
    if kind == "empty_assistant":
        return "Das Modell hat keine sichtbare Antwort geliefert."
    if kind == "output_limit":
        return "Das Modell hat sein Ausgabelimit erreicht, bevor es eine sichtbare Antwort liefern konnte."
    if kind == "tool_protocol_output":
        return "Das Modell konnte den Werkzeugschritt nicht in eine Antwort umsetzen. Du kannst es erneut versuchen."
    if kind == "upstream":
        return ("🔌 Der Modellserver antwortet gerade nicht (%s). "
                "Prüfe den Kanal oder lass Powergate das Modell automatisch wählen."
                % error.get("message", "upstream"))
    if status == 503:
        raw_msg = str(error.get("message", "")).strip()
        friendly_reason = explain_power_reason(raw_msg) if raw_msg else "Das Tor sagt: nicht jetzt."
        return "⏳ %s%s" % (friendly_reason, minutes)
    return "⚠️ Unerwartete Antwort (%s): %s" % (status, error.get("message", payload))


def summarize_power_state(power: Mapping[str, Any]) -> Dict[str, Any]:
    """Normalize a ``/power`` payload into display-ready household fields."""
    signals = power.get("signals") or {}
    decision = power.get("decision") or {}
    voice = power.get("voice") or {}
    energy = power.get("energy") or {}

    pv_w = float(signals.get("pv_w", 0) or 0)
    load_w = float(signals.get("load_w", 0) or 0)
    charge_w = float(signals.get("battery_charge_w", 0) or 0)
    soc = signals.get("battery_soc")
    surplus_w = float(decision.get("surplus_w", 0) or 0)
    allowed = bool(decision.get("allowed"))
    tier = str(decision.get("tier", "idle"))
    voice_busy = bool(voice.get("busy"))
    voice_ok = bool(voice.get("allowed")) and not voice_busy
    voice_seconds = int(voice.get("seconds", 0) or 0)

    dev_mode = str(power.get("mode", "")).strip().lower() == "off"
    if dev_mode:
        icon = "🧪"
        headline = "Testmodus aktiv (simulierte Sonne)"
    elif allowed and voice_ok:
        icon = "☀️"
        headline = "Volle Sonne — bereit"
    elif allowed:
        icon = "⛅"
        headline = "Bereit für Fragen"
    else:
        icon = "🌙"
        headline = "Gerade Pause (spart Netzstrom)"

    return {
        "icon": icon,
        "headline": headline,
        "dev_mode": dev_mode,
        "pv_w": pv_w,
        "load_w": load_w,
        "charge_w": charge_w,
        "soc": soc,
        "surplus_w": surplus_w,
        "allowed": allowed,
        "tier": tier,
        "voice_busy": voice_busy,
        "voice_ok": voice_ok,
        "voice_minutes": max(1, voice_seconds // 60) if voice_ok and voice_seconds else 0,
        "reason": explain_power_reason(str(decision.get("reason", ""))),
        "voice_reason": ("Es läuft bereits ein Sprachgespräch" if voice_busy else
                         explain_power_reason(str(voice.get("reason", "")))),
        "wait": format_wait(decision.get("retry_after_s")),
        "budget_wh": energy.get("budget_wh"),
        "used_wh": energy.get("used_wh"),
    }
