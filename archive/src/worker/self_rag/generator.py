# worker/self_rag/generator.py
import requests, json
from orchestrator.settings import CFG
from worker.context_builder import retriever

# Hole Modell-Endpunkt aus Config (Small-LLM, z.B. Phi-3)
_model_cfg = CFG.models["phi3"]  # enthält Port und evtl. weitere Einstellungen
LLM_URL = f"http://127.0.0.1:{_model_cfg['port']}/v1/completions"  # Endpoint der laufenden Phi-3 API

def _generate_question(chunk_text: str) -> str:
    """Erzeugt eine passende Frage zu einem gegebenen Wissens-Chunk."""
    prompt = f"Erstelle eine sinnvolle Frage, die durch folgenden Text beantwortet wird:\n\"\"\"\n{chunk_text}\n\"\"\"\nFrage:"  # Anweisung an LLM
    response = requests.post(LLM_URL, json={
        "prompt": prompt,
        "max_tokens": 50,
        "temperature": 0.7
    })
    response.raise_for_status()
    # Antworttext extrahieren (OpenAI-Format angenommen)
    result = response.json()
    question = result.get("choices", [{}])[0].get("text", "").strip()
    return question

def _generate_answer(chunk_text: str, question: str) -> str:
    """Beantwortet die Frage anhand des gegebenen Chunks."""
    prompt = f"Text:\n\"\"\"\n{chunk_text}\n\"\"\"\nFrage: {question}\nAntwort:"
    response = requests.post(LLM_URL, json={
        "prompt": prompt,
        "max_tokens": 100,
        "temperature": 0.4
    })
    response.raise_for_status()
    result = response.json()
    answer = result.get("choices", [{}])[0].get("text", "").strip()
    return answer

def generate_qa_pairs(chunk_ids: list[int]) -> list[dict]:
    """Generiert für die gegebenen Chunk-IDs je ein Q&A-Paar."""
    qa_list = []
    # Hole die tatsächlichen Texte zu den IDs mittels Retriever oder direkt aus Meta
    retr = retriever.Retriever()  # nutzt den bestehenden Index
    chunks = retr.get_chunks_by_ids(chunk_ids)  # Annahme: neue Helper-Methode, um Text per ID zu holen
    for chunk_id, text in chunks.items():
        try:
            q = _generate_question(text)
            if not q:
                continue  # falls keine Frage generiert
            a = _generate_answer(text, q)
            if not a:
                continue  # falls keine Antwort generiert (sehr unwahrscheinlich)
            qa_list.append({
                "question": q,
                "answer": a,
                "source_id": chunk_id
            })
        except Exception as e:
            # Fehler bei einem Chunk -> überspringen (wird im Daemon-Log vermerkt)
            continue
    return qa_list
