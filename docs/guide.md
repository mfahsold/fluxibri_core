---
title: Use the local voice and text assistant on a Mac
description: Ask Fluxibri by voice or text, attach a file, export documents locally, collaborate in EdgeEver side by side, and queue tasks for solar surplus.
updated: 2026-12-27
search:
  boost: 1.4
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Household Guide</div>
  <h1>Using Fluxibri <span>at home</span> — simply.</h1>
  <p>Ask by voice or text, attach a photo or bill, export clean documents, work side by side in EdgeEver notebooks, and leave tasks for the next sunny hour — zero technical background needed.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#ask-questions">Ask Questions</a>
    <a class="fx-btn fx-btn-secondary" href="#talk-to-the-house">Talk to the House</a>
    <a class="fx-btn fx-btn-secondary" href="#work-side-by-side-in-edgeever">EdgeEver Workspace</a>
    <a class="fx-btn fx-btn-secondary" href="#tasks-for-later">Tasks for Sunny Hours</a>
  </div>
</div>

If Fluxibri is already set up in your home, click the **Fluxibri** hummingbird icon in the Mac menu bar or open Terminal and type `fluxibri`. You see right away whether the house has enough solar power before asking a question. Controls are in English and the default assistant speaks German. Drag the window by its title bar to move it, close it with `⌘W`, or minimize it with `⌘M`; click **Fluxibri** in the menu bar anytime to return to your draft.

| I want to… | Start here |
|---|---|
| **Ask a quick question** | Click **Fluxibri** in the menu bar or press `2` in Terminal. [Ask questions](#ask-questions) |
| **Speak instead of typing** | Select **Start voice** or press Enter in Terminal. [Talk to the house](#talk-to-the-house) |
| **Work in shared notebooks** | Open **More → Workspace (EdgeEver)…** to dock your notebook side by side. [EdgeEver Workspace](#work-side-by-side-in-edgeever) |
| **Export a note to DOCX, PDF, XLSX or diagram** | Ask Fluxibri to export any saved note to `~/.fluxibri/exports/`. [Export documents locally](#export-documents-locally) |
| **Understand why the house is waiting** | Check the solar bar at the top of the window or press `3`. [When something does not work](#when-something-does-not-work) |
| **Leave a task for a sunny period** | Open **Tasks** or press `4`, then `n` in Terminal. [Tasks for later](#tasks-for-later) |
| **Find something I saved** | Open **Conversations** (`v`) for chats and notes, or **Tasks** (`4`) for queued results. [Find a saved result](#find-a-saved-result) |
| **Create a 3D object** | Choose **3D** in Ask or press `b` in Terminal. [Make a 3D design](#make-a-3d-design) |
| **Compare or swap local models** | Open **More → Settings → Models &amp; Benchmarks…** or run `fluxibri models`. [Model swaps](operations.md#qualifying-models-and-routing-changes) |
| **Try Photo Booth** | Send `/cheese` on a Mac, or Option-click **Fluxibri** in the menu bar. [Photo Booth](#photo-booth-on-the-mac) |

## What is it?

Fluxibri uses the computers in your home to answer questions, read documents, speak across rooms, and prepare notes. When your home has solar panels, it checks whether enough spare power is available before each request. Short questions, voice conversations, and long reports have different power budgets — and your installation can allow light text questions on a battery buffer or during a low electricity tariff.

Everything runs on your own devices. Saved chats, reviewed memories, notes, and exports stay at home. Only when you ask for current public information does Fluxibri send search terms to the configured search service and read public pages. [Vision & how Fluxibri works](vision.md)

### First start and simulated sun

Follow the [Apple Silicon installation guide](install.md#workstation-macos-apple-silicon) to set up Fluxibri. A fresh installation starts with simulated solar readings so you can try daylight, cloud, and evening behavior right away, and connect a live inverter whenever ready ([Connect the inverter](#connect-the-inverter)).

- **Simulation** — real energy rules running against demo solar readings.
- **Development mode** — ordinary energy limits temporarily disabled by the person maintaining the system.
- **Voice needs setup / Ask needs setup** — the voice worker or local assistant runner is not configured yet.

Open **More → Getting started** (or `5` in Terminal) for first steps, and **More → Diagnostics** (or `fluxibri doctor`) whenever a check needs attention. Do not run `make up` alongside installed services — they already start automatically at sign-in.

## Ask questions

Open **Fluxibri** in the menu bar, type your question, and press Enter (or press `2` in Terminal). Your questions, answers, and voice transcripts stay together in one scrollable conversation. Try asking in German for three meal ideas using ingredients at home, or how much spare solar power the house has right now.

- **Multi-line input:** Paste several lines in Terminal and press Enter once (`Shift+Enter` or `Ctrl+J` adds a line break).
- **Clear, copy, and share:** Use `/clear`, `/new`, or `/reset` to start fresh. Every reply bubble in the Mac app has **Copy** (preserving formatting and verified links) and **Share** buttons; in Terminal, press `k` to copy the latest reply.
- **Short confirmations:** When Fluxibri offers to save a note and you reply *"ja gerne"*, it saves right away instead of asking again.
- **Honest waiting and limits:** While an idle local worker wakes up, the window shows live loading progress. If a reply reaches its length limit, Fluxibri labels it clearly as partial rather than cutting off silently.

### Ask about a file

Click the paperclip (`⌘O`), drag a file from Finder into the chat, or paste a copied image (one file per message):

- **Images (`JPEG`, `PNG`, `WebP`, `TIFF`):** Previewed inline. Ask *"Beschreibe dieses Bild"* for a description or *"Lies den Text im Bild"* to extract printed text.
- **Documents (`PDF`, plain text, `CSV`, `Markdown`, optional Office files):** Selectable-text PDFs are read locally; scanned PDFs fall back to local text recognition (up to 8 pages). Sending a file with an empty message reads image text or summarizes a document automatically.
- **Follow-up references:** Markers like `[D2]` identify a page or table row. Stay in the same chat and ask *"Wann ist dieselbe Rechnung fällig?"* to refer back to the document in Ask or Voice.

If a file sits outside approved folders, check **More → Diagnostics**, add the folder under `documents.roots` in `~/.fluxibri/config.json`, and run `fluxibri service reload`. [Supported documents and limits](user-journey.md#j-hand-over-a-document-from-disk) · [Optional Office document reader](install.md#optional-office-document-reader)

### Check a recommendation and save a note

Ask for local events or places to visit. Fluxibri reads long pages efficiently, includes numbered source links with publisher previews, and flags any link it could not verify. Add *"ohne Websuche"* to keep a turn strictly offline.

To read a public page and save a structured note or dossier:

```bash
fluxibri "Lies https://www.deutsches-museum.de/museumsinsel/besuch/oeffnungszeiten und schreibe ein kurzes Dossier zum Museumsbesuch."
```

Long notes save progress section by section. If solar power drops mid-run, choose **Resume work** in **Conversations** (or press `r` in Terminal) to continue from the last saved section. [Resuming research and writing](operations.md#resume-research-and-writing-in-text-or-voice)

### Export documents locally

Ask Fluxibri to turn any saved household note or table into a local file under `~/.fluxibri/exports/` without uploading anything: **Documents** (`docx`, `odt`, `rtf`, `html`, `pdf`), **Tables** (`xlsx`, `csv`), and **Diagrams** (`svg`, `drawio`).

### Work side by side in EdgeEver

If the optional [EdgeEver workspace](install.md#optional-collaborative-workspace-edgeever) is configured on your network, open **More → Workspace (EdgeEver)…** in the Mac app.

- **Side-by-side docking:** EdgeEver snaps beside the Fluxibri window, matches macOS Light and Dark mode, and starts cleanly without sample clutter. Click **`⇄ Fluxibri`** anytime to realign both windows.
- **Quick toolbar:** **`↻`** reloads, **`Login`** copies your saved Keychain password (then press `⌘V`), **`↗`** opens in your browser, and **`Kommentare`** (`⌘⇧R`) runs pending edits.
- **Notes and mirroring:** Ask *"Kannst du mir eine Notiz für unsere Tour im EdgeEver-Workspace anlegen?"* to create or update notes safely. Finished dossiers, generated images, and 3D exports can mirror straight into your notebook.
- **`@fluxibri` comments:** Add a checklist line such as `- [ ] @fluxibri: kürze Tag 5 auf die Westküste` in any note and click **Kommentare**. Fluxibri finds open items across the notebook, applies the edit locally, and marks it `- [x]`.

### Open a 3D map

When a source mentions a place inside your local map area, the Mac app shows a compact 3D map below the reply. Enter `/map Rathausmarkt Hamburg; Jungfernstieg Hamburg` in **Ask** or click **3D map** to orbit and zoom interactively (`fluxibri map "Rathausmarkt Hamburg" "Jungfernstieg Hamburg" --open` in Terminal). [Set up local map data](operations.md#run-local-3d-maps)

### Photo Booth on the Mac

Photo Booth runs natively on macOS 14+. Send `/cheese` or `📸` in **Ask** — or Option-click **Fluxibri** in the menu bar — to open the inline studio card:

1. **Capture or open:** Choose **Camera → Take photo**, **Open photo…**, or drop an image. Fluxibri isolates the main subject automatically; if several subjects appear, click the one you want.
2. **T-shirt print (default):** Enter an optional style direction (e.g., *"a two-colour retro club shirt for dark fabric"*) and click **Generate**. Preview the motif on a matching shirt color and save transparent **3600 × 4800 px (300 dpi)** print artwork via **Save → Print PNG…**.
3. **Portrait:** Switch to **Portrait**, describe a background style (optionally enabling **Style subject too**), and export up to a **4096 px** long edge.

If solar power or the optional image worker is unavailable, Photo Booth explains why and when it will retry. Terminal users can run `fluxibri photo --capture original.png`, `--shirt --output shirt.png`, or `--style "..." --output portrait.png`. [Optional image worker setup](operations.md#run-the-optional-mac-image-worker)

### Find a saved result

| What you saved | How to get back to it |
|---|---|
| **A household note** | Pick it from **Open note…** in the Mac app, or press `v` in Terminal, choose the chat, and enter `/results`. |
| **An EdgeEver memo** | Open **More → Workspace (EdgeEver)…**, or ask *"Zeige meine EdgeEver-Notizen"*. |
| **A local export (`docx`/`pdf`/`xlsx`/…)** | Open `~/.fluxibri/exports/`. |
| **A reply in a conversation** | Open **Conversations** (**Copy** / **Share** on every bubble), or press `v` and enter `/copy-message` in Terminal. |
| **A background task** | Open **Tasks**, or press `4` in Terminal and choose the task number (`k` copies it). |

Use the footer **Copy** button or `⌘⇧C` on the Mac to copy the active reply, note, or task result. From Terminal, `fluxibri chats SESSION_ID` and `fluxibri tasks TASK_ID` print saved records directly.

## Talk to the house

Select **Start voice** in the Mac menu bar (or press Enter in Terminal / run `fluxibri voice`). The voice card shows the live state — listening, hearing you, transcribing, thinking, or speaking — with the active microphone, level meter, and speech tier (**Economy voice** or **Quality voice**).

- **Manual turn capture:** If room noise or a quiet pause makes automatic listening miss your turn, click **Record**, speak, and click **Send turn**.
- **Mute, stop, and resume:** Click **Mute mic** (`m` in Terminal) to pause listening while a reply finishes cleanly. Choose **Stop voice** (`Ctrl+C`) to end; resume anytime with `fluxibri voice --resume` (`r` in the menu) and rate replies with `fluxibri feedback gut` or `fluxibri feedback schlecht`.

[Automatic speech setup](operations.md#configure-two-speech-tiers) · [Voice and energy acceptance](operations.md#acceptance-evidence)

## Tasks for later

When solar power is low — or when a long report or receipt check can wait for midday surplus — open **Tasks** in the Mac app (or press `4`, then `n` in Terminal, or run `fluxibri task "Suggest three meals using potatoes and beans"`). Include enough context for the task to stand alone. The **Tasks** list shows whether the solar scheduler (`fluxibri scheduler start` / `stop`) is paused, waiting, or running; finished results are saved under `tasks/results/`.

### Compare two receipts

In **Tasks** on the Mac, click the paperclip to pick two receipt files (PDF or text) and click **Queue** (or **Tasks → r** in Terminal):

```bash
fluxibri task --receipts "$HOME/Documents/Receipt A.pdf" "$HOME/Documents/Receipt B.pdf"
fluxibri tasks
```

If solar power drops after the first receipt is read, Fluxibri checkpoints progress and finishes the second on the next sunny window. The result shows the combined total, earliest due date, and flags duplicates, mismatched totals, credit notes, mixed currencies, or unreadable fields.

## Make a 3D design

When the optional 3D worker is configured, choose **3D** in **Ask** (or press `b` in Terminal). Describe one object with clear shape, millimeter dimensions, and material — optionally attaching a PNG or JPEG reference — and queue it (`fluxibri 3d create 'A closed box, 40 by 30 by 20 millimeters'`).

Reopen finished jobs under **Tasks** to preview the render, export the `GLB` model or editable source (`fluxibri 3d export TASK_ID model box.glb`), or enable local sharing (`fluxibri 3d share TASK_ID`). With EdgeEver connected, published 3D jobs can mirror preview, model, and source into your notebook. [Operator 3D setup](operations.md#run-the-optional-3d-worker)

## Review memories

Ask *"Was steht in meinem Gedächtnis zur Papiertonne?"* to query saved household facts (or add *"ohne Gedächtnis"* to ignore saved memory for a turn). See [release status](prd.md#published-and-development-versions) if an older CLI lacks the memory menu.

- **Memories only:** Choose **More → Settings → Saved memories only** (or `fluxibri ask --memory-only "..."`) to answer strictly from saved facts with web search and new writes off.
- **Instant local search:** Run `fluxibri memory search "Papiertonne"` (optionally `--as-of 2024-02-01`) without waking any local AI model.
- **Human review first:** Nothing enters durable memory without your approval. Press `m` in Terminal — or run `fluxibri memory review --session SESSION_ID` or `fluxibri memory export ~/fluxibri-knowledge` — to inspect quotes, approve changes, or export your vault.

## Personal voice settings

Your personal `~/.fluxibri/config.json` controls voice persona, audio devices, and local worker addresses. Updates never overwrite it, and invalid entries are rejected safely:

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

Choose `DE-F` or `DE-M`, `half_duplex` or `full_duplex`, and `local` or `pi` speech recognition; leave audio device strings empty to follow the macOS default. Both `gate_url` and `chat_url` stay local to Powergate (`model` is a logical alias, never a bypass). After editing, run `fluxibri service validate && fluxibri service reload`.

## Connect the inverter

1. Verify a local exporter publishing solar watts, household load, and battery state in the [Powergate signal contract](power-signals.md#writing-an-exporter).
2. Set `ENERGY_ENDPOINT` in `~/.fluxibri/powergate.env` to your exporter URL.
3. Reload the gate (`python3 scripts/setup.py --install-gate`) and compare `fluxibri status` against your inverter display ([acceptance check](operations.md#acceptance-evidence)).

## When something does not work

Away from home, open **More → Settings → Network…**, choose **w · Network** in Terminal, or run `fluxibri network check` to separate Tailscale issues from sleeping workers. [Set up Tailscale addresses](install.md#connect-over-tailscale)

| What you see | What to do |
|---|---|
| **Voice has to wait, but text is available** | Type your question right away, or try Voice again after the suggested wait time. |
| **Too little solar power for this task** | Queue text work under **Tasks** (`4` in Terminal). 3D and Photo Booth cards show the reason and next check time. |
| **The voice still sounds like the previous worker** | Stop Voice and start a fresh session (resumed sessions keep their original speech worker). |
| **Missing or outdated solar readings** | Check the inverter exporter connection — Fluxibri waits safely until fresh readings arrive. |
| **A task stays queued on a bright day** | Confirm `fluxibri scheduler start` is running and spare solar power meets the background threshold. |
| **A saved note is missing** | Open the chat in **Conversations** (`v`); if power dropped after reading a source, click **Resume work** (`r`). |
| **The local service is unavailable** | Run `fluxibri service start`, then `fluxibri doctor` (or press `d` in the menu) to see what failed. |

[Installation and operator setup](install.md)
