"""Household tool definitions, declared effects, and provider schemas."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, Dict, List, Optional


TOOLS_SPEC_PATH = Path(__file__).with_name("tools.json")


def load_tool_specs(path: Path = TOOLS_SPEC_PATH) -> List[Dict[str, Any]]:
    raw = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(raw, list) or not raw:
        raise ValueError("tools specification must be a non-empty JSON list")
    for entry in raw:
        if not isinstance(entry, dict) or not entry.get("name"):
            raise ValueError("each tool spec must be an object with a name")
    return raw


# Only tools explicitly approved for preparation may use the smaller model.
# A write may be replayable while still requiring the turn's own floor.
def _household_catalog():
    specs = load_tool_specs()
    names = set()
    for spec in specs:
        name, effect = spec["name"], spec.get("effect")
        if name in names:
            raise ValueError("duplicate household tool: %s" % name)
        names.add(name)
        if effect not in {"local_read", "web_read", "repeat_safe_write", "handoff"}:
            raise ValueError("missing or unknown household tool effect for %s" % name)
        if "preparation" in spec and type(spec["preparation"]) is not bool:
            raise ValueError("preparation must be a boolean for %s" % name)
        if spec.get("preparation") and effect not in {"local_read", "web_read"}:
            raise ValueError("only a read-only tool can prepare a turn: %s" % name)
        if "private_result" in spec and (type(spec["private_result"]) is not bool
                                         or effect in {"web_read", "handoff"}):
            raise ValueError("invalid private result declaration for %s" % name)
    return tuple(specs)


TOOL_SPECS = _household_catalog()
FLUXIBRI_TOOL_NAMES = tuple(spec["name"] for spec in TOOL_SPECS)
ALLOWED_TOOLS = frozenset(FLUXIBRI_TOOL_NAMES)
BROWSER_TOOL = "browser_open"
WEATHER_TOOL = "weather_forecast"

WEB_READ_TOOLS = frozenset(spec["name"] for spec in TOOL_SPECS if spec["effect"] == "web_read")
PUBLIC_TOOLS = WEB_READ_TOOLS | frozenset(spec["name"] for spec in TOOL_SPECS if spec["effect"] == "handoff")
PRIVATE_RESULT_TOOLS = frozenset(spec["name"] for spec in TOOL_SPECS if spec.get("private_result"))
READ_ONLY_TOOLS = WEB_READ_TOOLS | frozenset(
    spec["name"] for spec in TOOL_SPECS if spec["effect"] == "local_read")
REPEAT_SAFE_TOOLS = frozenset(spec["name"] for spec in TOOL_SPECS if spec["effect"] == "repeat_safe_write")
PREPARATION_TOOLS = frozenset(
    spec["name"] for spec in TOOL_SPECS if spec.get("preparation"))
VOICE_TOOL_NAMES = tuple(spec["name"] for spec in TOOL_SPECS if spec["effect"] != "handoff")


def openai_tool_schemas(specs: Optional[List[Dict[str, Any]]] = None) -> List[Dict[str, Any]]:
    items = list(TOOL_SPECS) if specs is None else specs
    return [
        {
            "type": "function",
            "function": {
                "name": str(spec["name"]),
                "description": str(spec.get("description", "")),
                "parameters": spec.get("parameters") or {"type": "object", "properties": {}},
            },
        }
        for spec in items
    ]


TOOL_SCHEMAS = openai_tool_schemas()
