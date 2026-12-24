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
| `ask.txt` | `harness/ask.py` (text chat) | `{date}`, `{year}`, `{time}`, `{weekday}`, `{answer_guidance}` |
| `answer.txt` | Shared response guidance for Ask and Voice | — |
| `voice_answer.txt` | Delivery guidance for all spoken answers | — |
| `turn_context.txt` | Current local date and time for each Ask and Voice request | `{date}`, `{time}`, `{weekday}` |
| `note_write.txt` | Guidance for a planned note-writing workflow | — |
| `personas/default.txt` | Default voice persona (`default`, displayed as Fluxibri Voice) | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_tools.txt` | Voice tool usage instructions | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `answer_from_sources.txt` | How to answer from source evidence | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_pi_guard.txt` | Pi tool sandbox guardrail for voice | `{date}`, `{year}`, `{time}`, `{weekday}` |
| `voice_depth_limited.txt` | Honest short answer when a task wants more than the granted model | `{date}`, `{year}`, `{time}`, `{weekday}` |

Ask and Voice give the model shared guidance about how to answer. The same
guidance applies to every question. Voice adds a stable instruction for
speech. A custom Ask prompt can include `{answer_guidance}` to opt in to
the shared text.

The harness uses the `TurnPlan` for tool permissions, work steps and model
requirements. It supplies any applicable note and skill instructions to Pi's
system prompt for the current turn and clears them for the next turn. The
direct chat adapter appends its workflow instructions to the single system
message. Both paths keep those instructions out of the user's message.

To add a custom persona (for example `anna`), place a file at
`~/.fluxibri/prompts/personas/anna.txt` and set `"persona": "anna"` in
`~/.fluxibri/config.json`.
