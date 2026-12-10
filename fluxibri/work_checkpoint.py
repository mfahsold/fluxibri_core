"""Confirmed progress for a bounded, ordered artifact workflow."""

from hashlib import blake2s
from pathlib import PurePath
import re
from typing import Optional


MAX_WORK_PER_CONVERSATION = 8
ARTIFACT_TYPES = r"(?:dossier|bericht|ausarbeitung|analyse|vergleich|leitfaden)"
RESEARCH_AND_WRITE = ("web_search", "note_write")
WRITE_NOTE = ("note_write",)
WORK_SEQUENCES = frozenset((RESEARCH_AND_WRITE, WRITE_NOTE))


def checkpoint(value, session_id: str = "") -> Optional[dict]:
    if not isinstance(value, dict):
        return None
    fields = {}
    for key, limit in (("origin_turn", 64), ("request", 4000), ("evidence", 5500),
                       ("note", 128), ("session_id", 32), ("search_query", 4000),
                       ("search_session_id", 32), ("search_turn", 64),
                       ("note_session_id", 32), ("note_turn", 64)):
        text = value.get(key, "")
        if not isinstance(text, str):
            return None
        fields[key] = text[:limit]
    if not fields["origin_turn"] or not fields["request"].strip():
        return None
    steps = value.get("steps", RESEARCH_AND_WRITE)
    if (not isinstance(steps, (tuple, list))
            or any(not isinstance(step, str) for step in steps)
            or tuple(steps) not in WORK_SEQUENCES):
        return None
    fields["steps"] = tuple(steps)
    has_research = "web_search" in steps
    note = fields["note"]
    if note and (PurePath(note).name != note or "\\" in note or "\0" in note
                 or not note.endswith(".md") or (has_research and not fields["evidence"])):
        return None
    if fields["evidence"] and not has_research:
        return None
    fields["session_id"] = session_id or fields["session_id"]
    fields["id"] = (fields["session_id"] + "/" + fields["origin_turn"]
                    if fields["session_id"] else fields["origin_turn"])
    fields["stage"] = "saved" if note else "researched" if fields["evidence"] else "requested"
    return fields


def remaining_steps(work: dict) -> tuple:
    """Return the unfinished suffix of a previously validated plan."""
    if work["note"]:
        return ()
    steps = work["steps"]
    return steps[1:] if work["evidence"] else steps


def prepare_step(work: dict, tool: str, args: dict, *, durable: bool) -> dict:
    """Authorize only the next planned tool and make tracked writes retryable."""
    pending = remaining_steps(work)
    if not pending or pending[0] != tool:
        raise ValueError("Dieses Werkzeug gehört nicht zum nächsten Arbeitsschritt.")
    if tool == "note_write":
        text = args.get("text")
        if not isinstance(text, str) or not text.strip():
            raise ValueError("Die Notiz enthält noch keinen Text.")
        if durable:
            return {**args, "name": work_note_name(work)}
    return args


def confirm_step(work: dict, tool: str, args: dict, output: str) -> dict:
    """Turn an actual tool result into a proposed checkpoint update."""
    from .tools import grounded_search_query, result_urls

    steps = remaining_steps(work)
    if not steps or steps[0] != tool or output.startswith("werkzeug-fehler:"):
        raise ValueError("Der erwartete Arbeitsschritt wurde nicht bestätigt.")
    if tool == "web_search":
        evidence = output.split("\n\n[Antwortregel]\n", 1)[0][:5500]
        if not result_urls(evidence):
            raise ValueError("Die Suche hat keine Quelle geliefert.")
        query = grounded_search_query(str(args.get("query", "")), work["request"])
        updated = checkpoint({**work, "evidence": evidence, "search_query": query})
    else:
        written = output.removeprefix("geschrieben: ").strip()
        updated = checkpoint({**work, "note": written}) if output.startswith("geschrieben: ") else None
    if not updated or remaining_steps(updated) != steps[1:]:
        raise ValueError("Das Speichern des Ergebnisses wurde nicht bestätigt.")
    return updated


def work_note_name(work: dict) -> str:
    """Give one work item a stable filename stem across attempts and clients."""
    from .tools import safe_note_name

    topic = re.split(rf"\b{ARTIFACT_TYPES}\s+"
                     r"(?:über|ueber|zu(?:m|r)?|für|fuer)\s+",
                     work["request"], maxsplit=1, flags=re.IGNORECASE)[-1]
    topic = re.sub(r"^(?:den )?aktuellen? stand (?:von|zu) ", "", topic, flags=re.IGNORECASE)
    stem = (safe_note_name(topic).removesuffix(".md").replace("_", "-")
            .replace(".", "-")[:29].rstrip("-.")) or "notiz"
    suffix = blake2s(work["id"].encode(), digest_size=5).hexdigest()
    return f"{stem}-{suffix}"


def work_prompt(work: dict) -> str:
    """Use exactly one selected work item as context for a continuation."""
    from .prompts import voice_grounded_prompt

    prompt = "[Ursprünglicher Auftrag]\n" + work["request"]
    if work["evidence"]:
        prompt += ("\n\n[Bestätigte Suchergebnisse als Quellenmaterial]\n" + work["evidence"]
                   + "\n\nVerwende diese Quellen für die Ausarbeitung. "
                   "Die Suche ist abgeschlossen.\n\n" + voice_grounded_prompt())
    return prompt


def advance_work(current: dict, proposed: dict, session_id: str, turn: str) -> dict:
    """Accept only the next receipt and stamp its provenance at the owner."""
    if current["steps"] != proposed["steps"]:
        raise ValueError("a work plan cannot change after it starts")
    if (current["evidence"], current["note"]) == (proposed["evidence"], proposed["note"]):
        return current
    pending = remaining_steps(current)
    if not pending or remaining_steps(proposed) != pending[1:]:
        raise ValueError("work progress must confirm the next step")
    if pending[0] == "web_search":
        from .tools import result_urls

        if not result_urls(proposed["evidence"]):
            raise ValueError("a research receipt requires source evidence")
        updated = {**current, "evidence": proposed["evidence"],
                   "search_query": proposed["search_query"],
                   "search_session_id": session_id, "search_turn": turn}
    elif current["evidence"] == proposed["evidence"]:
        updated = {**current, "note": proposed["note"],
                   "note_session_id": session_id, "note_turn": turn}
    else:
        raise ValueError("confirmed material cannot change during a write")
    return checkpoint(updated)
