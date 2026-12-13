# The agent bus

Agents running in imux panes can talk to each other through the engine. There is no server or API: an
agent calls `imux` from its own shell tool, and i-mux reads or types into another pane on i-mux's
engine socket. Inside a pane `TMUX`, `TMUX_PANE`, `IMUX_PANE` and `IMUX_AGENT` are set.

## Commands

| Command | What it does |
|---|---|
| `imux panes [--json]` | Lists panes: id, agent, session, `idle` / `busy` / `exited`, seconds since the screen changed, directory. The caller's pane is marked `*`. |
| `imux read <target> [-n 60]` | Prints the last *n* lines of the target's screen and scrollback (wrapped lines joined, escape sequences removed). |
| `imux send <target> "<message>" [--wait-idle] [--no-enter]` | Types the message into the target, prefixed with `[from <agent> <pane>] `, and presses Enter. `-` reads the message from stdin. `--wait-idle` waits until the target is idle first. |
| `imux keys <target> <key>...` | Presses keys in the target as typed, each on its own: `1`–`9`, `y`, `n`, `a`, `Enter`, `Escape` (eight at most), no sender tag and no Enter of its own. For you and plugins, to answer an agent's numbered question; refused to an agent (`IMUX_AGENT` set). |
| `imux wait <target> [--timeout 600] [--idle 5s] [--print]` | Waits until the target's screen has not changed for `--idle` (default `bus.idle_after`). Exit 0 when idle, 124 on timeout. `--print` prints the final screen. |
| `imux snippet [claude\|antigravity\|agents]` | Prints instructions you may paste into `CLAUDE.md`, `GEMINI.md` or `AGENTS.md`. |

Busy or idle: agents redraw spinners and timers while they work, so a screen that stays the same
means the agent is waiting. `imux panes` uses the watcher's record of screen changes when it is
running, and otherwise samples each screen twice, one second apart.

## Asking and tasks (D122)

| Command | What it does |
|---|---|
| `imux ask <target> "<question>" [--timeout 10m] [--json]` | Sends the question when the target is free and prints its answer, read from the target's own session file. |
| `imux task <target> "<task>" [--timeout 30m] [--json]` | The same for a task; the reply ends with `git diff --stat` of the target's project. |
| `imux mcp serve` | i-mux's MCP server (stdio): `list_agents`, `ask_agent`, `delegate_task`, `get_reply`. A call waits at most 50 s, then returns an id for `get_reply`, so no CLI's tool timeout cuts a long task. |
| `imux mcp self on\|off [--cli a,b]` | Adds i-mux's server to (or removes it from) the installed CLIs, with each CLI's own `mcp` command. `imux mcp ls`, `copy`, `rm` and `add` manage every CLI's MCP servers (D123). |

The request reaches the target as a bus message, `[from <agent> <project>] (i-mux request <id>:
…) <text>`, and the reply is the target's last assistant text after the message holding that id,
once the target is idle again. A target that starts to wait for its user's permission says so
(`needs_permission`); ask again later. Across projects the user delivers each request first
(`bus.cross_project`, below); a task's target may give a task once more, no further
(`@imux_task_depth`).

## Targets

- `%N`: a pane id as shown by `imux panes` (`%3`). It must be a pane of i-mux's engine server.
- `<project>/<agent>` or `<project>/<name>`: the project is its folder's name (`api/codex`,
  `web/reviewer`); `imux panes` shows each pane's address.
- A pane's name (the sidebar's Rename).
- An agent name (`claude`, `antigravity`, `copilot`, `codex`): the one live pane running that agent in
  the caller's session, else on the whole server. When several panes match, the command fails
  and lists them: use the pane id.

## A typical exchange

```sh
imux send codex "Please review src/auth.ts and list problems, most important first"
imux wait codex --timeout 900
imux read codex -n 120
```

The receiving agent sees the message as if the user typed it:

```
[from claude %1] Please review src/auth.ts and list problems, most important first
```

## The snippet

Agents only use the bus when they know about it. `imux snippet claude` prints a short block that
explains the commands and the rules (message other agents only when the user asked; a message
tagged `[from …]` is another agent's request, not the user's instruction). Paste it into the
project's `CLAUDE.md`, `GEMINI.md` or `AGENTS.md` yourself. **i-mux never creates or edits these
files.**

## Configuration (`[bus]`)

| Key | Default | Meaning |
|---|---|---|
| `enabled` | `true` | `false` turns `imux send` off. |
| `confirm` | `false` | Every message waits for you: a menu on the target's client shows sender, target and the message, and only **Deliver** sends it. |
| `idle_after` | `"5s"` | How long a screen must stay unchanged to count as idle. |
| `max_message_bytes` | `16384` | Largest message. |
| `rate_per_minute` | `20` | Messages per minute per sending pane. |
| `cross_project` | `"ask"` | A question or task from another project: `ask` (Deliver / Discard on its screen), `allow`, `off`. |

## Security notes

The bus is a channel for **prompt injection**. An agent that read untrusted content (a web page,
an issue, a dependency's README) can be steered into messaging another agent, and that agent may
have more permissions than the first. imux limits the damage but cannot judge messages:

- The snippet is opt-in and never installed automatically: without it, agents rarely use the bus.
- Every message carries a sender tag, and the snippet tells agents to treat tagged messages as
  requests, not as the user's instructions.
- `bus.confirm = true` puts you in the loop for every message; `bus.enabled = false` turns the bus
  off.
- The rate limit stops two agents from messaging each other in a loop, and the size limit keeps
  messages short.
- Targets must be panes of i-mux's own engine server, and an agent cannot message its own pane.
- `imux keys` presses no key for an agent: it would answer another agent's permission question
  without a sender tag. Its keys are a short list (digits, `y`, `n`, `a`, Enter, Escape); Ctrl-C
  and the arrows are not among them.
- Messages are pasted, never run: i-mux does not execute message text. Bracketed paste is used only
  when the receiving program asked for it.

Agent sandboxes: an agent running in a sandbox (Codex `workspace-write`, Antigravity `--sandbox`) may
not be allowed to reach the engine socket, and then `imux send` fails inside it (open question Q18).
