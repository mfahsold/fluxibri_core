#!/usr/bin/env python3
"""K8s manifest linter for Fluxibri deployments.

Scans YAML manifests under deploy/k3s/ and checks workload resources for:
  - FAIL: containers/initContainers missing resources.requests (cpu+memory)
  - FAIL: containers/initContainers missing resources.limits (cpu+memory)
  - WARN: containers/initContainers without explicit imagePullPolicy
  - FAIL: CronJob with containers at wrong YAML nesting level

Usage:
  python3 scripts/checks/lint_k8s_manifests.py [paths...]
  python3 scripts/checks/lint_k8s_manifests.py --fix-hint
  python3 scripts/checks/lint_k8s_manifests.py --warn-only
  python3 scripts/checks/lint_k8s_manifests.py --syntax-only [paths...]
"""

import argparse
import os
import sys
from pathlib import Path

try:
    import yaml
except ImportError:
    print("ERROR: PyYAML is required. Install with: pip install pyyaml", file=sys.stderr)
    sys.exit(2)

# ANSI colors
RED = "\033[91m"
YELLOW = "\033[93m"
GREEN = "\033[92m"
RESET = "\033[0m"
BOLD = "\033[1m"

WORKLOAD_KINDS = {"Deployment", "DaemonSet", "StatefulSet", "CronJob", "Job", "Pod"}

# Built-in exclusion patterns (relative to repo root)
EXCLUDE_PATTERNS = [
    "templates/",
    "crds/",
    "kustomization.yaml",
    "kustomization.yml",
    "overlays/*/patches/",
]

REPO_ROOT = Path(__file__).resolve().parent.parent.parent
IGNORE_FILE = REPO_ROOT / ".manifest-lint-ignore"


def load_ignore_list():
    """Load additional exclusion paths from .manifest-lint-ignore."""
    if not IGNORE_FILE.exists():
        return []
    lines = []
    for line in IGNORE_FILE.read_text().splitlines():
        line = line.strip()
        if line and not line.startswith("#"):
            lines.append(line)
    return lines


def display_path(filepath):
    """Return a stable repository-relative path when possible.

    The CLI accepts arbitrary paths, including temporary files outside this
    repository, so a failed ``relative_to`` must not hide a parse diagnostic.
    """
    if not filepath.is_absolute():
        return str(filepath)
    try:
        return str(filepath.relative_to(REPO_ROOT))
    except ValueError:
        return str(filepath)


def should_skip(filepath, extra_ignores):
    """Check if a file should be excluded from linting."""
    rel = display_path(filepath)

    for pattern in EXCLUDE_PATTERNS:
        if pattern in rel:
            return True

    if rel.endswith(".config.yaml") or rel.endswith(".config.yml"):
        return True

    for ignore in extra_ignores:
        if ignore in rel:
            return True

    return False


def get_pod_spec(doc):
    """Extract the pod spec from a workload document, handling different kinds."""
    kind = doc.get("kind", "")
    spec = doc.get("spec", {}) or {}

    if kind == "Pod":
        return spec
    elif kind == "CronJob":
        job_spec = spec.get("jobTemplate", {}).get("spec", {}).get("template", {}).get("spec", {})
        return job_spec or {}
    elif kind in ("Deployment", "DaemonSet", "StatefulSet", "Job"):
        return spec.get("template", {}).get("spec", {}) or {}
    return {}


def check_cronjob_structure(doc):
    """Check that a CronJob doesn't have containers at the wrong nesting level."""
    issues = []
    kind = doc.get("kind", "")
    if kind != "CronJob":
        return issues

    spec = doc.get("spec", {}) or {}

    # Containers should NOT be directly under spec.template.spec
    # They should be under spec.jobTemplate.spec.template.spec
    template = spec.get("template", {}) or {}
    template_spec = template.get("spec", {}) or {}
    if template_spec.get("containers"):
        issues.append(("FAIL", "CronJob has containers at spec.template.spec.containers "
                       "(should be spec.jobTemplate.spec.template.spec.containers)"))

    # Also check: spec.containers (completely wrong)
    if spec.get("containers"):
        issues.append(("FAIL", "CronJob has containers directly under spec.containers "
                       "(should be spec.jobTemplate.spec.template.spec.containers)"))

    return issues


def check_container_resources(container, container_type, fix_hint=False):
    """Check a single container for resource requirements."""
    issues = []
    name = container.get("name", "<unnamed>")
    prefix = f"{container_type} '{name}'"
    resources = container.get("resources", {}) or {}

    requests = resources.get("requests", {}) or {}
    limits = resources.get("limits", {}) or {}

    # Check requests
    if not requests.get("cpu") or not requests.get("memory"):
        missing = []
        if not requests.get("cpu"):
            missing.append("cpu")
        if not requests.get("memory"):
            missing.append("memory")
        msg = f"{prefix}: missing resources.requests ({', '.join(missing)})"
        if fix_hint:
            msg += f"\n    Add: resources.requests: {{cpu: '100m', memory: '128Mi'}}"
        issues.append(("FAIL", msg))

    # Check limits
    if not limits.get("cpu") or not limits.get("memory"):
        missing = []
        if not limits.get("cpu"):
            missing.append("cpu")
        if not limits.get("memory"):
            missing.append("memory")
        msg = f"{prefix}: missing resources.limits ({', '.join(missing)})"
        if fix_hint:
            msg += f"\n    Add: resources.limits: {{cpu: '500m', memory: '512Mi'}}"
        issues.append(("FAIL", msg))

    # Check imagePullPolicy
    if not container.get("imagePullPolicy"):
        msg = f"{prefix}: no explicit imagePullPolicy"
        if fix_hint:
            msg += "\n    Add: imagePullPolicy: IfNotPresent"
        issues.append(("WARN", msg))

    return issues


def lint_document(doc, fix_hint=False):
    """Lint a single YAML document."""
    if not isinstance(doc, dict):
        return []

    kind = doc.get("kind", "")
    if kind not in WORKLOAD_KINDS:
        return []

    name = doc.get("metadata", {}).get("name", "<unnamed>")
    issues = []

    # CronJob structural check
    issues.extend(check_cronjob_structure(doc))

    # Get pod spec and check containers
    pod_spec = get_pod_spec(doc)
    if not pod_spec:
        return issues

    for container in pod_spec.get("containers", []):
        issues.extend(check_container_resources(container, "container", fix_hint))

    for container in pod_spec.get("initContainers", []):
        issues.extend(check_container_resources(container, "initContainer", fix_hint))

    # Prefix all issues with kind/name
    return [(severity, f"{kind}/{name}: {msg}") for severity, msg in issues]


def lint_file(filepath, fix_hint=False):
    """Lint all documents in a YAML file."""
    issues = []
    try:
        with open(filepath) as f:
            docs = list(yaml.safe_load_all(f))
    except yaml.YAMLError as e:
        issues.append(("FAIL", f"YAML parse error: {e}"))
        return issues
    except Exception as e:
        issues.append(("FAIL", f"Read error: {e}"))
        return issues

    for doc in docs:
        if doc is None:
            continue
        issues.extend(lint_document(doc, fix_hint))

    return issues


def check_yaml_syntax(filepath):
    """Parse every YAML document without applying Kubernetes policy checks."""
    try:
        with open(filepath) as source:
            list(yaml.safe_load_all(source))
    except yaml.YAMLError as exc:
        return [("FAIL", f"YAML parse error: {exc}")]
    except Exception as exc:
        return [("FAIL", f"Read error: {exc}")]
    return []


def collect_files(paths):
    """Collect YAML files from given paths (files or directories)."""
    files = []
    for p in paths:
        path = Path(p)
        if path.is_file():
            files.append(path)
        elif path.is_dir():
            for ext in ("*.yaml", "*.yml"):
                files.extend(path.rglob(ext))
    return sorted(set(files))


def main():
    parser = argparse.ArgumentParser(description="Lint K8s manifests for resource requirements")
    parser.add_argument("paths", nargs="*", default=[str(REPO_ROOT / "deploy" / "k3s")],
                        help="Files or directories to scan (default: deploy/k3s/)")
    parser.add_argument("--fix-hint", action="store_true",
                        help="Show suggestions for fixing issues")
    parser.add_argument("--warn-only", action="store_true",
                        help="Exit 0 even on FAIL (for initial rollout)")
    parser.add_argument("--syntax-only", action="store_true",
                        help="Parse YAML only; skip workload policy checks")
    args = parser.parse_args()

    extra_ignores = load_ignore_list()
    files = collect_files(args.paths)

    total_files = 0
    total_pass = 0
    total_warn = 0
    total_fail = 0
    all_issues = []

    for filepath in files:
        if should_skip(filepath, extra_ignores):
            continue

        issues = (check_yaml_syntax(filepath) if args.syntax_only
                  else lint_file(filepath, args.fix_hint))
        rel_path = display_path(filepath)
        total_files += 1

        if not issues:
            total_pass += 1
            continue

        for severity, msg in issues:
            if severity == "FAIL":
                total_fail += 1
                print(f"  {RED}FAIL{RESET} {rel_path}: {msg}")
            elif severity == "WARN":
                total_warn += 1
                print(f"  {YELLOW}WARN{RESET} {rel_path}: {msg}")
            all_issues.append((severity, rel_path, msg))

    # Summary
    print()
    print(f"{BOLD}manifest-lint summary:{RESET} "
          f"{total_files} files scanned, "
          f"{GREEN}{total_pass} passed{RESET}, "
          f"{YELLOW}{total_warn} warnings{RESET}, "
          f"{RED}{total_fail} failures{RESET}")

    if total_fail > 0 and not args.warn_only:
        sys.exit(1)
    sys.exit(0)


if __name__ == "__main__":
    main()
