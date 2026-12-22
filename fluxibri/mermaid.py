"""Mermaid diagram helpers for dossier and report generation.

Generates Mermaid diagram source from structured data so that dossiers
can include visual comparisons, timelines and flowcharts.
"""

from __future__ import annotations

from typing import Any, Mapping, Optional, Sequence


def flowchart(title: str, steps: Sequence[str], *, direction: str = "TD") -> str:
    """Generate a Mermaid flowchart from a list of steps."""
    lines = [f"graph {direction}"]
    for i, step in enumerate(steps, 1):
        safe = step.replace('"', "'").replace("\n", " ")
        lines.append(f'    S{i}["{safe}"]')
    for i in range(1, len(steps)):
        lines.append(f"    S{i} --> S{i + 1}")
    return "\n".join(lines)


def comparison_table(headers: Sequence[str], rows: Sequence[Sequence[str]]) -> str:
    """Generate a Markdown comparison table."""
    if not headers or not rows:
        return ""
    lines = ["| " + " | ".join(headers) + " |"]
    lines.append("| " + " | ".join("---" for _ in headers) + " |")
    for row in rows:
        lines.append("| " + " | ".join(str(cell) for cell in row) + " |")
    return "\n".join(lines)


def timeline(title: str, events: Sequence[tuple[str, str]]) -> str:
    """Generate a Mermaid timeline diagram."""
    lines = ["timeline"]
    lines.append(f"    title {title}")
    for date, event in events:
        safe = event.replace('"', "'")
        lines.append(f"    {date} : {safe}")
    return "\n".join(lines)


def mindmap(title: str, branches: Mapping[str, Sequence[str]]) -> str:
    """Generate a Mermaid mindmap."""
    lines = ["mindmap"]
    lines.append(f"  root(({title}))")
    for branch, leaves in branches.items():
        lines.append(f"    {branch}")
        for leaf in leaves:
            lines.append(f"      {leaf}")
    return "\n".join(lines)


def gantt(title: str, tasks: Sequence[tuple[str, str, str]]) -> str:
    """Generate a Mermaid gantt chart. tasks: (name, start, end)."""
    lines = ["gantt"]
    lines.append(f"    title {title}")
    lines.append("    dateFormat YYYY-MM-DD")
    for name, start, end in tasks:
        safe = name.replace('"', "'")
        lines.append(f"    {safe} : {start}, {end}")
    return "\n".join(lines)


def render_mermaid_block(diagram: str, *, title: Optional[str] = None) -> str:
    """Wrap a Mermaid diagram in a fenced code block."""
    lines = ["```mermaid"]
    if title:
        lines.append(f"%% {title}")
    lines.append(diagram)
    lines.append("```")
    return "\n".join(lines)
