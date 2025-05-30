import logging, random
from llm_local.context_builder.faiss_retriever import Retriever

def test_faiss_query(caplog):
    r = Retriever()
    docs = ["hallo welt", "foo bar baz", "lorem ipsum", "quick brown"]
    r.add(docs)

    needle = random.choice(["hallo", "foo", "quick"])
    hits = r.query(needle, k=3)

    logging.getLogger("TEST").debug("Query=%s  Hits=%s", needle, hits)
    assert len(hits) >= 3
    assert any(needle in h for h in hits)
