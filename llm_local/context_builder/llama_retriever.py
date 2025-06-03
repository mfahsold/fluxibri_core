# context_builder/llama_index_retriever.py

import os
from pathlib import Path
from llama_index_core import (
    SimpleDirectoryReader,
    LLMPredictor,
    PromptHelper,
    ServiceContext,
    GPTSimpleVectorIndex
)
from llama_index_core.response.schema import Document
from llm_local.common.settings import Settings
from .docling_loader import DoclingLoader

class LlamaIndexRetriever:
    """
    Retriever, der LlamaIndex-Core verwendet:
    - Lädt alle Dokumente in einem Verzeichnis (z.B. DATA_DIR)
    - Nutzt DoclingLoader, um einzelne Dateien in reinen Text zu verwandeln
    - Baut einen Vektorindex (GPTSimpleVectorIndex) im Speicher auf
    - Beantwortet .search(query, top_k) mit top_k relevanten Textpassagen
    """

    def __init__(self, data_dir: str = None, index_path: str = None):
        # Pfade aus Settings (oder per Argument überschrieben)
        cfg = Settings()
        self.data_dir = data_dir or str(cfg.BASE_DIR / "context_builder" / "documents")
        self.index_disk_path = index_path or ""
        self.docling = DoclingLoader()

        # 1) Lade vorhandenen Index, falls vorhanden, sonst neu erstellen
        if self.index_disk_path and os.path.exists(self.index_disk_path):
            self.index = GPTSimpleVectorIndex.load_from_disk(self.index_disk_path)
        else:
            self.index = self._build_index()
            if self.index_disk_path:
                self.index.save_to_disk(self.index_disk_path)

    def _build_index(self) -> GPTSimpleVectorIndex:
        """
        Liest alle Dateien in self.data_dir, wandelt sie via Docling in Text um,
        erstellt LlamaIndex-Dokumente und baut den Vektor-Index.
        """
        # Hilfsklassen für LlamaIndex
        # → PromptHelper + LLMPredictor erforderlich, auch wenn LLM für Retrival nicht gebraucht wird,
        #   aber GPTSimpleVectorIndex erwartet einen ServiceContext mit Predictor und PromptHelper.
        prompt_helper = PromptHelper(
            max_input_size=4096,
            num_output=256,
            max_chunk_overlap=20,
            chunk_size_limit=512
        )

        # Für Retrieval ist der LLM-Predictor nicht zwingend: wir verwenden Dummy-LLM, 
        # aber LlamaIndex verlangt trotzdem ein Predictor-Objekt
        llm_predictor = LLMPredictor(llm=None)

        service_context = ServiceContext.from_defaults(
            llm_predictor=llm_predictor,
            prompt_helper=prompt_helper
        )

        # 2) Alle Dateien im Verzeichnis durchlaufen
        documents = []
        data_path = Path(self.data_dir)
        for file in data_path.rglob("*"):
            if file.is_file():
                # a) Parste Datei mit Docling in Rohtext
                raw_text = self.docling.load_file(str(file))
                if not raw_text:
                    continue
                # b) Erzeuge LlamaIndex-Dokument (mit Metadaten)
                #    → LlamaIndex erwartet Document(text=str, metadata={…})
                documents.append(Document(text=raw_text, metadata={"source": str(file.name)}))

        # 3) Baue den Vektor-Index
        index = GPTSimpleVectorIndex(documents, service_context=service_context)
        return index

    def search(self, query: str, top_k: int = 5) -> list[Document]:
        """
        Führt semantische Suche über den Vektorindex aus und liefert bis zu top_k Treffer.
        Dabei wird LlamaIndex-Core-Query-Interface verwendet.
        """
        try:
            results = self.index.query(query, response_mode="default", top_k=top_k)
            # LlamaIndex liefert ein Response-Objekt; wir extrahieren passende Dokumentpassagen:
            # Ergebnis-Objekt hat Attribute .nodes und .source_nodes
            # Um es einfach zu halten, geben wir hier die erhaltenen Document-Objekte zurück
            return [node.node for node in results.source_nodes][:top_k]
        except Exception:
            return []

