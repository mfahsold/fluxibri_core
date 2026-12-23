"""Compare the Lean promotion/rollback safety specification with Python."""

from __future__ import annotations

import argparse
from itertools import product
import json
from pathlib import Path
import subprocess

from fluxibri.artifact_promotion import decide_promotion, decide_rollback


def fixtures():
    for manifest, selected, target, verified, confirm, remote, backup in product(
            (False, True), repeat=7):
        promotion = {
            "manifestValid": manifest,
            "artifactSelected": selected,
            "targetSupported": target,
            "artifactVerified": verified,
            "confirm": confirm,
            "remoteExists": remote,
            "backupOk": backup,
        }
        yield promotion, decide_promotion(
            manifest_valid=manifest, artifact_selected=selected,
            target_supported=target, artifact_verified=verified,
            confirm=confirm, remote_exists=remote, backup_ok=backup)
    for available, verified, target, confirm in product((False, True), repeat=4):
        rollback = {
            "backupAvailable": available,
            "backupVerified": verified,
            "targetSupported": target,
            "confirm": confirm,
        }
        yield rollback, decide_rollback(
            backup_available=available, backup_verified=verified,
            target_supported=target, confirm=confirm)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    args = parser.parse_args()
    cases = list(fixtures())
    payload = "".join(json.dumps(case) + "\n" for case, _ in cases)
    result = subprocess.run(
        [args.lean, "--error=warning", "--run", "ArtifactPromotion.lean"],
        cwd=Path(__file__).resolve().parent, input=payload,
        stdout=subprocess.PIPE, text=True, timeout=120, check=False,
    )
    if result.returncode:
        raise SystemExit(result.stdout or result.returncode)
    rows = result.stdout.splitlines()
    if len(rows) != len(cases):
        raise SystemExit("Lean returned %d rows for %d cases" % (len(rows), len(cases)))
    for row, (case, python) in zip(rows, cases):
        lean = json.loads(row)
        if lean != python:
            raise SystemExit("Artifact promotion mismatch for %s: Lean %r, Python %r"
                             % (case, lean, python))
    print("Lean artifact promotion proofs checked. Python agreed on %d promotion/rollback cases."
          % len(cases))


if __name__ == "__main__":
    main()
