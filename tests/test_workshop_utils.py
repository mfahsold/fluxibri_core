from llm_local.workshop import load_candidate_names


def test_load_candidate_names_repo_fallback(monkeypatch, tmp_path):
    """Load names from repo when CWD lacks the file."""
    monkeypatch.chdir(tmp_path)
    names = load_candidate_names()
    assert names
    assert "EdgeMind" in names
