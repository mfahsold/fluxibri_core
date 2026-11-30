# tasks

Drop a JSON file here per task; `scripts/agent_loop.py` runs the oldest one
when the gate says yes. Only `*.json` is picked up — `*.example` files are
documentation and never run. The loop renames finished tasks to
`<name>.done` / `<name>.failed`.

| field | meaning |
|---|---|
| `prompt` | what the harness is asked (required) |
| `kind` | `"reflect"` folds the day's episodes into memory facts instead of a normal run |
| `est_s` | estimated seconds; a background task dispatches only if it fits the named window (`window_len_s` on `/power`) |
| `min_tier` | `small` or `large`; the gate may answer with a cheaper model anyway |
| `max_tokens` | output bound, overrides the class default |
| `cwd` | working directory for the runner (Pi sessions) |

Start the loop with:

```bash
make agent FLUXIBRI_URL=http://127.0.0.1:8091 MEMORY_DIR=tasks/memory
```
