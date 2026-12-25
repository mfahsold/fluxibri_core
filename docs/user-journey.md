---
title: "User journey"
description: "How household members start Fluxibri, speak or type, resume conversations, and check which tests cover each user flow."
updated: 2026-12-15
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Start Here · Everyday Examples</div>
  <h1>A real day <span>with Fluxibri</span>.</h1>
  <p>Walk through sunny mornings, low-battery evenings, hands-free voice conversations, saved research, and local documents step by step.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#ways-in">Ways In</a>
    <a class="fx-btn fx-btn-secondary" href="#the-scenarios-played-through">Everyday Scenarios</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

On a Mac with Fluxibri set up, click **☀ Fluxibri** or open Terminal and
type `fluxibri`. Both surfaces show whether you can ask now and give you
access to saved work. Use the [household guide](guide.md) for the controls
and the [harness contract](harness-contract.md) to connect another client.

## Ways in

| What you want to do | Where to start | What you see next |
|---|---|---|
| Ask a quick question | Click the sun in the Mac menu bar, or press `2` in the terminal menu | A text answer or the reason the question has to wait |
| Talk hands-free | Press Enter in the terminal menu, or run `fluxibri voice` | A microphone prompt once Powergate grants a voice session and the audio chain is ready |
| Check whether a task can run | Press `3` | The energy overview for this installation |
| Leave a job for later | Press `4`, then `n` | A numbered task that you can find again in the same list |
| Pick up an interrupted request | Press `r` and choose the conversation | The unfinished step or an option to resume the conversation |
| Read an earlier note | Press `v`, select its conversation and enter `/results` | The confirmed notes attached to that conversation |
| Copy a result | Press `k` in the terminal or use **Copy** in the Mac menu bar | Plain text with its original line breaks and indentation |

## The conversation record

A saved conversation keeps its turns, transcript and references to confirmed
notes. Permission to run the microphone and the voice model lasts only for
the current session. Closing the client releases that reservation. If the
session service restarts unexpectedly, it marks an interrupted voice session
as failed. The saved conversation can still be opened. Resuming voice
requests a new reservation under the current energy policy.
[Session ownership](architecture.md)

## One voice turn, as the person experiences it

1. Wait for the microphone prompt, speak, then pause. With the default
   turn-taking mode the pause ends your turn.
2. Watch the terminal while the house answers. It distinguishes thinking,
   searching and reading a source when the server reports those stages.
3. Listen to the reply. In the default mode the microphone stays muted
   through pauses between sentences until playback finishes.
4. Ask a follow-up when the microphone opens again. Press Ctrl+C to finish.
   Starting from the menu returns you there. Starting directly returns you
   to the shell. The last exchange remains in the terminal history.

The progress line reflects observed stages. The answer and any confirmed
notes remain available in the conversation. You can label the last turn
with `fluxibri feedback gut` or `fluxibri feedback schlecht`.

## Where a request decides

For each model call, Powergate checks the energy reading, the installation's
policy, the requested capability and the available worker capacity. A photo
needs a vision-capable worker. Speaking needs a voice reservation. A large
writing request can need more energy than a short text question. When work
has to wait, the client can show the reason and the suggested time to check
again. A queued task gets its own decision when the scheduler tries it.
[Energy and retry guidance](power-signals.md#retry-guidance)

## The scenarios, played through

### A. Morning with sun

Open the menu and press `3` to see current production, the battery and the
voice allowance. If voice is available, go back and press Enter to speak.
After the reply, press Ctrl+C. The saved conversation appears under `r`.
Its excerpt helps you recognize it the next time you open Fluxibri.

### B. Evening, battery low

The menu can show different answers for speaking and typing. Look under
`3` for the reason. If your request has to wait, press `4`, then `n`, and
describe the job. Keep its number. On an installation with the scheduler
running, the task stays in the queue until a suitable background grant.
Return to `4` and enter its number to read the finished result.

### C. The local service is not running

If the menu reports that the local session service is unavailable, run
`fluxibri service start` on the Mac and reopen the menu. If it is still
unavailable, run `fluxibri doctor` and give the failing check to the
person who maintains your installation.

### D. The sun goes away mid-conversation

If Powergate refuses renewal at a turn boundary, the microphone closes.
The terminal gives the reason. With the connection still open, the voice
server can say goodbye. You can read the saved turns immediately and
try speaking again when energy is available.

### E. Resume after a restart

Press `r` to continue. With several saved conversations the menu lists the
newest first. Press Enter to select it or `q` to cancel. A conversation
with an unanswered question lets you edit the question before trying it as
text. An interrupted research-and-write request continues its saved work
item. For example, if it had already read the requested page, the remaining
step is to write the note. Starting voice again obtains a fresh grant.

### F. Review a saved conversation in Pi

Pressing `v` opens a saved voice conversation or a saved text request
in Pi. A confirmed note appears below the turn that saved it. Use
`/copy-message` to copy a selected message as text. Use `/results` to read,
copy, or open a note in the system's default app. `/back` returns to
the Fluxibri menu. Reviewing saved turns
and notes requires neither an inference request nor a voice lease.

### G. Wait while a text question runs

`[2]` (or typing a question at the menu) runs the answer in a child process
that replies in one block. The progress line shows elapsed seconds while you wait. The menu returns
when the answer is printed. A read-only turn that reaches the small model's
output limit can try the large tier once if no tool ran. Powergate evaluates
that request within the original time limit. If the reply is still
incomplete, Ask shows any partial text with a warning and leaves it out of recall.
Paste blocks into the Pi editor and press Enter to submit them as one
question. Press `k` to copy the most recent response from
the menu, with its source line breaks and indentation.
If the weather question needs a location, answer it with a place name in the
same prompt. After a successful note write, Enter reads the note and `[o]`
opens it in the default app. After resuming work in another conversation,
you can still read the confirmed note in the original conversation via
`/results`.

The requested work can require the large tier even when phrased as a polite
question. Ask can provide code and local launch steps. The household tool
catalog has no project workspace or program launcher. The dossier skill
also requires report or dossier wording.

Everyday tool journeys include current local time and date, reading current
energy readings, appending to a shopping note, local memory lookup, current
public information and code examples. An explicit shopping-list addition
preserves the previous entries. Reading a missing note reports that the
requested file is absent. Memory and energy answers use the same local
model and tool path. Ask labels the test mode; simulated readings are
available in the operator's energy view. Choosing when to operate a real
appliance requires its demand and the available surplus over time.

<a id="f-text-question-with-a-search"></a>

### H. Text question with a search

Select `[2]` and ask for current information. Ask shows when it searches
or reads a source. The answer should cite the page that supports a claim
for the requested place and date. The tool result provides evidence;
correct interpretation of that evidence remains part of model quality.
If a weather question has no place, Ask asks for it before searching and
keeps the original question. In managed voice, the place can be the next
utterance or come from the immediately preceding weather request.

For opening-hour questions with a full date, the search keeps that date
and looks for a matching passage on a fetched page. A snippet alone cannot
confirm the date. General hours and dated closures can coexist on the same
page, so the final answer checks the exception. Ask uses the URL the user
supplies for a direct, single-source read. An affirmative request to search
the public web and save a note uses the same ordered work checkpoint as
other research-and-write requests. The checkpoint advances after a page
is read and keeps that source text separate from search previews. If reading
fails, continuing the task repeats the unfinished research step. A retried write uses the same
note filename and preserves an existing task file.
For a note based on a specific source, ask Fluxibri to read one explicit
URL and save the result. You can put the URL at the beginning or end of
the request. The workflow binds the fetch to that address and records the
confirmed note as a durable result.

<a id="h-inspect-the-same-page-in-the-browser"></a>

### I. Inspect the same page in the browser

Supply one public URL and ask to open it in the Fluxibri browser and read
the page title. The resulting tab stays open. Check its address and title
or continue browsing there. The command `fluxibri browser https://example.com/`
opens and reads that address directly.

The pilot requires an installed Chromium browser and Node.js 22 or later. It
opens an explicitly supplied public link in a dedicated browser profile.
Quit that browser instance when finished to close its local debugging listener.

### J. Hand over a document from disk

You have a letter or a bill and want to find the due date. Press `2` and
include its full path with the question. You can drag the file from Finder
into the terminal input to paste the path. Choose a text file for a first try.
For a PDF with selectable text the operator needs to have installed
`pdftotext`. Reading text in a photo uses the optional Tesseract tool.

Fluxibri extracts text on the machine that can access the file. The receipt
identifies the extraction method and how much text was available for the
answer. A limited grant can restrict both pages and characters. Compare a
date or amount with the original, especially when the receipt describes an
excerpt. An image-only PDF needs a different path, and interpreting a
picture requires a vision-capable worker. A missing file, unavailable
converter or path outside the permitted locations produces a reason.
[Document requirements](prd.md#43-text-and-vision)

## Coverage today

Run the four automated journeys with `make test-session`. They use the actual
session socket, Ask, scheduler and Powergate as the journey requires. They
substitute a scripted worker, simulated meter and voice runtime at the system
boundaries. Each test has its own files and local endpoints. The roles below
describe expected users of the product. Evidence from observing people use
Fluxibri is collected through separate sessions on a configured installation.

| Person and situation | What makes the automated journey pass |
|---|---|
| Household member planning tomorrow | A weather question without a location makes zero model requests. The reply adds the location to the original question, and the answer is available in the saved conversation. |
| Hands-free user interrupted by a cloud | The gate revokes voice at renewal. The saved exchange remains readable and the next session obtains a fresh lease. Ending the session releases the lease. |
| Solar operator leaving a task overnight | The task stays pending during refusal. After the scheduler restarts into surplus, the original task number leads to one result in the API and CLI, with one upstream request. |
| Developer integrating a local script | After the last valid meter sample expires, interactive and background requests get their configured HTTP retry delays. The worker receives only the request sent after recovery. |

| What the person experiences | What the repository checks | What to check on the installation |
|---|---|---|
| Open the menu, type a question, see the energy view or continue a conversation | `scripts/test_launcher.py` checks key routing, status wording, cancellation, copy and resume using sample responses | The installed command opens from outside the checkout, and the energy view agrees with the current source |
| Speak and listen | `voice/tests/test_voice.py` checks progress events, refusals and release after a broken connection. The session tests cover resuming with a fresh grant. | Speak through the real microphone, listen through the speaker, and check that the microphone reopens after playback |
| Save research and return to it | Voice and terminal tests cover a timeout after reading a source, continuing by work ID and finding the confirmed note in the requesting conversation | Interrupt after the source read, resume, open the resulting note and check its contents against the source |
| Queue a job during an energy pause | Scheduler tests cover refusals, a failed write, and a completed result awaiting archiving. Menu tests create a queued task and read a finished result. | Follow one task number across a real energy pause and a later background grant |
| Ask about a local file | `harness/test_documents.py` exercises paths, local extraction, unavailable converters and excerpt limits | Drop a real file into the terminal and check a known detail against the original |
| Understand a refusal | Gate tests cover stale readings, required tiers and retry guidance. Menu tests cover the banner and status view. | Check the explanation on the client you actually use, including a loss of contact with the gate |

The runbook records the conditions of each deployment check. A passing
runtime test or an answer generated under simulated power cannot establish
that the household microphone, speaker or real plant supplied that run.
[Acceptance evidence](operations.md#acceptance-evidence)
