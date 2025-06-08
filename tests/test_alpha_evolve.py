import json
import random
import types

import pytest

from fluxibri.alpha_evolve import AlphaEvolveLearner, AlphaEvolveNamePlanner
from fluxibri.common.settings import Settings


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


def test_evaluate_results_calls_predict_and_returns_average(monkeypatch, tmp_path):
    calls = {}

    class DummyRanker:
        def __init__(self, *args, **kwargs):
            calls["init"] = True

        def predict(self, pairs):
            calls["pairs"] = pairs
            return [0.1, 0.3, 0.5]

    monkeypatch.setattr(
        "fluxibri.alpha_evolve.learner.CrossEncoder",
        DummyRanker,
    )

    learner = AlphaEvolveLearner(storage_path=str(tmp_path / "log.json"))
    results = [
        types.SimpleNamespace(text="a"),
        types.SimpleNamespace(text="b"),
        types.SimpleNamespace(text="c"),
    ]

    score = learner.evaluate_results("q", results)

    assert calls.get("pairs") == [["q", "a"], ["q", "b"], ["q", "c"]]
    assert pytest.approx(score) == (0.1 + 0.3 + 0.5) / 3


def test_evaluate_results_requests_backchannel(monkeypatch, tmp_path):
    class DummyRanker:
        def __init__(self, *args, **kwargs):
            pass

        def predict(self, pairs):
            return [0.1 for _ in pairs]

    monkeypatch.setattr(
        "fluxibri.alpha_evolve.learner.CrossEncoder",
        DummyRanker,
    )

    learner = AlphaEvolveLearner(storage_path=str(tmp_path / "log.json"))

    called = {}

    def fake_backchannel(query, job_id):
        called["args"] = (query, job_id)

    monkeypatch.setattr(learner, "_request_backchannel", fake_backchannel)

    results = [types.SimpleNamespace(text="ctx")]

    learner.evaluate_results("q", results, job_id="123", threshold=0.5)

    assert called.get("args") == ("q", "123")
