"""Pure accounting for one simulated fork-and-join run.

Costs are positive integer estimates in one caller-selected unit. The
simulator spends the approved estimate when a stage finishes, including a
failed stage. Powergate owns live admission separately.
"""

from __future__ import annotations

from dataclasses import dataclass, replace
from typing import Optional, Sequence, Tuple


@dataclass(frozen=True)
class Limits:
    shards: int
    slots: int
    budget: int


@dataclass(frozen=True)
class Reservation:
    stage: int
    cost: int


@dataclass(frozen=True)
class State:
    spent: int = 0
    active: Tuple[Reservation, ...] = ()
    succeeded: Tuple[int, ...] = ()
    failed: Tuple[int, ...] = ()

    @property
    def reserved(self) -> int:
        return sum(item.cost for item in self.active)


def try_start(limits: Limits, state: State, stage: int, cost: int, *,
              fresh_signal: bool = True) -> Optional[State]:
    """Reserve capacity for a numbered shard or the join at ``limits.shards``."""
    if (not fresh_signal or limits.shards <= 0 or not 0 <= stage <= limits.shards
            or cost <= 0 or len(state.active) >= limits.slots
            or state.spent + state.reserved + cost > limits.budget
            or stage in state.succeeded or stage in state.failed
            or any(item.stage == stage for item in state.active)):
        return None
    if stage == limits.shards:
        if any(item not in state.succeeded or item in state.failed for item in range(limits.shards)):
            return None
    return replace(state, active=(Reservation(stage, cost), *state.active))


def finish(state: State, stage: int, *, success: bool) -> Optional[State]:
    """Settle a running reservation once and record its terminal result."""
    for index, reservation in enumerate(state.active):
        if reservation.stage == stage:
            return replace(
                state, spent=state.spent + reservation.cost,
                active=state.active[:index] + state.active[index + 1:],
                succeeded=(stage, *state.succeeded) if success else state.succeeded,
                failed=state.failed if success else (stage, *state.failed),
            )
    return None


def validate_fork_join(
    limits: Limits,
    *,
    shard_costs: Sequence[int],
    join_cost: int,
    fresh_signal: bool = True,
) -> Optional[State]:
    """Check whether all shards and the final join admit and settle within ``limits``."""
    if len(shard_costs) != limits.shards:
        return None
    state = State()
    for stage, cost in enumerate(shard_costs):
        started = try_start(limits, state, stage, cost, fresh_signal=fresh_signal)
        if started is None:
            return None
        settled = finish(started, stage, success=True)
        if settled is None:
            return None
        state = settled
    joined = try_start(limits, state, limits.shards, join_cost, fresh_signal=fresh_signal)
    if joined is None:
        return None
    return finish(joined, limits.shards, success=True)
