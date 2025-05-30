from typing import List

class Retriever:
    """
    Minimal-Retriever für Smoke-Tests.
    """

    def __init__(self, index_path: str | None = None, top_k: int = 5, **_: object) -> None:
        self.index_path = index_path or ":memory:"
        self.default_top_k = top_k

    # ---------------------------------------------------------
    # Öffentliche API
    # ---------------------------------------------------------

    def query(self, query: str, top_k: int | None = None) -> List[str]:
        """
        Alias für `retrieve`, weil die Smoke-Tests `query()`
        erwarten.  Liefert eine Echo-Liste.
        """
        return self.retrieve(query, top_k)

    # alternativ könnte man  __call__ = query  setzen

    # ---------------------------------------------------------
    # Interne Helfer
    # ---------------------------------------------------------

    def retrieve(self, query: str, top_k: int | None = None) -> List[str]:
        k = top_k or self.default_top_k
        return [f"echo:{query}"] * k
