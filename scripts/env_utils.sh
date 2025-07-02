#!/usr/bin/env bash
# Helper functions for environment handling
set -euo pipefail

# load_env_file <file>
# Source variables from the given file without overriding already exported ones.
load_env_file(){
  local file=${1:-.env}
  [[ -f $file ]] || return 0
  while IFS= read -r line || [[ -n $line ]]; do
    line=${line%%#*}
    line="${line#${line%%[![:space:]]*}}"
    line="${line%${line##*[![:space:]]}}"
    [[ -z $line ]] && continue
    IFS='=' read -r key value <<< "$line"
    key="${key#${key%%[![:space:]]*}}"
    key="${key%${key##*[![:space:]]}}"
    value="${value#${value%%[![:space:]]*}}"
    [[ -z $key ]] && continue
    if [[ -z ${!key+x} ]]; then
      eval export "${key}=${value}"
    fi
  done < "$file"
}
