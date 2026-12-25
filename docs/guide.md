---
title: Use the local voice and text assistant on a Mac
description: Ask Fluxibri by voice or text, attach a file, export documents locally, collaborate in EdgeEver side by side, and queue tasks for solar surplus.
updated: 2026-12-25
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

If Fluxibri is already set up in your home, click the **Fluxibri** hummingbird icon in the Mac menu bar or open Terminal and type `fluxibri`. You can see right away whether the house has enough solar power before asking a question. Controls are in English and the default assistant speaks German.

On the Mac, drag the Fluxibri title bar to move the window, close it with the red button or `⌘W`, and minimize it with the yellow button or `⌘M`. Click **Fluxibri** in the menu bar at any time to return to your conversation and draft.

| I want to… | Start here |
|---|---|
| **Ask a quick question** | Click **Fluxibri** in the Mac menu bar or press `2` in the terminal menu. [Ask questions](#ask-questions) |
| **Speak instead of typing** | Select **Start voice** or press Enter in the terminal menu. [Talk to the house](#talk-to-the-house) |
| **Work in living notebooks (EdgeEver)** | Open **More → Workspace (EdgeEver)…** to dock EdgeEver side by side. [EdgeEver Workspace](#work-side-by-side-in-edgeever) |
| **Export a note as DOCX, PDF, XLSX or diagram** | Ask Fluxibri to export any saved note locally (`~/.fluxibri/exports/`). [Export documents locally](#export-documents-locally) |
| **Understand why the house is waiting** | Check the solar status bar at the top of the window or press `3`. [When something does not work](#when-something-does-not-work) |
| **Leave a task for a sunny period** | Open **Tasks** or press `4`, then `n` in the terminal. [Tasks for later](#tasks-for-later) |
| **Find something I saved** | Open **Conversations** (or press `v`) for chats and notes, or **Tasks** (`4`) for queued results. [Find a saved result](#find-a-saved-result) |
| **Create a 3D object** | Choose **3D** in Ask or press `b` in the terminal on a configured installation. [Make a 3D design](#make-a-3d-design) |
| **Try Photo Booth** | Send `/cheese` on a Mac (or Option-click **Fluxibri** in the menu bar). [Take or preview a photo](#photo-booth-on-the-mac) |

## What is it?

Fluxibri lets you use the computers in your home to answer questions, read documents, speak across rooms, and prepare research notes. In a home with solar panels, it checks whether there is enough spare power for each request. Speaking, answering a short question, and writing a long dossier need different power budgets — and your installation can allow small text questions on a battery buffer or during a low electricity tariff.

Every model runs on your own devices. Saved conversations, reviewed memories, household notes, and exports stay on your installation. Asking for current public information sends search terms only to configured search providers and fetches public pages when needed. [Vision & how Fluxibri works](vision.md)

## Installation

Start with the [Apple Silicon installation guide](install.md#workstation-macos-apple-silicon) to install [Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3). The installer sets up per-user services, asks before downloading the model pack, and finishes with a system check. Keep the checkout in place after installation. If `fluxibri` is missing after setup, open a new Terminal window and run `fluxibri doctor` to see which services are ready.

!!! note "Simulated sun vs. live inverter"
    A fresh installation starts with simulated solar readings so you can try real daylight, cloud, and evening decisions immediately. The person maintaining the home system can connect the live inverter whenever ready: [Connect the inverter](#connect-the-inverter).

- **Simulation** means Powergate is enforcing real energy rules against demo solar readings.
- **Development mode** means the operator has bypassed ordinary energy thresholds.
- **Voice needs setup** means Powergate has no configured voice route yet.
- **Ask and Voice need Pi** means the session service cannot find its configured Pi runner executable.

Choose **More → Getting started** in the Mac app (or `5` in the terminal menu) for first steps, and **More → Diagnostics** (or `fluxibri doctor`) whenever a check needs attention. When solar power is low, leave text work in **Tasks** for the background scheduler.

---

## Ask questions

Open **Fluxibri** in the Mac menu bar, type your question, and press Enter. In **Ask**, your questions, answers, live worker telemetry, and voice transcripts appear in one scrollable conversation. In the terminal menu, choose `2`. For a first try, ask in German for three meal ideas using ingredients you have at home, or ask how much spare solar power the house has right now.

- **Multi-line input:** Paste several lines into the terminal editor and press Enter once to submit them together (`Shift+Enter` or `Ctrl+J` adds a line break).
- **Clear & copy controls:** Use `/clear`, `/new`, or `/reset` to start fresh. Every message bubble in the Mac app has its own **Copy** and **Share** icon buttons — **Copy** preserves raw Markdown/LaTeX and verified source links, and **Share** opens the native macOS share sheet. In the terminal menu, `k` copies the latest reply with original line breaks.
- **Short confirmations:** If Fluxibri offers to save a note (for example in EdgeEver) and you reply *"ja gerne"*, Ask resolves that follow-up directly to the offered note tool instead of re-explaining the plan.
- **Honest cold starts & length limits:** While an on-demand model wakes up, `Fluxibri.app` shows live loading state from `GET /channels -> active`. If a reply reaches its token grant ceiling, Fluxibri labels it explicitly as partial rather than truncating silently.

### Ask about a file

In the Mac menu bar, select **Ask** and click the paperclip (`⌘O`), drag a file from Finder into the conversation, or paste a copied image into the message field. You can attach one file per message:

- **Images (`JPEG`, `PNG`, `WebP`, `TIFF`):** Previewed before sending and shown inline with your question. Ask *"Beschreibe dieses Bild"* for a local vision description (uses the vision power budget) or *"Lies den Text im Bild"* for printed-text OCR.
- **Documents (`PDF`, plain text, `CSV`, `Markdown`, optional Office files):** Selectable-text PDFs use local `pdftotext`; scanned PDFs fall back to bounded page OCR (`pdftoppm` + `tesseract`, up to 8 pages). With an empty message, **Ask** automatically reads text in an attached image or summarizes an attached document.
- **Follow-up citations:** Citations such as `[D2]` identify a PDF page or table row. Stay in the same conversation and ask *"Wann ist dieselbe Rechnung fällig?"* to refer back to the same document in Ask or Voice.

If a file sits outside approved folders, check **More → Diagnostics** or `fluxibri service config`. Add approved absolute paths to `documents.roots` in `~/.fluxibri/config.json` and run `fluxibri service reload`. [Supported documents and limits](user-journey.md#j-hand-over-a-document-from-disk) · [Optional Office document reader](install.md#optional-office-document-reader)

### Check a recommendation

Ask for places to visit or current events — for example, which markets or exhibitions are open in Hamburg. On long pages, `web_fetch` attaches a compact `smart_digest` outline so follow-up reads grab just the section you need. Fluxibri includes numbered sources alongside relevant publisher media previews within a strict download budget, and flags any unverified link explicitly (`find_unverified_urls`) instead of presenting guessed URLs as facts. Say *"ohne Websuche"* to keep a turn strictly local.

### Export documents locally

Turn any saved household note or structured data directly into a file under `~/.fluxibri/exports/` — no cloud upload and no extra model call needed. Supported formats via `document_export`:

- **Documents:** `docx`, `odt`, `rtf`, `html`, `pdf`
- **Tables:** `xlsx`, `csv`
- **Diagrams:** `svg`, `drawio`

### Work side by side in EdgeEver

If the optional [EdgeEver workspace](install.md#optional-collaborative-workspace-edgeever) (`AGPL-3.0`, external Docker) is configured, open **More → Workspace (EdgeEver)…** in `Fluxibri.app`.

- **Side-by-side docking:** EdgeEver opens neatly to the right of `Fluxibri` (10 px gap, sized to fit from 1280 px wide) with a **`⇄ Fluxibri`** button to snap both windows back together at any time.
- **Toolbar controls:** **`⇄ Fluxibri`**, **`↻`** (reload), **`Login`** (copies your saved password from macOS Keychain — press `⌘V` to sign in), **`URL`**, **`↗`** (open in browser), and **`Kommentare`** (`⌘⇧R`).
- **Light/Dark contrast & clean start:** The embedded view follows your macOS appearance with high-contrast styling, and `EDGE_EVER_LOCAL_DEMO_SEED=false` keeps new workspaces free of cluttered sample documents.
- **Create or update notes from Ask:** Ask *"Kannst du mir eine Notiz für unsere Tour im EdgeEver-Workspace anlegen?"* — Fluxibri routes directly to the `large` tier with `workspace_list` / `workspace_read` / `workspace_write` (revision-safe via `expected_revision`).
- **`@fluxibri` comments:** Add a checkbox line such as `- [ ] @fluxibri: kürze Tag 5 auf die Westküste` inside any note and click **Kommentare**. Because EdgeEver's SPA keeps the browser URL at `/`, Fluxibri scans the notebook automatically, applies the edit via Powergate, marks the line `- [x]`, and strips self-mentions so comments never trigger loops.
- **Automatic media & dossier mirroring:** Checkpointed dossiers, MFLUX images, and validated 3D exports (preview + `.glb` + `source.py`) can mirror straight into your EdgeEver notebook.

### Open a 3D map

When a read source names a location inside your installed local map area, the Mac app displays a compact 3D map excerpt below the reply. You can also enter `/map Rathausmarkt Hamburg; Jungfernstieg Hamburg` directly in **Ask**. Click **3D map** on the excerpt to open the interactive 3D scene (drag to orbit, scroll to zoom). From a shell:

```bash
fluxibri map "Rathausmarkt Hamburg" "Jungfernstieg Hamburg" --open
```

[Set up local map data](operations.md#run-local-3d-maps)

### Photo Booth on the Mac

Photo Booth runs natively on macOS 14 or later. Send `/cheese` or `📸` in **Ask** — or hold **Option** while clicking **Fluxibri** in the Mac menu bar — to open the inline studio card:

1. **Capture or open:** Choose **Camera** → **Take photo**, **Open photo…**, or drop an image onto the card. Fluxibri isolates the foreground subject cutout automatically; if several subjects are detected, click one or use the numbered selector beside **Original**.
2. **T-shirt print (default):** Enter an optional style direction (such as *"a two-colour retro club shirt for dark fabric"*) and click **Generate**. Fluxibri reads the scene, writes a short slogan, previews the restyled motif on a matching garment color, and exports print-ready transparent artwork at **3600 × 4800 px (300 dpi)** via **Save → Print PNG…**.
3. **Portrait:** Switch to **Portrait**, describe a background style (optionally enabling **Style subject too**), and export up to a **4096 px** long edge.

When solar surplus or the image worker is unavailable, Photo Booth explains why the render is waiting and when it will check again. Terminal and script workflows use `fluxibri photo`:

```bash
fluxibri photo --capture original.png
fluxibri photo --preview original.png
fluxibri photo --input original.png --cutout subject.png
fluxibri photo --input original.png --shirt --output shirt.png
fluxibri photo --input original.png --style "a 1930s alpine travel poster" --output portrait.png
```

[Optional image worker setup](operations.md#run-the-optional-mac-image-worker)

### Find a saved result

| What you saved | How to get back to it |
|---|---|
| **A household note** | Choose it from **Open note…** in the Mac app, or press `v` in the terminal menu, pick the conversation, and enter `/results`. |
| **An EdgeEver notebook memo** | Open **More → Workspace (EdgeEver)…** in the Mac app, or ask *"Zeige meine EdgeEver-Notizen"*. |
| **A local export (`docx`/`pdf`/`xlsx`/…)** | Check `~/.fluxibri/exports/` right after export. |
| **An answer in a conversation** | Open **Conversations** in the Mac app (each bubble has **Copy** and **Share**), or press `v` and enter `/copy-message` in the terminal. |
| **A background job left for later** | Open **Tasks** in the Mac app, or press `4` in the terminal and select the finished task number (`k` copies it). |

Use the footer **Copy** button or `⌘⇧C` on the Mac to copy the active answer, conversation, note, or task result. From a shell, `fluxibri chats SESSION_ID` and `fluxibri tasks TASK_ID` print saved records directly.

### Save a note from a public source

When text requests are admitted, ask Fluxibri to read a public page and save a structured note or dossier:

```bash
fluxibri "Lies https://www.deutsches-museum.de/museumsinsel/besuch/oeffnungszeiten und schreibe ein kurzes Dossier zum Museumsbesuch."
```

Completed sections are checkpointed as Fluxibri writes. If energy drops mid-run, choose **Resume work** in **Conversations** (or press `r` in the terminal) to continue from the last saved section rather than starting over. You can inspect or tune dossier length and swarm mode (`auto` / `swarm` / `sequential`, up to 200,000 words / 256 sections) directly via Ask (`dossier_settings`). [Research and writing across turns](operations.md#resume-research-and-writing-in-text-or-voice)

---

## Talk to the house

In the Mac menu bar window, select **Start voice** (or press Enter in the terminal menu / run `fluxibri voice`). The voice card shows live states — listening, hearing you, transcribing, thinking, or speaking — alongside the active microphone, input level meter, and current speech voice tier (**Economy voice** vs. **Quality voice**).

- **Manual turn capture:** If room noise or a quiet pause makes automatic listening miss your turn, click **Record**, speak, and click **Send turn**.
- **Mute / Unmute:** Click **Mute mic** (or press `m` in the terminal) to pause capture without closing the conversation; any reply already being spoken finishes cleanly.
- **Resume & feedback:** Press **Stop voice** (or `Ctrl+C` in the terminal) to finish. Conversations stay saved and can be resumed with `fluxibri voice --resume` (or `r` in the menu) and rated with `fluxibri feedback gut` or `fluxibri feedback schlecht`.

```bash
fluxibri voice --list-sessions    # list saved voice conversations
fluxibri voice --resume           # continue the most recent session
```

[Automatic speech setup](operations.md#configure-two-speech-tiers) · [Voice and energy acceptance](operations.md#acceptance-evidence)

## Daily operation

- **Do not run `make up` alongside installed services.** Installed services start automatically at login; `make up` is only for trying simulated loopback policy without an installation, and two processes cannot bind the same port.
- **The demo plant lives a real solar day:** surplus during daylight, cloud dips, and honest refusals at night. Once the real inverter exporter is wired in, Powergate reports live household watts.
- **Telemetry & logs:** Run `python3 scripts/stats.py --since 24h` for a combined, prompt-free summary across Gate, Voice, Ask, and EdgeEver logs (`~/.fluxibri/state/*.jsonl`). Service logs live in `~/Library/Logs/` (`powergate.log`, `fluxibri-sessiond.log`, `vision.log`, `plant-sim.log`).

## Tasks for later

When solar power is low — or when you want a multi-source dossier or receipt check to wait for bright midday surplus — open **Tasks** in the Mac app (or press `4`, then `n` in the terminal, or run `fluxibri task "Suggest three meals using potatoes and beans"`).

Give each queued task enough context to stand on its own. The **Tasks** list shows whether the solar scheduler (`fluxibri scheduler start` / `stop`) is stopped, waiting for batch solar surplus, or actively running a job. Finished outputs are written under `tasks/results/` and archived requests under `tasks/done/`.

### Compare two receipts

In **Tasks** on the Mac, click the paperclip to choose two receipt files (PDF or text) and click **Queue** (or use **Tasks → r** in the terminal):

```bash
fluxibri task --receipts "$HOME/Documents/Receipt A.pdf" "$HOME/Documents/Receipt B.pdf"
fluxibri tasks
```

If solar power drops after the first receipt is extracted, the scheduler checkpoints the first receipt and finishes the second on the next energy grant. The result reports the combined total, earliest due date, and flags identical receipts, conflicting totals, credit notes, mixed currencies, or unreadable fields for human review.

## Make a 3D design

When the offline Sand3D worker is configured, click **3D** in **Ask** (or press `b` in the terminal). Describe one object with clear shape, millimeter dimensions, and material — optionally attaching one PNG or JPEG reference image — and queue the job:

```bash
fluxibri 3d create 'A closed box, 40 by 30 by 20 millimeters'
fluxibri 3d list
fluxibri 3d status TASK_ID
fluxibri 3d export TASK_ID model box.glb
```

Reopen the task under **Tasks** to preview the render, export the `GLB` mesh or editable Sand3D source, or toggle local MCP sharing (`fluxibri 3d share TASK_ID`). When EdgeEver is connected, published 3D tasks can also mirror preview, `.glb`, and `source.py` directly into your workspace. [Operator 3D setup](operations.md#run-the-optional-3d-worker)

## Review memories

Say or type *"Was steht in meinem Gedächtnis zur Papiertonne?"* to query saved household facts and past episodes (or add *"ohne Gedächtnis"* to exclude saved memory for a turn). See [published and development versions](prd.md#published-and-development-versions) if an older installed CLI lacks the memory submenu.

- **Read-only memory query:** Choose **More → Settings → Saved memories only** in the Mac app (or `fluxibri ask --memory-only "Wann wird die Papiertonne geleert?"`). Web search and memory writes are disabled for that turn.
- **Zero-model local search:** Search facts directly without waking any LLM:

```bash
fluxibri memory search "Papiertonne"
fluxibri memory search "Papiertonne" --as-of 2024-02-01
```

- **Explicit human review:** Nothing enters durable household memory without review. Inspect exact user quotes and replacement diffs interactively via `m` in the terminal:

```bash
fluxibri memory review --session s_0123456789ab
fluxibri memory review --note "Waste collection.md"
fluxibri memory export ~/fluxibri-knowledge
```

Exported OKF 0.3 Markdown vaults are compatible with upstream [Knowledge Compiler v1.4.2](https://github.com/GoogleCloudPlatform/knowledge-compiler/tree/v1.4.2) (`vault_lint.py --strict` and `vault_query.py`).

---

<div class="fx-section-break"></div>

## Personal voice settings

The user-owned file `~/.fluxibri/config.json` controls voice persona, audio devices, and local worker addresses. Updates and reinstallations never overwrite it, and `fluxibri-sessiond` validates it strictly (failing closed on unknown keys or non-private URLs):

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

- **Voice & audio:** Choose `DE-F` or `DE-M`, `half_duplex` or `full_duplex`, and `local` or `pi` ASR (`auto` resolves to `local`). Empty audio device strings follow the macOS default.
- **Strict gate authority:** `gate_url` must be local and `chat_url` must point to Powergate's `/v1/chat/completions` on that same origin — `model` is a logical alias evaluated by Powergate, never a gate bypass. Optional `searxng_url` points to a self-hosted LAN SearXNG door (e.g. `http://<t14s-host>:8092`).

After editing, validate and reload cleanly:

```bash
fluxibri service validate
fluxibri service config
fluxibri service reload
```

An operator can also test a listening voice socket end-to-end without physical room audio using `python3 scripts/voice_probe.py --socket /path/to/voice.sock --turn input.f32`.

## Connect the inverter

To switch from the simulated solar plant to live household telemetry:

1. Verify a local exporter that reports inverter PV watts, household load, and battery state in the [Powergate signal contract](power-signals.md#writing-an-exporter).
2. Set `ENERGY_ENDPOINT` in `~/.fluxibri/powergate.env` to the verified exporter URL.
3. Reload the gate from the checkout (`python3 scripts/setup.py --install-gate`) and compare `fluxibri status` against the physical inverter readings using the [operations runbook](operations.md#acceptance-evidence).

## When something does not work

Away from home, open **More → Settings → Network…** in the Mac app, choose **w · Network** in the terminal menu, or run `fluxibri network check` to distinguish Tailscale connectivity from individual sleeping or unreachable workers. [Set up Tailscale addresses](install.md#connect-over-tailscale)

| What you see | What to do |
|---|---|
| **Voice has to wait, but text is available** | Ask by typing right away, or retry Voice after the suggested `Retry-After` interval. |
| **Too little solar power for this task** | Queue text work under **Tasks** (`4` in the terminal). Queued 3D and Photo Booth cards show the exact reason and next check time. |
| **EdgeEver shows sample notes or stays on `/`** | Fresh installs set `EDGE_EVER_LOCAL_DEMO_SEED=false`. Clicking **Kommentare** scans the whole notebook even when the SPA URL remains `/`. |
| **The voice still sounds like the previous worker** | Stop Voice and start a fresh session (resumed sessions keep their initial speech workers). |
| **Missing or outdated plant readings** | Check the inverter exporter connection — Powergate fails closed until fresh readings arrive. |
| **A task stays queued on a bright day** | Verify the background batch threshold (`GET /power?class=background`) and ensure `fluxibri scheduler start` is running. |
| **A saved note is missing** | Open the conversation in **Conversations** (`v`); if a source was read before energy dropped, click **Resume work** (`r`). |
| **The local service is unavailable** | Run `fluxibri service start`, then `fluxibri doctor` (or press `d` in the menu) to inspect any failing check. |

[Installation and operator setup](install.md)
