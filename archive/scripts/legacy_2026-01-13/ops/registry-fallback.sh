#!/usr/bin/env bash
set -euo pipefail

REG_HOST="192.168.1.12"
PORTS=(30500 30501)
CA_FILE="/etc/rancher/k3s/registry-ca.crt"

echo "Checking registry reachability (host ${REG_HOST})..."
for p in "${PORTS[@]}"; do
  echo -n " - port ${p}: "
  if nc -z -w 3 ${REG_HOST} ${p} 2>/dev/null; then
    echo "TCP OK"
    if [ -f "${CA_FILE}" ]; then
      if curl -sS --cacert "${CA_FILE}" "https://${REG_HOST}:${p}/v2/_catalog" >/dev/null 2>&1; then
        echo "   HTTPS OK (catalog accessible)"
        echo "PREFERRED= ${REG_HOST}:${p}"
        exit 0
      else
        echo "   HTTPS verify failed or catalog not reachable"
      fi
    else
      echo "   No CA file on this host; try curl without CA or copy CA to ${CA_FILE}"
    fi
  else
    echo "TCP FAIL"
  fi
done

echo "No reachable registry NodePort found. Consider checking node firewall rules or using nodePort 30501 as fallback (already created as 'registry-alt')."
exit 2
