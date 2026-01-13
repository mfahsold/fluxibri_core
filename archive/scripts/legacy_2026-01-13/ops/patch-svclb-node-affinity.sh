#!/usr/bin/env bash
set -euo pipefail

# Ensure K3s ServiceLB avoids control-plane nodes (raspillm8850 entrypoint issues).
kubectl patch daemonset svclb-traefik-ff5c7af8 -n kube-system --type='json' -p '[
  {
    "op": "add",
    "path": "/spec/template/spec/affinity",
    "value": {
      "nodeAffinity": {
        "requiredDuringSchedulingIgnoredDuringExecution": [
          {
            "matchExpressions": [
              {
                "key": "node-role.kubernetes.io/control-plane",
                "operator": "DoesNotExist"
              }
            ]
          }
        ]
      }
    }
  }
]'
