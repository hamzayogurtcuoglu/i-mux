# Configuration

<!-- Generated from internal/config/default.toml by `go generate ./internal/config`. Do not edit. -->

i-mux reads `~/.imux/config.toml` (or `$IMUX_HOME/config.toml`). Every key is optional; the
values below are the built-in defaults. `imux config init` writes this file with comments,
`imux config show` prints the effective configuration, and `imux config path` its location.
Unknown keys produce a warning; invalid values and regular expressions are rejected with the
line number.

| Key | Default | Description |
|---|---|---|
| `order` | `["claude", "antigravity", "copilot", "codex", "opencode"]` | Agent order: menu order, agent bar order and auto-switch priority. |
| `default_agent` | `""` | Agent started by a plain `imux`. "" = first installed agent in `order`. |
| `on_limit` | `"ask"` | What happens when an agent hits its usage limit: ask  = show a "continue in ..." menu (default) auto = switch to the first installed, non-limited agent in `order` off  = only show the limit in the status bar |
| `on_exit` | `"shell"` | What a pane does when its agent exits: "shell" (drop to your login shell) or "close". |
| `on_permission` | `"wait"` | What i-mux does when an agent asks your permission (a tool call, a file edit, a command): wait    = nothing: the agent waits for your answer (default) approve = i-mux answers Yes for you, once per question, from the prompt on the agent's screen (Settings → Agents → Auto-approve). Careful: an agent whose prompts are answered can change and delete files and run any command. |
| `approve_words` | `["yes", "allow"]` | The words that make a choice on an agent's screen an approval to take (with Auto-approve on): the first choice whose text holds one of them, case-insensitive, is answered — "1. Yes" on every CLI today. Edit the list here (Settings → Config file…); empty restores the defaults. |
| `update_check` | `true` | Ask GitHub once a day whether a newer i-mux is out (Settings then offers it). |
| `locale` | `""` | UI language: "" = from IMUX_LANG / LANG; "en" or "tr". |
| `editor` | `""` | Editor files open in from the sidebar and search. "" = i-mux's own, the default: a pane beside the agent with a tab per file. A terminal editor ("micro", "nano", "vim", "nvim" ...) opens in a popup instead. |
| `editor_open` | `"beside"` | Where i-mux's editor opens files: "beside" the agent (a pane in the tab the file was opened from), or "tab": an Editor tab of the project's own, the editor at full width beside the sidebar. |
| `handoff.budget_chars` | `30000` | Size of the handoff document in characters (runes). |
| `handoff.max_arg_bytes` | `102400` | Upper bound for the handoff when passed as a command-line argument. |
| `handoff.inject` | `"argv"` | "argv" passes the handoff as the agent's initial prompt; "paste" pastes it into the agent after it started (hides it from `ps`). |
| `handoff.on_arrival` | `"wait"` | What the new agent does with the handoff: "wait" = confirm in one sentence and wait for your next message (starts no work, spends no extra tokens); "continue" = carry on with the unfinished request at once. |
| `handoff.deliver` | `"file"` | "file" = the agent gets a two-line message pointing to the saved handoff file and reads it itself (you do not see the whole document); "inline" = the whole document is the agent's first message. |
| `handoff.redact_secrets` | `true` | Best-effort removal of API keys, tokens and private keys. |
| `handoff.include_git` | `true` | Include branch, `git status --short` and `git diff --stat`. |
| `handoff.include_source_path` | `true` | Include the path of the previous session's transcript file. |
| `handoff.keep_days` | `30` | Delete handoff files older than this many days. |
| `handoff.head_bytes` | `1048576` | How much of a session file is read: the head (original request) ... |
| `handoff.tail_bytes` | `8388608` | ... and the tail (recent history, latest task list). |
| `limits.poll_interval` | `"2.5s"` | How often the watcher looks at agent panes while a client is attached. |
| `limits.idle_interval` | `"15s"` | How often it checks for an attached client when none is attached. |
| `limits.grace` | `"20s"` | Limit messages within this time after an agent started are ignored (resumed sessions). |
| `limits.cooldown` | `"10m"` | After a limit prompt, the same pane is not prompted again for this long. |
| `limits.scan_lines` | `25` | Number of last non-blank lines of an agent's screen that are scanned. |
| `limits.default_expiry` | `"5h"` | How long a limit without a parseable reset time is shown. |
| `limits.claude_statusline` | `true` | Start Claude Code with imux's status line (for this session only, your settings files are not changed): it records the 5-hour and weekly percentages (or a Claude gateway's spend limit) Claude reports, and a budget your own status line shows, for the limits panel. Your own status line still shows. |
| `bus.enabled` | `true` | Allow agents to message each other with `imux send`. |
| `bus.confirm` | `false` | Ask before every message is delivered. |
| `bus.idle_after` | `"5s"` | A pane counts as idle once its screen did not change for this long. |
| `bus.max_message_bytes` | `16384` | Largest message `imux send` delivers. |
| `bus.rate_per_minute` | `20` | Messages per minute per sending pane (stops agent ping-pong loops). |
| `bus.cross_project` | `"ask"` | A question or task from an agent in another project (imux ask, imux task, i-mux's MCP tools): "ask" shows Deliver / Refuse on that project's screen first, "allow" delivers it, "off" refuses it. Within a project they go at once. |
| `notify.enabled` | `true` | A notification when an agent finishes (after working 10 s or more) or asks you something, unless you are looking at it: macOS's notification center, the Linux desktop's, or your terminal's own when there is no desktop. |
| `notify.sound` | `true` |  |
| `notify.command` | `""` | Run this instead, with the title and the message as arguments (e.g. a push to your phone); "" = the system's notifications. |
| `paste.images` | `true` | Ctrl+V (or Alt+V) in an agent's pane pastes the image on the clipboard (a screenshot) or copied image files: macOS, Linux with wl-clipboard or xclip, and WSL (the Windows clipboard). With no image the key goes to the pane as before. |
| `paste.command` | `""` | Run this instead to get the images: it prints image file paths, one a line. |
| `explorer.show_hidden` | `false` | Show the files and folders whose names start with a dot (.github, .env, .vscode) in the sidebar's explorer; search and Go to File then look into hidden folders outside git repositories too. The explorer's ⋯ → Show Hidden Files turns it on and off. .git, .svn, .hg, CVS, .DS_Store and Thumbs.db stay hidden, and node_modules and the other folders the explorer skips stay out of its tree. |
| `web.enabled` | `true` | A click on an HTML file in the explorer asks how to open it: in your browser, served by i-mux on localhost, the page reloading itself when its files change (Live Preview; nothing to install), or to edit or view it. false: the click edits it at once. |
| `web.open` | `"window"` | How Open Preview and `imux web open` show a page: "window": a window of its own, without tabs or an address bar (Chrome or Edge; under WSL, Windows' own); "tab": a tab of your default browser. |
| `web.browser` | `""` | A command that opens pages instead, the URL after its words (e.g. "firefox"); "" = the system's browser. |
| `commander.model` | `""` | The Commander's model when it is Claude Code (D220): its --model, e.g. "sonnet" or "opus"; "" = Claude Code's default. The other CLIs use the model they are set to. |
| `engine.backend` | `"core"` | What runs everything on screen: i-mux-core, the engine that ships with i-mux (D87). The imux-core binary next to the imux binary is used, else the one on the PATH; IMUX_ENGINE_BIN overrides both. Any other value, from earlier versions, is ignored with a warning. |
| `completion.enabled` | `false` | Copilot-like suggestions while you edit a file (Tab accepts): files open in Neovim with GitHub's copilot.vim, in a profile i-mux keeps (imux-nvim). Settings (⚙ on the rail) → Editor → Neovim + Copilot turns it on, sets it up and signs you in. |
| `workspace.menu_key_root` | `'C-\'` | Key that opens the pane menu without the prefix. "" disables it. |
| `workspace.quick_open_key_root` | `"C-p"` | Root key that opens Go to File, the editor's Ctrl+P: type letters of a file's name, Enter opens it. It takes the key from the program in the pane (a shell's or OpenCode's previous command; the up arrow does the same). "" for none. |
| `workspace.menu_key_prefix` | `"a"` | prefix + key opens the pane menu. |
| `workspace.picker_key_prefix` | `"S"` | prefix + key opens the session picker. |
| `workspace.sidebar` | `true` | Sidebar on the left of each window: panes, agents to continue in, split buttons, sessions, limits and keys, all clickable (ARCHITECTURE §9.3). |
| `workspace.sidebar_width` | `45` | The sidebar's width in columns (20-80); dragging the panel's edge sets it. |
| `workspace.sidebar_key_prefix` | `"b"` | prefix + key shows or hides the sidebar. |
| `workspace.commander_key_prefix` | `"Space"` | prefix + key goes to the Commander (D224), the agent that directs your other agents and your computer for you, or asks where it opens; "" for none. |
| `workspace.split_right_key_prefix` | `"v"` | prefix + key splits the active pane (asks which agent to start). |
| `workspace.split_down_key_prefix` | `"-"` |  |
| `workspace.swap_pane_keys` | `true` | prefix + H J K L swaps the active pane with the one on that side (never a sidebar, never around the window's edge); the pane keeps the focus. |
| `workspace.resize_key_prefix` | `"r"` | prefix + key enters the resize mode: h j k l or the arrows resize the active pane (Shift: 10 at a time) until Esc, Enter or any other key. "" for none. |
| `workspace.help_key_prefix` | `"?"` | prefix + key opens the keys as a searchable list: type to filter, Enter runs one (the sidebar's ? and the rail's Help open it too). "" for none. |
| `workspace.direct_pane_keys` | `false` | Ctrl+arrows move to the pane there and Ctrl+Alt+arrows split that way, without the prefix. Off by default: shells and agents use Ctrl+Left/Right to jump words, and macOS uses Ctrl+arrows for its Spaces. |
| `workspace.icons` | `"auto"` | Icons of the sidebar's rail: "nerd" = the editor's icons (needs a Nerd Font in the terminal: imux font install puts one there), "emoji", or "auto" = nerd when the terminal's font is a Nerd Font (Terminal.app, iTerm2, VS Code, Windows Terminal) or it brings the symbols (Ghostty, WezTerm, kitty), else emoji. |
| `workspace.tabs` | `true` | Tab bar at the top: each tab (a window) with its name and state, and a + that opens a new tab with the agent you pick. |
| `workspace.new_tab_key_prefix` | `"c"` | prefix + key opens a new tab (asks which agent); prefix + key names the tab. |
| `workspace.rename_tab_key_prefix` | `","` |  |
| `workspace.agent_bar` | `false` | Clickable agent bar (second status line), the older alternative to the sidebar. |
| `workspace.mouse` | `true` | Mouse support (clicks on the agent bar, pane borders and menus). |
| `workspace.history_limit` | `50000` | Scrollback lines kept per pane. |
| `workspace.claude_fullscreen` | `true` | Start Claude Code in its fullscreen renderer: a drag selects in Claude and copies on release, the wheel scrolls its conversation. Not when you chose a renderer (Claude's /tui, CLAUDE_CODE_NO_FLICKER); your settings files are not changed. |
| `hooks.enabled` | `true` | Agents i-mux starts tell it what they do: Claude Code through its hooks, Codex through its notify program (unless your Codex config has one). Their state in the sidebar is then exact; other agents are read from their screen. Your own agent settings files are not changed. |
| `theme.name` | `"i-mux"` | The colors of the sidebar, popups, menus and tab bar: i-mux (its own colors, on the terminal's background), catppuccin, catppuccin-latte, terminal (the terminal's own colors), tokyo-night, tokyo-night-day, dracula, nord, gruvbox, gruvbox-light, one-dark, one-light, solarized, solarized-light, kanagawa, kanagawa-lotus, rose-pine, rose-pine-dawn, vesper. Settings (⚙) → Theme picks one. |
| `theme.auto_switch` | `false` | Follow the terminal's light or dark background: light_name on a light one, dark_name on a dark one ("" = name's light or dark sibling, e.g. catppuccin-latte). |
| `theme.light_name` | `""` |  |
| `theme.dark_name` | `""` |  |
| `agents.claude.bin` | `""` | Binary to run; "" finds it on PATH (an absolute path or a name). |
| `agents.claude.args` | `[]` | Arguments inserted before the template, e.g. ["--model", "opus"]. |
| `agents.claude.new_args` | `["--session-id", "{uuid}", "{prompt}"]` | Template for a new session; the handoff goes in {prompt}. |
| `agents.claude.resume_args` | `["--resume", "{id}", "{prompt}"]` | Template for resuming a native session ({id}) with a delta handoff. |
| `agents.claude.fork_args` | `["--resume", "{id}", "--fork-session", "--session-id", "{uuid}"]` | Template for a fork from the command line (⑂ Fork…): {id} is the conversation, {uuid} its fork's new id. [] = none. |
| `agents.claude.fork_command` | `""` | Typed into the CLI once it resumed the conversation, for a CLI that forks only from inside (Copilot's /fork). With neither, a fork is a summary. |
| `agents.claude.home` | `""` | Where the agent keeps its sessions. "" = $CLAUDE_CONFIG_DIR or ~/.claude |
| `agents.claude.resume` | `true` | Resume the agent's earlier session when switching back to it. |
| `agents.claude.patterns` | `[]` | Extra limit patterns: [{ re = 'my limit text', severity = "limit" }] (limit, warn or ignore; case-insensitive). |
| `agents.claude.replace_default_patterns` | `false` | Use only `patterns`, not the built-in ones. |
| `agents.claude.install` | `""` | "" = i-mux's command (the popup for a missing agent runs it) |
| `agents.antigravity.new_args` | `["-i", "{prompt}"]` | Template for a new session; the handoff goes in {prompt}. |
| `agents.antigravity.resume_args` | `["--conversation", "{id}", "-i", "{prompt}"]` | Template for resuming a native session ({id}) with a delta handoff. |
| `agents.antigravity.home` | `""` | Where the agent keeps its sessions. "" = ~/.gemini/antigravity-cli |
| `agents.copilot.new_args` | `["-i", "{prompt}"]` | Template for a new session; the handoff goes in {prompt}. |
| `agents.copilot.resume_args` | `["--resume", "{id}"]` | Template for resuming a native session ({id}) with a delta handoff. |
| `agents.copilot.home` | `""` | Where the agent keeps its sessions. "" = $COPILOT_HOME or ~/.copilot |
| `agents.codex.new_args` | `["{prompt}"]` | Template for a new session; the handoff goes in {prompt}. |
| `agents.codex.resume_args` | `["resume", "{id}", "{prompt}"]` | Template for resuming a native session ({id}) with a delta handoff. |
| `agents.codex.home` | `""` | Where the agent keeps its sessions. "" = $CODEX_HOME or ~/.codex |
| `agents.opencode.new_args` | `["--session", "ses_imux{uuid}", "--prompt", "{prompt}"]` | Template for a new session; the handoff goes in {prompt}. |
| `agents.opencode.resume_args` | `["--session", "{id}", "--prompt", "{prompt}"]` | Template for resuming a native session ({id}) with a delta handoff. |
| `agents.opencode.home` | `""` | Where the agent keeps its sessions. "" = $XDG_DATA_HOME/opencode or ~/.local/share/opencode |

Agent ids are `claude`, `antigravity`, `copilot` and `codex`. Launch templates use the placeholders
`{prompt}` (the handoff, at most once), `{id}` (the session to resume) and `{uuid}` (a new id).
A placeholder with an empty value is dropped together with the flag before it.

## The default file

```toml
# i-mux configuration (~/.imux/config.toml)
#
# Every key is optional; the values below are the built-in defaults.
# Regex patterns use TOML literal strings ('...'), so backslashes need no escaping.

# Agent order: menu order, agent bar order and auto-switch priority.
order         = ["claude", "antigravity", "copilot", "codex", "opencode"]

# Agent started by a plain `imux`. "" = first installed agent in `order`.
default_agent = ""

# What happens when an agent hits its usage limit:
#   ask  = show a "continue in ..." menu (default)
#   auto = switch to the first installed, non-limited agent in `order`
#   off  = only show the limit in the status bar
on_limit      = "ask"

# What a pane does when its agent exits: "shell" (drop to your login shell) or "close".
on_exit       = "shell"

# What i-mux does when an agent asks your permission (a tool call, a file
# edit, a command):
#   wait    = nothing: the agent waits for your answer (default)
#   approve = i-mux answers Yes for you, once per question, from the prompt
#             on the agent's screen (Settings → Agents → Auto-approve).
#             Careful: an agent whose prompts are answered can change and
#             delete files and run any command.
on_permission = "wait"

# The words that make a choice on an agent's screen an approval to take
# (with Auto-approve on): the first choice whose text holds one of them,
# case-insensitive, is answered — "1. Yes" on every CLI today. Edit the
# list here (Settings → Config file…); empty restores the defaults.
approve_words = ["yes", "allow"]

# Ask GitHub once a day whether a newer i-mux is out (Settings then offers it).
update_check  = true

# UI language: "" = from IMUX_LANG / LANG; "en" or "tr".
locale        = ""

# Editor files open in from the sidebar and search. "" = i-mux's own, the
# default: a pane beside the agent with a tab per file. A terminal editor
# ("micro", "nano", "vim", "nvim" ...) opens in a popup instead.
editor        = ""

# Where i-mux's editor opens files: "beside" the agent (a pane in the tab the
# file was opened from), or "tab": an Editor tab of the project's own, the
# editor at full width beside the sidebar.
editor_open   = "beside"

[handoff]
# Size of the handoff document in characters (runes).
budget_chars        = 30000
# Upper bound for the handoff when passed as a command-line argument.
max_arg_bytes       = 102400
# "argv" passes the handoff as the agent's initial prompt; "paste" pastes it
# into the agent after it started (hides it from `ps`).
inject              = "argv"
# What the new agent does with the handoff: "wait" = confirm in one sentence
# and wait for your next message (starts no work, spends no extra tokens);
# "continue" = carry on with the unfinished request at once.
on_arrival          = "wait"
# "file" = the agent gets a two-line message pointing to the saved handoff
# file and reads it itself (you do not see the whole document); "inline" =
# the whole document is the agent's first message.
deliver             = "file"
# Best-effort removal of API keys, tokens and private keys.
redact_secrets      = true
# Include branch, `git status --short` and `git diff --stat`.
include_git         = true
# Include the path of the previous session's transcript file.
include_source_path = true
# Delete handoff files older than this many days.
keep_days           = 30
# How much of a session file is read: the head (original request) ...
head_bytes          = 1048576
# ... and the tail (recent history, latest task list).
tail_bytes          = 8388608

[limits]
# How often the watcher looks at agent panes while a client is attached.
poll_interval  = "2.5s"
# How often it checks for an attached client when none is attached.
idle_interval  = "15s"
# Limit messages within this time after an agent started are ignored (resumed sessions).
grace          = "20s"
# After a limit prompt, the same pane is not prompted again for this long.
cooldown       = "10m"
# Number of last non-blank lines of an agent's screen that are scanned.
scan_lines     = 25
# How long a limit without a parseable reset time is shown.
default_expiry = "5h"
# Start Claude Code with imux's status line (for this session only, your
# settings files are not changed): it records the 5-hour and weekly
# percentages (or a Claude gateway's spend limit) Claude reports, and a
# budget your own status line shows, for the limits panel. Your own status
# line still shows.
claude_statusline = true

[bus]
# Allow agents to message each other with `imux send`.
enabled           = true
# Ask before every message is delivered.
confirm           = false
# A pane counts as idle once its screen did not change for this long.
idle_after        = "5s"
# Largest message `imux send` delivers.
max_message_bytes = 16384
# Messages per minute per sending pane (stops agent ping-pong loops).
rate_per_minute   = 20
# A question or task from an agent in another project (imux ask, imux task, i-mux's MCP tools):
# "ask" shows Deliver / Refuse on that project's screen first, "allow" delivers it, "off" refuses
# it. Within a project they go at once.
cross_project     = "ask"

[notify]
# A notification when an agent finishes (after working 10 s or more) or asks
# you something, unless you are looking at it: macOS's notification center,
# the Linux desktop's, or your terminal's own when there is no desktop.
enabled           = true
sound             = true
# Run this instead, with the title and the message as arguments (e.g. a push
# to your phone); "" = the system's notifications.
command           = ""

[paste]
# Ctrl+V (or Alt+V) in an agent's pane pastes the image
# on the clipboard (a screenshot) or copied image files: macOS, Linux with
# wl-clipboard or xclip, and WSL (the Windows clipboard). With no image the key
# goes to the pane as before.
images            = true
# Run this instead to get the images: it prints image file paths, one a line.
command           = ""

[explorer]
# Show the files and folders whose names start with a dot (.github, .env,
# .vscode) in the sidebar's explorer; search and Go to File then look into
# hidden folders outside git repositories too. The explorer's ⋯ → Show Hidden
# Files turns it on and off. .git, .svn, .hg, CVS, .DS_Store and Thumbs.db
# stay hidden, and node_modules and the other folders the explorer skips stay
# out of its tree.
show_hidden       = false

[web]
# A click on an HTML file in the explorer asks how to open it: in your browser,
# served by i-mux on localhost, the page reloading itself when its files change
# (Live Preview; nothing to install), or to edit or view it. false: the click
# edits it at once.
enabled           = true
# How Open Preview and `imux web open` show a page: "window": a window of its
# own, without tabs or an address bar (Chrome or Edge; under WSL, Windows' own);
# "tab": a tab of your default browser.
open              = "window"
# A command that opens pages instead, the URL after its words (e.g. "firefox");
# "" = the system's browser.
browser           = ""

[commander]
# The Commander's model when it is Claude Code (D220): its --model, e.g.
# "sonnet" or "opus"; "" = Claude Code's default. The other CLIs use the
# model they are set to.
model             = ""

[engine]
# What runs everything on screen: i-mux-core, the engine that ships with
# i-mux (D87). The imux-core binary next to the imux binary is used, else the
# one on the PATH; IMUX_ENGINE_BIN overrides both. Any other value, from
# earlier versions, is ignored with a warning.
backend           = "core"

[completion]
# Copilot-like suggestions while you edit a file (Tab accepts): files open in
# Neovim with GitHub's copilot.vim, in a profile i-mux keeps (imux-nvim).
# Settings (⚙ on the rail) → Editor → Neovim + Copilot turns it on, sets it up
# and signs you in.
enabled           = false

[workspace]
# Key that opens the pane menu without the prefix. "" disables it.
menu_key_root     = 'C-\'
# Root key that opens Go to File, the editor's Ctrl+P: type letters of a file's
# name, Enter opens it. It takes the key from the program in the pane (a
# shell's or OpenCode's previous command; the up arrow does the same). "" for none.
quick_open_key_root = "C-p"
# prefix + key opens the pane menu.
menu_key_prefix   = "a"
# prefix + key opens the session picker.
picker_key_prefix = "S"
# Sidebar on the left of each window: panes, agents to continue in, split
# buttons, sessions, limits and keys, all clickable (ARCHITECTURE §9.3).
sidebar           = true
# The sidebar's width in columns (20-80); dragging the panel's edge sets it.
sidebar_width     = 45
# prefix + key shows or hides the sidebar.
sidebar_key_prefix = "b"
# prefix + key goes to the Commander (D224), the agent that directs your
# other agents and your computer for you, or asks where it opens; "" for none.
commander_key_prefix = "Space"
# prefix + key splits the active pane (asks which agent to start).
split_right_key_prefix = "v"
split_down_key_prefix  = "-"
# prefix + H J K L swaps the active pane with the one on that side (never a
# sidebar, never around the window's edge); the pane keeps the focus.
swap_pane_keys    = true
# prefix + key enters the resize mode: h j k l or the arrows resize the active
# pane (Shift: 10 at a time) until Esc, Enter or any other key. "" for none.
resize_key_prefix = "r"
# prefix + key opens the keys as a searchable list: type to filter, Enter runs
# one (the sidebar's ? and the rail's Help open it too). "" for none.
help_key_prefix   = "?"
# Ctrl+arrows move to the pane there and Ctrl+Alt+arrows split that way, without
# the prefix. Off by default: shells and agents use Ctrl+Left/Right to jump words,
# and macOS uses Ctrl+arrows for its Spaces.
direct_pane_keys  = false
# Icons of the sidebar's rail: "nerd" = the editor's icons (needs a Nerd Font in
# the terminal: imux font install puts one there), "emoji", or "auto" = nerd when
# the terminal's font is a Nerd Font (Terminal.app, iTerm2, VS Code, Windows
# Terminal) or it brings the symbols (Ghostty, WezTerm, kitty), else emoji.
icons             = "auto"
# Tab bar at the top: each tab (a window) with its name and state, and a
# + that opens a new tab with the agent you pick.
tabs              = true
# prefix + key opens a new tab (asks which agent); prefix + key names the tab.
new_tab_key_prefix    = "c"
rename_tab_key_prefix = ","
# Clickable agent bar (second status line), the older alternative to the sidebar.
agent_bar         = false
# Mouse support (clicks on the agent bar, pane borders and menus).
mouse             = true
# Scrollback lines kept per pane.
history_limit     = 50000
# Start Claude Code in its fullscreen renderer: a drag selects in Claude and copies
# on release, the wheel scrolls its conversation. Not when you chose a renderer
# (Claude's /tui, CLAUDE_CODE_NO_FLICKER); your settings files are not changed.
claude_fullscreen = true

[hooks]
# Agents i-mux starts tell it what they do: Claude Code through its hooks, Codex
# through its notify program (unless your Codex config has one). Their state in the
# sidebar is then exact; other agents are read from their screen. Your own agent
# settings files are not changed.
enabled = true

[theme]
# The colors of the sidebar, popups, menus and tab bar: i-mux (its own colors, on the
# terminal's background), catppuccin, catppuccin-latte, terminal (the terminal's own
# colors), tokyo-night, tokyo-night-day, dracula, nord, gruvbox, gruvbox-light,
# one-dark, one-light, solarized, solarized-light, kanagawa, kanagawa-lotus,
# rose-pine, rose-pine-dawn, vesper. Settings (⚙) → Theme picks one.
name        = "i-mux"
# Follow the terminal's light or dark background: light_name on a light one,
# dark_name on a dark one ("" = name's light or dark sibling, e.g. catppuccin-latte).
auto_switch = false
light_name  = ""
dark_name   = ""
# [theme.custom] changes single colors of the theme, [theme.custom.light] and
# [theme.custom.dark] only in that mode: accent, panel_bg, sidebar_bg,
# active_row_bg, selection_bg, surface0, surface1, surface_dim, overlay0,
# overlay1, text, subtext0, mauve, green, yellow, red, blue, teal, peach. A
# color is "#rrggbb", "#rgb", "rgb(r,g,b)", a name such as "blue", or "reset".
#   [theme.custom]
#   accent = "#a6e3a1"

# Per-agent settings. Placeholders in templates:
#   {prompt} = the handoff (at most once), {id} = session id to resume, {uuid} = a new UUID.
# bin = "" resolves the binary on PATH. args are inserted before the template.
# patterns adds limit patterns: [{ re = 'my limit text', severity = "limit" }]
#   (severity: limit | warn | ignore; matching is case-insensitive).
# resume = false disables native resume when switching back to this agent.
# Fork (⑂ in an agent's menu): fork_args starts a fork of conversation {id} from the
#   command line ({uuid} = its new id); fork_command is typed into the CLI once it
#   resumed the conversation, for a CLI that forks only from inside; with neither,
#   a fork is a new conversation started with i-mux's summary of the first.

[agents.claude]
bin                      = ""
args                     = []
new_args                 = ["--session-id", "{uuid}", "{prompt}"]
resume_args              = ["--resume", "{id}", "{prompt}"]
fork_args                = ["--resume", "{id}", "--fork-session", "--session-id", "{uuid}"]
fork_command             = ""
home                     = ""   # "" = $CLAUDE_CONFIG_DIR or ~/.claude
resume                   = true
patterns                 = []
replace_default_patterns = false
install                  = ""   # "" = i-mux's command (the popup for a missing agent runs it)

# Antigravity CLI (agy): Google's successor to Gemini CLI for personal Google
# accounts. Its conversations are read from brain/<id>/ under home.
[agents.antigravity]
bin                      = ""   # "" = agy on PATH
args                     = []
new_args                 = ["-i", "{prompt}"]
resume_args              = ["--conversation", "{id}", "-i", "{prompt}"]
fork_args                = []   # no fork of its own: a summary
fork_command             = ""
home                     = ""   # "" = ~/.gemini/antigravity-cli
resume                   = true
patterns                 = []
replace_default_patterns = false
install                  = ""   # "" = i-mux's command (the popup for a missing agent runs it)

[agents.copilot]
bin                      = ""
args                     = []
new_args                 = ["-i", "{prompt}"]
resume_args              = ["--resume", "{id}"]
fork_args                = []
fork_command             = "/fork"   # Copilot forks only from inside
home                     = ""   # "" = $COPILOT_HOME or ~/.copilot
resume                   = true
patterns                 = []
replace_default_patterns = false
install                  = ""   # "" = i-mux's command (the popup for a missing agent runs it)

[agents.codex]
bin                      = ""
args                     = []
new_args                 = ["{prompt}"]
resume_args              = ["resume", "{id}", "{prompt}"]
fork_args                = ["fork", "{id}"]
fork_command             = ""
home                     = ""   # "" = $CODEX_HOME or ~/.codex
resume                   = true
patterns                 = []
replace_default_patterns = false
install                  = ""   # "" = i-mux's command (the popup for a missing agent runs it)

# OpenCode: works with any model endpoint you configure in OpenCode itself
# (OpenAI-compatible APIs, Anthropic, Ollama, NVIDIA, Groq ...).
[agents.opencode]
bin                      = ""
args                     = []
new_args                 = ["--session", "ses_imux{uuid}", "--prompt", "{prompt}"]
resume_args              = ["--session", "{id}", "--prompt", "{prompt}"]
fork_args                = []   # its fork is only in mini, run and its server: a summary
fork_command             = ""
home                     = ""   # "" = $XDG_DATA_HOME/opencode or ~/.local/share/opencode
resume                   = true
patterns                 = []
replace_default_patterns = false
install                  = ""   # "" = i-mux's command (the popup for a missing agent runs it)
```
