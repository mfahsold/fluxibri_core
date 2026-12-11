# Fluxibri Prompts & Personas

This directory holds the default system prompts and voice personas for
Fluxibri. Prompts are kept as plain text files so tone, persona, and
guardrails can be maintained and customized without editing Python code.

## Override Order

[`fluxibri/prompts.py`](../fluxibri/prompts.py) resolves every prompt in
the following order (first match wins):

1. `$FLUXIBRI_PROMPTS_DIR` (if set in the environment)
2. `~/.fluxibri/prompts/` (user-local overrides; untouched by `git pull`)
3. `prompts/` in this repository (defaults)

## Files

| File | Used by | Placeholders |
|---|---|---|
| `ask.txt` | `harness/ask.py` (text chat) | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `personas/guenther.txt` | Default voice persona (`guenther`) | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_tools.txt` | Voice tool usage instructions | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `answer_from_sources.txt` | How to answer from source evidence | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_pi_guard.txt` | Pi tool sandbox guardrail for voice | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_capability_only.txt` | Direct capability-question guidance | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_depth_limited.txt` | Honest short answer when a task wants more than the granted model | `{date}`, `{year}`, `{time}`, `{weekday}` |

To add a custom persona (for example `anna`), place a file at
`~/.fluxibri/prompts/personas/anna.txt` and set `"persona": "anna"` in
`~/.fluxibri/config.json`.
