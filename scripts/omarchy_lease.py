#!/usr/bin/env python3
"""Omarchy lease: the VM runs a model only while the sun pays for it.

The gate refuses when the sun is gone. This loop is the actuator that makes
that refusal physical: it polls the gate (`GET /power?class=background`) and
drives Omarchy's own standard command group inside the guest over SSH.
On 4.6 that surface is `omarchy models …` — the Arch package
`omarchy-local-ai` installs the engine as `/usr/bin/omarchy-models` and
Omarchy's wrapper exposes it as `omarchy models` (4.6-rc notes: "`omarchy
agent local …` is now `omarchy models …`"). A guest still standing on a
4.5-era engine checkout carries the same verbs under its own name, against
the same `status.json` contract. `--engine auto` probes which spelling the
guest offers, so the 4.6 upgrade moves the lease to the standard verbs
without a change here:

    use <recipe> text     first setup + start (installs if needed)
    start <recipe>        occupy CPU/GPU with an already set-up model
    stop <recipe>         unload it again
    status --json         ground truth for what is running

The lease opens when the gate allows the background class (surplus covers a
batch run and the Wh ledger has room). It closes on refusal, stale data,
or any probe failure — fail-closed, like the gate — and unload means
`stop` followed by `poweroff`, so the QEMU guest stops holding host RAM
too. Two consecutive refusals are required before poweroff, so a transient
cloud does not reboot the guest; a model already stopped stays stopped.

Startup time is irrelevant by design: first use downloads image and weights
inside the VM; the lease simply polls `status` until the unit is active.
`hold` is deliberately not used: it exists so `stop --unless-used` spares a
model an app keeps — here the lease is the keeper, and its stop is
explicit. No queue, no database, no server: one Mac process, standard
library only.

    python3 scripts/omarchy_lease.py --once          # one cycle, exit
    python3 scripts/omarchy_lease.py                 # poll forever
    FLUXIBRI_GATE_URL=http://127.0.0.1:8091 python3 scripts/omarchy_lease.py

The LaunchAgent template lives at deploy/omarchy/omarchy-lease.plist; the
QEMU booter it calls is deploy/omarchy/omarchy-vm.sh.
"""

import argparse
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request

DEFAULT_GATE_URL = "http://127.0.0.1:8091"
DEFAULT_RECIPE = "qwen3-4b-llamacpp"
DEFAULT_ENGINE_DIR = "~/omarchy-local-ai"
DEFAULT_SSH_ID = os.path.join(os.path.expanduser("~"), ".fluxibri",
                              "id_omarchy")  # not /tmp: this key outlives reboots
DEFAULT_SSH_USER = "codeai"
DEFAULT_SSH_HOST = "127.0.0.1"
DEFAULT_SSH_PORT = 2202
DEFAULT_INTERVAL_S = 30.0
DEFAULT_MODEL_WAIT_S = 600.0
DEFAULT_STOP_WAIT_S = 120.0
DEFAULT_BOOT_WAIT_S = 600.0
# A guest is only booted while the host still has room to breathe: the
# coding environment alone can hold 10+ GiB on a 16 GB Mac, and a 13 GiB
# guest pushed over the edge makes everything swap. Reclaimable = free +
# inactive + speculative + purgeable; below this, the lease stays closed.
HOST_MIN_HEADROOM_MIB = 3072
# QEMU process line worth matching: the guest disk of the omarchy VM.
QEMU_MATCH = "omarchy-disk.qcow2"


# ---------------------------------------------------------------- the gate

def fetch_power(gate_url, timeout=10.0):
    """GET /power?class=background; return the decoded dict or None on any
    failure (unreachable, 5xx, not JSON). None means unknown: the caller must
    fail closed, never start a lease on it."""
    try:
        with urllib.request.urlopen(
                gate_url.rstrip("/") + "/power?class=background",
                timeout=timeout) as resp:
            return json.loads(resp.read().decode("utf-8"))
    except (urllib.error.URLError, OSError, ValueError):
        return None


def lease_allowed(power):
    """True when the gate allows a background run right now.

    Returns None when the answer is unknown (no payload, no decision, or the
    decision does not name its job class). The lease treats None exactly
    like False: no surplus, no VM, no model."""
    if not isinstance(power, dict):
        return None
    decision = power.get("decision")
    if not isinstance(decision, dict) or decision.get("job_class") != "background":
        return None
    return decision.get("allowed") is True


def wh_remaining(power):
    """Background Wh ledger remainder, for the log line. None when unknown."""
    energy = power.get("energy") if isinstance(power, dict) else None
    if not isinstance(energy, dict):
        return None
    remaining = energy.get("remaining_wh")
    return float(remaining) if isinstance(remaining, (int, float)) else None


# ---------------------------------------------------------------- the VM

def ssh_argv(ssh_id, port, user, host, remote):
    return [
        "ssh", "-i", ssh_id, "-p", str(port),
        "-o", "BatchMode=yes", "-o", "ConnectTimeout=8",
        "-o", "StrictHostKeyChecking=accept-new",
        "%s@%s" % (user, host), remote,
    ]


def ssh(ssh_id, port, user, host, remote, timeout=30.0, check=True):
    """Run one remote command, return CompletedProcess. In dry-run mode the
    command is printed and a benign fake result is returned."""
    argv = ssh_argv(ssh_id, port, user, host, remote)
    if os.environ.get("OMARCHY_LEASE_DRY_RUN"):
        print("dry-run ssh: %s" % " ".join(argv), flush=True)
        return subprocess.CompletedProcess(argv, 0, "", "")
    proc = subprocess.run(argv, capture_output=True, text=True, timeout=timeout)
    if check and proc.returncode != 0:
        raise RuntimeError(
            "ssh %r failed (%d): %s" % (remote, proc.returncode, proc.stderr.strip()))
    return proc


def vm_reachable(ssh_id, port, user, host, timeout=8.0):
    try:
        proc = ssh(ssh_id, port, user, host, "true", timeout=timeout, check=False)
        return proc.returncode == 0
    except (OSError, RuntimeError, subprocess.SubprocessError):
        return False


def qemu_pids():
    try:
        proc = subprocess.run(
            ["pgrep", "-f", "qemu-system-aarch64.*%s" % QEMU_MATCH],
            capture_output=True, text=True)
        return [int(p) for p in proc.stdout.split() if p.strip().isdigit()]
    except (OSError, ValueError):
        return []


def host_reclaimable_mib():
    """macOS memory the system can reclaim right now (MiB), or None when
    not measurable — vm_stat exists on macOS only, and 'Mac' here means
    every non-mac caller is not blocked, only unchecked."""
    try:
        out = subprocess.run(["vm_stat"], capture_output=True, text=True,
                             timeout=5).stdout
    except (OSError, subprocess.SubprocessError):
        return None
    page = 16384
    match = re.search(r"page size of (\d+)", out)
    if match:
        page = int(match.group(1))
    total = 0
    for key in ("Pages free", "Pages inactive", "Pages speculative",
                "Pages purgeable"):
        found = re.search(r"^%s:\s+(\d+)" % re.escape(key), out, re.MULTILINE)
        if found:
            total += int(found.group(1))
    return total * page // (1024 * 1024)


def wait_reachable(ssh_id, port, user, host, deadline_s, step_s=5.0):
    """Poll until the guest answers SSH or the deadline passes."""
    started = time.time()
    while time.time() - started < deadline_s:
        if vm_reachable(ssh_id, port, user, host):
            return True
        time.sleep(step_s)
    return vm_reachable(ssh_id, port, user, host, timeout=10.0)


def boot_vm(args):
    """Launch the QEMU guest; poll until it answers ssh."""
    if os.environ.get("OMARCHY_LEASE_DRY_RUN"):
        print("dry-run boot: OMARCHY_VM_MEM=%s %s" % (args.vm_mem, args.vm_script),
              flush=True)
        return True
    env = dict(os.environ, OMARCHY_VM_MEM=args.vm_mem)
    subprocess.run([args.vm_script], env=env, check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                   start_new_session=True)
    return wait_reachable(args.ssh_id, args.ssh_port, args.ssh_user,
                          args.ssh_host, DEFAULT_BOOT_WAIT_S)


def poweroff_vm(ssh_id, port, user, host):
    """Shut the guest down: user session first, then the QEMU process it
    belongs to. Every step is best-effort; shutdown must not hang the
    loop's refusal path."""
    for remote in ("loginctl poweroff", "sudo -n systemctl poweroff"):
        try:
            proc = ssh(ssh_id, port, user, host, remote, timeout=20.0, check=False)
            if proc.returncode == 0:
                return remote
        except (OSError, RuntimeError, subprocess.SubprocessError):
            pass
    if os.environ.get("OMARCHY_LEASE_DRY_RUN"):
        for pid in qemu_pids():
            print("dry-run: would SIGTERM qemu pid %d" % pid, flush=True)
        return "qemu-term (dry-run)"
    for pid in qemu_pids():
        try:
            os.kill(pid, 15)  # SIGTERM: QEMU shuts the guest down cleanly
        except OSError:
            pass
    return "qemu-term"


# ---------------------------------------------------------------- the engine

def resolve_engine(engine, engine_dir, ssh_id, port, user, host):
    """Remote command *prefix* for engine verbs: the 4.6 product group
    `omarchy-models` (what `omarchy models` dispatches to), or the engine
    checkout for a 4.5-era guest where that package does not exist yet.
    Returns a prefix that takes `status --json`, `start <recipe>` etc."""
    if engine == "checkout":
        return "cd %s && python3 ./omarchy-local-ai" % engine_dir
    if engine == "product":
        return "omarchy-models"
    proc = ssh(ssh_id, port, user, host, "command -v omarchy-models || true",
               timeout=15.0, check=False)
    if proc.stdout.strip():
        return "omarchy-models"
    return "cd %s && python3 ./omarchy-local-ai" % engine_dir


def engine_prefix(args):
    """Resolved once per process; the auto-probe costs one ssh round trip."""
    if not getattr(args, "_engine_prefix", None):
        args._engine_prefix = resolve_engine(args.engine, args.engine_dir,
                                             args.ssh_id, args.ssh_port,
                                             args.ssh_user, args.ssh_host)
        log("engine: %s" % args._engine_prefix)
    return args._engine_prefix


def engine_status(args, recipe):
    """`status --json` for one recipe. Returns the model node dict, or None
    when the recipe is not set up (no node)."""
    proc = ssh(args.ssh_id, args.ssh_port, args.ssh_user, args.ssh_host,
               "%s status --json" % engine_prefix(args),
               timeout=60.0)
    text = proc.stdout.strip()
    if not text:  # a silent engine or a dry run: treat as "not set up"
        return None
    try:
        payload = json.loads(text)
    except ValueError:
        return None
    models = payload.get("models") if isinstance(payload, dict) else None
    if not isinstance(models, dict):
        return None
    node = models.get(recipe)
    return node if isinstance(node, dict) else None


def model_state(node):
    """Map the engine's status node onto the lease's vocabulary.

    Node present = set up. unit == "active" (systemd) is the running state;
    the panel maps the same way. sub_state is the systemd SubState.
    Returns one of: running, installing, loading, stopping, failed, stopped,
    missing."""
    if node is None:
        return "missing"
    unit = str(node.get("unit") or "")
    sub = str(node.get("sub_state") or "")
    if unit == "active" or sub == "running":
        return "running"
    if unit == "activating" or sub == "activating":
        return "loading"
    if unit == "deactivating" or sub == "deactivating":
        return "stopping"
    if unit == "failed":
        return "failed"
    if unit == "installing":
        return "installing"
    return "stopped"


def engine_cmd(args, *tail, timeout=120.0):
    return ssh(args.ssh_id, args.ssh_port, args.ssh_user, args.ssh_host,
               "%s %s" % (engine_prefix(args), " ".join(tail)),
               timeout=timeout, check=False)


# ---------------------------------------------------------------- the lease

def log(msg):
    print("lease: %s" % msg, flush=True)


def acquire(args):
    """Make sure VM + model are up. Returns True when the model is running."""
    if not qemu_pids():
        headroom = host_reclaimable_mib()
        if headroom is not None and headroom < HOST_MIN_HEADROOM_MIB:
            log("host has only %d MiB reclaimable (<%d) — not booting the "
                "guest; the coding session keeps its RAM"
                % (headroom, HOST_MIN_HEADROOM_MIB))
            return False
        log("VM is down, booting (mem=%s)" % args.vm_mem)
        if not boot_vm(args):
            log("VM boot timed out, lease stays closed")
            return False
        log("VM is up on ssh")
    elif not vm_reachable(args.ssh_id, args.ssh_port, args.ssh_user, args.ssh_host):
        log("VM process is up but ssh does not answer yet, waiting")
        if not wait_reachable(args.ssh_id, args.ssh_port, args.ssh_user,
                              args.ssh_host, 120.0):
            log("ssh still unreachable after wait, lease stays closed")
            return False

    state = model_state(engine_status(args, args.recipe))
    if state == "running":
        return True
    if state == "missing":
        log("recipe %s not set up yet; use (first setup downloads) --detach" % args.recipe)
        result = engine_cmd(args, "use", args.recipe, "text", "--detach",
                            timeout=300.0)
        if result.returncode != 0:
            log("use failed (%d): %s" % (result.returncode, result.stderr.strip()))
            return False
    elif state in ("stopped", "failed"):
        log("recipe %s is %s, starting" % (args.recipe, state))
        result = engine_cmd(args, "start", args.recipe)
        if result.returncode != 0:
            log("start failed (%d): %s" % (result.returncode, result.stderr.strip()))
            return False
    else:
        log("recipe %s is %s, waiting for it to settle" % (args.recipe, state))

    deadline = time.time() + args.model_wait_s
    while time.time() < deadline:
        time.sleep(5.0)
        if os.environ.get("OMARCHY_LEASE_DRY_RUN"):
            log("dry-run: model wait skipped, assuming running")
            return True
        state = model_state(engine_status(args, args.recipe))
        if state == "running":
            log("recipe %s is running" % args.recipe)
            return True
        if state == "failed":
            log("recipe %s failed to start" % args.recipe)
            return False
    log("model did not become running within %.0fs" % args.model_wait_s)
    return False


def release(args):
    """Stop the model and power the VM off. Idempotent and quiet when
    already down: this is the refusal path, it must not fail noisily."""
    args._shared = False  # next acquire re-offers the share
    if not qemu_pids() and not vm_reachable(
            args.ssh_id, args.ssh_port, args.ssh_user, args.ssh_host):
        return
    if not args.no_vm_poweroff:
        return release_full(args)
    result = engine_cmd(args, "stop", "--unless-used", args.recipe,
                        timeout=60.0)
    log("stop --unless-used %s -> rc=%d" % (args.recipe, result.returncode))


def release_full(args):
    """Explicit stop, wait for it to drain, then poweroff."""
    try:
        result = engine_cmd(args, "stop", "--unless-used", args.recipe,
                            timeout=120.0)
        if result.returncode == 0:
            log("stop --unless-used %s sent" % args.recipe)
    except (OSError, RuntimeError, subprocess.SubprocessError) as exc:
        log("stop attempt failed: %s" % exc)
    deadline = time.time() + DEFAULT_STOP_WAIT_S
    while time.time() < deadline:
        try:
            state = model_state(engine_status(args, args.recipe))
        except (OSError, RuntimeError, subprocess.SubprocessError):
            break
        if state in ("stopped", "missing"):
            break
        time.sleep(5.0)
    how = poweroff_vm(args.ssh_id, args.ssh_port, args.ssh_user, args.ssh_host)
    log("VM poweroff issued via %s" % how)


def offer_share(args):
    """`models share <recipe>`: publish the running model on the tailnet,
    omarchy's own distribution (tailscale serve + the listing a peer fetches).
    shares.json keeps the registration, so later runs republish by themselves;
    a tailnet that is missing is one logged note, never a closed lease.
    Offered once per acquire session -- the poll loop must stay quiet."""
    if not getattr(args, "share", False) or getattr(args, "_shared", False):
        return
    args._shared = True
    result = engine_cmd(args, "share", args.recipe, timeout=60.0)
    if result.returncode == 0:
        log("share: %s is listed on the tailnet" % args.recipe)
    else:
        log("share failed (%d): %s" % (result.returncode,
                                       (result.stderr or "").strip()[:200]))


def one_cycle(args, close_streak):
    """Run one poll; return (running, new_close_streak).

    close_streak counts refusals already seen: the first one only waits (a
    cloud crossing the panel is not a state change), the second releases.
    An operator's --force-close and a gate we cannot ask both skip the wait:
    an unknown sun is not a sun one may borrow from, and "close" means
    closed even on a fresh process's first cycle."""
    power = fetch_power(args.gate_url)
    if args.force_close:
        reason = "operator --force-close"
        streak = close_streak + 2
    elif power is None:
        reason = "gate unreachable"
        streak = close_streak + 2  # fail closed on the spot
    elif lease_allowed(power) is True:
        running = acquire(args)
        if running:
            offer_share(args)
        return running, 0
    elif lease_allowed(power) is None:
        reason = "no background decision (%s)" % _refusal_reason(power)
        streak = close_streak + 1
    else:
        reason = "gate refuses (%s)" % _refusal_reason(power)
        streak = close_streak + 1

    if streak >= 2:
        log("releasing lease (refused %d×)" % streak)
        release(args)
        return False, 0
    log("refused once, lease stays (%s)" % reason)
    return False, streak


def _refusal_reason(power):
    decision = power.get("decision") if isinstance(power, dict) else None
    if not isinstance(decision, dict):
        return "no decision"
    return decision.get("reason") or "not allowed"


def main(argv=None):
    repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    parser = argparse.ArgumentParser(
        description="Omarchy on-demand lease behind the power gate")
    parser.add_argument("--gate-url",
                        default=os.environ.get("FLUXIBRI_GATE_URL", DEFAULT_GATE_URL))
    parser.add_argument("--recipe", default=DEFAULT_RECIPE)
    parser.add_argument("--engine-dir", default=DEFAULT_ENGINE_DIR)
    parser.add_argument("--engine", choices=("auto", "product", "checkout"),
                        default="auto",
                        help="engine spelling on the guest: product = the 4.6 "
                             "`omarchy models` group (omarchy-models), checkout = "
                             "the engine tree at --engine-dir, auto = probe "
                             "(default)")
    parser.add_argument("--ssh-id", default=DEFAULT_SSH_ID)
    parser.add_argument("--ssh-user", default=DEFAULT_SSH_USER)
    parser.add_argument("--ssh-host", default=DEFAULT_SSH_HOST)
    parser.add_argument("--ssh-port", type=int, default=DEFAULT_SSH_PORT)
    parser.add_argument("--interval", type=float, default=DEFAULT_INTERVAL_S)
    parser.add_argument("--model-wait-s", type=float, default=DEFAULT_MODEL_WAIT_S)
    parser.add_argument("--vm-mem", default="13G",
                        help="QEMU memory for the guest (default 13G)")
    parser.add_argument("--vm-script",
                        default=os.path.join(repo, "deploy/omarchy/omarchy-vm.sh"))
    parser.add_argument("--once", action="store_true",
                        help="run one cycle and exit")
    parser.add_argument("--dry-run", action="store_true",
                        help="print ssh/boot actions, execute nothing")
    parser.add_argument("--force-close", action="store_true",
                        help="close the lease now (operator lever / test hook)")
    parser.add_argument("--no-vm-poweroff", action="store_true",
                        help="release stops the model but keeps the VM up")
    parser.add_argument("--share", action="store_true",
                        help="once the model runs, `models share` it on the "
                             "tailnet (guest needs tailscale, omarchy's own "
                             "distribution)")
    args = parser.parse_args(argv)
    if args.dry_run:
        os.environ["OMARCHY_LEASE_DRY_RUN"] = "1"

    close_streak = 0
    while True:
        running, close_streak = one_cycle(args, close_streak)
        log("state: running=%s close_streak=%d" % (running, close_streak))
        if args.once:
            return 0 if running or not qemu_pids() else 0
        time.sleep(args.interval)


if __name__ == "__main__":
    sys.exit(main())
