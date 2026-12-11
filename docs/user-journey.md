---
title: "User journey"
description: "How household members start Fluxibri, speak or type, resume conversations, and check which tests cover each user flow."
updated: 2026-12-11
---

# User journey

These journeys show how people use the reference household clients. For
programmatic access to the same inference layer, see the
[harness contract](harness-contract.md).

## Ways in

```text
                     ┌────────────────────────────┐
                     │  Mensch am Rechner         │
                     └──────────┬─────────────────┘
        ┌───────────────────────┼────────────────────────┐
        ▼                       ▼                        ▼
  `fluxibri`              `fluxibri voice`         `fluxibri "Frage"`
  Menü + Status          direkte Sprachsitzung      Text von überall
        │                       │                        │
        └──────────────► fluxibri-sessiond ◄─────────────┘
                                │
                     Powergate (die Entscheidung)
                                │
        ┌───────────┬───────────┼───────────┐
        ▼           ▼           ▼           ▼
       Mac        Jetson       T14s       Pi 5
     Text+Vision  Sprachgehirn NPU/CPU   ASR/TTS/Vision
```

## The conversation record

One durable object, two halves (see [architecture.md](architecture.md)):

```text
  Conversation (bleibt)                        Lease (stirbt)
  ─────────────────────                        ──────────────
  id, Profil, Turns, Transcript,               lease_id, lifecycle,
  Antwort, Metadaten                          power, grant, deadline

  create ──► CREATED ──start──► STARTING ──grant+runtime──► ACTIVE
                │                │                           │
                │                │ refused / error           │ renew refused
                │                ▼                           ▼
                │              FAILED ◄─────────────────── FAILED
                │                │
                └──end──────────►│◄──────end / client exit─────┐
                                 ▼                              │
                               CLOSED ◄─────────────────────────┘

  Dienst-Neustart:  ACTIVE/STARTING auf Platte ──► FAILED
                    („session_owner_restarted", power unknown)

  Fortsetzen:       beliebiger Endzustand ──start──► STARTING
                    gleiche Conversation-ID, neuer lease_id, neuer Grant
```

## One voice turn, as the person experiences it

```text
  du sprichst            ┌──────────────────────────────────────┐
  ───────────            │ Statuszeile im Terminal              │
                         ├──────────────────────────────────────┤
  Rede beginnt  ───────► │ „du sprichst"                       │
  1 s Stille    ───────► │ „du bist still, Günther antwortet"   │
  Brain beginnt ───────► │ „Günther denkt nach"      (Server)   │
  Werkzeug läuft───────► │ „Günther sucht im Netz"   (Server)   │
                         │ „Günther liest eine Quelle"          │
  erste Wörter  ───────► │ „Günther antwortet"       (Server)   │
  Antwort klingt────────► │ „Günther spricht (Mikrofon stumm)"  │
  Satzpause     ───────► │ bleibt „Günther spricht"            │
                         │ (Mikrofon öffnet erst, wenn die      │
                         │  Warteschlange leer ist)             │
  Antwort fertig───────► │ „bereit: sprich, Günther hört zu"    │
                         └──────────────────────────────────────┘
```

The server's stage (`thinking`, `tool` with the tool name, `speaking`)
replaces the audio line while it applies; `done` clears it and the audio
state shows again. The client owns the German wording, the server sends
language-neutral codes.

**Ending:** Ctrl+C (or `q`, `Esc`, Ctrl+D) is the way out of voice mode.
Started from the `fluxibri` menu it returns to the menu (`Gespräch beendet.`);
started as `fluxibri voice` it returns to the shell. The conversation record
stays, so `[r] Fortsetzen` can continue it, and the complete last exchange
stays in the scrollback instead of disappearing with the live preview. An
interrupt is not an error and must not print a traceback or a failure status.
`fluxibri feedback gut|schlecht` labels the last turn for later calibration.

## Where a request decides

```text
 POST /v1/chat/completions
   │
   ├─ Bild im Body? ──ja──► decide_vision ──► erlaubt? ──nein──► 503 + Retry-After
   │                                        │ ja
   │                                        ▼
   │                                   Named Model? draw ≤ gewährt? ──nein──► Grant-Modell
   │
   ├─ Voice-Modellname? ──ja──► 400 „POST /v1/session"
   │
   └─ sonst ──► decide(Tier aus Überschuss) ──► erlaubt? ──nein──► 503
                                                   │ ja
                                                   ▼
                                          Kanal kühlt ab? ──ja──► 503 + Kanalname
                                                   │ nein
                                                   ▼
                                     weiterleiten · Ledger · Entscheidungs-Log
```

## The scenarios, played through

### A. Morning with sun

1. `fluxibri` shows `Sprechen möglich · Fragen möglich`. Live wattage, battery
   state and the expected voice allowance are available under `[3] Energie`.
2. Enter → `[1]` → `fluxibri: ☀ fluxibri: 12 min Gesprächszeit`, devices, `Modus: abwechselnd …`.
3. Speak → the turn above → answer is spoken.
4. Ctrl+C → the session ends, the record is kept, the menu says `Gespräch beendet.` and now offers
   `[r] Fortsetzen  Letzte Unterhaltung weiterführen: „…" (1 Runde)`.

### B. Evening, battery low

1. The banner shows `Gerade Pause`, the reason, and when to check again,
   `Tipp: Unter [4] Aufgaben kannst du trotzdem schon etwas für später vormerken.`
2. Enter → the voice start is refused; the TUI explains it in one German sentence and names the next step.
3. `[2]` question → 503 is translated: `☀️ Zu wenig Sonnenstrom gerade. Das Tor leiht keinen Netzstrom …`
4. `[4]` → create a task; it runs when the sun pays.

### C. The local service is not running

`fluxibri` prints `Der lokale Fluxibri-Dienst läuft gerade nicht.` and
`So startest du ihn:  fluxibri service start`; nothing else pretends to work.

### D. The sun goes away mid-conversation

At the next turn boundary the gate refuses the renewal. The voice server speaks
a goodbye, the terminal shows the grant line with the reason, the microphone
closes. The conversation record stays for a later resume.

### E. Resume after a restart

After a sessiond restart the conversation is `failed` with
`session_owner_restarted` - or `closed` after a clean exit. `[r]` offers the
action for the stored result. An unanswered question can be edited before a
text retry. A saved intermediate step resumes the exact work item by ID.
Continuing a completed voice exchange takes a fresh lease and uses the same
Pi session file.
With more than one saved conversation it first shows a numbered list (newest
first, `Enter` takes number 1, `q` cancels); one conversation resumes without
a menu. Each line reads like `… · 3 Runden · 09.12.` and never shows an empty
title: if the last turn was aborted, the excerpt comes from the last
completed exchange.

### F. Review a saved conversation in Pi

`[v] Chat ansehen` opens a saved voice conversation or a saved text request
in Pi. A confirmed note appears below the turn that saved it. Use
`/kopieren` to copy a selected message as text. Use `/ergebnisse` to read,
copy, or open a note in the system's default app. `/zurueck` returns to
the Fluxibri menu. Reviewing saved turns
and notes requires neither an inference request nor a voice lease.

### G. Wait while a text question runs

`[2]` (or typing a question at the menu) runs the answer in a child process
that replies in one block. The line `Fluxibri denkt nach …` counts the
elapsed seconds in place (`(12 s)`) so the wait is visible; the menu returns
when the answer is printed. A read-only turn that reaches the small model's
output limit can try the large tier once if no tool ran. Powergate evaluates
that request within the original time limit. If the reply is still
incomplete, Ask shows any partial text with a warning and leaves it out of recall.
Paste blocks into the Pi editor and press Enter to submit them as one
question. Use `[k] Antwort kopieren` to copy the most recent response from
the menu, with its source line breaks and indentation.
If the weather question needs a location, answer it with a place name in the
same prompt. After a successful note write, Enter reads the note and `[o]`
opens it in the default app. The original conversation still shows the
confirmed note under its writing turn when the session owner has a receipt.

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

In Ask, say `Öffne https://example.com/ im Fluxibri-Browser und nenne die Überschrift.`
The resulting tab is visible and stays open for handoff. The answer reports
the observed address and title. `fluxibri browser https://example.com/`
opens and reads the page directly without a model round.

The pilot uses an installed Chromium browser and Node.js 22 or later. It
only opens an explicitly supplied public link and reads the visible page.
The user can continue in the dedicated browser profile. Use that profile
for public pages during the pilot. Quit the Fluxibri browser instance
when finished to close its local Chromium debugging listener.

## Coverage today

| Journey step | Code | Test | Covered? |
|---|---|---|---|
| Banner with sun / pause / unreachable plant | `tui._render_banner` | `test_launcher.TuiTest` | yes |
| Menu routing [1] [2] [5], direct question | `tui.run` | `test_launcher.TuiTest` | yes |
| Resume entry: only finished conversations, newest first | `tui._saved_sessions` | `test_launcher.TuiTest` | yes |
| Resume line text (rounds, excerpt) | `tui._rounds`, `_excerpt` | `test_launcher.TuiTest` | **added** |
| Voice start / refusal / revoke | `voice_client.run_session`, `SessionService` | `tests/session`, `powergate/test_server` | yes |
| Progress stages (thinking, tool, speaking) | `ChainServer.send_status`, Swift `stageLine` | `test_pi_reports_progress_stages_for_the_client` | yes |
| Grant refusal wording | `presentation.explain_power_reason` | `test_launcher` (banner) | partial |
| Refusal wording for HTTP errors | `presentation.explain_http_reply` | - | **gap** |
| Session list wording (German lifecycle) | `voice_client._summary` | - | **gap** |
| Half-duplex turn machine | Swift `Audio.swift` | build only | **gap** (hardware) |
| MLX idle tail | MLX server | measured by hand | **gap** |

"Dynamically generated data" in this project means ids, timestamps, turn
counts and grants, all produced at runtime. The service tests exercise them
with real clocks and real files; the UI tests feed fixed dictionaries. The new
UI tests add the awkward cases (missing fields, `None`, unknown lifecycle) so
a record from an older version cannot crash the menu.
