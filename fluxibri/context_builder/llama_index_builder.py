"""Local context builder for the RAG pipeline.

The ``LlamaIndexBuilder`` reads all documents from ``Settings().CTX_DOC_DIR``,
parses them via ``DoclingLoader`` into plain text and builds a vector index from
them. The index is persisted under ``Settings().CTX_PERSIST_PATH``. The method
:py:meth:`query` returns matching text snippets and thus forms the basis for the
local retrieval stage.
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
    Builds and manages the vector index via LlamaIndex + Docling.
    """

    def __init__(self, docs_dir: str = None):
        cfg = Settings()
        # 1) Directory with documents (for example docs/ from ``CTX_DOC_DIR``)
        self.docs_dir = Path(docs_dir or cfg.CTX_DOC_DIR).resolve()
        self.index_path = Path(cfg.CTX_PERSIST_PATH)
        self.docling = DoclingLoader()
        self.index = None

        # If an index already exists, load it
        if self.index_path.exists():
            # StorageContext loads the index stored on disk
            storage = StorageContext.from_defaults(persist_dir=str(self.index_path.parent))
            self.index = load_index_from_storage(storage)
        else:
            self.index = None

    def build_index(self):
        """Traverse ``docs_dir`` and build/update the vector index."""
        # 1) Collect all files recursively and convert them to plain text via Docling.
        #    Errors are logged but do not abort.
        documents = []
        for root, _, files in os.walk(self.docs_dir):
            for fname in files:
                full_path = Path(root) / fname
                try:
                    text = self.docling.load_file(str(full_path))
                except Exception as e:
                    _LOG.warning(
                        "Docling failed to process file: %s (%s)",
                        full_path,
                        e,
                    )
                    continue
                if text:
                    documents.append(text)

        if not documents:
            _LOG.warning("No documents found to index.")
            return

        # 2) LlamaIndex needs a ``ServiceContext``. For our purely local use
        #    case we use a dummy ``LLMPredictor``.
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

        # 4) Build vector index from raw texts
        index = VectorStoreIndex.from_texts(documents, service_context=service_context)
        self.index = index

        # 5) Persist index to disk
        #    Persistence occurs in the same directory as ``index_path``.
        #    This allows the builder to load the stored index on the next run
        #    without parsing all documents again.
        index.storage_context.persist(persist_dir=str(self.index_path.parent))

        _LOG.info(
            "LlamaIndex created and stored under '%s'.",
            self.index_path.parent,
        )

    def query(self, query: str, top_k: int = 5):
        """
        Query the vector index and return the top-k hits (text passages).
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
