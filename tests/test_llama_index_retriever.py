# tests/context_builder/test_llama_index_retriever.py

import os
import shutil
import tempfile
import pytest

from llm_local.context_builder.llama_index_retriever import LlamaIndexRetriever

@pytest.fixture
def temp_docs(tmp_path):
    """
    Erzeugt einen temporären Ordner mit zwei Textdateien als Beispiel-Dokumente.
    """
    d = tmp_path / "docs"
    d.mkdir()
    # Beispiel-Datei 1
    f1 = d / "doc1.txt"
    f1.write_text("Das ist ein Testdokument. Hauptstadt von Deutschland ist Berlin.")
    # Beispiel-Datei 2
    f2 = d / "doc2.txt"
    f2.write_text("Ein anderes Dokument mit dem Wort Python und KI.")
    return str(d)

@pytest.fixture
def temp_index(tmp_path):
    """
    Ein Pfad, wo später der Index gespeichert wird.
    """
    idx = tmp_path / "my_index.json"
    return str(idx)

def test_retriever_empty_folder(tmp_path, temp_index):
    """
    Wenn das data_dir leer ist, soll der Index leer bleiben (keine Exception).
    Und search(...) gibt leere Liste zurück.
    """
    empty_dir = tmp_path / "empty_docs"
    empty_dir.mkdir()
    retr = LlamaIndexRetriever(data_dir=str(empty_dir), index_path=temp_index)
    # Bei leerem Verzeichnis kennt der Index keine Dokumente
    results = retr.search("irgendwas", top_k=3)
    assert isinstance(results, list)
    assert len(results) == 0

def test_retriever_with_documents(temp_docs, temp_index):
    """
    Mit echten Textdateien sollte der Index aufgebaut werden
    und search(...) mindestens ein Ergebnis liefern.
    """
    retr = LlamaIndexRetriever(data_dir=temp_docs, index_path=temp_index)
    # Nach Initialisierung wurde Index gebaut oder geladen
    assert os.path.exists(temp_index)
    # Testsuche
    results = retr.search("Hauptstadt", top_k=2)
    # Da die erste Datei das Wort "Hauptstadt" enthält, mindestens ein Treffer
    assert len(results) >= 1
    # Jedes Resultat ist ein LlamaDocument (mit .text)
    for doc in results:
        assert hasattr(doc, "text")

def test_retriever_singleton_behavior(monkeypatch):
    """
    Überprüft, dass get_retriever() mehrfach denselben Instanz-Cache nutzt.
    """
    from llm_local.retriever.builder import get_retriever
    # Aufruf #1
    retr1 = get_retriever()
    # Aufruf #2
    retr2 = get_retriever()
    # Dieselbe Instanz wiederverwenden
    assert retr1 is retr2
