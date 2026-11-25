#!/usr/bin/env python3
"""Testkasten fuer Inkling 2 Mini. Achtung: das Modell denkt immer zuerst —
num_predict muss gross genug sein, sonst kommt nur Denken und keine Antwort."""
import json, sys, time, urllib.request

URL = "http://127.0.0.1:11434/api/chat"
MODEL = sys.argv[1] if len(sys.argv) > 1 else "inkling-mini"
BUDGET = 700

PROMPTS = [
    ("rechnen", "Ein Zug faehrt 120 km mit 80 km/h, dann 90 km mit 60 km/h. Wie lange ist er insgesamt unterwegs? Rechne in Schritten, dann Ergebnis."),
    ("deutsch", "Formuliere in geschaeftlichem Deutsch um: 'Das klappt so nicht, mach das nochmal.' Nur die neue Formulierung."),
    ("code", "Python: summe_preis(zeilen) summiert das Feld 'preis' aus einer Liste von Dicts, ueberspringt fehlende und nicht-numerische Werte. Nur Code."),
]

def ask(prompt, n):
    payload = {"model": MODEL, "messages": [{"role": "user", "content": prompt}],
               "stream": False, "options": {"num_predict": n, "temperature": 0.7}}
    req = urllib.request.Request(URL, data=json.dumps(payload).encode(),
                                 headers={"Content-Type": "application/json"})
    t0 = time.time()
    r = json.load(urllib.request.urlopen(req, timeout=1200))
    return r, time.time() - t0

for name, prompt in PROMPTS:
    r, wall = ask(prompt, BUDGET)
    msg = r.get("message", {})
    think = (msg.get("thinking") or "").strip()
    content = (msg.get("content") or "").strip()
    ec = r.get("eval_count", 0)
    ed = r.get("eval_duration", 1) / 1e9
    print(f"\n===== {name} | {wall:.0f}s | {ec} Tokens | {ec/max(ed,1e-9):.1f} tok/s | done={r.get('done_reason')} =")
    print(f"[denken {len(think)} Zeichen] {think[:220]}")
    print(f"[antwort] {content if content else '(leer — Budget aufgebraucht)'}")