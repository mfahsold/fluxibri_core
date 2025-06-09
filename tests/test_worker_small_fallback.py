import importlib
import os

import pytest

from fluxibri.llm_service import worker_small


def test_load_llama_model_returns_dummy(monkeypatch, tmp_path):
    monkeypatch.setattr(worker_small, "Llama", None, raising=False)
    monkeypatch.setattr(os.path, "isfile", lambda p: False)
    model = worker_small._load_llama_model()
    assert isinstance(model, worker_small._DummySmallModel)

