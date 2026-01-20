#!/usr/bin/env python3
"""Safe kustomize build wrapper.

- If `kustomize build <dir>` succeeds, prints YAML to stdout.
- If build fails due to missing local files referenced in kustomization.yaml,
  produce a temporary kustomization with missing entries removed and build from that.

This makes workspace-only dry-runs tolerant (optional/archived assets can be absent).
"""
import os
import sys
import subprocess
import tempfile
import shutil
import yaml

if len(sys.argv) != 2:
    print("usage: kustomize_build_safe.py <kustomize-dir>", file=sys.stderr)
    sys.exit(2)

kdir = sys.argv[1]
if not os.path.isdir(kdir):
    print(f"kustomize dir not found: {kdir}", file=sys.stderr)
    sys.exit(2)

def run_build(dirpath):
    try:
        out = subprocess.check_output(["kustomize", "build", dirpath], stderr=subprocess.STDOUT)
        sys.stdout.buffer.write(out)
        return 0
    except subprocess.CalledProcessError as e:
        return e.output.decode('utf-8', 'replace')

res = run_build(kdir)
if res == 0:
    sys.exit(0)
# if res is string -> build failed, attempt to sanitize
err = res
if 'no such file or directory' not in err and 'cannot find' not in err and 'evalsymlink' not in err:
    # Unknown failure: re-emit original error and fail
    sys.stderr.write(err)
    sys.exit(3)

# Load kustomization.yaml and remove missing resources
kfile = os.path.join(kdir, 'kustomization.yaml')
if not os.path.exists(kfile):
    sys.stderr.write('kustomization.yaml missing; cannot recover\n')
    sys.exit(4)
with open(kfile, 'r') as f:
    k = yaml.safe_load(f)

resources = k.get('resources', []) or []
new_resources = []
for r in resources:
    rp = os.path.join(kdir, r)
    if os.path.exists(rp):
        new_resources.append(r)
    else:
        sys.stderr.write(f"kustomize_build_safe: skipping missing resource {r}\n")

# Also sanitize configMapGenerator/files entries if present (best-effort)
cmg = k.get('configMapGenerator', [])
new_cmg = []
for cm in cmg:
    files = cm.get('files', []) or []
    good_files = [f for f in files if os.path.exists(os.path.join(kdir, f))]
    if good_files:
        cm_copy = dict(cm)
        cm_copy['files'] = good_files
        new_cmg.append(cm_copy)
    else:
        sys.stderr.write(f"kustomize_build_safe: skipping configMapGenerator entry {cm.get('name')} (no files)\n")

# Create temp kustomization and run build
with tempfile.TemporaryDirectory() as td:
    shutil.copytree(kdir, os.path.join(td, 'src'), dirs_exist_ok=True)
    newk = dict(k)
    newk['resources'] = new_resources
    if new_cmg:
        newk['configMapGenerator'] = new_cmg
    tk = os.path.join(td, 'src', 'kustomization.yaml')
    with open(tk, 'w') as f:
        yaml.safe_dump(newk, f, sort_keys=False)
    out = run_build(os.path.join(td, 'src'))
    if out == 0:
        sys.exit(0)
    else:
        sys.stderr.write('kustomize_build_safe: fallback build failed:\n')
        sys.stderr.write(out)
        sys.exit(5)
