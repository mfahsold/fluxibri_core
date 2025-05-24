#!/usr/bin/env python
"""
Suffizienz-Evaluator für den Context Builder
────────────────────────────────────────────
• Fragt ein LLM (z. B. Phi-3 Mini) gezielt, ob der Kontext „ausreichend“ ist
• Rückgabe: bool (Ja/Nein)
©2025  v1.0
"""

from orchestrator.settings import CFG
import requests
import logging

LOG = logging.getLogger("ctx.evaluator.sufficiency")

# LLM-Endpunkt (Phi-3 Mini als REST-API)
PHI3_URL = f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/chat/completions"
MODEL_NAME = CFG.models['phi3']['name']

def is_context_sufficient(prompt: str, context: str, timeout: float = 10.0) -> bool:
    """
    Nutzt ein LLM, um zu entscheiden, ob der gegebene Kontext zur Beantwortung ausreicht.
    Rückgabe: True = Kontext reicht, False = Kontext zu dünn.
    """
    system_msg = (
        "Du bist ein KI-Experte für Retrieval-Augmented Generation. "
        "Beurteile nur, ob die bereitgestellte Kontextinformation faktisch ausreicht, "
        "um die gestellte Frage KORREKT und präzise zu beantworten. "
        "Antworte ausschließlich mit 'Ja' oder 'Nein'."
    )
    user_msg = f"Frage: {prompt}\nKontext:\n{context}\n\nReicht der Kontext für eine fachlich korrekte Antwort?"

    payload = {
        "model": MODEL_NAME,
        "messages": [
            {"role": "system", "content": system_msg},
            {"role": "user", "content": user_msg}
        ],
        "stream": False,
        "max_tokens": 3
    }
    try:
        r = requests.post(PHI3_URL, json=payload, timeout=timeout)
        r.raise_for_status()
        answer = r.json()["choices"][0]["message"]["content"].strip().lower()
        LOG.info("Suffizienz-Check LLM: Antwort: %r", answer)
        return "ja" in answer
    except Exception as exc:
        LOG.warning("Suffizienzprüfung fehlgeschlagen (%s), akzeptiere Kontext.", exc)
        return True  # Im Zweifel: lieber mit Kontext arbeiten als abbrechen!
