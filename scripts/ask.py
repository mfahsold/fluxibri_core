#!/usr/bin/env python3
"""Ask the household one question — the friendly front door for people who
do not want to learn curl.

    python3 scripts/ask.py "Was ist der Plan für heute?"
    python3 scripts/ask.py --voice          # one voice turn (needs a running voice stack)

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


def _load_memory(arguments):
    """The shared eternal memory, unless the caller opts out. Same
    resolution as agent_loop: the default dir, one place."""
    if arguments.no_memory:
        return None
    from memory import Memory, default_dir
    return Memory(os.path.expanduser(arguments.memory_dir or default_dir()))


def post_chat(base, question, timeout=90, model=None):
    payload = {"messages": [{"role": "user", "content": question}]}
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
    parser.add_argument("--timeout", type=float, default=90.0,
                        help="Sekunden auf die Antwort warten (denkende Modelle "
                             "brauchen mehr als 90)")
    parser.add_argument("--memory-dir", default=None,
                        help="Journal + Fakten (Default: $FLUXIBRI_MEMORY oder "
                             "tasks/memory, derselbe Speicher wie der Loop)")
    parser.add_argument("--no-memory", action="store_true",
                        help="ohne Gedächtnis fragen: weder abrufen noch anhängen")
    arguments = parser.parse_args(argv)
    question = " ".join(arguments.question).strip()
    if not question:
        parser.error("Frage fehlt: python3 scripts/ask.py \"...\"")
    memory = _load_memory(arguments)
    prompt = question
    if memory is not None:
        block = memory.context_block(question, budget_tokens=MEMORY_BUDGET_TOKENS)
        if block:
            prompt = block + "\n\n---\n\n" + question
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
