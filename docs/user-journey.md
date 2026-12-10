---
title: "User journey"
description: "How household members start Fluxibri, speak or type, resume conversations, and check which tests cover each user flow."
updated: 2026-12-10
---

# User journey

The audience is one household, not a developer. Everything below is what a
person sees and hears; internal names appear only in the mapping tables.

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
        ┌───────────┬───────────┼───────────┬────────────┐
        ▼           ▼           ▼           ▼            ▼
       Mac        Jetson       T14s       Pi 5       Omarchy (Lease)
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

1. `fluxibri` prints the banner: `☀️ Sonne: 1200 W · Akku: 55 % · Überschuss: +800 W · Volle Sonne — bereit`,
   `Möglich: Sprechen (bis 12 Min.) · Fragen (volle Stärke)`.
2. Enter → `[1]` → `fluxibri: ☀ fluxibri: 12 min Gesprächszeit`, devices, `Modus: abwechselnd …`.
3. Speak → the turn above → answer is spoken.
4. Ctrl+C → the session ends, the record is kept, the menu says `Gespräch beendet.` and now offers
   `[r] Fortsetzen  Letzte Unterhaltung weiterführen: „…" (1 Runde)`.

### B. Evening, battery low

1. Banner: `🌙 Sonne: 0 W · Akku: 12 % · Gerade Pause (spart Netzstrom)`, `Grund: Keine Solarproduktion und der Akku ist unter der Schutzgrenze (nächster Versuch in ca. 5 Min.)`,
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
`session_owner_restarted` - or `closed` after a clean exit. `[r]` starts the
same conversation: new lease, same turns, Pi continues its own session file.
With more than one saved conversation it first shows a numbered list (newest
first, `Enter` takes number 1, `q` cancels); one conversation resumes without
a menu. Each line reads like `… · 3 Runden · 09.12.` and never shows an empty
title: if the last turn was aborted, the excerpt comes from the last
completed exchange.

### G. Wait while a text question runs

`[2]` (or typing a question at the menu) runs the answer in a child process
that replies in one block. The line `Fluxibri denkt nach …` counts the
elapsed seconds in place (`(12 s)`) so the wait is visible; the menu returns
when the answer is printed.

### F. Text question with a search

`[2]` → `Ich schaue kurz im Netz.` is spoken, the search tool runs, the answer
carries the grounding rule. If the model only *promises* a search, the routing
forces the tool for explicit search and weather intents. Once that forced
search succeeds, the tool list is released for one follow-up round: the same
turn can still write the note it researched instead of only describing it.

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
