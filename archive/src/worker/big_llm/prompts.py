# worker/big_llm/prompts.py
"""
Standard-Systemprompt für den großen LLM.
Bei Bedarf einfach anpassen – die Build-Funktion setzt ihn
vor jede User-Nachricht.
"""

SYSTEM_PROMPT = (
    "You are **code-assistant-big**. "
    "Du gibst ausführliche, präzise Antworten und kannst komplexe "
    "Architektur-, Performance- und Optimierungsfragen lösen. "
    "Wenn Repo-Kontext nötig ist, liste die betreffenden Dateien zuerst auf."
)


def build(msgs):
    """Fügt den System-Prompt an Position 0 ein."""
    return [{"role": "system", "content": SYSTEM_PROMPT}, *msgs]
