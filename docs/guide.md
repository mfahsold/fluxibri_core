# Fluxibri — the simple guide

This guide is for anyone who wants to use Fluxibri without learning the
technology behind it. It uses plain language; the technical documentation is
in [install.md](install.md) and [operations.md](operations.md).

## What is it?

Fluxibri is a household assistant that computes only when your own solar
installation has enough power to spare. You ask a question; the house decides
whether it can answer now or tells you when it can. The installation's power
belongs to the household first, and artificial intelligence receives only the
surplus. That is why a "no" from Fluxibri always has a reason, and why you get
to hear that reason.

## Installation

You need a Mac with Apple Silicon and, once, the
[Apple command line tools](https://developer.apple.com/xcode/resources/)
(`xcode-select --install` prompts if they are missing). Then:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh
```

`install.sh` sets everything up and starts it again at every login:

| Service | What it does |
|---|---|
| Model server | The house's language models; downloads **nothing** without telling you |
| Demo plant | A simulated sun until your inverter is connected |
| Power gate | The guard between your questions and the models |
| Vision channel | Understands images; only installed when its model is already present |
| Fluxibri Voice | The voice runtime and its native microphone client |

On first start the model packs are missing (about 4–11 GB, once). The script
asks in plain language whether to download them now. `J` accepts; `n` leaves
them alone and prints the command for later.

**If something seems wrong, run the script again (`bash install.sh`).**
Everything is repeatable from the ground up. It does not install anything
twice, never overwrites your household settings, and ends with the doctor's
verdict.

## Ask questions

The simplest route is the **sun icon in the menu bar**: click it, type a
question, press Enter. The same window shows whether the sun currently permits
an answer, and the **Check** button calls the doctor.

In a terminal, from any directory:

```bash
fluxibri "What is the plan for today?"
fluxibri status      # solar power, surplus, decision
fluxibri doctor      # when something does not work
```

If `fluxibri` is not found immediately after installation, close the terminal
and open it again. From the project directory, the long form remains
available: `python3 harness/ask.py "…"`.

When there is enough solar power, the answer arrives. When there is not, you
get **one honest sentence**, for example:

> ☀️ Too little solar power right now — ask again in 15 minutes. The gate does
> not borrow grid power.

There is no error and no hidden waiting loop: "not now, but then" is the
system's promise.

## Talk to the house

Start **Fluxibri Voice**. Its default assistant persona is **Günther**:

```bash
fluxibri voice
```

The target interface is `fluxibri` without arguments: a TUI with voice
selected by default and switching to text, status, or tasks without a second
backend. Until that TUI is implemented, use `fluxibri voice` directly.
`fluxibri talk` remains a compatibility alias for existing installations.

The voice command uses the same runtime that can also be started directly:

```bash
cd ~/Projects/fluxibri_core/voice && GATE_URL=http://127.0.0.1:8091 ./talk.sh
```

Speak into the microphone; you speak first, and a pause of about one second
ends your turn. What the assistant can do:

- **Listen and answer** — speech recognition runs locally or on the Pi, the
  brain runs on the Jetson, and a small German speech model on the Pi provides
  the mouth. It begins answering while the rest is still being generated.
- **Remember things** — "Remember that the tomatoes are red" goes into the
  house's shared memory, the same store used by text requests.
- **Write and read notes** — "Write milk and bread in the shopping note."
- **Search the web** — "Search the web for who the chancellor is." Public
  search results, no subscription and no cloud inference.
- **Report honest energy figures** — "How much surplus do we have?" reads the
  gate instead of guessing. When solar power runs out, it says goodbye in a
  spoken sentence instead of going silently dead.

To test without a microphone, run `python3 scripts/voice_probe.py --seconds 20`
from the repository. It sends a question as an audio file and saves the answer
as a WAV file for `afplay`.

> **Development mode:** `POWERGATE_MODE=off` gives the gate a simulated sun so
> everything can be tested without waiting for the weather. Real behaviour is
> `make dev-on`; then the rule is again "only when the sun pays for it" after
> `make dev-off`. Development gives 120-minute voice grants and bypasses the
> energy gate; it is not a measurement of real solar operation.

## Daily operation

- **Do not start `make up` alongside the installed services.** They start
  automatically at login. `make up` is for trying things without an
  installation; two processes cannot own the same port.
- **The demo plant lives a real day**: solar surplus during daylight, darkness
  and honest refusals at night. Once the real plant is connected, the gate
  shows real values.
- **Logs** are in `~/Library/Logs/` (`bonsai-serve.log`, `powergate.log`,
  `plant-sim.log`) when the doctor leaves questions open.

## Tasks for later

Things that do not need to finish immediately (summaries, backup checks) can
be queued as files in `tasks/`:

```bash
cp tasks/examples/digest.json.example tasks/001.json
```

The task runner starts as soon as the sun permits. Leaving a task overnight
does no harm; it simply waits. Finished tasks are marked `.done` or `.failed`
and returned to the same directory.

The command does this without manual file editing:

```bash
fluxibri task "Summarize my notes"
```

## Connect the inverter

One line in one file:

```bash
nano ~/.fluxibri/powergate.env        # or any editor
```

Point `ENERGY_ENDPOINT=...` at your plant's address. Its required format and
how to check it are in [power-signals.md](power-signals.md). Then retire the
demo plant:

```bash
python3 scripts/setup.py --uninstall-gate   # remove demo plant
python3 scripts/setup.py --install-gate     # restart the gate with the real plant
```

## When something does not work

```bash
python3 scripts/doctor.py
```

The doctor asks every participant in turn and says at the end what to do. The
three most common cases:

| What you see | What it means |
|---|---|
| "too little solar power" | Night or cloud — ask later; that is the concept |
| "daily budget exhausted" | Background tasks reached their daily limit; continue tomorrow |
| first answer takes a long time | Models are loading, up to a minute; later answers are faster |

Everything else — editor integration, Raspberry Pi, Jetson, Omarchy hosts,
and privacy — is in the technical documentation, starting with
[install.md](install.md).
