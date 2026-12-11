---
description: Learn how to talk to Fluxibri, ask a question, check available power, and queue work for solar surplus.
updated: 2026-12-11
---

# Fluxibri — the simple guide

This guide is for anyone who wants to use Fluxibri without learning the
technology behind it. It uses plain language; the technical documentation is
in [install.md](install.md) and [operations.md](operations.md).

## What is it?

This guide covers the voice and text assistant included with Fluxibri. The
models run on your own devices. Fluxibri uses the energy policy for your
installation to decide what can run now. Background tasks wait for solar
surplus. Your setup can allow small text questions on battery power or at an
enabled low electricity tariff. When work has to wait, the menu shows why.
[How Fluxibri works](vision.md)

## Installation

You need a Mac with Apple Silicon and, once, the
[Apple command line tools](https://developer.apple.com/xcode/resources/)
(`xcode-select --install` prompts if they are missing). Then:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh
```

`install.sh` sets everything up and starts it again at every login:

| Service | What it does |
|---|---|
| Model server | The house's language models; downloads **nothing** without telling you |
| Demo plant | A simulated sun until your inverter is connected |
| Power gate | The guard between your questions and the models |
| Vision channel | Understands images; only installed when its model is already present |
| Fluxibri Voice | The voice runtime and its native microphone client |

On first start the model packs are missing (about 4–11 GB, once). The script
asks in plain language whether to download them now. `J` accepts; `n` leaves
them alone and prints the command for later.

**If something seems wrong, run the script again (`bash install.sh`).**
Everything is repeatable from the ground up. It does not install anything
twice, never overwrites your household settings, and ends with the doctor's
verdict.

## Ask questions

The simplest route is the **sun icon in the menu bar**: click it, type a
question, press Enter. The same window shows whether the sun currently permits
an answer, and the **Check** button calls the doctor.

In a terminal, from any directory:

```bash
fluxibri "What is the plan for today?"
fluxibri status      # solar power, surplus, decision
fluxibri doctor      # when something does not work
fluxibri hosts       # list the gate's channels: host:port, capability, models
```

If `fluxibri` is not found immediately after installation, close the terminal
and open it again. From the project directory, the long form remains
available: `python3 harness/ask.py "…"`.

When the installation can run the question, you get an answer. When it cannot,
you get a reason and, when available, a retry time. If the work can wait,
queue it as a task.

Ask for the current readings of your own installation to use the live energy
tool. General questions about energy can use the model or public sources.
If running requests have reserved the available surplus, try again when
they finish.

Paste with your terminal's usual shortcut. A multiline paste stays in the
editor until you press Enter. Shift+Enter or Ctrl+J adds a line manually.
Choose `[k] Antwort kopieren` in the main menu for the most recent answer.
If the model reaches its output limit, Fluxibri labels the partial reply
and keeps its text available for copying from the menu.
After Fluxibri saves a note, press Enter to read it, `o` to open it, or
`k` to copy it. In a saved chat, use `/kopieren` to choose a message or
`/ergebnisse` to find its notes.

## Talk to the house

Start **Fluxibri Voice**. Its default assistant persona is **Günther**:

```bash
fluxibri voice
fluxibri voice --list-sessions     # saved conversations, newest first
fluxibri voice --resume           # continue the last one
fluxibri voice --resume s_…       # continue a specific one
```

Run `fluxibri` for the voice-first terminal menu, or `fluxibri voice` to start
a managed conversation directly. A finished conversation is kept: the menu
shows `[r] Fortsetzen` for the newest one, and resuming it restores the turns
and the assistant's context, but asks the gate for a fresh lease first.
`fluxibri voice --list-sessions` shows all of them and
`fluxibri voice --resume <id>` picks one. `fluxibri talk` remains a
compatibility alias. The menu opens with a plain-language solar banner (current PV, battery,
and what is currently allowed): press **Enter** (or `1`) to talk, press `2` or
type a question straight into the menu to ask by text, press `3` for a
readable energy overview, press `4` to add tasks for later and read finished
results, or press `5` for built-in help and everyday examples. The local
session service owns voice sessions. The menu-bar app uses the same text
harness as the terminal. `r` continues a saved conversation. When there are
several, Enter selects the newest. `f` shows devices, `d` runs the system
check, and `j` dumps the raw status for support.

[Resume research and writing in text or voice](operations.md#resume-research-and-writing-in-text-or-voice).

### Personal voice settings

The user-owned file `~/.fluxibri/config.json` controls voice presentation and
worker addresses. It is created only when absent; updates and reinstallations
do not replace it. The session daemon validates it on start and when reloaded:

```json
{
  "schema": 1,
  "default_profile": "household",
  "profiles": {
    "household": {
      "persona": "guenther",
      "voice": {"name": "DE-F", "mode": "half_duplex", "asr": "local"},
      "audio": {"input": "", "output": "", "buffer_ms": 2.0, "margin_ms": 15.0}
    }
  },
  "runtime": {
    "gate_url": "http://127.0.0.1:8091",
    "asr_url": "http://127.0.0.1:8086/asr",
    "tts_url": "http://127.0.0.1:8085/tts",
    "chat_url": "http://127.0.0.1:8091/v1/chat/completions",
    "model": "agent",
    "searxng_url": ""
  },
  "logging": {"level": "INFO"}
}
```

Choose `DE-F` or `DE-M`; `half_duplex` or `full_duplex`; and `local` or `pi`
ASR (`auto` is accepted for older files and resolves to `local`). Empty audio
device names use the macOS default. Audio buffer and margin are milliseconds.
`persona` may be `guenther` or a custom system-prompt string. Worker URLs must
be local/private-network endpoints; the gate must be local and the chat route
must be Powergate's `/v1/chat/completions` on that same origin. URLs cannot
contain credentials, query strings, or fragments. `searxng_url` is optional:
it names the household's self-hosted search door (for example
`http://<t14s-host>:8092`); empty uses the built-in search fallback. `model` is only the
requested alias sent through Powergate; it is not an endpoint selector or a
gate bypass. Session-request overrides are restricted to voice/audio
presentation, never runtime URLs or policy.

Configuration is strict: unknown keys, malformed sections, unsupported schema
versions, and unsafe runtime selectors are errors, not ignored settings. A few
older fields (`language`, `voice.brain`, `voice.tts`) are accepted only at the
current safe defaults; they do not select runtime components and are omitted
from the effective configuration. `voice.asr: "auto"` is likewise a legacy
value and resolves to `local`. A config reload affects new sessions; each
active session keeps the validated snapshot it started with. The session
service's control socket is managed internally and cannot be chosen in the
user file or per-session overrides.

After editing, check the exact configuration and effective values with:

```bash
fluxibri service validate
fluxibri service config
fluxibri service reload
```

For schema errors, the daemon keeps failing closed; use the printed field,
correct the file, validate, then reload or restart the session service.

For standalone development and compatibility, the voice server can also be
started directly:

```bash
cd /path/to/fluxibri_core/voice && GATE_URL=http://127.0.0.1:8091 ./talk.sh
```

Speak into the microphone; you speak first, and a pause of about one second
ends your turn. While you wait, the status line names the stage - Günther
denkt nach, sucht im Netz, liest eine Quelle, antwortet - instead of only
showing a microphone meter. **Ctrl+C** ends the voice mode: from the menu you
land back in the menu, from a direct `fluxibri voice` you land back in the
shell; `q`, `Esc` or Ctrl+D work too. The conversation stays saved for
`[r] Fortsetzen`, and the question and answer stay in the terminal
scrollback. The live preview and scrollback wrap at word boundaries within
the available terminal width whenever a word fits on one line. After a voice
session the menu asks once whether the last answer
was good (`g`/`s`/Enter); the same label can be given later with
`fluxibri feedback gut` or `fluxibri feedback schlecht` - that explicit label
is what a future model router learns from. What the assistant can do:

- **Listen and answer** — speech recognition, the language model, and the
  speaking voice can run on separate devices. Powergate determines which
  language model can run. Fluxibri validates the model's reply before
  speaking it. Tool progress can be heard while the turn is still running.
  If the local recognizer returns no words, a development build can retry the
  submitted audio on the configured Pi recognizer. Günther can ask about an
  unclear constraint before answering.
- **Remember things** — "Remember that the tomatoes are red" goes into the
  house's shared memory, the same store used by text requests.
- **Write and read notes** — "Write milk and bread in the shopping note."
- **Search the web** — "Search the web for who the chancellor is." The
  household's self-hosted search door when one is configured, otherwise the
  built-in public fallback. Fluxibri uses search previews to find pages. The
  answer uses the text and address of a page it could read. If you ask for a
  note with the research, the write step follows a successful page read.
- **Read the energy status** — "How much surplus do we have?" asks Powergate.
  In development mode Fluxibri labels the simulation. The energy menu shows
  the simulated readings separately. If a voice session loses its grant,
  the runtime sends a spoken goodbye when the connection is still open.

To test without a microphone, run `python3 scripts/voice_probe.py --seconds 20`
from the repository. It sends a question as an audio file and saves the answer
as a WAV file for `afplay`.

> **Development mode:** `POWERGATE_MODE=off` gives the gate a simulated sun so
> everything can be tested without waiting for the weather. Enable it with
> `fluxibri dev on` (or `make dev-on`), and return to real solar gating with `fluxibri dev off` (or `make dev-off`).
> Development mode grants 120-minute voice sessions and bypasses the energy
> gate; it is not a measurement of real solar operation.

## Daily operation

- **Do not start `make up` alongside the installed services.** They start
  automatically at login. `make up` is for trying things without an
  installation; two processes cannot own the same port.
- **The demo plant lives a real day**: solar surplus during daylight, darkness
  and honest refusals at night. Once the real plant is connected, the gate
  shows real values.
- **Logs** are in `~/Library/Logs/` (`vision.log`, `powergate.log`,
  `plant-sim.log`, `fluxibri-sessiond.log`) when the doctor leaves questions
  open.

## Tasks for later

Things that do not need to finish immediately (summaries, backup checks) can
be queued as files in `tasks/`:

```bash
cp tasks/examples/digest.json.example tasks/001.json
```

The task runner starts as soon as the sun permits. Leaving a task overnight
does no harm; it simply waits. Finished tasks are moved to `tasks/done/`,
with answers saved under `tasks/results/`.

The command does this without manual file editing:

```bash
fluxibri task "Summarize my notes"
```

## Review memories

This workflow is available in the development checkout. Check the
[published version and development status](prd.md#published-and-development-versions)
if an installed `fluxibri` command lacks the memory menu.

Choose **[m] Erinnerungen** in the terminal to review a saved conversation,
a household note, or the result of a scheduled reflection. The command
line accepts the same sources.

```bash
fluxibri memory review --session s_0123456789ab
fluxibri memory review --session s_0123456789ab --turn turn-14
fluxibri memory review --note "Waste collection.md"
fluxibri memory review --task 1
```

Conversation reviews use saved user statements. Each proposal displays the
exact excerpt and any existing fact it would replace. Type the confirmation
shown for that item to save it. Enter skips the item and `q` ends the review.
Piped output can show a preview. Approval requires an interactive terminal.
If another change has superseded the displayed fact, prepare a new review.

Preparing proposals uses a local background request through Powergate.
Reviewing a completed task uses its stored proposals. A scheduled
`"kind": "reflect"` task uses the day's recorded prompts and saves its
proposals under `tasks/results/`.

Export the active facts to a new directory. The OKF 0.3 Markdown bundle is
private and portable. It includes local source-reference labels. Exact
quotes, earlier fact versions, and the conversation journal stay in the
local memory store. Keep that store to retain review history.

```bash
fluxibri memory export ~/fluxibri-knowledge
python3 /path/to/knowledge-compiler/scripts/vault_lint.py ~/fluxibri-knowledge --strict
python3 /path/to/knowledge-compiler/scripts/vault_query.py "Papiertonne" --vault ~/fluxibri-knowledge
```

The last two commands use the upstream tools reviewed with synthetic exports.
[Knowledge Compiler v1.4.2](https://github.com/GoogleCloudPlatform/knowledge-compiler/tree/v1.4.2)

## Connect the inverter

One line in one file:

```bash
nano ~/.fluxibri/powergate.env        # or any editor
```

Point `ENERGY_ENDPOINT=...` at your plant's address. Its required format and
how to check it are in [power-signals.md](power-signals.md). Then retire the
demo plant:

```bash
python3 scripts/setup.py --uninstall-gate   # remove demo plant
python3 scripts/setup.py --install-gate     # restart the gate with the real plant
```

## When something does not work

```bash
fluxibri doctor
```

The doctor asks every participant in turn and says at the end what to do. The
three most common cases:

| What you see | What it means |
|---|---|
| "too little solar power" | Night or cloud — ask later; that is the concept |
| "daily budget exhausted" | Background tasks reached their daily limit; continue tomorrow |
| first answer takes a long time | Models are loading, up to a minute; later answers are faster |

The technical documentation covers editor integration, Raspberry Pi, Jetson,
ThinkPad workers, and privacy. Start with
[install.md](install.md).
