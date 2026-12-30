---
title: "User journey"
description: "How household members start Fluxibri, speak or type, resume conversations, and check which tests cover each user flow."
updated: 2026-12-30
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Everyday Examples</div>
  <h1>A real day <span>with Fluxibri</span>.</h1>
  <p>Walk through sunny mornings, low-battery evenings, hands-free voice conversations, saved research, and local documents step by step.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#the-scenarios-played-through">Everyday Scenarios</a>
    <a class="fx-btn fx-btn-secondary" href="#coverage-today">Automated Coverage</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

On a Mac with Fluxibri set up, click **Fluxibri** in the menu bar or open
Terminal and run `fluxibri`. Both surfaces show whether the house has enough
energy to answer right now and open saved conversations, notes, and tasks. Use
the [household guide](guide.md) for controls (`⌘K` palette, Ask `Stop`, theme
switching) and the [harness contract](harness-contract.md) for custom clients.

## The conversation record

A saved conversation stores its turns, transcript, and links to confirmed
notes. Microphone and voice-pipeline permission lasts only for the active
session and ends when the client closes. If the session service restarts
unexpectedly, it marks an interrupted voice session as failed while keeping the
transcript readable. Resuming voice requests a fresh grant under the current
energy policy. [Session ownership](architecture.md)

## One voice turn, as the person experiences it

1. Wait for the microphone prompt, speak, and pause. In the default mode, the
   pause ends your turn.
2. Watch live progress while the house answers (thinking, searching, or reading
   a source as reported).
3. Listen to the reply. By default the microphone stays muted between sentences
   until playback completes.
4. Ask a follow-up when the microphone reopens, or press `Ctrl+C` to finish.
   Starting from the menu returns to the menu. Starting directly returns to the
   shell. Label the last turn with `fluxibri feedback gut` or `fluxibri feedback schlecht`.

## Where a request decides

For every model call, Powergate checks the current energy reading, policy,
requested capability, and worker capacity. A photo requires a vision-capable
worker, speaking requires a voice reservation, and long writing requires more
surplus than a short question. When work must wait, the client displays the
reason and a suggested retry delay. Queued tasks receive their own decision
when the background scheduler retries them.
[Energy and retry guidance](power-signals.md#retry-guidance)

<div class="fx-screen-grid" markdown>
<figure class="fx-screen-card" markdown>
![Fluxibri live Ask turn](assets/screens/ask-live-light.png#only-light){ loading=lazy }
![Fluxibri live Ask turn](assets/screens/ask-live-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Live turn telemetry:</strong> Active solar surplus, streaming stage, route provenance, KV turn budget, and instant Stop control.</figcaption>
</figure>

<figure class="fx-screen-card" markdown>
![Fluxibri System Overview](assets/screens/system-overview-light.png#only-light){ loading=lazy }
![Fluxibri System Overview](assets/screens/system-overview-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Passive household status:</strong> Check solar share, battery reserve, daily Wh usage, and sleeping nodes without waking cold models.</figcaption>
</figure>
</div>

## The scenarios, played through

### A. Morning with sun

Open the menu and press `3` to view solar production, battery level, and voice
availability. If Powergate admits voice, return and press Enter to speak. Press
`Ctrl+C` when finished. The saved conversation appears under `r` with an
excerpt so you can recognize it later.

### B. Evening, battery low

Speaking and typing can have different verdicts. Check `3` for the reason. If a
request must wait, press `4`, then `n`, describe the job, and note its task
number. With the scheduler running, the task waits for a background energy
grant. Return to `4` and select its number to read the finished result. In the
Mac app, you can also click **Cancel** on a queued task or **Remove** to clear
it from the list.

### C. The local service is not running

If the menu reports that the session service is unavailable, run
`fluxibri service start` on the Mac and reopen the menu. If it remains
unavailable, run `fluxibri doctor` and share the failing check with the person
maintaining the installation.

### D. The sun goes away mid-conversation

If Powergate declines renewal at a turn boundary, the microphone closes and the
terminal explains why. While the audio stream is still open, the voice worker
can deliver a brief goodbye. Saved turns remain readable immediately, and you
can start voice again once energy returns.

### E. Resume after a restart

Press `r` to continue a recent conversation (newest first). In the Mac app,
pick any saved chat in Conversations and click **Continue in Ask**. You can
edit an unanswered question before retrying it as text. An interrupted
research-and-write request resumes from its last saved checkpoint, such as
writing the note directly if it already read the source page. Starting voice
again acquires a fresh lease.

### F. Review a saved conversation

Press `c` in Terminal to filter saved chats by `/keyword`, inspect OpenUI replies, resume (`r`), or delete (`x`). Press `v` to open a saved voice or text conversation directly. Confirmed notes appear below the turn that created them. Use `/copy-message` to copy one message, `/results` to read or open a saved note, and `/back` to return to the menu.

In the Mac app, each reply bubble has inline Copy and Share buttons, while Conversations adds Filter conversations…, a wide two-column split, Continue in Ask, and Delete. Reviewing saved turns and notes needs no inference call or voice lease.

### G. Wait while a text question runs

Type a question directly at the Terminal menu prompt (or choose `2`) to run a turn with a live elapsed-time indicator. In the Mac app, click one of the four Ask starter cards or type in the composer. Press `⌘.` or click Stop to cancel an in-flight turn cleanly. Paste multi-line blocks and press Enter once to send them together. Press `k` afterward to copy the latest reply with original line breaks.

When an answer compares household readings, options, or device metrics, Fluxibri can reply with native OpenUI-Lang cards. The Mac app draws KPI tiles, proportional bar charts, and tables with one-click TSV Copy. Terminal renders Unicode boxes and bars, while Voice strips widget blocks before speaking.

<figure class="fx-screen-card fx-screen-card--single" markdown>
![Fluxibri native OpenUI comparison cards in Ask](assets/screens/openui-light.png#only-light){ loading=lazy }
![Fluxibri native OpenUI comparison cards in Ask](assets/screens/openui-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Structured household comparison:</strong> Native AppKit OpenUI-Lang KPI cards, decode bar chart, telemetry table with TSV Copy, callout, and status badges inside a regular Ask turn.</figcaption>
</figure>

If a read-only turn hits a smaller tier's output ceiling with no tool run, Ask
can retry once on a larger tier within the same time budget. Otherwise it shows
partial output with a clear warning and excludes it from recall. Follow-up
clarifications stay in the same conversation, and confirmed notes open with
Enter or `o`. Everyday local tools (current time, solar readings, shopping-list
updates, saved memory lookup, public research, and code examples) all run
through the same local policy seam.

### H. Text question with a search

Select `2` and ask for current public information. Ask displays when it
searches or reads a page and cites the supporting source. For dated questions
like holiday hours, Ask checks the fetched page for both regular hours and
date-specific closures instead of trusting a search snippet alone.

When you supply an explicit URL, Ask reads that page directly. Research-and-write
requests checkpoint after reading sources so an interrupted run can resume
cleanly without overwriting an existing note or repeating finished reads.

### I. Inspect the same page in the browser

Provide a public URL and ask Fluxibri to open it and read the page title, or
run `fluxibri browser https://example.com/` directly. The tab stays open in a
dedicated local browser profile (requiring Chromium and Node.js 22+). Close that
browser instance when done to shut down its local debugging listener.

### J. Hand over a document from disk

To check a due date on a letter or bill, press `2` and include its file path.
You can also drag the file from Finder into Terminal or onto the Mac app's
dropzone overlay. Fluxibri extracts text locally on the host that holds the
file:

- Out of the box (zero extra installs): plain text, `CSV`, `Markdown`, and
  `.docx`, `.xlsx`, and `.odt` files via Python stdlib (with zip-bomb and
  XML/XXE limits).
- Local converters: selectable-text PDFs with `pdftotext`, scanned PDFs and
  images with optional local OCR (`pdftoppm` and `tesseract`) or a vision
  worker, and optional `.pptx` via `oa-convert`.

Every document turn includes a receipt naming the extraction method and how
much text fit under the current energy grant. Verify key dates or amounts
against the original when Fluxibri reads only an excerpt. Missing files,
missing converters, or paths outside approved folders return a clear reason.
[Document requirements](prd.md#43-text-and-vision)

## Coverage today

Run the four automated end-to-end journeys with `make test-session`. They
exercise the real session socket, Ask, scheduler, and Powergate against
scripted boundary fixtures with isolated local files and endpoints. Ergonomics
RPCs (Ask cancel, conversation delete, task delete, and EdgeEver RPCs) run in
`tests/session/test_ergonomics_rpc.py`, while stdlib Office reading and export
fallbacks run in `harness/test_documents.py` and `tests/session/test_exports.py`.
Live household observation on a real installation stays separate.

| Person and situation | What makes the automated journey pass |
|---|---|
| Household member supplying a follow-up detail | A `clarification_reply` appends the clarification to the original question in `session.ask`, and the session store persists the answer in the conversation. |
| Hands-free user interrupted by a cloud | Powergate revokes voice at renewal. The saved transcript stays readable, the next session gets a fresh lease, and ending releases it. |
| Solar operator leaving a task overnight | The task stays pending during refusal. After scheduler restart into surplus, the task number resolves to one result with one upstream call. |
| Developer integrating a local script | After the meter sample expires, interactive and background requests receive configured retry delays, and the worker receives only the post-recovery call. |

| What the person experiences | Automated repository checks | Live installation check |
|---|---|---|
| Menu, text questions, energy view, resume, delete | `scripts/test_launcher.py` and `tests/session/test_ergonomics_rpc.py` check routing, wording, cancel, copy, resume, and deletion | Installed `fluxibri` opens outside the checkout and matches the live energy source |
| Speak and listen | `voice/tests/test_voice.py` covers progress, refusals, and disconnect release. Session tests cover fresh-grant resume. | Speak through the real microphone, listen on the speaker, and confirm reopen after playback |
| Save research and return to it | Voice and terminal tests verify resume by work ID after a timeout and reading the confirmed note in the conversation | Interrupt after source read, resume, and verify the note contents against the source |
| Queue a job during an energy pause | Scheduler tests cover refusals, failed writes, cancellation, and archiving. Menu tests queue and read results. | Track one task number across a real energy pause and later background grant |
| Ask about or export a local file | `harness/test_documents.py` and `tests/session/test_exports.py` cover stdlib `.docx`/`.xlsx`/`.odt`, zip/XXE limits, PDF 1.4 fallback, formula neutralization, and excerpt caps | Drop a real file into the Mac app or Terminal and verify a known detail against the original |
| Understand a refusal | Gate tests cover stale signals, tiers, and retry guidance. Menu tests cover banners and status. | Confirm refusal explanations on the real client, including when the gate is unreachable |

A passing automated test or simulated-power run never proves that real
microphones, speakers, or a live `POWERGATE_MODE=on` inverter participated.
[Acceptance evidence](operations.md#acceptance-evidence)
