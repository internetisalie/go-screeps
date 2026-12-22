#!/usr/bin/env bash
# Prints UniTrack's quality-gate verdict on a commit's CI run, rule by rule, and fails when the gate
# does. With no verdict to read (UniTrack down, or the run not ingested) it says so and passes, so
# that an outage never blocks a push.
# Usage: coverage-gate.sh COMMIT
set -euo pipefail

url=${UNITRACK_URL:-https://unitrack.internetisalie.net}
if ! verdict=$(curl -fsS --max-time 30 --retry 3 --retry-connrefused -G "$url/api/v1/gate" \
	--data-urlencode "project=internetisalie/go-screeps" --data-urlencode "commit=$1"); then
	echo "coverage gate: no verdict on $1 from $url"
	exit 0
fi
jq -r '"coverage gate: \(.status)  \(.runPath)", (.rules[] | "  \(if .passed then "pass" else "FAIL" end)  \(.name): \(.detail)")' <<<"$verdict"
jq -e '.passed' <<<"$verdict" >/dev/null
