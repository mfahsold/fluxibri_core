---
title: Use the local voice and text assistant
description: Talk to Fluxibri's local voice assistant, ask by text on your Mac, reopen saved notes and queue tasks for solar surplus.
updated: 2026-12-15
---

# Fluxibri — the simple guide

If Fluxibri is already set up in your home, open Terminal on the Mac and
type `fluxibri`. Its first screen tells you whether you can speak or type a
question right now. Fixed controls are in English and the default voice speaks
German.

| I want to… | Start here |
|---|---|
| Ask a quick question | Press `2` or click the sun icon in the Mac menu bar. [Ask questions](#ask-questions) |
| Speak instead of typing | Press Enter in the terminal menu. [Talk to the house](#talk-to-the-house) |
| Understand why the house is waiting | Press `3`. [When something does not work](#when-something-does-not-work) |
| Leave a task for a sunny period | Press `4`, then `n`. [Tasks for later](#tasks-for-later) |
| Find something I saved | Press `v` for conversations and notes, or `4` for queued task results. [Find a saved result](#find-a-saved-result) |

## What is it?

Fluxibri lets you use the computers in your home to answer questions. In
a home with solar panels, it checks whether there is enough spare power
for each request. Speaking, answering a short question and writing a longer
text can need different amounts. Your installation can also allow small
text questions on a battery buffer or at a low electricity tariff.

The model runs on your own devices. Saved conversations and household notes
stay on your installation. Asking for current public information can send
search terms to search providers and fetch pages from outside the home.
[How Fluxibri works](vision.md)

## Installation

For a first installation, start with the [0.0.2 release](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.2). The [status and roadmap](prd.md) lists which features are still in development.

The reference installer is for a Mac with Apple Silicon. If someone already
maintains Fluxibri for you, use the menu on the configured Mac. To set it up
yourself, install Apple's command line tools with `xcode-select --install`
if they are missing, then run these commands in Terminal.

```bash
git clone --branch v0.0.2 --single-branch https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh
```

The installer sets up per-user services, asks before downloading the model
packs and finishes with a system check. A new installation starts with a
simulated solar day. To see the readings from your home, the person who
maintains the installation needs to connect the inverter's data source.
Keep the checkout in place after installation. If the command is missing,
open a new terminal window. Use `fluxibri doctor` to check which services
are ready, including the ones needed for voice.
[Mac requirements and optional workers](install.md#workstation-macos-apple-silicon)
· [Connect the inverter](#connect-the-inverter)

## Ask questions

Open the sun icon in the menu bar, type your question and press Enter. In
the terminal menu, choose `2`. For a first try, ask in German for three
meal ideas using ingredients you name. This gives the model the information
it needs without a web search. For current household solar readings, ask how
much spare power the house has now.

You can paste several lines into the terminal editor and press Enter once
to submit them together. Shift+Enter or Ctrl+J adds a line. After an
answer, `k` in the main menu copies the latest text, with its original
line breaks and indentation. If an answer reached its length limit,
Fluxibri labels it as partial.

### Ask about a file

For a letter, a table or a receipt, choose `2`, type what you want to find
and drag the file from Finder into the terminal input. Check that the input
contains its path before sending. Plain text and CSV work directly. A PDF
with selectable text requires the local PDF tool `pdftotext`, and reading printed
words in a photo requires Tesseract. The answer's
receipt describes what was read. A long document can be limited to an
excerpt, so check that it includes the passage you need.
[Supported documents and limits](user-journey.md#j-hand-over-a-document-from-disk)

### Find a saved result

| What you saved | How to get back to it |
|---|---|
| A note you asked Fluxibri to write | After the save confirmation, press Enter to read it, `o` to open it or `k` to copy it. Later press `v` in the main menu, choose the conversation and enter `/results`. |
| An answer in a conversation | Press `v`, select the conversation, and enter `/copy-message` to choose a message. |
| A job you left for later | Press `4` and enter the number from the finished results list. Press `k` to copy the opened result. |

After Ask confirms a note, choose **Open note** on the result. In the Mac
menu bar, open **Conversations** and select a saved conversation.
Its note menu shows the files Fluxibri confirmed, and **Resume work** continues
an unfinished dossier. If a voice request times out, the conversation displays
the failed turn. **Try again** sends its saved question when there is no
tracked work. Open **Tasks** to submit a background request or read
a finished result. Use the **Copy** button or press **⌘⇧C** to copy the
displayed answer, conversation, note or task result. To copy an excerpt,
select it and press **⌘C**. In a shell, `fluxibri chats SESSION_ID` and
`fluxibri tasks TASK_ID` show the selected records.

To save research, ask Fluxibri to read a specific public URL and write a
note about it. If the connection drops, choose `r` to continue the
unfinished work. Once a page has been successfully read and saved with the
task, Fluxibri can continue at the writing step. Long dossiers keep each
confirmed section. If a conversation ends before the dossier is complete,
ask to continue the same task. You can reopen a finished note even during
an energy pause.
[Research and writing across turns](operations.md#resume-research-and-writing-in-text-or-voice)

## Talk to the house

Press Enter in the main menu to start the microphone, or run `fluxibri voice`.
Günther is the default German-speaking assistant. Wait until the terminal
invites you to speak, then ask your question and pause. The status line
shows when Fluxibri is listening, looking something up or speaking. In the
default mode, wait until the microphone opens again before your next turn.

Press Ctrl+C to finish. From the menu this takes you back to the menu.
The conversation stays saved. Press `r` to continue it later. If several
conversations are available, pressing Enter in the picker selects the
newest. Starting voice again checks the current energy allowance.

```bash
fluxibri voice --list-sessions    # show saved conversations
fluxibri voice --resume           # resume the most recent one
```

After a voice conversation the menu offers an optional rating for the
last reply. You can also give it later with `fluxibri feedback gut` or
`fluxibri feedback schlecht`.

An operator can test a listening voice server with a recorded question.
Supply its audio socket and a raw 48 kHz mono float32 recording to
`python3 scripts/voice_probe.py --socket /path/to/voice.sock --turn input.f32`.
The probe waits for turn completion and saves a 48 kHz mono PCM WAV reply.
Checking the physical microphone and speaker is a separate step.
[Voice and energy acceptance](operations.md#acceptance-evidence)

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

To leave something for later, press `4` in the terminal menu and then
`n`. Give the task enough context to stand on its own. For example, include
the ingredients when you ask for a meal plan. Fluxibri assigns a number.
Return to `4` to see which jobs are waiting and which have results. Enter
the number under finished results to read the answer. You can close the
menu while the job waits.

The task list shows whether the scheduler is stopped, waiting for solar
power, or running a task. On the Mac, use `fluxibri scheduler start` to
run it while logged in, and `fluxibri scheduler stop` to stop it. On other
hosts or in a terminal foreground, the operator can run `make agent`.
The command-line equivalent of
adding a task is `fluxibri task "Suggest three meals using potatoes and beans"`.
Completed answers are stored in `tasks/results/`, and completed task
requests in `tasks/done/`.

## Review memories

This workflow is available in the development checkout. Check the
[published version and development status](prd.md#published-and-development-versions)
if an installed `fluxibri` command lacks the memory menu.

Press **m** in the terminal to review a saved conversation,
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

## Personal voice settings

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

## Connect the inverter

The installer supplies a simulated plant for trying the system. To use
real readings, the operator needs a local service that can report the
inverter's production, household demand and battery level in the expected
format. Check that source first. [Power signal format and exporter check](power-signals.md#writing-an-exporter)

Set `ENERGY_ENDPOINT` in `~/.fluxibri/powergate.env` to the verified
exporter's address. From the checkout, run
`python3 scripts/setup.py --install-gate` to reload the services, then
`fluxibri status`. Compare the displayed readings with the real plant.
The operator can verify the gate and exporter together using the
[operations runbook](operations.md#acceptance-evidence).

## When something does not work

| What you see | What to do |
|---|---|
| Voice has to wait but text is available | Ask by typing, or try voice again after the suggested interval. |
| Too little solar power for this task | Leave it under `4` if it can wait. A retry time tells you when to check again. |
| Missing or outdated plant readings | Ask the operator to check the inverter connection. The gate needs a fresh reading before it can grant work. |
| A task stays in the queue even on a bright day | Check the background allowance in the energy view and ask whether the scheduler is running. |
| A saved note is missing | Open the original conversation under `v` and look for the save confirmation. If you see a source read and a pending write, use `r` to continue. |
| The local service is unavailable | Run `fluxibri service start`. If the problem persists, run `fluxibri doctor` and share the failing check with your operator. |

The doctor checks the installation. Press `d` in the terminal menu or
run `fluxibri doctor` from Terminal. [Installation and operator setup](install.md)
