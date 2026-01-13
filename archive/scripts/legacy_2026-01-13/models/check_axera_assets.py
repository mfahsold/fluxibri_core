#!/usr/bin/env python3
"""Validate Axera model asset folders before syncing them into PVCs."""
from __future__ import annotations

import argparse
import json
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Dict, Iterable, List, Sequence

COMPONENT_PATTERNS: Dict[str, Sequence[str]] = {
    "axmodel": ("*.axmodel",),
    "tokenizer": (
        "tokenizer.json",
        "tokenizer.model",
        "tokenizer_config.json",
        "*.tiktoken",
        "*.model",  # sentencepiece fallback
    ),
    "weights": ("*.bin", "*.safetensors", "*.bf16"),
    "lib": ("*.so",),
    "python_libs": ("*.whl", "requirements*.txt"),
}

OPTIONAL_COMPONENTS = {"lib", "python_libs", "weights"}


@dataclass
class ComponentReport:
    status: str
    files: List[Path]

    def summary(self) -> str:
        if self.status == "ok":
            return f"ok ({len(self.files)})"
        if self.status == "empty":
            return "empty"
        return "missing"


@dataclass
class ModelReport:
    name: str
    path: Path
    components: Dict[str, ComponentReport]

    @property
    def issues(self) -> List[str]:
        problems: List[str] = []
        for component, report in self.components.items():
            if report.status != "ok" and component not in OPTIONAL_COMPONENTS:
                problems.append(component)
        return problems


def find_repo_root(start: Path) -> Path:
    for candidate in [start] + list(start.parents):
        if (candidate / ".git").exists():
            return candidate
    return start


def collect_files(directory: Path, patterns: Iterable[str]) -> List[Path]:
    matches: List[Path] = []
    for pattern in patterns:
        matches.extend(directory.glob(pattern))
    return sorted(matches)


def evaluate_component(base_dir: Path, component: str) -> ComponentReport:
    component_dir = base_dir / component
    if not component_dir.exists():
        return ComponentReport(status="missing", files=[])
    files = collect_files(component_dir, COMPONENT_PATTERNS.get(component, ("*",)))
    if files:
        return ComponentReport(status="ok", files=files)
    return ComponentReport(status="empty", files=[])


def build_model_report(model_dir: Path) -> ModelReport:
    components: Dict[str, ComponentReport] = {}
    for component in COMPONENT_PATTERNS:
        components[component] = evaluate_component(model_dir, component)
    return ModelReport(name=model_dir.name, path=model_dir, components=components)


def format_table(reports: Sequence[ModelReport]) -> str:
    headers = ["model"] + list(COMPONENT_PATTERNS.keys())
    rows: List[List[str]] = []
    for report in reports:
        row = [report.name]
        for component in COMPONENT_PATTERNS:
            row.append(report.components[component].summary())
        rows.append(row)

    widths = [max(len(row[idx]) for row in [headers] + rows) for idx in range(len(headers))]

    def fmt(row: Sequence[str]) -> str:
        return " | ".join(cell.ljust(widths[idx]) for idx, cell in enumerate(row))

    lines = [fmt(headers), "-+-".join("-" * w for w in widths)]
    lines.extend(fmt(row) for row in rows)
    return "\n".join(lines)


def parse_args(argv: Sequence[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--axera-root",
        type=Path,
        help="Override the default models/axera directory",
    )
    parser.add_argument(
        "--models",
        nargs="*",
        help="Subset of model directories (default: all folders under models/axera)",
    )
    parser.add_argument(
        "--strict",
        action="store_true",
        help="Exit with non-zero status if required components are missing",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="Emit JSON instead of a table",
    )
    return parser.parse_args(argv)


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(argv or sys.argv[1:])
    repo_root = find_repo_root(Path.cwd())
    axera_root = args.axera_root or repo_root / "models" / "axera"

    if not axera_root.exists():
        print(f"Axera directory not found: {axera_root}", file=sys.stderr)
        return 2

    candidates = []
    if args.models:
        for name in args.models:
            path = axera_root / name
            if not path.exists():
                print(f"Skipping {name} (missing path: {path})", file=sys.stderr)
                continue
            candidates.append(path)
    else:
        candidates = [p for p in axera_root.iterdir() if p.is_dir()]

    if not candidates:
        print("No Axera model directories found", file=sys.stderr)
        return 2

    reports = [build_model_report(path) for path in sorted(candidates)]

    if args.json:
        payload = [
            {
                "model": report.name,
                "components": {
                    comp: {
                        "status": report.components[comp].status,
                        "files": [str(f) for f in report.components[comp].files],
                    }
                    for comp in COMPONENT_PATTERNS
                },
            }
            for report in reports
        ]
        json.dump(payload, sys.stdout, indent=2)
        print()
    else:
        print(format_table(reports))
        total_issues = sum(len(report.issues) for report in reports)
        if total_issues:
            print(f"\nDetected {total_issues} missing required component(s).")

    if args.strict and any(report.issues for report in reports):
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
