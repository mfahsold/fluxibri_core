# worker/self_rag/qa_writer.py
import json, subprocess
from pathlib import Path

# Datei, in der Q&A-Paare gesammelt werden (kann in config definiert werden)
QA_PAIRS_FILE = Path("data/qa_pairs.jsonl")

def append_to_index(qa_pairs: list[dict]) -> None:
    """Speichert neue Q&A-Paare und aktualisiert den FAISS-Index durch Anhängen der Embeddings."""
    if not qa_pairs:
        return
    # 1. Q&A-Paare an JSONL-Datei anhängen
    QA_PAIRS_FILE.parent.mkdir(exist_ok=True)
    with open(QA_PAIRS_FILE, "a", encoding="utf-8") as f:
        for qa in qa_pairs:
            json.dump(qa, f, ensure_ascii=False)
            f.write("\n")
    # 2. Index-Builder Append-Modus aufrufen
    try:
        subprocess.run(
            ["python", "-m", "worker.context_builder.index_builder", "--append", str(QA_PAIRS_FILE)], 
            check=True
        )
    except subprocess.CalledProcessError as e:
        # Im Fehlerfall könnte man hier einen Log-Eintrag machen (Logger via getLogger falls nötig)
        raise
