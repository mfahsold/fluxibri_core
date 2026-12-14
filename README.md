# Fluxibri — solar-powered local AI inference

Fluxibri runs local AI on the computers you already have, when your
household has power to spare. **Powergate** checks your energy budget before
each request and sends admitted work to a device that can handle it. Queue
jobs that can wait, or ask by voice or text when the budget allows it. The
same policy is available to other apps through an OpenAI-compatible API.

Suppose you want a checklist for a museum visit. Give Fluxibri the museum's
visitor page and ask it to save a short note. If work pauses after it has read
the page, you can continue by topic later. Once saved, the note opens from the
original conversation, even when there is too little power for a new answer.

[Fluxibri documentation](https://mfahsold.github.io/fluxibri_core/) ·
[Install on Apple Silicon](https://mfahsold.github.io/fluxibri_core/install/#workstation-macos-apple-silicon) ·
[Try it without solar panels or models](#try-the-energy-policy-without-models) ·
[OpenAI-compatible API](https://mfahsold.github.io/fluxibri_core/harness-contract/) ·
[Latest release](https://github.com/mfahsold/fluxibri_core/releases/latest)

[![Python 3.9+](https://img.shields.io/badge/python-3.9%2B-3776AB)](powergate/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

## When to use Fluxibri

- **Fit AI work around solar surplus.** Save a job in the evening and retrieve
  its result by the same task number after the scheduler runs it with a grant.
  For interactive requests, Powergate explains a refusal and tells clients
  when to check again. [Energy policy](docs/power-signals.md)
- **Give different devices useful roles.** A Mac or a Jetson can run the
  language model while a Raspberry Pi handles speech. The gateway checks
  capabilities and free slots before choosing a worker.
  [Architecture](docs/architecture.md)
- **Pick up work after an interruption.** A tracked report keeps its confirmed
  sources and finished sections. Reopen saved conversations and notes while
  the model is waiting for power. [Resume work](docs/operations.md#resume-research-and-writing-in-text-or-voice)

A local model server is enough if you need a single model endpoint on an
always-powered computer. Use a home automation platform to control appliances
or manage an inverter. Emergency assistance and services with guaranteed
response times require a setup designed for continuous availability.
[Where Fluxibri fits](docs/vision.md#where-fluxibri-fits)

## For the household

On a configured Mac, open Terminal and type `fluxibri`. The first line tells
you whether you can speak or ask a question. The controls are in English.
Günther, the default assistant, speaks German.

| If you want to… | In the menu |
|---|---|
| Ask a question quietly | Press **2** or type your question. The sun icon in the Mac menu bar also takes text questions. |
| Speak with Günther, the default voice | Press **Enter** to start. Speak and pause for the answer. **Ctrl+C** ends the conversation. |
| Find out why a request is waiting | Press **3** to see household demand, battery level and which requests the current power budget allows. |
| Leave a task for later | Press **4**, then **n** and describe it. Return to **4** to read the finished result by number. |
| Pick up interrupted work | Press **r** and choose the saved conversation. You can also ask to continue a named report in the same profile. |
| Read a note you already saved | Press **v**, choose the conversation and enter `/results` to read, copy or open the file. |
| Copy the latest answer or result | Press **k** in the terminal menu or choose **Copy** above the result in the Mac menu bar. |

On the Mac, the **Conversations** and **Tasks** tabs are also available
from **☀ Fluxibri** in the menu bar. Run `fluxibri chats` or
`fluxibri tasks` to list the same records from the command line.

The household guide also covers copying an answer and reviewing what the
assistant remembers. [Household guide](docs/guide.md) · [Walk through a day with Fluxibri](docs/user-journey.md)

## Quickstart

For the reference installation you need an Apple Silicon Mac, Python 3.9 or
later and the Xcode command line tools. The installer asks before downloading
model weights. The first setup uses a simulated solar installation. To ask by
text, install the Pi agent harness and have a local model ready. Voice also
needs the speech recognition and synthesis services. [Workstation setup and prerequisites](docs/install.md#workstation-macos-apple-silicon) · [Pi installation](https://docs.pi.dev/latest/quickstart)

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh
```

Open a new Terminal window and run `fluxibri status` to see what the current
power reading permits. To try the museum example, run this request when model
work is available. It fetches the public page and asks for a short note.

```bash
fluxibri "Lies https://www.deutsches-museum.de/museumsinsel/besuch/oeffnungszeiten und schreibe ein kurzes Dossier zum Museumsbesuch."
```

If the answer pauses after reading the page, use the same topic to continue.
When the assistant confirms that the note was saved, type `fluxibri` and use
**v** to find it. The default folder is `~/.fluxibri/notes/`.

```bash
fluxibri "Setze das Dossier zum Museumsbesuch fort."
```

A long dossier is written in sections. If the run pauses, Fluxibri keeps the
confirmed sections with the work and continues from there when you resume.
Once the requested length is reached, it saves one finished note.
[Resume research and writing](docs/operations.md#resume-research-and-writing-in-text-or-voice)

### Try the energy policy without models

You can try the power decision on a computer with Git, Make, curl and Python
3.9 or later. In a checkout on a machine without running Fluxibri services,
start the simulated day, look at the result and stop the demo.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
make down
```

Look for `allowed` and `reason` inside `decision`. A refusal is a valid result
as the simulated day passes. This demo starts the simulator and Powergate.
Generating an answer requires a configured model. [Connect a real solar inverter](docs/guide.md#connect-the-inverter)

## The central rule

**Powergate makes every energy decision in normal operation.** It subtracts
household use, battery charging and a reserve from solar production. A voice
session and a queued job each need their own minimum surplus. A short typed
question can use a configured battery buffer or an explicitly enabled cheap
tariff. When a meter reading is missing, invalid or too old, Powergate pauses
model work and reports the reason. [Energy signals and policy](docs/power-signals.md)

## What you get

- **Local voice, text and vision.** Speech recognition, the language model
  and the speaking voice can run on separate devices. Compatible applications
  can submit text and images. Each model call goes through Powergate.
  [How the components fit together](docs/architecture.md)
- **Notes and source-backed research.** Fluxibri saves Markdown files and
  remembers which step of a tracked report succeeded. Reading a saved note
  needs no new model call. Inference stays on local workers. Web research can
  send search terms to providers and contact the websites you ask it to read.
  [Ask a question or save an answer](docs/guide.md#ask-questions)
- **Work for the next solar window.** You can queue a task while the models
  are paused. The background scheduler checks the energy budget and saves the
  answer when it runs. On a Mac, start the background service with
  `fluxibri scheduler start`.
  [Tasks for later](docs/guide.md#tasks-for-later)
- **A gateway for other applications.** Use `GET /power` for an energy verdict,
  `/v1/chat/completions` for OpenAI-compatible requests, or the ACP bridge for
  an editor. The terminal menu is optional. [Harness contract](docs/harness-contract.md) · [Editor integration](docs/harness-acp-bridge.md)

## Installation and operations

Start with the workstation. Add devices for the roles you need. The reference
profiles cover Apple Silicon, NVIDIA Jetson, a Snapdragon ThinkPad and
Raspberry Pi 5. Each profile lists its services, model packs and supervision.
[Installation by device](docs/install.md) · [Model catalog](docs/models.md#catalog)

To explore how Fluxibri assigns work, run the example on any checkout. It
prints why each candidate fits or is ruled out, without changing any devices.

```bash
python3 scripts/placement_report.py deploy/placement.example.json --explain
```

Hardware comparisons use a particular task and model pack. For example, on a
Jetson Orin Nano Super running Gemma 4 E2B QAT UD-Q4_K_XL, two short lookups
finished in a median of 0.30 seconds together and 0.45 seconds when run one
after the other. Individual requests took longer under concurrency. The
experiment used real inference and a simulated solar decision. [Placement method](docs/architecture.md#model-placement) · [Task timings and measured module energy](docs/models.md#bounded-task-latency-and-jetson-energy-2026-12-11)

For a running system, `fluxibri doctor` checks the configured services. For a
development checkout, run the appropriate verification target. [Operations and troubleshooting](docs/operations.md)

```bash
make verify-local  # Gate, harness, session, ACP, and repository checks
make verify        # Also test voice and build the native macOS client
make doctor        # Check the configured runtime
```

## What lives in the repository

| Path | Responsibility |
|---|---|
| `powergate/` | Energy measurements, policy and model routing (Python standard library) |
| `harness/` | Interactive questions, memory and the solar-driven task scheduler |
| `voice/`, `app/`, `bin/fluxibri.py` | Voice runtime, native audio client, macOS menu-bar app and CLI |
| `fluxibri/` | Session service, turn planning and terminal menu |
| `workers/`, `deploy/` | Model servers, host profiles and harness wiring |
| `bridges/` | ACP integration and local browser handoff |
| `docs/` | Household guide, product, installation, architecture and operations |
| `archive/` | Retired upstream Haru voice implementation and license notices |

## Product and architecture

[Product requirements](docs/prd.md) · [User journeys](docs/user-journey.md) ·
[System invariants](docs/invariants.md) · [Project vision](docs/vision.md) ·
[Architecture decisions](docs/decisions.md)

## Status

The documentation site follows the `main` branch. Check the changelog when
comparing your installed version with this guide. The acceptance record
identifies which workflows have automated coverage, which ran on hardware
with simulated power and which still need a real solar or microphone test.
[Changelog](CHANGELOG.md) · [Acceptance evidence](docs/operations.md#acceptance-evidence)

## License

Fluxibri's own gate, harness and active voice runtime use the MIT license.
Archived Haru code, other upstream components and model packs have their own
terms. [MIT license](LICENSE) · [Licenses and attribution](docs/licenses.md)
