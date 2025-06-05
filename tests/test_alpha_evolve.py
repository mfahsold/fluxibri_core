import json
import random

from llm_local.alpha_evolve import AlphaEvolveLearner, AlphaEvolveNamePlanner
from llm_local.common.settings import Settings


def test_record_feedback_and_suggest_top_k(tmp_path):
    log = tmp_path / "fb.json"
    learner = AlphaEvolveLearner(storage_path=str(log))

    learner.record_feedback("foo", [1, 2, 3])
    assert log.exists()
    data = json.loads(log.read_text())
    assert data == [{"query": "foo", "hits": 3}]

    learner.record_feedback("bar", [1])
    assert learner.suggest_top_k() == 2

    fresh = AlphaEvolveLearner(storage_path=str(log))
    assert fresh.suggest_top_k() == 2

    empty = AlphaEvolveLearner(storage_path=str(tmp_path / "empty.json"))
    assert empty.suggest_top_k() == Settings().CTX_TOP_K


def test_name_planner_mutation_and_logging(monkeypatch, tmp_path):
    monkeypatch.setattr(random, "choice", lambda seq: seq[0])
    learner = AlphaEvolveLearner(storage_path=str(tmp_path / "log.json"))
    planner = AlphaEvolveNamePlanner(learner)

    mutated = planner.mutate("Edge")
    assert mutated == "EdAe"

    names = planner.evolve(["Edge"], rounds=1)
    assert names == ["EdAe"]

    log_entries = json.loads((tmp_path / "log.json").read_text())
    assert log_entries == [{"query": "EdAe", "hits": 1}]


def test_mutate_short_name():
    planner = AlphaEvolveNamePlanner()
    assert planner.mutate("AI") == "AIX"

