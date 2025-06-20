#!/usr/bin/env bash
# check_english_docs.sh - Fail if Markdown files contain obvious non-English characters
set -euo pipefail

exit_code=0
for file in "$@"; do
    case "$file" in
        docs/business/nerdtime/*)
            continue
            ;;
        *.md)
            if grep -P '[äöüÄÖÜß]' "$file" >/dev/null; then
                echo "Non-English characters found in $file" >&2
                exit_code=1
            fi
            ;;
    esac
done
exit $exit_code
