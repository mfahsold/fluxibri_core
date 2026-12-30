---
title: Use the local voice and text assistant on a Mac
description: Ask Fluxibri by voice or text, attach a file, export documents locally, collaborate in EdgeEver side by side, and queue tasks for solar surplus.
updated: 2026-12-30
search:
  boost: 1.4
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Household Guide</div>
  <h1>Using Fluxibri <span>at home</span>, simply.</h1>
  <p>Ask by voice or text, attach a photo or bill, and export local documents. Leave heavy tasks for the next sunny hour, or open an optional EdgeEver notebook side by side.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#ask-questions">Ask Questions</a>
    <a class="fx-btn fx-btn-secondary" href="#talk-to-the-house">Talk to the House</a>
    <a class="fx-btn fx-btn-secondary" href="#work-side-by-side-in-edgeever">EdgeEver Workspace</a>
    <a class="fx-btn fx-btn-secondary" href="#tasks-for-later">Tasks for Sunny Hours</a>
  </div>
</div>

After installing Fluxibri, click the **Fluxibri** hummingbird icon in the Mac menu bar or run `fluxibri` in Terminal. The status bar shows right away whether the house has enough solar power to answer. Controls are in English and the default assistant speaks German.

In the Mac app, click the top Power pill to open System Overview, or click Models in the navigation bar to open Models &amp; Benchmarks. Press `⌘K` (or click `⌘K`) for the Command Palette to reach views, settings, EdgeEver, and appearance. Switch between System, Light, and Dark under **More → Appearance** or from `⌘K`. Drag the window by its unified title bar to move it, close it with `⌘W`, or minimize it with `⌘M`. Click **Fluxibri** in the menu bar anytime to return to your draft.

| I want to… | Start here |
|---|---|
| **Ask a quick question** | Click **Fluxibri** in the menu bar, or type directly at the Terminal menu prompt (or press `2`). [Ask questions](#ask-questions) |
| **Speak instead of typing** | Click **Voice** inside the Ask composer, choose **Start voice**, or press Enter in Terminal. [Talk to the house](#talk-to-the-house) |
| **Jump to any action or theme** | Press `⌘K` in the Mac app, or open **More → Appearance**. |
| **Work in shared notebooks** *(optional)* | Open **More → Workspace (EdgeEver)…** to dock your notebook side by side. [EdgeEver Workspace](#work-side-by-side-in-edgeever) |
| **Export a note to DOCX, PDF, XLSX, or diagram** | Ask Fluxibri to export any saved note to `~/.fluxibri/exports/`. [Export documents locally](#export-documents-locally) |
| **Understand why the house is waiting** | Click the solar pill at the top of the window or press `3` in Terminal. [When something does not work](#when-something-does-not-work) |
| **Leave a task for a sunny period** | Open **Tasks** or press `4`, then `n` in Terminal. [Tasks for later](#tasks-for-later) |
| **Find, filter, or delete saved chats and tasks** | Open **Conversations** (`c` in Terminal) for chats and notes, or **Tasks** (`4`) for queued results. [Find a saved result](#find-a-saved-result) |
| **Create a 3D object** *(optional)* | Choose **3D** in Ask or press `b` in Terminal. [Make a 3D design](#make-a-3d-design) |
| **Inspect, pin, or undo saved memories** | Press `⌘K` in the Mac app and open **Memory Inspector**, press `m` in Terminal, or run `fluxibri memory search`. [Review memories](#review-memories) |
| **Compare or reorder local models** | Click **Models** in the Mac app, press `o` in Terminal, or run `fluxibri models`. [Model swaps](operations.md#qualifying-models-and-routing-changes) |
| **Try Photo Booth** *(optional)* | Send `/cheese` on a Mac, or Option-click **Fluxibri** in the menu bar. [Photo Booth](#photo-booth-on-the-mac) |

## What is it?

Fluxibri uses the computers in your home to answer questions, read documents, speak across rooms, and prepare notes. When your home has solar panels or a green grid signal, it checks available power before each request. Short questions, voice conversations, and long reports use different power budgets. Your installation can also allow light text questions on a battery buffer, a clean green grid window, or a low electricity tariff.

Everything runs on your own devices. Saved chats, reviewed memories, notes, and exports stay at home. Fluxibri contacts the web only when you ask for current public information, sending search terms to the configured search service and reading public pages. [Vision & how Fluxibri works](vision.md)

### First start and simulated sun

Follow the [Apple Silicon installation guide](install.md#workstation-macos-apple-silicon) to set up Fluxibri. A fresh installation starts with simulated solar readings so you can test daylight, cloud, and evening behavior immediately. Connect a real inverter or grid exporter whenever you are ready ([Connect the inverter](#connect-the-inverter)).

- Simulation: real energy rules running against demo solar readings.
- Development mode: ordinary energy limits temporarily disabled by the person maintaining the system.
- Voice needs setup / Ask needs setup: the voice worker or local assistant runner still needs configuration.

Open **More → Getting started** (or press `5` in Terminal) for first steps. Run `fluxibri doctor` (or open **More → Diagnostics**) whenever a check needs attention. Do not run `make up` alongside installed services, because installed services already start automatically at sign-in.

## Native OpenUI widgets and desktop click-paths

When an answer compares figures, device telemetry, or options, Fluxibri renders structured OpenUI-Lang v1 widgets alongside regular Markdown. On macOS, `Fluxibri.app` draws native AppKit KPI cards, gradient bar charts, data tables with one-click Copy (TSV/Markdown), callouts, and badges. It uses zero JavaScript and no WebView. In Terminal, live replies and saved chats or notes render as rounded Unicode boxes and proportional bars. Clipboard copy and `--json` keep the raw text, and Voice strips widget blocks before speaking.

<figure class="fx-screen-card fx-screen-card--single" markdown>
![Fluxibri native AppKit OpenUI-Lang widgets](assets/screens/openui-light.png#only-light){ loading=lazy }
![Fluxibri native AppKit OpenUI-Lang widgets](assets/screens/openui-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Native OpenUI-Lang v1 widgets:</strong> AppKit KPI cards, gradient bar chart, Carbon telemetry table with TSV Copy, status callout, and badges rendered with zero JS or WebView.</figcaption>
</figure>

The desktop workspace keeps daily actions one click away without extra toolbars:

- One-click top bar: The unified transparent titlebar keeps the top Power pill clickable to open System Overview, and places a Models button beside `⌘K` and More.
- Calm Ask empty state and inline composer: A new chat (`⌘N`) shows four one-click starter cards for solar status, OpenUI comparisons, queued tasks, and local files. Voice (and Notes, when notes exist) sit inside the composer. The microphone picker and level meter expand only while a voice session runs.
- Searchable Conversations and filtered Tasks: Conversations filters saved threads by keyword (`Filter conversations…`) in a two-column split on wide windows with Continue in Ask, Copy, and Delete. Tasks adds All, Waiting, and Done status pills above the selectable list.
- Visual `fleet` routing priority: Under **Models → Routing &amp; Fleet**, use the `▲` and `▼` rank buttons to reorder `fleet` alias priority (`rank 0` first) before clicking Save &amp; Apply.

<div class="fx-screen-grid" markdown>
<figure class="fx-screen-card" markdown>
![Fluxibri Ask empty state with four starter cards](assets/screens/ask-empty-light.png#only-light){ loading=lazy }
![Fluxibri Ask empty state with four starter cards](assets/screens/ask-empty-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Ask empty state &amp; unified chrome:</strong> Clickable Power pill, 1-click Models button, four starter cards, and inline Voice button inside the composer.</figcaption>
</figure>

<figure class="fx-screen-card" markdown>
![Fluxibri Models Routing and Fleet priority controls](assets/screens/models-routing-light.png#only-light){ loading=lazy }
![Fluxibri Models Routing and Fleet priority controls](assets/screens/models-routing-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Routing &amp; Fleet priority:</strong> Reorder <code>fleet</code> alias ranks with <code>▲</code>/<code>▼</code>, toggle thinking mode per channel, and apply changes through Powergate.</figcaption>
</figure>
</div>

<figure class="fx-screen-card fx-visual-figure" markdown>
![Fluxibri wide Conversations two-column split](assets/screens/conversations-split-light.png#only-light){ loading=lazy }
![Fluxibri wide Conversations two-column split](assets/screens/conversations-split-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Searchable Conversations split:</strong> Filter saved threads by keyword on the left while reading full replies, copying turns, or clicking <strong>Continue in Ask</strong> on the right.</figcaption>
</figure>

### Terminal TUI and CLI shortcuts

Running `fluxibri` in Terminal opens a compact rounded header card with live power readiness, a proportional solar/surplus bar, active device counts, and a two-zone menu:

- Direct question typing: Type any question right at the menu prompt (`Ask directly, or choose [1-4, c, o, f, ?]:`) without pressing `2` first.
- `c` (Conversations): Browse recent threads, filter by `/keyword`, inspect replies with terminal OpenUI rendering, resume (`r`), copy raw Markdown (`k`), or delete (`x`) with confirmation. Legacy `v` and `r` shortcuts still work.
- `o` (Models and Routing): Read passive `models.inventory` channels, `fleet` routes, and pool status in an OpenUI terminal summary without waking sleeping workers.
- `4` (Tasks): Filter queued and finished runs by status (`f`: `all`, `waiting`, `done`) and cancel or delete (`x`) from the same view.
- Unified `runtime.model` default: Both `fluxibri` and direct `harness/ask.py` calls read `runtime.model` from `~/.fluxibri/config.json` automatically (for example `"fleet"`). Missing config falls back safely to `"agent"`, and `--model` or `FLUXIBRI_ASK_MODEL` still overrides it.

## Ask questions

Open **Fluxibri** in the menu bar, type your question, and press Enter (or press `2` in Terminal). Your questions, answers, and voice transcripts stay together in one scrollable conversation. Ask in German for three meal ideas from home ingredients, or check spare solar power right now.

<div class="fx-screen-grid" markdown>
<figure class="fx-screen-card" markdown>
![Fluxibri Ask Markdown answer bubble](assets/screens/ask-answer-light.png#only-light){ loading=lazy }
![Fluxibri Ask Markdown answer bubble](assets/screens/ask-answer-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Ask replies:</strong> Hanging-indent Markdown lists, inline Copy and Share actions, and the live solar bar across the top.</figcaption>
</figure>

<figure class="fx-screen-card" markdown>
![Fluxibri Command Palette](assets/screens/command-palette-light.png#only-light){ loading=lazy }
![Fluxibri Command Palette](assets/screens/command-palette-dark.png#only-dark){ loading=lazy }

<figcaption><strong>⌘K Command Palette:</strong> Jump to Voice, file attachments, 3D mode, Memory-only, EdgeEver, or Light/Dark themes from the keyboard.</figcaption>
</figure>
</div>

- Stop an active request: Press `⌘.` or click **Stop** in the Mac app to cancel an in-flight Ask turn cleanly.
- Multi-line input: Paste several lines in Terminal and press Enter once (`Shift+Enter` or `Ctrl+J` adds a line break).
- Clear, copy, and share: Use `/clear`, `/new`, or `/reset` (or `⌘N` in the Mac app) to start fresh. Mac reply bubbles render Markdown headings, code blocks, tables, math, and hanging-indent lists, with inline **Copy** (preserving formatting and verified links) and **Share** buttons. In Terminal, press `k` to copy the latest reply.
- Short confirmations: When Fluxibri offers to save a note and you reply *"ja gerne"*, it saves right away instead of asking again.
- Honest waiting and limits: While an idle local worker wakes up, the window shows live loading progress. If a reply reaches its length limit, Fluxibri labels it clearly as partial rather than cutting off silently.

### Ask about a file

Click the paperclip (`⌘O`), paste a copied image, or drag a file from Finder onto the Ask window. A dropzone overlay lights up to accept dropped files. Attach one file per message.

<figure class="fx-screen-card fx-screen-card--single" markdown>
![Fluxibri file dropzone overlay](assets/screens/dropzone-light.png#only-light){ loading=lazy }
![Fluxibri file dropzone overlay](assets/screens/dropzone-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Drag-and-drop overlay:</strong> Drop images, PDFs, or Office documents from approved local folders straight onto Ask.</figcaption>
</figure>

- Images (`JPEG`, `PNG`, `WebP`, `TIFF`): Previewed inline. Ask *"Beschreibe dieses Bild"* for a description or *"Lies den Text im Bild"* to extract printed text.
- Out-of-the-box documents (`PDF`, `DOCX`, `XLSX`, `ODT`, `CSV`, `Markdown`, plain text): `.docx`, `.xlsx`, and `.odt` files read locally with Python stdlib (zero extra installs, zip-bomb and XXE limits). Selectable-text PDFs read via `pdftotext`, and scanned PDFs fall back to local text recognition (up to 8 pages). Sending a file with an empty message reads image text or summarizes a document automatically.
- PowerPoint (`.pptx`): Requires the optional local `oa-convert` tool ([Optional Office document reader](install.md#optional-office-document-reader)).
- Follow-up references: Markers like `[D2]` identify a page, sheet, or table row. Stay in the same chat and ask *"Wann ist dieselbe Rechnung fällig?"* to refer back to the document in Ask or Voice.

If a file sits outside approved folders, check **More → Diagnostics**, add the folder under `documents.roots` in `~/.fluxibri/config.json`, and run `fluxibri service reload`. [Supported documents and limits](user-journey.md#j-hand-over-a-document-from-disk) · [Optional Office document reader](install.md#optional-office-document-reader)

### Check a recommendation and save a note

Ask for local events or places to visit. Fluxibri reads long pages efficiently, includes numbered source links with publisher previews, and flags any link it could not verify. Add *"ohne Websuche"* to keep a turn strictly offline.

Read a public page and save a structured note or dossier:

```bash
fluxibri "Lies https://www.deutsches-museum.de/museumsinsel/besuch/oeffnungszeiten und schreibe ein kurzes Dossier zum Museumsbesuch."
```

Long notes save progress section by section. If solar power drops mid-run, choose **Resume work** in **Conversations** (or press `r` in Terminal) to continue from the last saved section. [Resuming research and writing](operations.md#resume-research-and-writing-in-text-or-voice)

### Export documents locally

Ask Fluxibri to turn any saved household note or table into a local file under `~/.fluxibri/exports/` without uploading anything:

- Documents (`docx`, `odt`, `rtf`, `html`, `pdf`): When LibreOffice (`soffice`) or Pandoc+Typst are absent, PDF export falls back cleanly to a built-in pure-stdlib PDF 1.4 writer.
- Tables (`xlsx`, `csv`): Fluxibri neutralizes untrusted cell strings starting with formula prefixes automatically to block spreadsheet formula injection.
- Diagrams (`svg`, `drawio`).

### Work side by side in EdgeEver

EdgeEver is a frozen optional integration outside Fluxibri's core gateway. If you configured the optional [EdgeEver workspace](install.md#optional-collaborative-workspace-edgeever) on your network, open **More → Workspace (EdgeEver)…** (or press `⌘K`) in the Mac app.

- Side-by-side docking and live theme sync: The unified English Studio Glossy EdgeEver window snaps beside Fluxibri and starts without sample clutter. It matches macOS Light and Dark mode and follows your System / Light / Dark choice live. Click **`⇄ Fluxibri`** anytime to realign both windows.
- Quick toolbar: **`↻`** reloads, **`Login`** copies your saved Keychain password (then press `⌘V`), **`↗`** opens in your browser, and **`Comments`** (`⌘⇧R`) runs pending edits through `fluxibri-sessiond`.
- Notes and mirroring: Ask *"Kannst du mir eine Notiz für unsere Tour im EdgeEver-Workspace anlegen?"* to create or update notes safely. Finished dossiers, generated images, and 3D exports can mirror straight into your notebook.
- `@fluxibri` comments: Add a checklist line such as `- [ ] @fluxibri: kürze Tag 5 auf die Westküste` in any note and click **Comments**. Fluxibri finds open items across the notebook, applies the edit locally, and marks it `- [x]`.

### Open a 3D map

Local 3D maps are an optional integration. When a source mentions a place inside your local map area, the Mac app shows a compact 3D map below the reply. Enter `/map Rathausmarkt Hamburg; Jungfernstieg Hamburg` in **Ask** or click **3D map** to orbit and zoom interactively (`fluxibri map "Rathausmarkt Hamburg" "Jungfernstieg Hamburg" --open` in Terminal). [Set up local map data](operations.md#run-local-3d-maps)

### Photo Booth on the Mac

Photo Booth is an optional studio feature on macOS 14+. Send `/cheese` or `📸` in **Ask**, or Option-click **Fluxibri** in the menu bar, to open the inline studio card:

1. Capture or open: Choose **Camera → Take photo**, **Open photo…**, or drop an image. Fluxibri isolates the main subject automatically. If several subjects appear, click the one you want.
2. T-shirt print (default): Enter an optional style direction (such as *"a two-colour retro club shirt for dark fabric"*) and click **Generate**. Preview the motif on a matching shirt color and save transparent **3600 × 4800 px (300 dpi)** print artwork via **Save → Print PNG…**.
3. Portrait: Switch to **Portrait**, describe a background style (optionally enabling **Style subject too**), and export up to a **4096 px** long edge.

If solar power or the optional image worker is unavailable, Photo Booth explains why and when it will retry. Terminal users can run `fluxibri photo --capture original.png`, `--shirt --output shirt.png`, or `--style "..." --output portrait.png`. [Optional image worker setup](operations.md#run-the-optional-mac-image-worker)

### Find a saved result

| What you saved | How to get back to it |
|---|---|
| **A household note** | Pick it from **Open note…** in the Mac app, or press `v` in Terminal, choose the chat, and enter `/results`. |
| **An EdgeEver memo** | Open **More → Workspace (EdgeEver)…**, or ask *"Zeige meine EdgeEver-Notizen"*. |
| **A local export (`docx`/`pdf`/`xlsx`/…)** | Open `~/.fluxibri/exports/`. |
| **A reply in a conversation** | Open **Conversations** (**Continue in Ask**, **Delete**, and **Copy** / **Share** on every bubble), or press `v` and enter `/copy-message` in Terminal. |
| **A background task** | Open **Tasks** (**Cancel** queued jobs or **Remove** finished ones), or press `4` in Terminal and choose the task number (`k` copies it). |

In Conversations on the Mac, use Filter conversations… to narrow threads and select any saved chat. Click Continue in Ask to keep talking in that thread, or Delete to remove it. Use the footer Copy button or `⌘⇧C` to copy the active reply, note, or task result. In Terminal, press `c` (or `v`) for saved chats, or run `fluxibri chats SESSION_ID` and `fluxibri tasks TASK_ID`. Adding `--note` renders OpenUI widgets on interactive TTYs while preserving raw output in pipes and `--json`.

## Talk to the house

Click Voice in the Ask composer, choose Start voice in the Mac menu bar, press Enter in Terminal, or run `fluxibri voice`. While active, the expandable voice strip shows the live state: listening, hearing you, transcribing, thinking, or speaking. It also shows the active microphone, level meter, and speech tier (Economy voice or Quality voice). When voice ends, the strip collapses cleanly back into the composer.

- Manual turn capture: If room noise or a quiet pause causes automatic listening to miss your turn, click **Record**, speak, and click **Send turn**.
- Mute, stop, and resume: Click **Mute mic** (`m` in Terminal) to pause listening while a reply finishes cleanly. Choose **Stop voice** (`Ctrl+C`) to end. Resume anytime with `fluxibri voice --resume` (`r` in the menu) and rate replies with `fluxibri feedback gut` or `fluxibri feedback schlecht`.

[Automatic speech setup](operations.md#configure-two-speech-tiers) · [Voice and energy acceptance](operations.md#acceptance-evidence)

## Tasks for later

When solar power is low, or when a long report or receipt check can wait for midday surplus, queue it as a background task. Open **Tasks** in the Mac app, press `4` then `n` in Terminal, or run `fluxibri task "Suggest three meals using potatoes and beans"`. Include enough context for the task to stand alone.

The Tasks list reports whether the solar scheduler (`fluxibri scheduler start` / `stop`) is waiting, paused, or running. In the Mac app, switch between All, Waiting, and Done filter pills. Click Cancel on a queued task to stop it before dispatch, or Remove to clear a task from the list. In Terminal, press `4` then `f` to filter or `x` to cancel or delete. Finished results live under `tasks/results/`.

### Compare two receipts

In **Tasks** on the Mac, click the paperclip to pick two receipt files (PDF or text) and click **Queue** (or choose **Tasks → r** in Terminal):

```bash
fluxibri task --receipts "$HOME/Documents/Receipt A.pdf" "$HOME/Documents/Receipt B.pdf"
fluxibri tasks
```

If solar power drops after Fluxibri reads the first receipt, it checkpoints progress and finishes the second on the next sunny window. The result shows the combined total and earliest due date, and flags duplicates, mismatched totals, credit notes, mixed currencies, or unreadable fields.

## Make a 3D design

3D design is an optional integration that needs the 3D worker. Choose **3D** in **Ask** (or press `b` in Terminal). Describe one object with a clear shape, millimeter dimensions, and material, optionally attaching a PNG or JPEG reference, and queue it (`fluxibri 3d create 'A closed box, 40 by 30 by 20 millimeters'`).

Reopen finished jobs under **Tasks** to preview the render, export the `GLB` model or editable source (`fluxibri 3d export TASK_ID model box.glb`), or enable local sharing (`fluxibri 3d share TASK_ID`). With EdgeEver connected, published 3D jobs can mirror preview, model, and source into your notebook. [Operator 3D setup](operations.md#run-the-optional-3d-worker)

## Review memories

`fluxibri-sessiond` stores durable memory in `~/.fluxibri/state/memory.db` and serves one verified **Shared Context Capsule** across `Fluxibri.app`, Terminal TUI/CLI, Voice, and ACP. Ask *"Was steht in meinem Gedächtnis zur Papiertonne?"* to query saved household facts, or add *"ohne Gedächtnis"* to skip memory for one turn.

<figure class="fx-screen-card fx-screen-card--single" markdown>
![Fluxibri Memory and Context Capsule Inspector](assets/screens/memory-inspector-light.png#only-light){ loading=lazy }
![Fluxibri Memory and Context Capsule Inspector](assets/screens/memory-inspector-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Memory &amp; Context Capsule Inspector:</strong> Filter household and private facts, pin or forget entries with Undo, and inspect SHA-256 provenance and capsule revisions.</figcaption>
</figure>

- **Memory Inspector (`⌘K`):** Press `⌘K` in `Fluxibri.app` and open **Memory Inspector** to browse scoped facts (`household`, `private`, or `project:<id>`). You can inspect source quotes and SHA-256 provenance, pin rules to the Carrier prefix, soft-forget entries, or undo the last change.
- **Explicit capture with guardrails:** Tell Fluxibri *"Merke dir: Unser Stromtarif kostet 29 Cent"*, *"Korrektur: Die Papiertonne kommt donnerstags"*, or *"I prefer concise metric answers"* on a normal turn. Fluxibri rejects questions, hypotheticals, and credentials (`ghp_...`, `sk-...`) fail-closed, and keeps `private` notes out of `household` and project scopes unless you opt in.
- **Memories only:** Choose **More → Settings → Saved memories only** (or `fluxibri ask --memory-only "..."`) to answer strictly from saved facts with web search and new writes off.
- **Instant local search &amp; export:** Run `fluxibri memory search "Speicher"` (with German compound, umlaut, and path matching, plus optional `--as-of 2025-03-15`) without waking any AI model. Press `m` in Terminal or run `fluxibri memory export ~/fluxibri-knowledge` to export an OKF 0.3 vault. [Memory evaluation gate and snapshots](operations.md#memory-evaluation-gate-and-dream-snapshots)

## Personal voice settings

Your personal `~/.fluxibri/config.json` controls voice persona, audio devices, and local worker addresses. Updates never overwrite it, and Fluxibri rejects invalid entries safely:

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

Choose `DE-F` or `DE-M`, `half_duplex` or `full_duplex`, and `local` or `pi` speech recognition. Leave audio device strings empty to follow the macOS default. Both `gate_url` and `chat_url` stay local to Powergate. The `model` field sets a logical alias such as `"agent"` or `"fleet"` for both `fluxibri` and `harness/ask.py`, never a bypass. After editing, run `fluxibri service validate && fluxibri service reload`.

## Connect the inverter

1. Verify a local exporter publishing solar watts, house load, and battery state per the [Powergate signal contract](power-signals.md#writing-an-exporter). Without rooftop solar, run a [renewable grid exporter](power-signals.md#renewable-grid-exporter) instead.
2. Set `ENERGY_ENDPOINT` in `~/.fluxibri/powergate.env` to your exporter URL.
3. Reload the gate (`python3 scripts/setup.py --install-gate`) and compare `fluxibri status` against your inverter display ([acceptance check](operations.md#acceptance-evidence)).

## When something does not work

Open **More → Settings → System Overview** to inspect solar share, battery state, and sleeping devices without waking idle workers. Open **More → Settings → Models &amp; Benchmarks…** to compare candidate routes side by side.

<div class="fx-screen-grid" markdown>
<figure class="fx-screen-card" markdown>
![Fluxibri System Overview](assets/screens/system-overview-light.png#only-light){ loading=lazy }
![Fluxibri System Overview](assets/screens/system-overview-dark.png#only-dark){ loading=lazy }

<figcaption><strong>System Overview:</strong> Passive read of live solar surplus, battery charge, daily Wh budget, and active vs. sleeping devices.</figcaption>
</figure>

<figure class="fx-screen-card" markdown>
![Fluxibri Models and Benchmarks](assets/screens/models-benchmarks-light.png#only-light){ loading=lazy }
![Fluxibri Models and Benchmarks](assets/screens/models-benchmarks-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Models &amp; Benchmarks:</strong> Compare quality, latency, and Wh/req across fleet routes before updating routing pools.</figcaption>
</figure>
</div>

Away from home, open **More → Settings → Network…**, choose **w · Network** in Terminal, or run `fluxibri network check` to separate Tailscale issues from sleeping workers. [Set up Tailscale addresses](install.md#connect-over-tailscale)

| What you see | What to do |
|---|---|
| **Voice has to wait, but text is available** | Type your question right away, or try Voice again after the suggested wait time. |
| **Too little solar power for this task** | Queue text work under **Tasks** (`4` in Terminal). 3D and Photo Booth cards show the reason and next check time. |
| **The voice still sounds like the previous worker** | Stop Voice and start a fresh session. Resumed sessions keep their original speech worker. |
| **Missing or outdated solar readings** | Check the inverter or grid exporter connection. Fluxibri waits safely until fresh readings arrive. |
| **A task stays queued on a bright day** | Confirm `fluxibri scheduler start` is running and spare solar power meets the background threshold. |
| **A saved note is missing** | Open the chat in **Conversations** (`v`). If power dropped after reading a source, click **Resume work** (`r`). |
| **The local service is unavailable** | Run `fluxibri service start`, then `fluxibri doctor` (or press `d` in the menu) to see what failed. |

[Installation and operator setup](install.md)
