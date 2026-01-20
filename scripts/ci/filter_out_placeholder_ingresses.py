#!/usr/bin/env python3
"""Filter kustomize YAML stream: remove Ingress objects whose rules/tls.hosts contain '<' (placeholder).

Used in NO_DEPLOY/DRY_RUN paths so workspace-only placeholders don't break CI/dry-run.
"""
import sys
import yaml

stream = list(yaml.safe_load_all(sys.stdin))
out = []
for doc in stream:
    if not isinstance(doc, dict):
        out.append(doc)
        continue
    kind = doc.get("kind", "")
    if kind.lower() == "ingress":
        skip = False
        # check rules
        for r in doc.get("spec", {}).get("rules", []) or []:
            host = r.get("host", "")
            if "<" in host or ">" in host:
                skip = True
                break
        # check tls hosts
        for t in doc.get("spec", {}).get("tls", []) or []:
            for h in t.get("hosts", []) or []:
                if "<" in h or ">" in h:
                    skip = True
                    break
            if skip:
                break
        if skip:
            sys.stderr.write(f"filter_out_placeholder_ingresses: skipping Ingress '{doc.get('metadata',{}).get('name')}' (contains placeholder host)\n")
            continue
    out.append(doc)

yaml.safe_dump_all(out, sys.stdout)
