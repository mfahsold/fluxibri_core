"""
Mini-Prompt-Sammlung für Smoke-Tests.
"""
SYSTEM_PROMPT = "You are a concise assistant."

def build_prompt(user_msg: str) -> str:
    return f"{SYSTEM_PROMPT}\n\nUser: {user_msg}"
