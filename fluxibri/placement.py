"""Where a function should run: a small, exact assignment problem.

The fleet is heterogeneous (Mac MLX, Jetson CUDA, T14s HTP/CPU, Pis).
The planner expresses placement as a constrained optimization problem.

    maximize lexicographically: placed weight, weighted fit, negative node count
    subject to  for every node: sum of RAM(f) <= usable RAM(node)
                needs(f) subset accelerators(node)
                storage(node) >= storage(f)
                at most one exclusive function per node
                node is online

It is solved exactly (exhaustive search over a handful of functions), not
greedily: a greedy pick can spend a node's RAM on a low-value function. The
result is a *plan*, not an action - applying it (units, gate table) stays an
explicit human step. The manifest supplies serving draw and speed. A zero value selects a
heuristic score, which the report labels.

Every plan explains itself: one `Verdict` per function names the constraint
that spoke against a node and the number fit() weighed before choosing. The
explanation reads the same inputs the solver read - no second model of the
problem - so a reader can replay it.

Pure: no I/O, no clock, no environment.
"""

from __future__ import annotations

from dataclasses import dataclass
from math import fsum, isfinite
from typing import Dict, FrozenSet, Iterable, Optional, Sequence, Tuple

STORAGE_RANK = {"": 0, "sd": 1, "ssd": 2, "nvme": 3}
LATENCY = ("interactive", "background")
# The operating system and every worker need room beside the function.
NODE_RESERVE_GB = 1.0
USABLE_RAM = 0.85


@dataclass(frozen=True)
class Node:
    name: str
    ram_gb: float = 0.0
    accelerators: FrozenSet[str] = frozenset({"cpu"})
    storage: str = "sd"
    draw_w: float = 0.0       # measured or estimated serving draw
    speed: float = 0.0        # measured tokens/s, 0 = unknown
    online: bool = True
    worker_ram_gb: Optional[float] = None

    def __post_init__(self):
        budget = self.worker_ram_gb
        if budget is not None and (type(budget) not in (int, float)
                                   or not isfinite(budget) or not isfinite(self.ram_gb)
                                   or not 0 <= budget <= self.ram_gb):
            raise ValueError("worker_ram_gb must be a finite number between zero and ram_gb")

    @property
    def usable_ram_gb(self) -> float:
        if self.worker_ram_gb is not None:
            return self.worker_ram_gb
        return max(0.0, self.ram_gb * USABLE_RAM - NODE_RESERVE_GB)


@dataclass(frozen=True)
class Function:
    name: str
    ram_gb: float = 0.0
    needs: FrozenSet[str] = frozenset()
    storage: str = ""
    latency: str = "background"
    weight: float = 1.0
    exclusive: bool = False   # one model worker per node
    metric: str = "tokens"
    # Median end-to-end seconds for this function on each qualified node.
    latency_s: Tuple[Tuple[str, float], ...] = ()

    def __post_init__(self):
        if self.metric not in {"tokens", "service", "task_latency"}:
            raise ValueError("unknown placement metric: %s" % self.metric)
        if self.latency_s and self.metric != "task_latency":
            raise ValueError("latency_s requires metric task_latency")
        for _, seconds in self.latency_s:
            if not isfinite(seconds) or seconds <= 0:
                raise ValueError("latency_s must contain finite positive seconds")


@dataclass(frozen=True)
class Candidate:
    """One placement with the other functions held at their assigned nodes."""

    node: str
    blocker: Optional[str] = None
    fit: Optional[float] = None
    basis: str = ""
    utility: Optional[float] = None
    used_nodes: Optional[int] = None

    def reason(self) -> str:
        if self.blocker is not None:
            return self.blocker
        return "fit %.2f (%s), %d active node(s)" % (
            self.fit, self.basis, self.used_nodes)


@dataclass(frozen=True)
class Verdict:
    function: str
    node: Optional[str]
    candidates: Tuple[Candidate, ...]
    weight: float

    def reason(self) -> str:
        if self.node is not None:
            selected = next(c for c in self.candidates if c.node == self.node)
            feasible = [c for c in self.candidates
                        if c.node != self.node and c.fit is not None]
            if not feasible:
                why = "only feasible node"
            else:
                tied = [c for c in feasible if c.utility == selected.utility]
                if not tied:
                    why = "higher plan utility"
                elif all(c.used_nodes > selected.used_nodes for c in tied):
                    why = "fewer active nodes at equal utility"
                else:
                    why = "deterministic tie-break at equal utility and node count"
            return "%s -> %s: %s, %s" % (
                self.function, self.node, selected.reason(), why)
        if not self.candidates:
            return "%s: unplaced (empty node inventory)" % self.function
        if any(c.blocker is None for c in self.candidates):
            return "%s: unplaced by the plan objective (weight %g)" % (self.function, self.weight)
        return "%s: unplaced (%s)" % (self.function, "; ".join(
            "%s: %s" % (c.node, c.blocker) for c in self.candidates))


@dataclass(frozen=True)
class Plan:
    assignment: Tuple[Tuple[str, str], ...] = ()
    unplaced: Tuple[str, ...] = ()
    score: float = 0.0
    used_nodes: Tuple[str, ...] = ()
    reasons: Tuple[str, ...] = ()
    verdicts: Tuple[Verdict, ...] = ()

    def node_of(self, function: str) -> Optional[str]:
        return dict(self.assignment).get(function)


def _check(node: Node, function: Function, resident_ram: Sequence[float],
           exclusive_taken: bool) -> Optional[str]:
    """The first constraint that rules this pairing out, or None if it fits.

    Returned as a short stable phrase so a plan can be explained without
    duplicating the rules in a second place.
    """
    if not node.online:
        return "offline"
    missing = sorted(function.needs - node.accelerators)
    if missing:
        return "needs %s" % ",".join(missing)
    if STORAGE_RANK.get(node.storage, 0) < STORAGE_RANK.get(function.storage, 0):
        return "storage %s < %s" % (node.storage, function.storage)
    if function.exclusive and exclusive_taken:
        return "exclusive worker taken"
    capacity = node.usable_ram_gb
    if not fsum((*resident_ram, function.ram_gb)) <= capacity:
        return "needs %g GB RAM, %g GB available" % (
            function.ram_gb, capacity - fsum(resident_ram))
    if function.metric == "task_latency" and node.name not in dict(function.latency_s):
        return "no qualified latency for this task"
    return None


def _fit_inputs(function: Function, node: Node) -> Tuple[float, str]:
    if function.metric == "service":
        return 0.0, "service placement, no task-performance score"
    if function.metric == "task_latency":
        seconds = dict(function.latency_s).get(node.name)
        if seconds is None:
            return 0.0, "no qualified latency for this task"
        return 1.0 / seconds, "1 / %g s per verified task" % seconds
    if function.latency == "interactive":
        if node.speed:
            return node.speed, "manifest speed %g tok/s" % node.speed
        accelerated = bool(node.accelerators - {"cpu"})
        return (2.0 if accelerated else 1.0,
                "speed unknown, accelerator heuristic" if accelerated else
                "speed unknown, CPU heuristic")
    if not node.draw_w:
        return 0.0, "draw unknown, no efficiency credit"
    if node.speed:
        return node.speed / node.draw_w, "%g tok/s / %g W" % (node.speed, node.draw_w)
    return 1.0 / (1.0 + node.draw_w), "speed unknown, fallback 1/(1+draw), %g W" % node.draw_w


def fit(function: Function, node: Node) -> float:
    return _fit_inputs(function, node)[0]


def _objective(assignment: Dict[str, str], functions: Sequence[Function],
               scores: Dict[Tuple[str, str], float]) -> Tuple[float, float, int]:
    placed = [f for f in functions if f.name in assignment]
    value = sum(f.weight * scores[f.name, assignment[f.name]] for f in placed)
    used = len({assignment[f.name] for f in placed})
    return (sum(f.weight for f in placed), value, -used)


def _verdict(function: Function, chosen: Dict[str, str],
             functions: Sequence[Function], nodes: Sequence[Node],
             scores: Dict[Tuple[str, str], float]) -> Verdict:
    """Evaluate single-function moves in the selected global assignment."""
    residents = [(other, chosen[other.name]) for other in functions
                 if other.name != function.name and other.name in chosen]
    candidates = []
    for node in nodes:
        local = [other for other, name in residents if name == node.name]
        blocker = _check(node, function, [other.ram_gb for other in local],
                         any(other.exclusive for other in local))
        if blocker:
            candidates.append(Candidate(node.name, blocker=blocker))
        else:
            score, basis = _fit_inputs(function, node)
            moved = dict(chosen)
            moved[function.name] = node.name
            _, utility, negative_count = _objective(moved, functions, scores)
            candidates.append(Candidate(node.name, fit=score, basis=basis,
                                        utility=utility, used_nodes=-negative_count))
    return Verdict(function.name, chosen.get(function.name), tuple(candidates), function.weight)


def solve(nodes: Iterable[Node], functions: Iterable[Function]) -> Plan:
    """The exact best plan for this small household-sized problem."""
    node_list = sorted(nodes, key=lambda item: item.name)
    function_list = sorted(functions, key=lambda item: (-item.weight, item.name))
    scores = {(f.name, n.name): fit(f, n) for f in function_list for n in node_list
              if _check(n, f, (), False) is None}
    best: Tuple[Tuple[float, float, int], Dict[str, str]] = (
        (0.0, 0.0, 0), {})
    assignment: Dict[str, str] = {}
    reasons: list = []

    def visit(index: int, used_ram: Dict[str, Tuple[float, ...]],
              exclusive: Dict[str, bool]) -> None:
        nonlocal best
        if index == len(function_list):
            objective = _objective(assignment, function_list, scores)
            # Strictly greater: ties keep the first (deterministic) plan.
            if objective > best[0]:
                best = (objective, dict(assignment))
            return
        function = function_list[index]
        # Leaving a function unplaced is always allowed; it only costs its weight.
        visit(index + 1, used_ram, exclusive)
        for node in node_list:
            if _check(node, function, used_ram.get(node.name, ()),
                      exclusive.get(node.name, False)):
                continue
            assignment[function.name] = node.name
            previous_ram = used_ram.get(node.name, ())
            used_ram[node.name] = previous_ram + (function.ram_gb,)
            was_exclusive = exclusive.get(node.name, False)
            exclusive[node.name] = was_exclusive or function.exclusive
            visit(index + 1, used_ram, exclusive)
            exclusive[node.name] = was_exclusive
            used_ram[node.name] = previous_ram
            del assignment[function.name]

    visit(0, {}, {})
    objective, chosen = best
    placed = sorted(chosen.items())
    unplaced = tuple(f.name for f in function_list if f.name not in chosen)
    used = tuple(sorted({node for _function, node in chosen.items()}))
    reasons.append("objective (weight placed, utility, -nodes) = %s"
                   % (objective,))
    verdicts = tuple(_verdict(function, chosen, function_list, node_list, scores)
                     for function in function_list)
    reasons.extend(verdict.reason() for verdict in verdicts)
    return Plan(assignment=tuple(placed), unplaced=unplaced,
                score=objective[1], used_nodes=used, reasons=tuple(reasons),
                verdicts=verdicts)
