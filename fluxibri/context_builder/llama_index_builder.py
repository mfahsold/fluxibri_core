"""Lokaler Context Builder für die RAG-Pipeline.

Der ``LlamaIndexBuilder`` liest alle Dokumente aus ``Settings().CTX_DOC_DIR``
ein, parst sie mithilfe von ``DoclingLoader`` zu reinem Text und baut daraus
einen Vektorindex. Dieser wird unter ``Settings().CTX_PERSIST_PATH``
persistiert. Die Methode :py:meth:`query` gibt daraus passende Textpassagen
zurück und dient so als Basis für die lokale Retrieval-Stufe.
"""

import os
from pathlib import Path
import logging

from llama_index.core import VectorStoreIndex, StorageContext, load_index_from_storage
from llama_index.llms import LLMPredictor
from llama_index.prompts import PromptHelper
from llama_index.services import ServiceContext

from fluxibri.common.settings import Settings
from .docling_loader import DoclingLoader

_LOG = logging.getLogger("worker.context")


class LlamaIndexBuilder:
    """
    Baut und verwaltet den Vektorindex via LlamaIndex + Docling.
    """

    def __init__(self, docs_dir: str = None):
        cfg = Settings()
        # 1) Verzeichnis mit Dokumenten (z.B. docs/ aus ``CTX_DOC_DIR``)
        self.docs_dir = Path(docs_dir or cfg.CTX_DOC_DIR).resolve()
        self.index_path = Path(cfg.CTX_PERSIST_PATH)
        self.docling = DoclingLoader()
        self.index = None

        # Wenn bereits ein Index existiert, lade ihn
        if self.index_path.exists():
            # StorageContext lädt den auf Disk gespeicherten Index
            storage = StorageContext.from_defaults(persist_dir=str(self.index_path.parent))
            self.index = load_index_from_storage(storage)
        else:
            self.index = None

    def build_index(self):
        """Durchlaufe ``docs_dir`` und baue/aktualisiere den Vektorindex."""
        # 1) Alle Dateien rekursiv einsammeln und über Docling in reinen Text
        #    umwandeln. Fehler werden geloggt, führen aber nicht zum Abbruch.
        documents = []
        for root, _, files in os.walk(self.docs_dir):
            for fname in files:
                full_path = Path(root) / fname
                try:
                    text = self.docling.load_file(str(full_path))
                except Exception as e:
                    _LOG.warning(
                        "Docling konnte Datei nicht verarbeiten: %s (%s)",
                        full_path,
                        e,
                    )
                    continue
                if text:
                    documents.append(text)

        if not documents:
            _LOG.warning("Keine Dokumente zum Indexieren gefunden.")
            return

        # 2) LlamaIndex benötigt einen ``ServiceContext``. Für unseren rein
        #    lokalen Use-Case setzen wir einen Dummy-``LLMPredictor`` ein.
        prompt_helper = PromptHelper(
            max_input_size=4096,
            num_output=256,
            max_chunk_overlap=20,
            chunk_size_limit=512,
        )
        llm_predictor = LLMPredictor(llm=None)
        service_context = ServiceContext.from_defaults(
            llm_predictor=llm_predictor, prompt_helper=prompt_helper
        )

        # 4) Baue Vektorindex aus Rohtexten
        index = VectorStoreIndex.from_texts(documents, service_context=service_context)
        self.index = index

        # 5) Speicher Index auf Disk
        #    Persistenz erfolgt im gleichen Verzeichnis wie ``index_path``.
        #    So kann der Builder beim nächsten Aufruf den gespeicherten Index
        #    sofort laden und muss nicht erneut alle Dokumente parsen.
        index.storage_context.persist(persist_dir=str(self.index_path.parent))

        _LOG.info(
            "LlamaIndex erstellt und unter '%s' gespeichert.",
            self.index_path.parent,
        )

    def query(self, query: str, top_k: int = 5):
        """
        Fragt den Vektorindex ab und gibt Top-K Treffer (Textpassagen) zurück.
        """
        if self.index is None:
            self.build_index()
            if self.index is None:
                return []

        response = self.index.as_query_engine().query(query, similarity_top_k=top_k)
        try:
            nodes = response.source_nodes[:top_k]
            return [n.node.text for n in nodes]
        except Exception:
            return []
