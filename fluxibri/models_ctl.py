"""Model inventory, live benchmarking, routing updates, and safe local Mac swaps.

Powergate remains the sole admission and routing authority. This module is the
public facade and ``fluxibri models`` CLI entry point delegating to cohesive
internal modules:

- :mod:`fluxibri.models_common`: shared worker registry, paths, locks, and pool helpers;
- :mod:`fluxibri.models_inventory`: passive ``/power`` & ``/channels`` inventory and
  offline local pack verification/discovery;
- :mod:`fluxibri.models_bench`: standardized live benchmarks, grading, and JSONL rankings;
- :mod:`fluxibri.models_launchd`: safe ``powergate.env`` routing updates, loopback
  worker unloads, LaunchAgent plist rendering/swaps, and rollback.

Remote Linux worker weights and systemd units stay behind host deployment
scripts (``scripts/install_remote.sh``, ``scripts/promote_unsloth_artifact.py``).
"""

from __future__ import annotations

import argparse
import json
import sys
from typing import Any, List, Mapping, Optional, Sequence

from . import gate_config
from .models_bench import (
    _COLD_START_BUDGET_S,
    _DEFAULT_TRIAL_TIMEOUT_S,
    _TOOLS_BY_NAME,
    _VISION_COLORS,
    _append_benchmark_jsonl,
    _benchmark_cases,
    _build_rankings_payload,
    _grade_case,
    _is_pool_alias_eligible,
    _percentile,
    _post_gate_chat,
    benchmark_history,
    color_tile_data_url,
    run_benchmark,
)
from .models_common import (
    ALLOWLISTED_UNLOAD_PORTS,
    GATE_LABEL,
    LEGACY_SERVICE_ALIASES,
    LOCAL_SERVICE_PORTS,
    PORT_TO_LOCAL_SERVICE,
    SWAPPABLE_WORKERS,
    TELEMETRY_SCHEMA,
    ModelsControlError,
    _atomic_write_text,
    _bare_model_name,
    _canonical_service_name,
    _env_with_values,
    _extract_enable_thinking,
    _find_channel_for_route,
    _find_worker_backup,
    _gate_env_backup_path,
    _gate_env_lock,
    _plist_backup_path,
    _resolve_worker_plist_and_label,
    _sanitize_pool_member_input,
    _serialize_pool_member,
    default_backup_dir,
    default_benchmarks_path,
    default_gate_env_path,
    default_hf_cache_dir,
    default_plist_dir,
)
from .models_inventory import (
    _GGUF_SPLIT_RE,
    _discover_remote_device_names,
    _discover_remote_port_devices,
    _is_gguf_file,
    _load_local_gate_env,
    _passive_loopback_running,
    _read_plist_worker_state,
    _resolve_hf_snapshot,
    _resolve_local_pack,
    collect_inventory,
    discover_local_packs,
    verify_pack_weights,
)
from .models_launchd import (
    _apply_channel_updates,
    _assert_gate_idle,
    _bootstrap_local_agent,
    _render_local_worker_plist,
    _restart_powergate,
    _update_gate_for_local_swap,
    _update_gate_for_local_swap_locked,
    rollback_target,
    save_and_apply_routing,
    swap_local_worker,
    unload_local_worker,
)
from .ui_strings import t

__all__ = [
    "ALLOWLISTED_UNLOAD_PORTS",
    "GATE_LABEL",
    "LEGACY_SERVICE_ALIASES",
    "LOCAL_SERVICE_PORTS",
    "ModelsControlError",
    "PORT_TO_LOCAL_SERVICE",
    "SWAPPABLE_WORKERS",
    "TELEMETRY_SCHEMA",
    "benchmark_history",
    "collect_inventory",
    "color_tile_data_url",
    "default_backup_dir",
    "default_benchmarks_path",
    "default_gate_env_path",
    "default_hf_cache_dir",
    "default_plist_dir",
    "discover_local_packs",
    "gate_config",
    "main",
    "render_benchmark_results",
    "render_inventory",
    "render_rankings",
    "rollback_target",
    "run_benchmark",
    "save_and_apply_routing",
    "swap_local_worker",
    "unload_local_worker",
    "verify_pack_weights",
]


# ---------------------------------------------------------------------------
# English CLI rendering & entry point (`fluxibri models ...`)
# ---------------------------------------------------------------------------


def render_inventory(inv: Mapping[str, Any]) -> str:
    lines = [inv.get("summary") or "Fluxibri Models"]
    tiers = inv.get("tiers") or {}
    prefs = inv.get("client_prefs") or {}
    lines.append(
        f"  Tiers:   small={tiers.get('small') or '-'} · large={tiers.get('large') or '-'} "
        f"· vision={tiers.get('vision') or '-'} · voice={tiers.get('voice') or '-'}"
    )
    lines.append(
        f"  Client:  ask={prefs.get('runtime_model') or 'agent'} · swarm={prefs.get('dossier_swarm_model') or 'swarm'}"
    )
    channels = inv.get("channels") or []
    if channels:
        lines.append("")
        lines.append("  Channels:")
        for ch in channels:
            state = "offline" if ch.get("circuit_open") else (
                "warm" if ch.get("backend_running") is True else (
                    "standby" if ch.get("on_demand") else "ready"
                )
            )
            models = ", ".join(ch.get("models") or []) or "-"
            think = ch.get("enable_thinking")
            think_tag = "think:off" if think is False else ("think:on" if think is True else "think:def")
            lat = f"{ch['latency_ms']:.0f}ms" if ch.get("latency_ms") is not None else "-"
            lines.append(
                f"    {ch['name']:<12} {ch['capability']:<7} {state:<8} {ch['draw_w']:>4.0f}W "
                f"ctx={ch.get('context_window') or 0:<6} {lat:<7} {think_tag:<9} {models}"
            )
    local_workers = inv.get("local_workers") or []
    if local_workers:
        lines.append("")
        lines.append("  Local Mac workers:")
        for w in local_workers:
            status = "running" if w.get("running") else ("standby" if w.get("installed") else "not installed")
            lines.append(
                f"    {w['service']:<10} :{w['port']} ({w['kind']}) [{status}] "
                f"pack={w.get('active_pack') or '-'} kv={w.get('max_kv_size')}"
            )
    local_packs = inv.get("local_packs") or []
    if local_packs:
        lines.append("")
        lines.append("  Verified offline local packs:")
        for p in local_packs:
            lines.append(f"    {p['kind']:<4} {p['size_gb']:>5.2f} GB  {p['id']}")
    return "\n".join(lines)


def render_benchmark_results(payload: Mapping[str, Any]) -> str:
    lines = [str(payload.get("summary") or "Benchmark results")]
    rows = payload.get("results") or []
    if rows:
        lines.append(
            f"  {'Route':<32} {'Mode':<12} {'Pass':>6} {'tok/s':>7} {'TTFT':>7} "
            f"{'p50ms':>7} {'Cold':>7} {'Wh/req':>8} {'Status'}"
        )
        for r in rows:
            pass_str = f"{r['passed']}/{r['total']}" if r.get("total") else "-"
            lines.append(
                f"  {r['route']:<32} {r['thinking_mode']:<12} {pass_str:>6} "
                f"{r['decode_tok_s']:7.1f} {r['ttft_ms_p50']:7.0f} "
                f"{r['lat_p50_ms']:7.0f} {r['cold_start_ms']:7.0f} "
                f"{r['energy_wh_per_req']:8.5f} {r['status']}"
                + (f" ({r['error']})" if r.get("error") else "")
            )
    return "\n".join(lines)


def render_rankings(rankings: Mapping[str, Sequence[Mapping[str, Any]]], profile_filter: str = "") -> str:
    if not rankings:
        return "No ranked benchmark candidates available yet."
    lines: List[str] = []
    for pname, rows in rankings.items():
        if profile_filter and pname != profile_filter:
            continue
        lines.append(f"\n[{pname}]")
        lines.append(
            f"  {'#':>2}  {'Route':<32} {'Pass':>6} {'EB%':>6} {'LCB95':>6} "
            f"{'tok/s':>7} {'p50ms':>7} {'Wh/req':>8} {'P?':>2} {'P(win)':>7}"
        )
        for idx, r in enumerate(rows):
            pareto = "*" if r.get("pareto") else ""
            lines.append(
                f"  {idx:>2}  {r['route']:<32} {r['pass_rate']*100:5.1f}% "
                f"{r['eb_score']*100:5.1f}% {r['lcb95']*100:5.1f}% "
                f"{r['decode_tok_s']:7.1f} {r['lat_p50_ms']:7.0f} "
                f"{r['wh_per_req']:8.5f} {pareto:>2} {r['win_prob']*100:6.1f}%"
            )
    return "\n".join(lines).lstrip("\n") or f"No rankings for profile {profile_filter!r}."


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="fluxibri models", description=t("models.help"))
    sub = parser.add_subparsers(dest="action")
    swappable_choices = (*SWAPPABLE_WORKERS, *LEGACY_SERVICE_ALIASES)

    p_list = sub.add_parser("list", help="Show passive channels, tiers, and offline local packs")
    p_list.add_argument("--url", default=None)
    p_list.add_argument("--json", action="store_true")

    p_bench = sub.add_parser("bench", help="Run standardized live benchmarks through Powergate")
    p_bench.add_argument("--route", action="append", required=True, help="channel:model route (repeatable)")
    p_bench.add_argument("--profile", choices=("quick", "standard", "vision"), default="quick")
    p_bench.add_argument("--compare-thinking", action="store_true")
    p_bench.add_argument("--url", default=None)
    p_bench.add_argument("--json", action="store_true")

    p_rank = sub.add_parser("rank", help="Show statistical rankings from recorded benchmarks")
    p_rank.add_argument("--profile", default="")
    p_rank.add_argument("--emit-pools", action="store_true")
    p_rank.add_argument("--limit", type=int, default=50)
    p_rank.add_argument("--url", default=None)
    p_rank.add_argument("--json", action="store_true")

    p_route = sub.add_parser("route", help="Update Powergate tiers or client default routes")
    p_route.add_argument("--small", default=None)
    p_route.add_argument("--large", default=None)
    p_route.add_argument("--vision", default=None)
    p_route.add_argument("--voice", default=None)
    p_route.add_argument("--ask-model", default=None)
    p_route.add_argument("--swarm-model", default=None)
    p_route.add_argument("--apply", action="store_true", help="Restart Powergate after validating & saving")
    p_route.add_argument("--url", default=None)
    p_route.add_argument("--json", action="store_true")

    p_swap = sub.add_parser("swap", help="Swap an offline local Mac worker pack")
    p_swap.add_argument("service", choices=swappable_choices)
    p_swap.add_argument("pack_id", help="Verified local pack ID (models/... or cached org/repo)")
    p_swap.add_argument("--alias", default="")
    p_swap.add_argument("--max-kv-size", type=int, default=None)
    p_swap.add_argument("--update-gate", action="store_true")
    p_swap.add_argument("--confirm", action="store_true", help="Confirm local drain, swap, and restart")
    p_swap.add_argument("--url", default=None)
    p_swap.add_argument("--json", action="store_true")

    p_unload = sub.add_parser("unload", help="Unload an idle local Mac worker on loopback")
    p_unload.add_argument("service", choices=tuple(sorted((*LOCAL_SERVICE_PORTS, *LEGACY_SERVICE_ALIASES))))
    p_unload.add_argument("--url", default=None)
    p_unload.add_argument("--json", action="store_true")

    p_rb = sub.add_parser("rollback", help="Restore a previous powergate.env or local worker backup")
    p_rb.add_argument("target", choices=("gate", *swappable_choices))
    p_rb.add_argument("--confirm", action="store_true")
    p_rb.add_argument("--url", default=None)
    p_rb.add_argument("--json", action="store_true")
    return parser


def main(argv: Optional[Sequence[str]] = None) -> int:
    parser = _build_parser()
    args = parser.parse_args(argv)
    action = args.action or "list"
    try:
        if action == "list":
            inv = collect_inventory(gate_url=getattr(args, "url", None))
            print(json.dumps(inv, ensure_ascii=False, indent=2) if getattr(args, "json", False) else render_inventory(inv))
            return 0
        if action == "bench":
            def on_progress(text: str, done: int, total: int) -> None:
                if not args.json:
                    print(f"[{done}/{total}] {text}", file=sys.stderr, flush=True)
            res = run_benchmark(
                args.route,
                profile=args.profile,
                compare_thinking=args.compare_thinking,
                gate_url=args.url,
                progress_cb=on_progress,
            )
            print(json.dumps(res, ensure_ascii=False, indent=2) if args.json else render_benchmark_results(res))
            return 0 if all(r["status"] == "ok" for r in res["results"]) else 1
        if action == "rank":
            hist = benchmark_history(gate_url=args.url, limit=args.limit)
            if args.emit_pools:
                print(json.dumps(hist["proposed_aliases"], ensure_ascii=False, indent=2))
            elif args.json:
                print(json.dumps(hist, ensure_ascii=False, indent=2))
            else:
                print(render_rankings(hist["rankings"], profile_filter=args.profile))
            return 0
        if action == "route":
            tiers = {k: v for k, v in (
                ("small", args.small),
                ("large", args.large),
                ("vision", args.vision),
                ("voice", args.voice),
            ) if v is not None}
            prefs = {k: v for k, v in (
                ("runtime_model", args.ask_model),
                ("dossier_swarm_model", args.swarm_model),
            ) if v is not None}
            if not tiers and not prefs:
                parser.error("Provide at least one tier or client preference to update.")
            res = save_and_apply_routing(
                tiers=tiers or None,
                client_prefs=prefs or None,
                apply=bool(args.apply),
                gate_url=args.url,
            )
            print(json.dumps(res, ensure_ascii=False, indent=2) if args.json else (res["warning"] or "Routing updated."))
            return 0 if res["ok"] else 1
        if action == "swap":
            res = swap_local_worker(
                service=args.service,
                pack_id=args.pack_id,
                alias=args.alias,
                max_kv_size=args.max_kv_size,
                update_gate_routing=args.update_gate,
                confirm=args.confirm,
                gate_url=args.url,
            )
            print(json.dumps(res, ensure_ascii=False, indent=2) if args.json else res["detail"])
            return 0 if res["ok"] else 1
        if action == "unload":
            res = unload_local_worker(service=args.service, gate_url=args.url)
            print(json.dumps(res, ensure_ascii=False, indent=2) if args.json else res["detail"])
            return 0 if res["ok"] else 1
        if action == "rollback":
            res = rollback_target(target=args.target, confirm=args.confirm, gate_url=args.url)
            print(json.dumps(res, ensure_ascii=False, indent=2) if args.json else res["detail"])
            return 0 if res["ok"] else 1
    except ModelsControlError as error:
        print(f"fluxibri models [{error.code}]: {error.message}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
