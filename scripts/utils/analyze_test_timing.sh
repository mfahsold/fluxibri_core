#!/usr/bin/env bash
# Analyze test execution times to identify slow tests

set -euo pipefail

THRESHOLD=${THRESHOLD:-3}  # seconds
OUTPUT=${OUTPUT:-logs/test_timing.json}
SORT=${SORT:-time}         # time|name|package

mkdir -p $(dirname $OUTPUT)

# Run tests with verbose output and capture timing
echo "Running tests and capturing timing information..."
go test -tags "unit integration" ./... -v 2>&1 | tee logs/test_output.log

# Extract timing information
echo "Extracting timing information..."
grep -E "^--- PASS:|^--- FAIL:" logs/test_output.log | \
  sed -E 's/^--- (PASS|FAIL): (.+) \(([0-9]+\.[0-9]+)s\)$/\3 \2 \1/' | \
  sort -n${SORT:0:1} > logs/test_timing.txt

# Generate JSON report
echo "Generating JSON report..."
echo "[" > $OUTPUT
grep -v "^$" logs/test_timing.txt | while read -r line; do
  TIME=$(echo $line | cut -d' ' -f1)
  NAME=$(echo $line | cut -d' ' -f2)
  STATUS=$(echo $line | cut -d' ' -f3)

  if (( $(echo "$TIME > $THRESHOLD" | bc -l) )); then
    SLOW="true"
  else
    SLOW="false"
  fi

  echo "  {" >> $OUTPUT
  echo "    \"name\": \"$NAME\"," >> $OUTPUT
  echo "    \"time\": $TIME," >> $OUTPUT
  echo "    \"status\": \"$STATUS\"," >> $OUTPUT
  echo "    \"slow\": $SLOW" >> $OUTPUT
  echo "  }," >> $OUTPUT
done
# Remove last comma and close JSON array
sed -i '$ s/,$//' $OUTPUT
echo "]" >> $OUTPUT

# Print slow tests
echo "Slow tests (>$THRESHOLD seconds):"
jq '.[] | select(.slow == true) | .name + " (" + (.time | tostring) + "s)"' -r $OUTPUT | sort

echo "Full timing report available at $OUTPUT"