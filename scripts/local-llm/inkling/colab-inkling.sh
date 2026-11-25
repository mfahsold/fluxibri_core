#!/bin/sh
# Bootet eine Colab-T4, installiert Ollama, zieht Inkling 2 Mini und testet es.
# Gesamtdauer beim ersten Mal: 12-14 Minuten (Download 4-5 Min, Modellladen ~6 Min).
# Auth: ADC, weil --auth=oauth2 an granularem Consent scheitert (Issue #116).
set -eu
DIR=$(cd "$(dirname "$0")" && pwd)
NB="${1:-$DIR/inkling_mini_colab.ipynb}"
S="${COLAB_SESSION:-inkling}"
GPU="${COLAB_GPU:-T4}"
C="colab --auth=adc"

if ! $C whoami >/dev/null 2>&1; then
  echo "keine gueltigen ADC — bitte einmalig:" >&2
  echo "  gcloud auth application-default login --scopes=openid,https://www.googleapis.com/auth/userinfo.email,https://www.googleapis.com/auth/userinfo.profile,https://www.googleapis.com/auth/cloud-platform,https://www.googleapis.com/auth/colaboratory" >&2
  exit 1
fi

echo "Session $S auf $GPU — Gesamtdauer 12-14 Min."
echo "Fortschritt in einem zweiten Terminal: colab --auth=adc status -s $S"
$C new -s "$S" --gpu "$GPU"
trap '$C stop -s "$S" >/dev/null 2>&1 || true' EXIT INT TERM

$C status -s "$S" | sed 's/\x1b\[[0-9;?]*[a-zA-Z]//g'

echo "== Notebook laeuft (Ausgabe erscheint pro Zelle, nicht live) =="
$C exec -s "$S" -f "$NB" --timeout 0 2>&1 | perl -pe 's/\e\[[0-9;?]*[a-zA-Z]//g' | grep -v "^\s*$"