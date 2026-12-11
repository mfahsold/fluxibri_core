"""Agent Skills for Fluxibri: one format, two loaders.

OpenCode (the developer harness) advertises ``.agents/skills`` and lets the
model call the skill tool. The household chain exposes no file reader to the
model - only Fluxibri tools - so it cannot load a skill itself. This module is
the harness side: discover the repository's skills, parse the standard
frontmatter, and choose the relevant bodies per turn. The model never decides
to load one; the same routing that decides tools decides skills.

``.agents/skills`` is the shared contract: both harnesses discover it, so a
skill is written once.
"""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
import re
from typing import Dict, Iterator, Optional, Tuple

from .search_core import fold_text
from .task_profile import intent_text, prohibits_writes
from .work_checkpoint import ARTIFACT_TYPES

ROOT = Path(__file__).resolve().parents[1] / ".agents" / "skills"
# Two is a context budget, not a law: the smallest voice turn still fits.
MAX_SKILLS = 2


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
    """One SKILL.md, or None when it is unreadable or has no description."""
    path = Path(path)
    try:
        text = path.read_text(encoding="utf-8")
    except OSError:
        return None
    fields, body = frontmatter(text)
    name = (fields.get("name") or path.parent.name).strip()
    description = fields.get("description", "").strip()
    if not name or not description:
        return None
    return Skill(name=name, description=description, path=path, body=body)


def _skill_files(directory: Path) -> Iterator[Path]:
    """Spec discovery: a directory with SKILL.md is one skill, no recursion."""
    for entry in sorted(directory.iterdir()):
        if not entry.is_dir() or entry.name.startswith("."):
            continue
        if (entry / "SKILL.md").is_file():
            yield entry / "SKILL.md"
        else:
            yield from _skill_files(entry)


def discover(root: Optional[Path] = None) -> Dict[str, Skill]:
    base = Path(root or ROOT)
    found: Dict[str, Skill] = {}
    if not base.is_dir():
        return found
    for path in _skill_files(base):
        skill = parse(path)
        if skill is not None and skill.name not in found:
            found[skill.name] = skill
    return found


_WIKI = re.compile(r"\b(wiki|wissensbasis|wissensdatenbank|wissensspeicher)\b")
_DOSSIER = re.compile(rf"\b{ARTIFACT_TYPES}\b")
_RESEARCH = re.compile(
    r"\b(such\w*|recherch\w*|nachschau\w*|aktuell\w*|neuigkeit\w*|"
    r"nachricht\w*|wetter\w*|oeffnungszeit\w*|veranstaltung\w*|preis\w*)\b")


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
    if forced_tool in ("web_search", "web_fetch") or _RESEARCH.search(folded):
        names.append("household-research")
    return tuple(dict.fromkeys(names))[:MAX_SKILLS]


def for_turn(text: str, requirement=None, forced_tool: str = "",
             root: Optional[Path] = None) -> Loaded:
    """Load the selected skill bodies; missing skills are skipped, not fatal."""
    catalog = discover(root)
    names = tuple(name for name in choose(text, requirement, forced_tool)
                  if name in catalog)
    return Loaded(names, "\n\n".join(catalog[name].body for name in names))
