#!/usr/bin/env bash
set -e
if [[ "$1" == "--exclude" ]]; then
    exclude=$2
    shift 2
    exec staticcheck -checks=inherit,-$exclude "$@"
else
    exec staticcheck "$@"
fi
