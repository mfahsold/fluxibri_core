#!/usr/bin/env python3
"""Data-driven model selection matrix & Powergate alias exporter.

    python3 scripts/select_models.py /tmp/eval_*.json
    python3 scripts/select_models.py /tmp/eval_*.json --channels http://127.0.0.1:8091/channels
    python3 scripts/select_models.py /tmp/eval_*.json --emit-pools
    python3 scripts/select_models.py /tmp/eval_*.json --json

Reads benchmark JSON reports (``official_ai_eval`` schema), optionally enriches
route metadata (``draw_w``, ``context_window``, ``max_inflight``, ``text_only``)
from a live Powergate ``/channels`` endpoint, and computes:

- Empirical Bayes shrunk pass rates & Wilson 95% lower confidence bounds
- Actual energy per request (Wh = draw_w * latency_p50_s / 3600)
- Exact 3D Pareto frontier (quality ↑, latency ↓, energy_wh ↓)
- Deterministic Beta posterior win probabilities P(best)
- Sample-size guidance (required paired n per model for 80% power)
- Ready-to-apply ``MODEL_POOLS_JSON.aliases`` ordered by ``quality_rank``
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys
from typing import Any, Dict, List, Mapping, Set, Tuple

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.config import AUTO_TEXT_MODEL  # noqa: E402
from fluxibri.gate_http import fetch_channels  # noqa: E402
from fluxibri.model_selector import (  # noqa: E402
    DEFAULT_PROFILES,
    ModelEvidence,
    emit_pool_aliases,
    evidence_from_eval_report,
    rank_models,
    summarize_profile,
)
from fluxibri.task_profile import SMALL_ROUTE  # noqa: E402

_BASE_POOL_ROUTES = frozenset({
    AUTO_TEXT_MODEL, SMALL_ROUTE, "swarm", "fleet", "auto", "small", "large",
})


def _fetch_channels(url: str) -> Tuple[Dict[str, Mapping[str, Any]], Set[str]]:
    base = str(url or "").strip().rstrip("/")
    if base.endswith("/channels"):
        base = base[:-len("/channels")]
    data = fetch_channels(base, timeout=5.0)
    out: Dict[str, Mapping[str, Any]] = {}
    for ch in data.get("channels") or []:
        if isinstance(ch, Mapping) and ch.get("name"):
            out[str(ch["name"])] = ch
    aliases = {
        str(name).strip()
        for name in (data.get("aliases") or ())
        if isinstance(name, str) and name.strip()
    }
    return out, aliases


def _channel_meta(route: str, channels: Mapping[str, Mapping[str, Any]]) -> Dict[str, Any]:
    ch_name = route.split(":", 1)[0] if ":" in route else ""
    ch = channels.get(ch_name) or {}
    return {
        "draw_w": float(ch.get("draw_w") or 0.0),
        "context_window": int(ch.get("context_window") or 0),
        "max_inflight": int(ch.get("max_inflight") or 1),
        "text_only": bool(ch.get("text_only")),
        "supports_vision": ch.get("capability") == "vision",
    }


def _load_candidates(paths: List[Path], channels: Mapping[str, Mapping[str, Any]],
                     include_pools: bool, *,
                     pool_routes: Set[str] | None = None) -> List[ModelEvidence]:
    excluded_pools = _BASE_POOL_ROUTES | (pool_routes or set())
    candidates: List[ModelEvidence] = []
    for path in paths:
        report = json.loads(path.read_text(encoding="utf-8"))
        route = str(report.get("model") or "").strip()
        if not include_pools and route in excluded_pools:
            continue
        meta = _channel_meta(route, channels)
        candidates.append(evidence_from_eval_report(report, route=route, **meta))
    return candidates


def _render_text(summaries: List[Dict[str, Any]]) -> str:
    lines: List[str] = []
    for summary in summaries:
        w = summary["weights"]
        n_est = summary.get("est_n_per_model_for_power_80")
        n_text = f" · n≈{n_est}/model for 80% power" if n_est else ""
        lines.append(
            f"\n### {summary['profile']} — {summary['description']} "
            f"(wQ={w['quality']:.2f}, wL={w['latency']:.2f}, wE={w['energy']:.2f} "
            f"| {summary['confidence']}{n_text})"
        )
        lines.append(
            f"  {'#':>2}  {'Route':<34} {'k/n':>5} {'p_EB':>6} {'LCB95':>6} "
            f"{'p50ms':>7} {'Wh/req':>8} {'U':>6} {'P(win)':>7} {'P?':>3} {'Safe':>5}"
        )
        for row in summary["ranked"]:
            safe = "ok" if row["safety_passed"] is True else ("FAIL" if row["safety_passed"] is False else "-")
            pareto = "*" if row["pareto_optimal"] else ""
            lines.append(
                f"  {row['quality_rank']:>2}  {row['route']:<34} "
                f"{row['passed']}/{row['total']:<3} "
                f"{row['eb_rate']*100:5.1f}% {row['wilson_lcb']*100:5.1f}% "
                f"{row['latency_p50_ms']:7.0f} {row['energy_wh_per_req']:8.4f} "
                f"{row['utility']:+6.3f} {row['win_prob']*100:6.1f}% {pareto:>3} {safe:>5}"
            )
        for row in summary["excluded"]:
            lines.append(f"  --  {row['route']:<34} excluded: {row['excluded_reason']}")
    return "\n".join(lines).lstrip("\n")


def main(argv: List[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reports", nargs="+", type=Path, help="Eval JSON report files")
    parser.add_argument("--channels", default="", help="Optional Powergate /channels URL")
    parser.add_argument("--profile", action="append", default=[],
                        help="Filter to specific task profile(s)")
    parser.add_argument("--include-pools", action="store_true",
                        help="Include pool routes like swarm/fleet in ranking")
    parser.add_argument("--emit-pools", action="store_true",
                        help="Print MODEL_POOLS_JSON.aliases JSON only")
    parser.add_argument("--json", action="store_true", help="Print full JSON report")
    args = parser.parse_args(argv)

    channels, aliases = _fetch_channels(args.channels) if args.channels else ({}, set())
    candidates = _load_candidates(
        args.reports, channels, include_pools=args.include_pools, pool_routes=aliases,
    )
    if not candidates:
        print("No eligible evaluation reports found.", file=sys.stderr)
        return 1

    wanted = set(args.profile)
    profiles = [p for p in DEFAULT_PROFILES if not wanted or p.name in wanted]
    if not profiles:
        print(f"No matching profiles for {sorted(wanted)}.", file=sys.stderr)
        return 2

    if args.emit_pools:
        print(json.dumps(emit_pool_aliases(candidates, profiles), indent=2))
        return 0

    summaries = [summarize_profile(p, *rank_models(candidates, p)) for p in profiles]
    if args.json:
        print(json.dumps({"schema": 1, "profiles": summaries}, indent=2))
    else:
        print(_render_text(summaries))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
