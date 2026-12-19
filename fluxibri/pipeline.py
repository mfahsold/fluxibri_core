"""Composable, named pipelines for local media generation.

A pipeline is a small ordered sequence of steps. Each step receives and
returns a context dict. This keeps model/pipeline swapping explicit: a
worker or route names a pipeline, the pipeline names its steps, and the
steps stay plain Python functions that can be tested in isolation.

No framework, no dynamic imports, no hidden state.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Callable, Dict, List, Optional


Context = Dict[str, Any]
StepFn = Callable[[Context], Context]


@dataclass(frozen=True)
class Step:
    """One named pipeline step."""

    name: str
    run: StepFn
    when: Optional[Callable[[Context], bool]] = None

    def applies(self, ctx: Context) -> bool:
        return self.when is None or bool(self.when(ctx))


@dataclass
class Pipeline:
    """An ordered, named sequence of steps."""

    name: str
    steps: List[Step] = field(default_factory=list)

    def run(self, ctx: Optional[Context] = None) -> Context:
        state: Context = dict(ctx or {})
        state.setdefault("pipeline", self.name)
        state.setdefault("steps", [])
        for step in self.steps:
            if not step.applies(state):
                continue
            state = step.run(dict(state))
            state.setdefault("steps", [])
            state["steps"] = [*state["steps"], step.name]
        return state

    def describe(self) -> Dict[str, Any]:
        return {"name": self.name, "steps": [step.name for step in self.steps]}


class PipelineRegistry:
    """Name -> pipeline factory. Keeps pipeline selection explicit and swappable."""

    def __init__(self):
        self._factories: Dict[str, Callable[..., Pipeline]] = {}

    def register(self, name: str, factory: Callable[..., Pipeline]) -> None:
        self._factories[name] = factory

    def names(self) -> List[str]:
        return sorted(self._factories)

    def build(self, name: str, **kwargs: Any) -> Pipeline:
        try:
            factory = self._factories[name]
        except KeyError as error:
            raise KeyError(f"Unknown pipeline: {name}") from error
        return factory(**kwargs)

    def describe(self) -> Dict[str, Any]:
        return {"pipelines": self.names()}


REGISTRY = PipelineRegistry()


def register(name: str):
    def decorator(factory: Callable[..., Pipeline]) -> Callable[..., Pipeline]:
        REGISTRY.register(name, factory)
        return factory
    return decorator
