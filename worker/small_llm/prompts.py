# worker/small_llm/prompts.py
SYSTEM = (
    "You are code-assistant-tiny. "
    "Antworten kurz & prägnant. Wenn Repo-Kontext nötig, erkläre, welche Dateien du lesen würdest."
)

def build(msgs):
    """Packt System-Prompt vor die User-Nachrichten."""
    return [{"role": "system", "content": SYSTEM}, *msgs]
