#!/usr/bin/env python3
"""Ask the household one question — the friendly front door for people who
do not want to learn curl.

    python3 harness/ask.py "Was ist der Plan für heute?"
    python3 harness/ask.py --voice          # one voice turn (needs a running voice stack)

Everything the gate refuses is translated into one honest sentence instead
of an HTTP error. Only the standard library; German by choice — this is the
message a person in this house reads.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.error
import urllib.request

DEFAULT_URL = os.environ.get("FLUXIBRI_URL", "http://127.0.0.1:8091")
MEMORY_BUDGET_TOKENS = 600  # ask is a front door, not a document: facts+recall fit beside it
DEFAULT_CHAT_TIMEOUT = 600.0  # match the Powergate text-channel deadline
SYSTEM_PROMPT = (
    "Du bist Fluxibri, ein hilfreicher deutschsprachiger Assistent. "
    "Beantworte die Frage direkt und konkret. Bei Programmierfragen darfst "
    "du vollständigen Beispielcode und lokale Build-/Startanweisungen "
    "liefern, auch für 3D-Spiele. Sage nicht pauschal, dass du solche Spiele "
    "nicht programmieren kannst; wenn Engine oder Zielplattform fehlen, wähle "
    "eine einfache Option oder frage gezielt nach. Behaupte nicht, Code auf "
    "dem Rechner des Nutzers geschrieben, "
    "kompiliert oder gestartet zu haben, sofern du das nicht tatsächlich über "
    "ein verfügbares Werkzeug getan hast. Für aktuelle Fakten nutze nur "
    "Informationen, die in der Anfrage oder dem lokalen Kontext vorliegen; "
    "wenn sie fehlen, sage das ehrlich und erfinde keine Quellen oder Details."
)


def _load_memory(arguments):
    """The shared eternal memory, unless the caller opts out. Same
    resolution as scheduler: the default dir, one place."""
    if arguments.no_memory:
        return None
    from memory import Memory, default_dir
    return Memory(os.path.expanduser(arguments.memory_dir or default_dir()))


def post_chat(base, question, timeout=DEFAULT_CHAT_TIMEOUT, model=None):
    payload = {"messages": [
        {"role": "system", "content": SYSTEM_PROMPT},
        {"role": "user", "content": question},
    ]}
    # Naming is routing (gate contract): a model the table knows rides to its
    # channel; an unnamed ask takes whatever the verdict deems affordable.
    if model:
        payload["model"] = model
    body = json.dumps(payload).encode("utf-8")
    request = urllib.request.Request(
        base.rstrip("/") + "/v1/chat/completions",
        data=body, headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, json.loads(response.read().decode("utf-8")), {}
    except urllib.error.HTTPError as error:
        try:
            payload = json.loads(error.read().decode("utf-8"))
        except ValueError:
            payload = {}
        retry = error.headers.get("Retry-After") if error.headers else None
        return error.code, payload, {"Retry-After": retry}
    except (urllib.error.URLError, OSError, TimeoutError) as error:
        # A missing local Powergate is an expected operational failure, not a
        # traceback. Distinguish a slow local model from a dead gate.
        reason = getattr(error, "reason", error)
        reason_text = str(reason).casefold()
        kind = ("timeout" if isinstance(reason, TimeoutError)
                or "timed out" in reason_text or "timeout" in reason_text
                else "unavailable")
        return 0, {"error": {"type": kind, "message": str(reason)}}, {}


def friendly(status, payload, headers):
    """One honest sentence per gate refusal, in the language of the house."""
    if status == 200:
        message = (payload.get("choices") or [{}])[0].get("message", {})
        return str(message.get("content") or "").strip() or "(leere Antwort)"
    error = (payload or {}).get("error", {}) if isinstance(payload, dict) else {}
    kind = error.get("type", "")
    retry = headers.get("Retry-After")
    minutes = ""
    if retry:
        try:
            minutes = " — frage in %d Minuten wieder" % max(1, int(retry) // 60)
        except ValueError:
            minutes = ""
    if status == 429:
        # the one-slot verdict arrives as type "session"; the slot conflict
        # is its own sentence.
        return "🎙️ Es spricht schon jemand mit dem Haus.%s" % minutes
    if kind == "power":
        return "☀️ Zu wenig Sonnenstrom gerade%s. Das Tor leiht keinen Netzstrom — versuch es später nochmal." % minutes
    if kind == "power_budget":
        return "🔋 Das Tages-Budget für Hintergrundarbeiten ist aufgebraucht (%s).%s" % (
            error.get("message", ""), minutes)
    if kind == "session":
        return "🎙️ Sprachanfrage: %s" % error.get("message", "gerade nicht möglich.")
    if kind == "unavailable":
        return ("🔌 Das lokale Powergate ist nicht erreichbar (%s). "
                "Prüfe den lokalen Powergate- und Energie-Dienst; es gibt "
                "keinen Cloud-Fallback.") % error.get("message", "Verbindung fehlgeschlagen")
    if kind == "timeout":
        return ("⏱️ Die lokale Anfrage hat das Zeitlimit überschritten (%s). "
                "Powergate wird nicht als unerreichbar eingestuft; prüfe "
                "Modell und Kanal und versuche es erneut.") % error.get("message", "Timeout")
    if kind == "upstream":
        # The channel is in the table but nobody answered: for omarchy that
        # is the normal look of a closed lease, not a malfunction.
        return ("🔌 Der Kanal antwortet gerade nicht (%s). Bei omarchy heißt "
                "das meist: der Leas ist zu — das Tor öffnet ihn bei Sonne "
                "wieder, oder lass das Tor das Modell wählen."
                % error.get("message", "upstream"))
    if status == 503:
        return "⏳ %s%s" % (error.get("message", "Das Tor sagt: nicht jetzt."), minutes)
    return "⚠️ Unerwartete Antwort (%s): %s" % (status, error.get("message", payload))


def main(argv=None):
    parser = argparse.ArgumentParser(description="Frag das Haus eine Frage.")
    parser.add_argument("question", nargs="*", help="deine Frage")
    parser.add_argument("--url", default=DEFAULT_URL)
    parser.add_argument("--model", default=None,
                        help="Routing erzwingen, z.B. omarchy:qwen3-4b-llamacpp "
                             "(Default: das Tor lässt sich das Modell aussuchen)")
    parser.add_argument("--timeout", type=float, default=DEFAULT_CHAT_TIMEOUT,
                        help="Sekunden auf die Antwort warten (Standard: 600, "
                             "entspricht dem lokalen Powergate-Textlimit)")
    parser.add_argument("--memory-dir", default=None,
                        help="Journal + Fakten (Default: $FLUXIBRI_MEMORY oder "
                             "tasks/memory, derselbe Speicher wie der Loop)")
    parser.add_argument("--no-memory", action="store_true",
                        help="ohne Gedächtnis fragen: weder abrufen noch anhängen")
    parser.add_argument("--runner", choices=("pi", "chat"),
                        default=os.environ.get("FLUXIBRI_ASK_RUNNER", "pi"),
                        help="pi (Standard): gemeinsamer Pi-Harness; chat: direkter OpenAI-Aufruf")
    parser.add_argument("--pi-bin", default=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                        help="Pfad zum optionalen Pi-Programm")
    arguments = parser.parse_args(argv)
    question = " ".join(arguments.question).strip()
    if not question:
        parser.error("Frage fehlt: python3 harness/ask.py \"...\"")
    memory = _load_memory(arguments)
    prompt = question
    if memory is not None:
        block = memory.context_block(question, budget_tokens=MEMORY_BUDGET_TOKENS)
        if block:
            prompt = block + "\n\n---\n\n" + question
    if arguments.runner == "pi":
        from pi_adapter import PiError, PiRpcSession
        try:
            with PiRpcSession(
                    gate_url=arguments.url, job_class="interactive",
                    model=arguments.model or os.environ.get("FLUXIBRI_ASK_MODEL", "agent"),
                    tools=(), system_prompt=SYSTEM_PROMPT,
                    binary=arguments.pi_bin, timeout=arguments.timeout) as session:
                result = session.prompt(prompt)
            status, payload, headers = 200, {
                "choices": [{"message": {"content": result["text"]}}]}, {}
        except PiError as error:
            status = error.status
            kind = ("power" if status == 503 else
                    "unavailable" if status == 0 else "upstream")
            payload = {"error": {"type": kind, "message": str(error)}}
            headers = {"Retry-After": error.retry_after} if error.retry_after else {}
    else:
        status, payload, headers = post_chat(arguments.url, prompt,
                                             timeout=arguments.timeout,
                                             model=arguments.model)
    answer = friendly(status, payload, headers)
    print(answer)
    if memory is not None and status == 200:
        # One episode per answered question; refusals teach nothing worth
        # recalling. The journal keeps the human's words, not the injected
        # block — recall must return what was asked, not what was reminded.
        memory.append({"kind": "ask", "prompt": question,
                       "summary": answer[:300]})
    return 0 if status == 200 else 1


if __name__ == "__main__":
    sys.exit(main())
