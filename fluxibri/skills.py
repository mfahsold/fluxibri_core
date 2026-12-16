"""Agent Skills for Fluxibri: one format, two loaders.

OpenCode (the developer harness) advertises ``.agents/skills`` and lets the
model call the skill tool. The household chain exposes no file reader to the
model - only Fluxibri tools - so it cannot load a skill itself. This module is
the harness side: discover the shared skills, apply operator overrides, and
choose the relevant bodies per turn. The same turn plan still controls tool
permissions.
"""

from __future__ import annotations

from dataclasses import dataclass
import os
from pathlib import Path
import re
from typing import Dict, Iterator, Optional, Tuple

from .search_core import fold_text
from .task_profile import intent_text, prohibits_writes
from .tool_catalog import WEB_READ_TOOLS
from .work_checkpoint import ARTIFACT_TYPES

ROOT = Path(__file__).resolve().parents[1] / ".agents" / "skills"
# Two is a context budget, not a law: the smallest voice turn still fits.
MAX_SKILLS = 2
MAX_SKILL_FILE_BYTES = 8 * 1024


@dataclass(frozen=True)
class Skill:
    name: str
    description: str
    path: Path
    body: str


@dataclass(frozen=True)
class Loaded:
    names: Tuple[str, ...] = ()
    text: str = ""


def frontmatter(text: str) -> Tuple[Dict[str, str], str]:
    """The leading ``---`` block as flat key/value pairs, plus the body.

    Only the simple form the Agent Skills spec needs: one ``key: value`` per
    line. Nested metadata is ignored, not guessed at.
    """
    lines = str(text or "").splitlines()
    if not lines or lines[0].strip() != "---":
        return {}, str(text or "").strip()
    for end in range(1, len(lines)):
        if lines[end].strip() != "---":
            continue
        fields: Dict[str, str] = {}
        for line in lines[1:end]:
            key, separator, value = line.partition(":")
            if separator and not line[:1].isspace():
                fields[key.strip().lower()] = value.strip().strip("\"'")
        return fields, "\n".join(lines[end + 1:]).strip()
    return {}, str(text or "").strip()


def parse(path: Path) -> Optional[Skill]:
    """Read a bounded UTF-8 skill with a description and a body."""
    path = Path(path)
    try:
        with path.open("rb") as handle:
            data = handle.read(MAX_SKILL_FILE_BYTES + 1)
        if len(data) > MAX_SKILL_FILE_BYTES:
            return None
        text = data.decode("utf-8")
    except (OSError, UnicodeDecodeError):
        return None
    fields, body = frontmatter(text)
    name = (fields.get("name") or path.parent.name).strip()
    description = fields.get("description", "").strip()
    if not name or not description or not body:
        return None
    return Skill(name=name, description=description, path=path, body=body)


def _skill_files(directory: Path) -> Iterator[Path]:
    """Visit named folders until a skill is found. Skip links inside the root."""
    try:
        entries = sorted(directory.iterdir())
    except OSError:
        return
    for entry in entries:
        if entry.name.startswith(".") or entry.is_symlink() or not entry.is_dir():
            continue
        skill_file = entry / "SKILL.md"
        if skill_file.is_symlink():
            continue
        if skill_file.is_file():
            yield skill_file
        else:
            yield from _skill_files(entry)


def discover(root: Optional[Path] = None) -> Dict[str, Skill]:
    """Load named skills from highest to lowest priority."""
    if root is not None:
        directories = (Path(root),)
    else:
        override = os.environ.get("FLUXIBRI_SKILLS_DIR", "").strip()
        user_dir = Path.home() / ".fluxibri" / "skills"
        directories = ((Path(override).expanduser(), user_dir, ROOT)
                       if override else (user_dir, ROOT))
    found: Dict[str, Skill] = {}
    for base in dict.fromkeys(directories):
        for path in _skill_files(base):
            skill = parse(path)
            if skill is not None:
                found.setdefault(skill.name, skill)
    return found


_WIKI = re.compile(r"\b(wiki|wissensbasis|wissensdatenbank|wissensspeicher)\b")
_DOSSIER = re.compile(rf"\b{ARTIFACT_TYPES}\b")


def choose(text: str, requirement=None, forced_tool: str = "") -> Tuple[str, ...]:
    """The skill names for one turn, most specific first, capped."""
    folded = fold_text(text)
    names = []
    if _WIKI.search(folded):
        names.append("llm-wiki")
    if requirement is not None and getattr(requirement, "tier", "small") == "large":
        request = intent_text(text)
        if _DOSSIER.search(request) and not prohibits_writes(request):
            names.append("dossier-note")
    if forced_tool in WEB_READ_TOOLS:
        names.append("household-research")
    return tuple(dict.fromkeys(names))[:MAX_SKILLS]


def for_turn(text: str, requirement=None, forced_tool: str = "",
             root: Optional[Path] = None) -> Loaded:
    """Load the selected skill bodies; missing skills are skipped, not fatal."""
    selected = choose(text, requirement, forced_tool)
    if not selected:
        return Loaded()
    catalog = discover(root)
    names = tuple(name for name in selected if name in catalog)
    return Loaded(names, "\n\n".join(catalog[name].body for name in names))
