#!/usr/bin/env python3
"""The ambient scheduler: acts when the sun pays for it, sleeps otherwise.

The gate answers per request; this is the pattern for acting per *surplus*.
A loop, not a framework:

  1. read /power from the gate (the plant's opinion, never a local guess)
  2. refused or stale  -> sleep the gate's Retry-After (or wake at
                          the window its trend names, never poll under 60 s),
                          ask nothing
  3. allowed           -> run the oldest queued task whose min_tier the
                          current tier covers (background = batch), with
                          the agent harness

Two runners, one contract with the gate:

  --runner pi    (default) the agentic work belongs to Pi
                 (https://github.com/badlogic/pi-mono):
                 `pi --provider fluxibri-background --model <the model the gate
                 just named> --print <prompt>`. Pi owns the tools, the
                 session, and the context; this loop owns nothing but the
                 question "can the sun pay for it right now". Pi is
                 connected through its documented models.json
                 OpenAI-compatible mechanism (deploy/harness/pi/), so replacing
                 Pi with any harness is a config change, not a rewrite.

  --runner chat  a single OpenAI call through the gate, for environments
                 without Pi and for tasks that are one prompt long.

Tasks are plain JSON files in a directory (no database, no queue daemon,
no standard that could be swapped on us later):

    tasks/042.json          {"prompt": "...", "min_tier": "small"}   input
    tasks/done/042.json     moved there after one answer arrived      ledger
    tasks/results/042.json  {"answer", "tier", "model", "seconds", ...}

Everything the agent knows about energy flows through the gate; the agent
could run against any OpenAI-compatible endpoint, which is the point: the
model behind it (llama.cpp, MLX, a future pack) is replaceable, the gate's
refusal is not negotiable. A mid-run 503 leaves the task pending — the
answer arrives or the file says why it did not.

    python3 harness/scheduler.py --url http://127.0.0.1:8091 --tasks tasks/
    python3 harness/scheduler.py --once          # one cycle, then exit
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import sys
import time
import urllib.error
import urllib.request

_REPO = Path(__file__).resolve().parents[1]
if str(_REPO) not in sys.path:
    sys.path.insert(0, str(_REPO))

from fluxibri.config import default_gate_url
from fluxibri.task_profile import TIER_RANK as GATE_TIER_RANK, plan_turn
from fluxibri.tasks import list_pending

# Gate tiers, ordered once in fluxibri/task_profile.py. "background" is a
# task-side alias for the batch/large decision, not a tier the gate returns.
# Before this entry an unknown min_tier silently became "small" and ran
# without batch surplus.
TIER_RANK = {**GATE_TIER_RANK, "batch": 2, "background": 2, "vision": 1}
MAX_SLEEP = 900.0
MIN_POLL = 60.0
RETRY_WHEN_UNREACHABLE = 15.0


class GateClient:
    """Only what the gate already promises: /power and one chat path.

    job_class asks the control channel as it will be answered: /power with
    ?class=background returns the background verdict, so the loop waits on
    the same number it will later be judged by — battery-buffer allowances
    are for interactive chat, not for queued work.
    """

    def __init__(self, url, timeout, job_class="background"):
        self.base = url.rstrip("/")
        self.timeout = timeout
        self.job_class = job_class

    def power(self):
        url = self.base + "/power?class=" + self.job_class
        with urllib.request.urlopen(url, timeout=self.timeout) as r:
            return json.loads(r.read())

    def chat(self, prompt, headers=None, model="agent"):
        body = json.dumps({
            "model": model,
            "messages": [{"role": "user", "content": prompt}],
        }).encode("utf-8")
        request = urllib.request.Request(self.base + "/v1/chat/completions",
                                         data=body, method="POST",
                                         headers={"content-type": "application/json",
                                                  "X-Job-Class": self.job_class,
                                                  **(headers or {})})
        with urllib.request.urlopen(request, timeout=self.timeout * 8) as response:
            payload = json.loads(response.read())
            choice = (payload.get("choices") or [{}])[0]
            return {
                "answer": (choice.get("message") or {}).get("content", ""),
                "tier": response.headers.get("X-Power-Tier", ""),
                "model": response.headers.get("X-Power-Model", ""),
                "surplus_w": float(response.headers.get("X-Power-Surplus-W", "0") or 0),
            }


def load_tasks(directory):
    """Pending task files, oldest by name, as (path, dict)."""
    return [(str(item["path"]), item["raw"]) for item in list_pending(Path(directory))]


def pi_provider_for_job_class(job_class):
    """Use a provider whose fixed header matches the gate decision class."""
    return "fluxibri-background" if job_class == "background" else "fluxibri"


class PiRunner:
    """One isolated Pi RPC session, pointed at the class-matched gate profile."""

    def __init__(self, binary="pi", provider=None, timeout=900.0,
                 job_class="background", gate_url=None,
                 tools=("read", "bash", "edit", "write")):
        self.binary = binary
        self.provider = provider or pi_provider_for_job_class(job_class)
        self.job_class = job_class
        self.gate_url = gate_url or default_gate_url()
        self.tools = tuple(tools)
        self.timeout = timeout

    def __call__(self, prompt, model, cwd="", *, plan=None):
        from pi_adapter import PiError, PiRpcSession
        try:
            with PiRpcSession(
                    gate_url=self.gate_url, job_class=self.job_class,
                    provider=self.provider, model=model, tools=self.tools,
                    binary=self.binary, timeout=self.timeout, cwd=cwd or None) as session:
                result = session.prompt(prompt, **(plan.pi_options() if plan else {}))
            return {"answer": result["text"], "model": result.get("served_model") or model}
        except (OSError, ValueError, PiError) as error:
            raise ChatRefused("Pi RPC task failed: %s" % error,
                              status=getattr(error, "status", 0),
                              retry_after=getattr(error, "retry_after", ""))


class ChatRefused(Exception):
    def __init__(self, message, status=0, retry_after=""):
        super().__init__(message)
        self.status = status
        self.retry_after = retry_after



CONTEXT_BUDGET_TOKENS = 900  # injection budget, gate caps output separately; see docs


def compose_prompt(mem, task, log, budget=CONTEXT_BUDGET_TOKENS):
    """Two-tier context: durable facts + recalled episodes above the task.
    The block is prepended, never replaces: the task's own words always
    survive the budget."""
    prompt = task["prompt"]
    if mem is None or task.get("kind") == "reflect":
        return prompt
    block = mem.context_block(prompt, budget_tokens=budget)
    if not block:
        return prompt
    log("injecting %d chars of global context" % len(block))
    return block + "\n\n---\n\n" + prompt


def reflect_digest(mem, now=None, cap=3800):
    """Today's episode summaries, newest first, capped — the raw material
    a reflect task turns into candidate facts."""
    now = time.time() if now is None else now
    local = time.localtime(now)
    day_start = now - (now % 86400) - local.tm_hour * 3600 - local.tm_min * 60 - local.tm_sec
    lines = []
    used = 0
    for row in reversed(mem._load_journal()):
        if row.get("ts", 0) < day_start:
            continue
        text = (row.get("summary") or row.get("prompt") or "").strip()
        if not text:
            continue
        line = "- " + text[:200]
        used += len(line)
        if used > cap:
            break
        lines.append(line)
    return "\n".join(lines)



def apply_facts(mem, answer, source, log):
    """Reflect answers are proposal streams: take '- ' lines, supersede
    inside the store, keep the journal honest about how many."""
    added = 0
    for line in (answer or "").splitlines():
        line = line.strip()
        if line.startswith("- ") and len(line) > 3:
            mem.add_fact(line[2:].strip(), source=source)
            added += 1
            if added >= 8:
                break
    log("reflect proposed %d facts" % added)
    return added


def run_cycle(client, tasks_dir, log, now=None, sleep=time.sleep, runner=None, mem=None):
    """One decision plus at most one task. Returns seconds the caller owes
    before the next cycle (the loop and the tests read this single number)."""
    now = time.time if now is None else now
    try:
        power = client.power()
    except (urllib.error.URLError, OSError, ValueError) as error:
        log("gate unreachable (%s); asking nothing" % error)
        return RETRY_WHEN_UNREACHABLE
    decision = power.get("decision") or {}
    if power.get("error") and power.get("age_s", 0) and decision.get("reason") == "stale power signal":
        log("stale signal; the gate fails closed and so do we")
    if not decision.get("allowed"):
        wait = min(MAX_SLEEP, float(decision.get("retry_after_s") or 60))
        # Retry-After times model requests. The control channel is cheaper:
        # the sampler dedupes plant fetches by ENERGY_TTL, so a poll cannot
        # hammer the inverter. If the trend names a window sooner than the
        # default wait, wake at the window — never before MIN_POLL, or the
        # estimate turns into busy-polling.
        window = power.get("next_window_s")
        if window is not None and float(window) < wait:
            wait = max(MIN_POLL, float(window))
            log("refused (%s); trend names a window in %.0f s" %
                (decision.get("reason", "?"), wait))
        else:
            log("refused (%s); sleeping %.0f s" % (decision.get("reason", "?"), wait))
        sleep(wait)
        return 0.0

    rank = TIER_RANK.get(decision.get("tier", "idle"), 0)
    for path, task in load_tasks(tasks_dir):
        requested_tier = task.get("min_tier", "small")
        if requested_tier not in TIER_RANK:
            log("task %s has unknown min_tier %r; leaving it for the operator"
                % (os.path.basename(path), requested_tier))
            continue
        need = TIER_RANK[requested_tier]
        if need > rank:
            continue  # this tier cannot pay for it; later tiers may
        plan = plan_turn(task["prompt"], explicit_tier="large" if need == 2 else "small",
                         job_class=getattr(client, "job_class", "background"))
        est = task.get("est_s")
        wlen = power.get("window_len_s")
        if est and wlen is not None and float(est) > float(wlen):
            # arXiv 2610.13047: dispatch what can FINISH. A task that runs
            # past the named window gets its sun stolen mid-flight; the
            # window estimate is a straight line, so we only refuse when
            # BOTH numbers exist — no estimate, no feasibility check.
            log("task %s wants %.0f s, the window holds %.0f s; waiting for a longer one"
                % (os.path.basename(path), float(est), float(wlen)))
            continue
        started = now()
        try:
            prompt = task["prompt"]
            if mem is not None and task.get("kind") == "reflect":
                digest = reflect_digest(mem, now=now())
                if not digest:
                    log("reflect: nothing to digest today")
                    continue
                prompt = ("Fasse diese heutigen Episoden zu dauerhaften Fakten zusammen. "
                          "Jede Zeile mit '- ' beginnen; nur was auch morgen noch gilt:\n\n" + digest)
            else:
                prompt = compose_prompt(mem, task, log)
            if runner is not None:
                args = (prompt, plan.model or decision.get("model", ""), task.get("cwd", ""))
                result = runner(*args, plan=plan) if isinstance(runner, PiRunner) else runner(*args)
                result.setdefault("tier", decision.get("tier", ""))
                result.setdefault("model", decision.get("model", ""))
                result.setdefault("surplus_w", decision.get("surplus_w", 0))
            else:
                result = client.chat(prompt, headers={"X-Required-Tier": plan.floor},
                                     model=plan.model or "agent")
        except ChatRefused as error:
            # A gated refusal is a scheduling answer, not a transient failure.
            # Keep the task and never let Pi retry before Powergate's deadline.
            if error.status == 503:
                try:
                    wait = max(1.0, float(error.retry_after or 60))
                except ValueError:
                    wait = 60.0
                log("task %s met a gated 503; retrying after %.0f s"
                    % (os.path.basename(path), wait))
                sleep(wait)
                return 0.0
            log("task %s: %s; it stays in the queue" % (os.path.basename(path), error))
            return RETRY_WHEN_UNREACHABLE
        except urllib.error.HTTPError as error:
            if error.code == 503:  # the sun moved while we queued: stay pending
                log("task %s met a 503; it stays in the queue" % os.path.basename(path))
                retry = error.headers.get("Retry-After", "60")
                sleep(max(1.0, float(retry or 60)))
                return 0.0
            log("task %s failed with HTTP %d; leaving it for the operator"
                % (os.path.basename(path), error.code))
            return RETRY_WHEN_UNREACHABLE
        except (urllib.error.URLError, OSError) as error:
            log("task %s could not reach the gate (%s); staying pending"
                % (os.path.basename(path), error))
            return RETRY_WHEN_UNREACHABLE
        result["seconds"] = round(now() - started, 2)
        result["task"] = os.path.basename(path)
        result["finished_at"] = now()
        if mem is not None:
            mem.append({"task": os.path.basename(path),
                        "kind": task.get("kind", "chat"),
                        "prompt": task["prompt"][:200],
                        "summary": (result.get("answer") or "")[:240],
                        "model": result.get("model", ""),
                        "tier": result.get("tier", ""),
                        "seconds": result["seconds"]})
            if task.get("kind") == "reflect":
                apply_facts(mem, result.get("answer", ""),
                            source="reflect@" + time.strftime("%Y-%m-%d", time.localtime(now())),
                            log=log)
                # The dream pass: no model, no grant - just merging the
                # duplicates reflect may have produced and compacting old
                # episodes into daily digests (originals stay archived).
                report = mem.consolidate(now=now())
                log("reflect: consolidated %(facts_merged)d fact(s), archived "
                    "%(episodes_archived)d episode(s) into %(digests)d digest(s)"
                    % report)
        done_dir = os.path.join(tasks_dir, "done")
        results_dir = os.path.join(tasks_dir, "results")
        os.makedirs(done_dir, exist_ok=True)
        os.makedirs(results_dir, exist_ok=True)
        target = os.path.join(done_dir, os.path.basename(path))
        shutil.move(path, target)
        with open(os.path.join(results_dir, os.path.basename(path)), "w",
                  encoding="utf-8") as handle:
            json.dump(result, handle, ensure_ascii=False, indent=1)
        log("ran %s on tier %s (%s, %.0f W surplus) in %.1f s"
            % (os.path.basename(path), result["tier"], result["model"],
               result["surplus_w"], result["seconds"]))
        return 0.0
    log("allowed, nothing to do; idling")
    return 60.0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--url", default=default_gate_url())
    parser.add_argument("--tasks", default="tasks", help="directory of pending task files")
    parser.add_argument("--timeout", type=float, default=5.0, help="seconds per gate probe")
    parser.add_argument("--once", action="store_true", help="run a single cycle and exit")
    parser.add_argument("--job-class", choices=("background", "interactive"),
                        default="background",
                        help="background (default) waits for batch surplus; "
                             "interactive also uses the battery-buffer allowance")
    parser.add_argument("--runner", choices=("pi", "chat"), default="pi",
                        help="pi: run tasks as one-shot Pi sessions (needs the "
                             "configured Pi provider from deploy/harness/pi/models.json); "
                             "chat: one OpenAI call per task")
    parser.add_argument("--pi-bin", default="pi", help="path to the pi binary")
    parser.add_argument("--memory-dir", default=None,
                        help="enable harness memory: journal + facts under this dir "
                             "(default: $FLUXIBRI_MEMORY or tasks/memory — the "
                             "shared house directory, same as ask.py)")
    parser.add_argument("--no-memory", action="store_true",
                        help="run without harness memory (no injection, no journal)")
    parser.add_argument("--pi-provider", default=None,
                        help="override the class-matched Pi provider name")
    parser.add_argument("--pi-timeout", type=float, default=900.0,
                        help="seconds one pi task may take")
    arguments = parser.parse_args(argv)

    client = GateClient(arguments.url, arguments.timeout, arguments.job_class)
    runner = (PiRunner(arguments.pi_bin, arguments.pi_provider,
                        arguments.pi_timeout, arguments.job_class, arguments.url)
              if arguments.runner == "pi" else None)
    mem = None
    if not arguments.no_memory:
        from memory import Memory, default_dir
        mem = Memory(os.path.expanduser(arguments.memory_dir or default_dir()))

    def log(message):
        print("%s %s" % (time.strftime("%H:%M:%S"), message), flush=True)

    if arguments.once:
        # --once is a probe, not a daemon: a refusal must not make the caller
        # sleep through the night. Report what is owed, exit now.
        owed = []
        run_cycle(client, arguments.tasks, log, sleep=owed.append, runner=runner, mem=mem)
        if owed and max(owed) > 0:
            log("--once does not wait; the gate owes %.0f s" % max(owed))
        return 0
    while True:
        wait = run_cycle(client, arguments.tasks, log, runner=runner, mem=mem)
        time.sleep(max(wait, 0.0))


if __name__ == "__main__":
    sys.exit(main())
