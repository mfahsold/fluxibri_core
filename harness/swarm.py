"""Run a pi-swarm team on the local gate and read back its board.

The team is a pi-swarm extension: a coordinator, workers and a verifier that
share a board under `.pi/swarms/<run>/`. This module starts that team
headless, answers the extension's UI questions, and returns what happened.

The gate stays the routing authority. The team sends the `fleet` alias and
Powergate picks the worker; this module never names a worker itself.

Used by `harness/test_swarm.py` and by the developer workflow:

    python3 -m harness.swarm run plan.json --folder . --budget 1800
"""

import json
import os
import subprocess
import sys
import threading
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

from harness.pi_adapter import DEFAULT_PI, PiProfile

REPO_ROOT = Path(__file__).resolve().parents[1]
PROMPT_LAYER = REPO_ROOT / ".pi" / "SWARM.md"
SWARM_EXTENSION = (Path.home() / ".pi" / "agent" / "git" / "github.com" / "huggingface"
                    / "pi-swarm" / "src" / "index.ts")
SIGN_OFF_PREFIX = "Sign-off:"


class SwarmError(RuntimeError):
    """A swarm run could not be started or read."""


@dataclass
class SwarmPost:
    """One board post."""

    seq: int
    sender: str
    to: List[str]
    kind: str
    text: str

    @classmethod
    def from_record(cls, record: Dict[str, Any]) -> "SwarmPost":
        return cls(seq=int(record.get("seq") or 0),
                   sender=str(record.get("from") or ""),
                   to=[str(name) for name in (record.get("to") or [])],
                   kind=str(record.get("kind") or ""),
                   text=str(record.get("text") or ""))

    @property
    def is_sign_off(self) -> bool:
        """A sign-off is a post from the verifier that starts with the prefix.

        The prefix is what both sides read. The kind is not part of it: a
        member that posts a sign-off with the wrong kind still signed off,
        and the run must not wait for a kind that never comes.
        """
        return (self.sender == "verifier"
                and self.text.strip().startswith(SIGN_OFF_PREFIX))


@dataclass
class SwarmMember:
    """One member's account of the run."""

    name: str
    wakes: int = 0
    turns: int = 0
    tool_errors: int = 0
    posts: int = 0
    reads: int = 0
    tokens: int = 0

    @classmethod
    def from_record(cls, name: str, record: Dict[str, Any]) -> "SwarmMember":
        return cls(name=name,
                   wakes=int(record.get("wakes") or 0),
                   turns=int(record.get("turns") or 0),
                   tool_errors=int(record.get("toolErrors") or 0),
                   posts=int(record.get("posts") or 0),
                   reads=int(record.get("reads") or 0),
                   tokens=int(record.get("input") or 0) + int(record.get("output") or 0))


@dataclass
class SwarmRun:
    """The result of one team run."""

    run_id: str = ""
    folder: str = ""
    outcome: str = ""
    wall_s: float = 0.0
    commit: str = ""
    goal: str = ""
    posts: List[SwarmPost] = field(default_factory=list)
    members: Dict[str, SwarmMember] = field(default_factory=dict)

    @property
    def signed_off(self) -> bool:
        return any(post.is_sign_off for post in self.posts)

    @property
    def finished(self) -> bool:
        return self.outcome == "done"

    @property
    def silent_members(self) -> List[str]:
        """Members that never posted anything on the board."""
        return sorted(name for name, member in self.members.items()
                      if member.posts == 0 and name != "coordinator")

    def summary(self) -> str:
        lines = ["run %s: %s (%.0fs) commit=%s" % (self.run_id, self.outcome,
                                                   self.wall_s, self.commit[:8])]
        for post in self.posts:
            lines.append("  %2d %-11s [%s] %s" % (post.seq, post.sender, post.kind,
                                                  post.text[:160].replace("\n", " ")))
        for name, member in self.members.items():
            lines.append("  %-11s wakes=%-3s turns=%-3s toolErrors=%-3s posts=%-3s tokens=%s"
                         % (name, member.wakes, member.turns, member.tool_errors,
                            member.posts, member.tokens))
        return "\n".join(lines)


def load_plan(path: Path) -> Dict[str, Any]:
    """Read a team plan and check that it can finish."""
    try:
        plan = json.loads(Path(path).read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise SwarmError("cannot read plan %s: %s" % (path, error)) from error
    if not isinstance(plan, dict):
        raise SwarmError("plan must be an object")
    for key in ("id", "goal"):
        if not str(plan.get(key) or "").strip():
            raise SwarmError("plan needs a non-empty %r" % key)
    members = plan.get("members")
    if not isinstance(members, list) or not members:
        raise SwarmError("plan needs a list of members")
    names = []
    for member in members:
        if not isinstance(member, dict):
            raise SwarmError("every member must be an object")
        name = str(member.get("id") or "").strip()
        role = str(member.get("role") or "").strip()
        if not name:
            raise SwarmError("every member needs an id")
        if role not in ("worker", "verifier"):
            raise SwarmError("member %s has an unknown role %r" % (name, role))
        if not str(member.get("brief") or "").strip():
            raise SwarmError("member %s needs a brief" % name)
        names.append(name)
    if len(set(names)) != len(names):
        raise SwarmError("member ids must be unique")
    if not any(str(m.get("role")) == "verifier" for m in members):
        # Without a verifier no sign-off can arrive and the run never ends.
        raise SwarmError("the plan needs a verifier")
    return plan


def run_folder(folder: Path) -> Path:
    return Path(folder) / ".pi" / "swarms"


def read_run(folder: Path, run_id: str = "") -> SwarmRun:
    """Read one run's board and result from the swarm directory."""
    base = run_folder(folder)
    if not base.is_dir():
        raise SwarmError("no swarm runs in %s" % base)
    if run_id:
        run = base / run_id
    else:
        runs = sorted((p for p in base.iterdir() if p.is_dir()),
                      key=lambda p: p.stat().st_mtime)
        if not runs:
            raise SwarmError("no swarm runs in %s" % base)
        run = runs[-1]
    if not run.is_dir():
        raise SwarmError("unknown swarm run %s" % run.name)
    result = SwarmRun(run_id=run.name, folder=str(run))
    board = run / "board.jsonl"
    if board.is_file():
        for line in board.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if not line:
                continue
            try:
                result.posts.append(SwarmPost.from_record(json.loads(line)))
            except ValueError:
                continue
    results = run / "results.json"
    if results.is_file():
        try:
            data = json.loads(results.read_text(encoding="utf-8"))
        except ValueError:
            data = {}
        result.outcome = str(data.get("outcome") or "")
        result.wall_s = float(data.get("wallMs") or 0) / 1000.0
        result.commit = str(data.get("commit") or "")
        result.goal = str(data.get("goal") or "")
        for name, record in (data.get("members") or {}).items():
            result.members[name] = SwarmMember.from_record(name, record)
    return result


def find_extension(explicit: str = "") -> Path:
    """Locate the pi-swarm extension entry point."""
    if explicit:
        path = Path(explicit).expanduser()
        if path.is_file():
            return path
        raise SwarmError("swarm extension not found: %s" % path)
    env = os.environ.get("FLUXIBRI_SWARM_EXTENSION", "")
    if env:
        return find_extension(env)
    if SWARM_EXTENSION.is_file():
        return SWARM_EXTENSION
    raise SwarmError(
        "the pi-swarm extension is not installed at %s; install the package "
        "or set FLUXIBRI_SWARM_EXTENSION" % SWARM_EXTENSION)


class _SwarmProcess:
    """One Pi process that runs the team and answers the extension's questions."""

    def __init__(self, profile: PiProfile, cwd: Path):
        self.profile = profile
        self.command = profile.command(rpc=True)
        environment = profile.environment()
        environment["PI_SWARM_MD"] = str(PROMPT_LAYER)
        self.process = subprocess.Popen(
            self.command, cwd=str(cwd), stdin=subprocess.PIPE,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
            bufsize=1, env=environment)
        self.questions: List[str] = []
        self._lock = threading.Lock()

    def answer(self, record: Dict[str, Any]) -> None:
        """Answer one extension UI question; a team may ask to confirm."""
        method = str(record.get("method") or "")
        answer: Dict[str, Any] = {"type": "extension_ui_response",
                                  "id": record.get("id")}
        if method == "confirm":
            answer["confirmed"] = True
        elif method == "select":
            options = record.get("options") or []
            answer["value"] = options[0] if options else ""
        elif method == "input":
            answer["value"] = ""
        else:
            answer["cancelled"] = True
        with self._lock:
            self.questions.append(method)
            if self.process.stdin is None:
                return
            try:
                self.process.stdin.write(json.dumps(answer) + "\n")
                self.process.stdin.flush()
            except (OSError, ValueError):
                pass

    def pump(self) -> None:
        """Read the process output and answer questions until it ends."""
        if self.process.stdout is None:
            return
        for line in self.process.stdout:
            line = line.strip()
            if not line:
                continue
            try:
                record = json.loads(line)
            except ValueError:
                continue
            if record.get("type") == "extension_ui_request":
                self.answer(record)

    def send(self, message: str) -> None:
        with self._lock:
            if self.process.stdin is None:
                return
            self.process.stdin.write(json.dumps(
                {"id": "p1", "type": "prompt", "message": message}) + "\n")
            self.process.stdin.flush()

    def close(self) -> None:
        if self.process.poll() is None:
            self.process.terminate()
            try:
                self.process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.process.kill()


def run_swarm(plan_path: Path, folder: Path, *, gate_url: str, model: str = "fleet",
              provider: str = "fluxibri", budget_s: float = 1800.0,
              extension: str = "", binary: str = "") -> SwarmRun:
    """Start a team for the plan and wait until it is done or the budget is spent."""
    plan = load_plan(Path(plan_path))
    folder = Path(folder).resolve()
    if not (folder / ".git").exists():
        raise SwarmError("%s is not a git repository" % folder)
    profile = PiProfile(gate_url=gate_url, job_class="interactive", model=model,
                        provider=provider, extension=find_extension(extension),
                        load_fluxibri_tools=False, binary=binary or DEFAULT_PI)
    process = _SwarmProcess(profile, folder)
    reader = threading.Thread(target=process.pump, daemon=True)
    reader.start()
    try:
        time.sleep(1.5)
        process.send("/swarm plan %s" % Path(plan_path).expanduser())
        deadline = time.monotonic() + float(budget_s)
        while time.monotonic() < deadline:
            if process.process.poll() is not None:
                break
            try:
                return read_run(folder)
            except SwarmError:
                pass
            time.sleep(2)
    finally:
        process.close()
    try:
        return read_run(folder)
    except SwarmError as error:
        raise SwarmError("the run left no board: %s" % error) from error


def main(argv: Optional[List[str]] = None) -> int:
    args = list(sys.argv[1:] if argv is None else argv)
    if not args or args[0] not in ("run", "read"):
        print("usage: python3 -m harness.swarm run <plan.json> [--folder .] "
              "[--budget 1800] [--model fleet] [--provider fluxibri]\n"
              "       python3 -m harness.swarm read <folder> [--run <id>]", file=sys.stderr)
        return 2
    action = args.pop(0)
    if action == "read":
        folder = Path(args.pop(0) if args else ".")
        run_id = ""
        if "--run" in args:
            run_id = args[args.index("--run") + 1]
        try:
            print(read_run(folder, run_id).summary())
        except SwarmError as error:
            print(str(error), file=sys.stderr)
            return 1
        return 0
    if not args:
        print("run needs a plan file", file=sys.stderr)
        return 2
    plan_path = Path(args.pop(0))
    folder = Path(".")
    budget = 1800.0
    model = "fleet"
    provider = "fluxibri"
    while args:
        option = args.pop(0)
        if option == "--folder":
            folder = Path(args.pop(0))
        elif option == "--budget":
            budget = float(args.pop(0))
        elif option == "--model":
            model = args.pop(0)
        elif option == "--provider":
            provider = args.pop(0)
        else:
            print("unknown option %s" % option, file=sys.stderr)
            return 2
    try:
        result = run_swarm(plan_path, folder, gate_url="http://127.0.0.1:8091",
                           model=model, provider=provider, budget_s=budget)
    except SwarmError as error:
        print(str(error), file=sys.stderr)
        return 1
    print(result.summary())
    return 0 if result.finished else 1


if __name__ == "__main__":
    raise SystemExit(main())
