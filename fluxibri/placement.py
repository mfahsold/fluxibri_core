"""Where a function should run: a small, exact assignment problem.

The plant is heterogeneous (Mac MLX, Jetson CUDA, T14s HTP/CPU, Pis, an
optional Omarchy lease). Placing a function by hand is a guess that goes
stale; this module states the problem instead:

    maximize  sum over functions f of weight(f) * fit(f, node(f))
              - penalty for every node that has to run
    subject to  for every node: sum of RAM(f) <= usable RAM(node)
                needs(f) subset accelerators(node)
                storage(node) >= storage(f)
                at most one exclusive function per node
                node is online

It is solved exactly (branch and bound over a handful of functions), not
greedily: a greedy pick can spend a node's RAM on a low-value function. The
result is a *plan*, not an action - applying it (units, gate table) stays an
explicit human step. Measured numbers (draw_w, tok/s) are inputs; zero means
"unknown" and is scored conservatively, never invented.

Pure: no I/O, no clock, no environment.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Dict, FrozenSet, Iterable, Optional, Sequence, Tuple

STORAGE_RANK = {"": 0, "sd": 1, "ssd": 2, "nvme": 3}
LATENCY = ("interactive", "background")
# The operating system and every worker need room beside the function.
NODE_RESERVE_GB = 1.0
USABLE_RAM = 0.85


@dataclass(frozen=True)
class Node:
    name: str
    ram_gb: float
    accelerators: FrozenSet[str] = frozenset({"cpu"})
    storage: str = "sd"
    draw_w: float = 0.0       # measured or estimated serving draw
    speed: float = 0.0        # measured tokens/s, 0 = unknown
    online: bool = True


@dataclass(frozen=True)
class Function:
    name: str
    ram_gb: float = 0.0
    needs: FrozenSet[str] = frozenset()
    storage: str = ""
    latency: str = "background"
    weight: float = 1.0
    exclusive: bool = False   # one model worker per node


@dataclass(frozen=True)
class Plan:
    assignment: Tuple[Tuple[str, str], ...] = ()
    unplaced: Tuple[str, ...] = ()
    score: float = 0.0
    used_nodes: Tuple[str, ...] = ()
    reasons: Tuple[str, ...] = field(default=())

    def node_of(self, function: str) -> Optional[str]:
        return dict(self.assignment).get(function)


def _check(node: Node, function: Function, used_ram: float,
           exclusive_taken: bool) -> bool:
    if not node.online:
        return False
    if not function.needs <= node.accelerators:
        return False
    if STORAGE_RANK.get(node.storage, 0) < STORAGE_RANK.get(function.storage, 0):
        return False
    if function.exclusive and exclusive_taken:
        return False
    capacity = max(0.0, node.ram_gb * USABLE_RAM - NODE_RESERVE_GB)
    return used_ram + function.ram_gb <= capacity


def fit(function: Function, node: Node) -> float:
    """How well one node serves one function; never invented, just bounded.

    Interactive work values measured speed. Background work values measured
    tokens per watt when both numbers exist, and otherwise prefers the node
    that draws less. An unknown speed is not a zero, but it is not a promise
    either.
    """
    if function.latency == "interactive":
        if node.speed:
            return node.speed
        return 2.0 if node.accelerators - {"cpu"} else 1.0
    if node.speed and node.draw_w:
        return node.speed / node.draw_w
    return 1.0 / (1.0 + node.draw_w)


def _objective(assignment: Dict[str, str], functions: Sequence[Function],
               nodes: Dict[str, Node]) -> Tuple[float, float, int]:
    placed = [f for f in functions if f.name in assignment]
    value = sum(f.weight * fit(f, nodes[assignment[f.name]]) for f in placed)
    used = len({assignment[f.name] for f in placed})
    return (sum(f.weight for f in placed), value, -used)


def solve(nodes: Iterable[Node], functions: Iterable[Function]) -> Plan:
    """The exact best plan for this small household-sized problem."""
    node_list = sorted(nodes, key=lambda item: item.name)
    function_list = sorted(functions, key=lambda item: (-item.weight, item.name))
    nodes_by_name = {node.name: node for node in node_list}
    best: Tuple[Tuple[float, float, int], Dict[str, str]] = (
        (0.0, 0.0, 0), {})
    assignment: Dict[str, str] = {}
    reasons: list = []

    def visit(index: int, used_ram: Dict[str, float],
              exclusive: Dict[str, bool]) -> None:
        nonlocal best
        if index == len(function_list):
            objective = _objective(assignment, function_list, nodes_by_name)
            # Strictly greater: ties keep the first (deterministic) plan.
            if objective > best[0]:
                best = (objective, dict(assignment))
            return
        function = function_list[index]
        # Leaving a function unplaced is always allowed; it only costs its weight.
        visit(index + 1, used_ram, exclusive)
        for node in node_list:
            if not _check(node, function, used_ram.get(node.name, 0.0),
                          exclusive.get(node.name, False)):
                continue
            assignment[function.name] = node.name
            used_ram[node.name] = used_ram.get(node.name, 0.0) + function.ram_gb
            was_exclusive = exclusive.get(node.name, False)
            exclusive[node.name] = was_exclusive or function.exclusive
            visit(index + 1, used_ram, exclusive)
            exclusive[node.name] = was_exclusive
            used_ram[node.name] -= function.ram_gb
            del assignment[function.name]

    visit(0, {}, {})
    objective, chosen = best
    placed = sorted(chosen.items())
    unplaced = tuple(f.name for f in function_list if f.name not in chosen)
    used = tuple(sorted({node for _function, node in chosen.items()}))
    reasons.append("objective (weight placed, utility, -nodes) = %s"
                   % (objective,))
    for function in function_list:
        node_name = chosen.get(function.name)
        if node_name is None:
            reasons.append("%s: no node satisfies its needs" % function.name)
        else:
            reasons.append("%s -> %s (fit %.2f)"
                           % (function.name, node_name,
                              fit(function, nodes_by_name[node_name])))
    return Plan(assignment=tuple(placed), unplaced=unplaced,
                score=objective[1], used_nodes=used, reasons=tuple(reasons))
