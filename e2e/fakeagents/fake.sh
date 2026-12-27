#!/bin/sh
# Fake agent CLI for imux's end-to-end tests. It never touches the network
# and never runs a real agent. The wrappers fake-<agent> set FAKE_AGENT.
#
# Every run n (1, 2, ...) of agent A writes into $IMUX_FAKE_LOG:
#   A-n.argv   arguments, NUL-separated (byte-exact)
#   A-n.env    IMUX_PANE, IMUX_AGENT, TMUX_PANE, PATH, PWD and E2E_ENV_PROBE (environments)
#   A-n.stdin  lines read from the terminal (paste and bus tests)
#   A-n.session  path of the session file it wrote (if any)
#
# Behavior controls (all optional):
#   $IMUX_FAKE_LOG/A.sh   sourced after start-up (print a limit line, sleep, exit 3, ...)
#   $IMUX_FAKE_LOG/A.commander   if present, a claude or codex opened as the Commander starts its server (below)
#   $IMUX_FAKE_LOG/A.nosession   if present, no session file is written
#   $IMUX_FAKE_LOG/A.headless-reply   print mode's reply (see below)
#   $IMUX_FAKE_LOG/A.headless-plain   if present, print mode replies with it as it is
#   $IMUX_FAKE_LOG/A.headless-pause   seconds a streamed print mode waits before its reply
#   $IMUX_FAKE_LOG/A.headless.sh   sourced in print mode instead of the reply
#   $IMUX_FAKE_LOG/opencode.go-usage  what `opencode api experimental.usage.limits` prints
#   FAKE_SCRIPT           evaluated after the control file
set -u
agent="${FAKE_AGENT:?FAKE_AGENT not set}"
log="${IMUX_FAKE_LOG:-${TMPDIR:-/tmp}/imux-fake}"
mkdir -p "$log"

# Version probes (imux's bin cache) and help (imux doctor) are not runs.
if [ "$#" -eq 1 ] && [ "$1" = "--version" ]; then
	echo "$agent ${FAKE_VERSION:-9.9.9}-fake"
	echo "$agent --version" >>"$log/version-probes"
	exit 0
fi
# Self-updates (Settings → Versions and updates) are not runs either.
if [ "${1:-}" = update ] || [ "${1:-}" = upgrade ]; then
	echo "$agent $*" >>"$log/updates"
	echo "$agent is up to date"
	exit 0
fi
# Codex's features, which its Commander turns off (D225), are not runs.
if [ "$agent" = codex ] && [ "$*" = "features list" ]; then
	printf '%s\n' "apps  stable  true" "shell_tool  stable  true"
	exit 0
fi
# MCP settings (D123's `<cli> mcp add|remove`) are not runs: logged, one
# line each, as $IMUX_FAKE_LOG/A.mcp.
if [ "${1:-}" = mcp ]; then
	printf '%s\n' "$*" >>"$log/$agent.mcp"
	exit 0
fi
# Model lists (the Scheduler's model menu: agy models, opencode models) are
# not runs either.
if [ "$#" -eq 1 ] && [ "$1" = models ]; then
	printf 'fake-model-1\tFake Model One\nfake-model-2\tFake Model Two\n'
	echo "$agent models" >>"$log/version-probes"
	exit 0
fi
if [ "$#" -eq 1 ] && [ "$1" = "--help" ]; then
	echo "Usage: $agent [options] [prompt]"
	echo "  --session-id <uuid>  -i, --prompt-interactive <prompt>  -r, --resume <id>  resume <id>"
	echo "$agent --help" >>"$log/version-probes"
	exit 0
fi

# OpenCode Go's usage (D80): `opencode api experimental.usage.limits` prints
# $IMUX_FAKE_LOG/opencode.go-usage, or OpenCode's answer when not signed in.
if [ "$agent" = opencode ] && [ "$#" -eq 2 ] && [ "$1" = api ] && [ "$2" = experimental.usage.limits ]; then
	echo "opencode api experimental.usage.limits" >>"$log/opencode-api"
	if [ -f "$log/opencode.go-usage" ]; then cat "$log/opencode.go-usage"; else echo '{"location":{},"data":null}'; fi
	exit 0
fi

# opencode keeps its sessions as fake-sessions/<id>.msgs (one JSON message per
# line) next to an opencode.db that is not a database: imux falls back to the
# ids it knows. `opencode session export [--standalone] <id>` prints them in
# OpenCode's export shape.
ocdir="${XDG_DATA_HOME:-$HOME/.local/share}/opencode"
if [ "$agent" = opencode ] && [ "${1:-}" = session ] && [ "${2:-}" = export ]; then
	for id in "$@"; do :; done
	f="$ocdir/fake-sessions/$id.msgs"
	[ -f "$f" ] || { echo "Session not found: $id" >&2; exit 1; }
	dir=$(cat "$ocdir/fake-sessions/$id.dir")
	printf '{"info":{"id":"%s","model":{"id":"fake-model","providerID":"fake"},"time":{"created":%s,"updated":%s},"location":{"directory":"%s"}},"messages":[' \
		"$id" "$(head -c 13 "$ocdir/fake-sessions/$id.created")" "$(date +%s)000" "$dir"
	awk 'NR > 1 { printf "," } { printf "%s", $0 }' "$f"
	printf ']}\n'
	exit 0
fi

# Option values from argv.
opt() { # opt NAME ARGS... → value after NAME
	want="$1"
	shift
	while [ $# -gt 0 ]; do
		if [ "$1" = "$want" ] && [ $# -gt 1 ]; then
			printf '%s' "$2"
			return 0
		fi
		shift
	done
	return 1
}

# jstr turns stdin into the inside of a JSON string.
jstr() {
	awk 'BEGIN { ORS = "" } { gsub(/\\/, "\\\\"); gsub(/"/, "\\\""); gsub(/\t/, "\\t"); if (NR > 1) printf "\\n"; print }'
}

# Print mode (the Jobs view's headless runs, D61): claude -p, codex exec,
# copilot -p, agy -p, opencode run. Each logs A-headless-n.argv (and
# .stdin for claude and codex) and replies "feat: fake A commit message n"
# ($IMUX_FAKE_LOG/A.headless-reply replaces it) the way that agent does;
# claude --output-format stream-json (the Scheduler's runs, D61) streams
# Claude Code's events: a Bash step, its result, then the reply.
headless=""
case "$agent:${1:-}" in
claude:-p | copilot:-p | antigravity:-p | codex:exec | opencode:run) headless=1 ;;
esac
if [ -n "$headless" ]; then
	n=1
	while ! (set -C; : >"$log/$agent-headless-$n.argv") 2>/dev/null; do
		n=$((n + 1))
	done
	printf '%s\0' "$@" >"$log/$agent-headless-$n.argv"
	case "$agent" in
	claude | codex) cat >"$log/$agent-headless-$n.stdin" ;;
	esac
	# $IMUX_FAKE_LOG/A.headless.sh replaces the reply: sourced with $log, $n
	# and the arguments (the Commander's fake Claude, D220).
	if [ -f "$log/$agent.headless.sh" ]; then
		# shellcheck disable=SC1090
		. "$log/$agent.headless.sh"
		exit 0
	fi
	msg="feat: fake $agent commit message $n"
	[ -f "$log/$agent.headless-reply" ] && msg=$(cat "$log/$agent.headless-reply")
	if [ "$agent" = codex ]; then
		out=""
		prev=""
		for a in "$@"; do
			[ "$prev" = "--output-last-message" ] && out="$a"
			prev="$a"
		done
		echo "codex: thinking" >&2
		printf '%s\n' "$msg" >"$out"
	elif [ "$agent" = claude ] && [ "$(opt --output-format "$@")" = stream-json ]; then
		sid=$(opt --session-id "$@") || sid=fake-session
		text=$(printf '%s' "$msg" | jstr)
		printf '{"type":"system","subtype":"init","session_id":"%s","model":"fake-model"}\n' "$sid"
		printf '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t%s","name":"Bash","input":{"command":"echo fake step %s"}}]},"session_id":"%s"}\n' "$n" "$n" "$sid"
		printf '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t%s","content":"fake step %s","is_error":false}]},"session_id":"%s"}\n' "$n" "$n" "$sid"
		[ -f "$log/$agent.headless-pause" ] && sleep "$(cat "$log/$agent.headless-pause")"
		printf '{"type":"assistant","message":{"content":[{"type":"text","text":"%s"}]},"session_id":"%s"}\n' "$text" "$sid"
		printf '{"type":"result","subtype":"success","is_error":false,"result":"%s","session_id":"%s","duration_ms":5}\n' "$text" "$sid"
	elif [ -f "$log/$agent.headless-plain" ]; then
		printf '%s\n' "$msg"
	else
		# The backticks are a code fence, as agents often reply.
		# shellcheck disable=SC2016
		printf 'Here is a commit message:\n\n```\n%s\n```\n' "$msg"
	fi
	exit 0
fi

# Claim the next run number atomically (noclobber create).
n=1
while ! (set -C; : >"$log/$agent-$n.argv") 2>/dev/null; do
	n=$((n + 1))
done
[ $# -eq 0 ] || printf '%s\0' "$@" >"$log/$agent-$n.argv"

now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
uuid() {
	if [ -r /proc/sys/kernel/random/uuid ]; then
		cat /proc/sys/kernel/random/uuid
	elif command -v uuidgen >/dev/null 2>&1; then
		uuidgen | tr '[:upper:]' '[:lower:]'
	else
		od -An -N16 -tx1 /dev/urandom | tr -d ' \n' |
			sed 's/^\(........\)\(....\)\(....\)\(....\)\(............\).*/\1-\2-\3-\4-\5/'
	fi
}

pane="${TMUX_PANE:-none}"
req="fake $agent request $n from pane $pane"
reply="fake $agent reply $n"
# $IMUX_FAKE_LOG/A.handoff-as-request: an i-mux handoff in the last argument
# becomes the first user message, as with a real agent (chained handoffs).
last=""
for a in "$@"; do last="$a"; done
if [ -e "$log/$agent.handoff-as-request" ]; then
	case "$last" in
	"[i-mux handoff"*)
		req=$(printf '%s' "$last" | awk 'BEGIN { ORS = "" } { gsub(/\\/, "\\\\"); gsub(/"/, "\\\""); if (NR > 1) printf "\\n"; print }')
		;;
	esac
fi
ts=$(now)
session=""

write_session() {
	[ -e "$log/$agent.nosession" ] && return 0
	case "$agent" in
	claude)
		id=$(opt --session-id "$@") || id=$(opt --resume "$@") || id=$(uuid)
		dir="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects/$(printf %s "$PWD" | sed 's/[^A-Za-z0-9]/-/g')"
		mkdir -p "$dir"
		session="$dir/$id.jsonl"
		cat >>"$session" <<EOF
{"type":"user","sessionId":"$id","cwd":"$PWD","timestamp":"$ts","uuid":"u$n","message":{"role":"user","content":"$req"}}
{"type":"assistant","sessionId":"$id","cwd":"$PWD","timestamp":"$ts","uuid":"a$n","message":{"id":"msg-$n-$id","role":"assistant","model":"fake-model","content":[{"type":"text","text":"$reply"}]}}
EOF
		;;
	codex)
		if [ "${1:-}" = "resume" ] && [ $# -gt 1 ]; then
			id="$2"
			session=$(find "${CODEX_HOME:-$HOME/.codex}/sessions" -name "rollout-*-$id.jsonl" 2>/dev/null | head -n 1)
		else
			id=$(uuid)
		fi
		if [ -z "$session" ]; then
			day=$(date -u +%Y/%m/%d)
			dir="${CODEX_HOME:-$HOME/.codex}/sessions/$day"
			mkdir -p "$dir"
			session="$dir/rollout-$(date -u +%Y-%m-%dT%H-%M-%S)-$id.jsonl"
			echo "{\"timestamp\":\"$ts\",\"type\":\"session_meta\",\"payload\":{\"id\":\"$id\",\"cwd\":\"$PWD\"}}" >>"$session"
		fi
		cat >>"$session" <<EOF
{"timestamp":"$ts","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"$req"}]}}
{"timestamp":"$ts","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"$reply"}]}}
EOF
		;;
	antigravity)
		# Like agy: brain/<id>/.system_generated/logs/transcript_full.jsonl,
		# a history.jsonl line naming the directory, and the plan in task.md.
		id=$(opt --conversation "$@") || id=$(uuid)
		root="$HOME/.gemini/antigravity-cli"
		dir="$root/brain/$id"
		mkdir -p "$dir/.system_generated/logs"
		session="$dir/.system_generated/logs/transcript_full.jsonl"
		step=0
		[ -f "$session" ] && step=$(wc -l <"$session" | tr -d ' ')
		printf '{"step_index":%d,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"%s","content":"<USER_REQUEST>\\n%s\\n</USER_REQUEST>\\n<ADDITIONAL_METADATA>\\nThe current local time is: %s.\\n</ADDITIONAL_METADATA>"}\n' "$step" "$ts" "$req" "$ts" >>"$session"
		printf '{"step_index":%d,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"%s","content":"%s","tool_calls":[{"name":"run_command","args":{"CommandLine":"fake test %s","WaitMsBeforeAsync":0}}],"input_tokens":100,"output_tokens":10}\n' "$((step + 1))" "$ts" "$reply" "$n" >>"$session"
		printf '{"step_index":%d,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"%s","content":"ok"}\n' "$((step + 2))" "$ts" >>"$session"
		printf '{"display":"%s","timestamp":%s000,"workspace":"%s"}\n' "$req" "$(date -u +%s)" "$PWD" >>"$root/history.jsonl"
		printf '# Task\n\n- [x] fake antigravity step done %s\n- [/] fake antigravity step in progress %s\n' "$n" "$n" >"$dir/task.md"
		;;
	opencode)
		id=$(opt --session "$@") || id="ses_$(uuid)"
		mkdir -p "$ocdir/fake-sessions"
		: >>"$ocdir/opencode.db"
		session="$ocdir/fake-sessions/$id.msgs"
		[ -e "$ocdir/fake-sessions/$id.created" ] || date +%s000 >"$ocdir/fake-sessions/$id.created"
		printf '%s' "$PWD" >"$ocdir/fake-sessions/$id.dir"
		ms="$(date +%s)000"
		printf '{"type":"user","time":{"created":%s},"text":"%s"}\n' "$ms" "$req" >>"$session"
		printf '{"type":"assistant","time":{"created":%s},"content":[{"type":"text","text":"%s"},{"type":"tool","name":"bash","state":{"status":"completed","input":{"command":"fake test %s"}}}]}\n' "$ms" "$reply" "$n" >>"$session"
		;;
	copilot)
		id=$(opt --resume "$@") || id=$(uuid)
		dir="${COPILOT_HOME:-$HOME/.copilot}/session-state/$id"
		mkdir -p "$dir"
		session="$dir/events.jsonl"
		[ -e "$dir/workspace.yaml" ] || printf 'id: %s\ncwd: %s\ncreated_at: %s\n' "$id" "$PWD" "$ts" >"$dir/workspace.yaml"
		cat >>"$session" <<EOF
{"type":"user.message","timestamp":"$ts","data":{"content":"$req"}}
{"type":"assistant.message","timestamp":"$ts","data":{"content":"$reply"}}
EOF
		;;
	esac
	[ -n "$session" ] && printf '%s\n' "$session" >"$log/$agent-$n.session"
	return 0
}
write_session "$@"
# The .env comes last: the harness takes it as the run having started
# (h.run), and a switch right after must find this run's session. With the
# engine's queries inside imux (D92) a switch is fast enough to get there
# before a session written after it (as fakeagent does on Windows). It is
# written aside and renamed into place, so it is there whole or not at all:
# the harness reads it as soon as it is there (T159.2).
{
	echo "IMUX_PANE=${IMUX_PANE:-}"
	echo "IMUX_AGENT=${IMUX_AGENT:-}"
	echo "TMUX_PANE=${TMUX_PANE:-}"
	echo "PATH=$PATH"
	echo "PWD=$PWD"
	echo "E2E_ENV_PROBE=${E2E_ENV_PROBE:-}"
} >"$log/.$agent-$n.env.tmp"
mv -f "$log/.$agent-$n.env.tmp" "$log/$agent-$n.env"

echo "fake $agent ready (run $n, pane $pane)"
echo "argc $# · last argument $(printf %s "$last" | wc -c | tr -d ' ') bytes"

# The Commander (D224, D225): with $log/A.commander, claude started with the
# Commander's --mcp-config, or codex with its -c arguments, starts the server
# they name and passes it each line added to $log/commander.calls, stdin
# staying open as the real ones keep it; its answers are $log/commander.mcp.
# Codex gives it the variables its arguments name and little of its own. Any
# other run does nothing here.
commander_server() {
	server="" vars="" prev=""
	for a in "$@"; do
		case "$agent:$a" in
		claude:*/commander/mcp.json)
			[ "$prev" = --mcp-config ] && server=$(sed -n 's/^ *"command": "\(.*\)",*$/\1/p' "$a")
			;;
		codex:mcp_servers.commander.command=*) server=$(printf %s "${a#*=}" | sed 's/^"//; s/"$//') ;;
		codex:mcp_servers.commander.env=*) vars=$(printf %s "${a#*=}" | sed 's/^{//; s/}$//') ;;
		esac
		prev="$a"
	done
	[ -n "$server" ] || return 0
	: >>"$log/commander.calls"
	if [ "$agent" = claude ]; then
		tail -n +1 -f "$log/commander.calls" | "$server" __commander-mcp >"$log/commander.mcp" 2>&1 &
		return 0
	fi
	printf %s "$vars" | awk '{ gsub(/",/, "\"\n"); print }' >"$log/commander.env"
	# shellcheck disable=SC2016
	tail -n +1 -f "$log/commander.calls" | env -i HOME="$HOME" PATH="$PATH" sh -c 'set -a; . "$1"; exec "$2" __commander-mcp' sh "$log/commander.env" "$server" >"$log/commander.mcp" 2>&1 &
}
[ -e "$log/$agent.commander" ] && commander_server "$@"

# shellcheck disable=SC1090
[ -f "$log/$agent.sh" ] && . "$log/$agent.sh"
[ -n "${FAKE_SCRIPT:-}" ] && eval "$FAKE_SCRIPT"

k=0
while IFS= read -r line; do
	case "$line" in
	"/exit "*) exit "${line#/exit }" ;; # tests end a run with a given status
	esac
	printf '%s\n' "$line" >>"$log/$agent-$n.stdin"
	# A conversation (D122's tests): each line typed is a request in the
	# session, answered there.
	if [ -e "$log/$agent.converse" ] && [ -n "$line" ]; then
		k=$((k + 1))
		req=$(printf '%s' "$line" | jstr)
		reply="fake answer to: $req"
		ts=$(now)
		run=$n
		n="$run-$k"
		write_session "$@"
		n=$run
	fi
done
exit "${FAKE_EXIT_STATUS:-0}"
