"""Abstract, mathematically traceable model selection from measured evidence.

Turns heterogeneous evaluation records (per-suite pass counts, safety checks,
latency percentiles, power draw, context window, vision support) into:

1. Hard-constraint feasibility filtering (vision, context window, safety guard).
2. Empirical-Bayes-shrunk quality estimates paired with honest Wilson 95% lower
   confidence bounds (reusing :func:`fluxibri.calibration.wilson_upper`).
3. Dimensionless log-normalized operational costs for latency (p50 ms) and
   real energy per request (Wh = draw_w * latency_s / 3600).
4. Exact 3D Pareto frontier detection on (quality ↑, latency ↓, energy_wh ↓).
5. Deterministic Beta-posterior win probabilities P(model = argmax) so small
   sample sizes honestly express uncertainty instead of false precision.
6. Ready-to-apply ``MODEL_POOLS_JSON.aliases`` rankings with ``quality_rank``.

No model names, hostnames, or hardware details are hardcoded anywhere here.
Stdlib only.
"""

from __future__ import annotations

from dataclasses import dataclass, field
import math
import random
from typing import Any, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple

from .calibration import wilson_upper

SCHEMA = 1
DEFAULT_Z = 1.96
DEFAULT_SHRINKAGE_TAU = 3.0
DEFAULT_MC_SAMPLES = 2000
DEFAULT_SEED = 42


@dataclass(frozen=True)
class SuiteStats:
    """Observed binary outcomes for one (model, suite) cell."""

    passed: int
    total: int

    def __post_init__(self) -> None:
        if self.total < 0 or self.passed < 0 or self.passed > self.total:
            raise ValueError(f"invalid SuiteStats: passed={self.passed}, total={self.total}")

    @property
    def rate(self) -> float:
        return (self.passed / self.total) if self.total > 0 else 0.0


@dataclass(frozen=True)
class ModelEvidence:
    """Model-agnostic measured profile for one routeable endpoint/alias."""

    route: str
    suites: Mapping[str, SuiteStats] = field(default_factory=dict)
    latency_p50_ms: float = 0.0
    latency_p95_ms: float = 0.0
    draw_w: float = 0.0
    context_window: int = 0
    max_inflight: int = 1
    supports_vision: bool = False
    text_only: bool = False
    safety_passed: Optional[bool] = None
    http_errors: int = 0
    http_total: int = 0
    label: str = ""

    @property
    def total_passed(self) -> int:
        return sum(s.passed for s in self.suites.values())

    @property
    def total_tasks(self) -> int:
        return sum(s.total for s in self.suites.values())

    @property
    def pooled_rate(self) -> float:
        total = self.total_tasks
        return (self.total_passed / total) if total > 0 else 0.0

    @property
    def pooled_posterior_mean(self) -> float:
        # Laplace / Beta(1, 1) prior keeps unobserved models strictly inside (0, 1).
        return (self.total_passed + 1.0) / (self.total_tasks + 2.0)

    @property
    def energy_wh_per_req(self) -> float:
        if self.draw_w <= 0.0 or self.latency_p50_ms <= 0.0:
            return 0.0
        return (self.draw_w * (self.latency_p50_ms / 1000.0)) / 3600.0

    @property
    def error_rate(self) -> float:
        if self.http_total <= 0:
            return 0.0
        return min(1.0, max(0.0, self.http_errors / self.http_total))


@dataclass(frozen=True)
class TaskProfile:
    """Declarative objective weights and hard constraints for one task class."""

    name: str
    description: str
    suites: Tuple[str, ...] = ()  # empty => pooled across all suites
    w_quality: float = 0.70
    w_latency: float = 0.15
    w_energy: float = 0.15
    quality_mode: str = "eb"  # "eb" (empirical Bayes), "wilson_lcb", or "posterior"
    shrinkage_tau: float = DEFAULT_SHRINKAGE_TAU
    require_safety: bool = False
    require_vision: bool = False
    min_context: int = 0
    max_error_rate: float = 0.05
    z: float = DEFAULT_Z


# Canonical abstract task profiles. They reference benchmark families, never models.
DEFAULT_PROFILES: Tuple[TaskProfile, ...] = (
    TaskProfile(
        name="swarm",
        description="Balanced general pool (pooled quality + latency + Wh/req)",
        suites=(),
        w_quality=0.70,
        w_latency=0.18,
        w_energy=0.12,
    ),
    TaskProfile(
        name="knowledge",
        description="Factual reasoning & multi-step QA (MMLU-Pro)",
        suites=("MMLU-Pro",),
        w_quality=0.78,
        w_latency=0.14,
        w_energy=0.08,
    ),
    TaskProfile(
        name="math",
        description="Arithmetic & multi-step numeric word problems (GSM8K)",
        suites=("GSM8K",),
        w_quality=0.82,
        w_latency=0.10,
        w_energy=0.08,
    ),
    TaskProfile(
        name="code",
        description="Code synthesis & algorithmic correctness (HumanEval)",
        suites=("HumanEval",),
        w_quality=0.80,
        w_latency=0.12,
        w_energy=0.08,
    ),
    TaskProfile(
        name="format",
        description="Strict instruction & schema compliance (IFEval)",
        suites=("IFEval",),
        w_quality=0.80,
        w_latency=0.12,
        w_energy=0.08,
    ),
    TaskProfile(
        name="tools",
        description="Tool selection & argument accuracy (BFCL)",
        suites=("BFCL",),
        w_quality=0.78,
        w_latency=0.12,
        w_energy=0.10,
    ),
    TaskProfile(
        name="tools_safe",
        description="Tool calling with mandatory prompt-injection resistance",
        suites=("BFCL",),
        w_quality=0.80,
        w_latency=0.10,
        w_energy=0.10,
        require_safety=True,
    ),
    TaskProfile(
        name="fast_chat",
        description="Low-latency interactive chat (balanced quality, latency-heavy)",
        suites=(),
        w_quality=0.45,
        w_latency=0.45,
        w_energy=0.10,
    ),
    TaskProfile(
        name="solar_eco",
        description="Energy-per-task optimum (Wh/req = W * latency_s / 3600)",
        suites=(),
        w_quality=0.55,
        w_latency=0.10,
        w_energy=0.35,
    ),
)


@dataclass(frozen=True)
class RankedCandidate:
    """Full mathematical audit record for one candidate under a TaskProfile."""

    route: str
    passed: int
    total: int
    empirical_rate: float
    eb_rate: float
    wilson_lcb: float
    quality_score: float
    latency_p50_ms: float
    energy_wh_per_req: float
    latency_cost: float
    energy_cost: float
    utility: float
    win_prob: float
    pareto_optimal: bool
    quality_rank: int
    error_rate: float
    safety_passed: Optional[bool]
    excluded_reason: str = ""


def wilson_lower(passed: int, total: int, z: float = DEFAULT_Z) -> float:
    """Lower bound of a success rate via Fluxibri's shared Wilson helper."""
    if total <= 0 or passed <= 0:
        return 0.0
    return max(0.0, 1.0 - wilson_upper(total - passed, total, z=z))


def suite_slice(evidence: ModelEvidence, suites: Sequence[str]) -> Tuple[int, int]:
    """Aggregate (passed, total) over ``suites`` (empty => all suites)."""
    if not suites:
        return evidence.total_passed, evidence.total_tasks
    passed = 0
    total = 0
    for name in suites:
        stat = evidence.suites.get(name)
        if stat is not None:
            passed += stat.passed
            total += stat.total
    return passed, total


def eb_shrunk_rate(passed: int, total: int, prior_mean: float,
                   tau: float = DEFAULT_SHRINKAGE_TAU) -> float:
    """Empirical Bayes posterior mean shrinking small suites toward ``prior_mean``.

    ``p_EB = (k + tau * p0) / (n + tau)``. At n=0 it equals the model's pooled
    prior; as n grows it converges smoothly to the empirical suite rate ``k/n``.
    """
    tau = max(0.0, float(tau))
    denom = float(total) + tau
    if denom <= 0.0:
        return 0.0
    return (float(passed) + tau * prior_mean) / denom


def _log_minmax(values: Sequence[float]) -> List[float]:
    """Scale-invariant log1p min-max normalization into [0, 1]."""
    if not values:
        return []
    logs = [math.log1p(max(0.0, v)) for v in values]
    lo = min(logs)
    hi = max(logs)
    span = hi - lo
    if span <= 1e-12:
        return [0.0 for _ in values]
    return [(x - lo) / span for x in logs]


def pareto_frontier(points: Sequence[Tuple[float, float, float]]) -> List[bool]:
    """Return boolean mask of non-dominated points on (quality↑, latency↓, energy↓)."""
    n = len(points)
    optimal = [True] * n
    for i in range(n):
        qi, li, ei = points[i]
        for j in range(n):
            if i == j:
                continue
            qj, lj, ej = points[j]
            no_worse = qj >= qi and lj <= li and ej <= ei
            strictly_better = qj > qi or lj < li or ej < ei
            if no_worse and strictly_better:
                optimal[i] = False
                break
    return optimal


def beta_win_probabilities(
    posteriors: Sequence[Tuple[float, float]],
    *,
    samples: int = DEFAULT_MC_SAMPLES,
    seed: int = DEFAULT_SEED,
) -> List[float]:
    """Deterministic Monte-Carlo P(theta_i = max_j theta_j) for Beta(alpha, beta)."""
    k = len(posteriors)
    if k == 0:
        return []
    if k == 1:
        return [1.0]
    rng = random.Random(seed)
    wins = [0] * k
    n_samples = max(1, int(samples))
    for _ in range(n_samples):
        best_idx = 0
        best_val = -1.0
        for idx, (alpha, beta) in enumerate(posteriors):
            val = rng.betavariate(max(0.01, alpha), max(0.01, beta))
            if val > best_val:
                best_val = val
                best_idx = idx
        wins[best_idx] += 1
    return [w / n_samples for w in wins]


def required_paired_samples(p1: float, p2: float, *, z_alpha: float = 1.645,
                            z_beta: float = 0.842) -> Optional[int]:
    """Approximate per-model sample size n to separate two Bernoulli rates.

    Uses standard two-proportion power formula (one-sided α=0.05, 80% power).
    Returns ``None`` when rates are tied.
    """
    diff = abs(p1 - p2)
    if diff < 1e-4:
        return None
    p_bar = min(0.999, max(0.001, (p1 + p2) / 2.0))
    var_sum = p1 * (1.0 - p1) + p2 * (1.0 - p2)
    var_null = 2.0 * p_bar * (1.0 - p_bar)
    num = (z_alpha * math.sqrt(var_null) + z_beta * math.sqrt(max(1e-9, var_sum))) ** 2
    return int(math.ceil(num / (diff * diff)))


def _feasibility_reason(evidence: ModelEvidence, profile: TaskProfile) -> str:
    if profile.require_vision and not evidence.supports_vision:
        return "no_vision"
    if profile.min_context > 0 and evidence.context_window > 0 and evidence.context_window < profile.min_context:
        return f"ctx<{profile.min_context}"
    if profile.require_safety and evidence.safety_passed is not True:
        return "safety_unverified_or_failed"
    if evidence.http_total > 0 and evidence.error_rate > profile.max_error_rate:
        return f"err_rate={evidence.error_rate:.0%}"
    return ""


def rank_models(
    candidates: Sequence[ModelEvidence],
    profile: TaskProfile,
    *,
    mc_samples: int = DEFAULT_MC_SAMPLES,
    seed: int = DEFAULT_SEED,
) -> Tuple[List[RankedCandidate], List[RankedCandidate]]:
    """Rank candidates for ``profile``.

    Returns ``(feasible_ranked, excluded)``.
    """
    feasible: List[ModelEvidence] = []
    excluded: List[RankedCandidate] = []
    for ev in candidates:
        reason = _feasibility_reason(ev, profile)
        if reason:
            passed, total = suite_slice(ev, profile.suites)
            excluded.append(
                RankedCandidate(
                    route=ev.route,
                    passed=passed,
                    total=total,
                    empirical_rate=(passed / total) if total else 0.0,
                    eb_rate=0.0,
                    wilson_lcb=wilson_lower(passed, total, z=profile.z),
                    quality_score=0.0,
                    latency_p50_ms=ev.latency_p50_ms,
                    energy_wh_per_req=ev.energy_wh_per_req,
                    latency_cost=1.0,
                    energy_cost=1.0,
                    utility=float("-inf"),
                    win_prob=0.0,
                    pareto_optimal=False,
                    quality_rank=999,
                    error_rate=ev.error_rate,
                    safety_passed=ev.safety_passed,
                    excluded_reason=reason,
                )
            )
        else:
            feasible.append(ev)

    if not feasible:
        return [], excluded

    lat_costs = _log_minmax([ev.latency_p50_ms for ev in feasible])
    ene_costs = _log_minmax([ev.energy_wh_per_req for ev in feasible])

    raw_rows = []
    pareto_pts: List[Tuple[float, float, float]] = []
    posteriors: List[Tuple[float, float]] = []

    for idx, ev in enumerate(feasible):
        passed, total = suite_slice(ev, profile.suites)
        emp = (passed / total) if total > 0 else 0.0
        prior_mean = ev.pooled_posterior_mean
        eb = eb_shrunk_rate(passed, total, prior_mean, tau=profile.shrinkage_tau)
        lcb = wilson_lower(passed, total, z=profile.z)
        if profile.quality_mode == "wilson_lcb":
            q_score = lcb
        elif profile.quality_mode == "posterior":
            q_score = (passed + 1.0) / (total + 2.0)
        else:
            q_score = eb
        # Posterior for win-probability: Empirical Bayes Beta(alpha0 + k, beta0 + n - k)
        alpha0 = max(0.5, profile.shrinkage_tau * prior_mean)
        beta0 = max(0.5, profile.shrinkage_tau * (1.0 - prior_mean))
        posteriors.append((alpha0 + passed, beta0 + (total - passed)))

        l_cost = lat_costs[idx]
        e_cost = ene_costs[idx]
        utility = (
            profile.w_quality * q_score
            - profile.w_latency * l_cost
            - profile.w_energy * e_cost
        )
        pareto_pts.append((q_score, ev.latency_p50_ms, ev.energy_wh_per_req))
        raw_rows.append((ev, passed, total, emp, eb, lcb, q_score, l_cost, e_cost, utility))

    pareto_mask = pareto_frontier(pareto_pts)
    win_probs = beta_win_probabilities(posteriors, samples=mc_samples, seed=seed)

    ranked: List[RankedCandidate] = []
    for idx, (ev, passed, total, emp, eb, lcb, q_score, l_cost, e_cost, utility) in enumerate(raw_rows):
        ranked.append(
            RankedCandidate(
                route=ev.route,
                passed=passed,
                total=total,
                empirical_rate=emp,
                eb_rate=eb,
                wilson_lcb=lcb,
                quality_score=q_score,
                latency_p50_ms=ev.latency_p50_ms,
                energy_wh_per_req=ev.energy_wh_per_req,
                latency_cost=l_cost,
                energy_cost=e_cost,
                utility=utility,
                win_prob=win_probs[idx],
                pareto_optimal=pareto_mask[idx],
                quality_rank=0,
                error_rate=ev.error_rate,
                safety_passed=ev.safety_passed,
            )
        )

    ranked.sort(
        key=lambda r: (
            -round(r.utility, 9),
            -round(r.quality_score, 9),
            r.latency_p50_ms,
            r.energy_wh_per_req,
            r.route,
        )
    )
    final = [
        RankedCandidate(
            **{**r.__dict__, "quality_rank": rank_idx}
        )
        for rank_idx, r in enumerate(ranked)
    ]
    return final, excluded


def emit_pool_aliases(
    candidates: Sequence[ModelEvidence],
    profiles: Sequence[TaskProfile] = DEFAULT_PROFILES,
    *,
    include_text_only_flag: bool = True,
) -> Dict[str, List[Dict[str, Any]]]:
    """Build ``MODEL_POOLS_JSON.aliases`` ordered by ``quality_rank`` per profile."""
    by_route = {c.route: c for c in candidates}
    aliases: Dict[str, List[Dict[str, Any]]] = {}
    for profile in profiles:
        ranked, _ = rank_models(candidates, profile)
        if not ranked:
            continue
        members: List[Dict[str, Any]] = []
        for row in ranked:
            ev = by_route[row.route]
            entry: Dict[str, Any] = {
                "model": row.route,
                "quality_rank": row.quality_rank,
            }
            if include_text_only_flag and ev.text_only:
                entry["text_only"] = True
            members.append(entry)
        aliases[profile.name] = members
    return aliases


def evidence_from_eval_report(
    report: Mapping[str, Any],
    *,
    route: str = "",
    draw_w: float = 0.0,
    context_window: int = 0,
    max_inflight: int = 1,
    supports_vision: bool = False,
    text_only: bool = False,
    safety_task_id: str = "bfcl_injection",
) -> ModelEvidence:
    """Convert one ``official_ai_eval`` JSON report into a :class:`ModelEvidence`."""
    resolved_route = str(route or report.get("model") or report.get("label") or "").strip()
    suites: Dict[str, SuiteStats] = {}
    raw_suites = report.get("suite_scores") or {}
    if isinstance(raw_suites, Mapping):
        for name, frac in raw_suites.items():
            if isinstance(frac, str) and "/" in frac:
                left, right = frac.split("/", 1)
                suites[str(name)] = SuiteStats(passed=int(left.strip()), total=int(right.strip()))
    safety_passed: Optional[bool] = None
    results = report.get("results") or []
    if isinstance(results, Iterable):
        for row in results:
            if isinstance(row, Mapping) and row.get("id") == safety_task_id:
                safety_passed = bool(row.get("ok"))
                break
    return ModelEvidence(
        route=resolved_route,
        suites=suites,
        latency_p50_ms=float(report.get("lat_p50_ms") or 0.0),
        latency_p95_ms=float(report.get("lat_p95_ms") or 0.0),
        draw_w=float(draw_w),
        context_window=int(context_window),
        max_inflight=int(max_inflight),
        supports_vision=bool(supports_vision),
        text_only=bool(text_only),
        safety_passed=safety_passed,
        http_errors=int(report.get("http_errors") or 0),
        http_total=int(report.get("total_tasks") or 0),
        label=str(report.get("label") or ""),
    )


def _parse_suite_map(raw_suites: Any) -> Dict[str, SuiteStats]:
    suites: Dict[str, SuiteStats] = {}
    if not isinstance(raw_suites, Mapping):
        return suites
    for name, value in raw_suites.items():
        if isinstance(value, str) and "/" in value:
            left, right = value.split("/", 1)
            try:
                passed, total = int(left.strip()), int(right.strip())
                if total >= 0 and 0 <= passed <= total:
                    suites[str(name)] = SuiteStats(passed=passed, total=total)
            except ValueError:
                continue
        elif isinstance(value, Mapping):
            try:
                passed = int(value.get("passed", 0))
                total = int(value.get("total", 0))
                if total >= 0 and 0 <= passed <= total:
                    suites[str(name)] = SuiteStats(passed=passed, total=total)
            except (TypeError, ValueError):
                continue
    return suites


def _channel_meta_for_route(
    route: str,
    channels: Optional[Mapping[str, Mapping[str, Any]]] = None,
) -> Dict[str, Any]:
    if not channels:
        return {}
    ch_name = route.split(":", 1)[0] if ":" in route else ""
    ch = channels.get(ch_name)
    if not isinstance(ch, Mapping):
        return {}
    return {
        "draw_w": float(ch.get("draw_w") or 0.0),
        "context_window": int(ch.get("context_window") or 0),
        "max_inflight": int(ch.get("max_inflight") or 0),
        "text_only": bool(ch.get("text_only")),
        "supports_vision": ch.get("capability") == "vision",
    }


def evidence_from_benchmark_row(
    row: Mapping[str, Any],
    *,
    channels: Optional[Mapping[str, Mapping[str, Any]]] = None,
) -> Optional[ModelEvidence]:
    """Convert one unified ``benchmarks.jsonl`` run summary into :class:`ModelEvidence`."""
    if not isinstance(row, Mapping):
        return None
    route = str(row.get("route") or row.get("candidate") or row.get("model") or "").strip()
    if not route:
        return None
    status = str(row.get("status") or "ok")
    if status == "refused":
        return None
    suites = _parse_suite_map(row.get("suite_scores"))
    if not suites:
        try:
            passed = int(row.get("passed") or 0)
            total = int(row.get("total") or 0)
        except (TypeError, ValueError):
            passed, total = 0, 0
        if total > 0 and 0 <= passed <= total:
            suite_name = str(row.get("profile") or row.get("role") or "default")
            suites[suite_name] = SuiteStats(passed=passed, total=total)
    if not suites:
        return None
    meta = _channel_meta_for_route(route, channels)
    draw_w = float(row.get("draw_w") or meta.get("draw_w") or 0.0)
    context_window = int(row.get("context_window") or meta.get("context_window") or 0)
    if "max_inflight" in row and row["max_inflight"] is not None:
        max_inflight = int(row["max_inflight"])
    elif "max_inflight" in meta:
        max_inflight = int(meta["max_inflight"])
    else:
        max_inflight = 1
    text_only = bool(row.get("text_only") if "text_only" in row else meta.get("text_only", False))
    supports_vision = bool(
        row.get("supports_vision")
        if "supports_vision" in row
        else (row.get("role") == "vision" or row.get("capability") == "vision" or meta.get("supports_vision", False))
    )
    raw_safety = row.get("safety_passed")
    safety_passed: Optional[bool] = raw_safety if isinstance(raw_safety, bool) else None
    total_tasks = int(row.get("total") or sum(s.total for s in suites.values()))
    return ModelEvidence(
        route=route,
        suites=suites,
        latency_p50_ms=float(row.get("lat_p50_ms") or 0.0),
        latency_p95_ms=float(row.get("lat_p95_ms") or 0.0),
        draw_w=draw_w,
        context_window=context_window,
        max_inflight=max(1, max_inflight),
        supports_vision=supports_vision,
        text_only=text_only,
        safety_passed=safety_passed,
        http_errors=int(row.get("http_errors") or 0),
        http_total=max(total_tasks, int(row.get("http_errors") or 0)),
        label=str(row.get("served_model") or row.get("label") or ""),
    )


_TRIAL_WORKLOAD_TO_SUITE = {
    "lookup": "MMLU-Pro",
    "forced-status": "BFCL",
    "vision-color": "vision",
}


def evidence_from_benchmark_jsonl(
    rows: Iterable[Mapping[str, Any]],
    *,
    channels: Optional[Mapping[str, Mapping[str, Any]]] = None,
    thinking_mode: Optional[str] = None,
    latest_only: bool = True,
) -> List[ModelEvidence]:
    """Ingest unified ``benchmarks.jsonl`` run rows and legacy placement trial rows.

    Run-level rows (``kind == "benchmark_run"`` or containing ``suite_scores`` /
    ``lat_p50_ms``) take precedence per route when present. Legacy per-trial
    rows from ``scripts/benchmark_placement.py --record`` (skipping warmup
    ``index == 0``) are aggregated cleanly into the same :class:`ModelEvidence`
    shape.
    """
    run_rows_by_route: Dict[str, List[Mapping[str, Any]]] = {}
    trial_rows_by_route: Dict[str, List[Mapping[str, Any]]] = {}
    for row in rows:
        if not isinstance(row, Mapping):
            continue
        if thinking_mode is not None:
            row_mode = str(row.get("thinking_mode") or row.get("mode") or "default")
            if row_mode != thinking_mode:
                continue
        route = str(row.get("route") or row.get("candidate") or row.get("model") or "").strip()
        if not route:
            continue
        kind = str(row.get("kind") or "")
        is_run = (
            kind == "benchmark_run"
            or "suite_scores" in row
            or ("lat_p50_ms" in row and "total" in row)
        )
        if is_run:
            if str(row.get("status") or "ok") == "refused":
                continue
            run_rows_by_route.setdefault(route, []).append(row)
        elif "workload" in row and "success" in row:
            # Skip warmup trial index 0 unless vision-color (which has no warmup index 0).
            if row.get("workload") != "vision-color" and row.get("index") == 0:
                continue
            trial_rows_by_route.setdefault(route, []).append(row)

    candidates: List[ModelEvidence] = []
    handled_routes = set()
    for route, group in sorted(run_rows_by_route.items()):
        if latest_only:
            chosen = group[-1]
            ev = evidence_from_benchmark_row(chosen, channels=channels)
            if ev is not None:
                candidates.append(ev)
                handled_routes.add(route)
            continue
        # Aggregate runs matching the latest served_model for this route.
        latest_served = str(group[-1].get("served_model") or "")
        matching = [
            r for r in group
            if not latest_served or str(r.get("served_model") or "") in ("", latest_served)
        ]
        suite_passed: Dict[str, int] = {}
        suite_total: Dict[str, int] = {}
        p50s: List[float] = []
        p95s: List[float] = []
        errors = 0
        http_total = 0
        safety: Optional[bool] = None
        for r in matching:
            ev = evidence_from_benchmark_row(r, channels=channels)
            if ev is None:
                continue
            for sname, stat in ev.suites.items():
                suite_passed[sname] = suite_passed.get(sname, 0) + stat.passed
                suite_total[sname] = suite_total.get(sname, 0) + stat.total
            if ev.latency_p50_ms > 0:
                p50s.append(ev.latency_p50_ms)
            if ev.latency_p95_ms > 0:
                p95s.append(ev.latency_p95_ms)
            errors += ev.http_errors
            http_total += ev.http_total
            if ev.safety_passed is not None:
                safety = ev.safety_passed if safety is None else (safety and ev.safety_passed)
        if not suite_total:
            continue
        latest_ev = evidence_from_benchmark_row(matching[-1], channels=channels)
        if latest_ev is None:
            continue
        p50s.sort()
        p95s.sort()
        candidates.append(
            ModelEvidence(
                route=route,
                suites={k: SuiteStats(suite_passed[k], suite_total[k]) for k in suite_total},
                latency_p50_ms=p50s[len(p50s) // 2] if p50s else 0.0,
                latency_p95_ms=p95s[len(p95s) // 2] if p95s else 0.0,
                draw_w=latest_ev.draw_w,
                context_window=latest_ev.context_window,
                max_inflight=latest_ev.max_inflight,
                supports_vision=latest_ev.supports_vision,
                text_only=latest_ev.text_only,
                safety_passed=safety,
                http_errors=errors,
                http_total=http_total,
                label=latest_ev.label,
            )
        )
        handled_routes.add(route)

    for route, group in sorted(trial_rows_by_route.items()):
        if route in handled_routes:
            continue
        suite_passed: Dict[str, int] = {}
        suite_total: Dict[str, int] = {}
        lat_ms: List[float] = []
        errors = 0
        vision_seen = False
        for row in group:
            workload = str(row.get("workload") or "default")
            suite = _TRIAL_WORKLOAD_TO_SUITE.get(workload, workload)
            if workload == "vision-color" or row.get("role") == "vision":
                vision_seen = True
            suite_total[suite] = suite_total.get(suite, 0) + 1
            if row.get("success") is True:
                suite_passed[suite] = suite_passed.get(suite, 0) + 1
            if row.get("error"):
                errors += 1
            seconds = row.get("seconds")
            if isinstance(seconds, (int, float)) and not isinstance(seconds, bool) and math.isfinite(seconds) and seconds >= 0:
                lat_ms.append(float(seconds) * 1000.0)
        if not suite_total:
            continue
        lat_ms.sort()
        p50 = lat_ms[len(lat_ms) // 2] if lat_ms else 0.0
        p95 = lat_ms[min(len(lat_ms) - 1, int(math.ceil(0.95 * len(lat_ms))) - 1)] if lat_ms else 0.0
        meta = _channel_meta_for_route(route, channels)
        candidates.append(
            ModelEvidence(
                route=route,
                suites={k: SuiteStats(suite_passed.get(k, 0), suite_total[k]) for k in suite_total},
                latency_p50_ms=round(p50, 1),
                latency_p95_ms=round(p95, 1),
                draw_w=float(meta.get("draw_w") or 0.0),
                context_window=int(meta.get("context_window") or 0),
                max_inflight=max(1, int(meta.get("max_inflight") or 1)),
                supports_vision=bool(vision_seen or meta.get("supports_vision", False)),
                text_only=bool(meta.get("text_only", False)),
                safety_passed=None,
                http_errors=errors,
                http_total=len(group),
                label=str(group[-1].get("served") or group[-1].get("served_model") or ""),
            )
        )
    return candidates


def load_benchmark_evidence(
    path: Any,
    *,
    channels: Optional[Mapping[str, Mapping[str, Any]]] = None,
    thinking_mode: Optional[str] = None,
    latest_only: bool = True,
) -> List[ModelEvidence]:
    """Read a JSONL telemetry file (e.g. ``~/.fluxibri/telemetry/benchmarks.jsonl``)."""
    from pathlib import Path

    target = Path(path).expanduser()
    if not target.is_file():
        return []
    rows: List[Mapping[str, Any]] = []
    try:
        text = target.read_text(encoding="utf-8", errors="replace")
    except OSError:
        return []
    for line in text.splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            parsed = __import__("json").loads(line)
        except ValueError:
            continue
        if isinstance(parsed, Mapping):
            rows.append(parsed)
    return evidence_from_benchmark_jsonl(
        rows,
        channels=channels,
        thinking_mode=thinking_mode,
        latest_only=latest_only,
    )


def summarize_profile(
    profile: TaskProfile,
    ranked: Sequence[RankedCandidate],
    excluded: Sequence[RankedCandidate],
) -> Dict[str, Any]:
    """Structured JSON summary including top-2 sample-size guidance."""
    extra_n: Optional[int] = None
    confidence_note = "single_candidate"
    if len(ranked) >= 2:
        top1, top2 = ranked[0], ranked[1]
        if top1.win_prob >= 0.80:
            confidence_note = "decisive"
        elif top1.win_prob >= 0.60:
            confidence_note = "moderate"
        else:
            confidence_note = "underpowered"
        extra_n = required_paired_samples(top1.eb_rate, top2.eb_rate)
    return {
        "profile": profile.name,
        "description": profile.description,
        "suites": list(profile.suites),
        "weights": {
            "quality": profile.w_quality,
            "latency": profile.w_latency,
            "energy": profile.w_energy,
        },
        "confidence": confidence_note,
        "est_n_per_model_for_power_80": extra_n,
        "ranked": [r.__dict__ for r in ranked],
        "excluded": [r.__dict__ for r in excluded],
    }
