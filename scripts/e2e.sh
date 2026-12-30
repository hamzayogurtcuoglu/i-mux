#!/bin/sh
# Runs the e2e suite in shards (D125): one test binary, its tests split
# round-robin into E2E_SHARDS processes run in parallel (each test already
# has its own engine socket and home), then the latency tests alone, so a
# loaded machine does not fail their budgets. Every test runs once.
# E2E_PART=2/3 runs the second of three parts, each on a machine of its own
# (CI, D247): every third test; the latency tests are in the first.
# IMUX_E2E_BIN and IMUX_ENGINE_BIN come from the Makefile.
set -eu

shards=${E2E_SHARDS:-3}
part=${E2E_PART:-1/1}
parts=${part#*/}
part=${part%/*}
serial='TestPaneMenu|TestSessionPicker|TestHandoffPrintLargeSession'
root=$(pwd)
bin="$root/bin/e2e.test"
go test -c -tags e2e -o "$bin" ./e2e

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cd "$root/e2e"
i=0
for name in $("$bin" -test.list '^Test' | grep -Ev "^($serial)\$"); do
	if [ $((i % parts)) -eq $((part - 1)) ]; then
		echo "$name" >>"$tmp/shard$((i / parts % shards))"
	fi
	i=$((i + 1))
done
if [ ! -e "$tmp/shard0" ]; then
	echo "e2e: no tests in part $part of $parts" >&2
	exit 1
fi

for f in "$tmp"/shard*; do
	re="^($(paste -sd '|' "$f"))\$"
	(
		code=0
		"$bin" -test.run "$re" -test.count=1 -test.timeout 20m >"$f.log" 2>&1 || code=$?
		echo "$code" >"$f.code"
	) &
done
wait

# On GitHub a red run's annotations name what failed: its log needs a
# sign-in to read, they do not (T203.1).
annotate() {
	[ -n "${GITHUB_ACTIONS:-}" ] || return 0
	grep -E '^ *--- FAIL|^panic|^ +[a-z_]+_test\.go:[0-9]+: [^-]' "$1" | cut -c1-300 | head -n 12 |
		sed -e 's/%/%25/g' | awk '{ s = s $0 "%0A" } END { if (s != "") print "::error title=e2e::" s }'
}

fail=0
for f in "$tmp"/shard*; do
	case "$f" in *.log | *.code) continue ;; esac
	n=$(wc -l <"$f" | tr -d ' ')
	if [ "$(cat "$f.code")" != 0 ]; then
		echo "--- $(basename "$f") ($n tests) FAILED:"
		cat "$f.log"
		annotate "$f.log"
		fail=1
	else
		echo "ok   $(basename "$f") ($n tests) $(tail -n 1 "$f.log")"
	fi
done

if [ "$part" != 1 ]; then
	exit "$fail"
fi

echo "--- the latency tests, alone"
if ! "$bin" -test.run "^($serial)\$" -test.count=1 -test.timeout 10m >"$tmp/alone.log" 2>&1; then
	fail=1
	annotate "$tmp/alone.log"
fi
cat "$tmp/alone.log"

cd "$root"
go test -tags e2e -count=1 ./e2e/fakeagents/... || fail=1
exit "$fail"
