#!/usr/bin/env bash
# store-conformance.sh COMMIT [REPORTS-DIR]: puts a commit's SARIF and CTRF reports in loom's object
# store, where `loom-cli artifact resolve --commit COMMIT` finds them. CI runs it on main.
#
# LOOM_ARTIFACTS_ENV is the text of an env file with the store's address, bucket and credentials.
# LOOM_CLI is the loom-cli to run; when unset, the newest release is downloaded with
# LOOM_MODULES_TOKEN. Neither secret is printed or put on a command line.
#
# Records are immutable. A second run of a commit differs in its times at least, so its reports are
# refused and the first run's stay; that is not a failure.
set -euo pipefail

commit=${1:?usage: store-conformance.sh COMMIT [REPORTS-DIR]}
reports=${2:-reports}
releases=https://gitea.internetisalie.net/loom/loom-delivery/releases/download
api=https://gitea.internetisalie.net/api/v1/repos/loom/loom-delivery/releases

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fetch() { # URL FILE
	printf 'Authorization: token %s\n' "$LOOM_MODULES_TOKEN" | curl -fsSL --retry 3 --retry-connrefused -H @- -o "$2" "$1"
}

if [ -z "${LOOM_CLI:-}" ]; then
	: "${LOOM_MODULES_TOKEN:?is not set}"
	fetch "$api?limit=20" "$work/releases.json"
	version=$(python3 -c 'import json, sys
print(next(r["tag_name"] for r in json.load(open(sys.argv[1])) if not r["draft"] and not r["prerelease"]))' "$work/releases.json")
	# Without a valid token the forge answers 200 with a sign-in page, which tar refuses.
	fetch "$releases/$version/loom-cli-linux-amd64.tar.gz" "$work/loom-cli.tgz"
	mkdir "$work/bin"
	tar -xzf "$work/loom-cli.tgz" -C "$work/bin"
	LOOM_CLI=$work/bin/loom-cli
	echo "loom-cli $version"
fi

set -a
# shellcheck disable=SC1090
. <(printf '%s\n' "${LOOM_ARTIFACTS_ENV:?is not set}")
set +a

shopt -s nullglob
files=("$reports"/*.sarif.json "$reports"/*.ctrf.json)
[ ${#files[@]} -gt 0 ] || { echo "no reports in $reports" >&2; exit 1; }

failed=0
for file in "${files[@]}"; do
	name=$(basename "$file")
	name=${name%.*.json} # check[.suite]
	args=(--check "${name%%.*}")
	[ "$name" = "${name%%.*}" ] || args+=(--suite "${name#*.}")
	if out=$("$LOOM_CLI" artifact put conformance "$file" --commit "$commit" --no-item "${args[@]}" 2>&1); then
		echo "$out"
	elif [[ $out == *"immutable conflict"* ]]; then
		echo "$name: an earlier run's record is kept"
	else
		echo "$name: $out" >&2
		failed=1
	fi
done
exit $failed
