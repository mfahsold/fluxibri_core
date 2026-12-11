"""Confirmed progress for a bounded, ordered artifact workflow."""

from hashlib import blake2s
from pathlib import PurePath
import re
from typing import Optional
from urllib.parse import urlsplit


MAX_WORK_PER_CONVERSATION = 8
ARTIFACT_TYPES = r"(?:dossier|bericht|ausarbeitung|analyse|vergleich|leitfaden)"
RESEARCH_AND_WRITE = ("web_search", "note_write")
FETCH_AND_WRITE = ("web_fetch", "note_write")
WRITE_NOTE = ("note_write",)
WORK_SEQUENCES = frozenset((RESEARCH_AND_WRITE, FETCH_AND_WRITE, WRITE_NOTE))
SOURCE_TOOLS = frozenset(("web_search", "web_fetch"))
MAX_EVIDENCE_CHARS = 5500


def _read_source(output: str) -> str:
    """Keep the fetched page block, never a URL from a search snippet."""
    from .tools import SEARCH_PREVIEWS_SEPARATOR, tool_evidence_text

    text = tool_evidence_text(output).strip()[:MAX_EVIDENCE_CHARS]
    header, _, body = text.partition("\n")
    if not header.startswith("Quelle: "):
        return ""
    address = header.removeprefix("Quelle: ")
    if any(char.isspace() for char in address):
        return ""
    try:
        url = urlsplit(address)
        if (url.scheme not in ("http", "https") or not url.hostname
                or url.username is not None or url.password is not None):
            return ""
    except ValueError:
        return ""
    body = body.split(SEARCH_PREVIEWS_SEPARATOR, 1)[0].strip()
    if not body or body.startswith(("Fehler:", "werkzeug-fehler:")):
        return ""
    return header + "\n" + body


def checkpoint(value, session_id: str = "") -> Optional[dict]:
    if not isinstance(value, dict):
        return None
    fields = {}
    for key, limit in (("origin_turn", 64), ("request", 4000), ("evidence", MAX_EVIDENCE_CHARS),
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
    has_research = steps[0] in SOURCE_TOOLS
    note = fields["note"]
    if note and (PurePath(note).name != note or "\\" in note or "\0" in note
                 or not note.endswith(".md") or (has_research and not fields["evidence"])):
        return None
    if fields["evidence"] and not has_research:
        return None
    if session_id and fields["evidence"] and not note:
        # Older records may have stopped after a search whose pages never
        # loaded. Restart that step when the owner restores an unfinished item.
        fields["evidence"] = _read_source(fields["evidence"])
        if not fields["evidence"]:
            for key in ("search_query", "search_session_id", "search_turn"):
                fields[key] = ""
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
    if tool == "web_fetch":
        from .search_core import single_page_url

        url = single_page_url(work["request"])
        if not url:
            raise ValueError("Für diesen Auftrag ist genau eine Quellen-URL erforderlich.")
        return {**args, "url": url}
    if tool == "note_write":
        text = args.get("text")
        if not isinstance(text, str) or not text.strip():
            raise ValueError("Die Notiz enthält noch keinen Text.")
        if durable:
            return {**args, "name": work_note_name(work), "operation": "create"}
    return args


def confirm_step(work: dict, tool: str, args: dict, output: str) -> dict:
    """Turn an actual tool result into a proposed checkpoint update."""
    from .tools import search_query_for_request, safe_note_name

    steps = remaining_steps(work)
    if not steps or steps[0] != tool or output.startswith("werkzeug-fehler:"):
        raise ValueError("Der erwartete Arbeitsschritt wurde nicht bestätigt.")
    if tool in SOURCE_TOOLS:
        evidence = _read_source(output)
        if not evidence:
            raise ValueError("Es wurde keine lesbare Quelle bestätigt.")
        if tool == "web_fetch":
            query = prepare_step(work, tool, args, durable=False)["url"]
            if args.get("url") != query:
                raise ValueError("Der Abruf hat die angeforderte Quellen-URL nicht bestätigt.")
        else:
            query = search_query_for_request(str(args.get("query", "")), work["request"])
        updated = checkpoint({**work, "evidence": evidence, "search_query": query})
    else:
        expected = safe_note_name(args.get("name", ""))
        if output != "geschrieben: " + expected:
            raise ValueError("Die erwartete Notiz wurde nicht bestätigt.")
        updated = checkpoint({**work, "note": expected})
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
    from .prompts import source_answer_prompt

    prompt = "[Ursprünglicher Auftrag]\n" + work["request"]
    if work["evidence"]:
        finished = ("Der Seitenabruf ist abgeschlossen."
                    if work["steps"][0] == "web_fetch" else "Die Suche ist abgeschlossen.")
        prompt += ("\n\n[Gespeicherter Seitentext als Quellenmaterial]\n" + work["evidence"]
                   + "\n\nPrüfe, welche Aussagen das Material für die Ausarbeitung belegt. "
                   + finished + "\n\n" + source_answer_prompt())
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
    if pending[0] in SOURCE_TOOLS:
        evidence = _read_source(proposed["evidence"])
        if not evidence:
            raise ValueError("a research receipt requires a fetched source")
        query = proposed["search_query"]
        if (pending[0] == "web_fetch"
                and query != prepare_step(current, "web_fetch", {}, durable=False)["url"]):
            raise ValueError("a fetch receipt must match the requested page URL")
        updated = {**current, "evidence": evidence,
                   "search_query": query,
                   "search_session_id": session_id, "search_turn": turn}
    elif current["evidence"] == proposed["evidence"]:
        updated = {**current, "note": proposed["note"],
                   "note_session_id": session_id, "note_turn": turn}
    else:
        raise ValueError("confirmed material cannot change during a write")
    return checkpoint(updated)
