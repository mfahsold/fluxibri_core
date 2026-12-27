---
title: "User journey"
description: "How household members start Fluxibri, speak or type, resume conversations, and check which tests cover each user flow."
updated: 2026-12-27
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
energy to answer now and open saved conversations, notes, and tasks. See the
[household guide](guide.md) for the full control quick-reference and the
[harness contract](harness-contract.md) to integrate another client.

## The conversation record

A saved conversation stores its turns, transcript, and links to confirmed
notes. Permission to use the microphone and voice pipeline lasts only for the
active session and is released when the client closes. If the session service
restarts unexpectedly, an interrupted voice session is marked failed while the
transcript remains readable; resuming voice requests a fresh grant under the
current energy policy. [Session ownership](architecture.md)

## One voice turn, as the person experiences it

1. Wait for the microphone prompt, speak, and pause — in the default mode, the
   pause ends your turn.
2. Watch live progress while the house answers (thinking, searching, or reading
   a source as reported).
3. Listen to the reply. By default the microphone stays muted between sentences
   until playback completes.
4. Ask a follow-up when the microphone reopens, or press `Ctrl+C` to finish.
   Starting from the menu returns to the menu; starting directly returns to the
   shell. Label the last turn with `fluxibri feedback gut` or `fluxibri feedback schlecht`.

## Where a request decides

For every model call, Powergate checks the current energy reading, policy,
requested capability, and worker capacity. A photo requires a vision-capable
worker, speaking requires a voice reservation, and long writing requires more
surplus than a short question. When work must wait, the client displays the
reason and a suggested retry delay. Queued tasks receive their own decision
when the background scheduler retries them.
[Energy and retry guidance](power-signals.md#retry-guidance)

## The scenarios, played through

### A. Morning with sun

Open the menu and press `3` to view solar production, battery level, and voice
availability. If voice is admitted, return and press Enter to speak. Press
`Ctrl+C` when finished; the saved conversation appears under `r` with an
excerpt so you can recognize it later.

### B. Evening, battery low

Speaking and typing can have different verdicts. Check `3` for the reason. If a
request must wait, press `4`, then `n`, describe the job, and note its task
number. With the scheduler running, the task waits for a background energy
grant; return to `4` and select its number to read the finished result.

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

Press `r` to continue a recent conversation (newest first). An unanswered
question can be edited before retrying as text. An interrupted research-and-write
request resumes from its last saved checkpoint — for example, writing the note
directly if the source page was already read. Starting voice again acquires a
fresh lease.

### F. Review a saved conversation

Press `v` to open a saved voice or text conversation. Confirmed notes appear
below the turn that created them. Use `/copy-message` to copy one message,
`/results` to read, copy, or open a saved note in the default app, and `/back`
to return to the menu. Reviewing saved turns and notes needs no inference call
or voice lease.

### G. Wait while a text question runs

Choose `2` (or type a question directly at the menu) to run a turn with a live
elapsed-time indicator. Paste multi-line blocks and press Enter once to send
them together; press `k` afterward to copy the latest reply with original line
breaks. If a read-only turn hits a smaller tier's output ceiling with no tool
executed, Ask can retry once on a larger tier within the same time budget — or
show partial output with an explicit warning and exclude it from recall.

Follow-up clarifications stay in the same conversation, confirmed notes open
with Enter or `o`, and everyday local tools (current time, solar readings,
shopping-list updates, saved memory lookup, public research, and code examples)
all run through the same local policy seam.

### H. Text question with a search

Select `2` and ask for current public information. Ask displays when it
searches or reads a page and cites the supporting source. For dated questions
such as holiday opening hours, Ask checks the fetched page text for both
regular hours and date-specific closures rather than trusting a search snippet
alone.

When you supply an explicit URL, Ask reads that page directly. Research-and-write
requests checkpoint after reading sources so an interrupted run can resume
cleanly without overwriting an existing note or repeating finished reads.

### I. Inspect the same page in the browser

Provide a public URL and ask Fluxibri to open it and read the page title — or
run `fluxibri browser https://example.com/` directly. The tab stays open in a
dedicated local browser profile (requiring Chromium and Node.js 22+); close
that browser instance when done to shut down its local debugging listener.

### J. Hand over a document from disk

To check a due date on a letter or bill, press `2` and include its file path
(or drag the file from Finder into Terminal). Fluxibri extracts text locally
on the host that holds the file — supporting plain text, selectable-text PDFs
(with `pdftotext`), and images (with optional OCR or a vision-capable worker).

Every document turn includes a receipt naming the extraction method and how
much text was available under the current energy grant. Always verify key dates
or amounts against the original when only an excerpt was read. Missing files,
missing converters, or paths outside approved folders return a clear reason.
[Document requirements](prd.md#43-text-and-vision)

## Coverage today

Run the four automated end-to-end journeys with `make test-session`. They
exercise the real session socket, Ask, scheduler, and Powergate against
scripted boundary fixtures with isolated local files and endpoints. Live user
observation on a real household installation is tracked separately.

| Person and situation | What makes the automated journey pass |
|---|---|
| Household member supplying a follow-up detail | A `clarification_reply` appends the clarification to the original question in `session.ask`, and the answer is persisted in the conversation. |
| Hands-free user interrupted by a cloud | Powergate revokes voice at renewal; the saved transcript stays readable, the next session obtains a fresh lease, and ending releases it. |
| Solar operator leaving a task overnight | The task stays pending during refusal; after scheduler restart into surplus, the task number resolves to one result with one upstream call. |
| Developer integrating a local script | After the meter sample expires, interactive and background requests receive configured retry delays, and the worker receives only the post-recovery call. |

| What the person experiences | Automated repository checks | Live installation check |
|---|---|---|
| Menu, text questions, energy view, resume | `scripts/test_launcher.py` checks key routing, status wording, cancellation, copy, and resume | Installed `fluxibri` opens outside the checkout and matches the live energy source |
| Speak and listen | `voice/tests/test_voice.py` covers progress, refusals, and disconnect release; session tests cover fresh-grant resume | Speak through the real microphone, listen on the speaker, and confirm reopen after playback |
| Save research and return to it | Voice and terminal tests verify resume by work ID after a timeout and reading the confirmed note in the conversation | Interrupt after source read, resume, and verify the note contents against the source |
| Queue a job during an energy pause | Scheduler tests cover refusals, failed writes, and archiving; menu tests queue and read results | Track one task number across a real energy pause and later background grant |
| Ask about a local file | `harness/test_documents.py` covers paths, local extraction, missing converters, and excerpt caps | Drop a real file into Terminal and check a known detail against the original |
| Understand a refusal | Gate tests cover stale signals, tiers, and retry guidance; menu tests cover banners and status | Confirm refusal explanations on the real client, including when the gate is unreachable |

A passing automated test or simulated-power run never proves that real
microphones, speakers, or a live inverter participated.
[Acceptance evidence](operations.md#acceptance-evidence)
