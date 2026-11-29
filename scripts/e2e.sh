#!/bin/sh
# Runs the e2e suite in shards (D125): one test binary, its tests split
# round-robin into E2E_SHARDS processes run in parallel (each test already
# has its own engine socket and home), then the latency tests alone, so a
# loaded machine does not fail their budgets. Every test runs once.
# IMUX_E2E_BIN and IMUX_ENGINE_BIN come from the Makefile.
set -eu

shards=${E2E_SHARDS:-3}
serial='TestPaneMenu|TestSessionPicker|TestHandoffPrintLargeSession'
root=$(pwd)
bin="$root/bin/e2e.test"
go test -c -tags e2e -o "$bin" ./e2e

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cd "$root/e2e"
i=0
for name in $("$bin" -test.list '^Test' | grep -Ev "^($serial)\$"); do
	echo "$name" >>"$tmp/shard$((i % shards))"
	i=$((i + 1))
done

for f in "$tmp"/shard*; do
	re="^($(paste -sd '|' "$f"))\$"
	(
		code=0
		"$bin" -test.run "$re" -test.count=1 -test.timeout 20m >"$f.log" 2>&1 || code=$?
		echo "$code" >"$f.code"
	) &
done
wait

fail=0
for f in "$tmp"/shard*; do
	case "$f" in *.log | *.code) continue ;; esac
	n=$(wc -l <"$f" | tr -d ' ')
	if [ "$(cat "$f.code")" != 0 ]; then
		echo "--- $(basename "$f") ($n tests) FAILED:"
		cat "$f.log"
		fail=1
	else
		echo "ok   $(basename "$f") ($n tests) $(tail -n 1 "$f.log")"
	fi
done

echo "--- the latency tests, alone"
"$bin" -test.run "^($serial)\$" -test.count=1 -test.timeout 10m || fail=1

cd "$root"
go test -tags e2e -count=1 ./e2e/fakeagents/... || fail=1
exit "$fail"
