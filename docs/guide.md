---
title: Use the local voice and text assistant on a Mac
description: Ask Fluxibri by voice or text, attach a file, find a saved note and queue a task for the next period of solar surplus.
updated: 2026-12-17
search:
  boost: 1.4
---

# Fluxibri — the simple guide

If Fluxibri is already set up in your home, click **☀ Fluxibri** in the Mac
menu bar or open Terminal and type `fluxibri`. You can check whether there is
enough power before asking a question. Controls are in English and the default
assistant speaks German.

On the Mac, drag the Fluxibri title bar to move the window. Close it with
the red button or `⌘W`, and minimize it with the yellow button or `⌘M`.
Click **☀ Fluxibri** to return to your conversation and draft.

| I want to… | Start here |
|---|---|
| Ask a quick question | Press `2` or click the sun icon in the Mac menu bar. [Ask questions](#ask-questions) |
| Speak instead of typing | Select **Start voice** or press Enter in the terminal menu. [Talk to the house](#talk-to-the-house) |
| Understand why the house is waiting | Press `3`. [When something does not work](#when-something-does-not-work) |
| Leave a task for a sunny period | Open **Tasks** or press `4`, then `n` in the terminal. [Tasks for later](#tasks-for-later) |
| Find something I saved | Press `v` for conversations and notes, or `4` for queued task results. [Find a saved result](#find-a-saved-result) |
| Create a 3D object | Choose **3D** in Ask or open `b` in the terminal on a configured installation. [Make a 3D design](#make-a-3d-design) |
| Try Photo Booth | Send `/cheese` on a Mac. [Take or preview a photo](#photo-booth-on-the-mac) |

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

Start with the [Apple Silicon installation guide](install.md#workstation-macos-apple-silicon)
to install [Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3).
The installer sets up per-user services, asks before downloading the model
pack and finishes with a system check. Keep the checkout in place after
installation. If `fluxibri` is missing after setup, open a new Terminal
window. Run `fluxibri doctor` to see which services are ready.
A new installation uses simulated solar readings. The person maintaining it
can connect the inverter later.
[Connect the inverter](#connect-the-inverter)

In the development version, **Simulation** indicates that Powergate is using
demo readings with the energy rules active. **Development mode** indicates
that the operator has bypassed the ordinary energy thresholds. Choose
**More → Getting started** in the Mac app or `5` in the terminal menu for the
first steps.

The energy indicator shows what the current power budget can admit. **Voice
needs setup** means the gate has no voice route. **Ask and Voice need Pi**
means the session service cannot find its configured Pi executable. Choose
**More → Diagnostics** in the Mac app, press `d` in the terminal menu or
run `fluxibri doctor` from Terminal. When power is low, you can leave a text
request in **Tasks** for the scheduler.

## Ask questions

Open the sun icon in the menu bar, type your question and press Enter. In
**Ask**, your questions, answers and voice transcripts appear in one
scrollable conversation. In the terminal menu, choose `2`. For a first try,
ask in German for three meal ideas using ingredients you name. To check the
current household solar readings, ask how much spare power the house has now.

You can paste several lines into the terminal editor and press Enter once
to submit them together. Shift+Enter or Ctrl+J adds a line. After an
answer, `k` in the main menu copies the latest text, with its original
line breaks and indentation. If an answer reached its length limit,
Fluxibri labels it as partial.

In the Mac app, status messages wrap below the conversation. Every speech
bubble has its own **Copy** and **Share** buttons; Copy keeps the raw
Markdown/LaTeX and safe source links, and Share opens the macOS sharing
menu. Scroll inside a long message to read the rest. Hover over a shortened
attachment name or active microphone name to see the full name.

### Ask about a file

In the Mac menu bar, select **Ask** and use the paperclip, drag a file from
Finder into the conversation, or paste a copied image into the message
field. You can attach one file per message. Images have a preview before
sending and stay visible alongside the question. Use the × to remove the
attachment before sending. With an empty message, **Ask** reads the text
in an attached image or summarizes an attached document.

If a file is outside the approved folders, open **More → Diagnostics** in
the Mac app or run `fluxibri service config` in Terminal to see the list.
To give Fluxibri access to an additional local folder, add its absolute
path to `documents.roots` in `~/.fluxibri/config.json` and run
`fluxibri service reload`. Choose the file again after reloading. The
home, temporary and mounted-volume folders are included by default.

Ask “Beschreibe dieses Bild” to get a description of a JPEG, PNG or WebP
from the local vision worker. Ask “Lies den Text im Bild” to extract
printed text with OCR. Describing an image uses the vision power budget.

In the terminal, choose `2`, type what you want to find and drag the file
from Finder into the input. Check that the input contains its path before
sending. Plain text and CSV work directly. A PDF
with selectable text uses the local PDF tool `pdftotext`; scanned or image-only
PDFs fall back to bounded page OCR with `pdftoppm` and `tesseract` (up to 8
pages). Reading printed words in a photo requires Tesseract. The answer's
receipt describes what was read. A long document can be limited to an
excerpt, so check that it includes the passage you need.
[Supported documents and limits](user-journey.md#j-hand-over-a-document-from-disk)

In the development version, a citation such as `[D2]` can identify a PDF
page or a row in a table. Stay in the same conversation and ask
“Wann ist dieselbe Rechnung fällig?” to refer to the document again in Ask
or Voice. Reattach a file if you want to use an edited copy. With the optional
converter set up, you can also attach Word, Excel and PowerPoint files.
[Optional Office document reader](install.md#optional-office-document-reader)

### Check a recommendation

Ask for places to visit or for current events, for example which Christmas
markets are worth visiting in Hamburg. Fluxibri can include numbered
sources for venues, dates and opening hours and add a relevant photo or
video link from a publisher. Open a source to check the original page.
The Mac app shows a small image preview when the publisher supplies a
downloadable rendition within the preview budget.
The terminal shows the source and media links. Open a video to play it.

The same source links are available when you reopen the conversation.
Ask for an answer without web search when you want to keep the turn local.

### Open a 3D map

When a read source supports a location named in the answer and it is in
the installed map area, the Mac can show a small 3D excerpt below the reply.
Ask for the answer without a map or without images to hide that part. Enter
`/map Rathausmarkt Hamburg; Jungfernstieg Hamburg` in Ask to add a map to the
conversation directly. Use **3D map** on the excerpt for the interactive view,
then drag to turn it and scroll to zoom. Street and building shapes come from the
installed local map. Buildings with missing height data use estimated
heights.

From the terminal, `fluxibri map "Rathausmarkt Hamburg" "Jungfernstieg Hamburg"`
prints the resolved locations. Add `--open` to open the interactive map on
the Mac. [Set up local map data](operations.md#run-local-3d-maps)

### Photo Booth on the Mac

Photo Booth needs the current Mac app and macOS 14 or later. Send `/cheese` or `📸` as the whole message in Ask.
The controls appear in the current conversation. You can also hold
**Option** and click **☀ Fluxibri** to open them in Ask. Choose **Camera**,
check the live preview and choose **Take photo**, or choose **Open photo…**
or drop an image onto the card. **Stop camera** closes the live preview.
Once the cutout is ready, it appears beside the original.
If the photo contains several subjects, click one in the original or use
the numbered control beside **Original** to cycle through them.
In **Save**, choose **Original photo…** for the full photo or
**Transparent cutout…** for a PNG at the source resolution.

**T-shirt print** is selected when the booth opens. Choose **Generate**
for a design inspired by the photo, or enter an optional direction such as
“a two-colour retro club shirt for dark fabric”. Fluxibri reads the scene,
writes a short slogan and restyles the selected subject as a print motif.
The preview shows the illustration, slogan and Lixity mark on a matching
garment colour. **Save → Print PNG…** exports transparent artwork at 3600 × 4800
pixels, with 300 dpi metadata for a 12 × 16 inch print.

Select **Portrait** for the portrait workflow. Describe a style
to render a background. **Style subject too** adds a separate render for
the cutout. The portrait export has a 4096-pixel long edge.
When energy or the worker is unavailable, the booth shows why the render is
waiting and when it will check again. You can cancel a waiting render. A 3D
task on another device can run at the same time if both workers are available
and there is enough energy. Queued image requests and recent results stay in
the running session service. Save any image you want to keep before closing
the booth.
[Optional image worker setup](operations.md#run-the-optional-mac-image-worker)

In the terminal menu, enter `/cheese` or `📸` at the menu or Ask prompt.
You can also use `/cheese` while viewing a saved conversation. The booth
returns to the text you were viewing when you quit. From a shell, run
`fluxibri photo` to open the same terminal booth. Press Enter and confirm the
camera in the Fluxibri dialog on the Mac. Allow access for Fluxibri if macOS
asks. The live preview appears in the terminal. Press Enter again to take
the photo, or enter `q` to close the camera. If macOS has denied access,
the booth offers **Camera settings** and **Open photo**. Existing photos can be previewed
without opening the camera. Camera, preview and cutout work locally without
the image worker. Generating a print or portrait needs Powergate and the
image worker. A print also needs a generative vision worker to read the photo.

```bash
fluxibri photo --capture original.png
fluxibri photo --preview original.png
fluxibri photo --input original.png --cutout subject.png
fluxibri photo --input original.png --shirt --output shirt.png
fluxibri photo --input original.png --style "a 1930s alpine travel poster" --output portrait.png
```

### Find a saved result

| What you saved | How to get back to it |
|---|---|
| A note you asked Fluxibri to write | After the save confirmation, press Enter to read it, `o` to open it or `k` to copy it. Later press `v` in the main menu, choose the conversation and enter `/results`. |
| An answer in a conversation | Press `v`, select the conversation, and enter `/copy-message` to choose a message. |
| A job you left for later | Press `4` and enter the number from the finished results list. Press `k` to copy the opened result. |

After Ask confirms a note, choose it from **Open note…**. In the Mac
menu bar, open **Conversations** and select a saved conversation.
Its note menu shows the files Fluxibri confirmed, and **Resume work** continues
an unfinished dossier. If a voice request times out, the conversation displays
the failed turn. **Try again** sends its saved question when there is no
tracked work. Open **Tasks** to submit a background request or read
a finished result. Use the footer **Copy** button or press **⌘⇧C** to copy the
displayed answer, conversation, note or task result; use a bubble's own Copy
or Share button to copy or share that message. To copy an excerpt,
select it and press **⌘C**. In a shell, `fluxibri chats SESSION_ID` and
`fluxibri tasks TASK_ID` show the selected records.

### Save a note from a public source

When text requests are available, ask Fluxibri to read a visitor page and
save a short note. For example, enter this in Terminal:

```bash
fluxibri "Lies https://www.deutsches-museum.de/museumsinsel/besuch/oeffnungszeiten und schreibe ein kurzes Dossier zum Museumsbesuch."
```

Once Fluxibri has saved the source, it can continue at the writing step.
Use **r** or ask it to continue the museum dossier in the same profile.
Long dossiers keep their completed sections. After the save confirmation,
open the original conversation with **v** to read or copy the note.
[Research and writing across turns](operations.md#resume-research-and-writing-in-text-or-voice)

## Talk to the house

In the Mac menu bar, select **Start voice**. The voice card shows when
Fluxibri is listening, hears you speaking, transcribes, thinks or speaks.
Choose an input before starting Voice. During Voice, the card shows the
microphone in use and its input level. If automatic listening misses your
speech, choose **Record**, speak, and select **Send turn** in the same card.
Choose **Mute mic** to pause the microphone and **Unmute mic** to resume.
Muting discards any recording still waiting to be sent. A reply already in
progress continues, and the conversation stays open.
Choose **Stop voice** to end the session.

Press Enter in the main menu to start the microphone, or run `fluxibri voice`.
Fluxibri Voice is the default German-speaking assistant. Wait until the terminal
invites you to speak, then ask your question and pause. The status line
shows when Fluxibri is listening, looking something up or speaking. In the
default mode, wait until the microphone opens again before your next turn.
During the conversation, press `m` to mute or unmute the microphone.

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

With automatic speech enabled, Fluxibri chooses between **Economy voice**
and **Quality voice** per turn. The Mac shows the voice beside the microphone
level. The terminal includes it in the live status. Both show the voice
that spoke. Voice can pause if the remaining energy is below the admission
floor. End Voice and start a fresh conversation after a setup change. A
resumed conversation keeps the speech workers it was originally given.
[Automatic speech setup](operations.md#configure-two-speech-tiers)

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
a task ID to see its current status or answer. Use `l` to return to the
list. You can close the menu while the job waits.

The task list shows whether the scheduler is stopped, waiting for solar
power, or running a task. On the Mac, use `fluxibri scheduler start` to
run it while logged in, and `fluxibri scheduler stop` to stop it. On other
hosts or in a terminal foreground, the operator can run `make agent`.
The Mac's **More** menu groups Settings, Diagnostics and Quit.
The command-line equivalent of
adding a task is `fluxibri task "Suggest three meals using potatoes and beans"`.
Completed answers are stored in `tasks/results/`, and completed task
requests in `tasks/done/`.

### Compare two receipts

Open **Tasks** on the Mac and use the paperclip to select two files. Both
filenames appear beside **Queue**. Choose **Queue** to give the comparison
a task ID. In the terminal menu, use
**Tasks → r** and enter the two local paths. For scripts, submit and reopen
the same job from the command line.

```bash
fluxibri task --receipts "$HOME/Documents/Receipt A.pdf" "$HOME/Documents/Receipt B.pdf"
fluxibri tasks
```

Open the ID printed at submission. The task shows how many receipts have
been checked. If solar power drops between receipts, leave it in the queue.
The scheduler keeps the first checked receipt and picks up the missing one
when the next request can run. The result gives the total and the earliest
payment date. Identical receipts, conflicting values, credit notes,
different currencies and unreadable fields are flagged for review. Use
short receipts with a visible issuer and number, plus a labelled positive
total, currency and payment date in the German or English receipt text.
The compared text is saved privately when you queue the job, so moving a
selected file afterward does not affect the result.

## Make a 3D design

When 3D is configured, select **3D** in Ask or press `b` in the terminal menu.
Describe one object using its shape, dimensions and material. For example,
ask for a square chocolate bar, 100 mm wide and 10 mm thick, with 16 raised
squares in a four-by-four grid. You can attach one PNG or JPEG as a
reference. Submit the design to get a task ID, then reopen it under **Tasks**.
The status card explains the current step. While the task is waiting, it shows
the reason and the next retry when known. The task persists when you close the
app. A successful export offers a preview and the GLB.
The editable Sand3D source is available even if export fails.

```bash
fluxibri 3d create 'A closed box, 40 by 30 by 20 millimeters'
fluxibri 3d list
fluxibri 3d status TASK_ID
fluxibri 3d export TASK_ID model box.glb
```

Use the share action on a task or `fluxibri 3d share TASK_ID` to let a local MCP
client read that task. You can revoke sharing from the same control. References
and outputs stay in the private task directory. Export writes to the location
you choose. [Operator setup](operations.md#run-the-optional-3d-worker)

## Review memories

This workflow is available in the development checkout. Check the
[published version and development status](prd.md#published-and-development-versions)
if an installed `fluxibri` command lacks the memory menu.

Say or type “Was steht in meinem Gedächtnis zur Papiertonne?” to look up
saved household facts and relevant conversations. Include a full date to
look up what was recorded by that day. Say “ohne Gedächtnis” to leave the
saved memories out of the request.

For a question about saved memories only, choose **More → Settings → Saved
memories only** in the Mac app or **m → Ask saved memories** in the terminal.
On the Mac, the **More** button reads **Memory only** for your next typed question.
The **×** beside the input returns to regular Ask and keeps the text you typed.
Fluxibri answers from local memory. Web searches and memory changes are
disabled for that question. After the answer, the Mac app returns to regular
Ask. The question and reply can appear in Conversations, where a retry keeps
the original memory scope. You can also use the command line.

```bash
fluxibri ask --memory-only "Wann wird die Papiertonne geleert?"
```

Search directly in the terminal without running a model. Each match shows
its local evidence reference and the recorded date when available.

```bash
fluxibri memory search "Papiertonne"
fluxibri memory search "Papiertonne" --as-of 2024-02-01
```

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
      "persona": "default",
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
`persona` may be `default` (aliases `assistant`, `fluxibri` or `voice`) or a custom system-prompt string. Worker URLs must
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

Start a voice session from the Mac menu-bar app or with `fluxibri voice`;
both use the per-user session service, which owns the voice process and the
Powergate grant. A second standalone voice server entry is not installed.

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

Away from home, open **More → Settings → Network**, choose **w · Network**
in the terminal menu, or run `fluxibri network check`. A connected
Tailscale client can still have an unreachable worker. The check shows
the difference and indicates when saved settings still need to be applied.
[Set up Tailscale addresses](install.md#connect-over-tailscale)

| What you see | What to do |
|---|---|
| Voice has to wait but text is available | Ask by typing, or try voice again after the suggested interval. |
| Too little solar power for this task | Leave text work under **Tasks** or `4` in the terminal if it can wait. For a queued 3D design or Photo Booth render, its status shows the reason and the next check when available. |
| The voice still sounds like the previous worker | Start a new Voice session. If the voice remains the same, ask the operator to verify the configured synthesis worker. |
| Missing or outdated plant readings | Ask the operator to check the inverter connection. The gate needs a fresh reading before it can grant work. |
| A task stays in the queue even on a bright day | Check the background allowance in the energy view and ask whether the scheduler is running. |
| A saved note is missing | Open the original conversation under `v` and look for the save confirmation. If you see a source read and a pending write, use `r` to continue. |
| The local service is unavailable | Run `fluxibri service start`. If the problem persists, run `fluxibri doctor` and share the failing check with your operator. |

The doctor checks the installation. Press `d` in the terminal menu or
run `fluxibri doctor` from Terminal. [Installation and operator setup](install.md)
