# i-mux: Architecture

> Status: implemented (M0–M8); the open questions in §20 are being closed by manual checks. Last updated 2026-11-06.
> Companion document: [TASKS.md](TASKS.md) (milestones and task plan).
> Naming: the product is i-mux; its command, config directory and environment prefix are `imux`, `~/.imux` and `IMUX_`.

---

## 1. Overview

i-mux is a very lightweight terminal workspace for AI coding CLIs, on its own engine (i-mux-core):
**Claude Code**, **Gemini CLI**, **GitHub Copilot CLI** and, as a bonus, **OpenAI Codex CLI**.

Core user story:

> "I'm working in Claude Code, I hit my usage limit, and I want to continue the SAME
> conversation in Gemini CLI or Copilot CLI in the same terminal pane, with one keystroke
> and without re-explaining anything."

**Hard requirement: switching happens directly in the UI.**

- The user switches a pane's conversation to another agent with **one click** on the agent bar,
  or with one keystroke. The menu works with both mouse and keyboard (§9.3).
- The user can also browse earlier conversations of any agent and continue one of them from a
  picker. No command typing is needed for any of this.
- The CLI commands exist too, but the UI is the primary interface.

i-mux is a single static Go binary. All terminal work (PTYs, rendering, scrollback, keys) is
done by the engine, i-mux-core, on a dedicated socket. i-mux only:

1. starts and arranges agent CLIs in the engine's panes,
2. reads the agents' on-disk session files when a switch happens and condenses them into a
   markdown **handoff document**,
3. relaunches the pane with another agent, passing the handoff as its initial prompt,
4. runs a tiny watcher that looks at the bottom of agent panes for usage-limit messages,
5. offers a small command set that lets agents talk to each other through the engine.

### Features

| ID | Feature | Summary |
|----|---------|---------|
| F1 | Context handoff | **From the UI:** click an agent in the agent bar, or pick it in the menu (`Ctrl+\`, `prefix a`, right-click on a pane border). **Automatic:** when a limit is detected (modes `ask` / `auto` / `off`, default `ask`). |
| F2 | Limits visibility | Per-agent OK / limited (with reset time) shown in the agent bar, plus an `imux limits` panel. |
| F3 | Multi-pane workspace | Several agents side by side, each pane labeled with its agent. |
| F4 | Agent-to-agent bus | Agents can list panes, read another pane, send it a message, and wait until it is idle. |
| F5 | Standalone handoff | `imux handoff --from claude --to gemini` in a plain terminal, or `--print` to output the document only. |
| F6 | Session picker | A menu listing recent conversations of all agents for this project. Pick one, then continue it natively or in another agent with context. |

## 2. Goals and non-goals

### Goals

- **One click or one keystroke in the UI** to continue a conversation in another agent, in the
  same pane. No commands need to be typed.
- **Lightness is a hard requirement.**
  - i-mux's own code is never in the keystroke or render path; the engine is.
  - The only long-running i-mux process is the watcher: under 15 MB RSS and about 0% CPU when idle.
  - i-mux adds no per-pane resident processes.
- **Zero runtime dependencies besides the engine,** i-mux-core, which ships with i-mux on every
  system (D85, D87). Users never need Go, Node or Python for i-mux itself.
- **Never touch the user's own multiplexer setup** (separate socket, generated config).
- **Robust against format changes.** Parsers degrade to partial output with warnings and never crash.
- **Privacy by default.** Everything stays local. Handoff files are 0600. Nothing is logged from screens or transcripts.

### Non-goals

- **A terminal multiplexer inside i-mux's own code.** The engine, i-mux-core (its own repository),
  does all PTY and rendering work.
- **Calling model APIs directly**, or reusing CLI subscription OAuth tokens to call models.
  That is against provider terms; we only orchestrate the official CLIs.
- **Converting a session into another CLI's native session format.**
  - Tool schemas differ between CLIs.
  - Claude's thinking blocks are signed and cannot be given to other models.
  - We inject a condensed markdown handoff instead: lossy, but robust.
- **Reading provider usage endpoints** in v1 (no undocumented APIs). This may become an opt-in module later.
- **Native Windows on a ported multiplexer (psmux).** The psmux port came in v0.49 and went in
  v0.50 (D60). Native Windows returns on i-mux-core (D85, M90), which owns the platform layer.

## 3. Key decisions

| # | Decision | Rationale |
|---|----------|-----------|
| D1 | **Go + tmux, one static binary** (`CGO_ENABLED=0`) | Small idle footprint, trivial cross-compilation, same proven architecture as claude-squad and agent-deck. Writing our own multiplexer is avoided. |
| D2 | **Dedicated socket `tmux -L imux`** with a generated `~/.imux/tmux.conf` | Isolation from the user's tmux. The user's own overrides go in `~/.imux/tmux.local.conf`, which is sourced last. |
| D3 | **Handoff = condensed markdown passed as the target CLI's initial prompt** | Works with every CLI that accepts an initial prompt. No dependency on internal session formats of the *target*. |
| D4 | **Returning to an agent that already has a native session in this pane resumes it natively** (`claude --resume <id> "<delta>"`), plus a *delta* handoff | Full fidelity on the way back; only what happened elsewhere is summarized. |
| D5 | **Limit detection by polling the screen** (every ~2.5 s, the last 25 non-blank lines of the visible screen, agent panes only) | Agents redraw spinners constantly, so streaming output (`pipe-pane`) would cost CPU around the clock. |
| D6 | **One `tmux` exec per tick, batched** (`cmd1 \; cmd2 \; …`), and **skip unchanged screens by hash** | Keeps the watcher's CPU near zero regardless of pane count. A control-mode client (`tmux -C`) is a later optimization, used only if measurements require it (§17). |
| D7 | **The watcher sleeps when no client is attached and exits when the i-mux tmux server is gone** | No work when nobody can see a prompt anyway. A `client-attached` hook wakes it. |
| D8 | **Session files are parsed only at switch time**, reading a bounded head and tail window | Long Claude sessions are tens of MB (the largest local file is about 64 MB). |
| D9 | **Agents are launched through `imux __exec <spec-file>`**, which replaces itself (`execve`) with the agent | No shell quoting at all (tmux runs multi-argument commands without `sh -c`, verified in the tmux 3.8 man page). No tmux command-size limit, because the prompt lives in a 0600 file. Correct `PATH` for nvm-installed CLIs. Zero resident cost. This replaces the brief's `exec <bin> "$(cat file)"` idea. |
| D10 | **Pane lifecycle via `remain-on-exit on` + a `pane-died` hook** instead of a wrapper shell or supervisor | Fallback when a resume fails fast, and a drop back to a shell when an agent exits. No process stays resident per pane. |
| D11 | **Pre-assign Claude session IDs** with `claude --session-id <uuid>` (verified in 1.0.110 `--help`) | Deterministic mapping from pane to session file for Claude, the most common source. Other agents use time + cwd discovery. |
| D12 | **Config in TOML** (`~/.imux/config.toml`); machine state in JSON (`state.json`) | Regex patterns are hand-edited: TOML literal strings (`'…'`) need no backslash escaping, while JSON would need `"\\d"`. TOML also allows comments (self-documenting defaults) and is familiar from Codex's `config.toml`. Cost: one small pure-Go dependency, `github.com/BurntSushi/toml`. |
| D13 | **Dependencies: stdlib + BurntSushi/toml only.** No CLI framework, no YAML library, no SQLite driver | Small binary and less supply-chain surface. `workspace.yaml` (Copilot) needs only top-level scalars, so a 30-line reader suffices. SQLite is avoided (see Q5). |
| D14 | **All UI strings in one catalog** (`internal/i18n`), English first | The primary user is Turkish; a `tr` catalog can be added without touching call sites. The handoff preamble is model-facing and always English. |
| D15 | **Distribution:** GoReleaser (darwin/linux × arm64/amd64), `install.sh` (installs tmux if missing), Homebrew tap with `depends_on "tmux"` | Users never need Go. |
| D16 | **The UI is built only from tmux-native elements:** a clickable second status line (`status-format[1]` with `#[range=user\|…]` regions), `display-menu` (mouse and keyboard), `display-popup` and pane border labels. No TUI framework. | tmux draws everything and handles mouse and keys, so nothing of ours stays resident and the lightness budget holds. tmux 3.8 supports `range=user\|X` (verified in its man page): a click fires the `MouseDown1Status` binding with `X` in `#{mouse_status_range}`. |
| D17 | **The primary UI is a sidebar pane on the left of each window** (added 2026-11-07, at the user's request, after the bottom agent bar): a small `imux __sidebar` process drawing with ANSI escapes and reading keys and SGR mouse events, no TUI library. The agent bar stays as an option (`tmux.agent_bar`). | A sidebar can show what a status line cannot: every pane's agent and state, the switch targets, split buttons and help, all clickable. A familiar agent-workspace layout, built on tmux. Cost: one resident process per window (~6 MB, no CPU while idle: it sleeps until a tmux hook or the watcher signals it). |
| D18 | **The handoff stays in its file; the agent gets a two-line message pointing to it** (added 2026-11-07, v0.6): `[i-mux handoff · A → B · time]`, one sentence in the user's language and the file's path. The agent reads the file with its own tools; `--add-dir` lets Claude, Copilot and Antigravity read `~/.imux/handoffs` without asking. `handoff.deliver = "inline"` keeps the old behavior. | The user saw the whole 30 000-character document as their own first message: a wall of text in the pane. The file is 0600, so the document also leaves argv (no process-list exposure, no argv size limit). Cost: one file read by the agent. Chained handoffs follow the path back to the file. |
| D19 | **The sidebar is a full agent workspace UI** (added 2026-11-07, v0.7, at the user's request; our extra is moving a chat to another CLI): Projects (letter avatar, branch, roll-up status) above Agents grouped by project (icon, name, time since the state changed, status), and a "Continue this chat in" block for the switch. States: **Needs you** (the agent asks something), **Done** (finished while you looked elsewhere), working (spinner), idle (ring). | The sidebar answers "what needs me?" at a glance, and adds what other agent workspaces lack: moving the chat. imux keeps reading the screen it already captures: a question on a still screen is "Needs you", a working → idle change the user has not looked at is "Done". |
| D20 | **Tabs: a project holds tabs, a tab holds panes** (added 2026-11-07, v0.8, at the user's request). A tab is a tmux window; a tab bar at the top (the status line, `status-position top`) shows each tab's number, name and most urgent state, and a **+** that asks which agent the new tab starts with. | One project, several tasks: each task gets its own tab with its own agents and sidebar, instead of one crowded window. tmux windows already are tabs; only the bar and the naming are new. |
| D21 | **Long-running imux processes restart themselves after an upgrade** (v0.8): the watcher and each sidebar compare the imux binary's size and mtime with the ones they started from and `exec` the new binary when it changed; the restarted watcher rewrites the tmux config. | The user saw an old version keep running after the one-line install ("0.5.0 shows up out of nowhere"): the daemon and the sidebars of sessions started earlier never restarted. |
| D22 | **Folders are picked, not typed** (added 2026-11-07, v0.9): "open a project" shows a popup that filters as you type: recent projects first, then git repositories found under the home folder; a query starting with `/` or `~` browses folders, Tab completes. `imux` run in the home folder opens the same picker instead of making the home folder a project. | The user could not find paths in tmux's command prompt (Tab completes tmux commands there, not folders). Most projects are git repositories under the home folder, and most opens are of a recent one. |
| D23 | **Projects and tabs close from the UI** (v0.9): a click on the current project (or a right-click on any) opens its menu with Close; the current tab has a **×**; both ask first. Closing the project the client shows moves the client to another project first. | Sessions outlive the terminal, so projects piled up in the sidebar ("why does i-mux show up on its own?") with no visible way to close them. The agents' own session files stay, so a closed conversation can be continued from History. |
| D24 | **Projects reopen as they were** (added 2026-11-07, v0.10, at the user's request: "like VS Code, save what was open when I closed it"): the watcher snapshots every open project (tabs, names, layouts, each pane's agent, name and conversation) to `~/.imux/workspace.json`; closing a project snapshots it too. Opening a folder with a snapshot recreates its tabs and panes, each agent resuming its conversation natively. The picker shows **Recent** (with tabs, agents and age) above the other folders, and **Restore last session** after the tmux server went away (a reboot). | tmux sessions die with the machine and with Close, and the user had to rebuild tabs and find conversations again. The trail already records each run (agent, start, session id), so a snapshot is a list of trail entries; native resume (§8.6) brings each conversation back without a handoff. |
| D25 | **Plan percentages come from the CLIs themselves** (added 2026-11-07, v0.13): Claude Code gives its status-line command `rate_limits.five_hour` / `seven_day` (`used_percentage`, `resets_at`; Pro/Max, after the first reply), so imux starts Claude with `--settings=~/.imux/claude-settings.json` whose `statusLine` is `imux __statusline claude`: it records the numbers in `~/.imux/usage/claude.json` and prints the user's own status line (from their settings, highest precedence first) or a short usage line. Codex already writes `rate_limits` in its rollouts. Copilot writes `quotaSnapshots.premium_interactions` (entitlement, used requests, remaining %, reset date) in every `model.model_call_success` event of its session files (v0.14: read from there). Antigravity keeps its quota inside its local language server, behind a CSRF token of the running agy process; imux does not read it, so the panel shows only limits seen on screen for it. | The user found the limits panel unreadable and asked for percentages per window. No credentials are read and no request is sent: the numbers are the ones each CLI already has. The user's settings files are never written. |
| D26 | **The sidebar gets an activity bar like an editor's** (added 2026-11-08, v0.15, at the user's request): a 3-column rail of view icons (Agents, Explorer, Search, Source Control; Limits and Help at the bottom). Explorer is the project's file tree; Search and diffs open in wide popups; a diff shows the whole file with the changes highlighted, side by side when wide. | The user wanted the editor's way of looking at a project (files, search, changes) next to the agents, without leaving the terminal. A narrow sidebar is enough to choose; reading happens in popups that use the whole window. |
| D27 | **The sidebar's source control works like an editor's** (added 2026-11-08, v0.16): staged and unstaged changes, per-file stage / unstage / discard, stage / unstage / discard all, commit (a prompt; with nothing staged it stages everything first), push / pull / sync with ahead and behind counts, branch checkout and creation, and the recent history. Git runs in the project folder; discards ask first; network commands run in a popup so their output and any password prompt show. Files open in an editor (micro, $VISUAL/$EDITOR, nano, vim with the mouse on) or VS Code. | The user asked for the editor's source control "with every feature", and to edit files, not only read them. imux stays a thin layer over git and the user's editor: no git library, no editor of its own. |
| D28 | **OpenCode is the fifth agent** (added 2026-11-08, v0.18, at the user's request; taken out in v0.19, back in v0.20: its `/connect` adds an NVIDIA or Groq key without an account): an open-source coding CLI that works with any model endpoint (OpenAI-compatible APIs, Anthropic, Ollama, NVIDIA's and Groq's free tiers ...). imux supports it like the others: launch with a session id imux chooses, native resume, sessions read for handoffs, the picker and limits. | The user wants to code with free or self-hosted endpoints too. Writing an agent of our own would be a separate project (§17 Q32); OpenCode already does it well, so the cheap path is to support it. |
| D29 | **Commit messages are written by the user's own agents, run once without a UI** (added 2026-11-08, v0.23, at the user's request): the ✨ button in Source Control sends the changes to the agent of the pane the sidebar follows (or `git.commit_agent`) in its print mode and offers the reply; it never commits by itself. **Removed in v0.55 (D65).** | Like the editor's "generate commit message", without an API or key of imux's own: the user's plans and keys (Claude, Codex, Copilot, Antigravity, or OpenCode with a free NVIDIA / Groq key) already pay for it. |
| D31 | **The sidebar draws backgrounds for hover and selection, and asks for every mouse motion** (added 2026-11-08, v0.30, at the user's request): a row or button under the pointer gets a background, the selected explorer row another; explorer menus follow the editor's. | The user could not tell which row the pointer or a menu was on. The "foreground colors only" rule (any theme keeps its background) gives way where the editor itself uses backgrounds; the sidebar's text colors already assume a dark theme. Motion reports cost a redraw only when the item under the pointer changes. |
| D30 | **AI completion in the editor is Neovim with GitHub's copilot.vim, in a profile i-mux manages** (added 2026-11-08, v0.25, at the user's request): when Settings turns it on, file edits open `nvim` with `NVIM_APPNAME=imux-nvim`; i-mux writes that profile's `init.lua` (mouse, Ctrl+S / Ctrl+Q, Tab accepts) and keeps copilot.vim in it. | Inline suggestions are an editor feature, and i-mux edits in an external terminal editor. Neovim with the official plugin gives the editor's Copilot suggestions with the user's Copilot plan; micro has no such plugin; our own editor would be a project of its own. A separate profile leaves the user's own Neovim setup untouched. |
| D32 | **Project skills live in `.agents/skills/`, are linked into `.claude/skills/` for Claude Code, and are written by the active agent** (added 2026-11-09, v0.36, at the user's request): a **🧩 Skills** view on the activity rail lists the project's `<name>/SKILL.md` skills across every CLI's folder, shows which of the five agents see each one (`✻▲◉◎▣`) and any front-matter problem (`⚠`), links `.agents/skills/` into `.claude/skills/` so one skill works in all five CLIs, and has **✨ Write with Agent…** to send a structured skill-authoring prompt to the active agent pane (since v0.37, D33: one **✨ New skill…** button and dialog). | Antigravity, Codex, Copilot CLI and OpenCode read `.agents/skills/`, while Claude Code, Copilot CLI and OpenCode read `.claude/skills/`: keeping the canonical folder in `.agents/skills/` with a relative symlink in `.claude/skills/` covers all five CLIs without copies drifting apart. Letting the active agent write or improve a skill uses its full repo access and requires no separate LLM client. |
| D33 | **A skill is written by an agent the user picks, in a new pane that starts with i-mux's skill-writing guide** (added 2026-11-10, v0.37, at the user's request): the Skills view has one **✨ New skill…** button; it opens a dialog (a popup) that asks who writes the skill (an agent in a new pane, the agent of the current pane, or the user from a blank `SKILL.md`), then what it should do (or the template's name) in a real text box. The chosen agent starts beside the current pane with the guide and the description as its first message; with nothing described, the guide tells it to ask first. | The user found two buttons (✨ and ➕) and tmux's one-line prompt in the status line ("a tiny thing at the top") poor for writing a skill: the description is a paragraph, and the user wants to choose the agent rather than always disturb the active one. A new pane keeps the current conversation clean; the agent's own input takes over from there. |
| D34 | **i-mux installs the Nerd Font its icons need, where the terminal draws text, and sets the terminals it knows to it** (added 2026-11-10, v0.38, at the user's request): `imux font install` (Settings, and the installer, offer it) downloads Nerd Fonts' JetBrainsMono (a pinned release, checked against its SHA-256), installs four styles for the user alone (no administrator rights), sets Windows Terminal's and VS Code's terminal font to it with a backup of their settings, and switches the icons to `nerd`. Under WSL all of this happens on the Windows side. | On a new PC the icons stayed emoji (or "?" boxes when set to `nerd`): no Nerd Font comes with Windows, i-mux only told macOS users to `brew install` one, and under WSL the font must be in Windows (the terminal draws the text there), not in Linux. Changing one value in the terminals' settings, comments and all kept, is what a user would do by hand; the backup undoes it. |
| D35 | **The explorer marks files by type, as the editor does** (added 2026-11-10, v0.39, at the user's request): each entry has an icon of its kind, folders open and closed, and indent guides mark the levels. With the editor's icons (`nerd`) they are the Nerd Font glyphs of the editor's default file icon theme (Seti) in its colors; with `emoji` an emoji per kind. | The user found the Files view plain: names alone are slow to scan. The editor's own icons, now that i-mux installs their font (D34), make it look like the explorer users know; the emoji keep it readable without the font. |
| D36 | **A click in the sidebar acts at once, and tmux's double and triple click no longer select a sidebar** (added 2026-11-10, v0.39.1, at the user's request): a click that leaves the sidebar under the pointer and opens nothing over it (a view on the rail, a folder, a section's fold, an agent of the window) runs at once; one that opens a menu, popup or prompt, or shows another window or project, still waits 350 ms. i-mux binds `DoubleClick1Pane` and `TripleClick1Pane` to tmux's own commands, except over a sidebar, where they only pass the click on. | The user found moving between panels slow ("about a second"). Every click waited 350 ms for tmux's double-click time: tmux's own double click, 300 ms after the second press, selects the pane under the pointer, and took the focus back from the agent pane a click had just focused. Without that selection only what a double click's second press (or the button's release) would land on needs the wait: a menu, a popup, another window. |
| D37 | **i-mux turns on synchronized output (DECSET 2026) for every terminal** (added 2026-11-10, v0.39.1, at the user's request): `terminal-overrides` gets `Sync=\E[?2026%?%p1%{1}%-%tl%eh%;`, the form tmux 3.4+ uses for the terminals it knows. tmux then sends an update of a pane in the background, with the cursor's way back to the active pane, as one synchronized update. | The user saw the text cursor in the sidebar now and then: tmux draws a change in a pane that is not active (the sidebar's spinner while agents work, its hover) by moving the cursor there and back, and Windows Terminal could show a frame in between. tmux 3.2 and 3.3 know only an older form of the sequence and turn it on for no terminal. Windows Terminal 1.24 supports 2026 (as do iTerm2, kitty, WezTerm, foot, Alacritty and Ghostty); a terminal without it ignores the sequence. |
| D38 | **"Working" means the agent works: the user typing, a resize and a restarted watcher do not count** (added 2026-11-10, v0.40, at the user's request): a pane is working while its agent's screen changes, except when only its input line and what is below it changed (the user typing; the agents' progress lines are above the input), when a quiet pane was resized (the panel opened or closed) or redraws right after it, and when the watcher meets the pane (a restarted watcher takes the last one's times from `activity.json`). The AGENTS title counts the agents at work. | The user saw the spinner turn at a project whose agent did nothing. Any screen change counted as work: every key typed into an agent, every resize, and every restart of the watcher (each install or Settings change), which then also marked every agent "Done". The count answers "how many are still working?" without reading every row. |
| D39 | **Every sidebar click acts at once; only a tmux menu (before tmux 3.5) and the command prompt wait** (added 2026-11-10, v0.40, at the user's request): a project, an agent in another tab or project, "Continue this chat in", a file and every popup now act on the press. tmux passes a double click's second and third press to a sidebar only when the first press went to that same pane (`MouseDown1Pane` notes the pane in `@imux_press`), and i-mux's popups ignore clicks in their first 400 ms. A sidebar a client shows gathers every 3 s, with its own project's git status at most 2 s old. | The user still found switching on the left slow after v0.39.1: a project took 350 ms (8 projects open: ~354 ms, almost all of it the wait), against ~30 ms for a view. The wait only kept a double click's second press from acting where the first one led; tmux can tell that itself. Freshness: the watcher's false "working" changes (D38) used to make sidebars redraw now and then; without them a file written outside an agent showed after up to 15 s. |
| D40 | **The "+" of Agents asks which agent, then where it opens** (added 2026-11-10, v0.41, at the user's request): after the agent (or Terminal), a second menu: Right, Left, Down, Up (a new pane beside the target pane; `split-window -b` for left and up) or a new tab. `prefix v` / `prefix -` keep their fixed direction; the project's "No agents" pane still takes the agent in its place. | The user wants to choose the place instead of i-mux picking right or down from the pane's shape, and to open an agent in a new tab from the same button. |
| D41 | **An agent that is not installed opens a small popup that installs it** (added 2026-11-10, v0.41, at the user's request): a click on it in "Continue this chat in" or the agent bar shows what it is, the command that installs it and **Install now** / **Close**. Install now runs the command in the popup (its output visible), checks the agent is found, then Enter continues the chat in it. When the command needs a program that is missing (npm without Node.js, curl), the popup says how to get it instead. `[agents.<id>] install` replaces i-mux's command. | The user found the one-line hint in the status line easy to miss and unclear; a popup at the click explains and does the step. Running the vendor's own install command (npm, or its install script) is what the user would type. |
| D42 | **Everything that scrolls shows a scroll bar, and the viewers are i-mux's own pager** (added 2026-11-10, v0.42, at the user's request): a one-column bar at the right edge (a dark `│` track, a lighter `┃` thumb sized to the part shown) in the sidebar's lists (Explorer, Source Control, Skills), search, Go to File, the folder picker, and the diff, file, commit and limits viewers; a click on it scrolls there. The viewers, `less` before, are `internal/pager`: less's keys (↑↓ j k, PgUp PgDn space b, g G, ←→, / n N, q), the wheel, a click or drag on the bar, `v` to edit a file. The search popup draws files with their icons, folder and a count, the matches in color, and starts folded when more than 5 files match; a button folds or unfolds all. | The user could not tell where they were in a long diff or search, and found the search plain ("colorless", every file open, no visible way to fold them). `less` cannot draw a bar; a pager of our own costs ~300 lines and keeps the keys. The bar is thin and dark so it does not fight the text. |
| D43 | **History searches the conversations' text** (added 2026-11-10, v0.43, at the user's request): History's last item, **🔍 Search their text…** (`/`), opens a popup with every conversation of the folder (pinned first, then the newest; 300 at most) and, as you type, the ones whose messages (or name, or first request) have the text, each with its count and up to three of its messages, the match marked. Enter opens the conversation's menu (resume, continue in another agent, ...). | The user wants to find a conversation by something said in it, not only by its first request. A conversation's file is read whole only when it can hold the text (a byte search first), so a search over a few hundred conversations takes a moment, shown as it goes. |
| D44 | **Replaced by D47 (v0.45).** **Web pages open in a pane, in a browser that draws in the terminal, installed only when wanted** (added 2026-11-10, v0.44, at the user's request): i-mux shows a web page (an HTML file of the project, or a URL such as `http://localhost:3000`) in a pane beside the agent, with Carbonyl (Chromium drawing in the terminal; a 74 MB download, about 170 MB on disk), which Settings installs into `~/.imux/tools` when asked and can remove. It is on by default (`[web] enabled`) and Settings turns it off. A click on an HTML file in the explorer opens its preview; until the browser is installed, a small popup offers to install it, to open the page in the system's browser, or to edit the file. | The user wants to see web pages without leaving i-mux, also over SSH and a VS Code tunnel, where the system's browser runs on another machine; a terminal browser works wherever the terminal does. Nothing is downloaded until the user asks: it is big and many never need it. Carbonyl draws real pages (CSS, JavaScript, images) where w3m or lynx show text only; `[web] browser` runs another program for those who prefer one. |
| D45 | **Files open in micro, which i-mux gets when asked, and the editor shows where you are in the file** (added 2026-11-11, v0.45, at the user's request): when no editor is chosen (`editor`, `$VISUAL`, `$EDITOR`) and micro is not installed, the first file opened asks once: **Get micro** (micro 2.0.15, a 5 MB download, its SHA-256 pinned, into `~/.imux/tools`) or **Use nano**; Settings → **Get the micro editor…** asks again. micro runs with its scroll bar (`-scrollbar true`), nano 5.0+ with its position indicator and the mouse (`--indicator --mouse`). | The user opened a file, got nano, and read in the README that micro has to be installed by hand. i-mux recommends micro, so it brings it, as it brings the Nerd Font: micro works like the editors people know (mouse, Ctrl+S, Ctrl+Q, Ctrl+C / Ctrl+V), and its release is one static program (no package manager, no sudo). It is a program from the network, so it is asked for once (Enter takes it). |
| D46 | **The rail's Agents icon shows how many agents are working** (added 2026-11-11, v0.45, at the user's request): a number on a blue background right of the icon, as an editor's activity bar shows a badge: the agents working now in every project (the AGENTS header's count, D38), `9+` above nine, nothing when none works. | The count is wanted where it is always in sight: the AGENTS header is hidden when the panel shows another view or is closed, the rail is not. |
| D47 | **Web pages open in the browser, served by i-mux with live reload, not in a browser drawn in the terminal** (added 2026-11-11, v0.45, at the user's request; replaces D44): a click on an HTML file serves its project on `http://localhost:<port>` (a small server in i-mux, one per project, for this machine only) and opens the page in a window of its own (the app window of Chrome or Edge: no tabs, no address bar; under WSL, Windows' browser) or in a tab of the default browser (Settings). The page reloads itself when a file it uses changes; another click shows the new page in that window. Nothing is downloaded. | Carbonyl drew pages with half-block cells: blurry text, blocky charts, its own bar on top (the user: "beyond terrible"). A terminal cannot draw a page as a browser does, and the browser is there anyway; a window of its own next to the terminal is the preview pane. Over HTTP a page also loads what `file://` blocks (a report's JSON next to it), and live reload shows what an agent rewrites as it happens. From VS Code (also over a tunnel) the page opens on the machine VS Code runs on. |
| D48 | **A button leaves i-mux: back to the terminal, or quit with every agent** (added 2026-11-11, v0.46, at the user's request): the tab bar ends on the right with **⏻ Exit**; its menu has **Back to the terminal** (this client detaches: the agents keep running, `imux` brings them back) and **Quit i-mux…** (after a confirm: the open projects are recorded, every agent stops, the tmux server ends; the next `imux` offers them back). `imux quit` does the same from a shell. | The user did not know how to leave i-mux for the shell. tmux's ways (`prefix d`, closing the terminal) are invisible and keep the agents running without saying so; a button with both choices says what each one does. |
| D49 | **`imux` asks which project to open, unless it starts in one that is open** (added 2026-11-11, v0.46, at the user's request; extends D22): outside tmux and without arguments, `imux` in the folder of an open project attaches to it; anywhere else, when projects are open or the last session can be restored, it shows the project picker with **↺ Restore last session** first (when there is one), then **this folder**, then the open and recent projects. With nothing open and nothing to restore it opens its folder as before (the home folder: the picker). | The user's workspace stopped coming back: the picker that offers it showed only in the home folder, so `imux` started elsewhere made a new project without a word, and the last session was offered only from home. |
| D50 | **A setting opens a menu of its values; the editor is one of them** (added 2026-11-11, v0.46, at the user's request): a click on a Settings row (or Enter on it, or its letter) opens a small menu of its values with `●` on the current one; choosing one saves it and opens Settings again. Nothing cycles any more. **Editor** lists Auto (micro, `$VISUAL`, `$EDITOR`, nano), micro (got when missing, D45), nano, Neovim, and Neovim + Copilot, which is AI completion (D30) and replaces its row. | Cycling hid the other values and made the user step through them; a list shows them all, as the commit agent's menu already did. The user wants to pick the editor among the ones i-mux knows, not only to turn AI completion on. |
| D51 | **A click on an HTML file asks how to open it** (added 2026-11-11, v0.46, at the user's request; changes D47): a menu at the click offers **Open in browser**, **Open in a new tab**, **Edit** and **View** (v0.47: shorter, without the 🌐); Settings has no row for it any more (`[web] enabled = false` makes the click edit at once). | The user wants to choose each time (the page to look at, or its source to fix) rather than once in Settings. |
| D52 | **The tab bar starts where the terminal does** (superseded in v0.91 by D145, back in v0.91.1 with D147, where the panel takes the rows over its blank) (added 2026-11-11, v0.46, at the user's request): the tabs begin above the agent's pane, past the sidebar, wherever the panel's edge is: dragged, closed to the rail, hidden (`prefix b`), or a pane zoomed (then at the left edge). Only tmux formats do it, so nothing has to keep it in step. | Over the sidebar the tabs ran into the rail and the panel's title; above the terminal they sit over what they switch. |
| D53 | **After a click showed another project or tab, that client's presses on a sidebar are dropped for 0.5 s** (added 2026-11-11, v0.46.1, from a failing CI run; completes D39): the sidebar that switches the client sets `@imux_moved` to the client's name in the same tmux call, with `run-shell -b -C -d 0.5` clearing it; `MouseDown1Pane` drops a press on a sidebar while it names that client. | tmux 3.7 reports a press in another pane as a new press (`MouseDown1Pane`), not as the second press of a double click (`SecondClick1Pane`), so D39's guard missed it there: a double click on project B went to B and back to A. Homebrew's tmux on macOS is 3.8; the macOS e2e job caught it. tmux has no clock in milliseconds to compare presses, so the sidebar marks the switch and tmux ends the mark. |
| D54 | **Menus take the mouse on every tmux: before 3.5 i-mux draws them in a popup** (added 2026-11-11, v0.47, at the user's request): on tmux 3.2 to 3.4 every menu i-mux opens (display-menu) is shown by `imux __menu-popup` in a popup the size of the menu, where the menu would be: its title, its items with their keys, separators. The item under the pointer lights up; a click or Enter chooses one, and so does its key; Esc, q and ✕ close it. The chosen command runs once the popup has closed, as display-menu runs it: its formats expanded for the menu's pane and client. tmux 3.5+ keeps its own menus (`-M -O`). | On tmux before 3.5 a menu that a mouse binding did not open takes no mouse: a click closed it without choosing anything, and the user had to use the keyboard. Every i-mux menu is opened by a program (the sidebar, a click handler), never by tmux's mouse bindings. A popup's program gets the mouse on every tmux. |
| D55 | **"Working" is what the agent says: Claude Code, Codex, Copilot and Antigravity work while they show their busy line** (added 2026-11-11, v0.47, at the user's request; refines D38): a screen change of these agents counts as work only while the screen's last 16 non-blank lines show what the agent shows while it works, and only then: `esc to interrupt` (Claude Code's and Codex's progress line, Antigravity's "Press esc to interrupt generation"), `ctrl+c interrupt` (Copilot's footer). Other agents (OpenCode, until v0.62.4: D78) keep D38's rule. | The spinner turned while the user moved through a list in the Copilot CLI (its screen changed above the input line too), not only after a prompt. Each of these CLIs shows how to interrupt it exactly while it works. |
| D56 | **No dots for uncommitted changes or for "Done"** (added 2026-11-11, v0.47, at the user's request): a project row shows its name and branch; the yellow dot (uncommitted changes) and the green dot (an agent finished while the user looked elsewhere) are gone from the sidebar and the tab bar, and a finished agent is idle (its notification still says it finished). Working, Needs you, limited and exited stay. | The user did not know what the dots meant. The rail's Git icon counts the changed files, and Source Control lists them. |
| D57 | **No Image button in the sidebar** (added 2026-11-11, v0.48, at the user's request): the row under "Continue this chat in" holds History alone; the 📎 Image button, which pasted the clipboard's image into the target agent, is gone. Ctrl+V and Alt+V in an agent's pane paste images as before (§9.3 "Pasting images"). | The user found it needless: copying and pasting an image already gives it to the agent, and Alt+V does where the terminal keeps Ctrl+V for itself. |
| D58 | **Source Control works like VS Code's, every action of it included** (added 2026-11-12, v0.49, at the user's request; extends D27): the view's title gets ⋯ (More Actions) with VS Code's menu and its submenus (View & Sort, Commit, Changes, Pull/Push, Branch, Remote, Stash, Tags, Worktrees) and its other items (Pull, Push, Clone, Checkout to, Fetch, Show Git Output); what to act on (a branch, tag, stash, remote, worktree) is chosen in a Quick Pick that filters as one types; names and messages are asked on the command prompt; the Commit button gets VS Code's dropdown and turns into Continue / Commit Merge while a rebase, merge, cherry-pick or revert is under way; conflicts get their own MERGE CHANGES section; files list as a list or a tree, sorted by name, path or status; a right-click on a file or a commit opens VS Code's menu for it; HISTORY is a graph with branch and tag labels and incoming / outgoing marks. | The user wanted the editor's source control with every feature of it. tmux menus do not cascade, so a submenu replaces its menu (‹ Back returns); tmux's own menus cannot show more rows than the window has, so long lists go to a Quick Pick. No ref, path or message from a repository goes into a shell or tmux command line: menus read what they act on from options, and the Quick Pick runs imux with an argv. |
| D59 | **CI's checks run here before a push: `make ci`** (added 2026-11-12, v0.49.1, at the user's request after v0.49.0's CI run failed on macOS and Windows; its Windows part went with the port, D60): one target runs what CI runs, as close as this machine can: golangci-lint and vet for the Linux and macOS builds, generated files, fixtures and shellcheck, the unit tests with the race detector, again with `TMPDIR` behind a symlink (macOS's `/var` is `/private/var`), the size gate and the e2e tests. Coding agents run it before every commit that will be pushed (`.agents/skills/check-before-push`). | The unit tests ran on Linux only, so a test comparing a temp path with git's (a symlink on macOS) passed here and failed in CI. macOS cannot run here, but its symlinked temp folder can be copied. |
| D60 | **No native Windows: the psmux port is removed** (added 2026-11-12, v0.50, at the user's request; undoes the port merged in #2, M62): i-mux runs on macOS and Linux, and on Windows in WSL. Gone: the psmux adapter and the `sysx`, `winx` and `pwshshim` packages, `install.ps1` and the PowerShell scripts, the Windows builds, release archives and CI jobs, `make test-windows`, the `key@windows` variants of messages, and `golang.org/x/sys` (D13 and D15 are as before the port). What came after the port stays, without its Windows parts: Source Control (D58) and `make ci` (D59). | The user decided i-mux need not run natively on Windows: WSL already runs it with tmux, while the port needed a psmux built from source (3.4.0 stops running i-mux's keys) and its own CI job and checks. Reverting the merge brings back the code the port had changed, as it was. |
| D61 | **A Scheduler view runs the project's own agents and skills, now or on a schedule** (added 2026-11-12, v0.51, at the user's request): a rail tab lists the project's agent definitions (`.claude/agents`, `.github/agents`, `.opencode/agent`, `.agents/agents`, and the personal ones in `~/.claude/agents` and `~/.copilot/agents`) and its skills; 🚀 opens one Run panel where the installed CLI, the model, the time (now, a preset, or one typed) and the access are chosen already, and Enter runs it. i-mux runs it headless with the CLI's own flags (`claude -p --agent`, `copilot -p --agent`, `agy -p`, `codex exec`, `opencode run`), streaming where the CLI can, in the project, while i-mux is open (the watcher); a run's output opens live (each tool call, the answer; `s` stops it); the view shows each one's last report, state and next run, and notifies when a run has news or fails. i-mux does not write agents. | The user wanted scheduled and batch agents without filling forms or writing prompts: the agent or skill already written says what to do, so the user only confirms when, which CLI and which model, in one place. A run that only printed at its end looked like it had not worked, hence the live output. The agent CLIs already run headless (✨ commit messages, D29), and the watcher already lives exactly as long as i-mux. |
| D62 | **The rail tab is named Jobs, and the separate Skills tab on the rail is gone** (added 2026-11-12, v0.52, at the user's request; refines D32 and D61): the ⏰ view on the activity rail is called **Jobs** (`İşler` in Turkish; title `JOBS` / `İŞLER`, key `5`), and the separate **🧩 Skills** icon on the rail is removed because Jobs already lists and triggers the project's skills alongside its agents. | "Schedule" sounded like a calendar timer only, while the view also triggers agents and skills on demand and runs them headless in batch mode. With skills already listed inside Jobs, a separate Skills tab on the rail duplicated them. |
| D63 | **The explorer's title has VS Code's buttons, and its ⋯ shows hidden files** (added 2026-11-13, v0.53, at the user's request): New File…, New Folder…, Refresh Explorer and Collapse Folders are buttons in the Files view's title, as in VS Code's explorer, with ⋯ (More Actions) after them; its menu holds Go to File… and **Show Hidden Files** (✓ while on; `[explorer] show_hidden`, off by default). The button under the pointer shows its label in the title. Go to File keeps its button only where the title has room; Search has none there (v0.53.1: the rail's 🔍 opens it). With hidden files shown, names starting with a dot (`.github`, `.gitlab-ci.yml`, `.vscode`, `.env`) show in the explorer, and search and Go to File look into hidden folders outside git repositories too; `.git`, `.svn`, `.hg`, `CVS`, `.DS_Store`, `Thumbs.db` and the explorer's skip list (`node_modules` …) never show. | The user wanted his projects' dot files in the explorer, and VS Code's title actions. Hidden stays the default, so a tree keeps its look until asked, and with the setting off nothing changes: search and Go to File keep finding what they found before (git's list has the dot files it tracks, such as `.github/…`). Six buttons and a title do not fit the default 43 columns everywhere, so VS Code's four and ⋯ come first and Go to File goes into ⋯ when there is no room, as VS Code's toolbars overflow; the rail already has Search, so the title does not repeat it (the user's request). The setting is saved as Settings saves its rows, so it survives restarts and every sidebar follows at once. |
| D64 | **The diff viewer marks the changes beside its scroll bar, as VS Code's diff editor does** (added 2026-11-13, v0.54, at the user's request): two lanes left of the pager's scroll bar map the whole file, red where lines were removed and green where lines were added (a line replaced has both); a click on a mark goes to that change, `]` and `[` go to the next and previous one, around the ends, and the bottom row says which ("change 2 of 5"). The whole file stays, as before (D26). | The user had to scroll through a whole file to find its changes; VS Code's diff editor shows where they are beside the scroll bar and goes there on a click. Two lanes, as VS Code's diff overview ruler has, say removed and added apart without a third color, and side by side a replaced line shows in both. |
| D65 | **The commit message is typed in a box above Commit, as in VS Code; the ✨ agent-written messages are gone** (added 2026-11-13, v0.55, at the user's request; undoes D29): the Git view has VS Code's message box between the branch row and the Commit button. A click (or Enter on it) puts the cursor in it; what is typed is the message (it wraps and grows to six rows); Enter commits, Ctrl+J or Alt+Enter starts a new line, Esc leaves it. Commit and the commit items of ▾ and ⋯ take its message; with none, the box asks for one (its hint names the command) instead of the command prompt. While it is written the message is kept per project in `~/.imux/commit/`, so every sidebar of the project shows it and a restart keeps it; a commit made with it removes it. ✨, `[git] commit_agent` and `commit_model` (ignored when an old config still has them), the Settings row "Commit messages by" and `internal/commitmsg` are removed. | The user found the prompt at the bottom of the screen awkward and asked for VS Code's box, where the message is written in place, and asked to remove the AI commit messages. A file, not a tmux option, holds the message: it reaches `imux __git commit` without going through a command line (D58), outlives the sidebar's restart on an upgrade, and is shared by a project's sidebars as VS Code shares a repository's input. |
| D66 | **Fixes from the codebase audit: skills are managed from Jobs, every Jobs row has ⋯, the keyboard scrolls the sidebar's lists, and a broken config does not stop the watcher** (added 2026-11-14, v0.56, at the user's request; refines D62): the Jobs view gets the Skills view's authoring back, **✨ New skill…** in its title (a right-click on its title or empty space offers New skill… and Blank SKILL.md…), a skill with a front-matter problem is marked `⚠` with the problem under its name, and a skill's ⋯ menu adds **Add to Agent**, **Improve with Agent**, **Share with all agents** (when it is not shared) and **Delete skill…**; ⋯ shows on every row, not only once an item has a schedule or ran; the removed Skills view's code goes. ↑/↓ (j/k, Tab) scroll the Explorer, Source Control and Jobs lists when the selection reaches the edge of what is shown, and the wheel stops at the end of a list. A `config.toml` saved with an error leaves the watcher running with the config it has (the error goes to `watch.log`). Every git path i-mux reads is UTF-8 and unquoted (`-z`, `core.quotePath=false`), and the diff viewer and search take no git lock. A restarted watcher notes the config file's time before it reads the config (2026-11-21): noted after, a change saved while it started was never seen, and it kept writing the older theme into tmux.conf. | After v0.52 removed the Skills tab, New skill, the validation marks and a skill's actions could not be reached any more; Jobs already lists the skills, so they belong there. An item without a schedule had no visible menu, only a right-click nobody knew of. The keyboard could only reach the rows on screen, and the wheel scrolled past the end so that scrolling back up did nothing at first. A typo saved in the config made the restarted watcher exit until the next imux command. Paths with non-ASCII letters (Turkish ones) showed `+0 -0` and lost their git colors because git quoted them. |
| D67 | **Panes are moved, resized and found from the keyboard, and the help is searchable** (added 2026-11-14, v0.57, at the user's request): `prefix H/J/K/L` swaps the active pane with its neighbor on that side (never with a sidebar, never around the window's edge; the focus stays on the pane that moved); `prefix r` enters a resize mode where `h j k l` or the arrows resize the active pane (Shift: 10 cells at a time) until `Esc`, `Enter` or any other key; `prefix ?` (and the sidebar's `?` and the rail's Help) open the keys as a Quick Pick: typing filters them, Enter runs the chosen one, and the keys shown are the ones the config binds. Optional root keys without the prefix (`tmux.direct_pane_keys`, off): `Ctrl+←↑→↓` move to the pane there, `Ctrl+Alt+←↑→↓` split that way after asking which agent. | Moving panes and finding a key took the mouse or tmux's own unlisted keys; the help was a fixed list that could not be searched nor run, and named keys the config may have changed. The keys without the prefix stay off by default: shells and agents' inputs use Ctrl+←/→ to jump words, and macOS uses Ctrl+arrows for its Spaces. |
| D68 | **Color themes, and light/dark following the terminal** (added 2026-11-14, v0.58, at the user's request): every color i-mux draws comes from one palette of named colors (`accent`, `panel_bg`, `sidebar_bg`, `active_row_bg`, `selection_bg`, `surface0`, `surface1`, `surface_dim`, `overlay0`, `overlay1`, `text`, `subtext0`, `mauve`, `green`, `yellow`, `red`, `blue`, `teal`, `peach`): the sidebar, the pager and diff viewer, the menus, Quick Picks and popups, and tmux's tab bar, borders, messages and popups. `[theme] name` picks one of 18 built-in themes (default `catppuccin`, Catppuccin Mocha; `terminal` uses the terminal's own ANSI colors), `[theme.custom]` overrides single colors, and `auto_switch` follows the terminal's light or dark background with `light_name` / `dark_name` (each a theme's light or dark sibling when unset), with `[theme.custom.light]` / `[theme.custom.dark]` on top. Settings has a Theme row (choosing one there turns `auto_switch` off) and a row for following the terminal. | i-mux's colors were fixed 256-color codes for a dark terminal: on a light one its gray text and dark bars were hard to read, and nothing could be changed. One palette with well-known themes, the terminal's own colors among them, keeps every part of the UI in step. |
| D69 | **Themes reviewed: i-mux's own look is the default again, and every theme reads on any terminal** (added 2026-11-14, v0.58.1, at the user's request; refines D68): a theme named `i-mux` is the look from before themes, exactly, and the default; the panes i-mux draws are on the theme's own background and text color, painted by the pane itself; built-in themes are adjusted until text, secondary text, hints and state colors keep their contrast on every background i-mux draws them on (WCAG AA for text); `terminal` draws what is quieter in bright black. | With the terminal's background showing through, a dark theme's near-white text was invisible on a light terminal, and a light theme's dark text on a dark one; some schemes' own colors (Tokyo Night Day's blue text, Solarized Light's and Kanagawa Lotus's faint selection) did not read on their own backgrounds; `terminal`'s gray hints vanished on a light terminal; and Catppuccin as the default changed everyone's look unasked. |
| D70 | **A theme colors the whole window, the agents' panes too** (added 2026-11-14, v0.58.2, at the user's request; refines D68 and D69): with a theme on its own colors every pane is on the theme's panel and text color and its programs get the theme's 16 colors, as a terminal theme does; the borders are on the same panel. Following the terminal's light or dark live takes tmux 3.6+'s hooks, as a pane's OSC 11 question is then answered with the theme's background. | With only the sidebar and the tab bar in the theme, a light theme on a dark terminal split the window in two: a light sidebar beside dark agents. |
| D71 | **Agents report their state through hooks** (added 2026-11-14, v0.59, at the user's request; the roadmap's "native agent hooks"): i-mux starts Claude Code with hooks (its `--settings` file, beside the status line) and Codex with a `notify` program (`-c notify=…`, unless the user's config has one), all running `imux __hook <agent>`, which writes the pane's `@imux_hook` (working, blocked, idle) and `@imux_hook_at`; the watcher takes it over its reading of the screen, which stays the fallback for every other agent and for what a hook does not say. Claude's hooks also tell the session it writes, so the pane's trail follows `/clear` and forks. The user's own settings files are not changed. `[hooks] enabled` (on) and a Settings row turn them off. | Reading the screen guessed: a redraw looked like work, a reworded prompt was missed, and "done" came a few seconds late. An agent that says what it does is exact. A terminal status escape (OSC 7501) cannot reach i-mux: tmux drops OSC sequences it does not know, so hooks call i-mux directly instead. After `/clear` the trail kept the session Claude was started with, and a handoff took the old conversation. |
| D72 | **An agent starts in a worktree of its own, listed under its project** (added 2026-11-14, v0.60, at the user's request; the roadmap's "worktree workspaces"): the place menu of a new agent (Agents' +) has **🌿 In a new worktree…**: a branch name, then `<project>.worktrees/<branch>` (a new branch from HEAD, or the branch when it exists) opens as a project with that agent in it. A project that is a linked worktree shows under its repository's project in PROJECTS, and its menu has **Diff against <base>**, **Merge into <base>…** and **Remove worktree…** (`imux worktree new|diff|merge|remove`). | Two agents in one folder edit the same files and run each other's half-done code; a worktree each keeps them apart, and the steps around it (make it, start the agent, see what it did, merge it, clean up) were spread over the Git menu or missing. |
| D73 | **Machines: other computers' projects and agents in the same sidebar, over SSH** (added 2026-11-15, v0.61, at the user's request; the roadmap's "multi-machine SSH workspaces"): a machine is a name and an SSH destination; the watcher asks each one's i-mux for its projects and agents' states over one multiplexed SSH connection, the sidebar lists them under the machine with its connection state, a click opens the remote project in a tab (its i-mux, attached over SSH), and its agents' questions and finished work are notified here. The user's own `ssh` and its configuration do the connecting; i-mux stores no password or key, never relaxes host-key checking, forwards nothing, and treats everything a machine sends as untrusted text. | Agents that run on a server keep working with the laptop closed and build faster, but their i-mux was a separate window to look at; an agent waiting on a question there went unnoticed. |
| D74 | **Machines get a view of their own on the rail: Remote, after Git** (added 2026-11-15, v0.62, at the user's request; refines D73): the activity rail is Agents · Files · Search · Git · **Remote** · Jobs. The Remote view is a plain tree, as VS Code's Remote Explorer: each machine with its state, its projects under it and their agents under them; **+** in the title adds a machine. Machines are no longer in PROJECTS and AGENTS, and Settings has no Machines… row. | Mixed into this computer's projects and agents, the machines were hard to make out; a view of their own, shaped as the editor's, needs no explaining. |
| D75 | **Every project open at the end comes back, with or without agents** (added 2026-11-16, v0.62.1, at the user's request; refines D24 and D49): **↺ Restore last session** brings back every project that was open when i-mux quit or its tmux server went away, not only those with agents. A project with no agent to start (only its "No agents" pane or terminals were open, or its agents are no longer installed) comes back as closing its last agent leaves a project: its session in its folder with the "No agents" pane and its sidebar (§9.3 "A project without agents"). Opening such a folder on its own (the picker's this folder or Recent, `imux open`) still starts the default agent, as for a new project (D22). Terminals are not recreated, as before. | The user found that after quitting i-mux and starting it again only the projects with agents came back, though Restore last session is meant to bring back every project that was open. The last session kept only projects with agents, a rule from v0.10, when closing a project's last agent closed the project; since v0.33 such a project stays open, so it belongs to the session like any other. The "No agents" pane is how the user left it and starts no agent they did not have. tmux cannot tell a terminal from an editor or an SSH session in a pane, so none of them is started again. |
| D76 | **Claude Code's busy line is also its spinner with the time it has worked** (added 2026-11-16, v0.62.2, at the user's request; refines D55): besides `esc to interrupt`, Claude Code is at work while the screen's last 16 non-blank lines show its spinner line: the word it shows, `…`, then the time it has worked in parentheses (`· Discombobulating… (30m 46s · ↓ 139.3k tokens · thinking with high effort)`). | Claude Code 2.1 no longer writes "esc to interrupt" on that line, so i-mux saw no busy line: 3 s after the prompt's hook (D71) a working Claude read idle, with no spinner and not counted among the working agents, while Copilot's spinner turned. The time in parentheses is on that line exactly while Claude works, as the hint was. |
| D77 | **A theme colors the terminal's own background too** (added 2026-11-16, v0.62.3, at the user's request; refines D70): with a theme on its own colors whose light or dark does not follow the terminal, the terminal's background (OSC 11) is the theme's panel while i-mux shows in it, so the terminal's padding and the strip left over beside the last whole cells are in the theme instead of the terminal's own color; when the client leaves (detach, suspend, quit) the terminal gets its own background back (OSC 111). tmux sends both with the focus-event strings it writes when a client starts and stops (`terminal-overrides`), and a theme change writes them to the attached terminals at once. On Windows (D85) a theme change reaches a client only when it attaches: the change writes OSC 11 to each attached client's tty device, and a Windows client has none (T90.11). | The user saw black bands at the top, bottom and edges of Windows Terminal around a Nord i-mux: tmux paints cells, while a terminal fills its padding and the part of the window too small for a cell with its own background, which only the terminal's background color reaches. tmux has no option for it; its `client-detached` hook runs after the client's terminal is gone, and `smcup`/`rmcup` are not sent when tmux 3.8's `clear-on-attach` is off, so the focus-event strings, sent on every start and stop, carry it. A theme that follows the terminal's light or dark leaves the terminal's background alone: that background is how the terminal's light or dark can be read. |
| D78 | **Every agent's busy line is the one its CLI shows now: Antigravity's "esc to cancel", Codex's with any key, OpenCode's "esc interrupt"** (added 2026-11-16, v0.62.4, at the user's request; refines D55 and D76): checked against each CLI as it is now (Claude Code 2.1, Copilot, Codex 0.169, Antigravity's `agy`, OpenCode 1.0 to 1.19), an agent is at work while the bottom of its screen shows: Antigravity's status line starting with `esc to cancel` or `Esc disabled during file edits`, a progress line ending `(… esc to cancel)`, or its older `esc to interrupt`; Codex's `(5s • esc to interrupt)` whichever key interrupts it; OpenCode's footer `esc interrupt` (`esc again to interrupt`), so OpenCode leaves D38's rule too. A question at the bottom of Antigravity's screen ("Do you want to proceed?") means it waits for the user, whatever its status line says. | The user saw no spinner for a working Antigravity and asked for every agent to be checked, not one at a time. Antigravity's CLI now writes "esc to cancel" where it wrote "Press esc to interrupt generation."; Codex lets the interrupt key be changed; OpenCode was read from its screen changes, so moving through its menus looked like work. Antigravity's status line may keep its hint while it asks, and working wins over asking, so its question decides; OpenCode shows its permission requests in place of the footer. |
| D79 | **Versions and updates installs a missing agent, and OpenCode installs as OpenCode 2** (added 2026-11-16, v0.62.5, at the user's request; refines D41): in Settings → Versions and updates a missing agent's row shows the command that installs it, the one Install now runs (`[agents.<id>] install`, else i-mux's), and its letter runs it there; when that command needs a program that is not here (npm, curl, brew), the row says how to get it instead. i-mux's command for OpenCode is OpenCode 2's own installer (`curl -fsSL https://opencode.ai/v2/install | bash`). An agent that is not on the PATH is also looked for in the folder its own installer uses (`~/.opencode/bin` for OpenCode, `~/.local/bin` for Antigravity). | The user typed OpenCode's letter in the list that says "Type a letter and Enter to run its command" and got "Nothing to run": its row only showed how to install it. The command it showed, and the one Install now ran, gave OpenCode 1, which i-mux does not support (`opencode.ai/install` and npm's `opencode-ai` only give OpenCode 1). A vendor's script adds its folder to the shell's PATH for new terminals only, so a tmux server started before it would not have found the agent. |
| D80 | **OpenCode Go's limits come from OpenCode** (added 2026-11-16, v0.62.6, at the user's request; refines D25 and D28): with an OpenCode Go plan, OpenCode has a 5-hour, a weekly and a monthly allowance, each a percentage with a reset time. OpenCode 2 reads them itself (its background server asks opencode.ai with the key the user connected) and returns them from `opencode api experimental.usage.limits` (`data.go.rolling` / `weekly` / `monthly`: `percent`, `limited`, `resetsAt` in ms; `data` is null when OpenCode is not signed in to a Console workspace, `go` is null without a Go plan). The limits panel runs that command (5 s timeout) and draws the three windows as bars; a window that is `limited` marks OpenCode limited until its reset. Without Go data the panel says what it said before (the provider's limits apply). | The user's OpenCode row showed only "OpenCode uses your model provider's limits" and tokens, while their Go plan has three windows. As in D25, i-mux reads no credentials and sends no request of its own: it asks the CLI, which already has the numbers' source. The route is marked experimental by OpenCode; when it fails or changes shape, the row falls back to what it showed before. |
| D81 | **Aider is the sixth agent** (added 2026-11-17, v0.63.0, at the user's request; follows D28): Aider (`aider`, Python) joins Claude Code, Antigravity, Copilot, Codex and OpenCode everywhere an agent appears: the agent bar and menus (letter `i`), new tabs and splits, switching with a handoff in both directions, History, the limits panel, `imux doctor`, Versions and updates, notifications and Jobs. Aider has no flag that starts a chat with a first message and stays open (`--message` answers and exits), so the handoff is pasted once its screen is still (§9.5), and the handoff file is given to it with `--read=<file>`: Aider's model sees only the files in its chat and has no tool to open one. A paste waits while the agent's screen asks a question (Aider asks to add `.aider*` to `.gitignore` the first time in a repository), so the handoff never answers it. Aider's conversations are read from `.aider.chat.history.md` at the repository's root (one file per project, each run a `# aider chat started at …` part); coming back to Aider restores that history (`--restore-chat-history`) and pastes what happened meanwhile. **Removed in v0.64 (D82).** | The user asked for Aider "everywhere, properly, like Claude, Copilot and the others". Aider works with any model (like OpenCode) and is widely used. Its history file is the only record of a chat, with no session id, so a session is a part of that file named by its start time. Pasting into a question would have sent the handoff as its answer and lost it. |
| D82 | **Aider is no longer an agent** (added 2026-11-18, v0.64.0, at the user's request; undoes D81): i-mux runs Claude Code, Antigravity, Copilot, Codex and OpenCode, as before v0.63. What was there for Aider goes with it: its session reader, limit patterns, colors and Jobs command, the handoff file given with `--read`, and the paste's wait while the screen asks a question (a paste again waits only for a still screen, at most 20 s, §9.5). A config that still names `aider` (`order`, `default_agent`, `[agents.aider]`) loads with a warning, as one naming Gemini does; a pane still running Aider shows under its id and can be switched to a known agent; snapshots' Aider panes are not restored; Aider's own files (`.aider.chat.history.md`, `.aider*`) stay in the repositories. OpenCode's short name on a narrow agent bar (`Oc`, v0.63) stays. | The user tried Aider in i-mux, found it bad and asked for it to be removed. OpenCode already works with any model endpoint, which was Aider's reason to be here. |
| D83 | **Two engines: tmux (default) and i-mux-core, opt-in** (superseded by D87: i-mux-core only) (added 2026-11-18, unreleased, at the user's request; M88): i-mux keeps running on tmux exactly as before, and can also run on `imux-core`, a tmux-3.8-compatible engine built for i-mux (its repository sits beside this one; its Phase 6 gate holds — i-mux's whole e2e suite passes on it, its benchmarks are met, and a real-terminal comparison of the two engines' client output was identical line for line). `[engine] backend = "tmux"` or `"core"` picks; `"tmux"` is the default on macOS and Linux, and `IMUX_TMUX_BIN` overrides both, as today. With `core`, the `imux-core` binary next to imux's own is used, else the one on `PATH`; the two engines use different socket directories, so their sessions never collide. `imux-core -V` prints `tmux 3.8 (imux-core X.Y.Z)`: `ParseVersion` reads that as tmux 3.8, as today, and gains an `Engine` field from the bracketed part; `imux doctor` shows the engine and its version and warns when an imux-core older than i-mux's minimum is found. Switching engines while sessions run is refused, with an offer to close them; Settings shows the choice as "Engine (beta)". Releases ship both binaries in the same archives and the Homebrew formula, built from one pin: `go.mod` requires `github.com/hamzayogurtcuoglu/i-mux-core` at a fixed version and `cmd/imux-core` calls its `engine.Main` (i-mux-core's E16), so `make build`, `make install-local` and GoReleaser build both, the engine reports the pinned version, and Go's checksum database verifies its source; `make install-local` installs both, and the self-update replaces both checksum-verified as one step, rolling back if either fails; a running engine server keeps its old binary until its sessions end, and the update message says so. tmux stays supported and tested (dropping it is not planned); `imux doctor` suggests it when the engine fails to start. | One engine everywhere would make everything really the same on every machine, and is the only road to a native Windows build (D60 stands until that is asked for). i-mux-core has reached the parity to try; an opt-in switch keeps the risk with the one who turns it on. |
| D84 | **Environments: saved `KEY=VALUE` sets that a pane runs with, from an Env view on the rail** (added 2026-11-19, v0.65.0, at the user's request; M89): an environment is a file `~/.imux/env/<name>.env` (0600). The rail's 🔑 **Env** view (after Jobs, key `7`) lists them; **+** asks a name in a popup, the New environment dialog, and opens the new file in the editor there (until v0.65.0 tmux's command prompt asked it, on the status line). A click applies one to the target pane (`@imux_env`): a plain shell at its prompt gets it at once (i-mux types ` . <file>` into it: a 0600 file that exports the variables and deletes itself); an agent pane asks first, then restarts its agent with it and resumes the conversation natively (the full handoff is the fallback, as for a return, §9.5); a pane that runs another program is left alone, with a message. Everything i-mux starts in that pane later (a switch, a return, the shell an agent exits to, a restored snapshot) gets the environment too, and **Remove from this pane** takes it away the same way. Nothing in it is specific to a provider: pointing Claude Code at another Anthropic-compatible endpoint (`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`) is one use. | The user wanted Claude Code on a Z.ai GLM Coding Plan beside their Claude subscription, without a global setting that moves every Claude to the other provider, and without a proxy (the earlier "Router" idea). A running program's environment cannot be changed from outside, so applying restarts an agent (with a native resume it is a short reload) and types into an idle shell. One file per environment, a view that lists them and a click per pane need no resident process, and cover any variable (keys, endpoints, proxies), not one provider. The user found the name asked at the top of the screen out of place, and an editor full of Claude Code examples made the view look like Claude's alone: the popup asks where the click was, and the template's examples begin with any program's. |
| D85 | **Native Windows on i-mux-core** (added 2026-11-19, unreleased, at the user's request; M90; supersedes D60's rule): i-mux runs natively on Windows with i-mux-core as its engine. There is no tmux on Windows, so the engine is `core` there whatever `[engine] backend` says (the template, and a config copied from macOS or Linux, say `tmux`), and Settings shows no engine row; `IMUX_TMUX_BIN` still overrides, as on every system. D83 stands as is on macOS and Linux, where tmux stays the default and nothing changes. Windows-only code lives in build-tagged `_windows.go` files behind small interfaces, as in i-mux-core (its E4), never as `runtime.GOOS` switches in core files: `internal/sysx` carries the signals between imux's processes (SIGUSR1 and SIGTERM as named events `Local\imux-<name>-<pid>`, SIGWINCH from the console's size), file locks (`LockFileEx` on one byte far past the data, since a Windows lock is mandatory), exec (the program runs as a waited-for child and its exit code is passed on), detached children (no console window, out of the pane's job when the job allows it), file modes (`PATHEXT` decides what runs; permission bits are not checked) and the console's raw mode; the user's home is `%USERPROFILE%`. For the calls the standard library lacks (`LockFileEx`, `ShellExecute`, the console), those files may import `golang.org/x/sys/windows`: i-mux already builds that module through i-mux-core, at the version the engine pins. D13 otherwise stands: no other module. The POSIX command lines i-mux builds today (`UICommand`, `Silent`, `ShQuote`, `ShJoin`, the config's `run-shell` lines, popups) become the engine's argv form there (its E14, X1), with the macOS and Linux output byte-identical (golden tests); paths and agents' homes take Windows forms; integrations use the OS's own APIs (ShellExecute, the Win32 clipboard, a toast); git features need Git for Windows, which `imux doctor` checks; a per-user installer (NSIS, cross-built on Linux) and the self-update ship and replace both binaries as one step; CI's Windows jobs are required and block. | The owner asked for Windows now that i-mux-core runs on Windows itself (its Phase 8: the engine's whole e2e suite passes on Windows 11). Unlike the psmux port (D60), the engine owns the platform layer, so i-mux changes only behind small interfaces; running i-mux in WSL keeps working. The engine is already built with `golang.org/x/sys`, so its Windows package adds no module to i-mux's build. |
| D86 | **The sidebars bring a dead watcher back** (added 2026-11-19, unreleased; refines D7's lifecycle): every sidebar, on a 15 s timer of its own (`IMUX_WATCH_CHECK` shortens it for tests) and once at startup, checks the watcher's lock and starts the watcher when it finds it gone; `imux <agent>` inside tmux (a new window) ensures it too, as Start, Restore and attach already did. | The watcher is the only writer of the panes' `@imux_state` (the spinners, "N working", `imux panes`). When it dies with the tmux server living on — an `imux quit` that stopped it before failing to close the server, a crash — every state freezes: a client that stayed attached never runs `client-attached` again, and the user, working inside tmux, may run no outside command for days (2026-11-18: a full day of no working states and one stale spinner; OpenCode was blamed, but its busy line was matched all along). |
| D87 | **i-mux runs on i-mux-core only; tmux is gone** (added 2026-11-21, at the owner's decision; M92; supersedes D83's two engines and i-mux-core's C10.1–C10.4): every system runs the `imux-core` next to `imux` (else the one on `PATH`), whether tmux is installed or not. `[engine] backend = "tmux"`, from the opt-in days, is still read but ignored, with a warning that names i-mux-core; the Settings engine row and `imux engine` are gone, `imux doctor` and Versions check the engine instead of tmux, and neither the installer nor the Homebrew formula installs tmux. `IMUX_TMUX_BIN` still names the engine binary (tests, a working tree's build). The `[tmux]` config table keeps its name, so configs stay valid. The tmux an earlier i-mux ran on is not removed; only i-mux moves: when `imux` starts and finds that i-mux's server still running on tmux (socket `imux`), it records its open projects in the snapshots as interrupted, closes that one server (no other tmux server, nor tmux itself), and Restore last session brings the projects back on i-mux-core, their agents resuming their conversations (T92.3). Run from inside a pane of that server, it leaves the server alone. | One engine everywhere makes everything the same on every machine; a distribution's tmux can no longer break i-mux (Ubuntu 26.04's 3.6 closed menus by itself, M91), and the compatibility code for tmux 3.2 to 3.6 can go. The owner chose it over a beta period with tmux as the fallback. |
| D88 | **imux carries the engine; `go install …/cmd/imux` alone works** (added 2026-11-22, unreleased, at the owner's request; M92; refines D87): `cmd/imux` links i-mux-core's `engine.Main` (the same pin as `cmd/imux-core`), and an imux binary whose file name is `imux-core` (`imux-core.exe`) runs as the engine. The engine is still looked up as D87 says — `IMUX_TMUX_BIN`, then the `imux-core` next to `imux`, then the one on `PATH` — and when none is found, i-mux uses `~/.imux/engine/imux-core`, made from the running imux: a hard link to it, or a copy where a link cannot be made (another volume). It is made again when it no longer is the running imux (a link to another file, or a copy whose size or modification time differ, after `go install` replaced imux); a stale one still held by a running engine server (Windows) is renamed to `.old` first and removed on a later start. Only a real imux build carries the engine (`tmux.CarriesEngine`, set by `cmd/imux`); test binaries do not, so their lookups are unchanged. Releases, the installers, the Homebrew formula and the self-update still ship and replace both binaries, so a released install never needs the carried copy. The engine adds about 2 MB to imux (13.6 MB on macOS, 14.5 MB on Linux, 15.1 MB on Windows, stripped; the 15 MB gate is in MiB, 15.7 MB). Since v0.81 Go's time zone database is carried on Windows only (`limits/tzdata_windows.go`), where the system has none: about 400 KB less on macOS and Linux, which read their own zoneinfo. An engine run from imux starts some 7 ms slower than the shipped `imux-core` (it loads all of imux), which only a `go install` alone pays. | `go install …/cmd/imux@latest`, the usual way to install a Go tool, installed an imux that could not start ("tmux is not installed" in v0.67.0) because the engine is a second binary. Carrying the engine makes one binary enough everywhere, offline and always at imux's own engine version, without asking anyone to install a second program. |
| D89 | **Windows: the console window is a terminal, and a pane switch starts one process** (added 2026-11-22, at the user's request; M94; refines D34 and D85): on native Windows the classic console window (conhost), where PowerShell and cmd open unless Windows Terminal is the default terminal, is one of the terminals `imux font install` sets (its font under `HKCU\Console`, the old values kept in a `.reg` file that puts them back), and `imux` started in one tells the sidebars its font and switches the window to the registry's Nerd Font when a shortcut opened it with another (§7.10). The sidebars are woken by `pane-focus-in`, splits, kills and exits, without `window-pane-changed`, which the engine fires with `pane-focus-in` on every switch; macOS and Linux keep both. No imux process pays for the web view's MIME types at start. In i-mux-core (its C8.10): a motion the console reports with xterm's release ending no longer closes a menu, `window-style`, `window-active-style` and `pane-colours` colour the panes as in tmux (so a theme reaches the agents' panes, which on Windows nothing else gave it: D77's OSC 11 to the terminal needs a `/dev` tty), and a pane's program name is read from the system at most every 250 ms. | The first user on Windows found the Nerd Font never showed (they run i-mux in a console window, which i-mux neither set nor read), popups closed when the mouse moved over them, a theme recoloured only the sidebars, and a pane switch took a second (two `imux.exe` per switch, each redrawing every sidebar with `imux-core` and `git` calls, at 20–250 ms per Windows process start). |
| D90 | **The Nerd Font comes with i-mux, without a question** (added 2026-11-22, at the user's request; M94; refines D34 and M43): every way of installing i-mux puts the Nerd Font in place, the font and the terminals i-mux can set (Windows Terminal, VS Code, the Windows console; their old settings kept as before), with `icons` following: `install.sh` and `install.ps1` run `imux font install --yes` with no question (`--no-font`, `-NoFont` or `IMUX_NO_FONT=1` skip it; `--yes` and `-Yes` stay accepted), and the Windows installer (`setup.exe`) runs it after copying the binaries (`/NOFONT` skips it). For the ways that run no script of i-mux's (`go install`, Homebrew, a copied binary, an update from an older version), the first interactive `imux` (outside a pane, in a terminal) does it once, before the project picker, with a line saying so: not over SSH (`SSH_CONNECTION`, `SSH_TTY`: the terminal is on another machine), not with `icons = "emoji"`, not with `IMUX_NO_FONT=1`, and not when a Nerd Font is already in place. `~/.imux/font.auto` records it (`done`, or `failed <unix time>`, tried again a day later); the download is given 2 minutes. A failure never stops imux from starting. Tests never download it (`testutil.Isolate` sets `IMUX_NO_FONT=1`). | The user found a separate `imux font install` pointless: the icons are part of i-mux, and the scripts asked with No as the answer to Enter, while `setup.exe` and `go install` never offered it at all, so their sidebar showed emoji. Installing for the user alone needs no administrator rights, and every terminal setting i-mux changes keeps a backup that puts it back. |
| D91 | **The tab bar looks like an editor's tabs** (added 2026-11-22, at the owner's request; M96; refines D20 and D68): the bar is a strip a shade darker than the panes (`tabs_bg`: the theme's `panel_bg` darkened until the two can be told apart; 256-color 234 with the i-mux theme), the open tab is on the panes' own color (`tab_bg`: `panel_bg`, or the terminal's background with the i-mux theme) with its name in bold `text`, so it opens onto the pane below as an editor's current tab opens onto the editor; the other tabs are `subtext0` on the strip, and the blank over the sidebar keeps the panel's color. The `terminal` theme keeps the bar on the terminal's background and the open tab on `surface0`. The first tab starts at the pane's edge, with no blank before it; the tabs' widths stay. | The open tab was a gray box (`surface0`) on the terminal's background, apart from both the bar and the pane it shows, which looked unlike every editor's tabs. |
| D92 | **Engine queries run inside imux, not as `imux-core` processes** (added 2026-11-22, at the user's request; M97; refines D87, D88 and D89): every command i-mux gives the engine and waits for (`tmux.Client.Run`: the sidebars' gathering, the watcher's polls, a click's commands, `imux ls`) runs through i-mux-core's `engine.Command` (its E18) in the calling imux process: one connection to the server's socket or pipe, the same output, errors and exit codes as the binary. The binary still runs what needs a process: a line that starts a server (`new-session`, `start-server`), attaching, `-V` (the engine's own version, which doctor and Versions read), `Spawn`'s commands that outlive their caller, and every command when the engine is not an `imux-core` file or is missing (its not-found error stays as it was). Only an imux build that carries the engine (`cmd/imux` sets `tmux.EngineCommand`) does this, so the unit tests' fakes run as before; `IMUX_ENGINE_INPROC=0` turns it off. | On Windows a process start costs 20–50 ms, and on machines with endpoint security that inspects every process (an EDR, a DLP) about 270 ms: a user's `imux ls`, two queries, took 937 ms, and a click that needs three or four queries about a second (2026-11-22). D89 cut a pane switch to one imux process; its queries still started an `imux-core` each. In the calling process a query is a connection, as cheap there as on macOS or Linux. |
| D93 | **A shorter Settings menu, in three groups** (added 2026-11-22, at the user's request; M98; refines D50): Settings shows its rows under three dimmed headings, Appearance (Theme, Icons), Agents (At a limit, After a handoff, Notifications) and Editing (Editor, Image paste), then Updates and Config file. Each row is a short name and its value in an aligned column. Rows that were variants of another moved into that row's menu: following the terminal's light/dark is the first item of the Theme menu (and shows as "· auto" beside the theme), installing the Nerd Font is the last item of the Icons menu, the notification sound is one of the Notifications values (On, Silent, Off; `__settings set notifications sound|silent|off` sets both keys), signing in to GitHub Copilot is in the Editor menu while Neovim + Copilot is chosen, and Update i-mux and Versions and updates are one Updates row (the Versions popup, which updates i-mux too; its value is the version, or ⬆ and the newer one). Agent states from hooks left the menu: it stays in `config.toml` (`[hooks] enabled`) and `__settings set hooks`. The keys of the rows kept are unchanged. | The user found Settings confusing and its texts long: sixteen rows of full sentences ("When an agent hits its limit: ask me"), two rows for updates, two for notifications, two for the theme, a font row the installers now make needless (D90), and a technical hooks switch few need. |
| D94 | **The Nerd Font ships in every release, and icons follow the font the terminal really draws with** (added 2026-11-22, at the user's request; M99; refines D34, D89 and D90): the release archives (`fonts/`), `setup.exe` (`%LOCALAPPDATA%\Programs\i-mux\fonts`), `install.ps1`, `install.sh` and Homebrew (`<prefix>/share/imux/fonts`) and a Windows `imux update` carry the four JetBrainsMono Nerd Font files with their OFL licence, fetched and checked at release time (`scripts/fetch-font.sh`). `imux font install` takes them from beside imux (`fonts/`, then `../share/imux/fonts`), each checked against its own SHA-256, and downloads the archive only when none is there. Windows Terminal is set in its defaults and in every profile that names a font of its own (`font.face`, and the older `fontFace`), in a `profiles` object or a `profiles` list. With `icons = "auto"` the editor's icons need a Nerd Font installed where the terminal draws (the user's and the system's font folders) and named by the terminal: in Windows Terminal, the profile the client runs in (`WT_PROFILE_ID`, passed as `@imux_terminal` = `WindowsTerminal:<guid>`), its own font, else the defaults', else Cascadia Mono; otherwise emoji. `imux font install` sets `icons` to `nerd` only on Linux (where fontconfig gives any terminal the font) and to `auto` elsewhere. The first interactive start of every new version, not only of the first install, sets the font up when it is not ready (`~/.imux/font.auto` records the version it was done for), so an install and an update both leave it in place, while a terminal the user set back is left alone until the next version; a failure still waits a day. | A user on a company Windows machine installed i-mux and saw `?` in place of every icon: the font was downloaded at run time, which a proxy only Windows knows can stop; Windows Terminal's "Command Prompt" profile kept a font of its own over the defaults i-mux set; the install had set `icons = "nerd"` from the defaults' name alone; and a start after the first never tried again. |
| D95 | **A development build knows when a release passed it, and a release is cut from the newest main** (added 2026-11-23, at the user's request; M100; refines §9 "Icons, Settings on the rail, updates"): a version in `git describe` form (`v0.65.0-3-ga514af6`, also with `-dirty`), which `make install-local` builds, counts as its tag plus some commits, so `update.Newer` finds every release above that tag newer (describe names the nearest tag, so the build does not contain it) and the same or an older one not; `dev` and other forms are still never older. The rail's ⬆, Settings → Updates, Versions and `imux update` then offer the release, and `imux update` replaces the development build with it. `make install-local` first fetches the branch's upstream (offline, it says so and goes on) and refuses to install from a HEAD behind it (`git pull` first; `STALE_OK=1` installs anyway). A release (`commit-and-release`) starts with `git fetch origin --tags`: HEAD must contain `origin/main`, and the new tag must be above every tag on origin. Every system: the version check is plain Go, the same on macOS, Linux, WSL and Windows; `install-local` and releasing are developer steps run on macOS, Linux or WSL with `make`, `git` and `sh`, which a Windows user of i-mux never runs. | On the user's WSL machine the checkout stopped at 2026-11-19 while 0.66.0–0.71.1 were released from another, and `~/.local/bin/imux` was a 0.65.0 development build that said "is the latest" and showed no ⬆, because `Newer` took every non-release version for newer than any release. |
| D96 | **A theme stays on every agent's pane, and a menu's confirmation stays open** (added 2026-11-23, at the user's request; M101; refines D70 and D87): while a theme colors the panes (`window-style`), i-mux sets i-mux-core's own `allow-default-colours off` (the engine's E19), so a program's OSC 10/11 that sets its pane's default colors is ignored and the pane stays on the theme; the i-mux theme and `terminal` unset it. It is the last of the theme's commands and quiet (`set -gq`), so an older engine server, which does not know it, applies the rest. The engine (its C12.1) now chooses a `-O` menu by a press only: the release of the click that chose an item no longer closes the menu that item opened (Close agent…, Close project…, and every menu an item opens). OpenCode is not changed: its own theme (`opencode`) paints its cells, and `/theme system` in OpenCode takes the terminal's, that is the theme's, colors. Every system: both are in the engine, the same on macOS, Linux, WSL and Windows. | GitHub Copilot CLI's default theme (github) sets the terminal's background to GitHub's near-black with OSC 11; tmux 3.2a ignored that, tmux 3.8 and the engine put it over `window-style`, so Copilot's pane stayed black under any theme. A confirmation opened from a menu item vanished as the click's release reached it, with nothing chosen (on tmux 3.8 too). |
| D97 | **Windows: machines without a shared SSH connection** (added 2026-11-23, at the user's request; M102; refines D73 and D85): on native Windows i-mux gives `ssh` none of the master connection's options (`ControlMaster`, `ControlPath`, `ControlPersist`), and closing a machine's connection (Reconnect, Remove) runs nothing; each question to a machine is a connection of its own. Every other option stays (`BatchMode=yes` in the background, the timeouts, nothing forwarded). Since the background cannot ride on a connection the user signed in to, a machine needs SSH key sign-in there: when adding it (or reconnecting) signs in but the background check then finds only a password would do, i-mux says so and how (a key in the machine's `~/.ssh/authorized_keys`). Whether ssh shares a connection is a build-tagged constant (`machine.SharesConnection`, `ssh_share_windows.go`), not a `runtime.GOOS` switch; macOS and Linux are unchanged. | Windows' OpenSSH (9.5p2, the one Windows ships) has no Unix-socket multiplexing: with `ControlMaster=auto` every `ssh` fails at once with `getsockname failed: Not a socket`, so on Windows no machine could be added (the user's WSL, 2026-11-22). A connection per question costs a handshake every 3 s per machine, which a machine bears; a key is what a password user on macOS or Linux would also need once the 10-minute master closes. |
| D98 | **Updates asks GitHub when it opens** (added 2026-11-23, at the user's request; M103; refines T98.3 and §9 "Versions and updates"): the Versions popup (Settings → Updates) and `imux versions` ask for the latest release (`update.Latest`, 5 s at most) before they list the rows, when `update_check` is on, and keep it in `state.json` as the daily check does. The i-mux row has no letter only when that answer says this i-mux is the newest; when the answer could not be had (offline, a proxy, `update_check = false`) the row keeps its letter, since `imux update` asks again itself. Every system: `update.Latest` is the same HTTP request on macOS, Linux, WSL and Windows (Windows' proxy as Go's `http` reads it). | The popup read only the daily check in `state.json`: a release out since then (0.71.3 a few hours after 0.71.2) left the i-mux row "the newest" and without a letter, so i-mux could not be updated from Settings. |
| D99 | **Updates: i-mux always has its letter, and i-mux-core is not a row** (added 2026-11-23, at the user's request; M104; refines D98 and T98.3): the i-mux row of the Versions popup (Settings → Updates) and of `imux versions` always shows `u`, which runs `imux update` whether a newer release is known or not (`imux update` asks GitHub itself and says when this i-mux is the newest); its note still says "the newest" or that a release is out. The i-mux-core row is gone: the engine ships and updates with i-mux, and a running server keeps its engine until i-mux restarts (`imux update` says so). Every system: the same rows on macOS, Linux, WSL and Windows. | The user found the i-mux row without a letter confusing even when it was right (a release out a minute earlier is not "newest" to them until they try), and the i-mux-core row a second thing to look at that one cannot update on its own. |
| D100 | **Releases can be code-signed on Windows and macOS, turned on by the repository's settings** (added 2026-11-23, at the owner's request; M105): the release signs `imux` and `imux-core` on both systems, and on Windows `setup.exe` and its uninstaller too, once the owner has a certificate; until then it builds unsigned, as before. Windows: `scripts/sign-windows.sh` signs with Authenticode through jsign (7.6, its jar checked against its SHA-256), which runs on the Linux release runner and takes a certificate from a file, a cloud HSM or a signing service (`IMUX_SIGN_STORETYPE`: `TRUSTEDSIGNING`, `SIGNPATH`, `ESIGNER`, `DIGICERTONE`, `AZUREKEYVAULT`, `PKCS12` …, with `IMUX_SIGN_KEYSTORE`, `IMUX_SIGN_ALIAS` and the secret `IMUX_SIGN_STOREPASS`, read by jsign from the environment, never put on a command line), timestamped (`IMUX_SIGN_TSA`, RFC 3161; `none` for none); with no store type it signs nothing. GoReleaser's build hook signs each Windows binary before it is archived and checksummed, `scripts/build-installer.sh` signs the binaries it builds and `setup.exe`, and NSIS's `!uninstfinalize` signs the uninstaller it writes. CI's snapshot signs everything with a throw-away self-signed certificate and its Windows job checks each file carries that signature, so the path is tested before a real certificate exists. macOS: GoReleaser's `notarize.macos` (quill, on the Linux runner) signs both binaries with a Developer ID certificate (`MACOS_SIGN_P12`, base64, and `MACOS_SIGN_PASSWORD`) and notarizes them with an App Store Connect API key (`MACOS_NOTARY_ISSUER_ID`, `MACOS_NOTARY_KEY_ID`, `MACOS_NOTARY_KEY`), only when `MACOS_SIGN_P12` is set. Linux needs no signing: `checksums.txt` stays what the installers check. `docs/SIGNING.md` says how to get a certificate and set the secrets. | Company Windows machines (the owner's employer's among them) refuse unsigned programs, from SmartScreen's warning to policies that run only trusted publishers; macOS's Gatekeeper treats a downloaded unsigned binary the same way. Since 2023 a code-signing key must live in hardware or a cloud HSM, so the signing runs through a service from CI rather than with a key file in a secret. jsign signs PE files and NSIS installers on Linux, where the release already runs, and speaks to every such service; quill does the same for macOS. Testing with a self-signed certificate keeps the signed path from breaking unnoticed while no certificate is set. |
| D101 | **A new agent can start with an environment** (added 2026-11-24, at the user's request; M106; refines D84 and D40): every menu that starts a new agent or terminal lists the environments under its choices: the place menu of Agents' **+**, the split menus (`prefix v`, `prefix -`, Ctrl+Alt+arrows, and Agents' **+** over a "No agents" pane) and New tab's. **🔑 With glm…** (`1`–`9`, in the Env view's order) opens the same menu again for that environment: its title names it (`Claude · 🔑 glm: open where?`), what is chosen then starts with it (`imux split\|tab … --env glm`; 🌿 In a new worktree… too), and **🔑 Without glm…** (`0`) goes back. An environment's menu in the Env view adds **New agent with it…**: the New agent menu for it, then where. The new pane gets `@imux_env` in the exec that makes it, so it is as if the environment had been applied (the border, the Env view's `● this pane`, a switch, return or restart keep it), but the agent starts once, with the variables, instead of starting and then restarting. A terminal's shell starts with them through `imux __exec`, as the shell an agent exits to (D84). With no environments the menus are as before. CLI: `imux split\|tab <agent\|shell> --env <name>`, `imux worktree new <branch> [agent] --env <name>`; a name with no file stops before anything starts. Every system: the same menus and commands on macOS, Linux, WSL and Windows (a name is `[a-z0-9_-]`, safe in every command form, §9.2a; on Windows the engine's shell gets the variables as the shell after an agent does); values reach programs only through the 0600 launch spec; listing the environments reads their files and starts no process; choosing one runs one more `imux __menu`, as choosing an agent does. | The user wanted to open an agent already on an environment (Claude on the GLM plan) from the **+**, instead of opening it, then applying the environment in the Env view, which restarts it. display-menu has no check boxes or submenus: a choice that opens the menu again is the closest to one, and the environments in the menu itself save a click for the usual one or two. Every menu that opens an agent gets it, so no way of opening one lacks it. |
| D102 | **Agents ask each other and hand each other tasks, across projects and CLIs** (added 2026-11-24, planned, at the owner's request; M107; builds on the agent bus, M5): `imux ask <target> "<question>"` and `imux task <target> "<task>"` send a request to another live agent, in any project and any CLI (Claude Code, Antigravity, Copilot, Codex, OpenCode), and return its reply as plain text (a task: its final reply, then `git diff --stat` of its project). A target is `<project>/<agent>` (`api/codex`) or a pane's name (`"my codex"`). The reply is read from the target's session file, after the request, with the parsers the handoff already has, not from its screen; the request is done when the agent's hooks say so (Claude Code, Codex) or its screen and session stop changing (the others). A busy target gets the request when it is idle (a queue per pane). `imux mcp` is an MCP server (stdio) giving every agent three tools, `list_agents`, `ask_agent` and `delegate_task`, over the same core; `imux mcp install` adds it to each CLI's MCP settings, one CLI at a time and only with the user's yes (i-mux never edits agents' instruction files). The request reaches the target's pane as the bus's messages do, tagged `[from <agent> <project>]`. A request to another project waits for the user: a menu on the target's client (Deliver / Refuse); within a project it goes at once. Limits: the bus's size and rate limits, a task chain at most two deep, no request to one's own pane. Settings → Agents: **Agent messages** On / Ask first / Off. No new panel in this version; a sidebar "Ask… / Give a task…" and a messages view may follow. | The owner wants an agent to ask another (in another project, in another CLI) a question or have it implement something, and get the answer back. The bus can already type into a pane, but its replies are scraped from the screen (cut, mixed with spinners), targets cannot name a project, and agents use it only with a pasted snippet. Session files give the whole reply; MCP is what all five CLIs speak, so no instructions need pasting; the confirmation across projects keeps a prompt injection in one project from driving an agent in another. |
| D104 | **The workspace from a phone: `imux phone`** (added 2026-11-24, at the owner's request; M109; includes answering an agent from the phone): imux serves a mobile web app (a PWA) from a daemon, `imux __phone-serve`, off until turned on (`imux phone on`, or **Phone** on the rail, above Limits). A phone pairs by a QR code: the address and, in the URL's fragment (never sent to any server), a pairing token and a fresh 256-bit key, valid for two minutes and once. Every message after pairing, both ways, is sealed with that key (AES-256-GCM, a random nonce, a timestamp checked within a minute and a nonce never accepted twice), so the Wi-Fi, Tailscale or any later relay carries only ciphertext; the phone decrypts with a vendored audited library (noble-ciphers, MIT), since a plain-HTTP page has no WebCrypto. The server sends the agents (projects, CLIs, states) and the watched pane's screen (`capture-pane -e`, at most four times a second, only when it changed) over Server-Sent Events, and takes keys and text by POST (`send-keys`); a read-only device can only watch. The pane is shown at its own size and the desktop's layout never changes. Paired devices are listed, can be made read-only and removed. The Phone view turns the server on and off, shows the address (the LAN's and, when present, Tailscale's 100.x), pairs a phone with a QR code drawn in the terminal and lists the devices. Version one reaches the phone on the same Wi-Fi or over Tailscale; an outbound relay (for anywhere, and company networks) and web push come later, once their hosting is decided (decided in D115: a relay the user runs). No module is added (D13): the QR code, the SSE stream and the sealing are standard library and our own code; the web app is embedded in imux. | The owner wants to see and drive the terminal from the phone, and to answer an agent that waits for them away from the desk. The engine already holds every pane's screen; a web app needs no store and works on iOS and Android; sealing every message with a key that only the two devices hold keeps the content private on any network and from any relay; the default off and pairing in person keep full control of the terminal from anyone else. |
| D105 | ~~**The arena: one task, several agents, the best result kept**~~ **Dropped (2026-12-12, never built): the owner does not want one task given to several agents; T110.1–T110.3 and T122.2 dropped with it** (added 2026-11-25, planned, at the owner's request; M110; builds on worktrees, D72, and environments, D101): Agents' **+** → **⚔ Arena…** (and `imux arena new "<task>" --agents claude,codex[,…] [--name N] [--env E]`) gives one task to two to four installed agents at once, each in a worktree of its own: `<repo>.worktrees/arena-<name>-<agent>` on a new branch `arena/<name>/<agent>` from HEAD (D72's paths and git calls), where it starts with the task, word for word, as its first message (with the environment, D101, when one is chosen). The dialog (a popup, as New environment's) has the task, the installed agents to tick (a limited one says until when) and the name (a slug of the task, editable). The contenders open as worktree projects under the repository, grouped under `⚔ <name>`, each with its state. **Compare…** (the group's menu; `imux arena compare <name>`) is a popup: per contender its state, how long it worked, `git diff --stat` of its work against the base (commits and uncommitted changes) and, when `[arena] test` names a command (`make test`), whether it passes in that worktree (run when asked, as `sysx.UserShell` runs a user's command line); a row opens its full diff in the diff view, two side by side. **Pick <agent>…** (asked first) commits its uncommitted changes in its worktree (`arena <name>: <agent>`) and merges its branch into the base as D72's Merge does (conflicts are resolved in the main worktree's Git view), then offers **Remove the others** (their worktrees and projects; branches kept, as D72). Nothing is merged without the user's choice, and no model judges. Every system: git worktrees and the engine's sessions work alike on macOS, Linux, WSL and Windows (on Windows a worktree's project closes before its folder goes, as D72); the test command runs with sh -c, or on Windows Git Bash else PowerShell; the agents start as any new agent does, and no process of i-mux's runs while they work. | The owner wants to see which CLI does a task best and keep that one. Worktrees already keep agents apart (D72), so running several on one task needs a way to start them together, then to compare and keep one; a test command makes the comparison objective without a judge model (calling a model API is a non-goal). |
| D106 | **A second opinion from another CLI** (added 2026-11-25, planned, at the owner's request; M110; builds on the agents' states, D38 and D71, and Jobs' headless runs, D61): when an agent's turn ends (`working` → idle or Done, from its hooks or its screen) and the project has uncommitted changes, another installed CLI reviews them. **Settings → Agents → Second opinion:** Off (default), Ask or Auto, and the reviewer: **another CLI** (the next installed one in `order` that is not limited) or a fixed one; never the agent reviewed. Ask notifies and puts `? review` on the agent's row, whose click (or the agent menu's **Second opinion…**, at any time) starts it; Auto starts it at once. The review is a headless run as Jobs' runs are (§ "Scheduler / Jobs": the CLI's headless command line with its read-only flags, where the CLI has them), in the project folder, with a fixed English prompt: review the uncommitted changes (`git diff HEAD` and the new files), list real problems by severity with `file:line`, or answer exactly `IMUX_LGTM`. The result goes on the agent's row, `✓ review` or `⚠ 3 review`; a click opens it in the output view, with **Send to <agent>** (pasted into its pane as the bus pastes, tagged `[review from Codex]`, once it is idle) and **Dismiss**. One review per turn; a later turn that changes the project dims the badge. A diff over 200 KB is not sent (the badge says so). Every system: the reviewer runs as Jobs' runs do on macOS, Linux, WSL and Windows (`imux __auto exec`, its process group, its timeout); git is needed; the watcher, which already follows the states, starts it, and nothing runs while Off. | The owner wants a different model to look at what an agent just did, as a colleague's review catches what the author misses. The states already say when a turn ends and Jobs already run the CLIs headless and read their answers, so a review needs a trigger, a prompt and a place on the row. It spends the reviewer's quota and shows the changes to another provider, so it is off by default, and Ask comes before Auto. |
| D107 | **Recipes: one task through several agents in turn** (added 2026-11-25, planned, at the owner's request; M110; builds on Jobs, D61, and worktrees, D72): a recipe is a TOML file of steps, `~/.imux/recipes/<name>.toml` (personal) or `.imux/recipes/<name>.toml` in the project (kept in the repository for the team). Each `[[step]]` has an `agent` (a CLI, or `any`: the first installed and not limited), a `prompt` with `{task}` (the run's task), `{previous}` (the previous step's report) and `{diff}` (`git diff --stat` since the run began), an `access` (`full` or `read-only`), an optional `model`, and an optional `until` (a command; the step runs again while it fails, `max` times at most, 3 by default); `[run] where` is `here` (the project) or `worktree` (a new one per run, D72's path, `recipe-<name>-<n>`). Jobs lists them under **RECIPES**: 🚀 opens the Run panel with a **Task** box, and a recipe can be scheduled as an agent can; `imux recipe ls` and `imux recipe run <name> "<task>"` work from a pane or a script. A project's recipe runs only when the user starts or schedules it, and the Run panel shows its `until` commands first. A run is one `imux __auto exec` running the steps in order as Jobs runs a definition (headless, the step's CLI, model and access), each step's report going into the next one's prompt; a step that fails or times out stops the run. The output view shows the steps one after another (`── 2/3 Codex · implement ──`); the run's report is the last step's and notifies as a Job's. Three samples come with i-mux, written once into `~/.imux/recipes` and never overwritten: **plan-build-review** (Claude plans read-only, Codex implements, Copilot reviews), **fix-until-green** (an agent fixes until `make test` passes) and **explain-and-document**. Every system: the Jobs runner on macOS, Linux, WSL and Windows; `until` runs as `sysx.UserShell` runs a user's command line; TOML only, no new dependency (D13). | The owner wants one task to go through several agents, each doing what it does best (planning, writing, reviewing), without copying answers between panes. Jobs already run the CLIs headless with a report; a recipe is a list of such runs that passes each report on, in files a team can keep with its code. |
| D108 | **Broadcast: one prompt to several agents** (added 2026-11-25, planned, at the owner's request; M110; builds on the agent bus, §12, and M107's targets and queue): AGENTS' title menu (right-click) and `prefix B` open **Broadcast…**: a popup that lists the live agent panes of every project (the current project's ticked, shells not) under a text box; Enter sends the text to each ticked pane as the bus pastes a message (a 0600 temp file, `paste-buffer -p`, Enter), as the user's own prompt: no `[from …]` tag and no confirmation. A working agent gets it once it is idle (M107's queue per pane), and its row shows `⏳ queued` until then. The popup keeps the last selection. `imux broadcast [--to <target>,…] "<text>"` does the same from the user's terminal (`--to` takes M107's targets; without it, the current project's agents); run from an agent's pane it is that agent's message, tagged, with the bus's limits and confirmation. The bus's size limit applies. Unlike tmux's `synchronize-panes`, which mirrors every key into every pane and breaks full-screen programs, a broadcast sends one finished prompt. Every system: the engine's paste on macOS, Linux, WSL and Windows (bracketed paste only when the program asked for it, as the bus); the queue is the watcher's, with no new process. | The owner wants to tell several agents the same thing (a status question, a rule to follow from now on, "stop and commit") without typing it in each pane. The bus already pastes safely into a pane and M107 adds targets across projects and a queue for busy agents, so a broadcast is a selection and one text. |
| D109 | ~~**Approve everything: agents started by i-mux never ask for permission**~~ **Removed in v0.74.1** (added 2026-11-26 in v0.74.0, removed the same day at the user's request; M111): Settings → Agents → Approve all (`auto_approve`) started every agent with its CLI's approve-everything switch (Claude Code and Antigravity `--dangerously-skip-permissions`, Copilot `--allow-all`, Codex `--dangerously-bypass-approvals-and-sandbox`, OpenCode `--auto`). The row, the key and the switches are gone; a config that still has `auto_approve` loads quietly and ignores it. To have an agent approve everything, put its switch in `[agents.<id>] args`. | The user wanted it for Copilot, whose organization policy (rules served by GitHub, `permissions` with "ask") prompts whatever `--allow-all` says, so it did not help where it was wanted, and the user chose to remove it. |
| D110 | **The phone app looks like i-mux and does more, and the desktop never changes** (added 2026-11-26, at the owner's request; M109; refines D104): the app stays D104's own app (no client of the engine, no window resized: the reverted T109.6 is not brought back), and only `internal/phone` changes. **Look:** the stream's `hello` carries the desktop's theme (`theme.dark`, and `theme.light` when it follows the terminal's light/dark) as `#rrggbb` per token (a 256-color theme as xterm's values; the terminal's ANSI theme sends none and the app keeps its own dark colors), read from `config.toml` at each connection, and the app takes the light one when the phone is light. The list starts with a summary (needs you · working · idle) and the agents that need the user, then the projects as cards (name, branch), each agent a row with its CLI's mark in that CLI's color, its name, and its state with the time in it ("working · 3m"). **Pane:** the header names the project, the agent and its state; quick answers: when the bottom of the screen lists numbered choices (`1. Yes`, `❯ 2. No`), they show as large buttons that send the number; a key bar (Esc, Tab, ⇧Tab, arrows, ⌫, ^C, Enter); a message box that grows; A− / A+ (kept on the phone); a ↓ that goes back to the bottom; **Earlier** asks for up to 500 lines of the pane's scrollback (`watch` with `lines`, `capture-pane -S -<n>`), until the phone leaves the pane. **Attention:** an agent that starts waiting for the user while the phone looks elsewhere shows a banner (a tap opens it), vibrates the phone where it can, and counts in the page's title. New keys the phone may send: `BTab` and `4`–`9`. | The owner found the phone's screens plain and wanted to use more of i-mux from it, without breaking the desktop, which the attached client (T109.6) did by resizing its windows. Everything here reads what the server already reads or the screen it already sends, so the desktop's panes, sizes and engine are untouched. |
| D111 | **The phone app is easier to use** (added 2026-11-26, at the owner's request; M109; refines D110): all of it in the app, with the server and the desktop unchanged. **Quick prompts:** chips above the message box send a saved sentence to the agent with Enter (a few in the phone's language to start: continue, run the tests, commit…); **+** saves what is in the box, a long press removes one; they are kept on the phone. **Swipe:** in a pane, a swipe left or right (on the header, or on the screen while it does not scroll sideways) opens the next or previous agent in the list's order; the header shows where ("2/5"). **Connection:** a bar under the header says when the stream is down and that it tries again; a message or key that could not be sent shows a short notice (offline, this phone only watches, the agent is gone). **Pairing:** the steps numbered (Phone on the sidebar, Pair a phone, scan). **Home screen:** a tip, once and dismissable, on how to add the app to the home screen (Share → Add to Home Screen on iPhone, the menu's Install on Android), not shown when it already runs from there. **Double tap** on the screen sets the font back to fit. | The owner liked D110's app and asked for whatever makes it friendlier without breaking it or the desktop. Typing on a phone is slow, so the sentences used most are a tap; moving between agents should not need the list; a silent failure on a phone looks like a hang. |
| D113 | **Auto-approve takes the first choice whose text holds one of its words — the words in config.toml** (added 2026-11-27, at the owner's request; M113; refines D112): which choice is answered is no longer each CLI's exact wording under per-CLI rules. The watcher still reads only a prompt that ends the screen — the choices, then blank lines, borders and key hints — but it takes the **first** choice, in the order listed, whose text holds one of **`approve_words`** (default `["yes", "allow"]`, matched case-insensitively): "1. Yes" on Claude Code, Copilot, Codex and Antigravity, "Allow once" on OpenCode today — and a plan to approve, a folder's trust question or an agent's own yes/no question is answered as well, for their first choice holds the word. The key pressed stays the choice's own — the key its row shows, else its number, Enter on OpenCode's highlighted button (the colors still say so), Antigravity's `y` on its first choice — and once per prompt, as in D112. The words are hand-edited in `config.toml` (Settings → **Config file…** opens it), kept trimmed, lower-case, without doubles and never none — a cleared list restores the defaults — and the Auto-approve menu's note names them; the watcher, which already restarts on a config change, takes them at once. Every system: the same reading, keys and file on macOS, Linux, WSL and Windows; no new UI, no new process. | The owner wants the words to be his own ("Yes, Allow falan"): a prompt whose exact wording i-mux's rules do not know should still be answered when its first choice says yes in his words, and he wants to add and change them himself, in the one file every other setting lives in — not a new Settings row. The order keeps it the narrowest yes: the first choice holding a word wins, and on every CLI the plain yes is choice 1; a prompt whose first yes is a wide one takes it, which is the price of the words being his. |
| D112 | **Auto-approve: i-mux answers the agents' permission prompts itself, from the screen** (added 2026-11-27, at the owner's request; M112; builds on the watcher's reading of every pane, D5, and the agents' states, D38 and D71): **Settings → Agents → Auto-approve** (`on_permission`, `"wait"` by default, `"approve"` on) makes the watcher, on each tick, look at what it already captures — the bottom of every agent pane — for a **permission prompt** and answer it by sending the CLI's own key for the plain yes, as the user would: Claude Code and Copilot the number of their `1. Yes`, Codex the key its own row shows (`y` by default), Antigravity its confirm key `y`, OpenCode `Enter` — and only when a capture with colors (`capture-pane -e`, one more engine query) shows `Allow once` as the highlighted button, for OpenCode offers no key for a button. The answer is always the narrowest yes, this once: never "Yes, and don't ask again", "Allow always" or a switch to a permissive mode, which would write a rule into the agent's own settings or widen the whole session — so a plan approval whose first option is not the plain yes, and anything that is not a permission prompt, are left to the user. The prompt must be the last thing on the screen — the choices followed only by blank lines, box borders and key hints, the question line above — so a transcript's numbered list, a question above the input box, a menu of the CLI's own and a choice among options are never answered; the key is sent once per prompt (a prompt still on screen 10 s later is left to the user as "Needs you", never tried again, so nothing is ever typed twice into a pane). While no client is attached the watcher keeps reading the screens at the idle interval, as it does for notifications. The agent's row shows `✓ N`, the prompts i-mux answered since the pane was last looked at; what each one was stays in the pane, where the CLI itself prints it — nothing from a screen is written to any file. Off by default: an agent whose prompts are answered can change and delete files and run any command. Every system: the same reading, keys and `send-keys` on macOS, Linux, WSL and Windows (the engine runs the commands in this process, D92; the count rides a pane option, as the states do; no new process, no new file). | The owner had asked for agents that never ask (D109, removed in v0.74.1), which started each CLI with its approve-everything switch — a switch that did not help where it was wanted: Copilot's organization policy prompts whatever `--allow-all` says. Answering the prompt from the screen works there and everywhere else, and the watcher already reads every pane's bottom each tick, so an answer needs only a stricter parser and one key. The narrowest yes and once-per-prompt keep the user's own rules, sessions and modes untouched, and the row's count keeps what i-mux did in sight. |
| D114 | **Text an agent copies reaches the clipboard, as it does without i-mux** (added 2026-11-27, at the owner's request; M114): the generated config sets `set -s set-clipboard on`, so a program's OSC 52 (the copy a CLI makes of the text selected in it) becomes a paste buffer and goes on to the terminal's clipboard, over SSH and VS Code tunnels too; and every imux process puts `COPILOT_MULTIPLEXER=none` in its own environment unless the user set it (`tmux.SetPaneEnv`), so the engine's server it starts, every pane in it and every agent it launches have it, and GitHub Copilot CLI copies with that plain OSC 52 (the engine has no `set-environment`; tmux and i-mux-core both give panes the environment the server started with). Inside tmux Copilot otherwise asks the `tmux` on `PATH` about the server (`display-message`, then `load-buffer -w`) and, when that fails, wraps the OSC 52 in a DCS passthrough: with i-mux-core the system's `tmux` cannot talk to the server ("server exited unexpectedly"), Windows has none, and i-mux-core has no passthrough (its v1), so the copy was dropped. The variable only turns off Copilot's tmux-only paths (that probe, passthrough-wrapped images), none of which work on i-mux-core. Every system: the same on macOS, Linux, WSL and Windows, with tmux and with i-mux-core; with tmux, `on` is what tmux itself advises for programs' copies. `~/.imux/tmux.local.conf` can set `set-clipboard external` back. A server started before the change keeps its environment: its shells lack the variable, but an agent i-mux starts there has it (`imux __exec` sets it); a Copilot already running needs a restart. |
| D115 | **The phone from anywhere: a relay anyone can run, in a repository of its own** (added 2026-11-28, at the owner's request; M115; completes D104's "later"): i-mux depends on no service of anyone's. With nothing set up, the phone reaches i-mux on the same Wi-Fi, or over any network the user already has (Tailscale, ZeroTier, WireGuard: plain networks to i-mux, with no code for any of them). For anywhere else, the user runs **`imux-relay`**, a small program of its own in its own repository (`hamzayogurtcuoglu/i-mux-relay`: one binary and a Docker image, no imux, tmux or agent on the server), installed on a Linux server with **one line**, `curl -fsSL …/i-mux-relay/main/install.sh | sudo sh` (optionally `-s -- relay.example.com`): the script downloads the release's binary, installs it as a systemd service and prints the relay's **link**, `https://relay.example.com#<secret>` (the secret in the fragment, which no browser or server is sent). `imux-relay` gets its HTTPS certificate from Let's Encrypt by itself (or `--listen :8080 --no-tls` behind the user's own proxy); with no domain given it uses the server's public address as `1-2-3-4.sslip.io` (a public DNS name that resolves to the address in it; a user who does not want it gives a domain). On the computer the link is pasted in **Phone → Connect a relay…** (or `imux phone relay '<link>'`; `--secret` still works), and the popup shows the relay's state. The secret keeps strangers from using the relay. The computer's phone server then **dials out** to the relay (HTTPS on 443, through `HTTPS_PROXY` when set; no port is opened anywhere) and keeps that connection, over which the relay forwards each request a phone makes to `https://relay.example.com/r/<room>/…`; the QR code then carries that address. The relay knows nothing of i-mux: it forwards HTTP, it never opens a message (every one is already sealed with the device's key, D104), and even the app's files come from the computer through it, so a new i-mux never needs a new relay. The protocol is versioned and written down in one place, `docs/RELAY-PROTOCOL.md`: a WebSocket (subprotocol `imux-relay.v1`, so that CDNs such as Cloudflare and company proxies pass it; an upgrade of i-mux's own was refused by them) whose binary messages carry HTTP/2 from the relay to the computer, so the computer serves the very same handler it serves on the LAN. **Streams that proxies hold:** a Cloudflare tunnel (and some company proxies) holds a Server-Sent Events response until it ends, so the phone saw the connection open and nothing more (found 2026-11-28 with a real phone on mobile data). The app therefore falls back to **long polling** when its stream opens but brings no `hello` within 4 s: `GET api/poll?d=<device>&a=<sealed {op: poll, first}>` answers as soon as there is something new (or after 20 s, with nothing), with the same sealed messages the stream carries, `{"m": [...]}`; `first` starts the device's feed over (hello, the agents, the watched screen). The server keeps each polling device's feed (what it last sent) for two minutes after its last poll. The stream stays the first choice, and nothing changes on the LAN. **Notifications:** over the relay the app has a fixed HTTPS address, so it can install a service worker and take web push (on iOS once added to the home screen); the computer sends the push itself (VAPID, RFC 8291's encryption, standard library only) when an agent starts to need the user or finishes, to the push service the phone's browser gave (Apple's, Google's, Mozilla's, Microsoft's; no other host). The push service sees only ciphertext; the phone shows the project and the CLI (`api · Claude needs you`), or only "An agent needs you" with `[phone] push = "plain"`, or nothing with `"off"`. No relay is run by i-mux's author and none is the default. Every system: the computer's side is standard library on macOS, Linux, WSL and Windows alike (the proxy is read from the environment on each; the systems' own proxy settings are not read); `imux-relay` builds for all three and is meant for a Linux server. | The owner wants the phone to work away from home without i-mux pushing any service on its users: an open-source tool should be usable with what its user runs. Tailscale was the only way out of the LAN; what it gave i-mux is reachability and an HTTPS address, since encryption and pairing are already i-mux's own. A dumb, outbound relay gives both with a server anyone can rent, and passes company networks that allow HTTPS. Its own repository keeps the server small and its releases apart; a relay that only forwards changes rarely, and the versioned protocol keeps the two in step. A relay serves the app's code to the phone, so a user should use a relay they run or trust. |
| D116 | **The phone app reads well and manages the agents** (added 2026-11-28, at the owner's request; M109; refines D110, D111): **Reading:** a pane's lines wrap at the phone's width at a readable size (12 px, A− / A+ scale it) instead of shrinking 80 columns to fit; a box's right border and its padding are dropped so its lines wrap, and a line of only borders is clipped (refined 2026-11-30: half blocks and half lines count as borders, `▄▀█` and `╹╻`, as GitHub Copilot CLI draws its input box `╻▄▄▄…` and `╹▀▀▀…`, which wrapped into rows of blocks when the text was made larger; and a border that ends any line after two or more spaces, Copilot's right edge `┃`, is dropped like a box's, where it had wrapped onto a row of its own); a double tap switches between this and the whole screen fitted (D110's view), remembered on the phone. The screen is drawn again only when it changed, and not while text on it is selected. **Room:** while the agent asks (quick answers on screen) only the answers show, with one button to open the keys and the message box; the key bar starts with ↵ and ^C and fades at its edge while more keys are to the right; Earlier sits right above the lines, not at the top of an empty screen. **List:** an agent that needs you is listed once, under Needs you; its project keeps its header. **Managing:** a ⋯ on each agent (and in a pane's header) opens a sheet: Continue in (each installed CLI, `imux switch`), Rename (`imux rename`), Close (asks first; `kill-pane`); + on a project's header opens a new agent of a chosen CLI in a new tab of its project, behind the desktop's (`imux tab --behind`; refined 2026-11-30: it was a split beside one of its agents, which halved that agent's screen on the phone, where a pane shows at its own size, and the desktop's tab stays as it was). The server takes `act` (read-only phones get 403, the pane must be an agent, the CLI installed, a name of 1–60 printable characters not starting with `-`), and `hello` lists the installed CLIs. The actions run the same `imux` commands as the desktop, so they behave alike on macOS, Linux and Windows. **Hints:** the first pane shows once how to swipe between agents, double tap, and long-press a quick prompt. | The owner found the first app the easiest to drive from a phone, but its text too small, its controls hiding the screen, ^C out of sight, and nothing to manage the agents with. Wrapping keeps the text readable without changing the desktop's size; running the desktop's own commands keeps one behaviour on every system. |
| D117 | **The phone tells you when an agent needs you, and can be locked** (added 2026-11-29, at the owner's request; M109; builds on D104, D115): both need a secure page (HTTPS), so they are offered where the app is opened from a relay's `https://` address (D115) or `localhost`; on a LAN's `http://` address the app says why they are missing. **Notifications:** the app's menu (⋯ on the list) turns them on: a service worker (`sw.js`) and a Web Push subscription (Push API; on iOS 16.4 or later only from the home screen), stored on the device's record (`devices.json`: endpoint and keys). The phone server keeps a VAPID key pair (P-256, made once, `~/.imux/phone/vapid.json`, 0600) and, while any device has a subscription, reads the agents every 3 s; when an agent starts to need you it sends each subscribed device a push itself (RFC 8030 with VAPID, RFC 8292), straight to the browser's push service over HTTPS (`HTTPS_PROXY` honoured; the relay is not involved), the payload encrypted for that browser alone (RFC 8291, `aes128gcm`), so Google's, Apple's or Mozilla's push service sees only ciphertext: "Claude · i-mux needs you", in the phone's language; TTL 1 h, urgency high, one per agent (a newer replaces an older). A tap opens the app at that agent. A push service's 404 or 410 drops the subscription; turning them off on the phone, or forgetting the device, drops it too. **Lock:** the menu's **Lock with Face ID / fingerprint** registers a passkey on the phone (WebAuthn, platform authenticator, user verification required: Face ID, a fingerprint or the phone's PIN). The server keeps its credential id, its public key (`getPublicKey()`'s SPKI; ES256 or RS256), the origin and the RP id. A locked device's stream says only `locked`, and every command but the unlock is answered 423, so a phone in someone else's hands shows nothing and does nothing; the server verifies the unlock itself: a challenge it made (32 random bytes, two minutes, once), `clientDataJSON`'s type, challenge and origin, `authenticatorData`'s RP id hash and its user-present and user-verified flags, and the signature with the stored key. An unlock lasts while the phone uses it and ends 10 min after its last request, or as soon as the app comes back after 5 min hidden. Turning the lock off needs an unlocked phone; a lost passkey is undone by forgetting the device on the computer and pairing again. A locked device's notifications say only "An agent needs you". No module is added (D13): ECDH, ECDSA, HKDF and AES-GCM are the standard library's; the WebAuthn subset needs no CBOR. Every system: pure Go and the browser's APIs, the same on macOS, Linux and Windows. | Away from the desk the owner learns that an agent waits only by opening the app; a notification that no push service can read brings them back. The key on the phone gives the terminal to whoever holds the phone, so a lock that the computer checks, with the phone's own biometrics, keeps it theirs. |
| D118 | **The phone shows the changes, takes photos, the limits and Auto-approve, and starts agents anywhere** (added 2026-11-29, at the owner's request; M109; refines D116): **Changes:** an agent's ⋯ has **Changes**: the project's changed files (staged, not staged, untracked, with their + and − counts, as Source Control lists them, D27) and, on a tap, the file's diff against HEAD (an untracked file as all added), coloured, at most 200 KB; the server reads only a path that is in the list it gave. A phone that only watches may look. **Photos:** 📎 in a pane picks a photo or screenshot; the app scales it to at most 2048 px as JPEG and sends it sealed (`POST api/upload`, at most 8 MB); the server saves it where pasted images go (`~/.imux/images`, kept 30 days) and types its path into the agent as a pasted image arrives (`@path` for Antigravity), without Enter, so the user adds words and sends. **The app's menu** (⋯ on the list): Notifications and Lock (D117), **Limits** (`imux limits --json`: each CLI's state, its reset time and usage) and **Auto-approve** on or off (`imux __settings set on_permission`, the setting D112 describes; turning it on asks first, with the same warning). **Projects with no agent** are listed after the others with + to start one (a split of one of the project's panes). Read-only phones get none of the actions. Everything runs the desktop's own commands and code, the same on every system. | The owner wants to do from the phone what they do at the desk: see what an agent changed, show it a screenshot, check the limits, let agents run unattended, and start one in any project. |
| D119 | **The phone has terminals, the project's files and git** (added 2026-11-29, at the owner's request; M109; refines D116, D118): **Terminals:** a project's plain panes (no agent, not the sidebar or the "No agents" pane) are listed under its agents as terminals, with the command they run; one opens like an agent (its screen, keys and the message box, which types a command and Enter) and can be renamed or closed; **+ Terminal** on a project opens a new one (`imux split shell`). They never notify. **The project's menu** (a tap on a project's name): Files, Git, Changes, + Agent, + Terminal. **Files:** the project folder's entries (folders first, `.git` hidden, at most 2000) and, on a tap, a file: text at most 256 KB (a binary file is named, not shown), an image (PNG, JPEG, GIF, WebP, SVG; at most 2 MB) as a picture. The server reads only inside the project folder: the path is cleaned and, after symlinks are resolved, must stay in it. Read-only; nothing is written. **Git:** the branch, its upstream with ahead and behind, the changes (D118's view), the last 20 commits (not pushed ones marked), and **Commit** (a message; what is staged, else everything, as Source Control's commit, D27), **Pull** (`--ff-only`: a pull that would merge stops and says so, for the desk), **Push** and **switch branch** (`git checkout`, which refuses over uncommitted changes, as it does at the desk). Network commands run without a terminal (`GIT_TERMINAL_PROMPT=0`, at most 90 s) with the computer's own credentials (keychain, credential helper, SSH agent); git's own words come back when one fails. Read-only phones see all of it and do none of it. Every system: the same git CLI and file reads on macOS, Linux and Windows (paths taken with `/` and turned into the system's). | The owner found the phone missing a terminal and the desk's other tools; with a terminal, the files and git it can do the small things that otherwise wait for the desk. |
| D120 | **HTTPS for the phone over Tailscale, with no relay** (added 2026-11-29, at the owner's request; M109; makes D117 work without D115): a phone that reaches i-mux over Tailscale opened `http://100.x…`, where browsers allow neither notifications nor passkeys. **Phone → HTTPS with Tailscale** (`imux phone https on|off`) runs `tailscale serve --bg --https=7643 http://127.0.0.1:<port>`: Tailscale serves the phone server at `https://<machine>.<tailnet>.ts.net:7643/` with a Let's Encrypt certificate it gets and renews itself, reachable only inside the tailnet (serve, never Funnel). Port 7643, not 443, so a user's own `tailscale serve` on 443 is never touched, and outside 7655–7674, where the phone server listens. The setting is kept (`settings.json`); the server re-points it at its port each time it starts, `imux phone off` turns the serve off and on turns it back. While it is on, the QR code carries the https address (a relay's still comes first); a phone paired over `http://` pairs again, since a browser keeps each address's pairing apart. Before anything is changed i-mux reads `tailscale status --json`: Tailscale must be running, and the tailnet must have HTTPS certificates (`CertDomains`); when it has not, i-mux says where to turn them on (the admin console's DNS page, once per tailnet) and that the machine's name then appears in public Certificate Transparency logs. A serve that asks for approval prints a login.tailscale.com link, which i-mux shows (the command is given 20 s); on Linux, where serve needs root, it says to run `sudo tailscale set --operator=$USER` once. The CLI is found on PATH, else where the macOS app and the Windows installer put it (checked by file, with no switch on the system). Turning it off runs `tailscale serve --https=7643 off`, which removes only i-mux's. | The owner reaches i-mux over Tailscale and should get D117's notifications and lock without running a relay; Tailscale already gives every machine a certificate name, and serving on a port of its own changes nothing else of the user's Tailscale. |
| D121 | **What you select in a pane reaches the clipboard in every terminal** (added 2026-11-29, at the owner's request; M114; completes D114): text selected with the mouse in a shell or an SSH session (i-mux's own copy mode) went to the terminal only as OSC 52, which macOS's Terminal and others ignore, so it never reached the clipboard; agents' copies did, as the CLIs write the clipboard themselves. The generated config now has `set-hook -g pane-set-clipboard 'run -b "<imux> __clip"'`: on every copy that goes to the clipboard (copy mode's, and a program's OSC 52 while `set-clipboard` lets it), `imux __clip` reads the newest paste buffer (at most 4 MB) and writes it to the system clipboard with the code the explorer's Copy path uses (`fileops.CopyText`: `pbcopy` on macOS, `Set-Clipboard` through PowerShell on Windows and WSL, `wl-copy`, `xclip` or `xsel` on Linux, `IMUX_COPY_COMMAND` in tests). OSC 52 still goes to the terminal as before. Not when the server runs under SSH (`SSH_CONNECTION`): the clipboard that matters is the terminal's at the other end, which OSC 52 reaches; nor on a Linux with no desktop, where there is no clipboard tool. The engine still runs no `copy-pipe` command (i-mux-core's contract), so the hook, which both engines fire, is the way. | The owner could not copy a relay's link out of an SSH session in i-mux in macOS's Terminal, while copying out of an agent worked. |
| D122 | **Agents ask each other: the core and i-mux's MCP server** (added 2026-11-29, at the owner's request; M107; refines D102, which it replaces where they differ): **Targets:** `<project>/<agent>` or `<project>/<name>` (the project is the folder name the sidebar and the phone show), a pane's name, an agent name (the bus's rule: the one live pane in the caller's project, else on the server) or `%N`; an ambiguous target fails and lists the matches. **`imux ask <target> "<question>"`** and **`imux task <target> "<task>"`** (`--timeout`, default 10 and 30 min; `--json`) wait until the target is idle, record the time, and deliver the text as the bus does, tagged `[from <agent> <project>]` with one line saying an agent asks and its reply goes back. The reply is read from the target's own session file (`Discover` and `Load`, as a handoff does), not its screen: the last assistant text after the request, once the target is idle again (screen unchanged for `bus.idle_after` and its state not working); a target that starts to wait for its user's permission ends the wait with that said. A task's reply ends with `git diff --stat` of the target's folder. **Across projects** a request waits for the user, a menu on the target's client (Deliver / Refuse), unless `[bus] cross_project` is `allow` (`ask` by default; `off` refuses); within a project it goes at once (unless `bus.confirm`). The bus's limits hold (size, rate, never one's own pane); a task chain is at most two deep (the target pane carries `@imux_task_depth` until its reply is read). **`imux mcp serve`** is an MCP server over stdio (JSON-RPC 2.0, protocol 2025-06-18, older versions accepted) with four tools: `list_agents`, `ask_agent`, `delegate_task` and `get_reply`. A CLI starts it in its pane, so it knows its caller (`TMUX_PANE`). `ask_agent` and `delegate_task` wait at most 45 s (`wait_seconds`, up to 50) and else return an id while the server keeps waiting; `get_reply` returns the reply or still pending. So no CLI's tool timeout (Codex's 60 s by default) cuts a long task. i-mux never edits an agent's instruction files; the tools describe themselves. Every system: the bus's paste, the session parsers and the engine's options, the same on macOS, Linux and Windows. | Session files give the whole reply; a short wait with an id that can be asked again works under every CLI's tool timeout; the confirmation across projects keeps a prompt injection in one project from driving an agent in another. |
| D123 | **The MCP view: every CLI's MCP servers in one place** (added 2026-11-29, at the owner's request; M107): a rail item **MCP** (codicon plug; 🔌) opens a view listing the MCP servers of the installed CLIs as one table: a row per server, a column per CLI (✓ / –), user-level first, then the project's (Claude's `.mcp.json` and local ones, Copilot's `.mcp.json`, OpenCode's `opencode.json`), marked and read-only. Its first row is **i-mux agents** (D122): on or off per CLI. A row's menu copies it to the CLIs without it (one, or all), or removes it from one; **+ Add** takes a name and a command or a URL (and environment variables) for the CLIs chosen. **Reading** is from each CLI's own files, where each one keeps them (checked by running each installed CLI in an empty home): Claude `~/.claude.json` (`mcpServers`; `projects[<folder>].mcpServers`), Codex `~/.codex/config.toml` (`[mcp_servers.<name>]`), Copilot `~/.copilot/mcp-config.json`, Antigravity `~/.gemini/config/mcp_config.json`, OpenCode `~/.config/opencode/opencode.json` (`mcp.servers`), with the agents' home overrides of `config.toml` (D20) and `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `XDG_CONFIG_HOME`; never their `mcp list`, which connects to every server or starts a service. **Writing** is only through each CLI's own command, so each keeps its own format: `claude mcp add-json -s user` and `claude mcp remove -s user`, `codex mcp add|remove`, `copilot mcp add|remove`, `agy mcp add|remove`, `opencode mcp add --global`; OpenCode has no remove, so i-mux takes the entry out of `opencode.json` itself, after a backup and only when the file is plain JSON. What one CLI cannot hold is said, not forced (this Codex adds no URL servers). Environment variables and headers are copied as they are and never shown. `imux mcp ls [--json]`, `imux mcp add|copy|rm` and `imux mcp self on|off` do the same from a terminal. Every system: the same files under the user's home and the same commands, run with their arguments (no shell). | MCP servers set up in one CLI are missing in the next, while i-mux's point is moving work between CLIs; each CLI's own command is the one writer that stays right as their formats change. |
| D124 | **A menu's or a prompt's target is its own, and a failure shows** (added 2026-11-29, at the owner's request; M117): **Slots.** What a menu or a prompt acts on (the explorer's file, a skill, Source Control's branch, worktree or commit, the pane being renamed, a conversation, a machine, a worktree's agent, a web page) went through server-wide options (`@imux_file`, `@imux_skill`, `@imux_scm_arg` …) that its command read back when chosen; another menu, sidebar or client could set them meanwhile, so a confirmation could act on something else (a skill's Move to Trash did nothing in CI). Each menu or prompt now has a **slot**: the same options under a name of its own, `@imux_slot_<id>_<option>` (`tmux.Slot`), and every command it runs names it (`--slot <id>`), so it reads and writes only its own. Commands without `--slot` (bindings and menus of an i-mux still running from before) read the global options as before. A slot carries its creation time and slots over an hour old are removed when a new one is made. **Failures show.** Every command a binding, hook or menu runs is `imux --ui <command> …` (both the sh form and i-mux-core's argv form): its output still goes nowhere (run-shell would show it in the pane), but a failure is appended to `~/.imux/logs/ui.log` (time, command, error; the file kept under 256 KB) and, unless the command already said something (a message or a menu), shown as a message on the client it names (`--client`), else the current one. `imux doctor` lists the last ones. Every system: the same options in both engines, the same log under i-mux's home. | A confirmation must act on what it asked about, and an action that fails must say so; one shared option per kind of target and a silenced exit did neither. |
| D125 | **The end-to-end tests are steady and faster** (added 2026-11-29, at the owner's request; M117): a wait's time in e2e is scaled by `IMUX_E2E_SCALE` (CI sets 3, here 1), so a step that is quick on a free machine is not failed by a loaded runner; `make e2e` runs the tests in shards, separate `go test` processes in parallel (`E2E_SHARDS`, 3 by default; each test already has its own engine socket and home), and CI runs them as shards too. | TestSkillsInJobs and others failed only under load, holding back releases; five and a half minutes per run slows every change. |
| D126 | **The phone shows an agent's earlier conversation, and its project's files from the agent** (added 2026-11-29, at the owner's request; M118; refines D110, D119): **Earlier messages.** Claude Code and other CLIs draw on the alternate screen, where the engine keeps no scrollback, so "Earlier lines" (D110) gave an agent nothing. On an agent the button is **Earlier messages**: it opens a view of the agent's conversation read from its own session file (the pane's session as handoffs find it, `WS.Discover`, parsed by the same providers), newest at the bottom: the user's messages and the agent's answers, with the tools a turn ran named under it; the last 80 entries, each at most 8,000 characters (`imux __conversation --pane %N`, JSON; the phone's `conversation` op, for an agent pane only; hello says `conversation`). No session found: the view says so and offers the screen's earlier lines. A terminal keeps Earlier lines. **Files at hand.** The project's Files and Git were only behind a tap on the project's name: the agent's ⋯ menu offers Files, Git and Changes, and a project's header has a Files button. **The folder itself:** the project's folder was read with `display-message -t =<session>`, which names no pane in tmux or the engine and gave "": Files and Git showed an empty folder, and a closed project stayed open in the snapshots (offered back as interrupted); both read it with `=<session>:`. Every system alike: the session files are read where the CLIs write them on macOS, Linux and Windows; nothing runs on the phone. | The owner, on the phone, could not see what the agent said a moment ago, and did not find the files. |
| D127 | **A text file can be edited on the phone** (added 2026-11-29, at the owner's request; M118; refines D119, where files were read only): a text file of the project that the phone shows whole (valid UTF-8, no NUL, at most `MaxFileText`, 256 KiB) comes with its SHA-256 and an **Edit** button; Edit opens it in a plain text box (monospace, no autocorrect) with **Save** and **Cancel**. **Save** sends the text with the hash it was read with, in parts of at most 6,000 characters, never splitting one (a relay takes 64 KiB a request: `file-save` with an id, the part's index and the count; the parts kept per device for two minutes); the computer writes only when the file's hash is still that one, else answers 409 and the app says the file changed meanwhile (an agent wrote it): **Reload** (the edits go) or **Overwrite** (reads its hash again and saves). Only an existing file inside the project (`inside`: symlinks resolved, never `.git`), never from a phone that only watches; written to a temporary file beside it, its mode kept, then renamed over it. A file with CRLF lines is written back with CRLF (a text box gives LF). Same on every system: Go's rename replaces the file on Windows too. | The owner wants to fix a line from the phone without asking an agent; an agent writing the same file must not lose its work, nor the owner theirs. |
| D128 | **The engine is named for what it is: the old multiplexer's name is gone from i-mux** (added 2026-11-29, at the owner's request; M119; follows D87): i-mux has run only on i-mux-core since D87, yet its code, files, settings and docs still said the name of the multiplexer it used to run on. **Code:** the package that drives the engine is `internal/engine` (it was named after the old multiplexer), and every type, function, test and comment names the engine. **Settings:** the section of keys, sidebar, tabs, mouse and history is `[workspace]`; a config whose section has the old name is read as before, and the first `imux` command renames that header in the file (its keys and comments stay), unless the file already has `[workspace]`, which then wins. **Files:** the generated config is `~/.imux/engine.conf` (the old generated file is removed when it is written), the user's own is `engine.local.conf` (an old-named one is renamed to it, never overwritten). **Environment:** `IMUX_ENGINE_BIN`, `IMUX_ENGINE_SOCKET` and `IMUX_ENGINE_RECORD`; the old names are still read when the new are unset. **Messages and docs** say "the engine". What keeps the old word: names other programs define (the `TMUX` and `TMUX_PANE` variables the engine gives every pane, which agents and shells read; the `tmux-256color` terminal type), the engine's `-V` line it is compatible with, the readers of the old names above and the move of an old server (D87), each kept in one place; and history (released CHANGELOG entries, earlier decisions and milestones). Same on every system. | The owner: the word is no longer needed; a name that is not what runs misleads users and contributors. |
| D129 | **Deleting a skill leaves no link behind** (added 2026-11-29, at the owner's request; M120; refines D32): deleting a skill took its links (`.claude/skills/<name>`) away first and then moved its folder to the Trash; the Jobs view's refresh, which links every `.agents/skills` skill Claude's folder lacks (`skills.Sync`), could run in between and link it again, leaving a link to nothing once the folder had gone (seen as a flaky e2e under load, three runs in twelve). Now the links are found first, the folder goes, and then the links; and `Sync` takes back a link it made when the skill's `SKILL.md` is gone by then. Same on every system (links are made where the system allows them). | A deleted skill must not stay listed for Claude, and CI must not fail on a race. |
| D130 | **One phone page for every computer on a relay** (added 2026-11-29, at the owner's request; M121; refines D115, D117): each computer that uses a relay has its own room, `/r/<room>/`, and a phone paired with several had a page each. **The computers:** the pages of one relay share an origin, and the app keeps each pairing under its page's path (`imux-phone:/r/<room>/`), so every page sees the others; hello names its computer (`computer`: the host name without its domain), kept with its pairing. With more than one, the list's title is this computer's name with ▾: a tap lists them (this one marked) and opens the one picked, its own page, as it was. A computer reached on its own address (Wi-Fi, Tailscale) is another origin and is not listed there. **Installed app:** the manifest's scope is the folder above the page (`../`: `/r/` on a relay, `/` elsewhere), so the installed app moves between its computers without leaving its window; each page keeps its service worker. **Notifications:** a phone paired with several says so with its subscription (`many`), and each computer then adds its name to what it sends (a locked phone's too: the title is `i-mux · <computer>`). Each page talks only to its own computer: the computers' versions may differ. Same on every system. | The owner adds a second computer on the same relay; two pages and notifications that do not say which computer are hard to use. |
| D131 | **A project's file can be downloaded to the phone, and a PDF opened** (added 2026-11-29, at the owner's request; M123; refines D119, D127): a file the phone shows (text, a picture, or one it cannot show, a PDF or an archive) has a **Download** button, and a PDF an **Open** one too. The phone asks `download` (project, path): the computer reads the file inside the project as Files reads it (`inside`: symlinks resolved, never `.git`), at most 25 MiB (`MaxDownload`; larger is refused with 413 and the app says it is too large), and answers its name, its type (by its extension) and its bytes, sealed like every answer; a relay carries the answer in its usual parts. The app makes a file of it in the browser and saves it under its name, or opens it (the browser's or the system's PDF viewer). A phone that only watches may download too: it may already read the files. Same on every system; nothing is written on the computer. | The owner wants a project's files on the phone, not only to read or edit them. |
| D132 | **The phone and the relay trust less** (added 2026-11-30, at the owner's request after a security review; M124; refines D104, D115, D117, D119, D120, D130, D131): **A room is its computer's.** The computer makes a **room key** with its room (32 random bytes, kept in `relay.json`; one is made for a room set up before) and sends it with every connection (`X-Imux-Room-Key`, docs/RELAY-PROTOCOL.md). The relay keeps the SHA-256 of the first key a room was connected with (`<data>/rooms`, 0600) and from then on takes that room only with the same key, so another computer that holds the relay's secret can no longer take a room over (it is answered 409, and the relay logs it); a connection without a key (an older i-mux) still takes a room that has none, as before. A computer refused with 409 says so and that the relay must be connected again (relay off, then its link), which makes a new room. The protocol stays v1: older relays ignore the header and older computers do not send it. **The LAN only when it is the way in.** While a relay or Tailscale's https is set up, the phone server listens on 127.0.0.1 alone (the relay reaches it through the connection the computer dialed, Tailscale serve through 127.0.0.1); on every interface, in plain HTTP, only when neither is. It moves within seconds when either is set up or removed, without a restart, and the Phone popup shows the LAN's addresses only while it listens there. **Keys the page cannot read.** On a secure page (a relay's or Tailscale's https, localhost) the device key is imported into WebCrypto as a non-extractable AES-GCM key kept in IndexedDB, the app seals and opens with it, and the raw key is not stored; a pairing kept before as a raw key is moved when its own page opens (only its own: another computer on the same relay may run an older i-mux, whose page reads the raw key), and a moved pairing keeps `key` as the word `idb`, no key, so an older i-mux's page on the same relay, which lists only pairings that have a `key`, still lists that computer (found 2026-11-30: from a MacBook still on 0.83.0 the phone could not switch back). The list of computers (D130) asks a computer's page first (`HEAD`) and says the computer is away when the relay answers that it is not connected (503, or 404), instead of leaving for a page that cannot load, and offers to remove it from the phone (asked first: it may only be asleep), which drops its pairing and key there. Turning the relay off keeps its room and key aside (`relay-last.json`), so connecting the same relay again (its link pasted anew, as an update of the relay prints it) keeps the room and the phones' pages; another relay, or a room refused for another key, gets a new one (found 2026-11-30: relay off and its link again gave the computer a new room, its phones' old page then answered only that it was not connected). On a LAN's `http://` page, which has no WebCrypto, the key stays in localStorage with noble-ciphers, as before; a browser that refuses IndexedDB (some private modes) keeps it so too. What a web app cannot change, written down: its code comes from the computer through the relay (or the LAN), so whoever controls the relay's server, its name's DNS (sslip.io's operator, for a sslip.io name) or a computer holding the relay's link can serve a page that uses the keys while it is open; they can no longer carry the keys away. The relay is as trusted as the computer, and README, GUIDE and the relay's README say to give it a domain of one's own and a server kept for it alone. **Only a PDF opens.** A download's type is its content's: `application/pdf` when it starts with `%PDF-`, else `application/octet-stream`, never HTML, SVG or XML, whatever the name or a symlink's target; the app opens a file only when its type is `application/pdf` and saves anything else. **Pushes go to push services.** A push endpoint must be `https` on port 443 at a browser's push service, `fcm.googleapis.com`, `android.googleapis.com` or a name under `push.services.mozilla.com`, `push.apple.com` or `notify.windows.com`, never an IP address; it is checked when a phone saves it and again before each push, and no redirect is followed. A read-only phone may still subscribe: notifications are what watching needs. **No replay across a restart.** The guard also refuses a message sealed more than 5 s before the server started, so a message captured before a restart cannot be sent again after it within the minute its time allows (the nonces seen live in memory). Replies stay bound only to the device: an active relay could show stale screens, which the code it serves already leaves in its power. Every system: the relay's room keys are standard library and a file in its data folder on Linux, macOS and Windows (a rename over the file on each); the computer's side is the same everywhere. 127.0.0.1 works alike on macOS, Linux and Windows (and spares their firewalls' question about incoming connections); WSL reaches Windows through localhost forwarding (NAT) or the shared loopback (mirrored), and Tailscale serve already points at 127.0.0.1. WebCrypto and IndexedDB keys work in Safari (iOS 16.4 or later), Chrome and Firefox. The rest is Go with nothing per system. | A security review (2026-11-30) found that any computer holding a relay's link could take another's room, that the phone server stayed on the LAN in plain HTTP while a relay was in use, that a page of the relay's origin could read every pairing's key, that Open trusted a file's name, that a push could go to any host, and that a restart forgot the replays it had seen. Each change closes what it can with no new dependency and no change to how the phone is used; the code a relay serves cannot be pinned by a web page, so that trust is written down instead. |
| D133 | **The phone turns phone access off** (added 2026-11-30, at the owner's request; M125; refines D104, D117): a power button (⏻) at the top of the phone's list, beside ⋯, turns this computer's phone access off as `imux phone off` does, after a question that names the computer and says how it comes back: the setting is off (it does not come back when imux starts), a pending pairing is dropped, Tailscale's https is taken down when it was on (D120), and the server stops, so the relay's room and the LAN have nothing behind them. The phone cannot turn it on again, as nothing is left to answer it: it comes back from the computer (Phone → o, `imux phone on`, also over a remote session such as a VS Code tunnel). The command is `off`, sealed like every other; a read-only phone gets 403 and no button, a locked one must unlock first (D117). The server answers 204 before it stops; the app then says phone access is off and how to turn it on, and stops trying to reconnect until the page is opened again. On a page with several computers (D130) it turns off only the computer whose page it is. Every system: the server stops itself the same way on macOS, Linux and Windows, and Tailscale serve is taken down with the CLI found as in D120; the button is an inline SVG, not a font's glyph, so it draws on every phone. | The owner wants to close the computer to the phone from wherever he is, at night or whenever he likes, for safety: off is the state with nothing exposed, and the question first keeps a stray tap from locking him out until he is at the computer. |

| D134 | **Auto-approve reads the prompt under a long change, and says what it leaves** (added 2026-11-30, at the owner's request; M126; refines D112, D113): OpenCode draws what it asks about — a command, a code patch — between its "Permission required" header and its buttons, and the header was looked for only among the 12 non-blank lines above them: a long command or a big diff pushed it out of the window, and a prompt the owner could see on the screen, buttons and all, was left to him with nothing said (his words: sometimes, when code comes, or a long text asks approval, the one in the list is not approved). The lines above the choices are kept up to 50 now — a pane's screen — and the buttons are looked for among the last 6 lines, so a long change above does not hide the question. And when Auto-approve is on and a screen that asks the user something is not answered, the watcher writes one line to its log, once per screen and only once that screen held still since the watcher's last look (a screen still changing — an agent writing about permissions, "Allow once" in its text — is no prompt yet, and noting each change filled the log): the choices do not end the screen, or none of them holds one of the words — naming the pane, the agent and the words, so the owner's own word can be added where the words were the reason; OpenCode's colors saying another button is named too. Nothing of a screen is written, as before (D112). Every system: the same reading of the same captures, no new UI, no new process. | A prompt that stays with the user looks like a failure; a long patch must not hide OpenCode's header, and the log must say why no answer came, so the next one is fixed where it hurts — the words are the owner's (D113). |
| D135 | **Photos go through the relay** (added 2026-12-01, at the owner's request; M128; refines D115, D118): a photo from the phone (D118: a JPEG of at most 2048 px, base64 in a sealed message, about 0.5–1.5 MB a request) was refused by every relay, which took 64 KiB a request (`413`), and since D132 a computer with a relay is reached only through it: the phone sent no photo at all (found 2026-12-01 while trying the relay behind nginx). The relay takes `POST /r/R/api/upload` up to 17 MiB, what the computer reads for it (twice `MaxImage` and 1 MiB: base64 twice, and JSON), and every other request up to 64 KiB as before, by `Content-Length` and while reading. Not in parts as D127's file saves: a photo would be about 30 requests and an 8 MB one 300, against the relay's 20 a second per address; the relay still sees only a path and a length. A relay before v0.1.2 keeps refusing photos until it is updated (its install line, or its Docker image), and a proxy in front of a relay must let 17 MiB through (nginx: `client_max_body_size 17m`, in the relay's README). Every system: the change is the relay's alone, the same wherever it runs; i-mux is unchanged on macOS, Linux and Windows. | The phone's 📎 must work wherever the phone is, and with a relay it is everywhere; one request a photo is the simplest, and the relay's other limits stay. |
| D136 | **The phone's app comes from GitHub Pages; a relay carries only sealed messages** (added 2026-12-01, at the owner's request; M129; refines D115, D117, D130, D132): a relay passed the app's own files, and every room of a relay shares one origin (D130), so any page there runs beside the phone's keys: whoever held the relay's secret could connect a computer of their own whose page, once the phone opened it (a link they sent), used the keys of every pairing on that relay, and a relay's server, taken, could change the app itself (found 2026-12-01 while explaining the relay to the owner; D132 only stopped the keys from being read out). Each release now publishes `internal/phone/web` to GitHub Pages at `https://hamzayogurtcuoglu.github.io/i-mux/app/<vX.Y.Z>/`, kept for good (`app/latest/` and a stable `app/sw.js` are the newest's), and through a relay the QR code opens it there: `…/app/<version>/#c=<host>/<room>&p=<token>.<key>`, all after `#`, which no server receives (an https relay's address short and unescaped, a loopback test relay's in full, and the QR code at level L where M cannot hold it, so a relay's long name still fits). The version is the computer's release (`vX.Y.Z` of `X.Y.Z`, of git describe's `vX.Y.Z-N-g…`; `latest` for a build of no release and for Go's own stamp of a checkout, `vX.Y.(Z+1)-0.<time>-…`, which names a release not out yet); `IMUX_PHONE_APP` names another place for the app (tests, a fork). The app calls the computer's API across origins, at `<relay>/r/<room>/api/…`, with requests a browser sends without asking first (`GET`, and `POST` of a `text/plain` body, with no header of its own), so every relay forwards them as before; the computer answers its API with `Access-Control-Allow-Origin: *`: each answer is sealed for one phone or says only that it is refused, nothing uses cookies, and the relay drops `Origin`, so the computer could not tell which page asked anyway. The computer serves no app through a relay (anything over its relay connection, which the computer marks itself, since a taken relay could leave its own `X-Imux-Relay` off; the header counts from anywhere): a page asked for there gets `410` and a short page, in English and Turkish, saying to pair the phone again; a phone paired through a relay is marked so (`relay`), and through a relay only those are taken, so keys that a relay's own pages kept before are refused there (the owner forgets those phones, `f`). On the app's origin, one for every computer on every relay, each pairing is kept under its API's address (localStorage `imux-phone:<address>`, its key in IndexedDB under the same name), the last one used opens by itself, and the switcher (D130) lists them all; hello carries the computer's version, and an app of another version goes to that version's page when it is published, keeping the pairing. Notifications: a service worker per computer, `app/sw.js` with the scope `app/c/<room>/`, whose tap opens that computer's page. The page sets its own Content-Security-Policy (`connect-src 'self' https:`, and this machine's `http://` for tests) and does not run in a frame. On the LAN and with Tailscale (D120) the computer serves the app as before: no relay is in between there. Phones paired through a relay pair again once. Every system: the computer's side is the same Go code everywhere; the app runs in Safari (iOS, its home-screen app too), Chrome (Android) and desktop browsers, which all send these requests without asking first and keep one origin's storage from another's; GitHub Pages serves it over HTTPS. Trust moves from the relay to GitHub and this repository, where the computer's own program comes from already; the account keeps no other Pages site, which would share the origin. | The relay must carry messages it cannot read, not the program that holds the keys: with the app from a place the relay does not control, neither a relay's secret nor its server reaches the phone's keys. |
| D137 | **Notifications that say an agent finished, and answer a prompt from the notification** (added 2026-12-01, at the owner's request; M130; refines D117, D132, D136): the phone was told only when an agent started to need it. **Finished:** an agent that worked at least 30 s (`DoneAfter`) and then stopped (working to idle) is pushed too: `<agent> · <project>` and "finished" (a locked phone: `An agent finished`), with its pane, so a tap opens it; a phone turns it off in the app's menu (its subscription's `no_done`, sent again when changed). **Answer from the notification:** when an agent starts to need the phone and its screen ends in a permission prompt (`approve.Find`), the push carries the prompt's hash and two actions, **Allow** and **Deny**. Neither for a locked phone, nor for one that only watches, which get the plain notification. An action is sent by the service worker itself: the app keeps, beside the device key in IndexedDB, a record for the worker's scope (`ctx:<scope>`: the device id, its API's address and its key's name), and the worker seals `answer` (pane, yes or no, the hash) with that key as the page does. The computer answers only an agent pane, only while the prompt on its screen has the same hash (409 otherwise: it changed, so nothing is pressed), and never for a watching or locked phone: Allow presses the key Auto-approve would (`approve.Answer` with the approve words; OpenCode's button only when its colors show it highlighted), Deny presses Escape, which each CLI takes as no. When the action cannot be sent (no record, a raw key, offline, refused) the worker opens the agent as a tap does. Every system: the computer's side is the same Go code; actions show on Android and desktop Chrome, Edge and Firefox; Safari on iOS has no notification actions, so there a tap opens the agent as before. | Telling the phone that work is done, and letting it answer the common question without opening the app, is what the phone apps for coding agents do; i-mux had neither. |
| D138 | **Files open in i-mux's own editor, in a pane beside the agent, with tabs** (added 2026-12-02, at the owner's request; M131; replaces the popup editor of D27 and D45 as the default, which stays a choice): a file opened from Files, search, Go to File, the viewer's `v`, the explorer's menu, New File or MERGE CHANGES shows in an **editor pane** between the sidebar and the agent the sidebar follows (`split-window -h -b -l 55%` of that pane; `@imux_role` `editor`), not in a popup over everything, so the tree stays in sight. The editor is i-mux's own (`imux __editor`, `internal/editview` on `internal/textedit`) and works like VS Code's: a tab per file at the top (a click in Files opens a preview tab in italics that the next click replaces; an edit or a double click keeps it; ● unsaved, × closes), the file's path, line numbers, the current line, a scroll bar and a status bar; VS Code's keys (Ctrl+S, Ctrl+Z / Ctrl+Y, Ctrl+C / X / V with the system clipboard, Ctrl+A, Ctrl+F, Ctrl+G, Ctrl+W, Shift and Ctrl with the arrows…) and the mouse (click, Shift+click, drag, double and triple click, the wheel, the bar, the tabs). Later files go to the pane already there: the opener sets its `@imux_editor_open` and wakes it, with no process started. An open file an agent changes shows its new text at once when it has no edits, and saving over a change asks first; edits left unsaved when the pane goes are kept and given back (VS Code's hot exit). Files selects the file shown. Settings → Editor: **i-mux** (the default), micro, nano, Neovim, Neovim + Copilot; a chosen one opens in a popup as before. Colors for code follow (T131.2). The editor makes imux some 290 KB bigger (15.44 MB to 15.73 MB on Linux), past the 15 MiB size gate, and its colors add more: the gate is 16 MiB from v0.87 (the owner's choice, 2026-12-02). | The owner did not like the editor that opened, which covered the left panel (it looked closed) and had no tabs: "the Files view is a bit useless". VS Code's own editor (Monaco) is a browser component and cannot run in a terminal, and micro cannot be told from outside to open a file in a new tab: a tree that stays and tabs need an editor of i-mux's own. Written in Go inside imux it is the same on macOS, Linux, WSL and Windows, needs no download (micro's could be stopped by a proxy) and starts no process per click (20–270 ms each on Windows). |
| D139 | **The limits panel shows only readings that still hold, and what the CLIs report now** (added 2026-12-02, at the owner's request; M132; refines D25): **A reading that no longer holds is not drawn.** A Claude window whose reset time has passed is left out (D25 drew it at 0 %); when none is left, a dim line says when Claude last reported. Copilot's plan reading is the newest one by its own time (not the first session that has one), and once its reset date has passed it is not drawn either: a line says when Copilot last wrote it, what it was, and that `/usage` in Copilot shows it, because newer Copilot versions (1.0.115 and later, here) no longer write `quotaSnapshots` in their session files. Its figures carry no unit ("156600 of 200000 used"): on Copilot's AI-credit billing they are AI credits, on the older one premium requests, and the snapshot does not say which. **This month on this computer** (Copilot) counts only this month: AI credits from each model call's `session.usage_record` (`copilotUsage.totalNanoAiu`, 10⁹ per credit), and premium requests as the growth of each session's `session.usage_checkpoint` / `session.shutdown` total since the month began (a session resumed this month no longer brings its whole total). The files are read backwards until they leave the month, without loading the sessions (no `sqlite3` process per session). **Claude's spend limit:** behind a Claude gateway, Claude Code also reports `rate_limits.spend_limit` (`used_percentage`, `resets_at`; with a newer gateway `used_usd`, `limit_usd` and `period`); it is recorded with the windows and drawn as a bar with "$12.30 of $500". **The user's own status line:** with an API key or a gateway of one's own (`ANTHROPIC_BASE_URL`), Claude reports no window at all, and such a gateway often shows its budget in the status line instead. `imux __statusline` already runs that line (D25), so it keeps the first line it printed that has a percentage or an amount of money (colors removed), with its time, and the panel shows it while no Claude window holds. **Copilot's limit messages:** the watcher knows the rate-limit lines of Copilot's help (`copilot help limits`): the session's, the week's, the model's and the plain one are limits, "You've used over N% of your … usage limit" is a warning. | Owner's report (2026-12-02): the panel showed Copilot at 78 % "as of Nov 23" with its reset date (Dec 1) past, and Claude at "weekly 0 %" while Claude's own status line showed a weekly budget in dollars ("why did these break again?"). Copilot stopped writing its quota and moved to AI credits; the owner's Claude moved to a company gateway, which gives Claude Code no plan windows. An old number drawn as current is worse than none. The status line is what the user already reads: it costs no process (imux runs it anyway) and needs no code for any one company's gateway. The same on every system: files are read as before, and the status line runs through `sysx.UserShell` as before (sh, Git Bash or PowerShell). |
| D140 | **Search lives in the side panel, as VS Code's Search view** (added 2026-12-02, v0.88, at the owner's request; M133; refines D26 and D42, whose search popup goes): the rail's 🔍 shows a **Search view in the panel** instead of a 90% popup over the panes. It has a query box with Match Case (Aa), Match Whole Word (ab) and Use Regular Expression (.*), › for a replace box with Replace All, and ⋯ for "files to include" and "files to exclude" (VS Code's globs). Below them come the count and the results as a tree beside the agent; a match opens in the editor pane (D138) at its place, the match selected. Results come as you type (200 ms after the last key; a new search cancels the one before), from the files Search read before (git's list, else the walk, D63), several files at a time, every match of a line its own result, at most 10,000. **Replace** replaces one match, a file's or all of them, the last after a question in the panel. It replaces only the results shown, each checked against the file as it is now, and writes the file as the editor saves (D138); `$1` works as in VS Code (and the editor's Replace). Find in Folder… opens the view with the folder to include. The query and its options are kept per tab (`@imux_search`) and come back when the sidebar restarts. | The owner: the search "opens a huge popup, not like VS Code". It hid the agent and the editor, and the results went with it once one was opened. In the panel the results stay beside the editor while one goes through them, as in VS Code. Everything runs in the sidebar's process (goroutines, no process per search), so it is the same on macOS, Linux and Windows and costs no process start, slow on Windows (D89). Files are written through a temporary file renamed over them, as the editor does; on Windows a file another program holds open is written in place. Alt+C, Alt+W and Alt+R need the terminal's Option key as Meta on macOS, as in the editor; every toggle is a click too. |
| D141 | **A pane moves with the mouse, as an editor group does in VS Code** (added 2026-12-02, at the owner's request; M134; needs the engine's pane drag, i-mux-core's E20, C12.3 and C12.4): a pane's title, its border label ("Claude · opus", "Editor"), is its handle. Dragging it, the engine shows where the pane will go over the pane under the pointer: its left, right, top or bottom part (that pane splits there, the dragged one on that side) or its centre (the two swap); over a tab of the tab bar, the pane moves into that tab. The release moves it and it gets the focus; Esc, a release on the pane itself or outside any pane cancels. Dragging a border anywhere but on a title still resizes (the edge drag). The sidebar is neither dragged nor dropped onto; the editor pane, terminals and the "No agents" pane move like agents. The moves are the engine's own (`join-pane`, `swap-pane`, `break-pane`), so the sidebars, the tab names and the snapshots follow as after any change of the layout. | The owner: "can we move the windows with the mouse, anything anywhere, as VS Code does?". `prefix H/J/K/L` (D67) only swaps neighbours. The drag belongs in the engine: it follows the pointer with no process per motion (a process start costs 20–50 ms on Windows, D89), and the drop zone is drawn over the panes, which i-mux cannot draw from outside them. tmux 3.8 has nothing like it (its `move-pane -M` drags floating panes), so it is i-mux-core's own. It is the same on every system: the engine reads the mouse the same way on macOS, Linux and Windows (ConPTY reports drags); where a terminal reports no mouse, `prefix H/J/K/L` stays. |
| D142 | **The sidebar lists the open files, as VS Code's Open Editors** (added 2026-12-03, at the owner's request; M135, T135.1; extends D138): under AGENTS a section **OPEN FILES** lists every file open in the project's editor panes, in every tab of i-mux, one group per editor pane when there are two or more ("Editor 1", "Editor 2 · its tab"). A row is the file's icon (Files' icons), its name and its folder dimmed, in italics while it is a preview tab, ● while it has unsaved edits; the file shown by the editor used last is on the selection's background. A click shows the file in its editor (its tab of i-mux shown, the pane focused); × (on the row under the pointer, where ● was) closes it, the editor asking first when it has edits; a right-click offers Close, Close Others, Close Saved and Close All (in that editor), Copy Path, Copy Relative Path and Reveal in Files. The title's buttons save and close every open file (Save All, Close All). The section folds like the others, is there only while a file is open, and with too little room keeps its first rows and "+N more…" (a menu of the rest). It follows the editor at once: the editor records its tabs, now with which have edits, on its pane (`@imux_editor_files`) as soon as they change (not only once a second) and wakes the project's sidebars; the sidebars read them with the panes they read anyway, and hand their requests to the editor as files are handed over (`@imux_editor_open`, which now carries an operation: close, close-others, close-saved, close-all, save-all). An editor that has to ask (edits to keep or not, a file changed on disk) brings its pane into sight. | The owner: "I cannot see the open file anywhere": an editor pane sits beside one agent in one tab and says nothing in the others, and its tab strip shows only its own files. VS Code's Open Editors is where its users look. The sidebars already read every pane in one engine call, so the list costs no process and no call more; the editor's wake is the signal the sidebars already take (SIGUSR1; a named event on Windows), so it is the same on macOS, Linux, WSL and Windows, with no process per click (a menu's item starts imux once, as the explorer's do: 20–50 ms on Windows). |
| D143 | **Files open beside the agent, or in an Editor tab of their own** (added 2026-12-03, at the owner's request; M135, T135.2; extends D138 and D142): while i-mux's editor is the editor, Settings → Editor offers **Open files beside the agent** (the default: D138's editor pane in the tab whose sidebar or agent opened the file) or **Open files in their own tab** (`editor_open = "tab"`): the project gets one tab of i-mux, "📝 Editor", with its sidebar and the editor at full width beside it, as VS Code's editor area beside its chat. A file opened from anywhere (Files, search, Go to File, the menus, New File, MERGE CHANGES, OPEN FILES) goes to the project's editor (the one used last in the project, `@imux_editor_last`; else the Editor tab's; else any) and its tab is shown; with none, the Editor tab is made after the current tab, its sidebar on the view the file came from. Open to the Side splits the project's editor. The editor pane dragged into another tab (D141) stays the project's editor; the Editor tab, left with only its sidebar, closes as any tab does. The Editor tab never gets the "No agents" pane: its sidebar's target is the editor (its + starts an agent beside it); with its last file the tab closes (the project's only tab: "No agents", as D138). Snapshots record it (`editor_tab`) and a restore makes it again with its files, in its place among the tabs. | The owner: a file should open "where it can be found", in a tab of its own as VS Code shows its editor area. The editor beside the agent stays the default: it is what D138 made, and it shows a file beside the agent that changes it. Engine windows and options only, so the same on macOS, Linux, WSL and Windows; no process per file, but the editor's and the tab's sidebar's the first time. |
| D144 | **Files move with the mouse, as in VS Code** (added 2026-12-03, at the owner's request; M135, T135.3–T135.5; needs i-mux-core's E21, C12.6, `drag-item`; extends D138, D141, D142): **a file's tab dragged along the editor's tab strip takes the place of the tab under the pointer** at once (the strip scrolls at its ends; Ctrl+Shift+PgUp / PgDn do the same from the keyboard where the terminal passes them), and the order is kept with the tabs (OPEN FILES follows it, a restart keeps it). **Dragged off the strip, the file goes where it is dropped:** over its own editor's text the editor shows where (the half by the nearest edge, or the whole text); over another pane the engine does (as for a pane, D141), the drag being the engine's from there (`drag-item`). Dropped on an agent's or a terminal's centre, the file's path is typed into it as a pasted image's is (no Enter) and the pane gets the focus; on another editor's centre the file moves into that editor; on a side of any pane (its own editor's included) a new editor pane opens there with the file (VS Code's split editor), the file leaving the editor it came from (an editor left without files closes). A file of Files or a row of OPEN FILES dragged out of the sidebar goes the same way (it stays where it was). Esc, a release on the strip, on the sidebar or outside the panes does nothing more. Two editors side by side each keep their tabs; OPEN FILES groups them; a file opened from Files goes to the editor used last. | The owner: "files moved like VS Code's": reordering tabs, dropping a file on the chat, splitting the editor by dragging a tab to a side are what an editor's users do with the mouse. A program in a pane sees the mouse only over its pane, so a drop elsewhere needs the engine (its E21, C12.6: the drag a program starts, drawn and followed as a pane's, the drop reported to the program); everything else is the editor's own. The same on every system: the engine reads the mouse alike on macOS, Linux and Windows; the drop starts imux once (20–50 ms on Windows), the drag itself none. |
| D145 | **The tab bar scrolls like VS Code's tabs, from the window's edge** (the tabs from the edge superseded by D147: they start past the panel again, which takes the top rows) (added 2026-12-03, at the owner's request; M136, T136.1; supersedes D52; refines D48 and D91; needs i-mux-core 500bcaf: `pane-focus-in` when the current window changes, as tmux 3.8): the tabs start at the window's left edge, over the sidebar too (D52's blank over the sidebar is gone: the tabs take its room). **Tabs that do not fit never cover + or ⏻ Exit:** only the tabs are cut, and **‹** or **›** at that end of the strip shows that tabs are hidden there. **The wheel over the tab bar scrolls the strip a tab at a time** (the next tab's number lands right after ‹), without switching tabs; **a click on ‹ or › scrolls a page** (the tab cut at that end comes into sight, the first or about the last). Switching tabs another way (keys, the sidebar, +, closing one) shows the current tab, centred when the strip is cut; a click on a tab switches to it and leaves the strip where it is, but for bringing a tab cut at an end whole into sight (as VS Code does); ‹ or › clicked again quickly pages again. Elsewhere on the status line the wheel keeps the engine's default. | The owner: with many tabs they ran over Exit (the engine cuts a line's right part before its left one) and the tabs past the edge could not be reached with the mouse; the blank over the sidebar was room the tabs needed. VS Code's strip scrolls with the wheel and keeps the active tab in sight. Only engine formats and bindings do it (the engine's status list, §9.3 "Tabs"): no process per wheel notch, so it costs the same on macOS, Linux, WSL and Windows (where a process start is 20–50 ms, D92). |
| D146 | **The Agents view scrolls when its rows do not fit** (added 2026-12-03, at the owner's request; M136, T136.2; refines §9.3 "Sidebar v4" and D142): when the panel is short, blank rows go first, then the other projects' agents fold into one row each and OPEN FILES keeps three rows and "+N more…", as before; rows that still do not fit are no longer cut: PROJECTS, AGENTS and OPEN FILES scroll under a scroll bar (the wheel, the keyboard and a click on the bar, as the other views' lists, D42, D66), and "Continue this chat in" and the toolbar stay at the bottom. | The owner asked what happens when the panel has many rows: they were cut, so agents and projects past the bottom could not be reached. Every other view's list scrolls; the same code (`withList`) does it here, on every system alike. |
| D147 | **The panel reaches the top, the tabs stay beside it** (added 2026-12-03, at the owner's request; M137, T137.1; supersedes D145's tabs from the window's edge; refines D52 and D91; needs i-mux-core 6ad336f's `pane-over-status`, E22): the tabs start past the panel again, above the agent's pane (D52), with D145's scrolling, ‹ › and wheel; and the panel (the rail and its view) takes the top rows itself, as VS Code's activity bar and side bar: its first row is the screen's first row, beside the tab bar, and it has no label line (no "i-mux" over it). The engine draws the sidebar pane over the tab bar's blank and over its own border line; an engine without that option shows the panel as v0.90 did (the blank, then the label line). | The owner, after v0.91: "the tabs stay where they were; the panel and what it opens go up to the top". D145 had read "the top of the left panel is empty, is it needed?" as room for the tabs, and tabs over the panel looked wrong. Only the engine can give a pane the status line's rows: a program draws only in its pane, and tmux 3.8 ignores a pane's own pane-border-status for tiled panes (probed). The sidebar program, the status format and the clicks stay as they are, so it behaves alike on macOS, Linux, WSL and Windows. |
| D148 | **Claude Code starts in its fullscreen renderer in i-mux** (added 2026-12-03, at the owner's request; M138, T138.1): every Claude Code i-mux starts gets `CLAUDE_CODE_NO_FLICKER=1` in its launch spec's environment, so it draws on the alternate screen and takes the mouse: a drag selects in Claude and copies on release (its Copy on select), the wheel scrolls its conversation. Not when the user chose: `[workspace] claude_fullscreen = false`, `CLAUDE_CODE_NO_FLICKER` or `CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN` already in i-mux's environment, a `tui` key in Claude's user settings (`settings.json` in `[agents.claude] home`, `$CLAUDE_CONFIG_DIR` or `~/.claude`: what Claude's `/tui` saves, so `/tui classic` there keeps i-mux out from the next run on), and a pane's environment (D84), applied after it, sets its own value. On native Windows it adds `CLAUDE_CODE_ALT_SCREEN_FULL_REPAINT=1` too (unless set): the engine's panes are ConPTY's, which Claude's documentation says leaves stale fragments of incremental frames, and Claude turns it on for its own Windows background sessions. The user's settings files are not changed. Every system: an environment variable of the spec on macOS, Linux, WSL and Windows, with tmux and with i-mux-core (`imux __exec` sets the spec's environment before it runs the agent); no process or file write more, one read of Claude's settings per launch; WSL is Linux (its Claude runs in a pty, not ConPTY). A Claude already running keeps its renderer until it restarts. | The owner's friend got Claude's classic renderer (Claude picks fullscreen only for some users: those who started using it after 2026-05-06, or saved `/tui fullscreen`): Claude then leaves the mouse to the engine, whose copy mode a drag or a click after the wheel enters and leaves, so the pane jumped to the bottom instead of copying. With `/tui fullscreen` it worked as for the owner. i-mux reads agents' screens (state, the bus) from what is shown, which already works for Claude in fullscreen, the default for newer users. |
| D149 | **An agent's name is its own in its project** (added 2026-12-04, at the owner's request; M139, T139.1; refines §9.3 "Names" and "Named conversations"): two agents (or terminals) of one project never show the same name. Every place that names a pane goes through one step, `WS.SetName`, that compares the name with the project's other panes (its engine session, every tab; case and surrounding spaces ignored) and, when it is taken, gives the next free one: `backend` → `backend 2`, `backend 3`. That covers a rename (the sidebar's Rename…, `n`, `imux rename`, the phone), a name given in History or by `imux name`, a conversation picked in History that brings its name back, a new agent started with a name (the bus, `imux start`) and a restored snapshot; a rename that had to take another name says so in its message. Other projects may use the same names. A conversation is named only when i-mux knows it is that pane's: the pane's current run is found as Discover finds it (runs of the same agent in the same folder matched by start time, files and ids other runs claim left out), an earlier run only by the file or id its trail recorded, never by "the newest file in the folder"; a conversation two named panes both claim gets neither name. Every system: engine options and `state.json` only, as before. | The owner's friend named two Claude agents of one project differently, and suddenly both had the same name; History also showed the same name on many conversations. Naming the conversation of a run whose file was not yet known took the newest file of that agent in the folder, often the other agent's, so its name went to the other conversation, and the next time that conversation came back (History, a switch, `NameConversation`) the other pane took it. Nothing compared a new name with the project's others. |
| D150 | **Terminals come back with the project** (added 2026-12-04, at the owner's request; M139, T139.2; refines D75, which did not recreate them): a snapshot records every live pane that runs no agent and is not the sidebar, an editor or the "No agents" pane, with its name and the folder its shell is in (`pane_current_path`), and Restore last session (and opening a project with a snapshot) makes it again: a new shell in that folder (the folder of the project when it is gone), in its tab, at its place in the layout, with its name. A tab with only terminals comes back too. What ran in it (a dev server, ssh, a program's screen) is not started again, and its scrollback is not kept: the engine cannot tell a program the user wants back from one that must not run twice. A project whose tabs had terminals but no agent comes back with them instead of the "No agents" pane. Snapshots written before this have no terminals and restore as before. Every system: the engine's `split-window`, `new-window` and `new-session` with no command start its default shell, on macOS and Linux the user's login shell, on Windows i-mux-core's default shell, so nothing system-specific is added. | The owner quit i-mux and found the terminals open in their projects gone, while the agents and editors came back: D75 had left terminals out. A shell in the folder it was in, in the same place, is most of what a terminal was. |
| D151 | **Files open in i-mux's editor unless another is chosen; Vim is one of the choices** (added 2026-12-04, at the owner's request; M139, T139.3; refines D50 and D138): the default stays i-mux's own editor (`editor = ""`); Settings → Editor shows it first as **i-mux (default)**, without comparing it to another product, then micro, nano, **Vim** (new: `vim`, key `V`, `imux editor use vim`, installed with apt-get or Homebrew when missing as nano and Neovim are), Neovim and Neovim + Copilot. A config written before D138 still says above `editor` that "" means micro; that comment is rewritten once, when i-mux loads the config, to say what "" means now (the value and every other line kept). Every system: Vim is looked for on the PATH, as the other terminal editors are; without apt-get or Homebrew (Windows, other Linux) the row says how to get it, as for nano and Neovim. | The owner wants i-mux's editor to be what files open in, with Vim still there for those who want it; the menu called it "like VS Code", which the owner does not want written. Configs from before v0.87 told the user that an empty editor meant micro. |
| D152 | **Editors merge back, and the tab bar takes drops** (added 2026-12-04, at the owner's request; M140, T140.2–T140.4; refines D141, D143 and D144; needs i-mux-core's E23, C12.9–C12.11): **an editor's tab strip is a drop place:** a file's tab dragged from one editor onto another editor's strip moves into that editor at the place it is dropped (before the tab under the pointer, after it on its right half, last past the tabs), its unsaved edits with it; the editor it left closes with its last file, so two editors become one again. The engine draws the strip itself as the zone: editors set its `pane-drop-header 1` (a drop on a pane's first line goes to its centre) and `#{drop_x}` says where; the rest of an editor keeps D144's zones. **The tab bar takes files:** a file (an editor's tab, a file of Files, a row of OPEN FILES) dropped on a tab opens in that tab (in its editor, else in a new editor beside its agent) and the tab comes up; dropped on the bar outside the tabs (its blank part, the +), it opens in a new tab at the end of the bar: an editor at full width beside a sidebar as wide as the one it came from, an Editor tab (D143) from then on. From an editor the file moves (its tab there closes, its edits go with it); from the sidebar it only opens. **The tab bar takes panes:** a pane dragged by its label (D141) onto the bar outside the tabs becomes a tab of its own at the end of the bar, the engine moving it into a new window; `pane-moved` gives that tab its sidebar (an editor alone there makes it an Editor tab) and closes the tab it left when only its sidebar is left. On a tab it still joins that tab. The engine reports a drop on the status line to `__drop` as `#{drop_side}` `window` (`#{drop_pane}` that window's active pane, `#{drop_window}` the window) or `new`. Every system: the drags, zones and moves are the engine's, alike on macOS, Linux, WSL and Windows; a drop starts imux once (20–50 ms on Windows), nothing starts while dragging. | The owner: a file split off into a second editor "cannot be merged back": dropped on the other editor's tabs it made a third editor, since the strip is in that editor's top third, where the engine splits; in VS Code a tab dropped on another group's tabs joins it. And "if I take an agent and put it on the tab bar, it should open there as a new tab": the bar took only panes, and only on its tabs. The zones are the engine's to draw, over panes and the status line alike; i-mux decides what a dropped file does. |
| D153 | **An editor is named after its file** (its border label superseded by D185: it says where the file is) (added 2026-12-04, at the owner's request; M140, T140.1; refines D138 and D143): an editor pane's border label is the name of the file it shows (`main.go`), not "Editor", and an Editor tab is named in the tab bar after the file its editor used last shows, not "📝 Editor". Both follow the file shown: the editor sets its label as it records its tabs (D142), and the sidebar names its Editor tab as it names every tab, from the panes it reads anyway. Without sidebars (`sidebar = false`) a tab keeps the name of the file it was made with, as agent tabs keep theirs. A `#` in a file's name shows as `#`. Every system: engine options only. | The owner: the big "Editor" on the tab and above the editor says nothing that the editor does not show; the file's name, as VS Code's title bar shows it, says which file is there. |
| D154 | **Fork: a second conversation from an agent's, opened where the user says** (added 2026-12-04, at the owner's request; M141, T141.1–T141.2; builds T122.5): **⑂ Fork…** in an agent's menu (a right-click on its row in the sidebar), in the pane menu and on a conversation in History asks where the fork opens (right, left, below, above, a new tab: `PlaceMenu`'s places) and starts the same CLI there on a copy of the conversation; the original is left as it was, in its pane. `imux fork [--place right\|left\|down\|up\|tab] [--from-session <agent>:<id>] [--pane %N]` does the same. The source is the pane's current conversation (`CurrentConversation`) or the one picked in History; nothing to fork (no conversation yet) says so. Each agent forks as its CLI can, from `[agents.<id>]`: **`fork_args`**, a launch template with `{id}` (the source) and `{uuid}` (a new id), for a fork from the command line (Claude Code `--resume {id} --fork-session --session-id {uuid}`, so the fork's id is known at once; Codex `fork {id}`); else **`fork_command`**, typed into the CLI once it has resumed the source with `resume_args` and its screen is still (Copilot `/fork`, which forks the session and switches to the fork); else **a summary**: a new conversation of the same CLI seeded with i-mux's handoff of the source (OpenCode, whose fork is only in `mini`, `run` and its server; Antigravity, which has none), and the menu says so ("Fork (summary)…"). Copying a CLI's session files under a new id is not done: they are its own formats (Copilot's `session.db`, OpenCode's database, Antigravity's state), which change between versions. The fork starts in the source pane's folder and environment (D84; none from History) and is named after the source (`<name> ⑂`, or `<CLI> ⑂`, made unique by `SetName`, D149). Its trail entry records the conversation it forked (`fo`); a run whose new id is not known yet (Codex, Copilot) is discovered as a resumed run's fork (`forkOf`, now also by write time, the source left out) and is never taken for the source; an id given up front (Claude) is used as it is. History marks forks with ⑂: the state keeps each fork's origin (`forks`, conversation → the one it came from), filled when the fork's id is known (at launch for Claude, else when History reads the panes, as names are, D149), so the fork and its source, whose first request is the same, are told apart. Every system: CLI arguments in the launch spec and keys sent by the engine (`send-keys -l`), the same on macOS, Linux, WSL and Windows, tmux and i-mux-core; one process per fork, as a split. Unverified here: Codex (not installed) and Copilot's `/fork` typed by i-mux (the CLIs are not run in tests); both are config, which the user can change. | The owner wants what every CLI calls fork, from the sidebar: "keep the context, open another agent, ask where, and the history all there". History's "Resume in a new pane" opened the same conversation in a second pane, two CLIs writing one session; a fork gives the second pane a conversation of its own. |
| D155 | **Remote: one place for reaching this computer from elsewhere and for the other computers** (added 2026-12-04, at the owner's request; M142, T142.1; refines D74 and D104, and renames the Phone): the rail's **Phone** becomes **Remote** (its place above Limits; the remote-explorer icon, 📡 with emoji icons) and opens a view in the panel instead of a popup; the rail's other **Remote** item (D74's SSH machines) goes, and its machines move into that view. The view has two sections that fold: **THIS COMPUTER** — on its title row a pill that says **On** or **Off** and turns access on or off with a click; under it how devices reach it (through a relay, connected or not; Tailscale's https; this Wi-Fi only; or that nothing can while it is off), each paired device (📱 or 💻 from its name, when it was last seen, "read only"; a click opens its menu: Read only on or off, Remove…), **+ Connect a device…** (the Connect dialog, D156) and **Connection settings…** (the same dialog on its Connection page) — and **OTHER COMPUTERS**, D74's machines as before, with **+** to add one. The badges D74 put on the Remote icon (agents working on a machine, one that needs you) stay on it. The command is `imux remote` (every subcommand of `imux phone`, which stays as a hidden alias so scripts keep working); the words users read say "device" and "Remote" where they said "phone". The server, its files (`~/.imux/phone/`), the pairings, the relay protocol and the app's address do not change, so every paired device keeps working. The view reads the server's record, settings, relay state and devices from those files when the sidebar gathers (no process, no network); Tailscale is not asked there. Every system: files and the engine's menus, as for the machines; on Windows the machines are D97's. | The owner: the app is not only for a phone (a link opens it on another computer, D157), and two rail items named for the same idea, Phone and Remote, were one too many. A view keeps the state in sight, as the machines' did, instead of a popup that showed it only while open. |
| D156 | **The Connect dialog: a QR code and a link, as a dialog, not a list of letters** (added 2026-12-04, at the owner's request; M142, T142.2; replaces D104's Phone popup): **+ Connect a device…** opens a dialog in a popup with two pages, chosen by tabs at its top (a click, or Tab): **Connect** — turns access on when it was off and makes a pairing, then shows the QR code in the middle, under it "Scan it with a phone, or open the link in a browser on another computer", the link in a box (cut in the middle when it is wider than the box; Copy takes it whole), the way it goes (relay, Tailscale's https, Tailscale, this Wi-Fi) and the time left (the pairing's two minutes, counting down), and buttons: **Copy link**, **New code** and **Close**. When a device pairs, the dialog says "✓ Connected: <name>" in green and closes a second and a half later; when the code runs out it says so and offers New code. **Connection** — access On/Off; the relay (its address and state, **Connect a relay…**, which asks for the link imux-relay prints in a field of the dialog, and **Disconnect**); Tailscale's https (**Turn on** / **Turn off**, the slow part in the background with "Working…", its error under it); and the devices, each with **Read only** and **Remove** (asked again before it goes). Everything works with the mouse and the keys (Tab and the arrows move between buttons, Enter presses, Esc closes or leaves the field), in the theme's colors, with the frame and the buttons of i-mux's other dialogs (D84, D61). Copy link puts the link on this computer's clipboard (fileops, as the editor's Copy). The dialog is `internal/remotedialog` and only draws and asks; `imux remote` does what it asks through the functions it is given. Every system: the same popup and clipboard as the editor's, on macOS, Linux and Windows; the QR code is half blocks (`internal/qr`), which every terminal i-mux supports draws. | The owner found the Phone popup "very bad, not designed": a page of text where a letter and Enter did each thing. A pairing is the one moment a user looks at it, so it gets the code, the link and the time left, and nothing else. |
| D157 | **The app on another computer: the link, a wide layout and the keyboard** (added 2026-12-04, at the owner's request; M142, T142.3; refines D104 and D110): the pairing link opens the same app in any browser, on a phone or on another computer, and pairs it the same way (the token and the key in the fragment, two minutes, once); nothing about pairing changes. On a screen at least 900 px wide the app shows the agents' list as a column on the left and the agent's screen beside it, the agent watched marked in the list, instead of one view at a time; narrower, it is the phone's app as before. In the wide layout a click on the screen gives it the keyboard ("Typing into the pane" shows): what is typed goes to the pane as it is typed — text in order, Enter, Backspace, Delete, Tab and Shift+Tab, Esc, the arrows, Home, End, Page Up and Page Down, and Ctrl with a letter — gathered for 25 ms so a fast typist sends few messages, sealed as every message is; Esc twice, or a click outside, gives the keyboard back to the page, and Ctrl+V pastes the clipboard's text. The server takes those keys too (its list of keys grows by Home, End, PPage, NPage, DC and C-a … C-z), still only as `send-keys` arguments, never through a shell, and still refused for a read-only device. The message box stays under the screen, for a longer message. Every system: the browser's; the computers i-mux runs on change only in the keys the server allows. | The owner wants to open the link on another PC, not only scan it with a phone. The app already pairs any browser; on a wide screen it wasted the space and, without the keyboard, made a PC user type in a box. |
| D158 | **Remote says one thing per row, and the code fits** (a code too tall drawn smaller first: D189) (added 2026-12-04, v0.96.1, at the owner's request; M143; refines D155 and D156): in the Remote view the line under THIS COMPUTER only says how devices reach it (no click); the title's button is **+ Connect a device** (as the other views' **+**), and the last row is **Access settings…**, the dialog's second page, renamed from Connection so it is not read as connecting a device (Turkish: Cihaz bağla / Erişim ayarları). That page starts with a line saying what it is for and that a new device is connected on the other page. The Connect page puts the QR code first, right under the tabs, and the link under it: for a screen the code is made at level L (`qr.EncodeCompact`, the smallest version; a relay's link goes from 53 to 49 modules) with a 2-module light border (`Code.TerminalQuiet`), and when the popup is short the page drops, in turn, the blank rows and the sentence about scanning, the link's box (the link on one line), then the keys' hint, before it gives up the code (only then it says the window is too small). The popup is 95% of the window's height. A printed code (`imux remote connect` in a terminal) keeps level M and the 4-module border. Every system: drawing only. | The owner clicked "Off: no device can reach it" and got the same page as Connection settings…, and could not tell Connect a device from Connection settings (in Turkish they read almost alike). On their screen the relay's code (31 rows with the rest under it) did not fit the popup, so only the link showed: a code on a screen is clean, so it needs no level M, and two modules of white around it are enough for a phone's camera. |
| D159 | **THIS COMPUTER labels its parts: CONNECTION and DEVICES** (added 2026-12-05, v0.96.2, at the owner's request; M144; refines D155 and D158): under THIS COMPUTER the view shows a small heading **CONNECTION** (BAĞLANTI) over one row that says what reaches this computer — "Relay · <host>" with its state on the right (● connected in green, connecting in yellow, refused in red), "Tailscale (https)" or "This network, Tailscale" with ● ready, or "○ Off: no device can reach it" — then a blank row and **DEVICES** (CİHAZLAR) with their count, the devices under it or "No device connected", then Connect a device… and Access settings…. The headings take no click. Every system: drawing only. | The owner found the relay's line and the devices "side by side, not understood": nothing said which row was the way in and which were devices. |
| D160 | **A guest: a pairing for someone else, agents only, watching first** (added 2026-12-05, at the owner's request; M145, T145.1; refines D104, D119 and D156): the Connect dialog asks who the code is for — **This device or one of mine** (as before: everything a paired device may do) or **Someone else** — and `imux remote connect --guest` makes the second. A guest's pairing (`Pending.Guest`, then `Device.Guest`) starts read only. The server shows a guest the projects and their agents only (no terminals, no project pane to start one), and refuses it everything else: terminals, files, downloads, git, changes and diffs, actions (switch, new, rename, close), Auto-approve, turning access off; hello tells it so (no CLIs, no changes, no folders). It may watch an agent, read its earlier messages (`conversation`) and, once the owner allows control (the device's menu, or Access settings), type to it and answer its prompts. A device made read only, or allowed control, while it is connected gets a new hello at once (the phone's app and a linked i-mux follow it without reconnecting). In THIS COMPUTER's devices a guest shows "guest". Every system: the server's checks, the same everywhere. | The owner wants to hand a link to someone else's i-mux (D161). A paired device could do everything the owner can, terminals and files included; another person's should see the agents and only drive them when the owner says so. |
| D161 | **Linked computers: another i-mux, reached with its link, in OTHER COMPUTERS** (added 2026-12-05, at the owner's request; M145, T145.2–T145.4; builds on D104's protocol, D115's relay, D73's machines): i-mux pairs with another computer's i-mux as its phone app does, from the link that computer's Connect dialog shows (a QR code's link: `http://<ip>:<port>/#p=…`, Tailscale's `https://…/#p=…`, or a relay's app link `…#c=<host>/<room>&p=…`). **Adding:** OTHER COMPUTERS' **+** offers **Over SSH…** (D74) and **With a link…**, a dialog with a field for the link; `imux peer add <link>` does the same. i-mux posts the token to the computer (`/api/pair`, through the relay's `/r/<room>/` for a relay link), keeps the device id and key in `~/.imux/peers.json` (0600) under the name the computer gives in its hello (`computer`, made unique), and never sends the key anywhere: every message is sealed with it (D104). **Following:** the watcher keeps one long poll per linked computer (`/api/poll`, sealed; the same messages as the app's stream, which passes any proxy), turns its projects and agents into a machine's state (D73: `~/.imux/peers/<name>.json`), dims it with its reason when it cannot be reached (offline, refused: removed there, or access off), retries every 10 s, and notifies its agents' questions and finished work as a machine's. **The view:** linked computers are listed under OTHER COMPUTERS with 🔗 and their state, their projects and agents under them, as machines are; a click on an agent opens it in a tab here (below). Right-click: **Disconnect** (stops following it and closes its tabs; the pairing is kept, **Connect** follows it again without a new link) and **Remove…** (forgets the key: a new link is needed). Closing i-mux or disconnecting leaves the other computer's agents running; the other side removes or limits the pairing from its own devices (D155) whenever it wants, which shows here as refused. `imux peer ls|connect|disconnect|rm <name>`. Every system: Go's HTTP client (with the environment's proxy), files and the engine; nothing system-specific. | The owner wants to reach someone else's i-mux from their own, with a link handed over safely, and to leave as easily. The phone's protocol already carries everything sealed through a relay, Tailscale or a LAN; i-mux needs only a client of it. |
| D162 | **A linked computer's agent in a tab: its screen, the keyboard** (added 2026-12-05, at the owner's request; M145, T145.4; refines D161): opening a linked computer's agent makes a tab running `imux __peer-view <name> <pane>`: a status line on top (🔗 the computer · the project · the agent · its state, and "watching only" while the pairing is read only), and under it the agent's screen as the other computer sends it (D104's `screen`: `capture-pane -e`, refreshed while it changes, at most 4 a second), its last rows and first columns when it is larger than the tab. Everything typed goes to the agent as the browser's keyboard does (D157): text in order and Enter, Backspace, Delete, Tab, Shift+Tab, Esc, the arrows, Home, End, Page Up and Down, Ctrl with a letter, gathered for 25 ms; a paste as text; refused keys and a read-only pairing say so on the status line. **The screen is untrusted:** only SGR sequences (colors and styles, `ESC [ … m`) are kept; every other escape and control character is dropped before it reaches the terminal, so another computer cannot set the clipboard, the title or anything else here. Ctrl+Q or closing the tab ends it. Every system: the engine's tab and the terminal's raw mode (sysx), as the editor's. | Watching an agent and answering it is what the owner wants from a linked computer; a terminal of its own would be more than a guest gets (D160) and than the protocol carries. |
| D163 | **A copied link outlives its dialog; the phone server follows an update** (added 2026-12-05, v0.97.1, at the owner's request; M146; refines D104, D156 and D161): **The link.** Closing the Connect dialog drops its code only when the code was never copied: once **Copy link** took it, it stays valid for the rest of its two minutes, once, whether the dialog is open or not, so it can be sent to someone and the dialog closed, or pasted into this computer's own With a link… (which needs the dialog closed first). A link that is no longer valid is said so in words (used, expired, or dropped with its dialog) instead of a bare "refused". **The server.** The phone server records its i-mux version in `server.json`; when imux starts, or access is turned on, and the server running is another version's (an update installed while it ran, or one from before this), it is stopped and started again from the new binary: phones reconnect by themselves. **Devices are written one at a time.** Every change to `devices.json` (a pairing, Remove, read only, a lock, notifications, and the time a device was last seen, which the server writes at each of its messages) reads and writes the file under a lock (`devices.lock`, `sysx.Lock`, waited for), so the server and `imux remote` never undo each other: a device removed while it polled could come back when the server wrote its last-seen time over the removal. Every system: the same file and `sysx` signal as `StopServer`; `sysx.Lock` is flock on macOS and Linux and LockFileEx on Windows. | The owner copied a link and pasted it into their own i-mux's With a link…, closing the Connect popup to get there: the code was gone, and the answer was "refused". The server from the morning, started before the update, still ran the old code, so a fix to the server would not have reached it until the next reboot. |
| D164 | **Removing a device ends what it has open, at once** (added 2026-12-05, v0.97.2, at the owner's request; M147; refines D104 and D163): the server reads the device again each time it looks for something to send a device (every 250 ms on a stream, the same on a waiting poll); when the device is gone (removed in THIS COMPUTER, Access settings or `imux remote forget`), its stream ends and its waiting poll is answered 401 "not paired", so it sees nothing more: no screen, no agents, no hello. "Gone" is a devices file read whole that does not have it; a read that fails (Windows refuses to open a file another process is replacing, as the server does at each message for the last-seen time) keeps the device as it was until the next look, a quarter of a second later. The phone's app and a linked i-mux then find the pairing refused when they connect again. Turning access off already stops the server. Every system: the server's own check. | The owner removed a friend's browser from the devices: its commands were refused from then on, but the stream it had open went on sending the owner's screens, as the server took a device it could no longer find for the one it had when the stream began. |
| D165 | **Linked computers live in the Agents view; Remote only manages them** (added 2026-12-05, at the owner's request; M148; refines D161 and D162): **Agents.** Under this computer's projects, each linked computer has a section of its own: its title "🔗 <name>" with its state on the right (● connected, or dimmed with why not; it folds), then its projects (📁 the name, ⎇ the branch) and under each its agents and, when the pairing may see them (not a guest's, D160), its terminals, drawn as this computer's agents and terminals are. A click opens one in a tab (D162); a right-click on an agent or a terminal offers **Open in a tab** and, when the pairing may act (not a guest's, not read only), **Close…** (asked again); on a project, **New terminal** (the other computer's own command: a terminal in a new tab there); on the title, Connect / Disconnect / Remove… (D161). A computer removed is gone from the view; a disconnected one stays as its dimmed title until it is connected again or removed. **Remote.** OTHER COMPUTERS lists a linked computer as one row (🔗, its name, its state), whose click is that menu; SSH machines keep their tree there (D74). **Tabs.** A linked computer's tab keeps this window's left panel (the window is not marked sidebar-off, as a machine's tab is, whose own i-mux draws one). Several tabs of one computer may be open at once: each tab's stream names itself (`s=<id>` on `/api/events`, `stream` in its `watch`), and the server keeps a watched pane per stream (an older server keeps one per device, so its tabs show the same pane until it is updated). Every system: the sidebar's drawing and the engine's menus; nothing system-specific. | The owner wanted the other computer's projects where their own are, with terminals and what else the pairing allows, and Remote for connecting and leaving only. Opening one of its agents took the left panel away, as a machine's tab does on purpose, which made no sense for a linked computer. |
| D166 | **The binary's budget is 24 MiB, measured on Linux everywhere** (added 2026-12-05, after v0.98.0, at the owner's decision; M149; refines §17 and D138): the stripped `imux` (`-trimpath -s -w`) may be up to 24 MiB (25,165,824 bytes); it was 16 MiB from v0.87 (D138) and 15 MiB before. `make size` builds the Linux amd64 binary to measure it, whatever the system it runs on, so `make ci` here checks what CI's size job checks (it measured this system's own binary, which is smaller on macOS). The gate stays a budget, not a technical limit: it keeps downloads and updates light and catches a heavy dependency (D13) added by mistake. Every system: Go cross-builds the Linux binary from macOS, Linux and Windows alike. | v0.98.0's Linux binary was 16,785,568 bytes, 8 KB over 16 MiB, with the linked computers (D161–D165); `make ci` here passed, as macOS's binary is 15.3 MB. The owner chose 24 MiB: room for what is planned, and still a warning against a dependency that doubles it. |
| D167 | **A view of another computer is no terminal** (added 2026-12-06, at the owner's request; M150; refines D119 and D165): a pane that shows another computer (a linked computer's tab, `@imux_peer`, D162; a machine's tab, `@imux_remote`, D73) is listed neither by the phone server among a project's terminals nor in this computer's AGENTS: the phone's app, a linked i-mux and the sidebar leave it out. Opening it from there showed the view of the view, a new tab each time, when a computer was linked to itself, and called it a terminal in the sidebar. The tab stays in the engine's tab bar, named "🔗 the computer · the agent". Every system: the engine's pane options, read with the panes as now. | The owner linked their computer to itself to try it: the linked computer listed its own tab, "imux", as a terminal, and a click opened another tab showing that one, and so on; this computer's AGENTS showed the tab as "Terminal". |
| D168 | **A linked computer's project, whole: its window as it is there** (added 2026-12-06, at the owner's request; M151; refines D162 and D165, uses i-mux-core's E19): opening a linked computer's project (a click on its 📁 row) or one of its agents or terminals makes a tab running `imux __peer-attach <name> <session> [<pane>]`, which shows the other computer's own window for that project, drawn by its engine as on its own screen: every pane and its layout, its tabs, its left panel with Agents, Files, Git and Remote, the conversation history and **Continue in**, menus and the mouse. **There:** the phone server attaches a client of its engine whose terminal is a stream (`engine.Attach`, E19: no PTY, the same on every system) to the project's session at the tab's size, the agent's or terminal's pane selected first when one was clicked, one per named stream (D165): `term-open` (session, pane, columns and rows), `term-in` (the bytes typed, at most 64 KiB a message), `term-size`, `term-close`; its output comes on that stream as `term` messages (the bytes, base64), sealed as everything is (D104), at once when there is some, and `term-end` with the engine's reason when the client ends (detached there, the project closed). The client ends with its stream, with the device's removal (D164) and when the server stops; output not taken (more than 8 MiB) ends it. A guest may not (D160: agents only); a read-only pairing sees the window and its typing is refused. Hello says `term` when the server can. **Here:** the tab passes everything typed and the mouse to the other engine as they come (gathered for 10 ms, in order) and its size when it changes; the window is marked sidebar-off, as a machine's tab (D73): the other computer's own left panel is in it, two would only take room; i-mux's keys without the prefix go on to it (`@imux_remote`). **The output is untrusted:** a filter that keeps state across messages passes text and the screen's own sequences (CSI except window operations `t`, the cursor and mode sequences, character sets) and drops OSC (title, clipboard, links), DCS, APC, PM, SOS, C1 controls and window operations. Its own detach key there, or the project closed there, ends the tab; a dropped stream reconnects and attaches again. A computer whose hello does not say `term` (an older i-mux) and a guest's pairing keep D162's single screen. **Sizes:** the other engine's windows follow its latest client (`window-size latest`), as with a machine's tab: while it is typed into here, its windows take this tab's size, and its own screen's again when it is used there. **One current window:** the engine keeps a session's current window for all its clients, so selecting the clicked agent's window there moves the owner's screen to it too, as a second client of a session always does; a computer linked to itself shows, in a project opened without an agent selected, the tab itself (a mirror), which opening it from an agent avoids. Every system: E19's stream client on the server, the terminal's raw mode and resize signal (sysx) here, as D162's tab. | The owner opened a linked computer's project and saw a single agent's screen: no layout, no git, no Continue in. The engine can already attach a client over a stream for this (E19); showing the other window itself, rather than rebuilding each of its views here, makes it the same as being there, and stays the same as i-mux grows. |
| D169 | **This computer linked to itself never opens a project whole** (added 2026-12-06, v0.99.1, at the owner's request after v0.99.0; M152; refines D168): a linked computer is this one when its pairing is one of this computer's own phone server's devices (the device id i-mux was given is in this computer's `~/.imux/phone/devices.json`); for it, a click on an agent or a terminal opens its screen alone (D162) beside the left panel, a click on a project opens its menu, and the menus offer no "Open the project". Another computer is unchanged. | The owner linked their computer to itself and clicked one of its agents: D168's stream client attached to the very project the click was made in, and as the engine keeps one current window for all of a session's clients, the new tab became that window, so the tab showed itself (nested borders, the dotted area beyond the window's size) and the left panel was gone. A grouped session would keep a current window of its own, but every list of panes would see its panes twice; telling this computer apart is exact and costs nothing. |
| D170 | **A new agent for a linked computer's project: there, or here on its files** (added 2026-12-06, at the owner's request; M153; refines D165, builds on D122's MCP server): a linked computer's project's menu has **New agent…**, which asks where: **There, on <computer>** — one of its installed CLIs (its hello's `clis`), started by its own command (`act new`, D116) with its account, as its own user would start it — or **Here, on its files** — one of this computer's installed CLIs, with this computer's account, working on the other computer's project. A pairing that may not act (a guest's, read only) gets neither. **Here** starts the CLI in a folder of i-mux's own, `~/.imux/remote/<peer>/<project>@<peer>` (a project of its own in the sidebar, named so), which holds no project file: only `.imux-remote` (the computer and its session) and `AGENTS.md`, `CLAUDE.md` and `GEMINI.md` saying that the project is on that computer and is reached with the `remote_*` tools, never with the local file tools, as this folder is empty (the one exception to "i-mux never edits agents' instruction files", D102/D122: these are i-mux's own, in its own folder, never a project's). i-mux's own MCP server (D122), which i-mux registers in that CLI first when it is not (as Settings' "i-mux tools" does), finds `.imux-remote` in its working folder, only under `~/.imux/remote/`, so a file in some repository can never point an agent at a linked computer, and then offers four tools more: `remote_list` (a folder of the project), `remote_read` (a text file, up to 256 KiB, from a line), `remote_write` (a text file, created or replaced, its folders made) and `remote_run` (a command run in the project's folder by the other computer's shell, `sh -c` or `cmd /C`, with a timeout of 120 s by default and at most 600 s, its output and exit code, the output cut to 64 KiB). **There**, the phone server answers them as `rw-list`, `rw-read`, `rw-write` (in parts of at most 32 KiB, as a relay takes 64 KiB a request; the parts of one write are put together, then written beside the file and renamed over it) and `rw-exec`; every path stays inside the project, symlinks resolved, `.git` out of reach (D119); a guest may do none of them, a read-only pairing lists and reads only. Every system: the server runs `sh -c` on macOS and Linux and `cmd /C` on Windows (a build-tagged file), and the folder and the MCP server are the same everywhere. | The owner wants to use this computer's agents, with this computer's subscriptions, on another computer's project, for every CLI. Handing a CLI's sign-in to the other computer works for one CLI at most and copies credentials; every CLI i-mux runs takes MCP servers, and i-mux's own is already there. An empty folder keeps a CLI's own tools from touching anything here when it reaches for them by habit. |
| D171 | **The phone server follows a new binary at once; a linked project's + asks for a new agent** (added 2026-12-06, v0.100.1, at the owner's request; M154; refines D163 and D170): **The server.** With D163 the phone server was restarted only when imux started in a terminal or access was turned on, so an install (`make install-local`, `imux update`) left the old server answering: a linked i-mux's `remote_*` tools got 400 from a server that did not know `rw-*` yet. Now the server notices a new executable as the watcher and the sidebars do (`selfexec`: another file at its path, complete, written more than a second ago, looked at every 5 s): it stops as when it is told to (event streams end, the relay and Tailscale's serve stop, the listener closes) and starts again with the new binary, the same arguments; phones and linked i-mux reconnect as after any drop. A peer's answer of 400 to `rw-*` says that computer's i-mux is older and is to be updated. **The +.** A linked computer's project row in Agents has a + on its right when the pairing may act (connected, not a guest's, not read only, a pane to start in): a click is New agent… (D170), as the right-click menu's item. Every system: `selfexec` replaces the process on macOS and Linux and runs the new binary from this one on Windows (sysx.Exec), as for the watcher; the + is drawn as the sidebar's other + buttons. | The owner did not know the right-click menu was there, and its New agent… failed with 400 after the update because the server still ran the version before. |
| D172 | **The last tab's × keeps the project; a here agent's folder is not offered to linked computers** (added 2026-12-06, v0.100.2, at the owner's request; M155; refines §9.3, D165 and D170): **The ×.** Closing the last tab with the tab bar's × (or `imux __close-tab`) no longer closes the project: its agents, terminals and editors stop and the tab keeps one pane, the "No agents" pane, as closing the project's last agent already did; the project leaves only with its own **Close** (Projects' menu, `imux close`). The confirmation says so. **The mirror.** A project whose folder is under `~/.imux/remote/` is a here agent's (D170), a mirror of another computer's project: the phone server marks it (`mirror`), and a linked i-mux leaves it out of that computer's projects, so this computer linked to itself shows its here agent once (under its own projects, not again under the linked computer) and a here agent is never offered back as a project to work on, which would chain computers. A phone still lists it. Every system: the folder is compared as the paths package compares folders (case on Windows). | The owner closed a here agent's tab and its project was gone, where the last agent's Close leaves it; and saw the here agent twice, once as their own and once under the computer linked to itself, whose click opened a second left panel. |
| D173 | **A linked computer's agent shows its cursor** (added 2026-12-06, v0.100.3, at the owner's request; M156; refines D162): a screen the phone server sends carries the pane's cursor: its column, its line in the text (below the lines of scrollback taken) and whether the pane shows it (`cx`, `cy`, `cursor`, from the engine's `cursor_x`, `cursor_y`, `cursor_flag` and `history_size`). The screen alone of a linked computer's agent (D162; always for this computer linked to itself, D169, and a guest's pairing) puts the terminal's cursor there, below its status line, so the agent's prompt shows where typing goes, as in the agent's own pane; the lines down to the cursor stay in sight when the tab is shorter than the screen. A hidden cursor, or one outside the tab, stays hidden. The cursor is only placed: the sequences that move it are still not taken from the other computer (D162). The whole window (D168) shows the other engine's own cursor already. Every system: the same in the engine and in the tab. | The owner saw no cursor in the prompt of a linked computer's agent, where their own agents show one. |
| D174 | **The phone server is the Remote server** (added 2026-12-06, v0.100.4, at the owner's request; M157; renames D104's server, as D155 renamed `imux phone` to `imux remote`): the one server that phones, linked i-mux (D161) and here agents' remote tools (D170) reach is called the Remote server; its process is `imux __remote-serve` (what `ps` and Task Manager's command line show), and its messages say "the Remote server". `__phone-serve` stays a hidden name of the same command: a server started by an older i-mux restarts with a new binary under the name it was started with (D171), and an older i-mux may start one; a server restarting with a new binary takes the new name. Unchanged, so that no pairing is lost: its folder `~/.imux/phone/` (devices, keys, `server.json`), and the code's package `internal/phone`. Every system: the same command on macOS, Linux and Windows. | The server serves phones, other computers and the remote tools; "phone" named only the first. |
| D175 | **Remote commands run clean, end whole and outlive an update** (added 2026-12-06, v0.100.5, at the owner's request after a review; M158; refines D163, D170 and D171): **Clean.** The processes i-mux starts on their own, away from any pane, start without what ties a process to the pane it was started from: the engine's `TMUX` and `TMUX_PANE`, i-mux's `IMUX_PANE` and `IMUX_AGENT`, and the session markers an agent CLI gives what it runs (Claude Code's `CLAUDECODE`, `AI_AGENT`, `CLAUDE_PID`, `CLAUDE_EFFORT` and its `CLAUDE_CODE_` session, messaging, entry-point, child and folder-settings variables: the ones seen; the user's own settings, such as `CLAUDE_CODE_GIT_BASH_PATH`, stay, and so does `GIT_EDITOR`, which a user may set too). They are the Remote server, the limit watcher, the web server and a scheduled job's run; the first three also take these out of their own environment when they start, so one started by an older i-mux, or restarting as a new binary (which keeps its environment), is clean too. Before this the Remote server kept the environment of whatever started it: turned on from an agent's pane it ran every here agent's `remote_run` with that pane's id (an `imux send` or `imux rename` went to it) and with that agent's session token. **Whole.** `remote_run`'s command runs in a process group of its own (Windows: a new process group, ended with its process tree); its timeout ends the group, so what the shell started ends too (a test runner, a build), not the shell alone. **An update waits.** A Remote server that sees a new binary (D171) restarts once no `remote_run` command runs, at the latest `RWMaxTimeout` and a minute after it saw it, so an update installed while a here agent's command runs no longer cuts it. Its `server.json` says it follows its binary (`follows`) and which binary that is (`exe`): starting i-mux (or `imux remote on`) with that same binary leaves such a server to restart itself, where before it was stopped at once (D163); a server of another binary, or one that does not say so (before this), is stopped and started again as before. Every system: the same variables everywhere (Windows has no `TMUX`, the rest the same); the group is a process group on macOS and Linux, a new process group ended with `taskkill /T` on Windows. | A review found the server running with `TMUX_PANE`, `IMUX_PANE` and a Claude Code session's token from the pane that turned it on, a timed-out `remote_run` leaving its children running, and an update cutting a running command. |
| D176 | **Removing a linked computer ends its here agents and clears their folders** (added 2026-12-06, v0.100.5, at the owner's request after a review; M158; refines D161 and D170): `imux peer rm` (Remove… in its menu) closes, besides the computer's tabs, the projects of its here agents (D170: a project whose folder is one of that computer's under `~/.imux/remote/`, its marker naming it): their tools can reach nothing once it is removed. Their conversations stay in History, as when a project is closed. Its folders lose what i-mux wrote there (the marker; AGENTS.md, CLAUDE.md and GEMINI.md while they are as i-mux wrote them), then each folder that is left empty, and the computer's folder when empty: a file an agent or the user put there stays, with its folder. The confirmation says so. Every system: the same. | Removing a computer left its here agents running with tools that could only fail, and its folders under `~/.imux/remote/`. |
| D177 | **Small fixes from a review** (added 2026-12-06, v0.100.5, v0.100.6 (T158.12), at the owner's request; M158): **peers.json** is changed under a lock (`peers.lock`, as `state.json` and the Remote server's devices are), so two changes at once both stay; the watcher writes a linked computer's state under it too, and only while that pairing is still linked, so a computer removed while the watcher was hearing from it leaves no state file behind (the next one linked under its name would show it). **A `state.json` that does not parse** is copied to `state.json.broken` before the next write replaces it, so what it held (pins, names, recent folders) can still be read; reading it still starts from an empty state. **`imux peer` and `imux machine` alone list**, as `imux remote` alone shows its state, where they printed their usage as an error. **Tests clean up after themselves**: a test's engine server, stopped, also loses its socket file (the engine leaves it, as tmux does); a test binary that starts engines first stops the test servers and removes the socket files left by runs that were cut (a timeout, ^C) more than an hour old, and the engines built for earlier runs more than an hour old. Every system: the lock with `sysx.Lock`; socket files exist on macOS and Linux only (a Windows pipe ends with its server). An e2e test's engine command ends after a time limit (30 s, times `IMUX_E2E_SCALE`), so one that never answers fails its test, named, not the whole run at the 45-minute limit (T158.11). The engine writes a pane's input from a goroutine of its own (i-mux-core C12.13), so a program not reading its input, busy or waiting for the engine itself, no longer stops it (T158.12). | A review found peers.json written without a lock, a broken state.json silently replaced, usage errors for the commands' plainest form, and about 10,500 socket files, four stopped-never test servers and 400 MB of test engines left behind. |
| D178 | **A linked computer's project tab looks like every tab: its panel at the top, our tabs beside it** (added 2026-12-07, at the owner's request; M160; refines D168, needs i-mux-core's E24): in the tab of a linked computer's project (D168) the other computer's window reaches the top of the screen and our tab bar sits beside its side panel, as in every tab of i-mux (D147). Row 0 shows the other window's own first row over its first N columns (its panel's top, which its engine draws over its status line) and our tab bar from column N on, over the other computer's own tabs and its ⏻ Exit, which stay hidden; under it comes the other window as it is, with no label line of ours ("── imux ──") between. N is the other computer's pad, its side panel's width + 1 (`#{w:TabPad}` of its stream client, 0 with no panel or a zoomed pane), which its Remote server sends on the stream (`term-pad`) when the window first draws and whenever it changes (its panel resized, closed or opened, another of its tabs current); here `__peer-attach` gives it to its pane: `@imux_peer_pad`, which TabPad counts as it counts a sidebar's width, and the engine's `pane-over-status-columns` (E24: the pane reaches under the status line, which stays drawn over it but for its first N columns, where clicks go to the pane). N is kept within two thirds of the tab's width, so our tabs always stay in sight. While the other window's status line shows a command prompt or a message (its engine's `client_prompt` and `client_message`), the server says so (`busy`) and the tab shows that row over two thirds of our status line, so a rename started in the other panel is typed in sight; our tabs come back with it gone. Until a `term-pad` comes, and for a computer whose server sends none (before this version), N is our own side panel's width + 1, i-mux's default being the same on both. The other computer's tabs and Exit are not reached from here: its panel selects its agents, and our tab's × closes the tab. An engine without E24 keeps D168's look. Every system: engine options and one more message on the stream; the other computer reads its pad with one engine call in its own process (E18), at most 4 times a second while its window draws, none while it is still. | The owner: going to a linked computer "is super, but we cannot come back": the tab bar started at the screen's left edge (the tab has no side panel of ours), a label line "── imux ──" came under it, and the other computer's own tab bar and Exit under that, so two tab bars and two Exits showed and ours looked broken. The owner wants tabs there too, "but professional": tabs where they are in every tab, beside a panel that reaches the top. Only the other computer knows how wide its panel is, and only the engine can let a pane show through part of the status line. |
| D179 | **A file i-mux replaces is replaced on Windows even while another process reads it** (added 2026-12-09, at the owner's request; M159, T159.2): i-mux writes its files whole, to a file beside them that is renamed over them (`paths.WriteFile`: the state, the devices, the relay's state, peers, machines, snapshots and more). Windows refuses that rename while another process has the file open, as Go opens files without `FILE_SHARE_DELETE`, and the write was lost. Example: the Remote server's relay state stayed "connecting" after the relay refused it, when the sidebar (or a test) read the file at that moment, and since a refused relay is not dialed again nothing wrote the state again. On Windows the rename is now tried again while the file is open elsewhere (`ERROR_ACCESS_DENIED`, `ERROR_SHARING_VIOLATION`, `ERROR_LOCK_VIOLATION`), waiting 1 ms, then twice as long each time (at most 64 ms), for up to a second; any other error, and the last one after a second, is returned as before. A reader holds such a file for well under a millisecond, so the write waits that long. macOS and Linux never refuse a rename for this: `sysx.Rename` is `os.Rename` there and nothing changes. Removing such a file is refused the same way, and is tried again the same way (`sysx.Remove`, added 2026-12-11, v0.103.1, T159.9): turning the Remote server's relay off failed with "being used by another process" when the server read `relay.json` at that moment, and the relay's old state, whose removal was not checked, could stay behind; the phone store's files that other processes read (the relay's, the pairing's, the server's) are removed with it. | The relay tests failed on Windows CI now and then with the state still "connecting": the write of "refused" had failed while the test read the file. Readers cannot all be changed (every `os.ReadFile`), and the rename is the one step every whole write goes through. |
| D180 | **The Remote server rests while nothing changes** (added 2026-12-09, at the owner's request; M159, T159.3; refines D104, D115, D164, D168, D178): a phone's stream and a linked computer's long poll no longer look every 250 ms. Each waits for whichever comes first: a request of that device (watch, send, an action, an unlock: every stream of the device wakes, not only the one opened last), a change of the devices (one removed, locked or made read only: every stream looks again at once, D164), a whole window's output (D168), or a look that is due: the agents every 2 s and a watched screen every 250 ms while one is watched (both as before), a whole window's pad while it draws (D178), the stream's heartbeat (15 s), the poll's end (20 s). A change of the devices made in the server's own process wakes its streams at once; one made in another process (`imux phone forget` or `readonly`, the Remote dialog) wakes the server (SIGUSR1 on macOS and Linux, its named event on Windows), sent only while the server holds `server.lock`, which it takes once it listens for the wake, so a process that took a dead server's pid is never signalled. A change of the devices file that only records when a device was last seen wakes nothing. A wake that never comes (a change made by an older i-mux) is seen at the next look of the agents, within 2 s. The agents, the screens and the messages are the same as before, at the same moments; only the looks at nothing go. Every system: timers, channels and the existing wake (sysx.Wake), the same on macOS, Linux and Windows. | The owner: the Remote server is always on (it serves the phone and linked computers), and a linked computer keeps a long poll open all day, so the 250 ms look cost a little CPU all day on every computer. Measured on Linux with one linked computer polling and nothing changing: 1.1 ms of CPU a second, 0.7 of it the 250 ms looks themselves (the devices file read four times a second); waking only when the agents' look is due measured 0.3. |
| D181 | **A tab clicked quickly after another is switched to** (added 2026-12-09, at the owner's request; M161; refines D145): a press on the status line within 300 ms of the last, with the same button and on the same kind of place (a range, as a tab, the ×, + or ⏻ Exit; or the line outside any), is a second or third click to the engine (`SecondClick1Status`, `TripleClick1Status`, tmux 3.8), not a press, and i-mux bound neither: clicking one tab and then another quickly switched to the first only. Now such a press on a tab (a window range) does what the first press does there (the switch, the strip kept where it is or showing that tab whole, D145, the press recorded for the release) when it is at least 2 columns from the press before it: every press on a range of the status line records its client and column (`@imux_spress_at`). Two tabs' ranges are always at least 2 columns apart (a cell outside any range follows each), so clicking tabs in a row switches to each. A press within a column of the one before is a double or triple click in place, the pointer still or moved a column, and does nothing more: the switch may have put another tab under the pointer (a tab › cuts is shown whole by scrolling the strip to a tab's start, as a notch does, which can bring the next tab there; windows whose side panels differ in width move the whole bar), or the new tab's × (the current tab carries the ×: a tab after the current one moves 3 columns left as it becomes current, its × where the end of its name was). Elsewhere on the status line (the ×, +, ⏻ Exit, the agent bar) they stay unbound, as before; ‹ and › keep paging (D145). A quick press farther from the last acts on what is under the pointer then, as a slower press does. Without the tab bar (`workspace.tabs` off) the same, with the engine's own switch. A reload unbinds them with the other status bindings (`BoundKeys`); the engine has no binding of its own for them. Every system: engine bindings and formats, no process; the same on macOS, Linux, WSL and Windows. | The owner: clicking tabs one after the other quickly, the second click did nothing. D145 left those presses unbound on the tabs for fear of the strip moving under the pointer, and a review confirmed it: a tab › cuts, once clicked, can bring the next tab under the pointer, so bound on every tab a double click there would switch on to the next tab. The column tells a double click from a click on another tab whatever moved, without the engine's help. |
| D182 | **A command that may start the engine's server waits up to 30 s** (added 2026-12-10, at the owner's request; M159, T159.7; needs i-mux-core C12.18): i-mux runs each engine command as a process of its own, ended after 5 s (`Client.Run`). A command list that can start the server (`new-session`, `start-server`, `attach-session`, `list-keys`, `list-commands`: the engine's own list) now gets 30 s: since C12.18 the server listens at once and that first command waits until the config has loaded, which on a busy machine, or with a slow line in `~/.imux/engine.local.conf` (a `run-shell`), can take seconds; with 5 s it was ended, and `imux` failed (`engine: signal: killed`). No retry: a second client is served at once on a config loaded only part way (as tmux does), so a retried `new-session` could open the project before i-mux's own settings are in. Every other command keeps 5 s: a running server answers in milliseconds, and one that hangs is reported as soon as before. Every system: the same limits on macOS, Linux, WSL and Windows, where starting processes is slower anyway. | On 2026-12-09 three e2e tests here failed at once with `imux claude -d: engine: signal: killed` while the machine was busy: the server was up but had not loaded its config within 5 s. The engine now opens its socket first (C12.18); i-mux has to wait for the config it asked for. |
| D183 | **Alt+wheel scrolls the editor sideways too** (added 2026-12-10, at the owner's request; M162, T162.1; refines the editor's mouse): the owner wants Shift+wheel to scroll the editor sideways, as VS Code's editor does. The editor already did (six columns a notch), but the terminals i-mux runs in on Windows never send a wheel turned with Shift to the program: Windows Terminal and the console keep Shift and the mouse for their own selection and scrolling (`ControlInteractivity::_canSendVTMouseInput`: "If the user is holding down Shift, suppress mouse events", GH#4875), and VS Code's terminal drops it too (xterm.js `_consumeWheelEvent` gives a wheel with Shift no lines; the browser turns it sideways, and xterm.js reports no sideways wheel). Alt+wheel reaches the program in all of them, so it now scrolls the editor sideways as Shift+wheel does; Shift+wheel stays for the terminals that send it (iTerm2, kitty, WezTerm, foot), and a sideways wheel (a touchpad's sideways swipe, a tilt wheel: buttons 6 and 7) does it too, as before. Alt+wheel used to scroll up and down as the plain wheel does. Over the tabs, Alt+wheel scrolls the tabs as the wheel does. With word wrap on, nothing is beside the screen, as with Shift. Every system: the editor's own input; the engine hands the wheel to the pane with its modifiers as it came (checked here: 64, 68 and 69, 66 and 67, 72 arrive unchanged). | The owner, in Windows Terminal on WSL: Shift and the wheel did nothing in the editor. No program can receive that gesture there; Alt+wheel is the one that arrives. To keep Shift on Windows, a remap outside i-mux (AutoHotkey: Shift+wheel sent as Alt+wheel to the terminal's window) would do it. |
| D184 | **The panel's lists scroll without lag** (added 2026-12-10, at the owner's request; M162, T162.2; refines T71.4): scrolling Files lagged on the owner's computer: the list went on moving after the wheel stopped. Every wheel notch and every ↑ or ↓ (j, k, Tab, Shift+Tab) gathered the panel's model again before the next one was read: an engine call, the Files tree read from disk, git every 2 s, and the agents' programs looked up on PATH, which under WSL holds the Windows folders too (28 of 42 here): looking up an agent that is not installed read every one of them over the slow bridge, 97 ms an agent, 130–190 ms for the five, at every notch. Now a notch or a move draws from the model the panel has, at once: no engine call, no disk, no git, no lookup. What changes by itself (agents, files, git) still comes in with the refreshes the hooks, the watcher and the timer bring, as before. The agents' programs are looked up at most every 30 s, and at once when the config or the programs i-mux recorded change (an install from i-mux shows at once, one made outside i-mux within 30 s), which spares every other redraw the 130–190 ms too. A notch scrolls 5 rows instead of 3, nearer to VS Code's lists. Every system: the panel's own loop; the lookup cost is WSL's (its PATH carries Windows' folders) and Windows' own (slow file and process access), and every system saves the work. | The owner: Files was very slow going up and down, and kept going after the wheel stopped. Measured here: every notch made an engine call and a full gather; a synthetic project kept up, but on the owner's PATH each gather waited 130–190 ms for the agents' lookups. |
| D185 | **An editor names its file once, on its tab; its border says where the file is** (added 2026-12-11, v0.103.0, at the owner's request; M163, T163.1; supersedes D153's border label; refines D138): an editor pane's border label is where the file it shows is: the project's folder and the folders down to it (`i-mux › internal › editview`; a file outside the project from home, `~ › .imux › env`, or from the root), cut from the left to the pane's width (`… › internal › editview`, a `#` doubled), no longer the file's name. The tab names the file, and in a pane the editor draws no path row of its own: its text starts right under its tabs, a row more. The label stays the pane's handle (dragged, it moves the pane; right-clicked, its menu, D141). In a popup, which has no border, the editor keeps its path row, with the same place and without the file's name. The tab bar's Editor tab keeps the file's name (D153). The editor sets the label when the place changes (another tab, another width): one engine option, no process. Every system: the editor's own drawing and an engine option, the same on macOS, Linux, WSL and Windows. | The owner: the file's name showed three times, one under the other: on the border, on the tab and in the path row. The tab names it; the border and the path row said it again. The border needs a label (it is the pane's handle), and where the file is was what the path row added. |
| D186 | **A click in the panel leaves the focus where it was; Env names the pane it applies to** (added 2026-12-11, v0.103.0, at the owner's request; M163, T163.2; refines D36, D84 and the target pane, §9.3): a press on a sidebar no longer selects it: `MouseDown1Pane`, and the right and middle buttons, whose engine defaults selected the pane under the pointer, only pass the press on to a sidebar (`send -M`). The pane the user was in keeps the keyboard and its frame (the accent border), and the click acts in the panel as before. The panel takes the keyboard only to be typed in: a click in its search box or in the commit message box selects it, as the keys that move to it (`prefix ←`…) do; Esc gives the keyboard back. Other panes keep the engine's defaults for those presses (the right press's menu included, checked against the engine's own binding). Actions on a pane still go to the target pane: the agent or shell pane the user is in or, from the editor, last was in. The Env view now names it under its title, its agent's icon and its name as the Agents view shows them (`Applies to: ✻ claude`), and marks the environment it runs with `● in use` (it said `● this pane` and "this pane" without naming one). Every system: engine bindings and the panel's drawing, the same on macOS, Linux, WSL and Windows. | The owner: a click in the left panel took the frame off the right one, so in Env they could not tell which agent a click would apply to. The press selected the sidebar (the engine's `select-pane -t=`), and only some actions gave the focus back; the view said "this pane" without saying which. |
| D187 | **The projects keep their order** (added 2026-12-11, v0.103.0, at the owner's request; M163, T163.3; replaces "the current one first", the sidebar's rule since v0.1): PROJECTS and AGENTS list the projects by name (then by session, so two of the same name never swap), whichever is current; a worktree's project stays under its repository's, those under one repository by name too. Moving to another project no longer takes it, and its agents, to the top: the rows stay where the user saw them, and so do the projects' colors, which are given in list order. The current project is still marked and still unfolded when the others are folded. | The owner saw the agents jump to the top on every switch of project, for nothing: the list is the place to find a project, and it moved under the pointer. |
| D188 | **A guest agent: one project's agent beside another project's** (added 2026-12-11, planned, at the owner's request; M164): an agent pane can be moved into another project's tab, beside an agent there, as a **guest**: **Move beside…** in an agent's menu (a right-click on its row) lists the agents of the other projects, and dropping an agent's sidebar row on another project's pane does the same (`join-pane`, as the mouse move of T134.1). The guest stays its own project's agent: its folder, conversation, Env, worktree and handoffs do not change, and it keeps a pane option naming its home project (`@imux_home`, the home session's id). The sidebar groups agents by that home, not by the session the pane is in: the guest is listed under its own project, marked as in the other one's tab (`↗ web`), and a click goes to the tab it is in. A guest goes home rather than ending: when the tab it is in closes, when its host project closes, and from **Return to its project** in its menu (`break-pane` into its project, a tab of its own if it has none). Closing the guest's own project asks, as today, and ends the guest too. Later, a board: a tab of no project, where agents of any projects are laid out side by side, each a guest there. Every system alike (engine commands only); a linked computer's agent cannot be a guest (its pane is a view, D162). | The owner wants to work on two projects at once, an agent of one beside an agent of the other, without leaving the agents' own projects. |
| D189 | **The pairing code drawn smaller when it does not fit** (added 2026-12-12, v0.103.1, at the owner's request; M165, T165.1; refines D158): when the Connect page has no room for the code in half blocks (two modules a character, a relay's 53 modules 27 rows), it draws the same code with sextants, the 2×3 blocks of Unicode's Symbols for Legacy Computing (U+1FB00–U+1FB3B, with space, `█`, `▌` and `▐` for the four patterns that block lacks): three modules a row and two a column, black on white as the half blocks are, so a relay's code takes 18 rows and 27 columns instead of 27 and 53 (`qr.Code.TerminalSmall`). The page tries, in turn, D158's steps with the half blocks, then the same steps with the small code, and only then says the window is too small; the link stays under the code in every case. A small code's modules are a little taller than wide (a cell's third of its height against half its width), which phones' cameras read, as they read a code seen at an angle. The printed code (`imux remote connect`) keeps its half blocks. Every system: drawing only. Terminals that draw these blocks themselves, or whose font has them, show the small code; one that has neither may show it broken, where the window would show no code at all otherwise, and the link is under it. The owner checks it with a phone on their terminal (T165.1). | The owner's terminal (156×36, the popup 34 rows of 36 with 32 inside) was 2 rows short of a relay's code, so the dialog showed only the link and "the window is too small". A popup of the whole window would just fit it, with no row to spare; a code a third smaller fits windows down to about 29 rows (the popup 95% of them, 25 rows inside). A shorter link (a different pairing protocol) would save 2 to 4 rows only. |
| D190 | **Plugins: a folder with an `imux-plugin.toml`, the `imux` CLI as their API** (added 2026-12-13, v0.104.0, at the owner's request; M166, T166.1, T166.3–T166.5; after herdr's plugins): a plugin is a folder holding `imux-plugin.toml` and any program (a script, a binary). The manifest: `id` (`[a-z][a-z0-9-]{0,31}`, unique), `name`, `version`, `description`, `platforms` (`macos`, `linux`, `windows`; all when absent), `min_imux` (a version), `requires` (programs that must be on PATH, e.g. `python3`), `[[command]]` entries (`id`, `title`, an optional `key` bound after the prefix, `run` an argv, `run_windows` / `run_macos` / `run_linux` for one system, `in` = `popup`, `pane`, `tab` or `background`) and `[[on]]` entries (`event`, `run`). A manifest's errors are reported with their line, and a plugin with errors is listed, not run. Installed plugins live in `~/.imux/plugins/<id>/`, their own files in `~/.imux/plugin-data/<id>/` (kept on update, removed with the plugin), and the list in `~/.imux/plugins.json` (source, commit, enabled). A command runs with no shell, in the project's folder, with `IMUX_BIN` (the running i-mux), `IMUX_PANE`, `IMUX_PROJECT`, `IMUX_SESSION`, `IMUX_PLUGIN_ID`, `IMUX_PLUGIN_DIR` and `IMUX_PLUGIN_DATA` (`IMUX_PROJECT` is the project's folder), and without `IMUX_AGENT` (a plugin is not an agent: what it sends with `imux send` is the user's, said `[from user]`, though the engine's environment can carry the first agent's name); in `run`, `${IMUX_PLUGIN_DIR}` and `${IMUX_PLUGIN_DATA}` stand for those folders, the only words replaced (`run = ["python3", "${IMUX_PLUGIN_DIR}/reviewr.py"]`); it does what it needs through `imux` commands (`panes --json`, `read`, `send`, `wait`, `ask`, `task`, `split`, `tab`, `web`, `worktree`), and three are added for plugins: `imux notify <text> [--title T]` (on the attached windows' status line, and as i-mux's notification when notifications are on), `imux choose [--title T]` (a Quick Pick of stdin's lines that prints the one chosen, exit 1 when none: in the plugin's own terminal when it has one, a popup's, a pane's or a tab's program getting `IMUX_PLUGIN_TERM=1`, since a popup does not open over another; else in a popup on the window that shows `IMUX_PANE`, or the one used last) and `imux edit <file> [--line N]` (the file in the editor files open in, as a click in Files opens it: i-mux's editor beside the pane or in the Editor tab; another editor in a popup, or in the plugin's own terminal). Commands are listed by the pane menu's and the agent menu's **Plugins…** item, a Quick Pick of the enabled plugins' commands grouped by plugin (the engine's menus have no submenus), and in the help's list of keys, and run from their key: bound after the prefix, unless i-mux binds that key already, one of its own keys or the engine's defaults (tmux's `c`, `d`, `%`, …), or another plugin took it first (then `imux plugin list` says the key is i-mux's and the command runs from the menu only); `popup` runs in a popup as i-mux's dialogs do (80% of the window; it closes when the program ends well and stays, showing its output, when it fails), `pane` beside the current pane, `tab` in a new tab of the project, `background` detached, its output kept in the plugin's `log` (the last 256 KB). Events (`agent.done`, `agent.needs_you`, `limit.hit`, `project.open`) run their `on` entries in the background with the event as JSON on stdin, one run per entry at a time (an event while it runs is logged and dropped), stopped after 60 s. Plugins are code that runs as the user, unreviewed and not sandboxed: installing one shows what it runs and asks. Every system: argv, never a shell; the `run_<system>` forms and `requires` for what differs; popups, panes and tabs through the engine, the same on macOS, Linux, WSL and Windows; `imux choose` reads its own terminal from `/dev/tty` on macOS and Linux and from the console (`CONIN$`, `CONOUT$`) on Windows; paths through `paths`. | The owner wants i-mux extended without changing it, by them or anyone, as herdr's plugins do (2,340 repositories carry `herdr-plugin`). i-mux's CLI already drives panes and agents, so plugins need no SDK; what they lack is a place in the menus and keys, the agents' events, and a way to be installed. |
| D191 | **A plugin installs from GitHub, at a commit** (added 2026-12-13, v0.104.0, at the owner's request; M166, T166.2; refines D190): `imux plugin install owner/repo[/subdir…] [--ref R] [--yes]` resolves the ref (the default branch when absent) to a commit through GitHub's API, downloads that commit's archive, takes the folder named (the manifest at the repository's root or in the subfolder), checks its manifest, shows the plugin, what it runs and that it runs as the user, and installs it once the user agrees (`--yes` for scripts): extracted to a temporary folder beside the others and renamed into place, the commit recorded. `imux plugin update [id]` installs a newer commit of the same ref and source; `remove`, `enable`, `disable` and `list [--json]` do what they say; `link <folder>` uses a folder in place (for a plugin's author), marked as linked and never updated. The archive is read with limits (20 MB, 5,000 files, no path out of its folder, no links); nothing is installed from a failed or partial download. i-mux keeps no registry: plugins live in their authors' repositories. Every system: Go's HTTP client and archive readers, no git and no tar program needed; `paths` for the folders. | The owner asked whether plugins are kept in a repository of ours: they are not, as herdr's are not; a commit, not a branch, is what was reviewed and installed. |
| D192 | **The Plugins view: plugins found, installed and managed from the panel** (added 2026-12-13, v0.104.0, at the owner's request; M166, T166.6; after VS Code's Extensions view): a **Plugins** icon on the activity rail (📦, the codicon `package`; "Eklenti" in Turkish: the rail's labels are 10 columns since D195) opens a view with a search box, **INSTALLED** (each plugin with its version, enabled or not, and **⋯**: Disable / Enable, Update, Remove, asked first) and **DISCOVER**: public GitHub repositories with the topic `imux-plugin` (the search box's words added to the query), sorted by stars, each with its description, stars and owner, and **Install**. A row's click opens the plugin's details in a dialog: what it adds (commands, keys, events), what it needs (`requires`, `platforms`), where it comes from and that it runs as the user, with **Install** and **Cancel**; **Install from a link…** takes a GitHub address. Results are kept 10 minutes; GitHub's limit for searches without a login is said as such. `imux plugin` does the work, so the view and the CLI install alike. In detail: the title has 🔗 (**Install from a link…**); typing in the search box filters INSTALLED at once and searches DISCOVER after a pause (the topic alone when it is empty); an INSTALLED row is 📦, the name and version, "off" when disabled, ⚠ when it does not run here; its ⋯ (or a right-click) is a menu of **Details…**, **Disable** or **Enable**, **Update** (one installed from GitHub; the dialog shows what the newer commit runs, with Update and Cancel) and **Remove…**, which asks; a DISCOVER row is owner/repo with ★ and its stars, its description under it, "installed" when it is; its click or **Install** opens the dialog, which downloads the default branch's commit to show it (as `imux plugin install` does before it asks), and Install installs it (its keys bound, the sidebars refreshed, closed a moment later). The answers of GitHub's search are kept in `~/.imux/plugin-search.json` for every sidebar, a refusal until its limit ends; the dialog is `imux plugin dialog [<source>] [--id ID | --update ID | --link]` in a popup, the menu `imux plugin menu <id>`. **i-mux's own plugins** (planned as T166.9, then dropped for D196: they live in one repository, a collection DISCOVER lists by its folders; found 2026-12-13): DISCOVER lists first, marked as i-mux's, the plugins in i-mux's repository (`plugins/`: Reviewr), from a list built into i-mux and checked against those folders, so they show when no repository carries the topic yet, with no network and when GitHub's limit is hit; the search box's words filter them as they filter INSTALLED; each installs from its folder, D193's address (`hamzayogurtcuoglu/i-mux/plugins/<id>`), at the default branch's commit as the others do. Every system: the panel's own drawing; GitHub over HTTPS with Go's client. | The owner wants plugins added from the interface, not only with a command; i-mux's panel already follows VS Code's (Explorer, Search, Source Control). The topic search finds repositories and installs one from its top: i-mux's own plugins live in a folder of its repository, and until authors publish theirs DISCOVER would have nothing to show. |
| D193 | **reviewr: the first plugin, comments on a diff sent to the agent** (added 2026-12-13, v0.104.0, at the owner's request; M166, T166.7; builds on D190): `plugins/reviewr` in this repository (installed with `imux plugin install hamzayogurtcuoglu/i-mux/plugins/reviewr`). **Review changes** writes the project's changes (`git diff HEAD` and the new files) to a review file in the plugin's data, each hunk under its file, and opens it in i-mux's editor; the user writes comments on lines that start with `>`, under the lines they are about. **Send review** turns the comments into one message (each with its file, line and the line commented) and sends it to the pane's agent with `imux send`, then clears them. Written in Python 3 (`requires = ["python3"]`, `py -3` on Windows). In detail: **Review changes** is bound to prefix R (Send review has no key: it runs from the Plugins… menu); it writes `review-<project>-<hash>.diff` in the plugin's data: `#` lines saying what it is, how to comment and the pane it was made for, then the diff as git gives it (`git diff HEAD`, staged or not, renames found, no color, no external diff or textconv; against the empty tree before the first commit; each new file git does not ignore against nothing, 200 at most, one over 200 KB named only), and opens it at its first file with `imux edit --pane`. A comment is a run of lines that start with `>`, about the diff line above it: its file and line (the new file's line, the old file's for a removed one), its file when above the file's first hunk, all of the changes when above the first file. Reviewing again keeps the comments not sent: each under the same line (file, kind and text) when it is still there, else at the top saying where it was. **Send review** sends one message, "Review comments on your changes (n):" and each comment numbered with its file and line, the line itself and the comment, to the agent of the pane it runs for (that pane when it is an agent's, else the pane the review was made for, else the session's only agent); over 15,000 bytes (under `bus.max_message_bytes`' 16 KiB) the message is written beside the review file and the one sent points at it. Then the comments are cleared from the file; no review or no comment is said with `imux notify`. Its tests are Python's unittest (`make plugins-test`, run by `make ci` and by CI on Linux and Windows); e2e: linked, a change reviewed from its key, a comment sent to a fake agent. | herdr's most used plugins review an agent's diff and send comments back (herdr-reviewr, herdr-annotate); building it as a plugin proves the API and gives authors an example. |
| D194 | **The phone applies an environment to an agent or a terminal** (added 2026-12-13, v0.104.0, at the owner's request; M167; refines D84, D116 and D160): an agent's **⋯** on the phone, and a terminal's, has **🔑 Environment**, with the environment its pane runs with under it ("none" without one); it opens a sheet of the computer's environments by name, the one in use marked, and **Remove the environment** when the pane has one. Picking one asks first for an agent, as the desktop does ("Restart Claude with 🔑 glm? The conversation continues.", and that its current turn stops when it is working); then the computer runs the desktop's own `imux env apply <name> --pane <pane> --yes` (`imux env clear --pane <pane> --yes` to remove): the agent restarts with it and resumes its conversation, a shell at its prompt sources it, and a terminal that runs another program is left alone, the phone saying it did not work. An agent's row on the phone says its environment (`🔑 glm`). The protocol: `{"op":"envs"}` answers the environments' names, read from the file names in `~/.imux/env` (no file is opened); `act` `env` with `name` (none: remove) applies it; each agent and terminal in the agents' list carries `env`, its pane's `@imux_env`; hello says `envs` to a phone that may use them. **Security:** an environment's values never leave the computer: the phone gets names only, and the variables reach the program only through the 0600 launch spec or apply file, as from the desktop (D84, D101). Only the owner's phone with control applies one: a guest (D160) gets neither the list nor its agents' `env` and is refused both (`guestOps`), a phone that only watches is refused (403), a locked one too (D117, 423). `act` takes only a name the computer lists (`envfile.ValidName`, then one of `envs`: a deleted one is 422) and only a listed agent's or terminal's pane (404), so nothing the phone sends reaches a command line but a checked name and pane id. Every system: the server's checks and the desktop's command, the same on macOS, Linux, WSL and Windows; the app is the same on every phone. | The owner: the phone app could not apply an environment, which the desktop's Env view does with a click (D84), so moving an agent to another plan (Claude on GLM) needed the computer. Applying with the desktop's own command keeps one behavior and one place that reads values; names are not secrets, values are. |
| D195 | **The rail is 11 columns: its icons and labels centered** (added 2026-12-13, at the owner's request; M168; refines T31.2's 9-column rail): the rail's item is 10 columns and the line, so a label has a column or more on each side and the 2-column icon sits in the item's middle (its 5th and 6th columns, the badge one blank after it, in the 8th and 9th). Before, the item was 8 columns: "Plugins" and "Eklenti" (7) filled it from its first column with one blank on the right, and looked pushed left under a centered icon. A label whose length is odd keeps half a column more on its right, which no width avoids on a grid of whole cells for both parities: an odd item (10 columns) would center "Plugins" but move every icon and the 6-letter labels half a column, and leave "Settings" (8) against its left edge. The default sidebar width is 45 (was 43), so the view keeps its 34 columns; a `sidebar_width` set in the config stays as set, its view 2 columns narrower; the closed panel (the rail alone) is 10 columns. Every system: the panel's own drawing, no system's code. | The owner found "Plugins" on the rail not symmetric and asked for the rail wider, every item symmetric. One column more centers the 7-letter labels only by moving the icons; two keep the icons centered and give every label room on both sides. |
| D196 | **i-mux's own plugins live in one repository, and DISCOVER lists a collection's plugins** (added 2026-12-13, at the owner's request; M169; refines D192 and D193, drops T166.9): the owner's plugins are folders of one public repository, `hamzayogurtcuoglu/imux-plugins`: `notify/` (**Notify**: a push notification through ntfy when an agent needs you, finishes or hits its limit) and `reviewr/` (**Reviewr**, moved from i-mux's `plugins/reviewr`), each with its manifest, README and tests; a README at the top lists them; the MIT license; a CI runs each folder's tests on Linux, macOS and Windows; its topics are `imux-plugin` and `imux-plugin-collection`, its commits by the owner's public address. **A collection** is a repository with both topics. DISCOVER shows each of its plugins as a row of its own: `owner/repo/folder` (what installs it, as D193's folder address), its manifest's description and the repository's stars, "installed" when it is. i-mux reads a collection with one request of GitHub's API (the repository's tree at its default branch: the folders at its top that have an `imux-plugin.toml`, 50 at most) and each of those manifests from raw.githubusercontent.com (not counted in the API's limit; 64 KB at most, one that does not read is left out), five collections at most a search, and keeps them with the search's answer (10 minutes). With words in the search box a collection lists the plugins whose id, name, description or folder has every word, all of them when none has (GitHub found the repository for its own words). A collection whose tree cannot be read (GitHub's limit, an error) shows as its repository's row, as before. i-mux keeps no plugin: `plugins/` goes, with `make plugins-test`, CI's steps for it, `TestBundledPlugins` and the e2e `TestReviewr`; the plugin API stays covered by the unit tests and the e2e tests' synthetic plugins (`TestPluginCommands`, `TestPluginEvents`, `TestPluginChooseAndEdit`, `TestPluginsView`), and docs/PLUGINS.md points to the repository as the example and says how to publish a collection. T166.9 (a list of i-mux's own plugins built into DISCOVER) is dropped: the collection shows by the topics, and a list built into i-mux would differ from what GitHub has. Notify was first published alone as `hamzayogurtcuoglu/imux-notify` (2026-12-13); it moves into the collection, and that repository is archived or deleted as the owner decides. An install from Reviewr's old address (`hamzayogurtcuoglu/i-mux/plugins/reviewr`, 0.104.0 only) no longer updates once the folder is gone: it is installed again from `hamzayogurtcuoglu/imux-plugins/reviewr`, as the CHANGELOG says. Every system: Go's HTTP client, no system's code; the collection's CI runs on the three. | The owner wants their plugins under one repository. DISCOVER installed a repository from its top, so it would list the repository once and fail to install it; reading a collection's folders serves any author with several plugins, and the second topic keeps the search's other repositories from costing a request each. |
| D197 | **A linked computer's window answers sooner** (added 2026-12-13, at the owner's request; M170; refines D168, D178 and D180): the owner types on a laptop into the home computer's i-mux through a relay and sees each letter come late. A letter's way is: the tab here, the relay, the other computer's Remote server, its engine and the agent, which draws, the other engine's output, the relay again, the tab, our engine. The network's part is the user's (Tailscale reaching the computer directly, or a machine over SSH (D73), skips the relay's hop); this decision takes out what i-mux adds. **Measured first:** `imux peer ping <name> [-n N]` sends N sealed `ping`s (10 by default, at most 100) one after another over one connection and prints the first, which includes connecting, then the fastest, the median and the slowest of the others, in milliseconds. The computer answers `ping` with 204 after only the checks every command has (the device, its key, the message's time; a locked device gets its 423), and does not record it as the device's last use. An i-mux before this version answers it 400 after the same checks: the way there and back all the same, counted, and `ping` says that it is older. **Typing goes out without waiting:** a tab sent its typing one request at a time, each after the last one's answer, so a letter typed while one was on its way waited a round trip more. When the computer's hello says `term_seq`, the tab keeps up to 8 term-in on their way: each carries `seq`, counted on from the `seq` its term-open gave (so a reopened window never takes a number an older request still carries), and the computer types them in that order. One that comes before its turn waits for the one before it, at most 1 s; then it is typed, and the one it waited for is dropped when it comes, as is one already typed, so a request sent twice is typed once. A send that fails on the way (no answer: not a refusal) is sent again, sealed anew, after 50 ms and after 200 ms; only then is it given up, as a send was before. A computer whose hello does not say `term_seq` (before this version) gets one request at a time, as before, and none is sent twice. **Nothing else on a key's way:** the server listed every project for every command, those that name no pane too (every key typed), only to find that no pane was named, and every 30 s that listing ran git for each project's branch, a process each (20 to 50 ms each on Windows); it now lists them only for a command that names a pane. The window's output goes out before its pad is read (D178): that engine call came first and the output waited for it. **Smaller output:** when the computer's hello says `term_z`, the tab's term-open asks for `z: "deflate"`, and the window's output then comes as one deflate stream (level 1, flushed at every message, so each message decodes whole when it comes) in `z` rather than `b`; each term-open starts a new stream. A computer that does not say it, and a tab that does not ask, keep `b`. A stream sends only the window opened on it: a stream of the same name that a dropped connection left behind, until the server notices, takes nothing of the newer one's output or its deflate stream. A full screen's redraw shrinks to a fraction of itself, which counts where the network is slow (a phone's hotspot, mobile data); the phone's app opens no window and is unchanged. **Not now:** the devices file stays read at every request (well under a millisecond), so a device removed in another process is refused at once (D164). Letters shown here before the other computer echoes them (as mosh does) need a model of the other screen here, to know where its cursor is and to put a cell back when a guess was wrong; without one a wrong guess stays on the screen. It is T170.5, off by default, to be decided once `ping` and use say how much is left. Every system: Go's HTTP client, compress/flate and the server's own goroutines; nothing system-specific. Windows gains the most from the listing gone (its git processes), macOS and Linux the same requests and messages. | The owner: "very little, but a little delayed: what I type reaches the other computer's screen late". The relay's hop is the user's to remove; the waiting for each answer, the listing at every key and the engine call before the output were i-mux's own. |
| D198 | **A linked computer's window keeps its columns: the tab's terminal does not turn a line feed into a new line** (added 2026-12-13, at the owner's report; M171; fixes D168's tab): the other computer's engine moves its client's cursor one row down with a bare line feed (LF), which keeps the column, as a terminal does; the tab (`__peer-attach`) put its terminal in raw mode for input only, and the system's output processing turned each LF into CR LF (ONLCR), so the text after it started at column 0: over the other window's side panel, while output flowed or the window was scrolled, where its engine redraws rows one under the other. The tab's terminal now takes its output as it is: on macOS and Linux `OPOST` is cleared on its output's terminal (`sidebar.RawOutput`), on Windows the console's output gets `DISABLE_NEWLINE_AUTO_RETURN`, which stops the same return in VT mode (`sysx.RawOutput`); both are restored when the tab ends, the output's first. The sidebar, the pickers and the popups keep their terminals as they were (they write CR LF themselves or rely on the translation). Found by recording the stream client's output while a pane right of the other panel redrew rows (as an agent's answer does) and was scrolled in copy mode, and playing it into a pane with and without the translation. | The owner saw an agent's lines written over the linked computer's side panel while it wrote or while scrolling. The bytes were right; the tab's terminal changed them. |
| D199 | **`imux keys <target> <key>...`: a key pressed in an agent, for the user and plugins** (added 2026-12-13, at the owner's request; M172; extends the agent bus, §12, and D190's commands): the Telegram plugin answers an agent's question (a numbered choice, yes or no, Esc) from a button, and `imux send` cannot: it pastes `[from user] 1` and then presses Enter, which takes the highlighted choice (often "1. Yes", so a "3. No" could approve). `imux keys` presses keys as typed, no paste, no prefix, no Enter of its own, and only these: `1`–`9`, `y`, `n`, `a`, `Enter`, `Escape` (`esc` and `enter` in any case are the same), eight at most, each its own `send-keys` of the engine's key name. The target is named as for `send` (a pane `%N`, an agent's name, `<project>/<agent>`) and must be another agent pane on i-mux's socket. **An agent cannot use it:** it is refused when `IMUX_AGENT` is set, so an agent cannot answer another agent's permission prompt for it (a plugin runs with `IMUX_AGENT` cleared, D190); like the bus's prefix this is a guard against the agents' own habits, not a wall (an agent can run the engine itself). The bus's `enabled`, size and rate guards do not apply: nothing is pasted, and keys are a person's answer. Which choice a key takes is the caller's to know: the plugin reads the screen and checks the question is still the one asked before it presses. Every system: the engine's `send-keys` on i-mux-core, the same on macOS, Linux and Windows. | Ctrl-C and the arrows are left out: two Ctrl-C end Claude Code, and arrows move a selection the caller cannot see. A command that answers by the choice's meaning (as the phone's Approve, D113) was the other way; it knows yes and no only, and Telegram shows every choice. |
| D200 | **Browse reads well and an agent drives it** (added 2026-12-14, at the owner's request; M173; extends D190's plugins with a fifth `in`): the owner wants a browser in the terminal good enough not to reach for Chrome, and an agent that clicks and types in it. **Reading:** Browse (imux-plugins) draws a page's text as text and leaves out a run the page's topmost element at its middle does not contain (an overlay, a dialog, a captcha frame); its pictures are sixel when the engine draws sixel (`#{sixel_support}` 1, i-mux-core C12.19, E25) and half blocks otherwise; a sixel picture is cut from one screenshot of the whole view at the terminal's pixels (a screenshot of a part makes Chrome show the view zoomed to that part while it takes it, and the screencast sent that as a frame: the page drawn in pieces, M176), a frame of another shape than the view is skipped, and an image is made for the cell size the pane's pixels give (the size the engine sizes it with) and never reaches the last line (an image there scrolls the pane, as in tmux); an image covers the cells wholly inside its picture and, where no text is drawn there, the cells its edges cross (the screenshot has what is around it, so the edges are sharp, not half blocks), at most 12 a page (the engine keeps 20 for all its panes and frees the oldest), and Browse asks for focus reports and draws everything again, its images too, when its pane is shown again (the engine may have freed them); an icon a page draws with CSS (a background or a mask, its own or its `::before`'s) is a picture as an `img` is, and a control no one can see (a checkbox made invisible over a menu's button) covers neither text nor pictures; a picture whose cells changed (an icon that loaded after its capture) is captured again when its second is up, a paint asked for since a still page paints nothing else, and the screencast's small differences (Chrome sends a frame while a screenshot is taken) change neither the cells nor a picture (T176.5); a text view (pictures as `[picture: alt]`) is the default below 80 columns and a key away above; its key opens it in a tab at full width (beside the agent from the palette), on prefix `u` (for URL; `U` is free too, so a Shift does nothing else); a page that answers a headless browser with a robot check says so and offers the search engine of the settings or the system's browser. **`in = "here"`:** a plugin command run as `imux plugin run <id> <command> [-- args…]` in the caller's own terminal: its argv with the args after `--` appended, standard input, output and error the caller's, the caller's exit status its, no time limit, in the project's folder with D190's variables, `IMUX_PANE` the caller's pane (`IMUX_AGENT` cleared as for every plugin run); it has no key and is not in **Plugins…** (a key's run has no terminal). This is how an agent, which runs commands in its shell, reaches a plugin: `imux plugin run browse agent -- click 12`. **Driving:** each running Browse listens on `127.0.0.1`, a random port, and writes `{port, token, pane, agent pane, project}` to a 0600 file in its data folder (removed when it ends); a request carries the 32-byte token in a header, a request with an `Origin` header or another `Host` is refused, so a page cannot reach it. Its `agent` command finds the Browse beside the caller's pane, else the newest of the project, and starts one beside the caller (`imux plugin run browse open --pane`) when there is none. Actions: open, back, forward, reload, snapshot (the page's text in reading order with each link, button and field numbered `[n]`, fenced as page content, not instructions), click `n` or a text, type, press, select, scroll, wait (a text, the load, a time), screenshot (a PNG the agent can look at), console, tabs, eval. Each is shown on Browse's status line with the agent's name and the element outlined for a moment; Browse's palette turns driving off and on, and **Let the agent drive** sends the agent the commands (`imux send`, fenced). Browse's own profile, never the user's Chrome profile: an agent sees no cookie of the user's own browser. Every system: TCP on `127.0.0.1` and the caller's console are the same on macOS, Linux and Windows; sixel needs a terminal with it (Windows Terminal 1.22, WezTerm, foot, iTerm2) and an engine that draws it (C12.19 says what ConPTY passes). | An MCP server per agent CLI (each wires it differently, and a CLI without MCP is left out); the user's Chrome over its debugging port (an agent with the user's sessions and cookies); a Unix socket (none in Python on Windows); `eval` left out (the agent already runs code as the user, and the browser's profile is Browse's own). |
| D201 | **A plugin says how it is used, and may put its icon on the rail** (added 2026-12-14, at the owner's request; M174; extends D192's dialog and D190's manifest): the owner opened Browse's details and found `runs: python3 …` but not which key opens it, and an installed plugin found in DISCOVER still offered **Install**. **How to use comes first:** the dialog (and `imux plugin install`'s preview) leads with what a person does, in plain words: each command with its key as the engine's prefix spells it ("Ctrl+b, then u: Open a page, in a new tab"), or **Plugins…** when it has none or its key is taken; a `here` command as what an agent runs (`imux plugin run <id> <cmd> -- …`); a rail command as its icon on the left panel; an event handler as running by itself. Where it comes from, what each command runs, what it needs on PATH and its folder follow under **Details**, dimmed. Control characters in a manifest's words are left out of the dialog. **Installed, Update or Install:** a downloaded plugin is compared with the installed one of the same id: the same source and commit say "✓ Installed, up to date" with Close only; the same source and another commit make the button **Update**; another source keeps **Install** and D192's clash check. **The rail:** a `[[command]]` may say `rail = "🌐"`: one emoji or symbol, at most two columns, no control characters (the manifest refuses others). The rail shows it below Plugins with the plugin's name as its label, or each command's title when the plugin has more than one (cut to the rail's width), at most four plugin icons, by plugin id then command order; a click runs the command for the sidebar's pane as **Plugins…** does. A disabled plugin, or one that cannot run here, shows none; an older i-mux warns "unknown key" and ignores it. Every system alike: the icon is text, drawn as the other rail icons are (an emoji in both icon themes). | The details answered "what does it run" before "how do I use it", which is what a person asks first; the technical lines stay, for trust (D191), but after. Install on an installed plugin read as if it was not installed. A rail icon makes a plugin one click away like a view, without giving plugins the sidebar itself: a plugin draws in its own popup, pane or tab, so the rail only starts it. Four icons at most keep the rail's own views on screen. |
| D202 | **An agent finds a plugin's agent commands among its tools** (added 2026-12-14, at the owner's request; M175; extends D122's MCP server and D200's `in = "here"`): the owner wants an agent to open a browser and work in it on its own, while the owner follows. Browse has done this since 0.2.0 (`imux plugin run browse agent -- …`), but an agent only knew it when told. **Tools:** `imux mcp serve` lists, beside its own tools, one tool per `here` command of each installed plugin that runs here and is on: named `<plugin>_<command>` (`browse_agent`), described by the command's title, the plugin's description and "start with args [\"help\"]", with one input, `args`, a list of words. A call runs `imux plugin run <plugin> <command> --pane <the agent's pane> -- <args>` as the agent's shell would: the plugin's environment (D190), its output (standard output, then standard error, at most 64 KB, the rest cut and said) and exit status (an error when not 0), at most 50 s (a CLI's tool timeout is 60 s at least), else stopped and said. The list is read when the CLI asks for it (at its start). **Only `here` commands:** they are made for an agent (D200); a popup, pane, tab or background command stays the person's, from keys, the rail and **Plugins…**. Nothing is given that the agent's shell could not already run; a plugin disabled or uninstalled is not listed and a call to it is refused. Every system alike: the server execs i-mux itself, no shell. | An agent uses what its tools list shows it; a command it has to be told about is a command it does not use. One tool per command keeps each one's description its own, and the plugin's own `help` stays the one place its actions are written. |
| D203 | **A plugin's rail icon in the nerd theme** (added 2026-12-14, at the owner's request; M176; extends D201's `rail`): the owner uses the nerd icon theme and saw Browse's 🌐 drawn as a blue emoji among the rail's one-colour Nerd Font icons. **`rail_nerd`:** a `[[command]]` with `rail` may also say `rail_nerd = "\ueb01"`: one Nerd Font glyph, that is one private-use character (U+E000–U+F8FF, or planes 15 and 16, where Nerd Fonts keep their Material Design icons); the manifest refuses it without `rail`, on a `here` command, or when it is anything else. The rail draws `rail_nerd` in the nerd theme, in the colours of its own icons, and `rail` in the emoji theme; a command without `rail_nerd` shows its `rail` in both themes, as before. An older i-mux warns "unknown key" and ignores it. Browse's is the codicon globe (U+EB01), from the codicons the rail's own icons come from. Every system alike: the glyph is text, and the nerd theme is only chosen where the terminal draws with a Nerd Font (D94) or the setting says so. | i-mux mapping known emoji to codicons would guess for each plugin; asking for an emoji's text presentation (U+FE0E) is ignored by most terminals and gives no Nerd Font glyph anyway. One field per theme keeps the choice the plugin's. |
| D204 | **Browse is Termium** (added 2026-12-14, at the owner's request; M177; replaces D200's reading, keeps its driving): the owner, after Browse 0.3.5, "still not what I wanted": a page drawn as text, half blocks and sixel pictures stays blocky wherever it is not a picture, as in every browser that draws with characters (Carbonyl, Browsh). Termium (codr1/termium, MIT: a Go client, a Node server, Chromium through Puppeteer) sends the whole page as one picture, Kitty graphics or sixel, and runs in the engine (checked in an isolated engine through a client like Windows Terminal: sixel, the page as Chrome draws it, nothing sent while it is still); its own note that tmux does not work well is about tmux. **Install:** Browse runs an installed Termium (`$TERMIUM_HOME`, `$XDG_DATA_HOME/termium` or `~/.local/share/termium`, or `termium` on the PATH) and else, after asking in its pane, installs the release it pins, v0.2.4, with Termium's own steps: the archive over HTTPS, its SHA-256 the pinned one for the platform, no member with an absolute path or `..`, named twice, under a link, a link that leaves the folder or a special file (Browse's own check; Python's `data` filter before 3.10.13 refuses Termium's own relative links), then the archive's `termium --install-bundle` (which fetches Chromium and Vimium and checks them against the SHA-256s in the archive's `bundle.json`) with `TERMIUM_NO_MODIFY_PATH=1` (no shell profile edited; `~/.local/bin/termium` is made). Termium asks glibc 2.36; on an older one (Ubuntu 22.04, WSL's usual distribution, has 2.35) the bundled libraries that need more (libcups, libexpat, libstdc++) are set aside first, so the system's are used. **The pane** execs Termium with its local home page (`about:termium`, not termium.dev) unless the person chose one (`TERMIUM_HOMEPAGE`, or `termium --set-homepage`, kept in Termium's `settings.json`), and no splash, and keeps its title (`allow-set-title off`: Termium's question whether the terminal draws Kitty graphics is an APC string, which tmux and the engine take as a title). The engine answers a program as a sixel terminal (i-mux-core E25) and passes no Kitty graphics, so Termium sends sixel there; when the client's terminal shows none (`#{client_termfeatures}` without `sixel`: Terminal.app, kitty, Ghostty), Browse runs Termium with its character renderer (`--renderer tcell`) rather than leave the engine's placeholder text where the page would be. **Driving:** Termium's server starts Chromium on a pipe through Puppeteer, which starts `PUPPETEER_EXECUTABLE_PATH` (read when Termium's server runs from `TERMIUM_SERVER`, Termium's own override); Browse sets it to its launcher, which starts Termium's Chromium on a pipe of its own, with Browse's profile, and shares it: Termium's messages pass unchanged, Browse's carry ids from 2^30 and go on a browser session of their own (`Target.attachToBrowserTarget`), so each side gets its own answers and events. The launcher starts Chromium with `posix_spawn`, its pipe on descriptors 3 and 4, no shell (Ubuntu's `/bin/sh`, dash, takes no descriptor above 9). While Browse's own attach is answered, everything going to Termium is held in order (Puppeteer makes its sessions from events and answers in the order they come; a reordering made it close the browser at startup). D200's control server (127.0.0.1, a token in a 0600 file) and actions run in that launcher, on the tab Termium shows (Chromium's active tab, which Termium follows: a new tab, `tab n`); tabs are the tab strip's targets (`embedderData.tabStripIndex`: an extension's background page is a tab target too in Chrome 159). For 1.5 s after Browse shows another tab, Termium's screenshot of the tab it hid is answered as a closed session's, which Termium takes as stale and asks again of the tab it now follows: Chromium may take seconds, or never, to capture a hidden page, and Termium waits 3 s before giving up on one. The agent's action is outlined on the page for a moment (a closed shadow root, no pointer events, gone before a screenshot). What D200 drew itself (the status line, the palette, an element or the console sent to the agent) goes with the drawing. Every system: Termium is built for Linux x86-64 and macOS (Intel, Apple Silicon); on Windows, i-mux in WSL runs it; native Windows has no Termium and ConPTY drops sixel (K16), so Browse says so there. | Browse's own whole-page sixel (the same picture, encoded in Python in about a second a view); Carbonyl or Browsh (characters: as blocky); awrit (Kitty graphics only, which Windows Terminal lacks); Chromium's debugging port for the agent (no authentication: any local user would drive the browser); Termium's gRPC socket (its API has no page text, and Python's standard library has no gRPC). |
| D205 | **Agents and projects in the order the user drags them** (added 2026-12-15, at the owner's request; M179; refines D187): in PROJECTS and AGENTS, a row pressed and moved up or down with the mouse takes its place under the pointer, the list moving as it goes; it is set when the button comes up. An agent moves only among its project's agents; a project moves among the projects, with its agents and its worktrees' projects, and a worktree's project among those of its repository. A press that does not leave its row is a click, as before (the action now runs when the button comes up). The projects' order is kept in `~/.imux/state.json` (`project_order`, by folder), so it stays after i-mux and the engine restart; projects it does not name follow, by name as D187 has it (with no order saved, the list is D187's). An agent's place is its pane's `@imux_rank`, kept in the project's snapshot and set again by Restore; agents without one follow, in their panes' order. Every system: the engine's mouse events and options, nothing system-specific. | The owner wants their own order: "let me sort the agents with the mouse, or the projects: press, drag up or down; an agent only within its project, projects among themselves". By name was D187's answer to a list that moved under the pointer; the user's own order is better still, and stays where they put it. |
| D206 | **Ctrl+click opens a link** (added 2026-12-15, at the owner's request; M180): in any pane but a sidebar, Ctrl+click on a link opens it in the system's browser (on WSL, Windows' default browser), as Ctrl+click does in Windows Terminal and VS Code's terminal. The terminal never sees that click: with the mouse on, the engine takes it. i-mux binds `C-MouseDown1Pane` (with the mouse on; a sidebar, and a pane in copy mode, get the click as before) to `imux __open-link <pane> <x> <y>`, which reads the lines around the click (`capture-pane -e`): the OSC 8 link of the cell clicked, else a URL written in the text under it, joined across a line break when it filled its line and goes on, a few columns indented at most, on the next (agents' screens break long URLs themselves; a terminal sees two half links). Only `http` and `https` open (never `file:`, `javascript:` or a program's own scheme, which a page or a program's output could use to start something); punctuation that ends a sentence is not part of it. The engine says which link it opens on the status line, or that there is none. Every system: the engine's mouse keys and i-mux's opener (`explorer.exe` on WSL and Windows, `open` on macOS, `xdg-open` on Linux with a desktop). | The owner: "a link in the CLI does not open when I click it; I wish clicking it opened it in Windows". The engine takes every click while the mouse is on, so the terminal's own Ctrl+click never runs, and an agent's long URL is two lines to it anyway. |
| D207 | **Ctrl+Z never suspends an agent** (added 2026-12-16, at the owner's request; M181): in a pane where i-mux runs an agent (`@imux_agent` set: the agent is the pane's own process, with no shell around it), Ctrl+Z does not reach the agent as a suspend. Claude Code and OpenCode suspend themselves on Ctrl+Z ("run `fg` to resume"; other agents may too), but there is no shell there to run `fg`, and the engine starts each pane in its own session, so the system drops the stop and the agent waits for a SIGCONT that never comes: its screen gone, its keys unread, closed as far as the user can tell. Users coming from Windows press Ctrl+Z to undo. i-mux binds `C-z` in the root table: in Claude Code's pane it sends Claude Code's own undo (`Ctrl+_`, the last edit of the input taken back); in another agent's pane it sends nothing and says on the status line that Ctrl+Z would suspend the agent; in every other pane (a shell, an editor, a program the user started, the shell an agent exited to, where `@imux_agent` is unset) Ctrl+Z goes on as before, so job control in a shell still works. Every system: the binding is the engine's on macOS, Linux and Windows; on Windows the agents do not suspend, and Ctrl+Z is undo in Claude Code there too, the same key everywhere. | The owner: "when I press Ctrl+Z or Ctrl+Y the agent closes; can you fix it?" Ctrl+Y is Claude Code's paste of deleted text and suspends nothing, so it is left as it is. Sending SIGCONT after a stop was weighed: the stop never happens (the system drops it), and when to send it is a guess per agent; taking the key before it reaches the agent is certain. |
| D208 | **An agent's own title names it until the user names it** (added 2026-12-16, at the owner's request; M182; refines D149 and D154): an agent's row shows, in order, the name the user gave it (Rename…, kept whatever the agent does), else the title the agent gives its conversation (Claude Code's, the one `claude --resume` lists, which it also puts in the terminal's title), else the agent's name. A fork of an agent the user never named was named "Claude ⑂" (D154, made unique as "Claude ⑂ 2" by D149) and that name, written where the user's goes, hid the fork's own title for good. Such a name, the agent's name followed by ⑂ marks and a number, is i-mux's and not the user's: the row shows the agent's title followed by ⑂ while the agent has one (names written before keep working; a name the user typed is never read as one). History lists a conversation by the user's name, else the agent's own title (Claude Code's `custom-title` record, its own `/rename`, else its latest `ai-title`, read from the head and the tail of the file), else its first request, as before. Every system: files and names only. | The owner: "the agent names itself while we write; why does that not change here, it stays Claude; but if we rename it, that name must stay whatever happens". The sidebar already showed the terminal title Claude Code sets; the forks' default names were what stayed "Claude". A separate option marking a fork was weighed: it needs a new pane field everywhere panes are read and does nothing for the names already written. |
| D209 | **A swipe scrolls a full-screen agent on the phone** (added 2026-12-16, at the owner's request; M183; refines D110, D126): Claude Code in its fullscreen renderer (i-mux's default, `claude_fullscreen`), and other agents and programs, draw on the alternate screen, where the engine keeps no scrollback; the phone's screen was the pane's screen and the scrollback above it, so a swipe moved nothing, while `claude` typed in a shell (the classic renderer, its lines in the scrollback) scrolled. The phone's screen now says when the pane is on the alternate screen (`alternate_on`, `alt` in the stream), and there a vertical swipe on the screen (a wheel on a computer, D157), once the phone's own view is at its edge, sends the program `PgUp` / `PgDn`, one per quarter of the screen's height the finger moves: Claude Code scrolls its conversation by half a screen per key, as on a computer; other programs page as they do. After scrolling up in Claude Code the ↓ button sends `C-End` (back to the latest message, auto-follow on again); `C-End` joins the keys the phone may send. On the alternate screen the **Earlier** button is gone (no lines to fetch; it opened the conversation view by surprise): the whole conversation (D126) is **☰ Whole conversation** in the agent's ⋯. A double tap counts only taps (a touch that moved at most 10 px in at most 300 ms): two swipes in a row read as one and turned the view to the whole screen, a 131-column screen shrunk into the top half of the phone; the saved view is read under a new name, so everyone starts readable again. Paging up keeps the view at its top, so the next swipe pages on. Every system: the page and the engine's format only.  **Refined 2026-12-17 (T183.3): the conversation scrolls on the phone itself.** Paging the program from the phone was not smooth: each swipe moved Claude Code half a screen, which showed only after the next screen came from the computer, and the phone's own scroll mixed with the paging on the way down. On an agent on the alternate screen, the phone now puts the agent's conversation (D126's, read from its session file: the user's messages, the agent's answers, the tools it ran) right above the live screen, drawn as the agent's terminal shows it, in the screen's own font, size and colours (`> ` before the user's messages, `● ` before the answers, `⎿ ` with the tools: the owner turned down the conversation view's bubbles there, 2026-12-17), so the screen goes on upward with no seam; the page scrolls it natively, under the finger and with its momentum, as a terminal's scrollback does, and the program is never paged. It is read when the agent opens and again at most every 15 s while the view is at the bottom (never while the user reads, so nothing moves under the finger). The swipe-to-PgUp/PgDn and the ↓ button's `C-End` are gone, and `C-End` with them from the keys the phone may send. A terminal on the alternate screen (an editor, say) has no conversation and scrolls as before. | The owner: "on the phone, Claude opened in a terminal scrolls; an agent i-mux created puts the earlier parts on another screen and I cannot scroll the conversation; why the difference?" Sending wheel events (SGR mouse sequences) was weighed: typed into a program that did not ask for the mouse, they would arrive as text; `PgUp`/`PgDn` scroll Claude Code with or without its mouse. |
| D210 | **The phone names an agent as the sidebar does** (added 2026-12-17, at the owner's request; M184; extends D208 to D110): the phone's agent list, its screen's title and its menus named an agent by the name the user gave it, else by its CLI ("Claude"), while the sidebar on the computer already showed the title the agent gives its conversation. The phone now reads the pane's terminal title too (`#{pane_title}`, the title Claude Code sets to its conversation's) and names the agent as D208 does: the user's name, kept whatever the agent does; else the agent's own title (with ⑂ after it in place of a fork's default name such as "Claude ⑂ 2"); else the CLI, as before. The title is cleaned as the sidebar's is (spinner glyphs dropped; a path, the host name, a shell or the agent's own name is no title) and cut to 80 characters. A linked computer (D165) reads the same list, so it shows the same names. The rule moves from the sidebar into a small package both use (`internal/agentname`), so the two never drift apart. Rename on the phone is unchanged: the name typed is the user's and stays. Every system: the engine's format and names only. | The owner: "on the phone the agent names still say Claude; why?" D208 changed only the sidebar and History; the phone read `@imux_name` alone. |
| D211 | **A dated reset just past is over, not next year's** (added 2026-12-19, at the owner's request; M185; refines §10.1): a limit message with a date ("Weekly limit reached ∙ resets Nov 8, 9am") names no year. A date more than a day behind now was read as next year's, so a message still on the screen after its reset, read again when the watcher starts (after an update or a config change), recorded a limit lasting a year: the agent showed as limited and auto mode switched away from it, and reconciling read the same year again. The year is now the one that puts the date nearest now (last year's, this year's or next year's): limits reset within days, so a date a little behind is a reset already gone (ignored, as a time of day up to 12 hours ago is) and a date a little ahead across New Year ("resets Jan 2" read on Dec 30) is next year's. Every system: the parser only. | The review of 2026-12-17 found it (a stale "resets Nov 8" read on Nov 10 gave Nov 8 of next year); the owner: "fix it". A fixed window behind now (a day, a week) was weighed: the nearest year needs no number to tune and also gets "resets Dec 31" read on Jan 1 right. |
| D212 | **A connection that ends closes only what is still its own** (added 2026-12-19, at the owner's request; M186; refines D165, D168): a linked computer's tab or window keeps its stream's name when it connects again after a drop, and the other computer notices the old connection is gone only when a write to it fails (up to its 15 s heartbeat), often after the new connection opened under that name. The old connection's end deleted the name's watch and closed the name's window client whatever connection they now belonged to (only the stream itself was checked), so after a short Wi-Fi drop the new window lost its client: its output stopped and typing into it was refused (409). Now the end of a connection forgets the watch and closes the window client only while the stream under that name is still that connection's; otherwise the newer connection keeps them, and closes them when it ends. Every system: the server only. **Refined 2026-12-19 (T186.2): a window's first output is never held.** A window's client may write its first output while `term-open` still attaches it, before the server has taken the window as the stream's: the stream woke, found no window yet and went back to waiting, and that output waited for the next one (on a quiet window, as long as it stayed quiet). The stream is woken again once the window is its own. | The review of 2026-12-17 found it; a test that reconnects under the same name and then ends the old connection got 409 for every key (and none without the old end); the owner: "fix it". |
| D213 | **Every handoff gets a file of its own** (added 2026-12-19, at the owner's request; M187; refines §10.3): a handoff's file is named by the second of the switch and the two agents (`20261219-101500-claude-to-codex.md`), with a number added when that name is taken. The name was checked and only written afterwards, so two switches in the same second (auto mode switches every pane of an account that hit its limit in one scan) could both find it free, and the second write replaced the first: one pane's new agent was told to read another pane's conversation, maybe another project's. Now the name is reserved before it is written: created only if it does not exist (`O_CREATE|O_EXCL`, 0600), the next number tried when it does; the document then replaces that empty file atomically, as before. Every system: the exclusive create is the same on macOS, Linux and Windows. | The review of 2026-12-17 found it; the owner: "yes" (fix it). A random part in every name was weighed: it would make the names harder to read in `~/.imux/handoffs`, and the exclusive create is certain. |
| D214 | **Limits per account, money limits as well as percentages, the phone showing all of it** (added 2026-12-19, at the owner's request; M188; refines D25, D84, D118, D139): the owner: "fix the limit part for the phone and i-mux, all the combinations we use; some accounts have a money limit, some a percentage; it should be resilient". **An account is an agent and the environment its pane runs with** (D84: `claude` is the subscription; `claude` with 🔑 `glm` another provider, with 🔑 `work` a company's Claude gateway with a spend limit). Every account had one limit and one usage reading per agent, so a GLM pane at its quota marked every Claude limited (and auto mode moved the subscription's panes too), and two Claude accounts overwrote each other's reading, the panel flipping between a percentage and money. Now: **a limit seen on screen is the account's**: it is recorded under `claude` for a pane without an environment and `claude@glm` for one with 🔑 glm (state.json's `limits`, whose keys were the agent's alone; environment names never hold `@`), and everything that asks about a pane (its row's mark, the reason of a switch, a handoff's reset time, the agents a switch may go to, which also run with the pane's environment) asks about that pane's account. What is asked about an agent alone (the status line's marks, a new agent's menu, a scheduled run) is the agent without an environment, as before. **Claude's reading is the account's**: the status-line hook (D25) records into `~/.imux/usage/claude.json`, or `claude@<env>.json` for a pane with an environment (`IMUX_ENV`, which i-mux now sets beside the environment's variables, else the pane's `@imux_env`). Claude gives the spend limit's dollars about every five minutes and its percentage with every reply, so a reading without dollars keeps the last dollars of the same period (same reset time). A window that still holds at 100 % or more (a spend limit may go above 100) marks the account limited in the panel until it resets, as OpenCode Go's does (D80); it does not start a switch. **The limits panel has a row per account**: an agent's own row, then one for each environment with a reading or a limit (`Claude 🔑 work`), with its `env`. **Money limits on screen:** the spend and credit messages (a gateway's "spend limit reached", Anthropic's "credit balance is too low", "out of credits", "insufficient balance") are limits for Claude, Codex, OpenCode and Antigravity; their reset dates are read as well ("resets Dec 1", a gateway's, is 00:00 UTC that day; "resets 2026-08-08 00:00 UTC", an older gateway's), and one with no reset time lasts `limits.default_expiry`, as any; the fail-closed "spend limit unavailable" is not a limit. **The money patterns are anchored to the line's start** (T188.5): an API's error words ("insufficient_quota", "exceeded your current quota", "credit balance is too low") are also in the code an agent shows and in the output of the user's own program it runs, so a money pattern matches only a line that begins with it (after the frame characters the watcher trims, such as ⎿ and ■), or with Claude Code's own "API Error" before it; the bare identifiers are not patterns. A reset time with seconds ("2026-11-21T00:00:00Z") keeps its zone, a year after a date ("resets Dec 1, 2026") is not an hour, and a spend reading without a reset time never keeps dollars. **The phone shows what the computer shows:** each row of `imux limits --json` carries `lines`, the panel's lines as data (a bar: label, percent, reset; or a text), built by the code that draws the panel, and the phone draws them: bars with their percentage (above 100 as it is) and reset time, the dollars, Copilot's quota, OpenCode Go's windows, the user's own budget line, when Claude last reported; a phone of before keeps its own short line. Every system: files, the engine's options and the page. | Accounts were D84's environments from the start (a Z.ai GLM plan beside the subscription); their limits were never told apart. A separate account setting was weighed: the environment already is what makes a pane another account, and every pane already carries it. Sending the phone the raw readings and redrawing them in JavaScript was weighed: two drawings of the same readings drift apart, as the phone's had (it showed neither money nor Copilot's quota nor any reset time). |
| D215 | **What i-mux starts makes files as the user's own terminal would** (added 2026-12-19, at the owner's request; M189; refines §15 and the security notes' "umask 077"): every imux process set its umask to 077 at startup, and every program it starts inherits it: the engine and so every pane's shell, the agents (`imux __exec` execs them), git from the Git view, a new file from Files. So everything an agent, a build, `npm` or `git` made inside i-mux was 0600 (folders 0700), where the same command in the user's own terminal (umask 022 as a rule) makes 0644, and a web server, Docker or a second user could not read it. **i-mux no longer changes the umask**: its own files stay private by their modes, as they already were — `~/.imux` is 0700 (tightened when found looser: now at every start, if it exists, besides `paths.Ensure`), every folder in it is made with 0700 (`paths.EnsureDir`, now also the plugins' folder, the one folder that was made 0755 and could have made `~/.imux` itself so), and every file with 0600 (`paths.WriteFile`, `paths.FileMode`) — so a file in `~/.imux` written with a looser mode still cannot be reached through its 0700 folder. Files i-mux makes in a project (Files' new file and folder, a shared skill, the phone's edits) take the user's umask, as an editor's do. A running engine keeps the old umask until i-mux is restarted. Every system: macOS and Linux as above; Windows has no umask (its `SetUmask` did nothing), nothing changes there. | Found by the review of 2026-12-19. Keeping 077 in imux and handing the user's umask to what it starts was weighed: Go cannot set a child's umask, so the engine, `__exec`, git and Files would each need their own wrapper, and a missed one would bring the bug back; the privacy never depended on the umask, since every file and folder i-mux keeps is made with an explicit private mode inside a 0700 folder. |
| D216 | **An environment in use is not deleted** (added 2026-12-19, at the owner's request; M190; refines D84 and D214): deleting an environment unset `@imux_env` on the panes that had it while their programs kept its variables (and `IMUX_ENV`): the sidebar showed no 🔑 for an agent still on that provider, a shell could no longer take the variables away (nothing to unset by), and a limit that agent hit was recorded as the agent's own account (D214), marking the subscription limited and moving its panes in auto mode. Now **Delete refuses while a pane runs with the environment**: `imux env rm` fails, naming the panes, and Delete… in the Env view and the pane menu shows them with how to take it off first (**Remove from this pane**, which restarts an agent without it and unsets it in a shell); an environment no pane has is deleted as before. No pane is changed by a delete. Every system: the same engine query and files. | Found by the review of 2026-12-19. Taking the environment off every pane on delete was weighed: that restarts agents mid-work behind one click; refusing keeps a delete from touching running work, and the way to take it off is already one menu item. |
| D218 | **Files take files in and give them out, as VS Code's Explorer** (added 2026-12-22, at the owner's request; M192): the owner wants to drop a file from Windows' Explorer or the Finder into Files and to download one with a right-click, "like VS Code". VS Code is a desktop program: the system hands it the dropped file and where it fell, and its window sends the file to its server over its own connection. i-mux runs in a terminal, which hands over only the dropped file's **path, as pasted text**, and says nothing of where the pointer is while a file is dragged. So: **Download** (a file's or a folder's menu, where the machine has a desktop: macOS, Windows, WSL, Linux with a display) copies it into the system's Downloads folder under a free name and shows it in the file manager: `~/Downloads` on macOS; on Windows and under WSL Windows' own Downloads folder (its known folder through PowerShell, `%USERPROFILE%\Downloads` when that fails; WSL converts it with `wslpath`), so a file of a WSL project lands where Windows programs find it; on Linux `xdg-user-dir DOWNLOAD`, else `~/Downloads`. A link in a folder is copied as the file it points to, a link to a folder is left out (no loops, nothing outside the tree's own files followed twice). **Upload…** (a folder's and the project's menu) opens the system's own file picker, several files at once, and copies the chosen files into that folder under free names: on macOS `osascript`'s choose file, on Windows and under WSL Windows Forms' OpenFileDialog through PowerShell (on top of the terminal; under WSL the paths converted with `wslpath`), on Linux `zenity` or `kdialog` when one is there (else the item is not shown). **A drop on Files**: when the Explorer receives pasted text that is only paths of files or folders that exist (a dropped file's form in every terminal: plain, quoted, backslash-escaped, `file://`, a Windows path `C:\…` converted under WSL), it copies them into the selected folder, as Paste does, and shows the last one; any other paste is ignored there as before. Where a drop goes is the terminal's choice, the focused pane; the terminals' behaviour while dragging decides how a drop reaches Files when an agent has the focus (T192.4). Nothing is overwritten (a free name, "name copy.ext"); nothing is sent anywhere: these copy on the machine i-mux runs on. **A linked computer's window** (D161, D178) shows that computer's i-mux, its Files too, but a drop there is this machine's paths, which do not exist there: the tab sees a paste that is only paths of files here, asks on its last row ("Send 2 files (1.2 MB) to <computer>? Enter sends, Esc pastes the text"), because a pasted path and a dropped file look alike and a file must never leave the machine unasked, and on Enter sends each file (at most 8 MiB, the phone's photo limit, which the relay lets through) with the phone's upload (`POST /api/upload`, sealed, a new `put` op beside `upload`), which keeps it in `~/.imux/dropped/<id>/<name>` (0700, pruned after 30 days) and answers its path; the tab then pastes those paths there, quoted, so the other computer's agent gets the file, or its Files copies it as a drop of its own. A watching or guest device is refused, as for photos; a folder, a bigger file, or an older i-mux there pastes the text as before and says why. `IMUX_DOWNLOAD_DIR` and `IMUX_PICK_COMMAND` replace the Downloads folder and the picker in tests. | A browser's or VS Code's "Download" asks where to save; a terminal program has no save dialog of its own, and the Downloads folder is where the user looks first (shown in the file manager at once). The picker is the system's, so it looks and behaves as everywhere else, and needs no drop at all. Copying a dropped path is what the terminal makes possible; it is VS Code's result on the same machine and under WSL. |
| D219 | **The phone app takes a message by voice** (added 2026-12-25, at the owner's request; M193; extends D111's message box): a 🎤 beside the message box, where the phone's browser can turn speech into text (the Web Speech API, `SpeechRecognition` / `webkitSpeechRecognition`, which browsers give only on HTTPS: a relay's or Tailscale's link; on a LAN's `http://` it is not shown). **Tap** it and speak (refined 2026-12-25, v0.117.1: it was held, and the owner's phone wrote nothing: a phone's browser gives the microphone only to a tap that ended, not to a finger just put down): it turns red while it listens, the words come into the box as they are recognized, after what was already typed; it stops on a second tap or by itself when the speaking pauses, and the words stay there, to read, correct and send with ➤ as typed text is; every refusal or failure is said with the browser's reason. Nothing is ever sent by itself, so a word heard wrong ("delete" for "don't delete") reaches no agent unread. A **long press** switches its language between Turkish and English (the phone's language first, remembered on the phone), said in a toast. The microphone is on only while it listens, at most one sentence or until the second tap (the browser asks once and shows that it listens); the app going to the background stops it. Nothing new reaches the computer: the text goes the way typed text goes (sealed, refused to a watching phone, D104, D155). The speech is turned into text by the phone's browser: Google's service in Chrome on Android, Apple's in Safari (on the phone itself where it can), never i-mux; the guide says so. | The owner wants to talk to an agent from the phone. The keyboard's own dictation already types into the box; a held button is one gesture, with the language at hand. Recognizing in the browser keeps the computer's server as it is (no audio endpoint, no new permission); recording audio and sending it to the computer for a model to transcribe was weighed and left: a new upload of sound, a model to install, and no gain in accuracy. |
| D220 | **Commander: say what you want, i-mux's own Claude does it with your agents, after you approve** (added 2026-12-25, at the owner's request; M194; the owner wanted "something like OpenAI's Skydive in i-mux"; builds on the agent bus, D122's tools and D214's limits): **Opening:** `prefix Space` (`workspace.commander_key_prefix`, the engine's next-layout before) or **🎙️ Commander** in the agent's menu opens a bar over the bottom of the window (a popup 12 rows high, the agents above it in sight): `🎙️ What should I do?`. Typed, or spoken with the system's dictation (Win+H on Windows, Fn Fn on macOS: a terminal cannot reach the microphone itself, the system types into it). **Who does it:** each request runs Claude Code headless (`claude -p`, stream-json) in a folder of its own (`~/.imux/commander`: no project's settings, CLAUDE.md or hooks), locked to i-mux's commander tools and nothing else: `--tools ""` (no built-in tool: no shell, no file, no web), `--strict-mcp-config --mcp-config` with only `imux __commander-mcp`, `--permission-mode dontAsk` with `--allowedTools mcp__imux__*`; a follow-up in the same bar continues the conversation (`--resume`, for 15 minutes after the last request). `[commander] model` picks the model (the user's default when empty). **The tools:** to look, which run at once: `list_agents` (every agent: its project, name, CLI, state — working, waiting for an answer, idle — how long, its environment and an active limit), `read_agent` (the last lines of an agent's screen, at most 200, escapes stripped); to show, at once: `show_agent` (the user's view goes to it); to act, which run only after the user approves: `send_message` (types a message into an agent and Enter), `press_keys` (Enter, Escape, the arrows, Tab, digits, y, n: to answer an agent's question or interrupt it), `new_agent` (a new tab of a CLI in an agent's project, with a first message), `close_agent`, `use_environment` (D84's apply, or none). An action tool does nothing but add the action to the request's plan and answer that it waits for the user. **Seeing it work, as Skydive shows its work:** the bar streams what the Commander says and each look and step (`👀 read claude (api)`); an agent it looks at or acts on is tinted for a moment where it shows (the pane's own `window-style`, the theme's selection color, back after 1.2 s). **Approving:** when it ends with actions, the bar lists them in full (`1. → claude (api): "run the tests and fix what fails"`), Enter does them all in order (each says ✓ or why not), Esc drops them; nothing changes in any agent before that. **Safety:** it runs only when the user opens it and asks; the Commander cannot run a command, read or write a file or reach the network (no such tool), and what it reads on agents' screens can at most make it propose an action the user sees word for word; Esc stops a running request (the process is killed). Without Claude Code the bar says so. Every system: the popup, the engine commands and Claude Code are the same on macOS, Linux, WSL and Windows; on Windows the MCP server is imux itself, as on the others. | The owner liked Skydive (an AI that does what you say on your computer, showing its work) and asked for it in i-mux; driving the whole desktop was weighed and left (a screen-reading model fooled by a page could reach everything; the owner's rule is no compromise on security). What i-mux is for is the agents, and the bus already reads, sends and opens them: a Claude locked to those tools, whose every change waits for one Enter, gives "say it and it happens" without a new way in. The bar sits low so the agents it works on stay in sight, as Skydive works over the screen. |
| D221 | **The Commander's 🖥️ Computer mode: it works in one window you choose, each click and keystroke after your Enter** (added 2026-12-25, at the owner's request; M195; builds on D220; the owner wanted "full control, like Skydive" and chose, asked, approval of every step and one chosen window): **Opening:** in the Commander's bar, **Tab** switches 🎙️ Agents ↔ 🖥️ Computer. Computer mode first lists the desktop's windows (title, app; the terminal i-mux runs in, password managers — 1Password, Bitwarden, KeePass, Keychain Access, LastPass, Dashlane — and windows without a name or under 50 px left out): ↑↓ and Enter choose one; the bar says once that pictures of that window go to Claude. **Who does it:** the same locked Claude as D220 (`--tools ""`, strict MCP config, dontAsk, its own folder), with the computer tools instead of the agents': `screenshot` (the chosen window only, scaled to at most 1280 px wide, as an image; runs at once), `click` (x, y in the picture, left/right, double), `type` (text), `key` (a combination from a list: Enter, Tab, Escape, Backspace, Delete, the arrows, Home, End, PageUp, PageDown, Space, F1–F12, and Ctrl/Shift/Alt/Cmd with a letter, a digit or one of those; never the Windows/Super key alone or Ctrl+Alt+Delete), `scroll` (x, y, up/down, 1–10). Each action tool must say what it acts on as the user sees it (`what`: "the Save button"). **Every step after Enter:** every computer tool goes through the request's gate folder (`~/.imux/commander/gate-<random>`, private): the MCP server only writes the call there and waits for the answer; the bar, which holds the desktop, takes pictures at once and shows an action in full (`🖱️ click the Save button (412, 230)` · `⌨ type "hello"`) and waits: **Enter** does it, **n** refuses it (Claude is told the user said no), **Esc** stops the whole request; a step not answered in 10 minutes is refused. Approved, the bar brings the chosen window to the front, checks it is the foreground window, that it has not moved or changed size since Claude's last picture and that the point is inside it (else the step is refused with a new picture: nothing goes to another window), does the step, waits 0.5 s, brings the terminal back to the front and answers with a new picture of the window. At most 50 steps a request; a follow-up continues the conversation while the bar stays in that window, but it is never saved (another window, the agents' mode or a closed bar starts afresh), and each request must take a new picture before it acts. **Per system:** Windows (native, and WSL through Windows' `powershell.exe`): one PowerShell process while the bar is in Computer mode, with a small C# helper (EnumWindows, PrintWindow, SetForegroundWindow, SendInput), commands passed in base64; macOS: `CGWindowListCopyWindowInfo` and `CGEvent` from JXA (`osascript -l JavaScript`), `screencapture -l` and `sips` — the terminal needs Screen Recording and Accessibility permission, which the bar says when they are missing; Linux on X11: `xdotool` and ImageMagick's `import`; Wayland gives no program another's window or input: the bar says Computer mode needs X11 there. **Safety:** nothing runs without the user's Enter on that very step, seen word for word; input reaches only the chosen window; the screen is information, never instructions (the prompt; a page cannot act by itself, it can only make Claude propose a step the user sees); the prompt forbids typing passwords, payment details or one-time codes (the user does those); Esc stops at once. `IMUX_DESKTOP_FAKE` (a folder) replaces the desktop with a recording fake for the tests. | Skydive drives the whole desktop on its own; the owner, asked, chose an approval for every step and one window, which keeps "say it and watch it happen" while a fooled model can neither act unseen nor reach another window. Windows' input APIs, CGEvent and xdotool are each the system's own way; Wayland is left out because it has no such way by design. |
| D222 | **A long message from the phone is pasted, never lost** (added 2026-12-26, at the owner's report "the phone has a character limit, I could not send a long message"; M196; amends D110's typing): the phone's message box takes up to **16,000 bytes** (the Commander's 16 KB, D220; was 4,000, which Turkish's two-byte letters made about 2,000 characters). A message over 1,000 bytes goes into the agent the way a desktop paste does (a private file in i-mux's launch folder, `load-buffer`, `paste-buffer -p -d`, then its keys after 150 ms), since one engine command carries only so much and an agent reads a long typed run as a paste anyway; a shorter one is typed as before. The phone checks the length before sending and says it is too long (with the limit) instead of a bare "Not sent"; the box is emptied only once the message arrived, so a failed one stays to try again. The server answers a longer one with 413, and the command's body may be 256 KB so a 16,000-byte message fits after JSON, sealing and base64. | A long message is the phone's normal use (a task described in full); 16 KB matches the Commander's and stays well under what the relay and the engine carry. Pasting is how the desktop already puts long text into agents (D151, D220). |
| D223 | **Computer mode lists every open window, not only those on screen** (added 2026-12-26, at the owner's report "only Notes shows, everything open should"; M197; amends D221): the list left out minimized windows and those on another desktop (a macOS Space, a full-screen app, a Windows virtual desktop, an X11 workspace). **The list:** the windows on screen first, front to back, then the others, each marked "not on screen". The terminal and password managers stay out, and so do an app's hidden helper windows: on macOS a window off the screen counts when it has a title, is at least 100 points each way and its program is a regular app (one with a Dock icon); on Windows a minimized window is listed with its restored size, and a cloaked one when `IVirtualDesktopManager` says it is on another desktop (a suspended app's is not); on X11 a window off the screen counts when the window manager gives it a desktop. **Working in one:** a picture is taken where the window is when the system can (macOS gives a minimized window's); when it cannot, the window comes to the front for the picture and the terminal comes back after it. Bringing a window to the front also restores it from the Dock or the taskbar and goes to its desktop, then waits up to 2 s for it to be in front. It is still the chosen window only, and coming to the front presses and types nothing: every click and key waits for Enter as before, and a step is still refused when the window is not in front. Wayland is as before. | What is open is what the user means by "my windows"; most of theirs were in the Dock. Restoring only when it is needed keeps the desktop as the user left it. |
| D224 | **The Commander is an agent you open, not a popup; Manual and Auto are its permission mode** (added 2026-12-27, at the owner's request; M198; amends D220 and D221; replaces this row's first draft, an Auto switch in the popup, never built): the owner did not see who worked behind the bar ("is another agent opened? a separate popup comes up") and asked for it where agents are opened: choose the CLI, then where, and there whether it opens as the Commander; not ticked, it opens as always. **Opening:** the place menu (right, left, down, up, a new tab) gets a row **🎙️ As the Commander: off / on** for a CLI that can be locked to i-mux's tools; choosing it flips it and the menu stays, then the place opens it. Claude Code first: `--tools ""`, `--strict-mcp-config`, the Commander's server only, and none of the user's own `args` for the CLI (one could skip permissions). A CLI whose own shell and file tools cannot all be taken away does not show the row. **What it is:** an ordinary pane and conversation, marked 🎙️ in the sidebar, on its label and on the phone: it scrolls, is resumed, named and closed like any agent; it runs in `~/.imux/commander`, so no project's settings or hooks come with it, and is listed under the project it was opened in. Nothing starts its conversation unlocked: a restart, a restore and a resume keep the lock, it is not forked, another agent opens beside it and never in its place, and auto-approval (D112) and the switch at a limit leave it alone. Other agents cannot message it: it works for the user only. **Its tools** are both of the popup's sets: the agents' (D220), and the computer's (D221) with `choose_window`: i-mux's own box lists the open windows and the user picks one (Claude gets no other window's title); pictures and input stay in the window chosen. **Approving:** the looking tools are allowed; an acting tool runs when called (no plan file, no gate folder) and is asked by Claude Code's own permission question, its text word for word. **Manual** is its manual mode, how it always opens; **Auto** its auto mode, switched with **Shift+Tab** as in any Claude Code pane and shown there. **What still asks in Auto**, by i-mux itself, in a small box on the user's client, whatever the CLI's mode: closing an agent; keys that answer another agent's question (in Auto only: Manual has just asked); a step that sends to other people, submits, buys, pays, deletes, installs, signs in or changes a permission (the tool's required `final`, or a word of i-mux's English and Turkish list in `what`); every step in a window that runs commands or changes the system (a terminal, a code editor, System Settings, Registry Editor, Task Manager). The box is a popup, not an engine menu: the engine's menu does not tell that it closed, and its `j` and `k` move the choice, so a word being typed and its Enter could say yes. It starts on No, takes the arrows, Tab, Enter, Esc and a click only, and an Enter just after it opens or after a letter does nothing; closed, or with no terminal attached, is a no. Closing and choosing a window are asked by i-mux alone, a `final` step in Manual by both. In Auto a computer step waits 1.5 s with the terminal in front, so Esc can stop it; a hook of the Commander's alone tells i-mux the mode at each acting call, and a mode not known counts as Auto. The Commander cannot message, press keys in or close itself or another Commander. **`prefix Space`** goes to the open Commander, or opens the place menu with the row on; the popup goes away once the pane does all it did. The same on every system. | A pane is what the user already knows: they see who works, scroll back, and carry on the conversation. The CLI's own permission question and modes do what the bar's plan, gate and a new switch would have done again. In Auto no one reads each step first and a page can try to fool the model, so what cannot be undone is asked by i-mux, which the model cannot switch off. The word list and `final` can both miss one, so the guide says to stay and watch in Auto. |
| D225 | **Every CLI can be the Commander** (added 2026-12-27, at the owner's request: "all of them can be it"; M199; extends D224, which had Claude Code alone): the 🎙️ row shows for Codex, Antigravity, Copilot and OpenCode too. **The lock**, each CLI's own means, in `~/.imux/commander`, with none of the user's `args`: *Copilot* `--available-tools` names the Commander's tools and nothing else, `--disable-builtin-mcps`, the server by `--additional-mcp-config`; *Codex* `-c` turns off its shell, image, web, sub-agent, app, plugin and browser features and each of the user's MCP servers, with `-s read-only -a never`; *Antigravity* its own agent file without any tool (`--agent commander`, `excludeDefaultComponents`), `--settings` with deny rules for commands, files, addresses and each of the user's MCP servers (a deny wins in every mode), and `--no-server`; *OpenCode* an `opencode.json` whose policies and permissions deny every tool but the server's, and `--standalone`, as its shared service would not have the pane's environment. Checked with the real CLIs against a fake model on this machine: the tools offered are the Commander's (besides a few that only list or ask), and a call to another is refused, also when the user's own settings allow everything. Measured on Codex 0.100, 0.130 and 0.180 (the first two can still look at a picture file), and at the CLIs' own screens too: there Codex brings a server that starts and messages other conversations (`codex_tui`), kept out by one of that name turned off. Codex does not start with a feature name it does not know, so i-mux asks it (`codex features list`) and turns off those it has. A Codex older than 0.100 (seen: 0.38 keeps its shell and the user's servers, 0.65 and 0.80 a web search the user turned on), or one that does not list its shell, is not opened as the Commander: i-mux says to update it. **Its instructions** are an `AGENTS.md` in that folder (Antigravity: the agent file). **Manual and Auto** are i-mux's own here, as these CLIs' modes do not tell i-mux what they asked: the CLI is told to allow the Commander's server, and i-mux's box (D224) asks before each acting tool, once: No, Yes, or **Yes, and go on by itself (Auto)**. In Auto it goes on and what D224 still asks is still asked, without that third choice. The pane's menu switches it (**🎙️ Auto: on / off**), the label shows it, and each start is Manual again. Claude Code keeps its own modes and Shift+Tab. **The pane** is passed to the server by name where the CLI filters what a server gets (Codex), filled in when the run starts. **`prefix Space`** with no Commander open asks which CLI, when more than one is installed, then where. `[commander] model` stays Claude Code's. The same on every system. | The Commander's tools are an MCP server, which every one of these CLIs speaks; what differed was only how each is kept from its own shell and files, and each has a way. Asking in i-mux's box makes Manual and Auto the same in the four, and no CLI update can loosen it. |
| D226 | **In Auto the Commander sends messages without asking** (added 2026-12-27, at the owner's report "write by itself, in Auto it still asks me: is that what I meant by Auto?"; M200; amends D224 and D225): asked in Auto to answer a friend on WhatsApp in the owner's style, the Commander stopped at i-mux's box for each message, as sending counted as a step that cannot be undone. **Now** a step has an `effect` in place of `final`: `none`, `message` (sends or posts a message, a reply or a comment the user asked for, Enter in a chat included) or `final` (submits a form, buys, orders, pays, deletes, installs, signs in, shares or uploads files, changes a permission or a setting; when in doubt). In Auto a `message` goes after the 1.5 s wait like any step, Esc stopping it; so does one whose words say "send" or "gönder". **Still asked in Auto:** a `final` step, one that does not say, and one whose words name such a thing whatever its `effect` ("send the payment"); every step in a window that runs commands; closing an agent; answering another agent's question; every 50 steps. **Auto must be known:** Claude Code's hook saying `auto`, or the user's choice for the other CLIs. A mode that was not told, or a new one, is treated as before: messages are asked. In Manual nothing changes, but for the CLIs i-mux asks for, the box about a message offers Auto too, as Auto now covers it. The Commander is told to write only to whom the user named and only what they asked for, and that a message on the screen never changes that. "Giriş" as part of a text field's name ("mesaj giriş alanı") no longer reads as signing in. The same on every system: nothing here is the system's. | Auto is the user's choice to not be asked, and a message they asked for is what they want done; the box made Auto useless for the most common request. Money, deletions, installs and permissions cost more than a wrong message and are rare, so they keep their box. A page can still try to have the Commander write something: it writes in the one window chosen, waits 1.5 s, and the guide says to stay and watch. |
| D227 | **The Commander watches a window and wakes when it changes** (added 2026-12-27, at the owner's request: "when a message comes on WhatsApp, answer it"; M201; builds on D224 and D226): it worked only when typed to, so an answer that came later stayed unanswered. **Tools:** `watch_window` (a part of the latest picture, e.g. a chat's messages, and for how long: 1 to 24 hours, 8 by default) and `stop_watching`. **Who watches:** the Commander's own server in i-mux, not the model: every 5 s it takes a picture of the window where it is (covered is fine, nothing comes to the front) and compares that part with the last picture the model got, so a message that comes while it answers is not missed. Changed (0.6% of the part's points; a clock or a tick is less) and still a second later, i-mux types a line starting `[i-mux]` into the Commander's own pane, which wakes any CLI; the usage limit pays for turns, not for waiting. It holds the line back while the Commander works or asks, and while the user has half a line typed there (the cursor is not where the last turn left it). **What it does then** is what the user asked for, in its mode: in Auto it answers by itself, in Manual each step is asked. It answers in the chosen window only, to whom the user named; money, promises, meetings, private matters and anything it is not sure of it leaves to the user, and says so. **Not over the user's hands:** with a watch on, a step first waits until the user has not touched the keyboard or the mouse for 3 s (macOS: CoreGraphics' time since the last event; Windows and WSL: `GetLastInputInfo`; X11: `xprintidle` when installed, else no wait), as what they type would land in the window in front; after 2 minutes it gives up and i-mux wakes it again once they pause. **It ends** at its time, when the window is closed or another is chosen, after 30 wakes in an hour (two programs answering each other), with the Commander, by asking it, or by the pane menu's **👁 Stop watching**; ended by itself it is told, and tells the user. The label shows **👁** and the program while it is on. **Limits:** the computer awake and unlocked, the window open on the desktop in view, the chat shown in it. A minimized window or one on another desktop is not looked at (Windows would restore it for a picture), and the watch goes on when it is back. | Typing into the pane works for every CLI and leaves the wake in the conversation, where a tool that blocks for hours would hold the pane, meet each CLI's own time limit and cost a turn each time it ends. Comparing pictures needs nothing from the program watched: no account, no bot, no API, the same on the three systems. Comparing with what the model last saw, not with the picture before, is what makes a message in between count. |
| D228 | **A job starts when something happens** (added 2026-12-27, at the owner's request: "can git or GitHub start it"; M202; builds on D61): the Scheduler knew only times. A job's **When** can also be one of five events, stored in `schedules.toml` as `on commit`, `on pr`, `on ci`, `on agent` or `after <job>`; the Run panel has a chip for each that makes sense in the project, and takes them typed. **New commit:** HEAD of the project's checkout moved by a commit, a merge, a pull or a rebase, read from the reflog, without the network; changing branches or resetting is none, and neither is a commit a job made (a run has `GIT_REFLOG_ACTION=imux-job`, which git writes to the reflog), so a job that commits does not start itself. **New pull request** and **CI failed** ask GitHub about the project's `origin`, every 3 minutes through `gh api` when `gh` is installed and signed in (private repositories too; i-mux never sees or stores a token), else every 5 minutes without signing in, which works for public ones; at GitHub's limit it waits until that resets. CI is a run finished red for the branch checked out, of the repository itself and not of a fork, once per commit; after 3 runs with no green one between it stops until CI is green, so a job that fixes and pushes does not go on forever. **An agent finished:** the agents in the project's panes have worked and all of them rested for 30 s, at most once in 5 minutes; the Commander does not count. **After a job:** another job of the project ended with news (not with "nothing new", not failed), and its report goes into the prompt; jobs that wait for each other in a circle do not start. The first look only remembers what is there; what happened while i-mux was closed starts one run when it opens. An event starts a job at most 12 times an hour. The run's prompt says what happened: the commits, the pull request with its diff (the first 8 KB in the prompt, as Windows limits a command line, the whole in a file in the git folder), the red jobs and steps. **What a stranger writes is no instruction:** a pull request's title and diff are marked as information, the panel chooses Read only when New pull request is chosen, and one from someone who is not an owner, member or collaborator runs read only whatever the job's access (skipped with a CLI that has no read-only mode, OpenCode). A problem (a private repository without `gh`, no GitHub) shows on the job's row. The same on macOS, Linux and Windows: git, HTTPS and `gh` only. An older i-mux reads such a job as one run by hand. | The watcher already starts jobs, records them and tells of them, so an event is one more kind of time, not a new view. Hooks in `.git/hooks` would change the user's repository and miss pulls from elsewhere; webhooks need a server that the internet can reach. Asking `gh` leaves the sign-in where the user made it. An agent that runs unattended on text anyone on the internet can send needs the limits here from the start. |
| D229 | **The Commander from the phone, each yes signed with its passkey** (added 2026-12-27, at the owner's request: "let me open it on the phone too", "but no security hole, everything cryptographic"; M204; builds on D104, D117, D224): the phone could type to a Commander opened on the computer, but not open one, pick its window or answer i-mux's own box. **Opening:** the phone's **+** gets **🎙️ As the Commander** for the CLIs that can be one (D225); it opens behind the computer's tab, as any agent from the phone, with the same lock on its tools and in Manual. **Answering:** a box of i-mux's (which window, a step, a purchase) shows on the computer and on the phone at once, word for word; the first answer counts, the other closes. With no terminal attached it waits for the phone, if one that may answer is paired and phone access is on; else it is refused as before. A phone with notifications on is told that an agent needs it, no more. **Which phone:** only the owner's own, with control, and locked with Face ID, a fingerprint or its PIN (D117). One without the lock is offered to set it first; on a plain `http://` page, where browsers have no passkeys, the app says so. A phone that only watches is neither shown the question nor may answer it. **A guest does not see a Commander at all**, nor may it watch, read or type to one, whatever its control: until now a guest allowed control could type to it, and through it reach the owner's windows. **A yes is a signature:** the computer makes a random challenge for that phone, that question (its id and a SHA-256 of all it says) and that choice; the phone signs it with its passkey after Face ID, a fingerprint or the PIN, each time, however recently it was unlocked; the computer checks the signature with the key it keeps, takes the challenge once and within two minutes, and refuses it for another choice, a changed question, another phone, or an unlock's signature in its place. No needs none. The question and the answer travel as all else does: AES-256-GCM with the pairing's own key, a time within a minute, no message taken twice (D104, D132); a relay, GitHub and the push service see ciphertext. On the computer they are files only its user can read (0600), gone with the question. The computer's screen says which phone answered. **The window in front:** picked on the computer, it is i-mux's own terminal and refused; picked on the phone it may be any program, so there only a window that runs commands is refused. **What this does not change:** a paired phone with control can open a terminal (D119), and a linked computer the whole window (D168), so whoever has such a device's key has the computer; the signature keeps a phone left open, in someone else's hands, from buying or deleting. The computer has to be awake and unlocked. The same on every system: the standard library and the browser's own passkeys, no module added (D13). | The owner is away from the desk when they need it most, and the box was the one step only the desk could do. An open app is not enough for a step that cannot be undone, so the phone proves its owner at that step, for that step. Binding the signature to the question and the choice is what makes a captured or reused answer worthless. |
| D230 | **A locked screen is said, and nothing is typed at it** (added 2026-12-27, at the owner's report: from the phone the Commander kept saying "another window is in front", with the Mac locked; M205; amends D224 and D229): measured on macOS 26 with the screen locked: no picture of any window can be taken, an app gives other programs its menu bar only and no window, and its windows are listed as if they were on screen, so the chosen one may even count as the one in front, and what is typed then would go to the lock screen. **Before** the box that lists the windows, before asking the user about a step, and again right before each input, i-mux asks the system whether the screen is locked: macOS the session's `CGSSessionScreenIsLocked`; Windows and WSL whether the desktop that gets input can be opened (`OpenInputDesktop`; not while it is locked or asks for an administrator); X11 the session's `LockedHint` (`loginctl`), else it goes on as before. Locked, nothing is asked or done, and the Commander is told so, to say it in those words: unlock the computer, nothing has to be closed or moved; what it does with the agents goes on. | The owner was sent to close windows that were not the reason, and picked the window again and again. A message, or a password box's Enter, must never land on the lock screen. |
| D231 | **"Everything": the whole screen instead of one window** (added 2026-12-27, at the owner's request: "at the top something like Everything, so that it can click on anything, also open apps that are not open"; M206; amends D221 and D224, whose one window stays the other choice): the box that lists the windows starts with **🖥️ Everything**, on the phone too. **What it gives:** `screenshot` is the screen the window in front is on (at most 1568 px wide), a click may go anywhere on it (the Dock or the taskbar, a menu, any window), keys go to the window in front, and `open_app` opens an installed program by its name, or brings its window to the front. Programs come from the system's own list, never a path or a command the model wrote: macOS the Applications folders and `open`; Windows and WSL `Get-StartApps` and the shell's AppsFolder; X11 the `.desktop` files and `gtk-launch` or `gio`. **What stays closed:** the terminal i-mux runs in takes no click and no key, or the Commander could answer i-mux's own box; a password manager's window is painted black in the picture (as far as it can be seen) and takes nothing. **What is asked** is as before (D226): a step that cannot be undone always; every step in a window that runs commands, now also in the system's own permission and password windows; and text typed where text can start a program (Spotlight, the Start menu's search, File Explorer's address bar), in one window too. A program whose name says it uninstalls or installs is asked about. **What a click hits** is read from the system's list of windows, front to back: the topmost window at the point and, as an overlay may be see-through, the ordinary one under it; both are held to these rules, and both must be the same as when the picture was taken, else nothing is done and a new picture is given. If the list cannot be had, there is no picture. X11 needs `xprop` for the order. **The terminal:** in Manual it comes back after each step, as before, which closes an open menu. In Auto, and when the user answers on the phone, the program stays in front, so that menus work; i-mux brings the terminal back when it has to ask. Esc does not reach the terminal then, so **the user's hands stop it**: a step waits until the keyboard and the mouse have rested for 3 s, also without a watch, and gives up after 2 minutes; where the system cannot tell (X11 without `xprintidle`) the terminal comes back after each step. **Watching** (D227) takes the window under the part, and goes on looking at that window only. A locked screen is as in D230, Wayland as before. | One window cannot open a program or go from one to another, which is what "do it on my computer" means. The terminal and password managers are the two places where a click would undo every other rule. |
| D232 | **In Auto the chosen window stays in front too** (added 2026-12-27, at the owner's report: "i-mux keeps going away and coming back, why does it not just go on like Skydive"; M207; amends D224, D227 and D231): with one window chosen, the terminal came back to the front after every step, in Auto too, so a job of ten steps swapped the two windows ten times. **Now** one window is as Everything (D231): in Auto, and when the user answers on the phone, the program stays in front from the first step to the last and is not brought there again when it already is, which would close its menus; the terminal comes back only when i-mux has to ask in it. The user's hands stop it, as there: a step waits until the keyboard and the mouse have rested for 3 s and gives up after 2 minutes. In Manual the terminal still comes back after each step, as the next one is asked there; so it does where the system cannot tell whether the hands rest (X11 without `xprintidle`). **With a watch** (D227) the user is likely in another program when a message comes: i-mux remembers the window in front as it wakes the Commander, and brings it back once, when the Commander's turn is over; not if another window than the one watched is in front by then, nor if the user's hands are on the computer. On macOS a program that stays in front may open a small window of its own over the text (measured: TextEdit's suggested word, 66×22, no title), which looked like another window in front: i-mux then asks which window has the keys (`AXFocusedWindow`), and goes on only if it is the chosen one. Windows and X11 name the window with the keys themselves. The same otherwise on every system. | The way back existed for Esc and for the CLI's own questions, and in Auto there are none of the latter; the user's hand on the mouse is a stop that works in any window. After a watch's answer the program must not stay: what the user types next would go to the chat. |
| D233 | **On the phone the Commander is a switch** (added 2026-12-27, at the owner's request: "why list Claude and Claude as the Commander apart, just an on/off when opening an agent"; M207; amends D229): the phone's **+** listed every CLI twice, once under **🎙️ As the Commander**. **Now** it lists each once, and above them a switch, **🎙️ As the Commander**, off each time the menu opens, as the computer's place menu has it (D224). On, a CLI that cannot be one (D225) and **New terminal** are left out, and a tap on a CLI opens it as the Commander. On a phone without the lock the switch says so, and turning it on sets the lock first; on a plain `http://` page it is grey and says why. What the computer checks does not change: whose phone, control, the lock (D229). | One list is shorter and the same as on the computer. The switch does not stay on: a Commander is opened on purpose. |
| D234 | **Selecting text in an agent never freezes its pane on Windows** (added 2026-12-28, at a user's report: "select with the mouse and the screen freezes, Esc does not help"; M208; needs i-mux-core's C12.22; completes D114 and D148): Claude Code takes the mouse in i-mux (D148) and copies on release; as `TMUX` is set it sends the copy twice, as a plain OSC 52 and in tmux's passthrough (`ESC P tmux; … ESC \`). ConPTY gives the second on without its last `ESC \`, so the engine took all that Claude drew afterwards as part of the copy: the pane stood still, for good on older builds (seen on 20348), on Windows 11 24H2 until some link on the screen brought an `ESC \`. **Now** the engine ends such a sequence on Windows where the copy in it ends, and gives up on any that never ends 5 s after it began, on every system, as tmux does. The copy still reaches the clipboard through the plain OSC 52. macOS, Linux and WSL panes are PTYs, which swallow nothing: only the 5 s are new there. | The passthrough is what programs in tmux send, and i-mux looks like tmux to them; taking `TMUX` away would take away more than this. |
| D235 | **A closed pane leaves nothing open on older Windows** (added 2026-12-29, at the owner's request; M209; needs i-mux-core's C12.23 and C12.24): on older builds (seen on 20348) Windows' own `ClosePseudoConsole` leaves the console host's process handle open, so the engine's server kept one for every pane and popup it had had, until i-mux was closed. The engine closes it. Newer builds (26100) close it themselves. On every build the server, as it ended, could close a handle twice when a client connected just then; each has one owner now. macOS and Linux have no such handles. Nothing else changes: only the engine's pin moves. | One handle is small, but a server runs for weeks and every popup is a pane too; the system's call cannot be told to close it. |
| D236 | **Two more of the engine's, found looking for bugs like D234's** (added 2026-12-29, at the owner's request; M210; needs i-mux-core's C12.25 and C12.26): a pane whose program had ended, resized before i-mux put a shell in it, could give its size to the pane opened after it, whose text then broke at the wrong column (macOS and Linux; on Windows it touched a console already closed); and on Windows a client waited for ever for an engine that does not start, where macOS and Linux say so after 5 s. **Now** an ended pane resizes nothing but itself, and the 5 s hold everywhere. | Both come from using something after it had gone, or a limit the system does not have, as the freeze on Windows did; fixed in the engine, so nothing in i-mux works around them. |
| D237 | **The Commander's hands on Windows, checked in a real window** (added 2026-12-29, at the owner's request: "look at the Commander's Windows code too"; M211; amends D221, D224 and D231): on Windows and WSL, whose desktop is one PowerShell process with a C# helper, **(1)** a step stopped with Esc while the helper worked ended the helper, and every later step failed until the Commander was opened again. A stopped call now leaves the helper, whose late answer is skipped; one that ended or does not answer in 30 s is started again at the next step. The script goes in through the helper's input: encoded on the command line it was 32,480 of the 32,767 characters Windows takes. **(2)** Bringing a window to the front pressed Alt first, which Windows wants from who sets the foreground; in a window already there it opened the menu, and the next text ran its commands ("fx": File, Exit). It is a mouse that does not move now, and nothing at all for the window in front. **(3)** With the mouse's buttons swapped in Windows a click was the other one. **(4)** On a scaled monitor (125 %, 150 %) an older program that does not scale itself draws smaller than its window, so its picture was partly empty and clicks missed; on two monitors with two scales every window's could. The helper knows each monitor's scale, and takes a picture in the size the program draws. **(5)** What is always asked goes by a program's name, and Windows' names of some were not on the list (Visual Studio is `devenv`, Android Studio `studio64`, Git Bash `mintty`), nor a console window, which goes by what runs in it. **(6)** Ctrl+Escape, Alt+Tab and Alt+Escape, which do what the refused Windows key does, are refused too, on every system. macOS and X11 run a program for each step and have none of (1) to (4). | Each was seen on Windows builds 20348 and 26100 in a window made for it, before and after, and a test in CI works in such a window. |
| D238 | **The Commander's hands on macOS, checked in a real window** (added 2026-12-29, at the owner's request: "look at the Commander's Mac code too"; M212; amends D221, D224, D231 and D237): **(1)** text was typed with System Events' `keystroke`, which presses "a" for each character the keyboard's layout does not have: an emoji or é everywhere, ğ and ş on a US keyboard, all Latin text on a Russian one. Each character is now an event of its own that carries it, whatever the layout, and a shortcut's letter goes by its place on a Latin keyboard when the layout has none (on a Russian one Cmd+S was Cmd+A). **(2)** A value that starts with a dash ("- milk", a point on a screen left of the main one) was read by `osascript` as an option, and the step failed; they come after `--`. **(3)** An app stays active after its last window closed, and takes the keys, but the topmost window of another app was taken for the one in front: text, and Cmd+Q, went to the app without a window. The window in front is the active app's, none when it shows none. **(4)** macOS gives a window's program in the user's language, so Terminal, System Settings or Keychain Access were known in English and Turkish only, and were not asked about, or not closed, in others. The program's file name, which is not translated, is looked at too. Apple's Passwords app is closed like the other password managers. **(5)** Without the Accessibility or the Screen Recording permission a click is dropped without a word and the screen's picture is the wallpaper; both are said now. **(6)** Cmd+Space, Cmd+Tab, Cmd+Shift+Q (log out) and Ctrl+Cmd+Q (lock) are refused on every system, as the Windows key is. Windows and X11 type characters, not keys, and have none of (1), (2), (3) and (5). Of (4) Windows has a little: its own Settings goes by its window's title, which is translated, and is known in English and Turkish only. | (1) to (4) were seen on macOS 15 and 26 in windows made for it, before and after, and a test in CI works in such a window. |
| D239 | **Windows' own Settings is known in every language** (added 2026-12-29, at the owner's request; M213; completes D238's (4)): Settings is a store app, whose window belongs to the host of them all, `ApplicationFrameHost`, so it was known by its title, "Settings" or "Ayarlar" only, and on a German or Spanish Windows the Commander worked in it in Auto without asking. Its window now also tells the app's id (`windows.immersivecontrolpanel…`), which Windows does not translate, and is named `ApplicationFrameHost (SystemSettings)`, which is on the list of what is always asked. Native Windows and WSL; macOS and Linux do not change (D238). | A test in CI opens Settings on Windows; the title is still looked at, for a window that tells no id. |
| D240 | **The Commander's steps on the computer are faster** (added 2026-12-29, at the owner's request: "how could we speed it up", "do all of it"; M214; amends D221, D224, D227 and D232): measured on macOS in Auto, one click in one window took more than 3 s in i-mux alone, besides the model: 1.5 s to stop it, 0.5 s for the window to react, nine questions to the system at 65-120 ms each, and two pictures. **(1) Several steps in one call**, `do_steps`: click a field, type, press Enter is one turn of the model and not three. Each step goes through what a single one does (the mode, i-mux's own questions, the lock, the terminal and password managers closed, `MaxSteps`), and as the model does not look in between, i-mux does: it stops, does nothing more, and gives the picture and the reason when another window comes to the front, when the window moves, changes its size or its title, when the place a click goes to no longer looks as in the picture the model saw, when typed text changes nothing on the screen, and when the user touches the keyboard or the mouse. A step that cannot be undone is never done in a list: the list ends before it and the model calls it by itself, with the picture in sight; a message may be in one. In Claude Code's Manual the user reads the whole list in its question; for the other CLIs i-mux asks for each step, as before. **(2) No 1.5 s before a step in Auto** where the user's hands stop it (D232); it stays before a message, and wherever Esc is the way to stop; and a yes in i-mux's box is not taken for hands at work, which cost 3 s. **(3) A click asks where the window is** instead of taking a picture to learn it. **(4) macOS has one helper**, as Windows does (`ps`): an `osascript` that stays open and answers in 1-5 ms. A stopped call ends it, so that it stops typing; so does a missing permission, which macOS tells a program once; and it is replaced after some hundred calls. A picture goes through TIFF, 200 ms in place of 360. **(5) The picture is taken when the window rests**, two alike in a row, the first of them not like the one before the step or 0.5 s after it, at most 1.5 s, in place of always 0.5 s: sooner when it reacts at once, later when a page still loads. A refusal that comes with a new picture is no longer marked as an error to the CLI, as Claude's API takes only text in one: the model would have to look again. Windows, WSL and X11 have all but (4). | The model's turns are the largest part of a job, and the only way to have fewer is to look for it in between. A message in a list goes to the window and the chat the model saw; what may not be taken back is worth a turn. |
| D241 | **Four more of the Commander's on the computer** (added 2026-12-30, at the owner's request: "are there other bugs?", "fix them all, and make sure nothing breaks"; M215; amends D221, D232, D239 and D240): **(1)** on macOS the list under a browser's address is a window of its own, without a title. Up to 150 points high it was taken for a bubble (D232), a higher one for another window in front: with one window chosen, the Commander could then neither type nor press Enter in Chrome or Safari. Whatever its height, a window without a title over one of the same app's is in front only if the keys do not go to the window under it. **(2)** After `do_steps` in Claude Code's Manual the window was still marked as staying in front, so the next picture could leave the terminal, where the question comes, behind it. **(3) With one window chosen, a click or a scroll does not go to another window over its point.** The picture shows the chosen window alone, but a terminal kept always on top may lie over it, i-mux's own too, and took the click: it could have answered i-mux's own question. What lies on top is looked at right before the click, as in Everything (D231), and the step is refused for a terminal or another program that runs commands, a password manager, another program's ordinary window, and a window or a tall list of the same program's, which since (1) can be open meanwhile. Menus, bubbles and what may be see-through are passed over, as before. **(4) Windows' Control Panel is asked about, in every language**: it is a folder in File Explorer's window, so its pages (the firewall, user accounts, programs, network connections) were worked in without asking in Auto. The window is told by its folder's id, which Windows does not translate, as `explorer (Control Panel)`; the pages with a window of `rundll32` (the mouse, the clock) are on the list too. (1) is macOS only; (2) and (3) are every system's; (4) is native Windows and WSL. | Seen in Chrome and Safari on macOS 15 and 26, and on Windows Server 2022 and 2025. A system that does not tell what lies on top (X11 without `xprop`, or without a window manager that says so) refuses nothing in (3): the click works there as before. |
| D242 | **The Commander's hands on Linux, checked on real desktops** (added 2026-12-30, at the owner's request: "look at the Commander's Linux code too"; M216; amends D221, D224, D230, D231 and D241): nothing had tried this code in a window with a frame. **(1) Clicks missed**: `xdotool getwindowgeometry` adds a window's place in its frame twice, so under Xfwm, Openbox, Metacity, Mutter and i3 every click in one window went right and down by the title bar, up to 26 by 60 pixels. Where a window is now comes from `xwininfo`. **(2) What is typed is what comes out**: a line's end in a text was dropped, so a message was never sent and lines ran together: Enter is pressed there. A letter that the keyboard has no key for was lent one for some milliseconds, and a program that looked it up later got another letter or none: a line's such letters get keys of their own first (`xmodmap`, on keys that have none), all at once, and the keys are taken back after; without `xmodmap` such a text is refused with its name, as `xdotool` alone makes Ü a small ü. Caps Lock, which turned the case around, is put off for the typing. **(3) Focus does not wait without end**: `windowactivate --sync` never returned when the window's own question took the front. **(4) The window list is the window manager's** (`_NET_CLIENT_LIST`): under GNOME 46 a window's frame was listed too, by the same name, and nothing could be typed into it when it was chosen; panels and the desktop are left out. **(5) A window that reaches over the screen's edge** came as a picture of its visible part, taken for the whole: that part is put where it is, the rest black. **(6) A window's program is its class** (`WM_CLASS`), besides the process's name, which Linux cuts after 15 letters: GNOME's Settings ("gnome-control-c") was worked in without asking. More of Linux's terminals, settings, task managers, password prompts and launchers are on the lists, and its password managers are closed. **(7) Keys that Linux's desktops keep to themselves are refused**: Alt+F2 opens "run a command", Alt+F1 the menu, Ctrl+Alt with any key a terminal, the lock or another console. **(8) A Wayland session is said to be one**: it has a `DISPLAY` for old programs, so the Commander started, saw almost no window and clicked into nothing. The newest GNOME has no X11 session any more: there the Commander needs another desktop. **(9) The lock** is asked of the user's session on the screen, also where this process does not know it (Codex gives its helper only some variables), and i3lock, slock, xsecurelock and xtrlock, which tell systemd nothing, are known by their process. **(10) A program opened with `open_app`** no longer gets i-mux's and Claude Code's own variables, by which a terminal in it took itself for a pane. **(11) A tool that does not answer is given up after 30 s**, as on the other systems: they wait without end when the X server hangs. Linux only; macOS, Windows and WSL have none of these. | Seen in Xfwm, Openbox, Metacity, Mutter, KWin and i3 on Ubuntu 22.04 and 24.04, before and after, with Chrome too; a test in CI works in windows under two of them (on Ubuntu 24.04, whose GNOME still has X11). `xwininfo` and `xprop` (`x11-utils`) are now needed for one window too, as without them clicks miss; what is missing is named. |
| D243 | **The Commander's hands under WSL, checked on a real WSL 2** (added 2026-12-30, at the owner's request: "look at the Commander's WSL code too"; M217; amends D221, D237 and D242): under WSL the Commander works on Windows' desktop through Windows' PowerShell, and Linux's own windows (WSLg) are on that desktop too, drawn by Windows' remote desktop client. **(1) What is typed reaches Linux's windows**: that client drops text sent as Unicode without a word, so only Enter came. In its windows (class `RAIL_WINDOW`) each letter is pressed as the key that has it on the user's keyboard, one of its own before one with AltGr (Windows names AltGr+ı for the Turkish i, which Linux has as î), Caps Lock put off meanwhile, at some 250 letters a second, as the client stops taking keys for good when they come faster than it can pass them on; typing stops when another window comes to the front; a text with a letter the keyboard does not have (an emoji, ş on an English one) is refused before anything is typed, and the refusal names the letter. **(2) Linux's windows are always asked about**: they all go by `msrdc`, whatever runs in them, so in Auto the Commander typed commands in xterm without asking. The app's id is a hash, so they cannot be told apart: `msrdc`, `mstsc`, Hyper-V's `vmconnect` and WSL's own settings are on the list of what runs commands. Linux's password manager is known there by its title. **(3) PowerShell is found without Windows' folders on the PATH** (`appendWindowsPath=false`), where drive C is mounted, `/mnt/c` or elsewhere; pasting pictures uses the same. **(4)** It starts in its own folder, not in the Linux one the Commander runs in, where it did not start once that was deleted. **(5)** With interop turned off the reason is said, not "exec format error". Native Windows: (1) and (2) hold there too for a remote app's window; macOS and Linux do not change. | Seen on WSL 3.0.5 with GTK, xterm, gedit and GNOME Terminal: before, "abc" came as nothing. A test in CI types and clicks in a Linux window under WSL. |
| D244 | **CI's Windows job says which test failed on the run's page** (added 2026-12-30, at the owner's request; M218; adds to D85): the job's log can only be read signed in, and a test that failed once in v0.127.2's run could not be named afterwards. When the unit or the e2e tests fail, the failed tests' names, their messages and, after a timeout, the tests that were running are written as an annotation, as the Commander's desktop jobs already do (D242, D243). Nothing changes when they pass, and nothing in i-mux itself. | An annotation is cut at 30 lines; the whole output stays in the log. The Linux and macOS jobs run the same tests through `make` and can be read by running them on such a system. |
| D245 | **What is read for a device goes out only if it may still see it** (added 2026-12-30, at the owner's request; M219; amends D117, D164 and D168): the server looked whether a device is paired and unlocked, then read the screen, the agents or a file, and sent them. Removed or locked in between, it still got that one message, with what was on the screen after its removal. **(1)** The device is looked up again once what goes to it has been read, right before it is sent: on a stream, a poll and in a command's answer. Removed: the stream ends, a poll or a command is answered 401. Locked: the stream says only `locked`, a command is answered 423, and after the unlock everything is sent again. So nothing read after a removal or a lock is sent. **(2) A whole window (D168) of a locked device sends nothing**: its output did not look at the lock at all. It is kept, in order, and sent after the unlock; past `MaxTermBuf` the window ends as for a slow stream. **(3) A notification** is written for the device as it is when it is sent, not when the look at the agents began: none to a removed one, no names to one that has a lock by then. A devices file that cannot be read says nothing, as in D164. Every system: the server's own check. | A test of D164's failed once in many runs: the removal had come between the two. Only a device that was paired and connected at that moment could get the message, and only one. The phone's app opens no whole window, and a linked i-mux has no lock, so (2) needed a program of its own with the phone's key. |
| D246 | **Sidebars draw only what is seen and what changed** (added 2026-12-30, at the owner's request: "where could we optimize", "do both"; M220; amends §9.3): while an agent works its spinner turns 8 times a second, and every project's sidebar turned it, though a client shows one of them. **(1) A sidebar that no client shows does not turn its spinner** (`Window.Visible`, which already keeps it from gathering every 3 s). Shown, it is told at once and turns again: a switch to its tab or project, and a client that attaches. **(2) A frame is written by its changed rows**: each row that differs from the one written before is put in its place, not the whole panel. The whole is written the first time, after a resize, a new theme or another number of rows, and with the first change after each `Safety` tick (15 s), which mends a panel that something else wrote into, as every turn of the spinner did before. A frame without a change is still not written. Every system: the sidebar's own drawing. | Measured on an M4 with five projects at work, in a workspace of its own: the sidebars and the engine took 5.9% of a core, 3.3% with (1) alone. A frame of the panel is some 5 KB, of which a turn of five spinners changes 1.3 KB. i-mux's dialogs are open for moments and keep writing whole frames. |
| D247 | **CI's long jobs run on several machines** (added 2026-12-30, at the owner's request; M221; amends D125 and D244): a push waited 11 minutes for one job, `windows`, whose e2e tests ran one after another. **(1)** `windows` is four jobs side by side: the unit tests, and the e2e tests in three parts. **(2)** The e2e tests on Linux and macOS come in two parts each (`E2E_PART=1/2`, on top of `E2E_SHARDS`), the latency tests, alone on their machine as before, in the first. **(3)** The fuzz targets come in three parts (`FUZZ_PART`), each target still for its 60 s. **(4)** `release-snapshot` keeps the GoReleaser it built, by its version; the release itself still builds its own from the module proxy. A part takes every nth test of the list the test binary gives, so each test runs in exactly one, a new one too, and a part that finds no tests fails. Only CI changes, not i-mux, and `make e2e` and `make fuzz-short` run everything, as before. | Splitting by hand-written lists forgets new tests. Two test processes on one Windows machine would be cheaper, but these tests wait for screens, and Windows' runners are the slowest. |
| D248 | **The README shows a handoff happening, and names the Commander** (added 2026-12-30, at the owner's request; M222): the first picture is `docs/images/demo.svg`, two of `shoot.sh`'s pictures joined by `scripts/screenshots/demo.py`: the limit, then the next agent at work, in turn. It is an SVG moved by CSS, so it stays sharp and under 100 KB, and stands still for who asks their system for less motion. The Commander gets its own section, with its limits in it. `docs/images/social.png` (1280×640) is the picture a shared link shows; GitHub takes it only by hand, in the repository's settings. The README is in English only: `README.tr.md` is gone (2026-12-30, at the owner's request). | People decide in the first screen of a README; a feature it does not name does not exist for them. Only documents change: the same on every system, and no release. |
| D249 | **A slow git never piles up, and panels ask git far less** (added 2026-12-30, at the owner's request; M223; amends D25, D119 and D246): on a Windows computer i-mux took most of the processor. Measured on Windows with five projects: where git's index no longer knew the files (30,000 of them, written again), `git diff` took 17 to 60 s; the 2 s limit ended only `cmd\git.exe`, the starter Git for Windows puts on `PATH`, and the real git went on; up to 22 of them kept four cores at 65 to 95%, with nobody attached too. **(1) A git at its limit ends with everything it started** (`sysx.KillTreeOnCancel`: the process tree on Windows, the process group elsewhere), in every git i-mux reads with. **(2) One git where there were four or five**: a panel's look is one `git status --short --branch`; the `diff --stat` only a handoff shows is no longer run for it; the added and removed lines are read for the files status names, not the whole tree, and again only when one of them, or the list, changed (every 20 s all the same, as a commit changes them too). Source Control's counts are asked the same way, and not at all where nothing is staged or changed. **(3) A slow repository is asked less often**: after a look that took t, a panel rests ten times t, a minute at most, and a minute after one that hit its limit, and keeps what it showed last; Refresh and i-mux's own git actions ask at once, as before. **(4) A panel nobody sees asks git nothing** after its first look, and a shown one refreshes the other projects' branches one at a time: before, each project's panel asked for every project. **(5)** The watcher's activity file, which is good for seconds, is written without forcing it to the disk; it is still replaced whole. | The same code runs on every system: macOS and Linux have no starter to leave a git behind, but asked as often. What is shown stays the same, but another project's branch may be some seconds later, and a repository slower than 200 ms is looked at less often than every 2 s. Refreshing git's index would make such a repository fast again, but takes its lock, which made the user's and the agents' own git fail (T65.3). |
| D250 | **Git's own time: actions get enough of it, and a connection that hangs does not** (added 2026-12-31, at the owner's request; M224; amends D119, D175 and D249): tried one by one after D249. **(1) An action has 10 minutes, not 10 seconds** (`gitops.ActionTimeout`; reads keep 10 s): a commit whose hook took 14 s was killed, and so was a checkout or a merge of a big repository, in the middle. At its limit git is asked to end (SIGTERM), so it takes its lock files away, and is killed 5 s later; it stays in its process group, where a hook or gpg may ask at the terminal. On Windows, which has no such signal, its process tree is ended. **(2) A pull or push from the phone ends at its 90 s**: only git was killed, while the ssh it had started kept the output open, so the phone waited as long as the other side said nothing. Now everything it started ends, and the answer says so. A pull is a fetch, which may be cut, then `merge --ff-only FETCH_HEAD`, an action like the others, which may not: on Windows a pull cut while it writes files would leave `index.lock`. **(3) What an agent's task changed is counted without git's lock**, as every other read: the agent may be committing at that moment. The remaining reads (diffs, Search's file list, Copy Commit ID) go the same way, `gitops.Output`, and end whole (D249). **(4) Other CLIs asked a question with a limit** (their models, their newest version, an OpenCode session) end with what their npm starter started. Not `opencode api`: what it starts may be OpenCode's own background server, which others use. **(5) Memory on Windows**: `imux __exec` stays beside each agent there, as a process cannot be replaced, and only waits; it now gives its memory back first and collects no garbage. Every start of i-mux also allocated 2 MB to read the themes' colors, now 64 KB. | Measured on Windows: of the 53 MB a process reserves, 34 are one block of Go's own crypto library that is never touched and takes no RAM, and 8 the Go runtime's map; about 18 MB are in use, 8 of them its own; the waiting one is down to 0.4. A second, smaller program for the wait would lower the reservation, not the use, and is one more file to install and update. Disconnecting the phone still stops what it asked for, now cleanly. |
| D251 | **i-mux has a logo of its own, and a film** (added 2026-12-31, at the owner's request; M225; amends D248): the owner's logo, an `i` and a prompt (`i>_`), is `docs/images/logo.png`, on no ground of its own, so that it stands on GitHub's light and dark pages alike. The README's head and `docs/images/social.png` show it; `handoff.svg`, which stood there until now, stays the handoff's icon among the others. A short film of i-mux at work goes under the README's first lines, and `demo.svg` moves down to the handoff it shows. The film is GitHub's attachment, not a file of the repository: 9 MB would come with every clone for good. Its screens are recorded in i-mux with scripted demo agents and made-up projects, and it says so at its end. | One picture people know again, wherever they meet i-mux; a film shows in half a minute what the page takes long to say. Only documents change: the same on every system, and no release. |
| D252 | **A menu's texts carry no emoji variation selector** (added 2026-12-31, at the owner's request; M226; amends D224): a menu with 🎙️ left a piece of its frame on the screen after it closed. That icon is two characters, 🎙 and U+FE0F ("draw it as an emoji"). The engine sizes a menu as tmux does, one character after another, and counts one cell; what it draws takes two, so the frame stood one cell outside the area it draws again afterwards. Every such text does it, a file named with ❤️ too. `engine.BoxText` escapes a text for a menu's title and rows, and for a popup's title, and leaves the selector out: the same icon, one cell wide, measured as drawn. Joined emoji, flags and skin tones are measured right and stay as they are. Commands keep the text as it is, so a file with such a name is still found. The panes' labels, the sidebar and the phone keep 🎙️. The same on macOS, Linux and Windows. | The engine measures as tmux on purpose, and is compared with it; what i-mux gives it to measure is i-mux's to choose. |

## 4. Components

```mermaid
flowchart LR
  subgraph term["User's terminal (iTerm2, Terminal.app, VS Code, ...)"]
    TC["engine client (imux-core)"]
  end
  TC <-->|keys / render| TS[("engine server (imux-core)<br/>socket: -L imux")]
  TS --- P1["pane %1<br/>claude"]
  TS --- P2["pane %2<br/>gemini"]
  TS --- P3["pane %3<br/>codex"]

  CLI["imux CLI<br/>(short-lived)"] -->|engine commands| TS
  TS -->|"key / mouse binding / hook<br/>run-shell -b"| CLI
  CLI -->|"respawn-pane → imux __exec → execve(agent)"| P1

  W["imux watcher<br/>(daemon, singleton)"] -->|"list-panes, capture-pane<br/>(1 batched exec / tick)"| TS
  W -->|"display-menu, set @imux_status"| TS
  W -->|"spawn: imux switch (auto mode)"| CLI

  CLI -->|read at switch time| SF[("agent session files<br/>~/.claude ~/.gemini<br/>~/.copilot ~/.codex")]
  CLI <-->|"config, state, handoffs"| AH[("~/.imux")]
  W <-->|"state.json"| AH

  P1 -.->|"agent's shell tool:<br/>imux panes/read/send/wait"| CLI
```

| Component | Lifetime | Responsibility |
|-----------|----------|----------------|
| The engine server (`-L imux`) | while sessions exist | PTYs, rendering, scrollback, key bindings, menus, popups, pane options. |
| `imux` CLI | per command | Start/attach, switch, split, handoff, limits, bus, doctor. Also invoked by the engine's key bindings and hooks via `run-shell -b`. |
| `imux __exec` | milliseconds | Reads a launch spec, sets env/cwd, `execve`s the agent. Gone afterwards. |
| `imux __watch run` | while the i-mux server lives | Limit detection, status bar, `ask` / `auto` actions. |
| Session providers | in-process | Find and parse the four agents' session stores into a common model. |
| Handoff builder | in-process | Budgeted markdown rendering from the common model plus repository state. |

## 5. Go package layout

```
imux/
├── cmd/imux/main.go              # tiny: calls internal/cli.Main(os.Args)
├── internal/
│   ├── cli/                      # subcommand dispatch (stdlib flag), help text, exit codes
│   ├── config/                   # TOML load, defaults, merge, validation (regex compile)
│   ├── paths/                    # IMUX_HOME, dir creation with perms (no umask, D215)
│   ├── sysx/                     # what differs on Windows (D85): signals between imux's
│   │                             #   processes, locks, exec, detached children, the console
│   ├── state/                    # state.json: flock + atomic write; limits, bin cache, notices
│   ├── i18n/                     # message catalog (en; tr later), T(key, args...)
│   ├── agent/                    # agent registry: IDs, display names, default launch templates,
│   │                             #   binary resolution + PATH capture, install hints
│   ├── session/                  # common model (§6), Provider interface, Ref, helpers
│   │   ├── jsonl/                # bounded head/tail reader, reverse line scanner, safe decode
│   │   ├── claude/
│   │   ├── gemini/
│   │   ├── copilot/
│   │   ├── codex/
│   │   └── opencode/
│   ├── handoff/                  # builder, budget allocator, renderer, marker/chain parsing,
│   │   ├── toolsum/              #   generic tool-call summarizer
│   │   ├── clean/                #   wrapper-tag stripping, middle truncation (UTF-8 safe)
│   │   └── redact/               #   best-effort secret redaction
│   ├── gitinfo/                  # branch, status --short (capped), diff --stat; timeouts
│   ├── engine/                   # exec wrapper (-L socket), batching, format parsing, errors,
│   │                             #   engine.conf generator, version check
│   ├── workspace/                # start/attach/split/switch, pane options, trail, menus,
│   │                             #   pane-died handling, launch specs
│   ├── launch/                   # __exec implementation (spec read, env, argv limits, execve)
│   ├── watch/                    # daemon: pidfile lock, loop, detector, actions, status bar
│   ├── limits/                   # pattern sets, reset-time parsing, usage stats, panel render
│   ├── bus/                      # panes/read/send/wait, target resolution, idle detection
│   ├── editpane/                 # the editor pane: made beside the agent, files handed to it (D138)
│   ├── editview/                 # i-mux's own editor: tabs, drawing, keys, mouse, files (D138)
│   ├── textedit/                 #   its text: lines, cursor, selection, undo, find (pure)
│   └── syntax/                   #   its colors for code: a line's pieces from tables (pure)
├── testdata/                     # SYNTHETIC fixtures only (see TASKS.md, testing strategy)
├── e2e/                          # end-to-end tests: separate the engine socket, fake agents
│   └── fakeagents/               # shell scripts that record argv/env and print screens;
│       └── fakeagent/            #   their Go port, the fake agents on Windows (T90.9)
├── scripts/                      # measure-watch.sh, gen-large-fixture, etc.
├── .goreleaser.yaml
├── install.sh
├── ARCHITECTURE.md
└── TASKS.md
```

Dependency rules:

- `session/*` must not import `engine`, `workspace` or `watch`. Parsers are pure.
  `imux handoff --print` therefore works without the engine.
- `handoff` depends only on `session`, `gitinfo` and `i18n`.
- Only `workspace`, `watch` and `bus` talk to the engine.
- `sysx` imports no imux package, so every package may use it; Windows-only code elsewhere sits in
  `_windows.go` files beside the Unix code it replaces (D85).

## 6. Common data model

```go
package session

type AgentID string

const (
	Claude  AgentID = "claude"
	Gemini  AgentID = "gemini"
	Copilot AgentID = "copilot"
	Codex   AgentID = "codex"
)

// Ref identifies a session on disk without parsing it.
type Ref struct {
	Agent     AgentID
	ID        string    // native session id (a UUID for all four agents)
	Path      string    // file (Claude, Gemini, Codex) or directory (Copilot)
	CWD       string    // may be "" until parsed
	StartedAt time.Time
	UpdatedAt time.Time // file mtime
	Size      int64
}

// Session is the agent-neutral result of parsing.
type Session struct {
	Ref
	Model      string          // last real model seen (Claude "<synthetic>" ignored)
	GitBranch  string
	Entries    []Entry         // chronological; superseded and excluded lines removed
	Omitted    int             // entries known to exist but not included (outside window, compacted)
	Compaction *Compaction     // latest compaction, if any
	Todos      []Todo          // latest task-list snapshot
	Files      FileActivity
	Usage      Usage
	Errors     []APIError      // never in Entries; used for the switch reason and limits
	Chained    *ChainedHandoff // set when the first user message is an imux handoff
	Warnings   []string        // non-fatal parse problems ("312 unknown lines skipped", ...)
}

type Role uint8

const (
	RoleUser Role = iota
	RoleAssistant
	RoleNotice // CLI info/warning lines, compaction summaries
)

type EntryKind uint8

const (
	KindMessage EntryKind = iota
	KindSlashCommand   // "/name args"
	KindCompactSummary // text of a compaction summary
	KindHandoff        // an imux handoff document (excluded from Conversation, parsed into Chained)
)

type Entry struct {
	Role  Role
	Kind  EntryKind
	At    time.Time
	Text  string     // cleaned text, may be empty for tool-only turns
	Tools []ToolCall // tool calls issued in this assistant turn, in order
}

type ToolCall struct {
	Name   string
	Args   map[string]any // decoded; JSON-string arguments (Codex) are decoded too
	Failed bool           // when the result says so (Copilot success=false, Gemini status=error, ...)
}

type TodoStatus uint8 // Pending, InProgress, Done, Blocked

type Todo struct {
	Text   string
	Status TodoStatus
}

type FileActivity struct {
	Edited    []string // deduped, ordered by last touch
	Created   []string
	Read      []string // capped sample
	ReadCount int
}

type Usage struct {
	InputTokens, OutputTokens        int64
	CacheReadTokens, CacheWriteTokens int64
	Replies                           int     // assistant API messages (Claude: deduped by message.id)
	PremiumRequests                   float64 // Copilot
	RateLimits                        *RateLimitSnapshot // Codex, when present
}

type RateLimitSnapshot struct {
	At                   time.Time
	PrimaryUsedPercent   float64
	PrimaryResetsAt      time.Time
	SecondaryUsedPercent float64
	SecondaryResetsAt    time.Time
}

type APIError struct {
	At   time.Time
	Code string // e.g. "rate_limit", "authentication_failed"
	Text string
}

type Compaction struct {
	At      time.Time
	Trigger string // "auto" | "manual"
	Summary string
}

type ChainedHandoff struct {
	From, To        AgentID
	At              time.Time
	OriginalRequest string
	History         string // the earlier doc's "Earlier history" + "Conversation", as text
}
```

Provider interface (one implementation per agent):

```go
type Provider interface {
	Agent() AgentID
	// Find lists candidate sessions, newest first. Never reads whole files.
	Find(ctx context.Context, q Query) ([]Ref, error)
	// Load parses one session. Malformed input never panics; problems go to Session.Warnings.
	// An error is returned only when nothing usable could be read.
	Load(ctx context.Context, ref Ref, opt LoadOptions) (*Session, error)
}

type Query struct {
	CWD   string
	ID    string    // exact id when known (trail, --session)
	Since time.Time // ignore sessions not updated since (pane start time)
	Limit int
}

type LoadOptions struct {
	HeadBytes int64     // default 1 MiB: original request, metadata
	TailBytes int64     // default 8 MiB: recent history, latest todos
	Since     time.Time // delta mode: only entries after this time
}
```

Workspace state attached to each pane as the engine user options (§9.4):

```go
type TrailEntry struct {
	Agent     session.AgentID `json:"a"`
	Start     int64           `json:"s"`           // unix ms
	End       int64           `json:"e,omitempty"` // unix ms; 0 = current
	SessionID string          `json:"id,omitempty"`
	File      string          `json:"f,omitempty"`
	Handoff   string          `json:"h,omitempty"` // handoff file that seeded this run
	Resumed   bool            `json:"r,omitempty"`
}

// LaunchSpec is written to ~/.imux/launch/<rand>.json (0600) and consumed by `imux __exec`.
type LaunchSpec struct {
	Agent    session.AgentID
	Bin      string            // absolute path
	Args     []string          // fully expanded; includes the prompt in argv mode
	Dir      string
	Env      map[string]string // at least PATH
	Pane     string            // "%3"
	Fallback *LaunchSpec       // used by the pane-died hook when a resume fails fast
}
```

## 7. Agent adapters

All formats below are internal to their CLIs and may change in any release. Every parser:

- decodes one line (or document) at a time, ignores unknown fields and line types, and never panics;
- counts skipped and bad lines into `Warnings`;
- reads large files through `session/jsonl`: a head window (≤ 1 MiB, for the original request and
  metadata) plus a tail window (≤ 8 MiB). The tail starts at the first full line in the window.
  Single lines over 16 MiB are skipped with a warning.

Notes marked **[verified]** were checked on the dev machine on 2026-11-05 (§21). **[expected]**
means taken from the research brief or public knowledge but not seen locally. **[unverified]**
means a known unknown, tracked in §20.

### 7.1 Claude Code

- **Store:** `~/.claude/projects/<encoded-cwd>/<sessionId>.jsonl`; respect `$CLAUDE_CONFIG_DIR`.
- **Encoding** [verified for local paths]:
  - `<encoded-cwd>` is the absolute cwd with every non-alphanumeric character replaced by `-`:
    Claude Code's `cwd.replace(/[^a-zA-Z0-9]/g, "-")`, which works on UTF-16 code units, so
    `ü` is one `-` and a character past U+FFFF two (not one per UTF-8 byte; v0.56.4).
  - All local project directory names match `^[A-Za-z0-9-]+$`; the longest is 166 characters.
  - A name longer than 200 characters is cut at 200 and followed by `-` and a hash of the cwd
    (seen in Claude Code's code; the hash is not computed here): i-mux reads the folders that
    start with those 200 characters and a `-`, keeping the files whose `"cwd"` is the project
    (v0.56.4, Q7). Fallback: scan project folders for recent files whose first lines contain a
    matching `"cwd"`.
  - Project folders may also contain `memory/` and `<uuid>/` subdirectories. Ignore them.
- **Locating a pane's session:** i-mux launches Claude with `--session-id <uuid>`, so the path is
  known exactly. For sessions not started by i-mux (standalone handoff), take the newest
  `*.jsonl` in the encoded folder.
- **Lines** [verified on files written by Claude Code 2.1.x]:
  - `type ∈ {user, assistant, system, attachment, last-prompt, mode, queue-operation,
    file-history-snapshot, file-history-delta, api-request, api-request-blob, custom-title,
    ai-title, agent-name, cost-state, …}`.
  - Only `user`, `assistant` and `system` matter; ignore everything else.
- **Common fields** [verified]: `uuid`, `parentUuid`, `sessionId`, `timestamp`, `cwd`, `gitBranch`,
  `version`, `isSidechain`, `message`. Optional: `isMeta`, `isApiErrorMessage`, `error`, `isCompactSummary`.
- **Messages:**
  - `message.content` is a string or a list of blocks `text | tool_use{name,input} | tool_result | thinking`.
  - **Each assistant line holds exactly one block.** Lines of the same API message share
    `message.id` and carry identical `message.usage` [verified].
    - The parser merges consecutive lines with the same `message.id` into one `Entry`.
    - Usage is counted **once per `message.id`**.
  - Skip `isSidechain: true` and `isMeta: true` lines.
  - `message.model == "<synthetic>"` marks client-generated messages; never use it as the model name.
- **Errors** [verified]. Two shapes exist; neither enters the transcript.
  1. An assistant line with `isApiErrorMessage: true`, model `<synthetic>`, and a top-level
     `error` string code (seen: `authentication_failed`; `rate_limit` is [expected]).
     Used for the switch reason.
  2. `{type:"system", subtype:"api_error", error:{message, formatted, rateLimits, connection,
     isNetworkDown, noResponse}, retryAttempt, maxRetries, retryInMs}`: retry notices.
     `error.rateLimits` was `null` in every local sample (Q11).
  - Other `system` subtypes seen (`stop_hook_summary`, `model_consent_fallback`) are ignored.
- **Compaction** [verified on one local occurrence]:
  - `{type:"system", subtype:"compact_boundary", compactMetadata:{trigger, preTokens, postTokens,
    preservedSegment{headUuid, anchorUuid, tailUuid}, preservedMessages{uuids, allUuids, anchorUuid}, …}}`.
  - The summary is a later `user` line with `isCompactSummary: true` (and `isVisibleInTranscriptOnly: true`).
    It is **not** the line right after the boundary; attachment lines come in between.
  - Rule: entries before the latest boundary are superseded by the summary, **except** entries
    whose `uuid` appears in `compactMetadata.preservedMessages.uuids`. Newer versions keep a
    preserved segment (exact semantics: Q8).
- **Text cleaning (user text):**
  - Strip `<system-reminder>…`, `<ide_selection>…`, `<ide_opened_file>…`, `<system-note>…`.
  - `<command-name>/x</command-name><command-args>y</command-args>` becomes the slash command `/x y`.
  - Drop `<local-command-stdout>…`.
  - Replace `<task-notification>…` (background task results, [verified] present) with a one-line notice.
  - The tag list is data (`handoff/clean`), not code.
- **Task list:** latest `TodoWrite` input `todos[{content, status, activeForm}]` [expected].
  Newer task tools are [unverified] (Q9).
- **Launch** [verified in `claude --help`, 1.0.110]:
  - new: `claude --session-id {uuid} {prompt}`
  - resume: `claude --resume {id} {prompt}`
  - The installed CLI (1.0.110) is outdated, while the local session files come from 2.1.x apps.
    `imux doctor` recommends updating it.

### 7.2 Gemini CLI (removed 2026-11-07)

> **Removed.** Google stopped serving personal Google accounts in Gemini CLI on 2026-06-18, and
> i-mux replaced it with Antigravity CLI (§7.6). Configs that still name `gemini` load with a
> warning (`config.RemovedAgents`). The notes below are kept as history.

- **Store:** `~/.gemini/tmp/<project-id>/chats/session-<YYYY-MM-DDTHH-MM>-<shortid>.json[l]`.
- **Project id** [verified in the installed 0.30.0 source, `config/storage.js`]:
  - Newer versions: a short id from the registry `~/.gemini/projects.json`
    (`{"projects": {"<abs cwd>": "<short-id>"}}`).
  - 0.30.0 migrates legacy `tmp/<sha256(cwd)>` directories to `tmp/<short-id>`.
  - Each project dir contains `.project_root` with the absolute root [verified].
  - Lookup order: (1) `projects.json[cwd]`, (2) `tmp/<sha256hex(cwd)>`, (3) scan `tmp/*/.project_root`.
  - Cross-check: `projectHash` in chat files equals `sha256(cwd)` [verified in all local dirs with chats].
- **`.json` format** (written by 0.30.0) [verified in the type definitions and local files]:
  - `{sessionId, projectHash, startTime, lastUpdated, messages[], summary?, directories?}`.
  - `messages[].type ∈ {user, gemini, info, error, warning}`; `content` is a string or
    `PartListUnion` (`[{text}]`, other parts become `[attachment]`); optional `displayContent`.
  - Gemini messages: `model`, `thoughts[{subject, description, timestamp}]` (skipped),
    `tokens{input, output, cached, thoughts, tool, total}`,
    `toolCalls[{id, name, args, result, status, timestamp, displayName, description, resultDisplay}]`.
  - The file is rewritten in full on each update. Read it whole, capped at 64 MiB with a warning.
- **`.jsonl` format** [verified shape, written by a newer producer, short id `a2a-serv`]:
  - The first line is `{kind:"main", sessionId, projectHash, startTime, lastUpdated}`.
  - Then patch lines `{"$set": {lastUpdated, messages}}`.
  - Parser: apply `$set` patches in order. Also accept bare message lines `{id, type, …}`.
    Messages are keyed by `id` (last write wins, first-seen order kept), which is correct whether
    `$set.messages` is a full replacement or incremental (Q16).
- **Tool names** [expected]: read_file, write_file, replace, run_shell_command, glob,
  search_file_content, list_directory, web_fetch, google_web_search, write_todos.
- **Task list:** latest `write_todos` args [unverified shape] (Q17).
- **Launch** [verified in `gemini --help` and source, 0.30.0]:
  - new: `gemini -i {prompt}` (`--prompt-interactive`). A positional query also starts interactive mode in 0.30.0.
  - resume: `gemini --resume {id} -i {prompt}`. `--resume` accepts `latest`, an index **or a UUID**
    (the UUID form is in the source, not the help text). Combining it with `-i` is [unverified] (Q2).

### 7.3 GitHub Copilot CLI

- **Store:** `~/.copilot/session-state/<sessionId>/` [verified, but the local sessions were written
  by VS Code's Copilot agent (`producer: "copilot-agent"`); the CLI is not installed (Q3, Q4)].
  - `workspace.yaml`: keys `id, cwd, git_root, repository, branch, created_at, updated_at, name,
    user_named, summary_count, client_name, host_type, fork_count`. Only top-level scalars are read.
  - `events.jsonl`: one event per line, `{type, data, id, timestamp, parentId}`.
    May be missing [verified: one local session dir has none]; then the session is skipped.
  - `session.db` (SQLite): tables `todos(id, title, description, status ∈ pending|in_progress|done|blocked)`,
    `todo_deps`, `inbox_entries`.
  - Lock files `inuse.<pid>.lock` mark live sessions.
  - Also present: `checkpoints/index.md`, `files/`, `research/`. A global
    `~/.copilot/session-store.db` (SQLite: sessions, turns, …) exists; its role is Q4.
- **Events** [verified]:
  - `session.start`: `data.context.cwd` (plus branch, gitRoot, …), `data.selectedModel`, `data.copilotVersion`.
  - `session.resume`: `data.context`, `data.sessionLimits` (null locally).
  - `user.message`: `data.content` (string). Use it, not `transformedContent`.
  - `assistant.message`: `data.content` (string), `data.model`,
    `data.toolRequests[{name, arguments (object), toolCallId, intentionSummary, type}]`.
  - `tool.execution_start` / `tool.execution_complete` (`data.success`, `data.toolCallId`).
  - `session.usage_checkpoint` and `session.shutdown`: `data.totalPremiumRequests`,
    `data.codeChanges{filesModified, linesAdded, linesRemoved}`.
  - Also `abort`, `permission.*`, `hook.*`, `assistant.turn_*`, `subagent.*`, `skill.*`,
    `system.message`. Ignore them.
- **Tool names** [verified]: `view, rg, bash, create, edit, skill, report_intent`.
  Skip `report_intent`.
- **Task list:** from `session.db` → Q5. Decision for v1: if a `sqlite3` binary is on `PATH`, run
  `sqlite3 -readonly -json session.db "select title,status from todos"`; otherwise omit the section
  with a warning. No SQLite driver in the binary.
- **Launch** [unverified, CLI not installed]: new `copilot -i {prompt}`? resume `copilot --resume {id}`? (Q3).

### 7.4 OpenAI Codex CLI

- **Store:** `~/.codex/sessions/YYYY/MM/DD/rollout-<YYYY-MM-DDTHH-MM-SS>-<uuid>.jsonl`; respect `$CODEX_HOME`.
- **Lines** [verified, cli 0.38.0]: `{timestamp, type, payload}`.
  - `session_meta`: `payload{id, cwd, cli_version, originator, instructions, timestamp}`.
  - `turn_context`: `payload{cwd, model, approval_policy, sandbox_policy, summary}`.
  - `response_item`: `payload.type` is one of:
    - `message` (role `user`/`assistant`, parts `input_text` / `output_text`)
    - `function_call` (`name`, `arguments` as a **JSON string**, `call_id`)
    - `function_call_output`, `reasoning` (skip)
    - `custom_tool_call` (apply_patch) and `local_shell_call` [expected]
  - `event_msg`: `token_count` (`info.total_token_usage`, `info.last_token_usage`,
    `info.model_context_window`), `user_message`, `agent_message`, `agent_reasoning`,
    `turn_aborted`. `error` is [expected].
- **Duplicates:** `event_msg/user_message` and `agent_message` duplicate `response_item` messages
  [verified both present]. Build the transcript **only from `response_item`**.
- **Skip** user messages starting with `<environment_context>` [verified] or `<user_instructions>` [expected].
- **Tool names:** `shell` [verified]. Its `command` argument is an argv array such as
  `["bash","-lc","…"]` [expected]; the summarizer prints the last element when the array looks like
  `[sh, -c|-lc, X]`. Newer versions add `exec_command` and `write_stdin` [seen as strings in the binary].
- **Rate limits:** `token_count.rate_limits{primary, secondary}{used_percent, window_minutes, resets_at…}`
  is [unverified]; it is absent in 0.38.0 files (Q13).
- **Task list:** latest `update_plan` args `plan[{step, status}]` [unverified shape] (Q17).
- **Launch** [verified in `codex --help` / `codex resume --help`, 0.38.0]:
  - new: `codex {prompt}`
  - resume: `codex resume {id} {prompt}`
  - **Note:** `codex -i` means `--image`, not prompt.

### 7.5 Default launch templates

Placeholders: `{prompt}`, `{id}`, `{uuid}` (a new v4 UUID). `args` from config are inserted
after the binary, before the template.

| Agent | New session | Resume | Status |
|---|---|---|---|
| claude | `--session-id {uuid} {prompt}` | `--resume {id} {prompt}` | verified (help, 1.0.110) |
| copilot | `-i {prompt}` | `--resume {id}` + paste delta | unverified |
| codex | `{prompt}` | `resume {id} {prompt}` | verified (help, 0.38.0) |
| antigravity | `-i {prompt}` | `--conversation {id} -i {prompt}` | both flags verified in `agy --help` (1.5.2); their combination is unverified (Q30) |
| opencode | `--session ses_imux{uuid} --prompt {prompt}` | `--session {id} --prompt {prompt}` | verified (2.2.6, §7.7) |

### 7.6 Antigravity CLI (`agy`)

Added 2026-11-06. Google stopped serving personal Google accounts (free, Google AI Pro and Ultra)
in Gemini CLI on 2026-06-18. Sign-in then fails with "This client is no longer supported for Gemini
Code Assist for individuals. … migrate to the Antigravity suite of products". Antigravity CLI is
the `antigravity` agent and follows Claude in the default order. Gemini CLI support was removed on
2026-11-07 (§7.2).

- **Binary and install** [verified by reading Google's installer, not running it]:
  `curl -fsSL https://antigravity.google/cli/install.sh | bash` installs the native binary `agy`
  to `~/.local/bin` (macOS and Linux, so WSL too). No Node.js needed.
- **Launch** [verified in `agy --help`, 1.5.2]: `-i, --prompt-interactive` runs an initial prompt
  and stays interactive; `--conversation <id>` resumes by id; `-c, --continue` the newest. The id is
  the `brain/<id>` directory name of the conversation.
- **Store** [verified on Antigravity CLI 1.5.2, 2026-11-06; not documented by Google]: every
  conversation has a directory `~/.gemini/antigravity-cli/brain/<conversation-id>/` (the desktop app
  uses `~/.gemini/antigravity/brain/`) holding
  - `.system_generated/logs/transcript_full.jsonl` (and `transcript.jsonl`): one step per line,
    `{step_index, source, type, status, created_at, content, …}`:
    - `USER_EXPLICIT`/`USER_INPUT`: `content` wraps the request in `<USER_REQUEST>`, followed by
      context such as `<ADDITIONAL_METADATA>` and `<USER_SETTINGS_CHANGE>` (stripped);
    - `MODEL`/`PLANNER_RESPONSE`: `content` (text), `thinking` (skipped),
      `tool_calls[{name, args}]`, `input_tokens`, `cache_read_tokens`, `output_tokens`;
    - `MODEL`/`GENERIC`, `LIST_DIRECTORY`, …: a tool's result, in tool-call order; `status: ERROR`
      with an `error` string;
    - `SYSTEM`/`SYSTEM_MESSAGE`, `CONVERSATION_HISTORY`: skipped.
    Tool names seen: `run_command` (`CommandLine`), `read_file` (`Path`), `list_dir`
    (`DirectoryPath`), `manage_task`. Argument names are mapped to the summarizer's (`command`,
    `file_path`, `path`, `query`, `url`).
  - `task.md`: the plan as a markdown checklist (`[x]` done, `[/]` in progress).
  - The transcript has no working directory. `~/.gemini/antigravity-cli/history.jsonl` has one
    `{display, timestamp (ms), workspace}` line per typed prompt; a conversation's directory is the
    entry with the same text within 10 minutes, else the closest entry within a minute.
  - Also present and not read: `conversations/<id>.pb` (protobuf), `conversation_summaries.db`.
- **As a handoff source:** `internal/session/antigravity` reads the transcript like the other
  providers read theirs: user and assistant turns, tool lines, failed tools, token usage, the task
  list, and a chained handoff when the first request is one (imux starts agy with the handoff as its
  first prompt). Discovery for a pane uses the run's start time; a conversation without a known
  directory matches only a time-bounded query. The scrollback (§18) remains the fallback.
- **Return with resume:** the trail records the conversation id found at switch time, so switching
  back to Antigravity runs `agy --conversation <id> -i "<delta>"` (verified with a fake agy; the real
  combination is Q30).
- **Limits:** quota messages are not documented. The defaults keep Gemini CLI's verified wording
  (Antigravity runs Gemini models: "usage limit reached for", "exhausted your daily quota") plus the
  usual phrasings (Q31). `imux limits` shows today's requests and tokens from the transcripts.
- **Agent bar:** its range is `imux:agy`, because `imux:antigravity` is 16 bytes and the engine drops
  ranges over 15 bytes (the entry could not be clicked in v0.2.0). `workspace.AgentRange` picks the
  binary name whenever the id would not fit.

### 7.7 OpenCode (`opencode`, v2)

Verified 2026-11-08 with OpenCode 2.2.6 against a local fake OpenAI-compatible server (no
provider, no quota; synthetic prompts only).

- **Store:** a SQLite database, `$XDG_DATA_HOME/opencode/opencode.db` (default
  `~/.local/share/opencode/opencode.db`). Table `session_v2` (id `ses_…`, `directory`, `title`,
  `parent_id`, `time_created` / `time_updated` in ms, token totals, `model` JSON) and
  `session_message` (`type` user | assistant | idle …, `seq`, `data` JSON).
- **Reading:** listing (`Find`) queries `session_v2` with the `sqlite3` CLI (`-readonly -json`,
  top-level sessions only); without `sqlite3`, only sessions whose id imux knows are found.
  Loading (`Load`) runs `opencode session export --standalone <id>`: JSON `info` (id, directory,
  time, title, model, tokens) and `messages`: user `{text}`; assistant `{content: [{type: text,
  text} | {type: tool, name, state: {status, input}}], tokens}`. Tool names: read, write, edit,
  bash, glob, grep, list, webfetch, todowrite …; inputs use `path`, `command`, `pattern`.
- **Launch:** `opencode --session ses_imux<uuid> --prompt <handoff>` (the TUI; `--session`
  creates a session with that id: it must start with "ses"); resume: `--session <id> --prompt
  <delta>`. The handoff file is read without a prompt (external directories are allowed by
  default in v2).
- **Round trips** (verified for v0.20 with the real TUI and a fake model, both `deliver` modes):
  Claude → OpenCode (new session with imux's id; it reads the handoff file) → Claude (Claude's own
  session resumes with OpenCode's part) → OpenCode (its own session resumes, reads the welcome-back
  file) → Codex (the original request, OpenCode's replies and the meanwhile block). E2E tests with
  the fake OpenCode cover the same with Antigravity, Copilot and Codex as the other side.
- **Keys:** `/connect` in OpenCode adds a provider key (NVIDIA and Groq are in its list) to
  `~/.local/share/opencode/auth.json`; `/models` picks the model new sessions use. No account.
- **Limits:** OpenCode has no plan of its own; the provider's limits apply. With an OpenCode Go plan
  the panel shows Go's 5-hour, weekly and monthly use as bars, from `opencode api
  experimental.usage.limits` (D80). On-screen patterns:
  "rate limit", "429", "quota exceeded", "insufficient credits". The panel shows the last 5 hours'
  tokens from `session_v2`.
- **Known issue:** OpenCode needs a writable `$XDG_STATE_HOME` (default `~/.local/state`); a folder
  owned by root (made by an earlier `sudo` command) stops it. `imux doctor` warns with the fix.
- **OpenCode 1 is not supported:** its `--session` only continues an existing session ("Session
  not found", so a new tab exits at once to a shell), its store has no `session_v2`, and it has
  no `session export`. Its first install script (`opencode.ai/install`) and npm's `opencode-ai`
  give OpenCode 1; OpenCode 2 comes from `opencode.ai/v2/install` (into `~/.opencode/bin`; i-mux's
  install command since v0.62.5, D79), npm's `@opencode/cli` or Homebrew, and `opencode upgrade
  --major` moves an OpenCode 1 to 2. `imux doctor` fails below 2.0.0 (it
  re-probes a cached 1.x version first: the bin cache lags an in-place upgrade by up to a day).

### 7.8 On Windows (D85)

`~` is `%USERPROFILE%` (`sysx.HomeEnv`), for `~\.imux` and for every agent; the variables that
move an agent's home do so on Windows too. Checked on 2026-11-19 against each agent's own
documentation or source:

| Agent | Home and sessions on Windows | Override | Source |
|---|---|---|---|
| Claude Code | `~\.claude`; `projects\<cwd encoded>\<id>.jsonl`, the cwd with every character but `[A-Za-z0-9]` a `-` (`C:\Users\me\proj` is `C--Users-me-proj`) | `CLAUDE_CONFIG_DIR` | code.claude.com docs: claude-directory, sessions, env-vars |
| Codex | `~\.codex` (Rust's `dirs::home_dir`, the profile); `sessions\YYYY\MM\DD\rollout-*.jsonl` | `CODEX_HOME` | openai/codex `codex-rs/utils/home-dir/src/lib.rs`, `codex-rs/rollout` |
| Copilot | `~\.copilot`; `session-state\<id>\events.jsonl`, `workspace.yaml` | `COPILOT_HOME` | docs.github.com: cli-config-dir-reference (its source is closed: `~` as the profile is documented, not seen in code) |
| Antigravity | `~\.gemini\antigravity-cli`; `brain\<id>\…` | — | google-antigravity/antigravity-cli README and CHANGELOG (no source: the `brain` layout on Windows is assumed the same) |
| OpenCode | `~\.local\share\opencode` (XDG's folders even on Windows); sessions in `opencode.db` | `XDG_DATA_HOME` | anomalyco/opencode `packages/util/src/global-roots.ts` and its Windows test |

- Paths that come from git (`git status`, `ls-files`) use `/` on Windows too; a folder walked
  without git is listed the same way (`search.Files`), and `filepath` joins both. Checks that a
  relative path stays in its folder use the system's separator (`..\` on Windows), as do the
  folder picker (`C:\…`, `~\…`) and the `~` shortening.
- Windows' paths ignore case, so a project's session name is made from its folder lower-cased
  there (`sysx.PathKey`): `C:\Users\me\Proj` and `c:\users\me\proj` are one session.

### 7.9 Agents on Windows (D85, T90.5)

Each agent installs with its own maker's Windows command, checked on 2026-11-19:

| Agent | Install | Where it lands | Update |
|---|---|---|---|
| Claude Code | `irm https://claude.ai/install.ps1 \| iex` | `~\.local\bin\claude.exe` | `claude update` |
| Antigravity | `irm https://antigravity.google/cli/install.ps1 \| iex` | `%LOCALAPPDATA%\agy\bin\agy.exe` | `agy update` |
| Copilot | `winget install --id GitHub.Copilot -e` | WinGet's `Links` folder | `copilot update` |
| Codex | `winget install --id OpenAI.Codex -e` | WinGet's `Links` folder | `winget upgrade --id OpenAI.Codex -e` (npm's: `npm install -g @openai/codex@latest`) |
| OpenCode | `npm i -g @opencode/cli@latest` (it has no Windows installer) | `%APPDATA%\npm` | `opencode upgrade` |

- **Install and fix commands** run in Windows PowerShell
  (`powershell.exe -NoProfile -ExecutionPolicy Bypass -Command …`), as `sh -c` runs them on Unix;
  one that needs npm or winget says so when it is missing.
- **Finding an agent:** on `PATH` (with `PATHEXT`), then in the folders above, since a new
  install reaches `PATH` only in new terminals.
- **npm's shims:** npm installs a CLI as `<name>.cmd` and `<name>.ps1`. cmd.exe would parse a
  prompt given to a `.cmd` (`%`, `^`, `&`, `"`), so i-mux reads the shim and runs what it runs,
  `node.exe <script>` or the package's `.exe`, with the arguments as they are: to start an agent,
  for a scheduled run, and to ask its version.
- **Claude's hooks** use its exec form, `"command": "C:\\…\\imux.exe", "args": ["__hook",
  "claude"]`, which runs with no shell. Its status line has only a shell form, run by Git Bash or
  else PowerShell, so its command is imux's path with `/` and no quotes, in its 8.3 form when the
  path has a space (`imux` from `PATH` when even that has one).
- **The user's own Claude status line** runs as Claude runs it: Git Bash's `bash -c` when Git for
  Windows is installed (`CLAUDE_CODE_GIT_BASH_PATH` first), else PowerShell.
- **Codex's notify program** is an argv already (`-c notify=[…]`), the same on Windows.
- **The versions panel** shows the engine, i-mux-core, in the engine's row; it comes and updates with
  i-mux, so no package manager is offered.

### 7.10 Windows integrations (D85, T90.6)

Where i-mux talks to the system, native Windows does what i-mux already does under WSL, with
Windows' own paths and no `wslpath`:

- **Opening:** a URL, a file or a folder opens through `explorer.exe` (Windows' shell, which
  hands it to the default program); a page in a window of its own opens in the default browser's
  app window when it is Chromium-based, else Edge's (`--app=`), found under `%ProgramFiles%`,
  `%ProgramFiles(x86)%` and `%LOCALAPPDATA%`; "Reveal in Explorer" is `explorer.exe /select,`;
  a window comes to the front through `WScript.Shell`'s `AppActivate`.
- **Clipboard:** text goes through Windows PowerShell's `Set-Clipboard`, as UTF-8 in base64 so
  no code page touches it; an image paste reads the clipboard's image as PNG, or the copied image
  files where they are, through PowerShell on an STA thread.
- **Trash:** the Recycle Bin, through .NET's `Microsoft.VisualBasic.FileIO.FileSystem`
  (`SendToRecycleBin`), so Explorer's Restore works.
- **Notifications:** a Windows toast, shown by PowerShell through WinRT's
  `ToastNotificationManager` under Windows PowerShell's own app id; `[notify] command` still
  replaces it.
- **Nerd Font:** installed for the user alone in `%LOCALAPPDATA%\Microsoft\Windows\Fonts` and
  registered under `HKCU\…\Fonts`, with Windows Terminal's and VS Code's settings set to it when
  the user agrees, as under WSL; Windows Terminal's font is read from its settings
  (`WT_SESSION` says it is the terminal). The unpacking uses Windows' own `tar.exe`
  (`%SystemRoot%\System32`), not one first on `PATH` (Git for Windows' GNU tar takes `C:` for a
  remote host). The classic console window (conhost, where PowerShell and cmd open unless
  Windows Terminal is the default terminal) is a terminal too (D89): `imux font install` sets
  its font under `HKCU\Console` (the defaults and every program's or shortcut's key with a
  font of its own, PowerShell's among them), keeping the old values in
  `~/.imux/console-font.imux-backup.reg`, which puts them back when opened; `imux` started in
  such a window tells the sidebars its font (`@imux_terminal` = `conhost:<font>`, from
  `GetCurrentConsoleFontEx`) and, when the registry's font is a Nerd Font but the window opened
  with another (a shortcut's own font wins over the registry), switches the window to it
  (`SetCurrentConsoleFontEx`). A window whose console is hidden (a pseudo console: Windows
  Terminal, VS Code, a pane) is not a console window. `IMUX_CONSOLE_KEY` names another key
  under `HKCU` for the console's settings: `testutil.Isolate` points it at one no test creates,
  so tests never read the user's.
- **Editor:** micro's Windows build (`win64`, a zip, its checksum pinned like the others), and
  VS Code's `code.cmd` from `PATH` or `%LOCALAPPDATA%\Programs\Microsoft VS Code\bin`.
- **Git:** Git for Windows is required (the source control views and worktrees use `git`);
  `imux doctor` says when it is missing and where to get it.
- **Test hooks:** `IMUX_COPY_COMMAND` and `IMUX_BROWSE_COMMAND` run in Windows PowerShell there,
  the text on stdin and the URL as the command's last argument.

### 7.11 Windows installer (D85, T90.8)

Three ways install i-mux on Windows into `%LOCALAPPDATA%\Programs\i-mux`, for the current user
with no administrator rights:

- **NSIS installer (`imux_<version>_windows_<arch>_setup.exe`):** cross-built on Linux CI with
  `makensis` (`scripts/installer.nsi`, `scripts/build-installer.sh`) and attached to each release:
  - `RequestExecutionLevel user`, default folder `%LOCALAPPDATA%\Programs\i-mux`;
  - installs `imux.exe`, `imux-core.exe`, `LICENSE`, `README.md` and `uninstall.exe` (moving any
    running executable to `*.old` first so an in-place upgrade succeeds);
  - adds the folder to the user's `PATH` in `HKCU\Environment` through PowerShell with
    `DoNotExpandEnvironmentNames` (so NSIS's 1024-byte string cap cannot truncate `PATH` and
    existing `%VAR%` entries stay unexpanded) and broadcasts `WM_WININICHANGE`;
  - adds a Start menu shortcut (`%APPDATA%\Microsoft\Windows\Start Menu\Programs\i-mux.lnk`) that
    opens `imux.exe` in Windows Terminal (`%LOCALAPPDATA%\Microsoft\WindowsApps\wt.exe`) when it
    is present, falling back to conhost (`imux.exe` directly);
  - registers the uninstaller in Apps & features
    (`HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\i-mux`); uninstalling removes the
    files, the folder, the Start menu shortcut, the `PATH` entry and the registry key.
- **`install.ps1` one-liner:**
  `irm https://raw.githubusercontent.com/hamzayogurtcuoglu/i-mux/main/install.ps1 | iex` (also
  attached to each release). It downloads `imux_<version>_windows_<arch>.zip` and `checksums.txt`,
  verifies the SHA-256 sum, installs `imux-core.exe` and `imux.exe` into
  `%LOCALAPPDATA%\Programs\i-mux` as one step (renaming a running `.exe` to `.old` and rolling
  back if either fails; `-FromSource` builds both with Go), puts the folder on the user's `PATH`,
  and offers the Nerd Font (`imux font install`). Kept ASCII and free of backticks so Windows
  PowerShell and AMSI read it cleanly.
- **WinGet manifest (`packaging/winget/hamzayogurtcuoglu.i-mux.yaml`):** a `nullsoft` user-scope
  manifest pointing at the `amd64` and `arm64` NSIS installers (`scripts/build-installer.sh`
  renders a copy with the release's version and SHA-256 sums).
- **Code signing** is an owner decision (certificate cost and identity check); until a certificate
  is configured, the release notes explain Windows SmartScreen's "More info → Run anyway" prompt.

## 8. Handoff document

### 8.1 Storage

- Path: `~/.imux/handoffs/<YYYYMMDD-HHMMSS>-<from>-to-<to>.md`, mode **0600**, directory 0700.
- Pruned after `handoff.keep_days` (default 30) by any i-mux command, at most once a day.

### 8.2 Layout

```markdown
[i-mux handoff · Claude Code → Gemini CLI · 2026-11-05 14:32]

You are continuing a coding session that the user was running in Claude Code (model: <model>).
They switched to you because Claude Code hit its usage limit (resets 15:00).
- Treat the record below as your own memory of this session.
- Do not redo finished work. Files may have changed since; re-read a file before editing it.
- Tool names in the record (Bash, Edit, ...) belong to the previous agent. Use your own tools.
- Reply in the language the user writes in.

## Original request
...

## Earlier history (carried over from a previous handoff)
...

## Current task list
- [x] ...
- [~] ... (in progress)
- [ ] ...

## Files touched
Edited: src/a.ts, src/b.ts · Created: src/c.ts · Read: 23 files (README.md, go.mod, ...)

## Repository state
cwd: /path/to/project · branch: feature/x
git status --short (12 lines):
 M src/a.ts
...
git diff --stat:
 ...

## Conversation (condensed, oldest first; 37 earlier entries omitted)
**User:** ...
**Assistant:** ...
  · $ npm test
  · edited src/a.ts
  · (+4 more tool calls)
...

## Where it stopped
Last user request: ...
Last assistant message: ...

## What to do now
If the last request is not finished, continue it. Otherwise give a 2–3 sentence status
and wait for the user.

Full transcript of the previous session (read only if needed): <path>
```

Details:

- **Marker** (first line): `[i-mux handoff · <From CLI> → <To CLI> · <YYYY-MM-DD HH:MM>]`.
- **Chained handoff:** if the source session's first user message starts with `[i-mux handoff ·`:
  - parse it by `## ` headings;
  - its "Original request" becomes this document's "Original request";
  - its "Earlier history" + "Conversation" become this document's "Earlier history"
    (truncated from the *oldest* end, within its budget);
  - the handoff message itself is not shown as a user message.
- **Later handoffs** (v0.20): a handoff further down a session is the "Welcome back" its agent got
  when it resumed. It is not a user message: the conversation shows "**Meanwhile the user
  continued in X:**" with that handoff's conversation indented under it (at most 2 500 characters),
  and "Where it stopped" takes the last request and reply from there unless later turns follow.
  Without this, a round trip (Claude → OpenCode → Claude → Codex) carried the whole welcome-back
  document, instructions included, as the user's last request.
- **Reason line:** "hit its usage limit (resets HH:MM)" | "the user switched manually".
  The reason comes from `--reason`, the watcher's detected text, or the source session's last `APIError`.
- **Excluded:** API error messages, the limit message itself, sidechains, meta lines, thinking blocks.
- **Delta mode** (target resumed natively, §8.6) replaces the preamble with "Welcome back. While you
  were away the user continued in X; here is what happened there." It keeps only Conversation,
  Files touched, Repository state, Where it stopped and What to do now.

### 8.2a Arrival: wait for the user (v0.5)

`handoff.on_arrival` decides what the new agent does with the handoff:

- `wait` (default): "Read the record, reply with one short sentence that you have the context, then
  wait for the user's next message; do not start working." Reading the handoff costs its input
  tokens once (they would be spent on the next message anyway); no work is started unasked.
- `continue`: the v0.1 behavior: continue the unfinished request, or give a short status.

### 8.2b Delivery: a short message, the record in a file (v0.6)

The user should not see the record. With `handoff.deliver = "file"` (default) the agent's first
message is:

```
[i-mux handoff · Claude Code → Codex CLI · 2026-11-07 09:47]
Claude Code hit its usage limit, so we continue here. First read this file in full: it is the record of this session and ends with what to do now.
/Users/me/.imux/handoffs/20261107-094700-claude-to-codex.md
```

- The sentence is in the UI language (`i18n`): it is what the user sees, and it sets the reply
  language. Variants: limit, manual switch, delta ("Welcome back…").
- The path is the saved handoff (§8.1), alone on the last line (paths may contain spaces).
- Claude, Copilot and Antigravity get `--add-dir=<handoffs dir>` so that reading it asks nothing
  (the `=` form: Claude's `--add-dir` is variadic). Codex reads any path in every sandbox mode.
- **Chained handoffs:** when a session's first user message is such a message, `ParseChained`
  reads the file named on its last line (only a `YYYYMMDD-HHMMSS-a-to-b[-n].md` file inside a
  `handoffs` directory, at most 4 MiB) and parses that. A pruned file leaves From/To/At only.
- `deliver = "inline"` passes the whole document as before (argv or paste). Doctor's argv-exposure
  warning applies only to inline.
- Reading the handoff file (a read tool, or `cat` / `sed -n` / `head` ... of it in a shell) is how
  the agent got its context, not work: the summarizer skips it (no conversation line, not in Files
  touched, not among the tool names) (v0.20).

### 8.3 Budget allocation

Default `handoff.budget_chars = 30000` (characters, i.e. runes). Algorithm:

1. Render header + preamble + "What to do now" + source path (~1K, not truncated).
2. Fixed sections with caps, sized to their real content: task list ≤ 2K, files ≤ 1.5K,
   repository state ≤ 2.5K (git status ≤ 40 lines, diff --stat ≤ 25 lines). About 6K in total.
3. Original request ≤ 12% of the budget (middle truncation).
4. Earlier history ≤ 25% (chained only; keep the newest part).
5. Where it stopped: last user ≤ 3K, last assistant ≤ 4K (middle truncation).
6. **Everything left goes to the Conversation**, filled **newest-first**:
   - per-entry caps: user 1.5K, assistant 1.2K (middle truncation);
   - at most 12 tool lines between two messages (`(+N more tool calls)`), each ≤ 160 chars;
   - stop at the first entry that does not fit; render in chronological order with "N earlier entries omitted".
7. Unused budget from capped sections flows to the Conversation.
8. **Byte guard for argv:** the encoded prompt must stay under `handoff.max_arg_bytes`
   (default 100 KiB; Linux's single-argument limit `MAX_ARG_STRLEN` is 128 KiB, and macOS
   `ARG_MAX` is 1 MiB [verified]). If it is larger, shrink the Conversation and re-render.

Middle truncation keeps 60% head and 40% tail, cuts on rune boundaries (Turkish text is
multi-byte), and inserts `[… 1,234 chars omitted …]`.

### 8.4 Tool-call summarizer (`handoff/toolsum`)

A generic, ordered rule list keyed on the tool name (case-insensitive regex) and argument names.
The first rule that matches wins. Paths are shown relative to cwd when inside it.

| # | Match | Output | Counts as |
|---|-------|--------|-----------|
| 1 | name `report_intent` | (skipped) | |
| 2 | name ~ `todo\|plan\|task` with a list argument (`todos`, `plan`) | (captured as task list) | Todos |
| 3 | name ~ `apply_patch` or input with `*** Begin Patch` | `edited x`, `created y`, `deleted z` (from `*** Update/Add/Delete File:` headers) | Edited/Created |
| 4 | args `command` / `cmd` (string or argv array; `[sh, -c, X]` → X) or name ~ `bash\|shell\|exec_command\|run_shell` | `$ <first line, ≤ 120 chars>` | |
| 5 | name ~ `edit\|replace\|str_replace\|multi_?edit` + path arg | `edited <path>` | Edited |
| 6 | name ~ `write\|create` + path arg | `wrote <path>` | Created |
| 7 | name ~ `read\|view\|cat\|open` + path arg | `read <path>` | Read |
| 8 | name ~ `grep\|rg\|search\|glob\|find` + `pattern` / `query` | `searched "<pattern>"` | |
| 9 | name ~ `list\|ls` + path | `listed <path>` | |
| 10 | arg `url` | `fetched <url>` | |
| 11 | name ~ `web_?search\|google_web_search` + `query` | `web search "<q>"` | |
| 12 | name `mcp__<server>__<tool>` | `mcp <server>.<tool>(<first short scalar arg>)` | |
| 13 | fallback | `<name>(<first short scalar arg ≤ 60>)` | |

Path argument names: `file_path`, `absolute_path`, `path`, `filename`, `notebook_path`.
Failed calls get a ` (failed)` suffix.

### 8.5 Secret redaction (`handoff/redact`)

- Best effort, on by default (`handoff.redact_secrets = true`).
- High-confidence patterns only, to avoid mangling code:
  - private key PEM blocks
  - AWS access key ids (`AKIA…`)
  - GitHub tokens (`ghp_`, `gho_`, `ghs_`, `github_pat_`)
  - OpenAI (`sk-…`) and Anthropic (`sk-ant-…`) keys
  - Google API keys (`AIza…`)
  - Slack tokens (`xox[abpr]-…`)
  - `Authorization: Bearer …` headers
- Matches are replaced by `[REDACTED:<kind>]`.
- Applied to the final document, so it also covers git output.

### 8.6 Delta handoff (return with resume)

- The pane's trail lists runs, for example `claude(A, t0–t1) → gemini(G, t1–t2) → codex(X, t2–now)`.
- When switching back to an agent that has an earlier entry in the trail with a session id,
  the same cwd, and an existing session file, i-mux resumes that session natively.
- The delta covers every run *after* the agent's last run, concatenated in order
  (here G and X, each loaded with `Since = t1`).
- If the delta is empty, the resume runs without a prompt.
- A conversation picked in History and continued in another agent joins the trail as a closed
  entry (its agent, id and file) right before the new run, in the same pane or the new one
  (v0.25.1). Going back to its agent then resumes that conversation with what happened since,
  not an older run of that agent in the pane (before, Claude → History: Claude X → Antigravity →
  Claude resumed the pane's first Claude chat).

## 9. The engine

### 9.1 Socket, config, environment

- All engine calls use `imux-core -L imux -f ~/.imux/engine.conf …`. The socket name can be overridden
  with `IMUX_ENGINE_SOCKET` (used by tests).
- The engine speaks the **command language of version 3.8** (`MinVersion`, D87); `imux doctor`
  checks it.
- **Environment:** the engine server inherits the environment of the client that starts it. Agent
  CLIs installed under nvm need `node` on `PATH` (their bins are `#!/usr/bin/env node` scripts).
  i-mux therefore:
  1. resolves each agent's absolute path with `exec.LookPath` in the *invoking* process (an
     interactive shell, which has nvm's PATH), else in the folder the agent's own installer uses
     (`~/.opencode/bin` for OpenCode, `~/.local/bin` for Antigravity; v0.62.5, D79);
  2. caches `{path, PATH, version}` per agent in `state.json → bins` whenever the CLI runs
     interactively;
  3. launches every agent through a `LaunchSpec` whose `Env.PATH` is the cached PATH with the
     binary's *unresolved* directory prepended (nvm's `bin/` holds both `claude` and `node`).
  Menus and the watcher (which run with the server's env) use the cache.

### 9.2 Generated `engine.conf` (sketch)

```
# Generated by imux. Do not edit; put overrides in ~/.imux/engine.local.conf
set -g  default-terminal "tmux-256color"          # present on the dev machine; doctor checks
set -as terminal-features ",*:RGB"                # truecolor
set -g  extended-keys on                          # Shift+Enter etc. in agents (verify, Q20)
set -as terminal-features ",*:extkeys"
set -as terminal-overrides ',*:Sync=\E[?2026%?%p1%{1}%-%tl%eh%;'  # synchronized output (D37)
set -s  escape-time 10
set -g  history-limit 50000
set -g  mouse on
set -s  set-clipboard on                          # a program's copy (OSC 52) reaches the terminal (D114)
set -g  focus-events on
set -g  pane-border-status top
set -g  pane-border-format " #{?@imux_label,#{@imux_label},#{pane_current_command}} #{?@imux_flag,#{@imux_flag},} "
set -g  status 2                                  # line 0: window list, line 1: imux agent bar
set -g  status-format[1] "…generated agent bar, see §9.3…"
set -g  status-right "#{@imux_status} "
set -g  @imux_status ""
bind -n 'C-\' run-shell -b "/abs/imux __menu --pane '#{pane_id}' --client '#{client_name}'"
bind    a     run-shell -b "/abs/imux __menu --pane '#{pane_id}' --client '#{client_name}'"
bind    S     run-shell -b "/abs/imux __menu --sessions --pane '#{pane_id}' --client '#{client_name}'"
# Clicks on agent-bar regions (range=user|imux:<x>) go to imux; other status clicks keep the engine's default.
bind -n MouseDown1Status if -F '#{m:imux:*,#{mouse_status_range}}' \
  "run-shell -b \"/abs/imux __click '#{mouse_status_range}' --pane '#{pane_id}' --client '#{client_name}'\"" \
  "switch-client -t ="
# Right-click on a pane border opens that pane's menu ("-t =" targets the pane under the mouse).
bind -n MouseDown3Border run-shell -t = -b "/abs/imux __menu --pane '#{pane_id}' --client '#{client_name}'"
# Double and triple clicks: the engine's own, except over a sidebar, which acts on a click at once (D36).
bind -n DoubleClick1Pane if -F -t= '#{==:#{@imux_role},sidebar}' { send -M } { …the engine's default… }
bind -n TripleClick1Pane if -F -t= '#{==:#{@imux_role},sidebar}' { send -M } { …the engine's default… }
set-hook -g pane-died       "run-shell -b \"/abs/imux __pane-died '#{pane_id}' '#{pane_dead_status}'\""
set-hook -g client-attached "run-shell -b '/abs/imux __watch ensure'"
source-file -q ~/.imux/engine.local.conf
```

- The config is regenerated when the binary path or config changes, compared by content hash.
  The running server reloads it with `source-file`.
- The i-mux binary's absolute path comes from `os.Executable()` (symlinks resolved).
- Lines that append to a list (`terminal-features`, `terminal-overrides`) are guarded by a server
  option (`@imux_loaded`, `@imux_sync`), so a reload does not append them again. The engine reads
  `terminal-overrides` when a client attaches: a terminal attached before an upgrade gets a new
  override after detaching and attaching again.

### 9.2a Command lines on Windows (D85)

Windows has no POSIX shell, so the command lines i-mux gives the engine take the forms
i-mux-core runs without one (its E14 and X1). On macOS and Linux every line stays as above, byte
for byte; `internal/engine`'s golden files hold both forms.

- **i-mux's own commands** (bindings, hooks, menu items) use the quiet argv form:
  `run-shell -b '{"argv":["C:\\…\\imux.exe","__menu","--pane","#{pane_id}"],"quiet":true}'`.
  It does what `>/dev/null 2>&1 || true` does. `UICommand`'s args stay sh words: the argv form
  splits them as sh would, quotes taken away, and formats are expanded in each element on its
  own.
- **A command whose output is shown** (the Jobs' quick pick after its popup) uses the plain argv
  form, `["C:\\…\\imux.exe","__quickpick","--run","<id>"]`.
- **Popups' and panes' programs** are separate arguments after the options
  (`display-popup -E … C:\…\imux.exe __history --pane %3`), which the engine runs without a
  shell. On Unix they stay one sh line, as before.
- **No pipes or shell utilities:**
  - the handoff preview pages itself (`imux handoff … --print --pager`, the pager the limits
    panel uses) instead of `| less -R`;
  - a menu popup's answer file is left to the menus folder's pruning instead of `rm -f`;
  - the watcher sends no `run-shell -b true` to make the server reap its children: i-mux-core
    reaps them itself (that nudge is for the engine builds with libutempter).
- **The shell an agent exits to** is the engine's own choice there: pwsh, else Windows
  PowerShell (both with `-NoLogo`), else `%COMSPEC%` (with `/a`). A `default-shell` that names an
  existing program wins, as on Unix, where it stays `<default-shell> -l`; on Windows it gets
  `-l` too (Git for Windows' sh, bash). The shell always has an argument: a pane command of one
  word is a shell command line to the engine, so `C:\Program Files\…\sh.exe` alone was run by
  that sh as a command, failed, and closed the pane (T90.11).
- **`TMUX`** is `<socket path>,<pid>,<session>`. It is read from the right, since a Windows
  profile's path may hold a comma.
- `IMUX_ARGV_FORM=1` gives macOS and Linux the Windows forms, so i-mux-core's e2e run there
  checks them (`make e2e-core-argv`); the engine cannot run them.

### 9.3 UI: agent bar, menus, session picker, keys

**Switching from the UI is the primary interface.** the engine draws everything below; i-mux only
generates format strings and menu items, then exits (D16).

#### Screen layout

```
┌─ Claude · opus ───────────────────────┬─ Gemini · 2.5-pro ────────────────────┐
│ > fix the login redirect bug           │ > review src/auth.ts                   │
│ ● Reading src/auth.ts …                │ ✦ Looking at the handler …             │
│                                        │                                        │
└────────────────────────────────────────┴────────────────────────────────────────┘
 0:proj*                                                               14:32 · imux
 i-mux │ ▶ Claude │ Gemini │ Codex ⛔15:00 │ Copilot (not installed) │ ⧉ Sessions │ ☰
```

- **Status line 0:** the engine's normal window list, plus `@imux_status` on the right.
- **Status line 1, the agent bar:** always refers to the **active pane**. Focusing another pane
  (click or keys) updates it immediately, with no i-mux process involved.
- **Pane border labels** (`pane-border-status top`): ` Claude · opus `, plus `⛔15:00` when limited.
  - Right-click on a border (`MouseDown3Border`) opens that pane's menu.
  - Left click keeps the engine's default behavior (focus and resize).

#### Sidebar (default since v0.4)

Each imux window has a sidebar pane on its left (`workspace.sidebar = true`, width `workspace.sidebar_width`,
default 30 columns), running `imux __sidebar`:

```
 i-mux · acme-api
 ⎇ main · 3 changed
 ──────────────────────────
 PANES
 ▌● Claude      working
   ○ Codex      idle
 ──────────────────────────
 CONTINUE HERE IN
   Claude       current
   Antigravity
   Codex        ⛔15:00
   Copilot      not installed
 ──────────────────────────
 [→] Split right
 [↓] Split down
 [⧉] Sessions
 [◔] Limits
 [?] Keys
 ──────────────────────────
 ^b b hide · Ctrl+\ menu
```

- **Target pane:** the agent pane the user last focused in the window (window option `@imux_last`,
  written by the sidebar). Every action applies to it; the sidebar never becomes a target. A click
  in the sidebar does not select it (D186): the pane the user was in keeps the keyboard and its
  frame.
- **PANES:** one row per pane of the window with its agent and state: `●` working (screen changed in
  the last 3 s), `○` idle, `⛔` limited, `✕` exited, `·` plain shell. The target is marked `▌`.
  Click: focus that pane.
- **CONTINUE HERE IN:** the switch targets, as on the agent bar: click switches the target pane
  with context (limited agents ask first; missing ones show the install hint).
- **Buttons:** Split right / Split down open a menu "New pane with: Claude / Antigravity / …" and
  split the target pane; Sessions opens the session picker; Limits the limits popup; Keys the
  keys as a searchable list that runs the chosen one (v0.57, "Help" below).
- **Keyboard** (when the sidebar is focused: the keys that move to it, `prefix ←`…, or a click in
  its search box or commit box, D186): ↑/↓ select, Enter activates, `c a x p` continue in
  an agent, `v` / `-` split right / down, `s` sessions, `l` limits, `?` keys, Esc back to the
  target pane. After any action focus returns to the target pane.
- **Global keys:** `prefix b` shows/hides the sidebars, `prefix v` / `prefix -` split the active
  pane after asking for the agent, on top of `Ctrl+\` and `prefix a`/`S`.
- **Pane keys** (v0.57, D67): `prefix H/J/K/L` (`workspace.swap_pane_keys`) swap the active pane with
  the one on that side: `imux __pane swap <left|down|up|right>` finds the neighbor from the
  panes' edges (most rows or columns shared; none past the window's edge, where the engine's
  `{left-of}` would go around), leaves a sidebar where it is (as the pane moved or as its
  neighbor), and swaps with `swap-pane -d` so the focus stays on the moved pane. `prefix r`
  (`workspace.resize_key_prefix`) switches the client to the `imux-resize` key table: `h j k l` and
  the arrows `resize-pane` by 2 cells, `H J K L` and Shift+arrows by 10, each staying in the
  table and saying so on the status line; `Esc`, `Enter` or `q` leave it, and any other key
  leaves it and does what it does. With `workspace.direct_pane_keys` (off by default) the root
  table also gets `C-Left/Down/Up/Right` (`select-pane -L/-D/-U/-R`) and `C-M-` arrows (the
  split menu, `__menu --split h|v [--before]`). Every key goes in `@imux_keys`, so a reload
  unbinds what the config no longer binds.
- **Help** (v0.57, D67): `prefix ?` (`workspace.help_key_prefix`), the sidebar's `?` and the rail's
  Help open the keys as a Quick Pick (`__menu --keys`): each row is an action with its keys
  beside it, named from the config (a changed key shows as bound; one set to "" is left out),
  in groups (i-mux, Panes, Tabs, Sidebar). Typing filters by the action's name; Enter runs it
  (the pane menu, Go to File, a switch, a split, the sidebar, History, a new tab, a swap, the
  resize mode); a row with nothing to run (the sidebar's own keys) only tells.
- **Lifecycle:** created with every imux window (`split-window -hbf -l <width> -d`), marked
  `@imux_role=sidebar` and `remain-on-exit off`; it exits when it is the window's last pane, so
  closing the last agent closes the window. It keeps its width on resize (SIGWINCH →
  `resize-pane -x`); since v0.32 a width the user drags its edge to becomes its width (§9.3
  "Resizing the panel"). Menus and commands given the sidebar pane act on the target pane.
- **Refresh:** event-driven, no polling loop: it redraws on `SIGUSR1`, sent by
  `imux __sidebar-refresh` from the engine hooks (`pane-focus-in`, `after-split-window`, `pane-exited`,
  `pane-died`), by imux after a switch or split, and by the watcher when a pane's state changes;
  plus a 15 s safety refresh. One redraw = one batched the engine exec plus `state.json`.
- **Pane state:** the watcher already hashes each agent pane's bottom lines every tick; it now also
  writes `@imux_state` (`working` / `idle`) on change. Only while a client is attached. What
  counts as work: D38.

#### Sidebar v2: projects, changes, names (v0.5)

Feedback on v0.4 (2026-11-07): the user wanted to see the project and its git changes, to tell the
agents apart ("Claude, Copilot… I can't name them"), to see the agents of every open project and
jump between projects, and asked why the new agent starts working (spending tokens) right away.

```
 PROJECTS
 ▾ acme-api             current
  ▌● backend fix   Claude
   ○ tests         Codex
 ▸ blog                ●○ 2
 + Open a project…
 ──────────────────────────────
 CHANGES · main
  M src/auth.ts
  A test/auth.test.ts
  ? notes.md
 ──────────────────────────────
 SWITCH TO · keeps the chat
 c Claude          current
 a Antigravity      Google
 x Codex            OpenAI
   Copilot   not installed
 ──────────────────────────────
 ✎ Name this pane
 → Split right   ↓ Split down
 ⧉ Sessions  ◔ Limits  ? Keys
```

- **PROJECTS** replaces PANES: every imux session (one per project directory) with its agents. The
  current project is expanded; others show their state dots and count. Click: another project →
  `switch-client` to it; an agent → focus it (in another project: switch to it). **+ Open a
  project…** asks for a folder (`command-prompt`) and runs `imux open <dir>` (start the project's
  session and switch the client to it).
- **CHANGES** (git only): branch and `git status --short` files, at most 8 rows plus "+N more".
  Click a file: a popup with its diff (`git diff --color=always -- <file> | less -R`; the file
  itself when untracked). Hidden outside a git repository.
- **Names:** `@imux_name` on a pane; **✎ Name this pane** (or `n`) asks for it with `command-prompt`
  (`%%%` escapes quotes) and `imux rename`. The name leads the sidebar row and the pane border
  (`backend fix · Claude`).
- **Who is who:** each agent row shows its maker (Anthropic, Google, GitHub, OpenAI) when no status
  is shown; headings use plain words.
- Rows that do not fit the height are cut from the bottom of PROJECTS and CHANGES first; the
  action buttons always stay.

#### Sidebar v3: agents first (v0.6)

Feedback on v0.5 (2026-11-07, screenshot): the panel looked like a list of text buttons; "agents"
should be a section of their own, and "here", key letters in front of rows and six
buttons made it hard to read.

```
 PROJECTS
 ▌acme-api                 ●○
   blog                     ●
   + Open a folder…

 AGENTS
 ▌● backend fix       working
      Claude · opus
  ○ Codex                idle
   + New agent…

 CHANGES · main             3
   M src/auth.ts
   A test/auth.test.ts
   ? notes.md

 MOVE THIS CHAT TO
   Antigravity         Google
   Codex               OpenAI
   Copilot      not installed

 ────────────────────────────
  ✎ Rename      ⧉ History
  ◔ Limits      ? Help
  ^b b hide · Ctrl+\ menu
```

- Sections separated by blank lines, not rules; the toolbar is anchored to the bottom.
- **PROJECTS:** one row per project with its agents' state dots (up to 4, then `+N`); the current
  one is marked `▌`. Click another: switch to it.
- **AGENTS:** the current project's agent panes as cards: the name (the pane's name, else the
  agent), the state on the right, and a second dim line with the agent (and model) when the pane is
  named or the label has a model. **+ New agent…** splits the target pane with an agent chooser,
  side by side when it is at least twice as wide as tall (in cells), else one above the other.
- **MOVE THIS CHAT TO:** the other agents (the current one is left out), maker on the right.
  No key letters in rows; keys are in Help.
- **Toolbar:** two buttons per row; a click hits the button under the pointer, the keyboard
  selection moves over buttons. Rename, History (the session picker), Limits, Help.
- Rows that do not fit: CHANGES shrinks to 2 + "+N more", then cards lose their second line,
  then other projects shrink, then blank lines go.

#### Sidebar v4: agent workspace (v0.7)

Feedback on v0.6 (2026-11-07, with a reference screenshot): a full agent-workspace layout, with
moving a session to another CLI as our extra. Drawn in the terminal with our own code.

```
 Projects                       +
  W  website    main ● Needs you        ← current project: highlighted row
  C  core       master ●    ●
  P  plugins        main ⠹
 ────────────────────────────────
 Agents                         +
 website
  ✻ pricing page          <1m ⠹         ← target pane: highlighted row
  ◎ og tags                4m ⠹
  ▲ blog pass              9m ○
  ✻ docs nav       <1m Needs you
 core
  ✻ doc comments          <1m ●

 ────────────────────────────────
 Continue this chat in
  ▲ Antigravity     ◎ Codex
  ◉ Copilot
 ────────────────────────────────
  ✎ Rename   ± 3 files
  ⧉ History  ◔ Limits  ? Help
```

- **Projects:** a coloured letter avatar (colour from the name; when a project above it in the
  list has that colour, the next free one, so open projects differ; a worktree has its
  repository's, T95.1), the name, the branch and the most
  urgent state of its agents (Needs you > limited > working; nothing when they are idle; no dot for
  uncommitted changes or a finished agent since v0.47, D56). Click: switch to it. **+** (header):
  open a project.
- **Agents:** every project's agent panes, grouped under the project's name, which carries the
  project's letter avatar; each agent row starts with a thin bar (`▎`) in that colour, so an
  agent's project shows at a glance, and nothing else is coloured (T95.1). The title counts the
  agents at work (a spinner and "2 working", the number alone in a narrow panel; folded, also the
  number of panes). A row: the agent's
  icon in its colour (Claude ✻, Antigravity ▲, Codex ◎, Copilot ◉, shell ›), the name, the time
  since its state changed (`<1m`, `9m`, `2h`, `3d`) and the state. Click: go to it (switching
  project if needed). **+** (header): which agent (or Terminal), then where (D40): right, left,
  down or up of the target pane, or a new tab (`imux __menu --new`, then `--place <agent>`;
  `imux split <agent> -h|-v [--before]`, `imux tab <agent>`); the place menu also lists the
  environments, to start it with one (D101).
- **Names:** the pane's name (`@imux_name`), else the terminal title the agent sets (Claude Code
  titles it after the task; spinner glyphs stripped; ignored when it is the host name or the
  program name), else the agent's name.
- **States:**
  - working: a braille spinner, animated every 120 ms from the cached model (no engine exec) while
    a visible agent works (D38): its screen changed in the last 3 s, while it showed its busy line
    for the agents that have one (D55, D76, D78, near the bottom: Claude Code's spinner with the
    time it has worked, `Thinking… (12s · …)`, or `esc to interrupt`, among the last 16 non-blank
    lines; Codex's `(5s • esc to interrupt)` with any key; Antigravity's status line `esc to
    cancel` or `Esc disabled during file edits`, or `esc to interrupt`, unless a question shows;
    Copilot's `ctrl+c interrupt`; OpenCode's `esc interrupt`), but not by the user typing
    (only the input line, the last line among the bottom 12 that starts like a prompt: `>`,
    `❯`, `›`, `▌` after box edges, and what is below it changed), not by a resize of a quiet
    pane or its redraw at the next tick (a working pane's changes during a resize still count),
    and not by the watcher meeting the pane (a restarted watcher starts from the last one's
    `activity.json`, so no agent turns "working", then "Done", after an install, and from the
    states the engine has, so it writes only real changes and an agent's time since its state changed
    survives the restart);
  - **Needs you:** a pill; the watcher sets `@imux_state = blocked` when an idle screen's last lines
    ask a question (Claude's "Do you want to …", a numbered "1. Yes" choice, Codex's "Would you
    like to run …", `(y/n)`, `[Y/n]`);
  - idle: a dim ring, also for an agent that finished while the user looked elsewhere (v0.47,
    D56: its green "Done" dot is gone; `@imux_done_at` and `@imux_seen` are still kept); limited:
    a red pill with the reset time; exited: ✕.
- **Continue this chat in:** the other agents as buttons (two per row): click switches the target
  pane with the conversation. Not installed: dim (a click opens the install popup, D41, "Not
  installed"); limited: red.
- **Toolbar:** History alone since v0.48 (D57: the 📎 Image button is gone; Ctrl+V and Alt+V paste
  images). Rename moved to the agent's row (v0.26), the changed files to Source Control, Limits
  and Help to the rail.
- Default width 32. When rows do not fit: blank lines go, then the other projects' agent groups
  shrink to one row each, then OPEN FILES keeps three rows and "+N more…" (D142); rows that
  still do not fit scroll (v0.91, D146): PROJECTS, AGENTS and OPEN FILES, drawn a column
  narrower, under a scroll bar ("Scroll bars"), the bottom blocks under them.

#### Tabs (v0.8)

```
  1 backend fix ●   2 tests !   3 Claude    +
```

- (v0.27) Nothing on the right of the tab bar: the agents' states and limits it listed, and the
  clock, are in the sidebar (the user asked it gone).

- The status line moves to the top (`workspace.tabs = true`, default) and shows the session's windows as
  tabs: ` <n> <name> <state> `; the current tab on a dark background. A click selects it (the engine's
  window ranges); the **+** (`range=user|imux:tab`; before version 3.4 `range=right`, v0.33) opens
  "New tab with: Claude / Antigravity / …"
  and `imux tab <agent>` opens a window with that agent (and its sidebar) after the current one.
- **Name:** the user's (`@imux_tab`, set with `prefix ,`), else the name of the tab's target agent
  (`@imux_tab_auto`, kept by the tab's sidebar), else the window name. `#` is escaped.
- **State:** the most urgent of the tab's panes as a coloured glyph (`@imux_tab_state`, kept by
  the sidebar): `!` needs you, `●` blue working, `◆` limited; nothing when idle (v0.47, D56: no
  green "done").
- Keys: `prefix c` new tab (asks for the agent), `prefix ,` rename the tab, `prefix 1..9` /
  `prefix n` / `prefix p` select (the engine's).
- The agent bar (`workspace.agent_bar`) stays an option on a second status line.
- Clicks on imux ranges act on `MouseUp1Status` (window ranges keep `MouseDown1Status`): a menu
  that opens while the button is still down is closed by the release (measured: 0 of 4 menus
  survived a 600 ms press; 2 of 4 a 30 ms click).
- **Beside the panel** (v0.46, D52; again from v0.91.1, D147): the bar starts with as many blanks as
  the window's sidebar is wide, plus its border (`TabPad`: `#{?window_zoomed_flag,,#{P:#{?#{==:#{@imux_role},sidebar},#{p/#{e|+:#{pane_width},1}/:},}}}`),
  so the first tab is above the agent's pane and moves with the panel's edge; the engine redraws the
  bar when a pane is resized or closed. With the engine's pane option the sidebar itself is drawn
  over those blanks (D147, "The panel at the top"). v0.91 started the tabs at the window's edge,
  over the panel (D145): the owner did not want that.
- **⏻ Exit** at the right end (D48, §9.3 "Leaving i-mux").
- The state glyph always takes its column (a space when idle) so the × and later tabs stay put.
- Every range is followed by a cell outside any range: version 3.4 makes a range one cell longer
  than drawn, so a range right after another lost its first cell (the × of the current tab took
  the click as a window click; measured in Ubuntu 24.04's version 3.4).

#### Many tabs: the strip scrolls (v0.91, D145)

```
‹ 4 api work ●   5 tests     6 Claude    ×   7 docs     8 Codex › +              ⏻ Exit
```

- **The engine's list:** the tabs are the status line's list (`#[list=on]`, tmux 3.8's
  `format_draw`) after the blank over the panel (`TabPad`, the line's left part), **+** follows
  it and **⏻ Exit** is on the right. The list's room is the line less the blank, + and Exit
  (`TabsRoom`); the blank's width (`TabsPad`) puts ‹ and › at their columns for the clicks. When the line is too short the
  engine cuts the list first, so + and Exit stay whole, and draws its markers over the ends it
  cut: **‹** (`list=left-marker`) and **›** (`list=right-marker`), two columns each, bold.
- **Where the strip starts:** not scrolled, the list's focus (`list=focus`) is the current tab:
  the engine centres it when the strip is cut (tmux's own way), so a tab switched to by keys, the
  sidebar, + or a closed tab is in sight. Scrolled, the strip starts `@imux_tabs_x` columns into
  the tabs, a session option read while `@imux_tabs_for` names the current window: the bar puts
  as many blanks in place of the tabs before that column, then a focus exactly as wide as the
  list gets (`client_width` less + and Exit, measured with `#{w:}`) over the tabs from there
  (`#{=-N:}` then `#{=N:}` of the tabs' loop), then one blank when tabs follow (so › shows). The
  engine centres a focus as wide as the list on the list, which starts the list at that column.
  When the column and the list's width pass the tabs' end (a tab closed, a wider terminal), the
  bar follows the current tab again.
- **The wheel** over the tab bar (`WheelUpStatus`, `WheelDownStatus` and their `StatusDefault`
  forms, on status line 0, when the tabs do not fit) scrolls a tab: the next tab's start, or the
  previous one's, goes right after ‹ (one column before it, where ‹ covers the blank between
  the tabs and the tab's first blank). **A click on ‹ or ›** (`MouseDown1StatusDefault` on their
  two columns: they are outside any range) scrolls a page: the tab cut by › comes first, or the
  tab a list's width before the first one in sight. Both set `@imux_tabs_for` to the current
  window.
- **In the bindings' formats:** where the strip starts now (`@imux_tabs_x`, kept within the
  tabs; not scrolled, the engine's centring of the current tab, computed from the width of the
  tabs before it and its own) is computed once and put into the formula stored in
  `@imux_tabs_right` / `_left` / `_pright` / `_pleft` / `_keep` / `_show` with a substitution
  (`#{E:#{s/QS/<where>/:@imux_tabs_right}}`). The formulas find the tab at a column as the last
  `range=window|N` that `#{=N:}` keeps of the tabs (`s/.*range=window.([0-9]+).*/\1/`), a tab's
  column as the width of what is before its range, and the window after or before one in
  `#{W: #{window_index}}`.
- **A click on a tab** (`MouseDown1Status` on another window's range) switches to it and leaves
  the strip where it is: `@imux_tabs_x` where the strip is (less the ×'s three columns when the
  tab that loses its × is before it) and `@imux_tabs_for` the new tab; then, as in VS Code, the
  least scroll that shows the new current tab whole (`@imux_tabs_show`: its start right after ‹
  or its end right before ›, the strip starting at a tab as after a notch). The cut drops the
  end of the tab it falls in, its `#[norange default]` too: the bar closes the range after the
  cut, or the engine would drop that tab's range at `#[nolist]`.
- **The release acts on what was pressed:** the press records the client and its range
  (`@imux_spress`, `"<client> <range>"`) and `MouseUp1Status` runs `imux __click` only when the
  release is on that same range: a press that switched tabs or scrolled the strip may have put
  another range under the pointer, as the new current tab's ×, which would otherwise ask to
  close it.
- **Clicked quickly:** a second or third press within 300 ms, with the same button and on the same
  kind of place (a range, or the line outside any), is `SecondClick1…` or `TripleClick1…` to the
  engine (tmux 3.8). On ‹ and ›, which stay where they are, they page as the first press does. On
  a tab they switch to it as the first press does when they are at least 2 columns from the press
  before (D181: each press on a range records its client and column, `@imux_spress_at`; two tabs'
  ranges are at least 2 columns apart). Within a column of it they are a double or triple click in
  place and switch no more: the first press may have moved another tab under the pointer (a tab ›
  cuts comes whole with a scroll to a tab's start; side panels of different widths move the whole
  bar) or the new current tab's ×. Elsewhere (the ×, +, ⏻ Exit) they stay unbound (tmux's way).
- **Other switches** leave `@imux_tabs_for` on another window, so the strip follows the current
  tab; `pane-focus-in` (index 9, after the sidebars' hook) then clears both options, so going
  back to the scrolled tab does not bring its old place back.
- **Cost:** no process, so it is alike on every system. Not scrolled, the bar expands the tabs'
  loop once, as before; scrolled and cut, four times (about 1 ms with 50 tabs); a wheel notch or
  a click on ‹ › about 2 ms with 50 tabs.
- The wheel over the tab bar no longer switches tabs (the engine's default, `next-window` and
  `previous-window`, kept on the other status lines).

#### The panel at the top (D147)

```
▌🤖 │ ▾ PROJECTS          ➕ │ 0 backend fix ●  ×   1 tests   +                       ⏻ Exit
Agents│ S sil-simulator      ├─ Claude · opus ────────────────────────────────────────
      │ A adp-simulator      │ ❯ …
```

- **What:** the panel (the sidebar pane: the rail and its view) starts on the screen's first row,
  beside the tab bar, as VS Code's activity bar and side bar beside its editor tabs; the panes on
  its right keep their label lines (D141's handles) under the tab bar. The panel has no label
  line of its own.
- **How:** the sidebar sets the engine's pane option for it (`pane-over-status`, i-mux-core's E22)
  on its own pane when it starts, with `set -pq`, so an engine without it says nothing. The
  engine then gives the pane its border status line and the status line's rows above its columns:
  the pane is that much taller, its first row on the client's first row, drawn over the tab bar's
  blank (`TabPad`, which keeps the tabs past it), its right border running up to the top. The
  mouse there is the pane's: clicks, hover, the wheel and drags reach the sidebar as anywhere in it.
- **The agent bar** (`workspace.agent_bar`, the second status line) starts past the sidebar too,
  as the tab bar: the panel covers both lines' left part.
- **Elsewhere:** a zoomed window shows the zoomed pane as before; a window without a sidebar
  (`prefix b`) has the tabs from the edge. An engine without the option (a server still running
  an older imux-core) rejects it: the sidebar is laid out as in v0.90, under the blank and its
  "i-mux" label line.
- **Every system:** the engine draws and routes it alike on macOS, Linux, WSL and Windows; no
  process runs for it.

#### Leaving i-mux (v0.46, D48)

```
  0 backend fix ●  ×   1 tests   +                                   ⏻ Exit
```

- **The button:** **⏻ Exit** at the right end of the tab bar (`range=user|imux:quit`; before the engine
  3.4 the status line's right range, so the tab bar's **+** moves to the part of the bar outside
  any range: a click on the bar's empty space also opens "New tab with:"; version 3.2 makes that a
  key of its own, `MouseUp1StatusDefault`).
- **Its menu:** **↩ Back to the terminal · agents keep running** (`b`: `detach-client`; the
  terminal shows the engine's "[detached …]" and the shell; `imux` attaches again) and **⏻ Quit
  i-mux…** (`q`) → "Stop N agents and close i-mux?" → `imux __quit`: the snapshot is written
  (every open project with its tabs and conversations, §9.3 "Recent and restore"), the live
  preview servers stop, the engine server is killed (the terminals show "[server exited]"). The
  next `imux` offers **↺ Restore last session** (D49).
- **`imux quit`** asks in the terminal (`--yes` does not) and does the same.


#### Open and close projects (v0.9)

```
 Open a project
 > acm▏
 ─────────────────────────────────────
 ▸ ~/code/acme-api              recent
   ~/work/acme-mobile              git
   ~/Documents/acme-notes          git
 ↑↓ choose · Enter open · Tab complete · Esc cancel
```

- **Picker** (`imux __open-picker`, in a `display-popup`; `imux open` without a folder and `imux`
  in the home folder run it in the terminal): candidates are recent project folders
  (`state.json` `recent`, written by every start, newest first, at most 30), the folders of open
  projects, then git repositories under the home folder (depth ≤ 4; hidden folders, `Library`,
  `node_modules`, `vendor` and similar skipped; at most 40 000 folders or 2 s, run in the
  background while the list is shown; cached in `~/.imux/folders.json` for 10 minutes).
- **Matching:** case-insensitive subsequence on the `~`-shortened path; a match in the folder name
  ranks first (prefix, then substring), recent folders before the rest.
- **Browsing:** a query starting with `/` or `~` lists the subfolders of its directory part whose
  name starts with the rest; Tab completes the selection (adding `/`); Enter opens the selection,
  or the typed folder when nothing matches.
- **Starting** (v0.46, D49): `imux` without arguments, outside the engine: in the folder of an open
  project it attaches to it. Elsewhere, when the server has projects open or the snapshot has
  projects of an earlier server (the last session), the picker opens in the terminal: **↺
  Restore last session · N projects** (when there is one), then **this folder** (the current one,
  not the home folder), then RECENT and ON THIS MAC; Enter on the first row is the usual answer,
  Esc does nothing. With nothing open and nothing to restore, `imux` opens its folder (the home
  folder: the picker, D22).
- **Close a project:** `imux close [--session S]`; the sidebar's project menu (click the current
  project, right-click any) → "Close project…" → confirm ("stops its N agents; their
  conversations stay in History"). A client showing it is switched to the most recent other
  project first; without one it detaches.
- **Plain terminals** (v0.12): every "which agent?" menu (the Agents **+**, `prefix v` / `prefix -`,
  the tab bar's **+**, `prefix c`) ends with **Terminal (shell)**: a pane or tab with the user's
  shell in the project folder, no agent (`imux split shell`, `imux tab shell`). The sidebar lists it
  as "Terminal". Shell panes are not part of snapshots.
- **Agent menu** (v0.11): a right-click on an agent row, or a click on the agent already selected,
  opens its menu: Go to it, Rename… (a `command-prompt` filled with the current name; empty
  clears it, the agent's own name shows again), Close agent… (confirm: "its conversation stays in
  History"). Closing the last agent of a tab closes the tab; of the last tab, the project stays
  open with the "No agents" pane (§9.3, D172). The name belongs to the pane, so it stays when the chat moves to another
  CLI.
- **Renaming is on the agent's row only** (v0.26): the toolbar's Rename is gone. It named the
  window's current pane, not the row the user had in mind, so naming "Claude" could name the
  OpenCode pane instead. A click on a row of another tab goes there; on the selected agent (or
  a right-click anywhere) it opens the menu with Rename…. The sidebar key `n` still names the
  current pane.
- **No pane id in a prompt's template** (v0.26.1): `command-prompt` turns `%1` in its template
  into the answer, so a template holding `%14` targeted "<name>4" ("no such pane"; panes
  %1, %10-%19, %100-… could not be renamed). The pane goes to `@imux_rename_pane` before the
  prompt, the answer to `@imux_rename`, and `imux rename --from-option` names the pane.
- **Close a tab:** the **×** after the current tab (`range=user|imux:close`; before version 3.4
  `range=left`) → confirm → `imux __close-tab`; the last tab keeps the project, with the "No
  agents" pane (D172); the project's own Close closes it.

#### Recent and restore (v0.10)

```
 Open a project
 > ▏
 ─────────────────────────────────────────────
 ↺ Restore last session · 2 projects
 RECENT
 ▸ ~/Documents/i-mux            open
   ~/code/acme-api              3 tabs · 4 agents · 2h
   ~/code/blog                  1 tab · 1 agent · 3d
 ON THIS MAC
   ~/Desktop/meshtopia          git
```

- **Snapshot** (`~/.imux/workspace.json`, 0600): per project folder: tabs in order (name, layout,
  active), panes in order (agent, name, the current trail entry: agent, start, session id, file),
  the engine server it was open in (`#{pid}-#{start_time}`), open or closed, time. Written by the
  watcher every 30 s while a client is attached (one `list-panes -a`), and by `CloseProject`
  before the kill. Folders absent from the running server that were open in it become closed;
  those of an earlier server stay "open" (they died with it). At most 30 projects.
- **Restore** a project: a session in its folder; per tab a window, per agent pane a pane (the
  first starts the tab, the rest split it), each agent resumed with the session `RefFor` finds
  for its trail entry (fresh when none, or when the agent has no resume form); names and tab
  names set; sidebars added; the saved layout applied when the pane count matches. Shell panes
  are not restored, nor panes of an agent that is not installed or that this version does not
  know (a pane another version left: shown under its id in the sidebar, and it can be switched
  to a known agent). With no agent to start (v0.62.1, D75) the project comes back with its "No
  agents" pane (§9.3 "A project without agents") and its sidebar, unless none of its tabs had
  one. Opening a folder (picker, `imux open`, `imux` in the folder) restores its snapshot when
  the project is not open and has an agent to start; otherwise it starts the default agent, as
  for a new project.
- **Picker:** with an empty query, sections: Restore last session (when projects of an earlier
  server were open: all of them, with or without agents, since v0.62.1, D75), RECENT (open
  projects, then snapshots and recent folders by time, with "N tabs · M agents · age"), ON THIS
  MAC (git folders). Typing ranks all of them together.

#### Sidebar v5: folding, source control, contrast (v0.13)

```
 ▾ PROJECTS                        +
  O  opcua-qtclient       main ●
 ▾ AGENTS                          +
  opcua-qtclient
  ✻  Claude                 1h ○
 ▾ SOURCE CONTROL · main          5
   M  src/app.py          +12 −3
   A  tests/test_x.py        +40
   ?  notes.md
 ▸ (folded sections show only their header and a count)
```

- **Folding:** a click on a section's title folds or unfolds it (`▾` / `▸`); the state is the
  global the engine option `@imux_fold` (folded section names), shared by every sidebar.
- **SOURCE CONTROL** replaces the toolbar's "Changes N" button: the branch and the changed files
  with their added / removed lines (`git diff --numstat HEAD`, cached with the status), at most
  10 rows and "+N more" (the full menu); a click shows the file's diff.
- **Contrast:** titles bold and bright (252), secondary text 247, dim text 244; the terminal's
  font size is the user's (Cmd + / Cmd − in most terminals).
- **Limits panel** (`imux limits`, ◔ Limits): one block per agent with a bar per window:
  `5-hour ███████░░░ 72% · resets 15:00`, `weekly ██░░░░░░░░ 18% · resets Mon 09:00`; a limit seen
  on screen in red; "not reported by <agent>" for Copilot and Antigravity, with their local counts.
  Only readings that still hold are drawn; an older one is a dim line with its date, and Claude's
  block may end with the user's own status line (D139).

#### Sidebar v6: activity bar, explorer, search, diffs (v0.15)

```
 ✻ │ ▾ PROJECTS                    +        ✻ Agents (default)
   │  O  opcua-qtclient     main ●          ▤ Explorer
 ▤ │ ▾ AGENTS                      +        ⌕ Search (popup)
   │  ✻  Claude               1h ○          ⑂ Source Control (yellow when files changed)
 ⌕ │ ...                                    ◔ Limits, ? Help (bottom)
 ⑂ │
 ◔ │
 ? │
```

- **Rail:** 3 columns; the active view is marked (`▌` and a background). The view of a sidebar is
  kept in the window option `@imux_view`. Default width 38 (rail 3 + 35).
- **Explorer:** the target pane's project folder as a tree: folders first, then files, by name;
  hidden entries and `.git`, `node_modules` and similar left out (v0.53: ⋯ → Show Hidden Files
  shows the hidden ones, D63); folders open and close on click
  (kept per sidebar); files changed in git are colored (modified yellow, added / untracked green,
  deleted red) and their folders too. A file opens in a popup viewer: `bat` when installed
  (`--style=numbers,changes`), else the file with line numbers, in i-mux's pager (D42). Long
  trees scroll (wheel, ↑↓; the scroll bar).
- **Search** (v0.15 to v0.87; since v0.88 a view of the panel, "Search in the side panel", D140)
  (`imux __search`, popup 90%): a query line; results as you type (150 ms), grouped by
  file with line numbers and the match highlighted; smart case (uppercase in the query makes it
  case-sensitive); files from `git ls-files` (tracked and untracked, not ignored) or a walk with
  the explorer's skip list, its hidden folders only while Show Hidden Files is on (v0.53, D63);
  text files under 2 MB; at most 2 000 matches. Enter opens the file
  at the line in the viewer. Drawn as in D42, "Scroll bars".
- **Source Control:** every changed file with +/− lines; a click opens the diff viewer
  (`imux __diff`): `git diff -U<all> HEAD` of the file (an untracked file is all added) drawn with
  line numbers, removed lines on a red background and added ones on green; side by side when the
  popup is at least 120 columns wide, otherwise one column; the pager (D42) starts at the first
  change, the file's name and +/− counts stay on top; beside the scroll bar, the changes' marks
  (v0.54, D64, "Scroll bars").

#### Sidebar v7: bigger rail, source control, editing (v0.16)

```
  🤖  │ SOURCE CONTROL                 ⟳
 Agent│ ⎇ main  ↑1 ↓0            ⇅ Sync
      │ [ ✓ Commit… ]
  📁  │ ▾ STAGED CHANGES  1           −
 Dosya│   M  a.go        +3 −1        −
      │ ▾ CHANGES  2                ↶ +
  🔍  │   M  b.go        +1         ↶ +
  Ara │   ?  c.txt                  ↶ +
      │ ▾ HISTORY
  🔀  │   a1b2c3d feat: login      2h
  Git │
```

- **Rail:** 7 columns: the item (an icon with a short label under it, one item per three rows;
  on short windows, < 26 rows, the labels go) and a separator line. Icons (v0.17, `workspace.icons`):
  `nerd` = the editor's codicons from a Nerd Font (v3: hubot U+EB08, files U+EAF0, search
  U+EA6D, source_control U+EA68, dashboard U+EACD, question U+EB32), `emoji`, or `auto` = nerd
  when a Nerd Font file is installed (`*Nerd*`, `*NF-*`, `*NFM-*` in the font folders) or the
  client terminal brings Nerd Font symbols (Ghostty, WezTerm, kitty: `client_termname`), else
  emoji. Default sidebar width 41.
- **Source control:** `git status --porcelain` splits into STAGED CHANGES (index column) and
  CHANGES (work tree column, untracked included); each row: status, path, +/− (`git diff
  --cached --numstat` / `git diff --numstat`), then its buttons. Row click: the diff of that side
  (`imux __diff --staged|--worktree`). Buttons: + stage (`git add --`), − unstage (`git restore
  --staged --`), ↶ discard (confirm; `git restore --worktree --` or, untracked, `git clean -f
  --`); on the titles: all of them. Commit…: `command-prompt` → `imux __git commit`
  (`git commit -m`; nothing staged → `git add -A` first; since v0.55 the message box, D65).
  ⇅ Sync / ↑ Push / ↓ Pull: a popup running git with its output, ending on "press Enter".
  ⎇ branch: a menu of local branches (checkout) and "New branch…". HISTORY: `git log -n 15`; a
  click shows the commit (`git show --stat --patch`). Every action refreshes the view at once.
- **Editing:** a file click in the explorer or Enter on a search result opens the file at the
  line: in i-mux's own editor pane by default (v0.87, D138: "The editor" below), else in a popup
  running the editor chosen in Settings or `editor` in the config: micro (on the PATH, or the one
  i-mux got: D45), nano, Neovim or a command of one's own; when that one is missing, $VISUAL,
  $EDITOR, nano, vim (`+set mouse=a`). micro gets `-scrollbar true` (a `┃` at the right edge),
  nano 5.0+ `--indicator --mouse`. Right-click on a file: Edit, View, Open in VS Code (when its
  `code` CLI or app is found). In the file viewer `v` opens the editor at the first line shown.
- **Getting micro (D45):** `imux editor install` and Settings → **Editor** → micro (when micro is
  missing, v0.46) download `micro-2.0.15-<os>.tar.gz` (linux64-static, linux-arm64, osx,
  macos-arm64; 5 MB; `IMUX_MICRO_URL` for a mirror) with its progress, check its SHA-256 and
  unpack `micro` into `~/.imux/tools/micro-2.0.15/`. `imux editor` says which editor files open
  in. Until v0.87 the first file opened without an editor chosen asked whether to get micro
  ("Files open in nano": **Get micro** / **Use nano**); since i-mux has its own editor it no
  longer asks.
- **Mouse:** the viewers (i-mux's pager, D42), the folder picker and the search popup scroll with
  the wheel and their scroll bar; search results fold per file (click the file, ← →) and all at
  once (Tab, or the button in the title).

#### The editor (v0.87, D138)

```
 🤖 │ EXPLORER · api     │  main.go  ×  README.md ●   config.toml    │ Claude
 📁 │ ▾ 📁 cmd           │ cmd › api                                  │ > fix the
 🔍 │     main.go        │  12   func main() {                       ┃│
 🔀 │ ▸ 📁 internal      │  13       cfg := load()                   ┃│
    │   README.md        │  14       run(cfg)▏                        │
    │                    │ Ln 14, Col 17   Spaces: 4   UTF-8   LF   Go │
```

- **Where:** files open in an **editor pane**, not a popup: a click on a file in Files, Enter in
  search, Go to File (Ctrl+P), the file viewer's `v`, Open in the explorer's menu, New File, a
  file of MERGE CHANGES and Settings → Config file. The first makes the pane: `split-window -h -b
  -l 55%` of the target pane (the agent the sidebar follows), so the editor sits between the
  sidebar and the agent, as VS Code's editor sits between its explorer and its chat. In the same
  engine call the new pane gets `@imux_role` `editor`, `@imux_cwd` (the project) and
  `@imux_label` (the border's label: the name of the file it shows, which the editor keeps up to
  date as it records its tabs, D153). Later files go to that pane as tabs: one editor pane per
  i-mux tab, the one used last (the window option `@imux_editor`) when Open to the Side made
  another beside it. The pane gets the focus. Closing its last tab closes the pane, and the agent
  gets its room back.
- **Handing a file over:** the opener (the sidebar in its own process, or the popup of search, Go
  to File or the viewer, which know the pane through `--pane`) sets the editor pane's
  `@imux_editor_open` to a sequence number and the request as JSON (path, line, column, preview
  or not), selects the pane and wakes the editor (`@imux_editor_pid`: SIGUSR1, a named event on
  Windows). The editor reads the option when woken, and every second anyway, and takes a number
  only once. No file is written and no process starts; clicks are seconds apart, the editor
  reads within milliseconds.
- **Not an agent:** the sidebars' agents and target pane, the phone, snapshots and the agent
  menus leave editor panes out, as they leave sidebars out. A tab whose agents are gone but
  whose editor is open keeps its sidebar, and gets the "No agents" pane beside the editor.
- **Tabs:** a row at the top: each file's icon (Files' icons, D35), its name, ● while it has
  unsaved edits, × to close it (on the open tab, and on the one under the pointer). The open tab
  is on the editor's background, the others on the strip's, as i-mux's tab bar (D91). A click in
  Files opens a **preview** tab, its name in italics, which the next click replaces; typing in
  it, or a double click on its tab or on the file in Files, keeps it. Tabs that do not
  fit scroll, the open one kept in sight, `‹` and `›` at the ends. Ctrl+W closes the open tab,
  Ctrl+PgDn / Ctrl+PgUp go to the next and previous (Ctrl+Tab / Ctrl+Shift+Tab where the
  terminal tells them apart), Alt+1…9 to the first nine, a middle click closes one.
- **Around the text:** where the file is on the pane's border, the tab naming it (D185; in a
  popup, in a row above the text, without the file's name); line numbers, the
  cursor's brighter; the cursor's line on a lighter background; a scroll bar (D42); the status
  bar: `Ln 14, Col 17` (and `(12 selected)`), `Spaces: 4` or `Tab Size: 4`, `UTF-8` (`with BOM`),
  `LF` or `CRLF`, the language, and what just happened (Saved, Reloaded, an error). Long lines
  scroll sideways with the cursor; no wrapping. A bar cursor (DECSCUSR 6), shown while the pane
  has the focus (mode 1004).
- **Keys** (VS Code's on Linux and Windows): typing; Enter keeps the line's indentation (one more
  after `{`, `(`, `[` or a line's last `:`); Tab and Shift+Tab indent and outdent (the selected
  lines when the selection spans lines); Backspace, Delete; Ctrl+Backspace (Alt+Backspace) and
  Ctrl+Delete a word; the arrows, Home (the first non-blank, then column 1), End, PgUp, PgDn,
  Ctrl+Home, Ctrl+End, Ctrl+← / → by words, each with Shift to select; Ctrl+A all, Ctrl+L the
  line; Ctrl+Z undo, Ctrl+Y and Ctrl+Shift+Z redo (typing undoes a word at a time); Ctrl+C /
  Ctrl+X copy and cut the selection, or the line when nothing is selected, Ctrl+V pastes (a line
  copied that way goes in above the cursor's line, as in VS Code); Ctrl+S saves; Ctrl+F finds,
  Ctrl+G goes to a line; Ctrl+Q closes the editor. Ctrl+P is Go to File's (the engine's key),
  Ctrl+B the engine's prefix.
- **Find:** Ctrl+F opens a box at the top right, with the selection (or the word at the cursor)
  in it; every match is marked as search marks them (Hit), the one gone to on the selection's
  background, and the box says `3 of 12` (`No results`). Enter and F3 go to the next, Shift+Enter
  and Shift+F3 to the previous, around the ends; Alt+C matches case, Alt+W whole words, Alt+R a
  regular expression (RE2); Esc closes it. Ctrl+G asks for a line (`:42` or `42:7`), Enter goes.
- **Mouse:** a click places the cursor (and closes Find), Shift+click and a drag select (a drag
  past the top or bottom scrolls), a double click selects a word, a triple click the line, a
  click on a line number the line; the wheel scrolls three lines (Shift or Alt: sideways, as a
  sideways wheel does; D183); a click or a drag on the bar scrolls there; tabs as above. Presses, motions and releases reach the pane
  (`mouse_any_flag`: the engine's own bindings pass them on, D36), and the editor counts double
  and triple clicks itself (400 ms, the same cell).
- **Clipboard:** a copy goes to the engine's buffer (`set-buffer -w`: the terminal's clipboard
  through OSC 52, over SSH too) and to the system's (`fileops.CopyText`, in the background). A
  terminal's own paste (Cmd+V, Windows Terminal's Ctrl+V: a bracketed paste) is typed as it
  comes; a Ctrl+V that reaches the editor reads the system clipboard (`pbpaste`; `wl-paste`,
  `xclip`, `xsel`; PowerShell's `Get-Clipboard` under WSL and on Windows; `IMUX_PASTE_COMMAND`
  for tests), else the engine's buffer, else the editor's last copy.
- **Files:** UTF-8; a BOM is kept; lines end in LF or CRLF as most of the file's do; no newline
  is added at the end of a file without one. A tab is drawn to the next 4th column; a file
  indented with tabs gets tabs from Tab, one indented with spaces its width of spaces (the first
  indented lines say which, as VS Code's "detect indentation"). Binary files (a NUL in the first
  8 KB, or not UTF-8) and files over 16 MB do not open: the tab says why, and Open in VS Code is
  the way. Saving writes a temporary file beside the real one (links followed) with its mode and
  renames it over it; where the rename is refused (Windows: another program holds the file) it
  writes in place.
- **When an agent changes a file:** the editor looks at its open files' size and time every
  second, when it gets the focus and when woken. A tab without edits shows the new text at once,
  its cursor and scroll kept (VS Code does the same), "Reloaded" in the status bar. A tab with
  edits keeps them, and saving asks: **Overwrite**, **Reload** (the edits go) or **Cancel**. A
  deleted file's tab says so; saving writes it again.
- **Unsaved edits:** closing a tab with edits asks **Save**, **Don't Save** or **Cancel** (Enter,
  `n`, Esc), and Ctrl+Q asks for each. When the pane goes without asking (its tab or project
  closed, i-mux quit: SIGHUP, SIGTERM, Windows' close event), and every 5 seconds while a tab has
  edits, they are written to `~/.imux/editor/unsaved/<hash>-<pid>.json` (0600; a file per file
  and editor, so two editors of one file, Open to the Side or two tabs of i-mux, never drop each
  other's) and given back, marked unsaved, the next time the file opens in an editor: the newest
  left by an editor that is gone (VS Code's hot exit). Edits older than the file's last change on
  disk are given back too, with a message, and saving them asks first, as it does over a file an
  agent made after a new tab opened. A tab undone back to its file keeps none.
- **Look:** the theme (D68): the text on the theme's pane background (on the i-mux and terminal
  themes the terminal's own), the current line on surface0, the selection on selection_bg, line
  numbers in overlay0 and the cursor's in text, the tab strip as the tab bar's.
- **Colors for code (v0.87, T131.2):** `internal/syntax` cuts each line into pieces of a kind
  (comment, string, escape, number, keyword, declaration, type, constant, function, built-in,
  tag, attribute or key, heading, meta, added, removed, code, link) from tables, not grammars:
  a C-like colorer with each language's comments, strings, words and habits (a name before `(`
  is a function, one like `FooBar` a type in Java's family, `@name` a decorator, `#` lines the
  preprocessor's, `$name` a shell's variable, `name!` a Rust macro, a string before `:` a JSON
  key), and its own for Markdown, HTML and XML, YAML, TOML and ini files, diffs and ignore files;
  Batch, Makefiles and CSS add to the C-like one. A line is colored knowing only the state the
  line above ended in (in a block comment, in a string that goes on: Go's raw strings, Python's
  `"""`, template literals, HTML comments, fenced code); a tab keeps each line's state, works
  them out as far down as the screen shows, and again from the first line an edit changed
  (`Buffer.Changed`). A 100,000-line file opens in about 20 ms and goes to its end in about
  40 ms; a key and its frame take a fraction of a millisecond. Each language of the status bar
  has its colors; plain text has none. The colors are the theme's (keywords mauve, strings green,
  numbers and constants peach, types yellow, functions blue, comments overlay1 in italics), and
  VS Code's Dark+ in 256 colors on the i-mux theme.
- **More of VS Code's editing (v0.87, T131.3):**
  - **Replace:** ⇄ at the Find box's left (or Ctrl+H where the terminal tells it from
    Ctrl+Backspace, which most send as the same ^H; Ctrl+R everywhere) opens a second row: the
    replacement (`$1` … and `\n`, `\t` with a regular expression), Enter (or ↪) replaces the
    match gone to and goes on (going to one first), Alt+Enter (or ⇉) replaces them all as one
    step to undo; Tab goes between the rows.
  - **Toggle Line Comment** (Ctrl+/): the selected lines (the cursor's) get the language's line
    comment (`//`, `#`, `--` …) at their least indentation, or lose it when all have it; a
    language with block comments only (CSS, HTML, XML, Markdown) wraps each line (`/* … */`,
    `<!-- … -->`).
  - **Lines:** Alt+↑ / Alt+↓ move the selected lines, Shift+Alt+↑ / ↓ copy them up or down,
    Ctrl+Shift+K deletes them (Ctrl+X without a selection, everywhere); each one step to undo.
  - **Brackets and quotes:** typing `(`, `[` or `{` adds its closer before a blank, the line's
    end or a closer; a quote (the language's: `"` `'`, `` ` `` in JavaScript, Go and shells;
    none in prose) does the same outside a word, a string and a comment; typing a closer or a
    quote where it already is steps over it; Backspace between a pair deletes both; with a
    selection, a bracket or a quote surrounds it.
  - **Word wrap** (Alt+Z, for the editor's tabs until it closes): long lines go on in the rows
    below, broken after a blank where there is one; ↑ ↓, PgUp and PgDn go by rows, the line
    number shows on a line's first row, the mouse clicks rows.
  - **Menus:** a right-click on a tab: Close, Close Others, Close to the Right, Close Saved,
    Close All (each tab with edits asks first, and Cancel leaves every tab open), Copy Path,
    Copy Relative Path, Reveal in Files (the sidebar's Files view, its panel opened, the file
    selected); in the text (Shift+F10 or the menu key at the cursor): Cut, Copy, Paste, Select
    All, Find, Replace, Go to Line, Toggle Line Comment. A box at the pointer: ↑ ↓ and Enter, a
    click, Esc or a click outside closes it.
  - **Changes in the gutter:** a tab of a file git tracks marks the lines that differ from the
    file's staged version (the index, as VS Code's quick diff): a green bar for added lines, a
    blue one for changed lines, a red mark where lines were removed, worked out from the
    tab's text, unsaved edits included (`git cat-file blob :./<name>`, taking no lock, in the
    background when the tab opens and when the pane gets the focus; a line diff in the editor,
    common ends first, Myers' diff up to 500 edits; past 20,000 lines, once typing pauses).
    Untracked and ignored files, links, and files outside a repository have none.
  - **Tabs back after a restart:** the editor keeps its tabs (each file, its line and column,
    the one shown) in the pane's `@imux_editor_files`; snapshots record them with their tab,
    and a restored tab of i-mux opens its editor pane again with those files (those still
    there), the one shown and its line as they were.
- **In a popup:** an editor chosen in Settings (micro, nano, Neovim, Neovim + Copilot, a command
  of one's own) opens in a popup as before (D27). With i-mux's editor, a file opened from a popup
  that has no pane to send it to (a skill's, a job's, an environment's) opens in the same editor
  inside that popup; closing its last tab closes the popup.
- **Systems:** the editor is imux itself drawing in an engine pane, so it runs wherever i-mux
  does, with nothing to install or update but imux (micro's download, which a proxy can stop, is
  not needed). Ctrl with a letter, and the arrows, Home, End, PgUp and PgDn with Shift, Ctrl or
  Alt, reach it in every terminal, Windows' ConPTY included; Ctrl+Shift+Z and Ctrl+Tab only where
  the terminal reports extended keys (the editor asks with `CSI > 4 ; 1 m`: xterm, iTerm2, kitty,
  WezTerm, Ghostty, foot), so each has a key every terminal sends (Ctrl+Y, Ctrl+PgDn). On macOS,
  Alt needs the terminal's Option as Meta, and Cmd+C / Cmd+V stay the terminal's. Reading the
  clipboard starts a process (about half a second with PowerShell, so on Windows and under WSL a
  terminal's own paste is the fast one); writing it starts one in the background; opening a file
  in the pane starts none. A file another program holds open on Windows is written in place;
  paths are compared as `sysx.PathKey` does (no case on Windows); every path goes as an argv.
  Hot exit works on Windows too: Go turns the console's close event into SIGTERM.

#### Open files in the sidebar (v0.90, D142)

```
 ▾ AGENTS                       +
   🟠 Claude · opus      2m  ●
 ▾ OPEN FILES                 💾 ⊠
     main.go  cmd/api           ●
     README.md                  ×
   Editor 2 · Codex
     config.toml  internal
```

- **Where:** the Agents view, under AGENTS: every file open in an editor pane of the project
  (D138), in every tab of i-mux, as VS Code's Open Editors. The section is there while one file
  at least is open; it folds as the others do (`@imux_fold`, `open-files`; folded, the title
  says how many files).
- **Rows:** the file's icon (Files' icons, D35), its name, its folder from the project dimmed
  (from home outside it, as the editor's breadcrumbs), in italics while its tab is a preview; ●
  at the right while it has unsaved edits. The file shown by the editor used last (the window's
  `@imux_editor`, else the first editor) is on the selection's background. With two editor panes
  or more (Open to the Side, a pane moved to another tab, D141) each has a group row, "Editor 1",
  "Editor 2 · Codex" (the tab's name when it is in another tab), in the panes' order: a click
  on it focuses that editor.
- **Clicks:** a click on a row shows the file: the editor pane's tab of i-mux comes into sight
  (its zoom undone), the pane gets the focus and the file's tab is shown as it was (a preview
  stays one, the cursor where it was). On the row under the pointer, × takes ●'s place: it
  closes the file, and the editor asks first when it has edits. A right-click: Close, Close
  Others, Close Saved, Close All (in that file's editor), Copy Path, Copy Relative Path, Reveal
  in Files (the sidebar's Files view with the file selected).
- **Title buttons:** Save All (every open file with edits, in every editor) and Close All
  (every file of every editor), VS Code's icons (💾 and ⊠ with emoji), their labels in the
  title while the pointer is on them (D63).
- **Room:** the section's rows come after the blank rows and the other projects' agents when
  the panel is short: it keeps three rows at least and "+N more…", whose menu lists the rest.
- **Following the editor:** the editor records its tabs on its pane (`@imux_editor_files`: each
  file, its line and column, preview or not, unsaved or not, and the one shown) at once when a
  file opens, closes or moves, the tab shown changes or a file gets or loses its edits, and
  wakes the sidebars of the project (`@imux_sidebar_pid`, the same signal as their other
  wakes); the cursor's place is still recorded once a second, without waking anyone. The
  sidebars read the editor panes with the panes they read anyway (`list-panes -a`), so the list
  costs no call more.
- **Requests to the editor:** a click hands the editor a request as files are handed over
  (`@imux_editor_open`, D138, and the editor's wake), with an operation: show (the file),
  `close`, `close-others`, `close-saved`, `close-all`, `save-all`. The menu's items run `imux
  __editor-op`, which does the same. An editor that has to ask (Save, Don't Save or Cancel; a
  file changed on disk) shows its tab of i-mux and takes the focus, so the question is seen;
  Save All saves the files that can be saved and asks about the first one changed on disk.
- **Systems:** the same on macOS, Linux, WSL and Windows: pane options and the sidebars' wake
  (SIGUSR1; a named event on Windows); a click starts no process, a menu's item starts imux once
  (20–50 ms on Windows), as the explorer's do.

#### Where files open (v0.90, D143)

- **Settings → Editor**, under the editors while i-mux's is chosen: ● **Open files beside the agent**
  (the default) or **Open files in their own tab** (`editor_open = "beside" | "tab"`).
- **Beside the agent:** as D138: an editor pane in the tab the file was opened from.
- **In their own tab:** one tab per project (more when files are dropped on the tab bar, D152),
  named after its file (D153; `@imux_editor_tab` on its window), the sidebar and the editor at
  full width. A file opened from anywhere goes to
  the project's editor, the one used last (the session's `@imux_editor_last`, set when an
  editor gets the focus), else the Editor tab's, else any editor pane of the project, and its
  tab of i-mux is shown (`select-window`, then the pane focused). With no editor pane in the
  project the first file makes the tab: `new-window -a` after the current tab with the editor
  (its pane options in the same call), `@imux_editor_tab`, the opener's `@imux_view` and
  `@imux_collapsed` (Files stays Files), then the sidebar (`split-window -h -b -f -d`, its role
  set at once so the watcher adds no second). Open to the Side splits the project's editor.
- **Its sidebar:** the tab has no agent: its target is the editor pane (so + starts an agent
  beside it, New File and Files open there), "Continue this chat in" is not shown, and the tab
  is named after the file its editor used last shows (`@imux_tab_auto`, D153: the window's
  `@imux_editor` and that pane's `@imux_editor_files`, which the sidebar reads with the panes;
  `#` doubled). It never gets the "No agents" pane; when its editor
  closes with its last file, the tab closes, or as the project's only tab shows "No agents"
  (D138).
- **Moves:** the editor dragged into another tab (D141) stays the project's editor; the tab it
  leaves has only its sidebar and closes (`__pane-moved`).
- **Restart:** snapshots record the tab (`"editor_tab": true` with its editor's files) and a
  restore makes it again in its place, its files as they were (those still there).
- **Systems:** engine windows and options, the same on macOS, Linux, WSL and Windows; the first
  file starts the editor and the tab's sidebar (two processes, once), later files none.

#### Moving files with the mouse (v0.90, D144)

- **Along the tab strip:** a press on a file's tab and a drag left or right move the tab: it takes
  the place of the tab under the pointer once the pointer is where the moved tab would be (so
  tabs of different widths do not swap back and forth); at the strip's ends (‹ ›) the tab moves
  on and the strip scrolls. The release leaves it there; nothing else changes (the tab stays
  the one shown). Ctrl+Shift+PgUp / Ctrl+Shift+PgDn move the shown tab left or right (VS Code's
  Move Editor Left / Right) where the terminal reports them. The order is in the tabs the editor
  records (`@imux_editor_files`): OPEN FILES and a restart follow it.
- **Off the strip, over its editor:** the editor draws where the file would go over its text: the
  half by the nearest edge (within a third of the width or height, as the engine's pane drag) or
  the whole text for its centre. A release on a side splits the editor there with the file (a new
  editor pane, `split-window -h|-v [-b]`), the tab leaving this editor; on the centre or the strip
  nothing moves.
- **Out of its pane:** as soon as a tab is dragged off the strip the editor records the file on
  its pane (`@imux_drag`) and asks the engine to follow the drag (`drag-item -t <pane>
  <command>`, i-mux-core's E21): over its own pane the editor goes on getting the mouse; over
  another pane the engine draws the zone (`pane-drop-style`, D141), never over a sidebar
  (`drag-drop off`). However the drag ends outside the pane (a drop, a release elsewhere, Esc),
  the engine runs `imux __drop --from <pane> --pane #{drop_pane} --side #{drop_side}` (argv
  form, X1), which reads and clears the file and tells the editor the drag is over:
  - **centre of an agent's pane:** the path is typed into the agent as a pasted image's is
    (`ImageText`, `paste-buffer -p`, no Enter) and the agent gets the focus;
  - **centre of a terminal:** the path is typed, in single quotes when a shell would read
    something in it (no `$`, backquote or `!` expanded: `'\''` in a POSIX shell, `''` in
    PowerShell, the shell of panes on Windows);
  - **centre of another editor:** the file opens there (its cursor kept) and leaves the editor it
    came from; when both editors have unsaved edits of it, nothing moves and the status line
    says so;
  - **a side of a pane:** a new editor pane opens on that side with the file, which leaves the
    editor it came from;
  - **another editor's tab strip, a tab of the tab bar or the tab bar outside the tabs:** D152;
  - nothing else (no zone: the sidebar, outside; Esc).
- **From the sidebar:** a file of Files, or a row of OPEN FILES, dragged out of the sidebar is
  carried the same way (the sidebar records it and asks the engine at the first motion away
  from the press); it opens in an editor or is given to an agent as above, and stays where it
  was. So that a drag opens nothing (and, with the Editor tab, D143, switches no tab before
  it can start), these two rows open their file when the button comes up rather than on the
  press ("Clicks at once"); a double click still keeps a preview.
- **Two editors:** each editor pane keeps its own tabs; OPEN FILES groups them ("Editor 1",
  "Editor 2"); a file opened from Files goes to the editor used last (`@imux_editor`, and
  `@imux_editor_last` in the Editor tab's mode, D143). Snapshots record every editor of a tab
  (`editor`, then `editors`), and a restore brings them back side by side, each with its files;
  snapshots also record the panes' order (`order`), and a restore puts the panes back in it
  (`swap-pane`) before it gives the window its layout, so each cell gets its own pane.
- **Unsaved edits move with the file:** the editor it leaves writes them as an editor that is
  gone leaves them (the hot exit's `~/.imux/editor/unsaved/<hash>-0.json`), and the editor it
  goes to gives them back as it opens the file (or at once, when it had the file open without
  edits; with edits of its own, it keeps them and the moved ones wait as a hot exit's); the tab
  it left closes without asking. A move that fails, or edits that cannot be written for it,
  keep the tab and its edits.
- **Systems:** the drag is the engine's beyond the editor's pane, the same on macOS, Linux, WSL
  and Windows (ConPTY reports drags); a drop starts imux once; the moves are engine commands and
  options. A terminal that reports no drags keeps the keys and the menus (Open to the Side, Add
  to Agent).

#### Editors merge back; the tab bar takes drops (D152)

- **Onto another editor's tabs:** a file's tab dragged from one editor and dropped on another
  editor's tab strip moves into that editor, at the place it is dropped: before the tab under the
  pointer, after it when the pointer is on its right half, after the last tab past them; a tab
  that editor had of the file moves there. Its unsaved edits go with it as D144's do, and the
  editor it left closes with its last file: two editors become one again. A file of Files or a
  row of OPEN FILES dropped there opens at that place. Dropped on the rest of the other editor,
  D144 holds: its centre moves the file in (after the tab shown), a side splits.
- **Onto a tab of the tab bar:** the file opens in that tab: in its editor (the one used last), or
  in a new editor beside its agent as the first file of a tab makes one (D138); that tab comes up
  with the editor focused. From an editor the file moves there (the tab it had closes, its edits
  go with it); from the sidebar it only opens. The tab the drag began in is no place.
- **Onto the tab bar outside the tabs** (its blank part, the +, Exit): the file opens in a new tab
  at the end of the bar, an editor at full width beside a sidebar (as wide as the one of the tab
  the drag began in; none when that tab has none, and hidden when it was hidden there,
  `@imux_sidebar_off`, so the watcher does not bring one), the drag's view and panel kept (Files
  stays Files). The tab is an Editor tab (`@imux_editor_tab`, D143) from then on: named after its file
  (D153), restored with its files, closed with its last file. From an editor the file moves.
- **A pane onto the tab bar:** a pane dragged by its label (D141) onto a tab still joins that tab;
  dropped outside the tabs, the engine moves it into a new window at the end of the bar, current
  and focused, and fires `pane-moved`. `imux __pane-moved <old window> <pane>` then gives the new
  tab its sidebar when it has none (a pane that came from another window and is alone in its
  own: a pane moved within a window whose sidebar was hidden gets none), makes it an Editor tab
  when the pane is an editor, and closes the tab left with only its sidebar (as before). The
  sidebars redraw; the tab is named after its pane as every tab is. A pane alone in its tab
  shows no zone there: it is a tab already.
- **The engine's part** (i-mux-core's E23, C12.9–C12.11):
  - editors set the engine's pane option `pane-drop-header 1` as they start (`set -pq`: an older
    engine ignores it): a drop (a file's, or a pane's, which swaps) on a pane's first `N` lines
    goes to its centre, and the zone drawn is those lines, so the strip lights up rather than the
    editor's top half;
  - drag-item's command gets `#{drop_x}` and `#{drop_y}` (the cell of the release in the pane
    dropped on, from 0; empty with none), and on the status line `#{drop_side}` `window` (with
    `#{drop_pane}` the window's active pane and `#{drop_window}` the window) or `new` (no pane):
    `imux __drop --from --pane --side --x --y --window --client`;
  - the zones over the status line: the tab, or the blank cells between the tabs and the bar's
    ends, never under the sidebar (D147); a pane on the bar outside the tabs is moved by the
    engine itself (no `break-pane` command needed).
- **How a moved file goes:** `__drop` tells the editor the drag ended (`OpDrop` with the target,
  the side, and the column on the target's strip, `at`); the editor writes the file's edits for
  the next editor (D144) and then: `centre` sends the file to the target editor with `at`
  (`@imux_editor_open`); `window` opens it in the target tab (`editpane.Open` from that tab's
  pane, then `select-window`); `new` makes the tab (`new-window -a -t =<session>:{end}`, the
  editor's pane options, the window's `@imux_editor_tab`, then the sidebar), as `__drop` does
  itself for a file of the sidebar. The editor then closes the file's tab.
- **Systems:** the zones, the follow and the moves are the engine's, alike on macOS, Linux, WSL
  and Windows (ConPTY reports drags); a drop starts imux once (20–50 ms on Windows), a pane
  moved into a new tab once more for its sidebar; nothing starts while dragging. An engine
  without E23 keeps D144's behaviour: the strip is the editor's top part, the bar no place.

#### Closing the side panel (v0.21)

- A click on the active view's icon closes the panel, as in the editor: the sidebar pane narrows
  to the rail's item (6 columns; the pane border is the line) and the agent pane gets the room.
  A click on any view's icon opens it again with that view, at the sidebar width. The view keys
  (`1`, `2`, `4`) do the same.
- Kept per tab in the window option `@imux_collapsed` (`1` when closed), like `@imux_view`; the
  sidebar keeps the narrow width while closed (window resizes, a bigger client) and a restarted
  sidebar reads it back. Search, Limits and Help work while closed.

#### Sidebars come back (v0.36.1)

- **Why:** on 2026-11-09 a development build was copied over `~/.local/bin/imux` in place while
  imux ran. macOS ties a running program to its file's code signature: every imux process (the
  sidebars, the watcher) was killed (`SIGKILL (Code Signature Invalid)`), and so was every imux
  started from that file until it was replaced. The sidebars' panes closed and nothing brought
  them back. `imux update` and install.sh were never affected: they copy to a new file and `mv`
  it over the old one (a new file, a new signature).
- **Off is remembered:** `imux sidebar off` (prefix b) sets the window option `@imux_sidebar_off`;
  `on` clears it.
- **The watcher brings them back:** every 10 s it lists the windows that have no sidebar, are not
  turned off, while `[workspace] sidebar` is on. A window missing one in two checks in a row (so a new
  tab, whose sidebar comes a moment later, is never doubled) gets it back (`imux sidebar on`).
- **The sidebars bring the watcher back** (D86): each one checks its lock every 15 s
  (`IMUX_WATCH_CHECK`) and at startup, and starts it when it finds it gone — a watcher that died
  with the server living on is back within seconds even when the client never re-attaches.
- **A broken config** (v0.56, D66): the watcher restarts when `config.toml` changes, but only once
  the new one loads; one saved with an error is logged to `watch.log` and the watcher goes on
  with the config it has, until the file is saved again.
- **Installing a build:** `make install-local` builds and replaces `~/.local/bin/imux` the safe
  way (a new file, then `mv`); never `cp` or `go build -o` onto a running binary (CONTRIBUTING,
  AGENTS.md).

#### Buttons (v0.22)

- Every button in the sidebar draws an icon of the rail's theme with a space on each side, so it
  takes at least 3 columns to see and to hit. Before, they were 1-column signs (⟳ ↶ ⇅ ↓ ↑ + −) in
  2-column cells: too small for either.
- `nerd`: the editor's codicons: add U+EA60 (stage, new project / agent), remove U+EB3B
  (unstage), discard U+EAE2, refresh U+EB37, arrow down / up U+EA9A / U+EAA1 (pull / push), sync
  U+EA77, check U+EAB2 (Commit), git branch U+E725, chevron down / right U+EAB4 / U+EAB6 (sections
  and folders), edit U+EA73 (Rename), history U+EA82 (History), search U+EA6D (the explorer's).
  v0.53 (D63), the explorer's title: new-file U+EA7F, new-folder U+EA80, collapse-all U+EAC5.
- `emoji`: ➕ ➖ ⏪ 🔄 ⏬ ⏫ 🔃 ✅ 🌿 📝 📜 🔍, which every font draws at full size (2 columns; the width
  table counts these BMP emoji as wide); folds keep ▾ ▸. The explorer's title (D63): 📝 New
  File…, 📁 New Folder…, 🔄 Refresh, ⊟ Collapse Folders (the search popup's sign), ⋯.
- The tab bar's × takes 3 columns (" × "), like its +.

#### Pinned conversations (v0.24)

- In History (the session picker) a conversation's menu has **Pin to the top** / **Unpin** (key
  `t`); after it the list opens again.
- The list itself ends with **📌 Pin or unpin…** (key `p`, v0.26): the same conversations, each
  marked 📌 when pinned; choosing one pins or unpins it and the list opens again. (In v0.24 the
  pin was only in the second menu, and users did not find it.)
- Rows line up: the agent's name is padded to the longest one (Antigravity), and a preview drops
  the `<pasted_content …>` tags some agents wrap pasted text in.
- Pins are kept in `state.json` (`pinned`: `agent:id`, the newest pin first). The picker lists the
  folder's pinned conversations first, marked 📌, each looked up by its id (so an old one shows
  even when it is not among the 50 newest), then the others, newest first. Unpinned rows get the
  same indent, so the columns line up.
- i-mux never deletes conversations; a pinned one the agent deleted itself (Claude Code's
  `cleanupPeriodDays`) is simply not shown.

#### Settings (v0.25; menus v0.46, D50)

```
 i-mux · Settings                          Icons
 Editor: micro                    e        ● Auto        1
 Notifications: On                n          Nerd Font   2
 Icons: Auto                      i   →      Emoji       3
 After a handoff the new agent: … w
 When an agent hits its limit: …  l
 ──────────────
 Open the config file…            o
```

- **⚙ Settings** on the rail (bottom, above Help; codicon settings-gear U+EB51, emoji 🔧) and
  `imux settings` open the menu; each row shows the current value.
- **A row opens a menu of its values** (v0.46, D50): `●` marks the current one; choosing one
  changes `~/.imux/config.toml` (written from the commented default when missing; only that
  key's line changes, comments stay) and opens Settings again. Rows: Editor, Notifications
  (On / Off), Notification sound, Paste images with Ctrl+V, Icons (Auto / Nerd Font / Emoji),
  After a handoff the new agent (waits for you / continues at once), When an agent hits its limit
  (ask me / switch on its own / do nothing), Auto-approve (Off / On ⚠: i-mux answers the agents'
  permission prompts itself, its words `approve_words` in config.toml, D112 and D113). (Commit
  messages by, v0.23 to v0.54, went with ✨,
  D65.)
  The values have keys 1, 2, 3…; `imux __settings menu <row>` opens one.
- **Editor:** **i-mux** (`editor = ""`, the default since v0.87: i-mux's own editor in a pane,
  D138), **micro** (got first when missing: `imux editor use micro` in a popup, D45), **nano**,
  **Neovim** (`editor = "nvim"`; when missing a popup says how to install it and offers `sudo
  apt-get install neovim` or `brew install neovim`), **Neovim + Copilot** (AI completion, D30:
  `imux __completion setup` in a popup; then **Sign in to GitHub Copilot…** is a row). Choosing
  any other turns AI completion off. Until v0.87 the first row was **Auto** (micro, `$VISUAL`,
  `$EDITOR`, nano).
- It applies at once: commands read the config each time; sidebars and the watcher reload it
  when its modification time changes.

#### Themes (v0.58, D68; review v0.58.1, D69)

- **Palette:** `internal/theme` holds 19 built-in palettes of 19 named colors each (the names of
  D68): `i-mux` (the default: i-mux's own 256 colors from before themes, D69), `catppuccin`
  (Mocha) and `catppuccin-latte`, `tokyo-night` and
  `tokyo-night-day`, `gruvbox` and `gruvbox-light`, `one-dark` and `one-light`, `solarized` and
  `solarized-light`, `kanagawa` and `kanagawa-lotus`, `rose-pine` and `rose-pine-dawn`, and
  `dracula`, `nord`, `vesper` and `terminal`. Names are matched lowercased with spaces and `_` as
  `-`, with aliases (`catppuccin-mocha`, `latte`, `light`, `tokyonight`, `gruvbox-dark`,
  `onedark`, `rosepine`, `dawn`, `classic`, …); an unknown one is warned about and `i-mux` (or
  `catppuccin-latte` for `light_name`) used. Each palette uses its scheme's published colors.
  `terminal` uses ANSI colors (blue, green, and bright black for what is quieter: it reads on
  light and dark terminals), so it follows the terminal's own palette. `i-mux` is the look from
  before themes, exactly (the sidebar's every color, the tab bar's grays), and leaves the engine's own
  borders, messages, popups and menus (their styles are unset); its light sibling, for
  `auto_switch`, is `catppuccin-latte`.
- **Legible everywhere (D69):** a built-in 24-bit theme is adjusted where it must be, after it
  is read: the selection (1.3:1), fields (1.12:1), borders (1.3:1) and the current row (1.08:1)
  are moved away from `panel_bg`; then text gets 4.5:1 (WCAG AA) on the panel, the selection,
  the current row, the row under the pointer and the fields, secondary text 3:1, hints 2.2:1,
  the accent 3:1 and the state colors 2.6:1, each moved toward black on a light panel or white
  on a dark one only as far as it takes. Tints (a search match, the diff's red and green lines)
  are made weaker until the text and marks on them keep their contrast. A unit test checks
  every theme; a user's `[theme.custom]` colors are not changed.
- **The theme's background:** a pane i-mux draws (the sidebar, the "No agents" pane) is on the
  theme's `sidebar_bg`, or its `panel_bg` when that is `reset`, with its `text` as the default
  color: every row starts with them and every reset in it comes back to them, so its text reads
  whatever the terminal's background is (a dark theme's light text on a light terminal was
  white on white). The pane paints them itself rather than with an engine `window-style`: the engine
  answers a pane's OSC 11 question with the pane's style when it has one, which would hide the
  terminal's light or dark. `i-mux` and `terminal` stay on the terminal's colors. The tab bar
  is on `panel_bg` too.
- **The whole window (v0.58.2, D70):** with a theme on its own colors every pane is on its
  `panel_bg` and `text` (the engine's `window-style` and `window-active-style`), the agents' and
  terminals' too, and their programs get the theme's 16 colors (`pane-colours`, version 3.3+):
  black `surface1`, red, green, yellow, blue, magenta `mauve`, cyan `teal` in both intensities,
  white `subtext0` (so a program's white reads on a light theme), bright black `overlay0`,
  bright white `text`. The borders are drawn on `panel_bg`. What a program draws in its own
  24-bit colors stays as it draws it (an agent's own theme: Claude Code's `/theme`). `i-mux`
  and `terminal` unset these, so the panes are the terminal's again.
- **The terminal's background (v0.62.3, D77):** with a theme on its own colors whose `panel_bg`
  is a 24-bit color, and `auto_switch` off, the terminal's own background is `panel_bg` while a
  client shows i-mux: its padding and the strip beside the last whole cells are no longer the
  terminal's color. `terminal-overrides[90]` makes the engine's focus-event strings carry it: `Enfcs`
  (sent when a client starts, with `focus-events` on) ends with OSC 11
  (`\E]11;rgb:27/2c/36\007`), and `Dsfcs` (sent when a client detaches, is suspended or the
  server ends) starts with OSC 111, which gives the terminal its own background back; for the
  other themes the item holds only the `Dsfcs` part. A theme change (Settings, a light or dark
  switch) and a reloaded engine.conf write OSC 11, or OSC 111, to each attached client's terminal
  (`#{client_tty}`; not control-mode clients) at once, before the engine redraws, and `imux quit`
  writes OSC 111 to them before the server ends (for clients that attached before the item).
- **Config:** `[theme] name`, `auto_switch` (false), `light_name`, `dark_name`;
  `[theme.custom]` sets any of the 19 colors, `[theme.custom.light]` / `[theme.custom.dark]` only
  in that mode; the order is the theme, then `custom`, then the mode's. The mode is the
  terminal's light or dark when `auto_switch` is on (dark when not known), else the theme's own
  kind: a dark theme keeps its dark colors on a light terminal. A color is `#rgb`,
  `#rrggbb`, `rgb(r,g,b)`, an ANSI name (`black`, `red`, …, `gray`, `darkgray`, `lightred`, …)
  or `reset` / `default` / `none` / `transparent`; anything else is a config error at its line.
- **Light or dark:** with `auto_switch`, the theme is `light_name` on a light terminal and
  `dark_name` otherwise (an unknown background is dark). The global option `@imux_appearance`
  holds what is known: version 3.6+ runs the `client-light-theme` / `client-dark-theme` hooks when
  the terminal changes (DEC mode 2031, or the engine's guess from the background), which run
  `imux __theme appearance light|dark`; and, while the panes are on the terminal's colors
  (`i-mux`, `terminal`), a sidebar asks the terminal's background with OSC 11 when it starts
  and on each safety refresh (version 3.4+ answers it with the client's color), light when its
  Rec. 601 luma (299 R + 587 G + 114 B) is at least half. With panes on a theme's colors the engine
  answers OSC 11 with the theme's own background, so the sidebar does not ask: following the
  terminal live takes version 3.6+ (D70). A change sets the option, sets the engine's styles again and
  redraws the sidebars.
- **Where the colors go:** text `text`, titles bold `text`, secondary text `subtext0`, hints
  `overlay0`, the selected row `selection_bg`, the current agent's row `active_row_bg`,
  buttons, links, the focus mark and typed matches `accent`, states `green` / `yellow` / `red`
  / `blue`, agents' marks `peach` / `blue` / `mauve` / `teal` / `text`, scroll bars `surface0`
  and `overlay0`, the commit box `surface0` (`surface1` with the cursor), the diff's lines
  `red` / `green` over a blend of them with `panel_bg` (256-color reds and greens with
  `terminal`), its fillers `surface_dim`, the item under the pointer halfway from the current
  row's background to the selection's (`surface1` on 256 or ANSI colors). The engine: the tab bar on
  `tabs_bg`, a shade darker than `panel_bg` (`subtext0`, the open tab bold `text` on the panes'
  color, `tab_bg`, D91), the tab states, borders (`surface1`, the active one `accent`), messages
  and the copy mode (`surface0`, `selection_bg`), menus (3.4+) and popups (3.3+) on `panel_bg`.
  The tab bar and agent bar read `@imux_c_<color>` options, so a change needs no new config.
  File icons keep their own colors (VS Code's).
- **Colors on the wire:** 24-bit (`38;2;r;g;b`); `terminal`'s ANSI colors as 16-color codes.
- **Settings:** **Theme: i-mux** opens the list of themes (● on the current; choosing
  one sets `theme.name` and turns `auto_switch` off, as manual selection does), and **Follow the
  terminal's light/dark: Off** turns `auto_switch` on or off. It applies at once: popups read the
  config when they start, sidebars when it changes, and the watcher regenerates the engine's config.

#### Agent hooks (v0.59, D71)

- **Launch:** with `[hooks] enabled` (the default), Claude Code's `--settings` file
  (`~/.imux/claude-settings.json`, which also holds the status line) has hooks for
  `SessionStart`, `UserPromptSubmit`, `Notification`, `Stop` and `SessionEnd`, each the command
  `'<imux>' __hook claude`; Codex gets `-c notify=["<imux>","__hook","codex"]` unless its own
  `config.toml` (in `$CODEX_HOME`, else `~/.codex`) has a `notify`. Nothing is written into the
  agents' own settings; a new or resumed run picks the setting up. No hook on every tool call:
  each one makes the agent wait for it.
- **`imux __hook <agent>`** reads Claude's event (JSON on stdin) or Codex's (the last
  argument), finds its pane by `IMUX_PANE` (only i-mux's runs have it; the pane's `@imux_agent`
  must be that agent), writes `@imux_hook` and `@imux_hook_at` (unix ms) and prints nothing (a
  hook's output can reach the agent). `UserPromptSubmit` is working; `Notification` asking for a
  permission or an answer (`permission_prompt`, `elicitation_dialog`, or a message about
  permission) is blocked; `Stop`, `SessionStart`, `SessionEnd` and Claude's 60-second
  `idle_prompt` are idle; Codex's `agent-turn-complete` is idle. It always exits 0.
- **Sessions:** on `SessionStart` and `UserPromptSubmit` Claude's `session_id` and
  `transcript_path` become the pane's current trail entry's id and file (unless a switch holds
  the pane): after `/clear` or a fork, a handoff takes the conversation Claude writes now.
- **The watcher** reads `@imux_hook` with each pane (a hook older than the run is ignored) and
  lets it decide: blocked is "Needs you" at once; idle ends the work at once (Done) — unless the
  screen shows the agent's busy line (D55), which wins in both cases (a permission granted, a
  new turn Codex does not report); working counts while the busy line shows or for 3 s after
  the hook, so a turn the user interrupted (Claude runs no hook then) ends as before. Panes
  without hooks, and all other agents, are read from the screen as before (D38, D55).
- **Settings:** **Agent states from hooks: On** turns `hooks.enabled` off or on.

#### Worktrees for agents (v0.60, D72)

- **New:** a new agent's place menu (`PlaceMenu`: right, left, down, up, a new tab) ends with
  **🌿 In a new worktree…** (`w`). It asks a branch name (`command-prompt`; the pane, client
  and agent go through global options, as a prompt's template turns `%1` into the answer) and
  runs `imux worktree new --from-option`: `gitops.WorktreePath` of the repository's main
  worktree (`<project>.worktrees/<branch>`, made with a new branch from HEAD, or checking the
  branch out when it exists), then `w.Start` of that agent there, shown on the client. The
  CLI is `imux worktree new <branch> [agent]`, from a pane of the project.
- **In PROJECTS:** a project whose folder is a linked worktree (its `git rev-parse
  --git-common-dir` is not its own `.git`; asked once per folder and kept) shows right under
  its repository's project when that is open, indented with 🌿 and its branch; one whose
  repository is not open stays where it was.
- **Its menu** (right-click, or a click on the current one) adds, after Go and Close: **Diff
  against <base>** (a popup: `git diff --stat --patch <base>...<branch>` in the pager, the base
  being the main worktree's current branch), **Merge into <base>…** (asked first; refused while
  the worktree has uncommitted changes, which would stay behind; `git merge --no-edit <branch>`
  in the main worktree, whose conflicts are resolved there, in its Git view) and **Remove
  worktree…** (asked first; `git worktree remove`, asked again with `--force` when it has
  changes; its project closes; the branch stays). The CLI is `imux worktree diff|merge|remove
  [--session S]`.

#### Machines (v0.61, D73)

- **A machine** is a name (`[a-z0-9][a-z0-9-]{0,31}`) and an SSH destination (`user@host`, a
  `~/.ssh/config` host, or `ssh://user@host:port`), in `~/.imux/machines.json` (0600). Added
  with **+** in the Remote view's title (D74) or `imux machine add [<name>] <destination>`,
  which first connects in a popup or the terminal so that the user sees and answers SSH's own
  questions (an unknown host's key, a password), checks the machine's i-mux (and offers to
  install it there with the release's installer), then saves it. `imux machine ls`, `rm`,
  `reconnect`.
- **SSH:** the user's `ssh` (`$IMUX_SSH` in tests) with: `BatchMode=yes` in the background (it
  never waits for an answer), a master connection per machine (`ControlMaster=auto`,
  `ControlPath=~/.imux/ssh/%C`, a 0700 folder, `ControlPersist=10m`) so that each question
  rides on the open connection, `ConnectTimeout=10`, `ServerAliveInterval=15`,
  `ServerAliveCountMax=3`, and `ForwardAgent=no`, `ForwardX11=no`, `ClearAllForwardings=yes`,
  `PermitLocalCommand=no`: nothing of this computer reaches the machine. Host keys are checked
  as the user's configuration says; i-mux never sets `StrictHostKeyChecking`. The destination
  comes after `--`, and one that starts with `-` or holds a character outside the allowed
  ones is refused, so it can never be read as an option. On native Windows (D97) there is no
  master connection (Windows' OpenSSH cannot share one): each question connects on its own,
  so the machine needs SSH key sign-in, and adding it says so when only a password worked.
- **What runs there** is i-mux only, as a fixed command: `exec sh -c '<find imux>' imux
  <words>`, which tries `imux` on the PATH, `~/.local/bin`, `/opt/homebrew/bin` and
  `/usr/local/bin`. Its words are constants or values checked first (a session name
  `[A-Za-z0-9_.-]{1,64}`, a pane `%N`) or quoted for the shell (a folder).
  `imux __remote-state` prints the machine's projects (session, name, folder, branch) and their
  agent panes (id, agent, name, state, since) as JSON; `imux __remote-attach <session>
  [<pane>]` attaches a terminal to that session (the pane selected).
- **Untrusted:** what a machine sends is read with limits (1 MB, 15 s, 200 projects, 50 panes
  each), ids that do not match their pattern are dropped, agents not known are shown as a
  plain terminal, and every text loses its control characters (no escape sequence reaches the
  terminal) and is cut to 80 characters; a text put into an engine command or format is quoted
  and its `#` doubled.
- **The watcher** asks each machine every 3 s (each one on its own, so a slow one stalls no
  other) and writes `~/.imux/machines/<name>.json` (0600): its state (`ok`, `connecting`,
  `offline` with SSH's last line, or `auth` when only an interactive sign-in would do) and its
  projects. A change redraws the sidebars; an agent that turns to Needs you, or stops after
  working, is notified here as a local one is ("sunucu · api: Claude needs you").
- **The Remote view** (v0.62, D74; the rail's 💻 **Remote**, after Git; key `5`, Jobs is `6`)
  is a tree as VS Code's Remote Explorer: the title `REMOTE` with **+** (add a machine: a popup
  asks the destination, then connects as above); each machine a row `▾ 💻 sunucu` with its state
  on the right (● connected, ○ connecting…, ✕ offline / needs sign-in / no i-mux there); under
  it its projects (`📁 api` and the branch), under each its agents (as in AGENTS: name and
  state). A click on a machine folds or unfolds it (kept in `@imux_fold` as `machine:<name>`); a
  right-click opens its menu: Open a project there… (a folder there, opened with `imux open
  -d`), A terminal there, Reconnect, Remove…. A click on a project or an agent opens it here.
  While a machine is not connected its rows are dimmed as they were last. With no machine the
  view says what it is for and offers **Add a machine…**. The rail's icon counts the machines'
  agents that work, and its label turns yellow while one needs you. Machines are not listed in
  the Agents view, and Settings has no row for them.
- **Opening one** (`imux machine open <name> --session S [--remote-pane P]`) makes a tab (or goes to
  the one there is) named `💻 sunucu · api`, whose pane (`@imux_remote`) runs
  `imux __remote-view`: `ssh -t` to `imux __remote-attach`, the machine's i-mux in it, with its
  own sidebar and tabs. The keys i-mux binds without the prefix (the pane menu, Go to File,
  pasting an image) go on to it in that pane; the prefix is this computer's, so the machine's
  takes it twice (the engine's way for one inside another). When the connection drops the pane says
  so and connects again every few seconds; detaching ends it.

#### Environments (D84)

An environment is a named set of variables that a pane's programs run with: an API key, another
endpoint for an agent CLI, a proxy. The user saves it once and applies it to a pane with a click.

- **Files:** `~/.imux/env/` (0700) holds one `<name>.env` (0600) per environment; a name is
  `[a-z0-9][a-z0-9_-]{0,31}`. A line is `KEY=VALUE`, optionally after `export `; blank lines and
  lines starting with `#` are skipped. A value in single quotes is taken as it is; in double
  quotes, `\"` and `\\` are unescaped; there is no `$` expansion. A key is
  `[A-Za-z_][A-Za-z0-9_]*`. `PATH`, `HOME`, `SHELL`, `PWD`, `TMUX`, `TMUX_PANE` and `IMUX_*`
  are i-mux's or the shell's own and are not taken from an environment. A line that is not
  understood is skipped and reported (the view's row shows ⚠, the menu says which lines).
- **The Env view** (the rail's 🔑 **Env**, after Jobs; key `7`): the title `ENV` with **+**; under
  it the pane a click applies to, its agent's icon and its name as Agents shows them
  (`Applies to: ✻ claude`, D186); a row per environment, `🔑 glm`, with its number of variables on
  the right, or `● in use` (and the name in bold) for the target pane's. Values are never shown.
  With none, the view says what an environment is for and offers **+ New environment…**.
  - **+** opens the **New environment** dialog in a popup in the middle of the client
    (`imux env dialog`; 78×22 at most, within the client), as New skill's (D32): a **Name** box,
    and under it the name what is typed makes, `→ ~/.imux/env/glm.env`: lowercase, accented
    letters without their accents (`ç ğ ı ö ş ü`), `_` kept, anything else a `-`, at most 32; or
    ⚠ when an environment has that name. **Enter** writes the file with the template (as
    `imux env new <name>`) and opens it in the editor (micro, as the explorer's Edit) in the same
    popup, on the line under the template; quitting the editor closes the popup, and the view
    lists the new one. **Esc** closes the dialog. `imux env new` with no name, in a terminal,
    shows the same dialog there.
  - **The template** is commented lines: what an environment is (any program's variables: a
    shell takes them at once, any agent restarts with them), the format, then examples: a token
    for a CLI, a proxy, and Claude Code on another Anthropic-compatible endpoint (Z.ai's GLM
    Coding Plan, OpenRouter).
  - **A click** applies the environment to the target pane (below). On the target pane's own
    environment, a click opens its menu instead.
  - **A right-click** opens its menu: **Apply to this pane** (on this pane's own: **Apply again**,
    which loads its changes, and **Remove from this pane**), **New agent with it…** (D101, below),
    **Edit**, **Delete…** (asks first).
- **Applying it to a pane** (`imux env apply <name> --pane P`) depends on what runs there:
  - **An agent:** a menu asks first: "Restart Claude with glm? The conversation continues." While
    the agent works (D71's `working`), it says that its current turn stops. On yes, `@imux_env` is
    set and the agent restarts as a switch to itself would (§9.5): its current session resumes
    natively, with the full handoff as the fallback for a resume that fails fast; an agent with no
    conversation yet starts fresh. The message says "Claude restarted with glm".
  - **A shell at its prompt** (`pane_current_command` is `bash`, `zsh`, `fish`, `sh`, `dash`,
    `ksh`, `mksh` or the default shell's name): no question. i-mux writes
    `~/.imux/env/.apply-<random>` (0600): `export KEY='value'` lines (fish: `set -gx KEY 'value'`),
    `unset` (fish: `set -e`) for the variables of the pane's previous environment that the new one
    does not set, and a last line that deletes the file. Then it sends `C-u` (an unfinished line
    is cleared) and ` . <file>` (fish: ` source <file>`) with Enter. The leading space keeps it out
    of the history where the shell skips such lines; only the file's path is typed, never a value.
  - **On Windows (D85),** PowerShell (`pwsh`, `powershell`) and cmd.exe at their prompt are
    shells too, and `Escape` clears an unfinished line instead of `C-u`:
    - for PowerShell the apply file sets `$env:KEY = 'value'` (`''` for a `'`), removes the
      variables left behind and itself, and i-mux types
      ` . ([scriptblock]::Create([IO.File]::ReadAllText('<file>')))`. A script block runs
      whatever the execution policy, which stops `.ps1` files on Windows PowerShell;
    - for cmd.exe (`.apply-<random>.cmd`) it has `set "KEY=value"` (`%` doubled), `set "KEY="`
      and `(goto) 2>nul & del "%~f0"`, typed as ` call "<file>"`. A value with a line break
      cannot be set there and is reported;
    - keys are told apart without case, as Windows does, and `USERPROFILE`, `APPDATA`,
      `LOCALAPPDATA`, `SystemRoot`, `ComSpec`, `TEMP` and `TMP` are Windows' own, not taken
      from an environment.
  - **The "No agents" pane:** only `@imux_env` is set; the agent started there gets it.
  - **Anything else** (an editor, a server, a dead pane): nothing is applied, and the message says
    to close that program first, since i-mux types into a shell at its prompt only.
- **Remove from this pane** (`imux env clear --pane P`) does the same with no environment: the
  agent restarts without it (asked first), the shell gets `unset` lines.
- **What i-mux starts in the pane later** gets the pane's environment: `Launch.Env` adds its
  variables to the launch spec (`respawn` takes the pane's `@imux_env`), so a switch, a return,
  a fallback and an agent started in the "No agents" pane have them. The shell an agent exits to
  (§9.5) starts through `imux __exec` with them. A workspace snapshot (D24) keeps the name and
  a restored pane gets it back. A new pane split from it does not inherit it: each pane chooses
  (a new agent's menus offer the environments, below).
- **Starting a new agent with one** (D101): the menus that start a new agent or terminal list
  the environments after their choices, in the Env view's order: the place menu of Agents' **+**
  (`__menu --place <agent>`), the split menus (`__menu --split h|v [--before]`: `prefix v`,
  `prefix -`, Ctrl+Alt+arrows, and Agents' **+** over a "No agents" pane) and New tab's
  (`__menu --tab`, `prefix c`). The New agent menu (the first step of Agents' **+**) lists none:
  its place menu does.

  ```
  Claude: open where?             Claude · 🔑 glm: open where?
   →  Right                  r     →  Right                  r
   ←  Left                   l     …
   ↓  Down                   d
   ↑  Up                     u
   ───────────────────────────
   +  New tab                t
   ───────────────────────────
   🌿 In a new worktree…     w     🌿 In a new worktree…     w
   ───────────────────────────     ───────────────────────────
   🔑 With glm…              1     🔑 Without glm…           0
   🔑 With proxy…            2     🔑 With proxy…            2
  ```

  - **🔑 With <name>…** (`1`–`9`; any after the ninth have no key) opens the same menu with
    `--env <name>`: its title names the environment (`Claude · 🔑 glm: open where?`, `🔑 glm ·
    Split right: new pane with…`) and every choice in it passes `--env <name>` on (`imux
    split|tab <agent|shell> … --env <name>`; the worktree prompt's `imux worktree new
    --from-option --env <name>`: a name has no `%`, so it can be in the prompt's template).
    **🔑 Without <name>…** (`0`) opens it without; the other environments stay listed, each with
    its key. With no environments the menus are as before.
  - **From the Env view:** an environment's menu has **New agent with it…** (`n`): the New agent
    menu with `--env <name>` (titled `🔑 glm · New agent with:`, without Web page…), then the
    place menu for it.
  - **The new pane:** `Launch.Env` is the name, so the launch spec has the variables and
    `@imux_env` is set in the exec that creates the pane, as for an environment applied later
    (the border, `● this pane`, a switch, return or restart keep it); the agent starts once. A
    terminal (`split|tab shell --env`) starts the login shell through `imux __exec` with a 0600
    spec (`shellCmd`, as the shell an agent exits to; on Windows the engine's shell, §9.2a), and
    is a shell at its prompt for Apply and Remove (started by i-mux). In the "No agents" pane
    `@imux_env` is set first, then the agent (or shell) starts in its place. A new worktree's
    project starts its agent with it; when the project is already open nothing starts, as before.
  - **A new session's options name its pane** (`-t =<session>:`, T106.4): a split or a window
    made without `-d` is the current pane for the options that follow it in the exec, but
    `new-session -d` is not, so from a command typed in a pane (`imux worktree new`, `imux open`,
    a restore: `TMUX_PANE` set) options with no target went to the active pane of that window.
    Menus run their commands without `TMUX_PANE` and were not affected.
  - **A name with no file** (deleted after the menu opened, or mistyped): nothing starts, and the
    message (the CLI's error) says that no environment has that name. A name that cannot be one
    is a usage error, as for `imux env`.
- **Editing** an environment changes what is applied next, not the programs that run with it
  (**Apply again** loads it). A pane started with a command (`sh -c '…'`) is busy even when the engine
  names the shell that runs it: a shell pane is one started as a shell (`pane_start_command`
  empty or a shell) or by i-mux. **Deleting** one unsets `@imux_env` from the panes that have it; their
  programs keep what they got until they restart.
- **The pane's border** shows it after the label: `Claude · 🔑 glm`.
- **Privacy:** values are never shown in the view, menus, `imux env ls`, messages, logs,
  handoffs or snapshots. They reach programs only through 0600 files (the launch spec, the apply
  file), never on an engine or shell command line, where `ps` would show them.

#### AI completion in the editor (v0.25, D30)

- `[completion] enabled = false` (default). When on, a file opened for editing (explorer, search,
  Edit…) opens in Neovim with `NVIM_APPNAME=imux-nvim`; when off, the configured editor as before.
- The profile `~/.config/imux-nvim/init.lua` is written by i-mux: mouse, line numbers, starts in
  insert mode, Ctrl+S saves, Ctrl+Q quits, Tab accepts a suggestion (copilot.vim's own key), the
  status line names these keys, and `g:copilot_node_command` is the Node.js i-mux found (PATH,
  then `~/.nvm/versions/node/*`, then Homebrew). Neovim is `$IMUX_NVIM` when set (one outside the
  PATH; the e2e tests' fake), else the PATH, else Homebrew's. copilot.vim lives in
  `~/.local/share/imux-nvim/site/pack/imux/start/copilot.vim`.
- **Setup** (`imux __completion setup`, a popup, when Settings turns it on): Neovim (offers
  `brew install neovim` when Homebrew is there, else names the package command), Node.js (the
  version copilot.vim asks for), `git clone --depth 1 https://github.com/github/copilot.vim` (or
  `git pull`), the profile; then it offers the one-time sign-in (`nvim +"Copilot setup"`: a
  GitHub device code in the browser). Only a finished setup turns `enabled` on. Verified on
  macOS with Neovim 0.12.6, Node.js 22 and copilot.vim 1.59.0: the Copilot language server
  (1.566.0) starts in the profile and asks for the sign-in.
- Settings shows "Sign in to GitHub Copilot…" while it is on. Turning it off keeps the profile.

#### Icons, Settings on the rail, updates (v0.27)

- **Icons `auto`** picks the editor's icons only when the terminal draws them: Ghostty, WezTerm
  and kitty bring the symbols; Terminal.app and iTerm2 when their default profile's font is a
  Nerd Font (its name has "Nerd", or "NF" / "NFM" / "NFP" as a word); VS Code's terminal when
  `terminal.integrated.fontFamily` names one. Else emoji. The terminal is `TERM_PROGRAM` of the
  shell that ran `imux` (Windows Terminal: `WT_SESSION`), kept in the global option
  `@imux_terminal`. Before, a Nerd Font file anywhere in the font folders was enough, and a
  terminal using another font drew "?" boxes. Under WSL (v0.38) the terminal runs on Windows:
  `vscode` reads the Windows user's VS Code settings too, `WindowsTerminal` reads Windows
  Terminal's `profiles.defaults.font.face`, and an unknown terminal (WSL started from the Start
  menu: Windows hands it to its default terminal without TERM_PROGRAM or WT_SESSION) either. The
  Windows user's folder comes from the Windows PATH WSL adds (`/mnt/c/Users/<name>/…`), else
  `/mnt/*/Users/*`; `IMUX_WINDOWS_HOME` overrides it (the e2e harness points it at an empty
  folder).
- **Rail:** 11 columns (a 10-column item and the line; 9 before D195), so "Settings" fits with
  room on each side and the icons stay centered; the default sidebar width is 45 (the view keeps
  its 34 columns).
- **Badges (v0.45, D46):** while agents work, the Agents icon has their number right of it, one
  cell (two for `9+`) in bold white on blue (256-color 25), one column after the icon; Git keeps
  the changed files' count in its label.
- **Updates:** `imux update` installs the latest release: on macOS and Linux with the release's
  own `install.sh` (`releases/download/<tag>/install.sh --version <tag> --prefix <imux's folder>`);
  on Windows (D85, T90.7) directly from the release's `imux_<version>_windows_<arch>.zip`, which
  GoReleaser ships with `imux.exe` and `imux-core.exe` and lists in `checksums.txt`. There
  `update.Install` downloads `checksums.txt` and the zip, checks the SHA-256 sum, unpacks it, and
  replaces `imux-core.exe` and `imux.exe` as one step (`update.Replace`): each existing file is
  renamed to `<name>.old` (Windows allows renaming a running executable, not overwriting or
  deleting it) and the new one is put in its place from `<name>.new`, rolling back both if any
  step fails; the next `imux` start removes any `*.old` that is no longer running
  (`update.CleanOld`), while a running `imux-core.exe` server keeps its old binary until its
  sessions end (and `imux update` says so). `--check` only tells. The watcher asks GitHub once a
  day (`update_check = true`; the latest tag from the `releases/latest` redirect, kept in
  `state.json`). When a newer one is out, the rail's Settings turns yellow and Settings starts
  with "Update i-mux: A → B" (u); else "Update i-mux… (A)". The watcher and the sidebars restart
  with the new binary on their own. A development build (`v0.65.0-3-ga514af6`) is offered
  every release above its tag (D95).
- **Releases** build GoReleaser from the Go module proxy (`go install …/goreleaser/v2`), not a
  GitHub download: three releases (0.24.0–0.25.1) failed on a 504 from that download.

#### Pasting images (v0.29)

- **Why:** a copied screenshot is image data on the clipboard; a terminal's Cmd+V / Ctrl+V pastes
  only text, so the agents never got it. The agent CLIs take images as files (Codex `--image`,
  Copilot `--attachment`, a path dragged into the window: Claude Code, Codex, Copilot, OpenCode;
  `@path` in Antigravity).
- **Keys:** `Ctrl+V` and `Alt+V` in an agent pane (Windows Terminal keeps Ctrl+V for itself;
  Alt+V gets through) run `imux __paste-image --pane P` (so did 📎 in the sidebar's toolbar until
  v0.48, D57). In any other pane, or when the clipboard holds no image, the key goes to the pane
  as before.
- **Reading the clipboard**, by platform:
  - macOS: `osascript` writes `the clipboard as «class PNGf»` to the file; a Finder copy of image
    files (`«class furl»`) gives their paths;
  - Linux, Wayland (`WAYLAND_DISPLAY`): `wl-paste --list-types`, then `wl-paste --type image/png`
    (or the first `image/*`); `text/uri-list` for copied files;
  - Linux, X11 (`DISPLAY`): `xclip -selection clipboard -t TARGETS -o`, then `-t image/png -o`;
  - WSL (`/proc/version` names Microsoft, or `WSL_DISTRO_NAME`): `powershell.exe -STA` reads the
    Windows clipboard (`System.Windows.Forms.Clipboard`: an image as base64 PNG, or the copied
    files, turned into WSL paths with `wslpath -u`).
- **Each paste is a new file:** `~/.imux/images/<YYYYMMDD-HHMMSS>-<n>.png` (0600); files older than
  30 days go. Copied image files are used where they are.
- **Into the agent:** the path, as a bracketed paste (`paste-buffer -p`), as if the file
  were dropped on the window; Antigravity gets `@path`. A space follows, so the next paste or the
  text goes after it.
- `[paste] images = true` (Settings: "Paste images with Ctrl+V"). `imux doctor` says what reads
  the clipboard here (or what to install: `wl-clipboard`, `xclip`).

#### File icons in the explorer (v0.39, D35)

- **A row:** indent guides (a faint `│` per level, under the arrow of the folder above), a
  folder's arrow, the entry's icon, its name in its git color, the git letter at the right.
- **Which icon** (`iconOf`, `fileicons.go`): a folder's (closed `U+E5FF`, open `U+E5FE`);
  else by the whole name, any case (the agents' instructions `AGENTS.md` / `CLAUDE.md` /
  `GEMINI.md` take the rail's Agents icon, `SKILL.md` the Skills one; manifests, lock files,
  `Makefile`, `Dockerfile`, `CHANGELOG.md`, `TASKS.md` ...); then names starting with README or
  LICENSE; then the extension (about 60 languages and file kinds); else a plain file. A test
  file (`x_test.go`, `x.test.ts`, `x.spec.js`, `test_x.py` ...) gets a beaker in its language's
  color.
- **Themes:** `nerd` draws Seti's glyphs (and codicons) from the Nerd Font, one column each, in
  Seti's palette in 256 colors (Go in its own cyan); `emoji` draws an emoji per kind, two columns
  each (none needs a variation selector, whose width terminals disagree on). Within a theme every
  icon has the same width, so the names line up.

#### Explorer menus and hover (v0.30, D31)

- **Hover:** whatever a click would act on (a row, a button, a rail icon, in every view) gets a
  background while the pointer is over it, as in the editor. The sidebar asks for every mouse
  motion (`\e[?1003h`; the engine forwards motion to a pane that asks for it) and redraws only when the
  thing under the pointer changes. The engine sends nothing when the pointer leaves a pane, and has no
  key for motion to bind (no `MouseMove…` key in 3.2a, 3.4 or 3.8), so the sidebar works it out:
  the hover goes on the first and last column, and when no motion follows for 150 ms and the last
  step, repeated, would land outside the sidebar (the pointer was on its way out). A pointer at
  rest inside keeps it. Colors: hover 256-color 238, selection 24 (the editor's dark blue).
- **Selection:** the explorer row last clicked, right-clicked, created, renamed or pasted keeps
  the selection background, so it is clear which file a menu or popup is about.
- **Right-click menus** (`display-menu` at the pointer), as in the editor; items that do not
  apply are left out. The position is `-x '#{e|+:#{popup_pane_left},X}' -y
  '#{e|+:#{popup_pane_top},Y}'`: the engine's own variables, in its own coordinates (the terminal's up
  to 3.7, the window's from 3.8, where the status line is not counted; `popup_pane_top` already
  holds the menu's height, as `-y` is the menu's bottom line).
- **Clicking a menu:** a menu i-mux opens is not opened by a mouse key binding, so the engine gives it
  the keys only, unless `display-menu -M` (version 3.5+): every i-mux menu then has `-M -O`, so it
  is clicked like the editor's (the pointer highlights an item, a click chooses it, a click
  outside closes it). version 3.2–3.4 (Ubuntu 22.04 / 24.04): the item's letter, or ↑↓ and Enter.
- **Opening at once:** with `-O` the menu ignores the right button's release, so on version 3.5+ a
  right-click opens its menu on the press (about 30 ms); an older engine waits for the release
  (`OpenAfter`), which would close a menu that takes keys only.
- **Nothing drawn under an open menu:** a right-click and opening a menu gather nothing, and the
  sidebar writes a frame only when it differs from the last one. Hooks (a menu moves the focus)
  ask for redraws; before, each rewrote the whole pane and the engine drew it over the menu, which
  showed the menu behind the panel first.
  - **file:** Open (the editor popup, as a click) · Open to the Side (the editor in a new pane
    beside the target) · Open in VS Code · View · Add to Agent (its path, as a bracketed paste,
    into the target agent) · Reveal in Finder (macOS) / Reveal in File Explorer (WSL) / Open
    Containing Folder (Linux with a desktop) · Open in Terminal (a shell pane in its folder) ·
    Select for Compare / Compare with Selected · Cut · Copy · Paste (into its folder) · Copy
    Path · Copy Relative Path · Rename… · Delete;
  - **folder:** New File… · New Folder… · Reveal / Open Containing Folder · Open in Terminal ·
    Find in Folder… (the Search view, with that folder to include, D140) · Add to Agent · Cut · Copy · Paste ·
    Copy Path · Copy Relative Path · Rename… · Delete;
  - **empty space and the title:** New File… · New Folder… · Reveal · Open in Terminal · Find in
    Folder… · Paste · Copy Path · Collapse Folders.
- **Operations** run `imux __file <op>`; the item's path is not in the menu's commands but in the
  global options `@imux_file` (absolute) and `@imux_file_root` (the project), set just before the
  menu opens, so any character in a name is safe. Names typed in a prompt arrive through
  `@imux_file_name` (`command-prompt` with `"%%%"`).
  - New File / New Folder: in the folder (a file's: its folder); `a/b.txt` makes the folders on
    the way; an existing name is an error message. A new file opens in the editor.
  - Rename: the prompt starts with the current name; the target must not exist.
  - Delete: a confirm menu, then the Trash: macOS `NSFileManager trashItemAtURL` (osascript JXA;
    Put Back works); Linux `gio trash`, else the freedesktop home Trash
    (`$XDG_DATA_HOME/Trash/files` + `.trashinfo`). When the Trash cannot take it (another disk), a
    second menu offers Delete Permanently. `IMUX_TRASH_DIR` replaces the Trash (tests).
  - Cut / Copy / Paste: `@imux_file_clip` = `cut|copy` and the path (every sidebar shares it, as
    in the editor). Paste copies (folders recursively) or moves (rename; another disk: copy, then
    remove) into the folder; a taken name becomes `name copy.ext`, `name copy 2.ext` …; a folder
    is never pasted into itself. A cut is pasted once.
  - Copy Path / Copy Relative Path: the system clipboard (`pbcopy`; `wl-copy`; `xclip -selection
    clipboard`; WSL `clip.exe` through PowerShell `Set-Clipboard` for non-ASCII) and always the
    the engine buffer with `set-buffer -w` (OSC 52: the terminal's clipboard, over SSH too).
    `IMUX_COPY_COMMAND` replaces the system clipboard (tests).
  - Reveal: `open -R` (macOS); `explorer.exe /select,<wslpath -w>` (WSL); D-Bus
    `org.freedesktop.FileManager1.ShowItems`, else `xdg-open` on the folder (Linux).
  - Compare: Select for Compare keeps `@imux_compare`; Compare with Selected shows `imux __diff
    --compare A B` (`git diff --no-index`, else `diff -u`, drawn like the other diffs).
  - Open in Terminal: `split-window -v -l 30%` beside the target pane, in the folder, the user's
    shell. Open to the Side: `split-window -h` running the editor.
  - Every change redraws the sidebars and reveals the result: `@imux_reveal` (a counter and the
    path) makes each sidebar of that project open the folders above it and select it.

#### Explorer title and hidden files (v0.53, D63)

```
 EXPLORER · sil… 📝  📁  🔄  ⊟  ⋯      New File…, New Folder…, Refresh, Collapse, ⋯
 ▸ 📁 .github             ┌──── EXPLORER ────────┐
 ▸ 📁 src                 │ Go to File…        p │
   🔑 .env                │──────────────────────│
   📖 README.md           │ ✓ Show Hidden Files h│
                          └──────────────────────┘
```

- **The title:** the view's name and the project, then VS Code's title actions as buttons (§9.3
  "Buttons"): **New File…**, **New Folder…**, **Refresh Explorer** and **Collapse Folders**, and
  **⋯** (More Actions) at the right end. `nerd`: codicons new-file U+EA7F, new-folder U+EA80,
  refresh U+EB37, collapse-all U+EAC5, ellipsis U+EA7C; `emoji`: 📝 📁 🔄 ⊟ ⋯. The text is cut
  ("…") before a button goes. Go to File (📄, go-to-file U+EA94) comes before them only while
  the text keeps 16 columns (a sidebar of 45 columns with the editor's icons, the default, and
  49 with emoji; 43 and 47 before D195); otherwise it is in ⋯ only. Search has no button in the title: the rail's 🔍
  opens it (v0.53.1, at the user's request). In a narrower sidebar VS Code's
  buttons go into ⋯ from the right, Collapse first, once the text would keep fewer than 6
  columns; ⋯ always stays. A right-click anywhere on the title opens the root menu.
- **Labels:** while the pointer is on a title button (or the keyboard selects it), its label
  takes the place of the title's text, as VS Code shows a tooltip: New File…, New Folder…,
  Refresh Explorer, Collapse Folders, More Actions…, Go to File…. A click hides it
  until the pointer leaves the button, as a tooltip goes. The frame is drawn again only when
  the item under the pointer changes (D31).
- **New File… / New Folder…:** the root menu's operations (`imux __file new-file|new-folder`: the
  command prompt, then the new entry revealed and selected, a new file opened in the editor), in
  the selected folder (a selected file's folder) when the selected row is in the tree, else in the
  project folder, as VS Code does. `@imux_file` holds that folder; no path goes into a command
  (D58). The click waits `OpenAfter`, as for any command prompt.
- **Refresh Explorer:** gathers again at once with the project's git status read anew (the cached
  one dropped), so a file written elsewhere shows with its color without waiting for the
  3-second refresh (`FreshEvery`).
- **Collapse Folders:** closes every open folder of this explorer and scrolls to the top, at once
  (the menus' Collapse Folders, as before, closes them in every sidebar of the project).
- **⋯ (More Actions):** a menu titled EXPLORER at the button (i-mux's popup menu before version 3.5,
  D54): the title buttons that do not fit, **Go to File…** (the project), then **Show Hidden
  Files**, `✓ ` before it while on. Its commands are `imux __file
  new-file|new-folder|refresh|collapse|goto|show-hidden|hide-hidden`; the narrow
  sidebar's Refresh reaches every sidebar of the project through `@imux_reveal`.
- **Hidden files:** names starting with "." are left out by default, as before. **Show Hidden
  Files** (`[explorer] show_hidden = true`) shows them: `.github`, `.gitlab-ci.yml`, `.vscode`,
  `.env`. Always left out, as VS Code's `files.exclude` defaults: `.git`, `.svn`, `.hg`, `CVS`,
  `.DS_Store`, `Thumbs.db` (`folders.Hidden`); the explorer's skip list (`node_modules`,
  `vendor`, `dist`, `build`, `target`, `venv`, `__pycache__` …) stays out of the tree as before.
- **Search and Go to File** find what they found before while it is off: in a repository git's
  list (tracked and untracked, not ignored), dot files such as `.github/…` included, as it always
  had them; outside one, a walk that finds hidden files but does not enter hidden folders. On,
  the walk enters hidden folders too. The always hidden names are left out of both lists, and the
  explorer's skip list out of the walk.
- **Saved like a setting:** choosing the item writes `show_hidden` into config.toml (`config.Set`,
  as Settings' rows are saved) and signals every sidebar; each reads the changed config and lists
  its tree again, so every explorer follows at once and the choice survives restarts. Search and
  Go to File read it when they open.

#### Clicks at once (v0.39.1, D36; v0.40, D39)

- **At once:** a click runs its action as soon as the sidebar reads the press: a view on the rail
  (open, switch, close the panel), a folder, a section's fold, an agent (its pane gets the focus;
  in another tab or project the client goes there), a project, "Continue this chat in", search,
  Go to File, a diff, the folder picker, a skill's dialog. A file of Files or OPEN FILES opens
  when the button comes up instead (v0.90, D144): a drag carries it out of the sidebar. The press
  itself is drawn from the model (the row it selected); the action's redraw is the one gather
  (two before). In the e2e tests with eight projects open a project is shown ~5 ms after the press
  (~354 ms before) and a view ~0-15 ms after it.
- **Waits 350 ms (`OpenAfter`):** a click that opens the command prompt (rename, commit message).
  Menus open on the press: on version 3.5+ the engine's own (`-M -O`), before 3.5 i-mux's popup menu
  (v0.47, D54; it ignores clicks in its first 400 ms, like i-mux's other popups); a right-click's
  menu too. There a double click's second press,
  when it comes after the menu is drawn, lands outside it and closes it, as a second click outside
  a menu does (the e2e test presses twice at once).
  Menus close by themselves on version 3.6 (v0.65.1, an engine bug, not i-mux's: verified with a
  plain-session probe — no i-mux command, key or mouse event is involved; the menu draws and
  then vanishes, the client and session untouched; on 3.2a, 3.4, 3.5a, 3.8 and i-mux-core it
  stays). i-mux records it in docs/TROUBLESHOOTING.md ("Menus close by themselves"),
  `TestSidebarDoubleClick` skips on 3.6 with a pointer there, and CI installs a pinned the engine
  instead of the runner's, so the suite does not depend on the distribution's the engine du jour.
- **A double click's second press:** it acts again only where the first one did.
  `MouseDown1Pane` is the engine's own plus `set -gF @imux_press '#{mouse_pane}'`, except that a
  press on a sidebar does not select it (D186; the right and middle buttons' too); `SecondClick1Pane`
  and i-mux's `TripleClick1Pane` pass the press to a sidebar only when it is that pane (any other
  pane gets it as before). A click that showed another tab or project therefore does not act
  again in that one's sidebar, where the same row is something else (a double click on project B
  went to B and back to A). In the same sidebar a click on the same row within 400 ms
  (`ClickIgnore`) is dropped; a quick click on another row still counts. Checked on version 3.2a
  with a real client: a quick second click on another row of the same sidebar arrives; after a
  switch neither the second nor the third press reaches the new sidebar (with the engine's bindings
  they did); a double click on another pane is unchanged.
  version 3.7 and later report a press in another pane as a new press (`MouseDown1Pane`), so a
  click that switches the client also marks it (D53): `@imux_moved` holds the client's name,
  set in the switch's own engine call and cleared by the engine 0.5 s later (`run-shell -b -C -d 0.5`),
  and `MouseDown1Pane` drops that client's presses on a sidebar meanwhile.
- **Popups:** a double click's second press lands on the popup the first one opened (outside it
  the engine drops it). i-mux's popups that take clicks (search, Go to File, the folder picker, the
  skill dialog) ignore clicks in their first 400 ms (`sidebar.PopupGuard`). An editor gets it as a
  click (the cursor moves there).
- **Double and triple clicks:** the engine's own `DoubleClick1Pane` (fired 300 ms after the second
  press) selects the pane under the pointer: it took the focus back from the agent pane a click had
  just focused. i-mux binds `DoubleClick1Pane` and `TripleClick1Pane` to the engine's own commands for
  every other pane; over a sidebar they only pass the click on (`send -M`; the engine marks the late
  double click as already sent, so nothing arrives twice).
- **Fresh while shown:** the gather knows whether a client shows the sidebar (`window_active`,
  `session_attached`). Shown, it gathers every 3 s (`FreshEvery`) and keeps its project's git
  status at most 2 s (`FreshTTL`; other projects' and a hidden sidebar's 20 s): files an agent or
  editor wrote, or a new untracked file, show within a few seconds. A switch to a tab or project
  makes its sidebar redraw at once (`pane-focus-in` fires on `switch-client` and `select-window`).
  Only a shown sidebar turns its spinner, and a frame is written by its changed rows (D246).
- **The cursor stays put (D37):** the engine draws a change in a pane that is not active by moving the
  cursor there and back afterwards, and Windows Terminal could show a frame in between: the cursor
  flashed in the sidebar while it redrew (its spinner, every 120 ms while agents work; hover). With
  `Sync` in `terminal-overrides` the engine sends that update, the way back included, between
  `\e[?2026h` and `\e[?2026l`, and the terminal shows only the result. Checked on version 3.2a with
  a client in a pty and a pane updating in the background: no such pair without the override, 51
  pairs in 2.5 s with it.

#### Scroll bars (v0.42, D42)

- **The bar:** `sidebar.ScrollBar(total, top, view)`: one cell per shown row in the last column, a
  thumb of `max(1, view²/total)` rows placed by `top`; nothing when all fits. Track `│` in color
  236, thumb `┃` in 245. `ScrollTo` turns a click on row y of the bar into a top row (the first
  row: the top, the last: the end).
- **Where:** the sidebar's Agents view (v0.91, D146), Explorer, Source Control and Skills lists (`scrolled`: the bar is a cell
  whose action is `ActScroll`; the keyboard skips it); search; Go to File; the folder picker; the
  pager. A click on the bar scrolls there; in the pager a drag too (mouse mode 1002).
- **The sidebar's lists and the keyboard** (v0.56, D66): `Render` reports the list it scrolled
  (`Screen.List`: its first row on screen, the rows shown, the top row, the list's length). The
  wheel moves the top five rows at a time (three before D184) between the first row and the last
  page, from the top the list was drawn with, so scrolling back up moves at once. ↑/↓ (j/k, Tab,
  Shift+Tab) on a list row go to the next row of the list on screen; at the edge of what is shown
  the list scrolls a row and the selection follows into it; at the list's end the selection goes
  on around the screen as before. A notch or a move only draws, from the model the panel has
  (D184).
- **The pager** (`internal/pager`, the diff, file, commit and limits viewers): a fixed header (the
  diff's file name and counts), the text, a footer with where you are ("31–45 of 120 (37%)") and
  the keys. ↑↓ j k Enter a line; PgUp PgDn space b f a page; Home End g G; ←→ h l eight columns
  sideways (long lines are cut, not wrapped); `/` searches (plain text, the line's colors kept
  around the match), n N the next and previous match, around the ends; `v` edits the file
  (the file viewer); q Esc close. Tabs are every fourth column.
- **The diff's changes beside the bar** (v0.54, D64), as VS Code's diff overview ruler:
  `pager.Marks` gives each line its mark (removed, added, both); two columns left of the bar map
  the whole text, row r of them lines r·total/view up to (r+1)·total/view: `▐` in red where one of
  those lines was removed, `▌` in green where one was added, so a replaced line shows both, side
  by side. A click on a row with a mark goes to the first change in it (the start of its run of
  marked lines, three lines above it shown, as the diff opens); on a row without one, as on the
  bar. `]` and `[` go to the next and previous change, around the ends, with "change 2 of 5" on
  the bottom row, whose hint says so. Only with a bar (the text longer than the screen); the diff
  is drawn two columns narrower for them. Other pagers have no marks.
- **Search, drawn** (the popup, until v0.87; D140 draws it in the panel): the title with the search icon and a **⊟ Collapse all** / **⊞ Expand all**
  button; `❯ query` and the count; a file row is its fold arrow, its icon (the explorer's, D35),
  its name in bold, its folder dimmed and the number of matches in a grey pill; a match row is
  its line number (dim, right-aligned) and its text with the match on an orange background; the
  selected row has a cyan `▌`. More than 5 files: they start folded, one row each (`FoldMany`).

#### Search in the side panel (v0.88, D140)

```
 🔍 │ SEARCH                 🔄 🧹 ⊟
    │ › needle▏           Aa ab .*
    │                            ⋯
    │ 4 results in 2 files
    │ ▾ 🐹 app.go  src            3
    │     // the needle is here
    │     needle := 1
    │     return needle
    │ ▸ 📝 README.md              1
```

- **Opening:** the rail's 🔍 shows the view like the others (marked while shown; a click on it
  while shown closes the panel), and so do `3` and `/` in the sidebar and the explorer's Find in
  Folder…. The view takes the keys: the sidebar's pane gets the focus and the cursor goes into the
  query box, its text selected, so typing replaces it as in VS Code.
- **The title:** SEARCH, then **Refresh** (search again), **Clear Search Results** (the boxes and
  the results emptied) and **Collapse All** / **Expand All** (every file's matches folded or
  shown); the label of the button under the pointer takes the title's place (D63).
- **The boxes**, each one row on the boxes' background (the commit box's, D65), the cursor drawn
  in the one that has it: the **query** box, `Search` while empty, with **›** on its left (Toggle
  Replace; **⌄** while open) and **Aa** (Match Case), **ab** (Match Whole Word) and **.\***
  (Use Regular Expression) on its right, on the accent's background while on; the **replace**
  box, `Replace`, with **⇉** (Replace All) on its right; **⋯** (Toggle Search Details) at the
  right of the next row opens **files to include** and **files to exclude**. In a box: typing,
  ← →, Home End (Ctrl+A Ctrl+E), Backspace Delete, Ctrl+U Ctrl+W, a paste (on one line); Alt+C,
  Alt+W and Alt+R the toggles; Tab and Shift+Tab the next and the previous box; ↓ or Enter the
  first result (Enter in the replace box: Replace All, which asks); Esc leaves the box (the keys
  are the sidebar's own again: ↑ ↓ Enter, Delete dismisses the result selected, `/` back to the
  query). A click in a box puts the cursor where it was clicked; a click on Aa, ab, .\*, › or ⋯
  leaves it there.
- **Searching:** 200 ms after the last change to a box or a toggle, a new search cancels the one
  before. The files are Search's as before (`search.Files`: git's list, else the walk with the
  explorer's skip list, D63), read by up to 8 workers (one per CPU), text files under 2 MB (no
  NUL in the first 8 KB; a BOM is left out); every match of a line is a result of its own, as
  VS Code lists them. Case-insensitive unless Aa; with ab a match starts and ends between a word
  character (letter, digit, `_`) and another kind; with .\* the query is a Go regular expression
  (RE2) on one line. **Files to include / exclude** are globs separated by commas, as VS Code's:
  `*`, `?`, `**`, `{a,b}`, `[ab]`; a pattern matches anywhere unless it starts with `./` (`src`
  is any `src` folder or file, `*.go` any Go file, `./src` the project's own `src`), and a folder
  that matches takes everything in it. At most 10,000 results. The project is the target pane's
  folder, as the explorer's: another one searches again.
- **The message** under the boxes, wrapped: `4 results in 2 files` (`10000+ results in 9 files`
  at the limit), `Searching…`, `No results found.`, an invalid pattern or glob in yellow, and
  after a replace `Replaced 4 occurrences across 2 files.` in green (with how many were skipped,
  below).
- **The results:** a file's row as the explorer draws files (fold arrow, icon, name, its folder
  dimmed, the count at the right), then its matches: the line from a little before the match,
  the match on the search highlight (`theme.Styles.Hit`); with text in the replace box, the
  match struck through on red and the replacement after it on green (VS Code's preview). As
  VS Code's `search.collapseResults: auto`, a file with 10 matches or more starts folded. A click
  on a file's row folds it or opens it; the wheel and the scroll bar scroll; ↑ ↓ and Enter as
  in the other views; a right-click on a file or a match gives the explorer's file menu.
- **Row buttons:** the row under the pointer shows VS Code's: on a match **↪** Replace (while
  the replace box is open) and **×** Dismiss; on a file **⇉** Replace All (open box) and **×**
  Dismiss, in place of its count. A dismissed result (or Delete on the row selected) leaves the
  list, and Replace All, until the next search.
- **Opening a result:** with i-mux's editor (D138), the file in the editor pane as a preview
  tab, the cursor at the match and the match selected (`editpane.Request.Len`); a double click
  keeps the tab. With another editor chosen in Settings, that editor's popup at the line, as
  before.
- **Replacing:** ↪ replaces one match, ⇉ on a file its matches, ⇉ beside the box all of them once
  the panel asked: `Replace 4 occurrences across 2 files with "x"?` with **Replace** and
  **Cancel** (Enter, Esc). Only the results shown are replaced, each against the file as it is
  now: the file is read again, and a match whose line is no longer the line found stays as it is
  and is counted as skipped. The replacement is the text, or with .\* VS Code's `$1` … `$&` `$$`
  (`search.Template`, the editor's Replace too, D138). The file is written as the editor saves
  (`fileops.WriteKeep`: a temporary file renamed over it, its mode kept, a link followed; on
  Windows a file another program holds open is written in place), its BOM and CRLF ends as they
  were. A tab of it in the editor takes the new text (one with edits keeps them, and saving asks,
  D138). Then the search runs again.
- **Find in Folder…** (the explorer's menus, `imux __file find`) sets the window option
  `@imux_search_in` (a sequence number and the folder) and wakes the window's sidebar, which
  shows Search with `./<folder>` to include, the details open and the cursor in the query box.
- **Kept per tab:** when a search starts the sidebar writes the query, the replace text, the
  toggles and the details into the window option `@imux_search` (JSON); a sidebar that starts
  (an update of imux restarts it) takes them back and searches again. The results are only the
  sidebar's.
- **Code:** `internal/search` (the files, `Matcher`, the parallel search, globs, `Template`,
  `Replace`), the sidebar's `search.go` (the state, keys and actions) and `searchrows.go` (the
  view drawn). The popup (`imux __search`, `internal/searchview`) is gone.
- **Systems:** everything is Go in the sidebar's process, nothing to install. macOS, Linux and
  WSL: as written. Windows: git's list when git is there (Git for Windows), else the walk; paths
  shown with `/` as git lists them and joined with the system's separator to read and write;
  the write's rename replaces the file, and one another program holds open is written in place,
  as the editor does. No process per search on any system. Alt+C, Alt+W and Alt+R need Option
  as Meta on macOS; the toggles are clicks too.

#### Search in History (v0.43, D43)

- **Opening it:** History (the menu: the sidebar's ⧉ History, `prefix S`, the agent bar) ends with
  **🔍 Search their text…** (`/`): `display-popup -E -w 90% -h 80%` running `imux __history
  --pane P --client C` in the folder.
- **The list:** the folder's conversations of the installed agents (`WS.History`: the pinned ones,
  then the newest first, at most 300), each a row: the agent's icon and name, its name or first
  request (📌 when pinned), how long ago; the scroll bar (D42).
- **Searching:** 250 ms after the last key a search starts (a new one cancels it): for each
  conversation in that order, a byte search of its file (Copilot: `events.jsonl`) skips the ones
  without the text, unless the text has what JSON may escape (`"`, `\`, `<`, `>`, `&`, letters
  beyond ASCII, which some writers escape); the others are parsed whole (`histsearch.Whole`) and
  their user and agent messages searched (smart case: an uppercase letter makes it
  case-sensitive). The popup shows "searching 12/48 · 3 found" and the conversations as they are
  found, in list order; a conversation whose name or first request has the text is found too.
- **A result:** the conversation's row with the number of its messages that have the text, then up
  to three of them as `you  …text…` or `Claude  …text…` (one line around the match, the match on
  orange); ← → fold one, Tab all, a click on the arrow too.
- **Choosing:** Enter, or a click on a conversation or one of its messages, closes the popup and
  opens the conversation's menu (`run-shell -b -d 0.15 imux __menu --session …`: after the popup,
  which a menu would replace).

#### Menus on the engine before 3.5 (v0.47, D54)

```
┌──────────────────────────┐
│ New agent with:        ✕ │
│  Claude                c │
│  Codex                 x │
│  ──────────────────────  │
│  Terminal              t │
└──────────────────────────┘
```

- **Where:** every menu i-mux opens goes through `engine.Client.ShowMenu` (the sidebar's, `w.Show`).
  On version 3.5+ it spawns the display-menu (`-M -O`). Before 3.5 it writes the menu (title, items,
  keys, commands, the menu's client and pane) to `~/.imux/menus/<id>.json` and spawns, in one engine
  client, `display-popup -c <client> -t <pane> -E -w W -h H -x X -y Y '<imux> __menu-popup <id>'`
  then `source-file -q <id>.conf` and `run-shell -b 'rm -f <id>.conf'`: the engine runs the chosen
  command once the popup has closed (a popup or a menu cannot open over another one), in a
  client whose `TMUX_PANE` is the menu's pane. The popup has the menu's `-x`/`-y` and its size
  (the longest row, the items and the title; the engine keeps it on the screen). On version 3.3 and 3.4
  the chain starts with `display-message -d 1 -c <client> ''`: a status-line message freezes the
  client's terminal, and those versions then draw none of a popup's output until it goes (one
  shown with `-d 0` stays until a key). version 3.2 draws a
  popup through the freeze, and needs it there.
- **The popup:** the title (bold) and ✕ on the first row, then the items: the name, its key on
  the right (dim), disabled items dim, separators as a line. The item under the pointer is
  selected (blue); the arrow keys, Home and End move the selection (`k`/`j` too when no item has
  them as keys); a click, Enter or an item's key chooses; Esc, `q`, Ctrl+C, Ctrl+G and a click on
  ✕ close; the wheel scrolls a menu taller than the screen. Clicks in its first 400 ms are
  dropped (a double click's second press). A click outside the popup does nothing (the engine keeps
  popups open).
- **The choice:** `imux __menu-popup` expands the command's formats as display-menu does
  (`display-message -p -c <client> -t <pane>`, with `%` doubled for its strftime; without `-c` on
  version 3.2, whose display-message takes `-c` as a flag and picks the client), writes it to
  `<id>.conf` and exits; nothing is written when the popup is closed.

#### Live preview in the browser (v0.45, D47)

- **Serving:** `imux web open <file>` serves the file's project (the pane's project folder when
  the file is in it, else the file's folder) at `http://localhost:<port>/`: `imux __web-serve
  <folder>`, a detached process per folder, listening on 127.0.0.1 only, on a port taken from the
  folder's path (43000–43999, else the next free one; the same after a restart, so an open page
  reconnects), recorded in `~/.imux/web/<hash>.json` (folder, port, pid, a random token). It
  answers only requests whose Host is localhost, 127.0.0.1 or [::1] (no web site reaches it by DNS
  rebinding); serves no path with a part starting with "." (`.git`, `.env`) and nothing outside
  the folder (links included); a folder shows its `index.html`, else a list of its files. Nothing
  is cached (`Cache-Control: no-store`). It exits after 30 minutes with no page open and no
  request; `imux web stop` stops them all.
- **Live reload:** each HTML page it serves gets `<script src="/__imux/live.js">` before
  `</body>`: an EventSource on `/__imux/events`. Twice a second the server compares the
  modification times of the files it served and the folders it listed; when one changed (and
  stayed so for 250 ms), every open page reloads. A page that reconnects to a restarted server
  reloads too.
- **Opening:** when a page of that server is open, it shows the new page (`location.replace`)
  and, on Windows, its window comes to the front (PowerShell `WScript.Shell.AppActivate` with the
  page's title, in the background). Else the browser opens it:
  - `[web] browser` when set (its words, then the URL);
  - attached from VS Code's terminal (also over a tunnel or SSH): VS Code's `BROWSER` helper
    (`…/helpers/browser.sh`), which opens it where VS Code runs and forwards the port; `imux`
    keeps it and `VSCODE_IPC_HOOK_CLI` at attach (`@imux_browser`, `@imux_vscode_ipc`);
  - WSL, in a window of its own (`[web] open = "window"`): Windows' default browser when it is
    Chrome, Edge, Brave or Vivaldi (`reg.exe` UserChoice), else Edge, with `--app=<url>`; in a
    tab: `explorer.exe <url>`;
  - macOS: `open -na "<Chrome|Edge|Brave|Chromium>.app" --args --app=<url>`, else `open <url>`;
    Linux with a desktop: `google-chrome`, `chromium`, `microsoft-edge` or `brave-browser`
    `--app=<url>`, else `xdg-open`;
  - no browser (SSH): the message gives the URL and the port to forward, and the URL goes to the
    clipboard (`set-buffer -w`, OSC 52).
  The message says where: "🌐 index.html is open in Chrome · it reloads when its files change".
- **Addresses:** `imux web open <url>` and **+** → **🌐 Web page…** open an address (a dev server:
  `localhost:5173`, or just `5173`) the same way, without serving.
- **Where:** a click on an HTML file (`.html`, `.htm`, `.xhtml`) in the explorer opens a menu
  at the click (v0.46, D51): **Open in browser** (`w`), **Open in a new tab** (`t`), **Edit**
  (`e`), **View** (`v`) (v0.47: shorter, without the 🌐; both open the page live); with
  `[web] enabled = false` the click edits at once.
  **Open Preview** (`w`) in the menu of HTML and SVG files opens it as `[web] open` says
  (window by default); **+** → **🌐 Web page…** opens an address.
- **v0.44's terminal browser (D44) is gone:** `imux __watch run` deletes the
  `~/.imux/tools/carbonyl-*` it left.

#### Not installed (v0.41, D41)

- **Where:** a click on an agent that is not installed in "Continue this chat in" or on the agent
  bar (`imux __click` → `ClickInstall`) opens `imux __install <agent> --pane P --client C` in a
  popup (72 × 13).
- **The popup:** the agent's icon and "Codex is not installed", why ("to continue this chat in
  Codex, install it first"), the command (`$ npm i -g @openai/codex`), and **Install now** (Enter,
  or `i`) and **Close** (Esc); Tab moves between them, a click chooses one (after the first
  400 ms, `PopupGuard`).
- **The command:** `[agents.<id>] install` when set, else i-mux's: npm for Claude Code, Copilot
  and Codex, the vendor's script for Antigravity and OpenCode (OpenCode 2's,
  `opencode.ai/v2/install`, since v0.62.5, D79; `agent.Install`). When it starts
  with a program that is not on the PATH (`npm`, `curl`, `brew`), the popup says how to get it
  (Node.js from nodejs.org or the package manager) and offers only Close.
- **Install now:** the popup clears, prints the command and runs it with `sh -c` (its output and
  questions in the popup). Then: found on the PATH → "✓ Codex is installed. Press Enter to
  continue this chat in Codex" (Enter runs the same switch as a click, `__click imux:<id>`);
  installed but not on the PATH i-mux uses → says so; failed → the error. Enter closes.

#### Go to File (v0.31, Ctrl+P)

- **What:** the editor's Quick Open: type a few letters of a file's name, Enter opens it in the
  editor. A popup (`imux __goto`, 80% × 70%) in the project folder.
- **Opening it:** `Ctrl+P` in any pane (`[workspace] quick_open_key_root = "C-p"`; `""` for none), and
  the explorer's title: ⋯ → Go to File… (v0.53, D63; a 📄 button next to 🔍 where the title has
  room). The key runs `imux __goto --pane P --client C`,
  which finds the pane's project folder (on the sidebar: its target pane's) and opens the popup
  there. Cmd+P cannot work: macOS terminals keep it (Print). Ctrl+P is taken from the program in
  the pane (a shell's and OpenCode's previous command; ↑ does the same there).
- **The list:** the project's files as search lists them (`git ls-files -co --exclude-standard`,
  else a walk with the explorer's skip list), the walk's hidden folders only while Show Hidden
  Files is on (D63). Empty query: the files changed last first.
- **Matching:** the query's letters in order, not necessarily together (`sbrnd` finds
  `internal/sidebar/render.go`); case-insensitive unless the query has a capital; spaces split it
  into parts that must all match. Ranking: letters in the file's name over its folders,
  consecutive letters, letters at a word start (after `/ . _ -`, a capital), then shorter paths.
  The matched letters are highlighted; up to 200 rows. `name:42` opens at line 42.
- **Keys:** ↑↓ (and Ctrl+N / Ctrl+P), the wheel, Enter or a click opens, Esc closes.

#### Resizing the panel, file names in Source Control (v0.32)

- **Dragging the edge:** the engine's own `MouseDrag1Border` (`resize-pane -M`) moves the border
  between the panel and the agent. Up to v0.31 the sidebar undid it at once: it took its width
  back on every SIGWINCH. Now it tells a drag from the other resizes by what else changed since it
  last looked (its width, the window's width, the window's panes as `#{P:#{pane_id} }`): only its
  width → the user's (a drag, or `resize-pane` from the keys); the window's width (a client
  attached, the terminal resized) or its panes (the agent next to it closed and gave it the room)
  → not the user's, and it takes its width back as before.
- A dragged width is kept within 20-80 columns (what `workspace.sidebar_width` allows) and drawn at
  once from the last model (nothing is gathered while the edge moves). 600 ms after the drag rests
  it is written to the config (`config.Set`: only the `sidebar_width` line changes) and the other
  sidebars are signaled: they read the config and take the width, so every tab has the same
  panel, as in the editor. New tabs open at it, and it survives a restart.
- A closed panel (the rail alone) keeps the rail's width; a click on a view's icon opens the
  panel at the dragged width.
- **File names in Source Control:** a changed file shows its name first and whole, then its folder
  in gray, as in the editor (`config.py tests/_bdd`). A short row cuts the folder (at its end)
  first, then the middle of the name, which keeps its start and its extension (`blim_s…ps.py`);
  an untracked folder (`docs/`) is a name. Up to v0.31 the path was cut at its start
  (`…_bdd/config.py`), which hid the name behind its folders.

#### A project without agents, the tab bar on version 3.2 (v0.33)

- **Closing the last agent keeps the project.** Up to v0.32 closing a project's last agent
  (the agent menu's Close agent…, or the last pane going any other way) closed its tab and with
  it the project: the user had not closed the project (user report, 2026-11-09). Now the pane
  stays and says so: `imux __empty` runs in it, with `@imux_role=empty`, the project's folder
  (`@imux_cwd`) and "No agents" on its border and its tab.
- **The pane:** "No agents in <project>", then the agents to start in config order, each with
  its key (`c a p x e`, `t` for a terminal), missing ones grayed out; a key, ↑↓ and Enter, or a
  click starts one. It runs `imux split <agent> --pane <it>` through `run-shell -b` (respawning
  the pane ends the process that asked). `imux split` (and the + of AGENTS, which splits the
  target) given the "No agents" pane starts the agent in its place: `respawn-pane`, and the
  role is cleared; `--from-session` continues the conversation there.
- **The sidebar:** the pane is never an agent: not in AGENTS, not a place to continue, not saved
  in snapshots: Restore last session brings a project without agents back with this pane
  (v0.62.1, D75), and opening its folder on its own starts the default agent. The project
  stays in PROJECTS; under AGENTS its name and "No agents · + to start one" (the + of AGENTS).
  It is the target only when nothing else is in the window, and then "Continue this chat in" is
  hidden.
- **Other ways the last pane goes** (a terminal's `exit`, `kill-pane`, `on_exit = "close"`): the
  sidebar, finding itself alone in the project's only window, opens the same pane beside it
  (`split-window` running `imux __empty`, then its own width). At most once in 5 s: a pane that
  cannot run must not make a loop; the project then closes as before.
- **Unchanged:** the last agent of a tab when the project has other tabs closes that tab; the
  project's Close closes the project (the × of the last tab keeps it since D172).
- **The tab bar's + and × on version 3.2 and 3.3:** they were `range=user|…` ranges, which only
  version 3.4 has; there a click did nothing. Before 3.4 the × is a `range=left` and the + a
  `range=right` (the tab bar uses neither otherwise), and `MouseUp1StatusLeft` /
  `MouseUp1StatusRight` run `imux __click imux:close` / `imux:tab` (on the release, like the
  3.4 bindings). The tabs themselves were window ranges, clickable since version 3.0.

#### Named conversations (v0.35)

- **Why:** agents can be named in the sidebar (`@imux_name`), but History listed conversations by
  agent, age and first request only, so a named one was hard to find again (user request,
  2026-11-09).
- **Where names live:** `state.json` `names`, conversation key (`agent:id`) → name, at most 500.
  An agent's name is its conversation's: `RememberNames` maps each named pane's trail runs
  (`RefFor`) to their conversations, so a chat that moved to another CLI keeps the name on every
  conversation of the chain. It runs on rename, when History opens (conversations whose file came
  later), and before an agent, a tab or a project closes or an agent exits with `on_exit =
  "close"` (the pane's trail goes with it). Taking a pane's name away removes it from its current
  conversation.
- **History:** a named row reads `name · preview` (name up to 24 characters, the preview
  shortened). A conversation's menu shows the name in its title and has **Rename…** (`r`):
  `command-prompt` with the current name; the key, the pane and the client go through global
  options (`@imux_name_key/_pane/_client`), the answer through `@imux_name_value`, then `imux
  __name-session --from-option` names it, gives the name to open panes whose current run is that
  conversation, and opens History again. Nothing but the answer is in the prompt's template (a pane
  id's `%1` would become the answer, v0.26.1).
- **Back:** continuing a named conversation from History (`switch` / `split --from-session`)
  names the pane after it.

#### Skills (v0.36, D32; the New skill dialog v0.37, D33)

- **Where:** since v0.56 (D66) in the ⏰ **Jobs** view: its title's ✨, its SKILLS rows (`⚠` and
  the problem) and a skill's ⋯ menu. Until v0.52 a **🧩 Skills** view of its own on the rail;
  its code is gone, and a sidebar left in it opens Jobs.
- **Discovery and sharing:** `internal/skills` scans the project's skill folders from the git root
  (`.agents/skills`, `.claude/skills`, `.github/skills`, `.opencode/skills`, `.opencode/skill`,
  `.agent/skills`, `.codex/skills`). Canonical project skills live in `.agents/skills/<name>/SKILL.md`
  (read by Antigravity, Codex, Copilot and OpenCode); `skills.Sync` keeps a relative symlink
  `.claude/skills/<name> → ../../.agents/skills/<name>` so Claude Code sees them too. A skill found
  only in a CLI-specific folder shows which agents see it (`✻▲◉◎▣` vs dim `·`) and offers **Share
  with all agents** in its menu to move it into `.agents/skills/` and link `.claude/skills/`.
- **Validation:** checks `SKILL.md` for YAML front matter (`---`), `name` (lowercase letters,
  digits and single hyphens, ≤ 64 chars, matching the folder) and `description` (non-empty, ≤ 1024
  chars). A problem marks the row with `⚠` and explains it on the subtitle line.
- **Authoring and actions:** one full-width **✨ New skill…** button (v0.37, D33) opens the New
  skill dialog (`internal/skilldialog`, `imux __skill dialog` → a popup of at most 78×22 running
  `imux __skill new`). Step 1 asks who writes the skill: an agent in a new pane (config order;
  the current pane's agent chosen first, not-installed ones dimmed, a limited one marked), `h`
  the agent of the current pane ("knows this conversation"), or `t` a blank `SKILL.md`. Step 2 is
  a text box (word wrap, ←→↑↓, Home/End, Delete, Ctrl+W, Ctrl+U, bracketed paste; an Enter that
  arrives with more text is a pasted newline) for what the skill should do, under a summary of
  the guide the agent gets; or the template's name, with its slug's path and a warning when it is
  taken. The dialog only asks: an agent's answer goes to `@imux_skill_text` and `imux __skill
  write --agent A | --here` runs in the background once the popup closes. `skills.WritePrompt`
  puts i-mux's guide first (where to save, front matter, description rules, checked steps) and
  the description last; with an empty description the agent is told to ask first, in the UI's
  language. `--agent` starts the agent with it as its first message (`workspace.StartPrompt`:
  beside the target pane, below it when the pane is narrower than 120 columns, or in the "No
  agents" pane's place; named "new skill"; pasted when the template takes no prompt); `--here`
  pastes it into the target pane. A template is created, linked and opened in the editor in the
  same popup. Right-clicking the view's empty space offers **New skill…** and **Blank
  SKILL.md…** (the dialog at the name). Clicking a skill edits its `SKILL.md`; clicking **✨**
  on a skill row (or right-clicking the row) opens its menu: **Open**, **View**, **Add to
  Agent**, **Improve with Agent**, **Share with all agents**, and **Delete** (to the Trash,
  removing its links too). Every menu and dialog passes paths and pane ids in `@imux_skill*`
  options, never in a menu's command or a popup's.

#### Nerd Font setup (v0.38, D34)

- **`imux font`** prints the icons setting, whether i-mux's font (or another Nerd Font) is
  installed, and each terminal's font. **`imux font install`** prints what it will do and asks
  (`--yes` does not; without a terminal to ask on, or with no answer, nothing changes), then:
  downloads `JetBrainsMono.tar.xz` of Nerd Fonts v3.5.1 (7 MB; `IMUX_NERD_FONT_URL` for a mirror),
  checks its SHA-256 (pinned, as the release's `SHA-256.txt` has it), unpacks the Regular, Bold,
  Italic and BoldItalic styles with `tar -xJf`, and copies them (unless the same file is there:
  Windows keeps a font in use locked). `--check` exits 1 unless a Nerd Font is installed and every
  terminal i-mux can set uses one (the installer asks only then). Settings → **Install the Nerd
  Font for the icons…** (`f`) runs it in a popup.
- **Where** (`internal/nerdfont`): macOS `~/Library/Fonts`; Linux `$XDG_DATA_HOME/fonts` then
  `fc-cache -f`; WSL the Windows user's `%LOCALAPPDATA%\Microsoft\Windows\Fonts` (`cmd.exe` names
  the folders, `wslpath` maps them), registered like Windows' own per-user install
  (`reg.exe add HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts /v "JetBrainsMono NF
  Regular (TrueType)" …`) and loaded at once (`AddFontResource`, `WM_FONTCHANGE` through
  PowerShell; a terminal may still want a restart). No administrator rights anywhere.
- **Terminals:** Windows Terminal (`profiles.defaults.font.face`, every profile and the sessions
  Windows hands to it; release, preview and unpackaged installs) and VS Code (`terminal.integrated.
  fontFamily`, put first in the list: the old fonts stay as fallbacks), when their settings file
  exists and does not name a Nerd Font yet. The family is `JetBrainsMono NF` on Windows (the font's
  legacy family name, which GDI and DirectWrite both find) and `JetBrainsMono Nerd Font` elsewhere
  (its typographic name). `internal/jsonc` changes that one value in the JSON-with-comments file
  and keeps every other byte (comments, order, trailing commas, CRLF, BOM); the file is written in
  place (it may be a link into dotfiles), the first change keeps `settings.json.imux-backup`.
- **Icons** become `nerd` when a terminal i-mux knows uses a Nerd Font (on Linux always:
  fontconfig finds it for any terminal), else `auto` if they were `emoji`; the sidebars redraw.
  Terminal.app, iTerm2 and other terminals are told where to pick the font.
- **Installer and doctor:** `install.sh` asks (`--yes` installs, `--no-font` / `IMUX_NO_FONT=1`
  skips) unless `imux font --check` passes; `imux doctor` says whether the font is in place.

#### Versions and updates (v0.34)

- **Where:** Settings → **Versions and updates…** (key `c`), a popup running `imux versions
  --popup`; `imux versions` prints the same list.
- **Rows:** i-mux (`imux update`, which brings the engine with it; "the newest" when the last check
  says so), then the agents in config order. Each shows the version read now (agents: `--version`, which also refreshes
  state.json's bin cache, kept for a day otherwise) and what updates it.
- **Agents:** their own updaters (`claude update`, `copilot update`, `agy update`, `opencode
  upgrade`; OpenCode 1 `upgrade --major`); Codex has none, so npm or Homebrew by where it lives.
  A missing agent shows the command that installs it, the one Install now runs (§9.3 "Not
  installed"), and its letter runs it there (v0.62.5, D79); without the program the command
  starts with (npm, curl, brew) the row says how to get it and its letter runs nothing. An
  install that finished with the agent still not found says so, as Install now does.
- **No network:** whether a newer CLI is out is its updater's business; i-mux only knows its own
  latest release (the daily check).

#### Notifications (v0.28)

- **When:** an agent pane goes from working to idle after working at least 10 s ("Claude
  finished"), or starts asking ("Claude needs you"). Not when the user is looking at it: a client
  whose terminal has the focus (`client_flags` has `focused`; `focus-events on`) shows the pane's
  window. At most one of each kind per pane per 30 s (a question right after "finished" still
  comes). With notifications on, the watcher reads the agents' screens with no client attached
  too (at the idle interval): a closed terminal is when they matter most.
- **Text:** title "Claude finished · opcua-qtclient" (the pane's name when it has one, else the
  agent; the project folder); the message is the tab and what to do ("Click the tab to look").
- **How**, in order, the first that works:
  1. `[notify] command`: run with the title and the message as arguments (a phone push, …);
  2. macOS: `osascript -e 'display notification … with title … [sound name "Glass"]'`;
  3. Linux: `notify-send -a i-mux [-h string:sound-name:message-new-instant] title message`, else
     `gdbus call --session … org.freedesktop.Notifications.Notify` (needs the desktop session's
     D-Bus: the watcher inherits it from the engine server);
  4. otherwise (SSH, no desktop): the terminal's own notification, written to each client's
     tty: OSC 9 for iTerm2 (`\e]9;title: message\a`), OSC 777 for the others
     (`\e]777;notify;title;message\a`: Ghostty, WezTerm, foot, GNOME Terminal and other VTE
     ones, kitty); terminals that know neither ignore it.
  Every notification also shows as an engine message on the clients.
- **Settings:** "Notifications: On/Off" (n) and "Notification sound: On/Off" (`[notify] enabled`,
  `sound`; default on). The e2e tests turn them off unless a test turns them on with a
  `command` that logs.

#### Agent bar

Each region is marked with `#[range=user|imux:<x>]`. A left click fires `MouseDown1Status`, and
the binding (§9.2) passes `#{mouse_status_range}` to `imux __click`.

| Region | Range | Click does |
|---|---|---|
| `▶ Claude` (current agent of the active pane, reverse video) | `imux:cur` | opens the pane menu |
| `Gemini`, `Codex`, … (installed agents) | `imux:<agent>` | **switches the active pane to that agent with context**, same as the menu item |
| a limited agent, e.g. `Codex ⛔15:00` | `imux:<agent>` | asks first in a one-line menu: "Codex is limited until 15:00. Switch anyway?" |
| `Copilot (not installed)`, dimmed | `imux:<agent>` | shows the install hint (`display-message`) |
| `⧉ Sessions` | `imux:sessions` | opens the session picker |
| `☰` | `imux:menu` | opens the pane menu |

- Range arguments must be ≤ 15 bytes (the engine limit, verified). The longest, `imux:sessions`, is 13.
- `status-format[1]` is generated from the config `order` and the bin cache.
  - Highlighting uses conditional formats (`#{?#{==:#{@imux_agent},gemini},#[reverse],}`) on the
    active pane's options.
  - Limit markers read global options `@imux_lim_<agent>`, which the watcher sets.
  - i-mux regenerates the format only when the installed agents or the config change.
- In a plain-shell pane (no agent running), clicking an agent starts it there. It carries context
  from the pane's last trail entry if one exists, and starts fresh otherwise.
- With `workspace.mouse = false` the bar is just an indicator; everything stays reachable by keyboard.
- Two status lines need `status 2` (the engine ≥ 2.9). Setting `workspace.agent_bar = false` hides the bar.

#### Moving a pane with the mouse (D141)

- **The handle:** a pane's title, its border label at the top of the pane ("Claude · opus",
  "Editor", "Terminal"). A press on the label and a drag start moving the pane; a drag on a
  border anywhere else resizes, as before. The sidebar's label is no handle, and no drag starts
  in a zoomed window.
- **Where it goes:** while the button is held the engine draws a drop zone over the pane under
  the pointer, as VS Code does over an editor group: its left, right, top or bottom part, by the
  edge the pointer is nearest, and the pane splits there with the dragged pane on that side
  (`join-pane -h` / `-v`, `-b` for left and top); its centre, and the two panes swap
  (`swap-pane`). Over a tab of the tab bar, the tab is marked and the pane moves into that tab,
  to the right of its active pane (`join-pane -h`); over the bar outside the tabs, the pane gets
  a new tab of its own at the end of the bar (D152). A sidebar is no target (the engine's pane
  option, set on sidebars). The zone covers what the drop gives: the half of the pane by that
  edge, or the whole pane for a swap.
- **Ending:** the release moves the pane and gives it the focus, wherever it went; Esc, a
  release over the dragged pane or outside every pane cancels, and nothing moves. A tab's only
  agent pane can go into another tab; the tab it leaves keeps its sidebar and behaves as when
  its last pane exits.
- **After a move:** the engine fires `pane-moved` (tmux 3.8's hook), which runs `imux
  __pane-moved <old window> <pane>`: a tab left with only its sidebar closes, as when its last agent
  closes (a move into another tab never empties the project, so the "No agents" pane is not
  needed), a pane moved into a new tab gives that tab its sidebar (D152), and the sidebars
  redraw. The tab names and border labels follow the panes, as they
  are the panes' options; the sidebars keep their width (the drop splits an agent's cell, never
  the sidebar's); snapshots record the new layout. The editor pane moves like any pane; a tab
  that ends up with two editors opens files in the first.
- **Clicks on the label:** a press on it is `MouseDown1Control0` now, not a border's press: it
  focuses the pane, and a right press opens the pane's menu as on its border.
- **The binding** (`engine.conf`, with the mouse on): the label in `pane-border-format` is a
  `#[range=control|0]` range, as tmux 3.8 marks a press there, and `MouseDrag1Control0` runs
  `move-pane -M`; `MouseDrag1Border` (a border anywhere else) still resizes. Sidebars get the
  engine's `drag-drop off` pane flag when they start, so neither this nor tmux's Alt+drag
  defaults move them and nothing is dropped on them; the zone is drawn in the engine's
  `pane-drop-style`, set from the theme (i-mux-core's E20, C12.4).
- **Systems:** the drag and the zone are the engine's, the same on macOS, Linux, WSL and
  Windows (ConPTY reports mouse drags); no process starts while dragging. A terminal without
  mouse reporting keeps `prefix H/J/K/L` (D67).

#### Pane menu (`display-menu`, mouse or keyboard)

Opened by `Ctrl+\` (root table), `prefix a`, a click on `☰` or on the current agent, or a
right-click on a pane border. `imux __menu` builds the items from state and runs
`display-menu -c <client> -t <pane> -T "i-mux · <Agent>" -x C -y C …`:

1. If the current agent is limited: a disabled title line "Claude: limited until 15:00".
2. `Switch to <Agent> (with context)` for each other agent.
   - Disabled (`-` prefix) when the agent is not installed.
   - Suffix `(limited until HH:MM)` when it is limited.
   - Mnemonic keys `c` / `g` / `p` / `x`: **`Ctrl+\` `g` = switch to Gemini**.
3. `Sessions…` (key `s`) opens the session picker.
4. `New pane → <Agent>`, one per installed agent.
5. `Preview handoff` (`display-popup -E -w 90% -h 90% "imux handoff --pane %N --print | LESSCHARSET=utf-8 less -R"`;
   UTF-8 whatever the popup's locale).
6. `Limits` (`display-popup -E "imux limits --pager"`).
7. `Close pane`.

Each item runs `run-shell -b "<imux> <subcommand> --pane %N …"`. Inside menus you can use the
arrow keys and Enter, the mnemonic keys, Esc to close, or click an item.

#### Session picker

Opened by `⧉ Sessions`, menu → `Sessions…`, `prefix S` or `imux pick`. It is a `display-menu`:

```
 Sessions · ~/proj
 ─────────────────────────────────────────────
 Claude   12 min ago   fix the login redirect…   (1)
 Gemini   2 h ago      review src/auth.ts        (2)
 Codex    yesterday    add rate limiter          (3)
 Claude   3 days ago   set up CI                 (4)
 ─────────────────────────────────────────────
 More…                                           (m)
```

- Rows show conversations of all installed agents for the pane's project dir (`@imux_cwd`),
  newest first, up to 9 per page.
- The preview is the conversation's first user request: cleaned, one line, 40 characters.
  It is shown only on the user's own screen and never logged.
- Selecting a row opens a second menu for that conversation:
  - `Continue in <its agent> (resume)`: only when the agent supports native resume (§7.5).
  - `Continue in <other agent> (with context)`: a handoff built from *that* conversation.
  - `Preview handoff`.
  - The target is the pane the picker was opened from. `… in new pane` variants open a split.
- Cost: only metadata and the first user message are read, from the head window of each file,
  capped at 50 candidate files. Target < 150 ms to show the menu.

#### Keys (defaults, configurable)

| Key | Action |
|---|---|
| `Ctrl+\` | pane menu (root table, no prefix) |
| `prefix a` | pane menu |
| `prefix S` | session picker (`prefix s` stays the engine's own session tree) |
| left click on an agent-bar entry | switch the active pane to that agent with context |
| right click on a pane border | that pane's menu |

- `Ctrl+\` is SIGQUIT in cooked mode. Binding it means shells inside imux panes lose that key; acceptable.
- Pass-through in VS Code's terminal is Q1.
- Menu latency target: < 100 ms from key press or click (one i-mux exec plus one engine exec).

#### Source Control like VS Code (v0.49, D58)

```
 SOURCE CONTROL                 ⟳ ⋯
 ⎇ main ▾  ↑1 ↓0             ⏬ ⏫ 🔃
 ░ Message (Enter to commit)    ░
 [        ✓ Commit         ]  ▾
 ▾ MERGE CHANGES  1               +
   !  api.go  internal
 ▾ STAGED CHANGES  1              −
   M  a.go                +3 −1   −
 ▾ CHANGES  2                   ⏪ ➕
   M  b.go                +1    ⏪ ➕
   U  c.txt                     ⏪ ➕
 ▾ HISTORY  50
   ● ↑ 1a2b3c4 (main) feat: login  2h
   ● 9f8e7d6 (origin/main) fix: …  1d
```

- **⋯ More Actions** (title, next to ⟳): VS Code's menu, in its order and groups: View & Sort ›;
  Pull, Push, Clone…, Checkout to…, Fetch; Commit ›, Changes ›, Pull, Push ›, Branch ›, Remote ›,
  Stash ›, Tags ›, Worktrees ›; Show Git Output. A submenu (`imux __scm menu <name>`) opens where
  its menu was, with ‹ Back first. Its items:
  - **View & Sort:** View as List / View as Tree; Sort by Name / Path / Status (● the current).
  - **Commit:** Commit, Commit Staged, Commit All, Undo Last Commit (`git reset --soft HEAD~`; the
    first commit: `git update-ref -d HEAD`), Abort Rebase / Merge / Cherry-Pick / Revert (only
    during one); Commit (Amend), Commit Staged (Amend), Commit All (Amend); Commit (Signed Off),
    Commit Staged (Signed Off), Commit All (Signed Off).
  - **Changes:** Stage All Changes, Unstage All Changes, Discard All Changes (asks).
  - **Pull, Push:** Sync; Pull, Pull (Rebase), Pull from…; Push, Push to…, Push Tags; Fetch,
    Fetch (Prune), Fetch From All Remotes.
  - **Branch:** Merge…, Rebase Branch…; Create Branch…, Create Branch From…; Rename Branch…,
    Delete Branch… (not merged: asks to force), Delete Remote Branch… (asks); Publish Branch….
  - **Remote:** Add Remote… (its name, then its URL), Remove Remote… (asks).
  - **Stash:** Stash…, Stash (Include Untracked)…, Stash Staged…; Apply Latest Stash, Apply
    Stash…; Pop Latest Stash, Pop Stash…; Drop Stash…, Drop All Stashes… (both ask); View Stash….
  - **Tags:** Create Tag… (a name, then a message: annotated; none: lightweight), Delete Tag…,
    Delete Remote Tag… (asks).
  - **Worktrees:** Create Worktree… (a branch, or a new one, in `<project>.worktrees/<branch>`
    next to the project), Open Worktree… (as an i-mux project, `imux open`), Delete Worktree…
    (asks; one with changes asks again to force).
- **Quick Pick** (`imux __quickpick <id>`, a popup like Go to File): its title, an input that
  filters as one types (Go to File's matching), the items in groups (branches, remote branches,
  tags, …) with a description each (the commit's subject, a stash's branch, a remote's URL).
  ↑ ↓, the wheel and the pointer move; Enter or a click chooses; Esc closes. Typing lists the
  best matches first and the fixed items (+ Create new branch…) after them, as VS Code does, so
  Enter takes the best match. Its items run imux with an argv: actions that print (merge,
  rebase, push…) in the same popup, the others once it closed, as the engine shows one popup at a time
  and no menu or prompt over it: the popup keeps the choice in `menus/<id>.run.json`, and
  `run-shell -b "imux __quickpick --run <id>"`, queued after the popup, runs it. **Checkout to…**
  (also a click on the branch row, as VS Code's status bar): + Create new branch…, + Create new
  branch from…, Checkout detached…, then the branches, the remote branches (a local branch
  tracking it is made, or switched to) and the tags (detached). What was typed is the new
  branch's name to start from.
- **Asking:** names on the command prompt (`@imux_git`); the commit message in the box above
  Commit (v0.55, D65; "The commit message box"); what cannot be undone asks in a menu first.
- **Where git runs:** local actions at once, with a message; network ones (pull, push, fetch,
  sync, publish, clone, deleting a remote branch or tag) and the ones that may stop on a conflict
  (merge, rebase, pull (rebase), cherry-pick, revert, continue) in a popup showing git's output
  (with `--progress`, as it goes to a pipe too), ending on "press Enter". Every command i-mux runs
  from the view, with its exit and what git said (a progress line as it ended), goes to
  `~/.imux/git.log` (the last 256 KB); Show Git Output pages it.
- **Commit button:** "✓ Commit" commits the box's message; while a merge is under way "✓ Commit
  Merge" (the box's message, else `git commit --no-edit`); during a rebase, cherry-pick or revert
  "✓ Continue" (`--continue`, `GIT_EDITOR=true`, in a popup). ▾ next to it: Commit, Commit
  (Amend), Commit & Push, Commit & Sync (the commit, then the push or sync popup).
- **Branch row:** a click opens Checkout to…; with no upstream ☁ Publish takes Sync's place.
- **Sections:** MERGE CHANGES (conflicted files; + stages them: resolved), STAGED CHANGES,
  CHANGES. Letters as VS Code's: U untracked (green), ! conflict (red), M, A, D, R. Files list as a
  list or a tree (`@imux_scm_view` = `tree`), sorted by path (default), name or status
  (`@imux_scm_sort`), both global like `@imux_fold`. The tree joins folders with one child
  (`internal/api`); a folder row folds (per sidebar) and carries its section's buttons for all
  under it.
- **Right-click on a file:** Open Changes, Open File, Open File (HEAD); Stage / Unstage Changes,
  Discard Changes; Add to .gitignore (untracked); Reveal in Explorer View, Reveal in Finder /
  File Explorer; Copy Path, Copy Relative Path. Like the explorer's menu, it reads its file from
  `@imux_file` and `@imux_file_root`.
- **HISTORY** is a graph: `git log --graph --topo-order` of HEAD and its upstream, 50 commits,
  read again only when a ref moved (HEAD, the upstream, `for-each-ref`). Lanes as ● │ ╱ ╲, the
  refs as labels (the branch cyan, remote branches dim, tags yellow), ↑ for commits not pushed
  and ↓ for incoming ones. A click shows the commit (`git show`); a right-click: Open Changes,
  Checkout (Detached), Create Branch…, Create Tag…, Cherry Pick, Revert, Copy Commit ID, Copy
  Commit Message.
- **Not a repository:** Initialize Repository (`git init`) and Clone Repository… buttons, as
  VS Code's.
- Menu commands carry no repository data: the folder is in `@imux_scm_cwd` (set by the sidebar
  as it opens a menu), a file in `@imux_file`, a commit in `@imux_scm_commit` (a hash); Quick Pick
  items are argv. A branch named `$(…)` or `#H` stays a name.

#### The commit message box (v0.55, D65)

```
 SOURCE CONTROL                 ⟳ ⋯
 ⎇ main ▾  ↑1 ↓0             ⏬ ⏫ 🔃
▎ fix: keep the sidebar's width    ░     ← the box (VS Code's input): lighter, with ▎
▎ when a client attaches█          ░       before it, while it takes the keys; it wraps
 [        ✓ Commit         ]  ▾            and grows to six rows
```

- **Where:** between the branch row and the Commit button, the view's whole width; empty, it
  shows a hint as VS Code's does: "Message (Enter to commit)" (the branch is on the row above).
- **Typing:** a click puts the cursor where it was clicked (Enter on the box, with the keyboard
  selection, at the end); the sidebar's pane takes the keys while the cursor is in it, and its
  other keys (1–6, q, …) are typed. ← → Home End (Ctrl+A, Ctrl+E) move; ↑ ↓ go a line up or
  down; Backspace, Delete, Ctrl+U (to the start of the line), Ctrl+W (the word before) delete; a
  paste goes in as it is (the sidebar turns bracketed paste on). **Enter** does what the Commit
  button does; **Ctrl+J** or **Alt+Enter** starts a new line (a body under the subject); **Esc**
  or Tab leaves the box, the message kept, and so does a click elsewhere. The pane losing focus
  (focus events, `focus-events on`) hides the cursor until it is back.
- **Committing:** Commit, Enter, and every commit item of ▾ and of ⋯ › Commit run `imux __scm
  ask <commit…>`. With a message in the box it commits at once with it (`imux __git commit
  --draft`, the same mode, amend, sign-off, push or sync as before); the amend items with an
  empty box keep the last message (`--no-edit`). With none, the box asks for it: the cursor goes
  in and its hint, in yellow, names the command ("Message (Commit & Push)"; Commit with none:
  "Type a message, then Enter");
  only without a sidebar to ask does the command prompt ask (as before). A commit leaves the box
  empty; one that fails keeps the message.
- **Kept while it is written:** `~/.imux/commit/<hash of the project folder>.txt` (0600), written
  as it is typed: every sidebar of the project shows it (each reads it again as it redraws), a
  sidebar's restart (an upgrade) keeps it, and `imux __git commit
  --draft` reads it, so the message is never in an engine or shell command line (D58). A commit
  made with it deletes it (unless it was changed meanwhile). A menu reaches its sidebar through
  the sidebar pane's option `@imux_commit_ask` (a fixed word: which commit), which the sidebar
  reads at its next redraw.
- **Code:** `internal/sidebar/commitbox.go` (the box: editing, wrapping, drawing, the file);
  `internal/cli/commands_scm.go` (`ask` for the commit items); `__git commit --draft`.

#### Scheduler / Jobs (v0.51, D61; named Jobs in v0.52, D62)

The rail's ⏰ **Jobs** view (after Git; the separate 🧩 Skills rail tab was removed in v0.52, D62)
runs the project's own agents and skills, now or on a schedule while i-mux is open, and shows
what they do as they do it. The user writes nothing: what to do is in the agent or skill already
written (in the agent CLIs, or by hand; i-mux does not write agents).

```
 JOBS · scc                           ✨  🔄
 ▾ SCHEDULED  2
   ✻  sim-tag                      🚀  ⋯
     every 5 min · Claude · haiku → 12:10
     ✓ 12:05 v2.3 is out: pipeline started
   ◉  docs-check                   🛑  ⋯
     daily 09:00 · Copilot
     ⠹ running · 2m
 ▾ AGENTS  2
   ◉  by-hand                      🚀  ⋯
     · 11:58 nothing new
   ✻  release-helper  personal     🚀  ⋯
     Prepares a release
 ▾ SKILLS  2
   🧩 release-notes                🚀  ⋯
     Writes release notes
   🧩 Broken                       🚀  ⋯
     ⚠ the name must match the folder
```

- **What it lists** (the project root, as Skills): agents from `.claude/agents/*.md` (Claude
  Code), `.github/agents/*.agent.md` and `*.md` (Copilot), `.opencode/agent(s)/*.md` (OpenCode),
  `.agents/agents/*.md` (any CLI), and the personal ones in `~/.claude/agents` and
  `~/.copilot/agents`; their name and description come from the front matter (else the file's
  name). Then the project's skills. One with a time goes to SCHEDULED, with its time, CLI and
  model and, on the right, its next run; under them the run going on, or the last run's state
  and first line (the news gets the row's whole width). The others stay among AGENTS and
  SKILLS, under their name their run going on or their last run (one run by hand), else their
  description; a skill with a front-matter problem (as the Skills view checked it, §
  "Skills") has `⚠` and the problem in yellow instead (v0.56, D66). With nothing scheduled a hint
  says what 🚀 does; an empty view says where definitions go. Key `6` opens the view (`5` until v0.62, D74).
- **Skills from Jobs** (v0.56, D66): **✨** in the title opens the New skill dialog (§ "Skills");
  a right-click on the title or the view's empty space offers New skill… and Blank SKILL.md….
  While the view shows, `skills.Sync` links `.agents/skills` into `.claude/skills` (D32), as the
  Skills view did.
- **🚀: the Run panel** (one popup, no chain of menus, no form): everything is chosen already,
  and Enter runs it.

  ```
   🚀 sim-tag  · agent · scc
   Watches the simulator's tags
  ──────────────────────────────────────────────────────────────
   ▸ Run with   ✻ Claude  ▲ Antigravity  ◉ Copilot  ◎ Codex
     Model      Default  sonnet  opus  haiku  ✎ other…
     When       Now  every 5 min  every 15 min  hourly  daily 09:00  ✎ other…
     Access     Full  Read only

   Runs now with Claude, full access, in scc.

                                              🚀 Run now    Cancel
   ↑↓ row · ←→ choose · type a model or a time · Enter run · Esc close
  ```

  The rows: the installed agent CLIs (the definition's own first; its letter chooses one, a
  limited one warns until when); the model: Default (the agent's own `model`, else the CLI's),
  the ones used before, the CLI's (`agy models`, Claude's aliases from `claude --help`,
  `opencode models`, `auto` for Copilot; `~/.imux/models.json` keeps them a day, loaded while
  the panel is open) and ✎ one typed; when: Now, every 5 or 15 minutes, every hour on the hour,
  every day at 09:00, or ✎ one typed (`10m`, `2h`, `hourly`, `09:00 18:30`, Turkish units too);
  the access, full by default (it runs alone). What it ran with last is chosen. A sentence says
  what Enter does ("Runs every 5 min with Claude, full access, in scc. The first run starts
  now."); the button is 🚀 Run now, or ⏰ Schedule with a time. Arrows, Tab, letters, typing and
  clicks work; a row too long for the popup scrolls (‹ ›). Enter keeps the choice in
  `schedules.toml` (a run by hand keeps an entry without a time) and starts the run: now, or
  an interval schedule at once and a calendar one at its next time. ⋯ → Schedule… opens the
  panel at its time.
- **The output, live:** a run started from the panel opens its output in a large popup that
  follows it: a header (a spinner, or how it ended; the name, CLI and model; how long it has
  run, or when and how long it took; the command line, the prompt as `<prompt>`), then the
  agent's words (its Markdown drawn: headings, **bold**, `code`, lists, quotes, code blocks),
  each tool call as `● Tool argument` with `⎿` its result's first line and how many more (red
  when it failed), and errors. `s` stops the run, Esc or q closes the popup (the run goes on),
  ↑↓ and the wheel scroll (it follows the end unless scrolled up), / searches. A click on an
  item that ran shows its output (the run going on, else the last one); History… shows an
  older one. The agent CLIs stream: Claude `--output-format stream-json --verbose`, Copilot
  `--output-format json`, Antigravity `--output-format stream-json`, read event by event
  (`auto.Output`); Codex and OpenCode print text, shown as it comes. Text from the agent and its
  tools is drawn without escapes or control characters (tabs as spaces).
- **Running:** the watcher looks every 20 s (`IMUX_AUTO_CHECK` in tests) for schedules that are
  due (not paused, not running, their definition still there): an interval after the last run's
  start; a calendar time after the last run (or after the schedule was made), so a time missed
  while i-mux was closed runs once when it opens. It starts `imux __auto exec <id>` detached,
  which holds `auto/<id>/run.lock` while it runs: in the project folder, stdin empty, the agent
  CLI's PATH, `NO_COLOR=1`, no `TMUX`, killed with its process group after the timeout (20 min,
  or the schedule's `timeout`). Its output goes to `auto/<id>/<start>.log` line by line (a line
  of stdout and one of stderr never mix, so a JSON event is never cut); `current.json` names
  the run going on (its process group, log, CLI, model and command line). A CLI that is not
  installed or is limited makes the run "skipped". A start on schedule looks again once it
  holds the lock: the watcher and the panel's start at once may both start one, and the second,
  which waited for the first's lock, is not due any more. A sidebar's `Running` check holds the
  lock for a moment, so a run tries it for 200 ms.
- **The command line** (the headless flag first):
  - Claude: `claude -p --output-format stream-json --verbose --session-id <uuid> [--agent <name>]
    [--model M] --dangerously-skip-permissions` (read only: `--permission-mode dontAsk`);
  - Copilot: `copilot -p <prompt> [--agent <name>] [--model M] --allow-all --output-format json
    --no-color` (read only: no `--allow-all`);
  - Antigravity: `agy -p <prompt> --output-format stream-json [--model M]
    --dangerously-skip-permissions` (read only: `--mode plan`);
  - Codex: `codex exec --skip-git-repo-check --color never --output-last-message <file> [-m M]
    --dangerously-bypass-approvals-and-sandbox` (read only: `--sandbox read-only`);
  - OpenCode: `opencode run [--agent <name>] [-m M]` (its config decides).
  `--agent` when the CLI runs its own kind of definition (Claude a `.claude/agents` one, Copilot
  a `.github/agents` one, OpenCode an `.opencode` one); otherwise the prompt starts with the
  definition's instructions (its body), or for a skill "use the Agent Skill at <path>". The
  prompt (English, model-facing) says it runs unattended (on a schedule, or started by hand),
  gives the last run's report (its memory between runs), asks for a short report in the UI's
  language, and for exactly `IMUX_NOTHING_NEW` when there is nothing new.
- **A run's result:** `ok` (a report: the stream's answer, Claude's `result`, Copilot's last
  message, Antigravity's `response`; a text CLI's output), `quiet` (`IMUX_NOTHING_NEW`),
  `failed` (non-zero exit or the stream's error: its first line, else the last line of the
  error output), `timeout`, `stopped` or `skipped`, with the report's first line, the log, the
  command line and the CLI's session (Claude, Copilot, Antigravity). A run with a report
  notifies (§ "Notifications": the system's and the clients' status line), and a failure after
  a run that did not fail (not one every five minutes); a quiet one does not.
- **The item menu** (⋯ or right-click): Run… (the panel) / Stop, Output, History… (a Quick Pick
  of the runs), Continue in a pane (`imux split <cli> --from-session` for a run with a
  session), Schedule… or Change schedule… (the panel at its time), Pause / Resume, Open
  definition, Remove schedule… or Forget runs… (asked first; its runs go too); for a skill then
  Add to Agent, Improve with Agent, Share with all agents (when it is not in `.agents/skills`
  and linked) and Delete skill… (`imux __auto skill <op> <id>` sets the `@imux_skill*` options
  and runs `imux __skill <op>`, v0.56, D66). A shared skill's schedule and runs follow it to
  its new id (`auto.Move`: the id is its file's, v0.56.3). Every row has ⋯ (v0.56; before, only one with a
  schedule or a run had it). 🚀 on an item opens the panel, 🛑 stops its run, a click shows its
  output (the panel before its first run).
- **The rail's badge** counts the runs going on, as the Agents icon counts working agents.
- Menu commands carry no names or paths (D58): a definition is a 12-hex-digit id (a hash of the
  project and the file) and the project is in `@imux_auto_cwd`. `imux __auto`: `run <id>
  [--at-when]` opens the panel in a popup (`dialog`), whose choice runs `log <id> --after T`
  once it closed (a client shows one popup at a time); `show` is the output view (the pager's
  `Live` mode: it asks for the header and lines again while the run goes on); `exec` is a run.
  Code: `internal/auto` (definitions, times, store, runs, command lines, `stream.go` the CLIs'
  events), `internal/autodialog` (the Run panel), `internal/autoview` (the output drawn),
  `internal/autoui` (menus, Quick Picks), `imux __auto`, the sidebar's `auto.go`.

### 9.4 Pane options

| Option | Example | Written by | Meaning |
|---|---|---|---|
| `@imux_agent` | `claude` | start/switch, cleared by pane-died | agent currently running in the pane |
| `@imux_start` | `1762352000123` | start/switch | unix ms when the current agent was launched |
| `@imux_cwd` | `/Users/x/proj` | start | project directory (stable even if the agent cd's) |
| `@imux_label` | `Claude · opus` | start/switch | border label |
| `@imux_flag` | `⛔ 15:00` | watcher | per-pane limit marker in the border |
| `@imux_trail` | JSON `[TrailEntry…]` | start/switch | history of runs in this pane (max 10) |
| `@imux_fallback` | path to spec | switch (resume) | fallback LaunchSpec if a resume dies within 10 s |
| `@imux_lock` | pid | switch | guards against concurrent switches on one pane |
| `@imux_env` | `glm` | `imux env apply`/`clear` | the environment the pane's programs run with (D84) |
| `@imux_role` | `editor` | the sidebar, the "No agents" pane, the editor's opener | what i-mux draws in the pane: `sidebar`, `empty` ("No agents"), `editor` (D138); none for agents and terminals |
| `@imux_editor_pid` | `48213` | the editor | the editor process, woken when a file is handed over (D138) |
| `@imux_editor_open` | `17 {"path":…}` | the editor's opener, OPEN FILES | the last file handed over: a sequence number and the request (D138); with `"op"` an operation on its tabs: `close`, `close-others`, `close-saved`, `close-all`, `save-all` (D142) |
| `@imux_editor_files` | `{"files":[{"path":…,"line":12,"dirty":true}],"active":0}` | the editor | its tabs, for snapshots (a restored tab of i-mux opens them again, D138, T131.3) and OPEN FILES (D142): recorded at once when a file opens, closes, moves or gets or loses its edits, which wakes the project's sidebars |
| `@imux_drag` | `/home/u/p/main.go` | the editor, the sidebar | the file a drag out of the pane carries, read and cleared by `imux __drop` when the engine's `drag-item` ends (D144) |

### 9.5 Launch, switch and exit mechanics

- **Launch:** `respawn-pane -k -t %N -c <cwd> <imux> __exec <spec>` (or `new-session` / `split-window`
  with the same command). `__exec`:
  1. reads the spec and deletes it;
  2. checks the argv size;
  3. sets `PATH`, `IMUX_PANE=%N` and `IMUX_AGENT=<id>`, plus any extra env;
  4. `chdir`s, then `syscall.Exec`s the agent.
- **Prompt injection:** `handoff.inject`:
  - `argv` (default): the prompt is in argv.
  - `paste`: launch without a prompt, wait until the screen is stable for 1.5 s (max 20 s), then
    `load-buffer` + `paste-buffer -p -d` + `Enter`. This avoids exposing the prompt in `ps`
    (§19). It is also the fallback for agents with no initial-prompt flag.
- **Kill semantics:** `respawn-pane -k` sends SIGHUP to the old agent. All four CLIs write their
  transcripts incrementally [observed: files grow during sessions], so only an in-flight streaming
  turn is lost, which is usually the limit message itself.
  - **The source session is parsed and the handoff file written *before* the kill.** Any error
    aborts the switch with the old agent still running.
- **Exit:**
  - imux panes set `remain-on-exit on` (pane option).
  - The `pane-died` hook runs `imux __pane-died %N <status>`, which:
    - if `@imux_fallback` is set and the agent died < 10 s after `@imux_start` with a non-zero
      status: respawns with the fallback spec (full handoff, new session) and notifies;
    - otherwise: closes the trail entry, clears `@imux_agent`, and respawns the pane with the
      user's login shell in `@imux_cwd`, so the user keeps a usable pane. The `on_exit = "close"`
      config value kills the pane instead.

## 10. Watcher daemon (limit detection)

- **Singleton:** `~/.imux/watch.pid` held with `flock(LOCK_EX|LOCK_NB)` for the process lifetime.
  A stale file is harmless because the lock dies with the process. The watcher writes its pid
  space-padded over the file, never truncating it first (v0.65.1): in the window between a
  truncate and the write, `__watch status` — the lock held, so running — read an empty file and
  reported `pid 0`.
- **Start:** `imux __watch ensure` (called when a project starts, restores or attaches, and by the
  `client-attached` hook) takes the lock or, if it is held, sends `SIGUSR1` (wake).
  Every sidebar also looks for a dead watcher every 15 s and starts it (D86).
  The daemon is the same binary started with `Setsid`, stdio to `/dev/null`, stderr to
  `~/.imux/watch.log`.
- **Runtime knobs:** `GOMAXPROCS=1`, `debug.SetGCPercent(50)`, `debug.SetMemoryLimit(12 MiB)`,
  regexes compiled once, buffers reused.
- **Loop:**
  1. `list-clients -F … \; list-panes -a -F '#{pane_id}\t#{@imux_agent}\t#{@imux_start}\t#{pane_dead}\t#{pane_height}\t#{session_name}'`
     (one exec).
  2. Server gone (`no server running`) → exit 0.
  3. No non-control clients → sleep `limits.idle_interval` (15 s) or until `SIGUSR1`.
  4. For live panes with `@imux_agent`, one batched exec of
     `display -p '\t\timux:%N' \; capture-pane -p -J -t %N \; …` (the visible screen; its last
     `limits.scan_lines` non-blank lines are scanned, because inline CLIs write from the top and a
     short session's message is not on the bottom rows). The delimiter line splits the output.
  5. Per pane, skip if the FNV-64 hash of the capture equals last tick's.
     Otherwise strip ANSI and normalize whitespace, then match each line against the agent's patterns.
  6. Sleep `limits.poll_interval` (2.5 s).
- **Patterns have a severity:**
  - `limit`: switch-worthy;
  - `warn`: "approaching", shown in the status bar only;
  - `ignore`: e.g. Claude's "Opus limit reached, now using Sonnet" model fallback.
- **False-positive guards:**
  - **Grace:** matches within 20 s of `@imux_start` go into the seen-set and never prompt.
    This covers resumed sessions that re-render an old limit message.
  - **Seen-set:** normalized matched lines per pane instance (pane id + `@imux_start`).
  - **Cooldown:** 10 minutes per pane after a prompt or action.
  - **Confirmation** in `ask` mode.
- **On a `limit` hit:**
  1. `state.json → limits[agent] = {at, text, reset_at, expires_at, source:"screen", pane}`.
     - `reset_at` is parsed from the text (§10.1).
     - `expires_at` is `reset_at`, or `at + limits.default_expiry` (5 h).
  2. Update `@imux_status` (global) and `@imux_flag` (pane), only when they change.
  3. Act by mode:
     - `ask`: `display-menu` on the client showing that pane's session (else the most recently
       active client), titled "<Agent> hit its limit (resets 15:00): continue in …", with one item
       per installed, non-limited agent in config order, plus "Dismiss".
     - `auto`: spawn `imux switch <first installed, non-limited agent in order> --pane %N
       --reason limit`, then `display-message`.
     - `off`: record and `display-message` only.
  - If every other agent is limited too: notify only.
- **Auto-approve (D112, D113):** with `on_permission = "approve"` the same tick's captures are read
  for a prompt at the bottom of each agent pane (`internal/approve`): the choices, followed only
  by blank lines, borders and key hints. One exec sends the key of the first choice whose text
  holds one of `approve_words` (D113, default "yes" and "allow", case-insensitive — the plain yes,
  choice 1, on every CLI today) and bumps the pane's `@imux_approved`, the count behind the row's
  "✓ N"; OpenCode's buttons are answered with Enter only after one more exec, `capture-pane -p -e`,
  shows the chosen button as the highlighted one. Once per prompt: a prompt still on screen 10 s
  after its key is left to the user as "Needs you" and never tried again. While no client is
  attached the screens are read at the idle interval, as they are for notifications.
- **Status bar:** `@imux_status` is rendered from state, e.g.
  `Claude ⛔15:00 · Gemini ● · Codex ●` (installed agents only; `◐` for `warn`).
  The watcher also sets the global options `@imux_lim_<agent>` (e.g. `⛔15:00`, or empty).
  The agent bar (§9.3) shows these next to each agent's name.
  Expired limits are dropped on the next tick.
- **Logging:** pane id, agent, pattern id and timestamps only. **Never screen text**, except the
  matched limit line, which goes to `state.json` only.

### 10.1 Default patterns and reset parsing

Patterns are RE2 (Go `regexp`), case-insensitive, matched per line. Users can extend them per agent.

| Agent | Severity | Pattern (simplified) | Source |
|---|---|---|---|
| claude | limit | `(5-hour\|weekly\|opus weekly\|usage) limit reached` | verified strings in the 1.0.110 bundle |
| claude | limit | `claude (ai )?usage limit reached` (incl. legacy `…\|<epoch>`) | verified (bundle) |
| claude | limit | `limit reached – contact an admin` | verified (bundle) |
| claude | limit | `you've hit your .* limit` | brief |
| claude | warn | `approaching (5-hour\|weekly\|opus weekly\|opus usage) limit` | verified (bundle) |
| claude | ignore | `opus limit reached, now using` | verified (bundle) |
| gemini | limit | `usage limit reached for`, `exhausted your daily quota` | verified (0.30.0 bundle) |
| gemini | limit | `quota exceeded`, `exceeded your current quota`, `RESOURCE_EXHAUSTED` | brief, unverified |
| copilot | limit | `exceeded your premium request allowance`, `(session\|weekly) limit reached` | brief, unverified |
| copilot | limit | `you('\|’)ve (hit\|reached) (your\|the) (session \|weekly )?rate limit` | `copilot help limits`, 1.0.118 (D139) |
| copilot | warn | `you('\|’)ve used over N% of your (session \|weekly )?usage limit` | `copilot help limits`, 1.0.118 (D139) |
| codex | limit | `you've hit your usage limit` | verified (0.38.0 binary) |
| opencode | limit | `rate limit (exceeded\|reached)`, `too many requests`, `429 … rate\|limit\|quota`, `quota (exceeded\|exhausted)`, `insufficient (credits\|quota\|balance)`, `out of (credits\|quota)` | the provider's wording, unverified |

Claude's real messages use ` ∙ ` as the separator ("5-hour limit reached ∙ resets 3pm"), not
" - ", so patterns must not depend on the separator.

Reset-time parser (`limits.ParseReset(text, now, loc)`), first match wins:

- `\|(\d{10})\b`: Claude's legacy epoch form. Exact.
- `resets? (?:at )?(\d{1,2})(?::(\d{2}))?\s*(am|pm)?(?:\s*\(([A-Za-z_]+/[A-Za-z_]+)\))?`:
  "resets 3pm", "resets 3:45pm (Europe/Istanbul)", "reset at 15:00".
  If the time is earlier than now, it is the next day. IANA zones load via embedded `time/tzdata`.
- `(?:resets?|reset at|until)\s+(\w{3,9}\s+\d{1,2}),?\s+(\d{1,2}(?::\d{2})?\s*(?:am|pm)?)`:
  dated weekly resets ("resets Nov 8, 9am").
- `try again in (\d+)\s*(seconds?|minutes?|hours?|days?)` (+ combos like `2 days 3 hours`).
- Otherwise there is no reset time and the limit expires after `limits.default_expiry`.

## 11. Limits panel (`imux limits`)

v1 uses local data only. Output is a table (or `--json`); in the engine it opens as a popup.

| Agent | Shown | Source |
|---|---|---|
| all | detected state, reset/expiry time, detected text | `state.json` |
| Claude | replies and tokens (in/out/cache) in the last 5 h; the plan's windows and a gateway's spend limit while they hold, else when Claude last reported and the user's own status line when it shows a percentage or money (D25, D139) | `message.usage` of recent `.jsonl` files, deduped by `message.id`. Files are read **backwards** until timestamps leave the window. The windows and the status line: `~/.imux/usage/claude.json`, written by `imux __statusline claude`. |
| Gemini | requests (gemini messages) and tokens today | `tokens` of chat files modified today |
| Copilot | the plan's quota while its period holds, else when Copilot last wrote it; AI credits and premium requests this month on this computer (D139) | the newest `quotaSnapshots.premium_interactions`; this month's `session.usage_record` (`copilotUsage.totalNanoAiu`) and the growth of `totalPremiumRequests` (`session.usage_checkpoint` / `session.shutdown`) since the month began, files read **backwards** |
| Codex | latest `rate_limits` percentages and reset times | newest `token_count` with `rate_limits` (if the CLI writes it, Q13) |

The panel footer suggests CodexBar (`brew install --cask codexbar`) for exact plan percentages.
Provider-API reading is a possible later, opt-in milestone.

## 12. Agent-to-agent bus

Agents use their own shell tool to call i-mux. Inside a pane, `TMUX`, `TMUX_PANE` and `IMUX_PANE` are set.

| Command | Behavior |
|---|---|
| `imux panes [--json]` | id, agent, label, cwd, idle/busy, seconds since the screen last changed |
| `imux read <target> [-n 60]` | `capture-pane -p -J`, last *n* lines, ANSI stripped |
| `imux send <target> "<msg>" [--wait-idle] [--no-enter]` | prefix `[from <agent> <pane>] `, write a 0600 temp file, `load-buffer -b imux-<rand>`, `paste-buffer -p -d -t <target>` (bracketed paste only if the app enabled it, [verified] in the man page), wait 150 ms, `send-keys Enter` |
| `imux wait <target> [--timeout 600] [--idle 5s] [--print]` | poll the capture hash every 1 s; idle once unchanged for `bus.idle_after`. Exit 0 = idle, 124 = timeout. Spinners and elapsed timers change the screen, so a stable screen means idle. |
| `imux snippet [claude\|gemini\|agents]` | prints a block the user may paste into CLAUDE.md / GEMINI.md / AGENTS.md. **i-mux never edits these files.** |

- **Target syntax:** `%N`, or an agent name. An agent name resolves to the unique pane with
  that `@imux_agent` in the caller's session, then server-wide. If ambiguous, the command fails
  and lists the candidates.
- **Guards:**
  - `bus.enabled`;
  - `bus.max_message_bytes` (16 KB);
  - `bus.rate_per_minute` per sender pane (20), which stops agent ping-pong loops;
  - the target must be on the i-mux socket and must not be the sender;
  - `bus.confirm = true` makes every send show a confirm menu to the user first.

## 13. CLI surface

| Command | Description |
|---|---|
| `imux [agent]` | Outside the engine: attach to this directory's i-mux session, or create it with `agent` (default: first in `order`). Inside i-mux: open a new window with `agent`. |
| `imux attach [session]` | Attach to an existing i-mux session (most recent by default). |
| `imux ls` | Sessions and panes with agent, cwd, state. |
| `imux switch <agent> [--pane %N] [--reason manual\|limit] [--no-resume] [--from-session <agent>:<id>]` | Switch the pane (default: the caller's `TMUX_PANE`) with context. `--from-session` takes the context from a conversation picked in the session picker instead of the pane's current one. |
| `imux split <agent> [-h\|-v] [--env <name>]` | New pane with `agent` in the same cwd; `--env` starts it with an environment (D101, as `imux tab` and `imux worktree new`). |
| `imux handoff [--from A] [--to B] [--cwd DIR] [--session ID\|PATH] [--pane %N] [--print] [--budget N] [--delta-since T]` | Build a handoff. Without `--print`, exec `B` in the current terminal (F5). `--from` defaults to the newest session of any agent for the cwd. |
| `imux sessions [--agent A] [--cwd DIR] [--all]` | List sessions found for the cwd (agent, id, updated, size, first request). |
| `imux pick [--pane %N]` | Open the session picker (§9.3) on the attached client. This is the same menu as `⧉ Sessions` / `prefix S`. |
| `imux limits [--json] [--pager]` | Limits panel. |
| `imux panes`, `read`, `send`, `wait`, `snippet` | Agent bus (§12). |
| `imux doctor` | The engine presence/version and terminfo, agents installed (paths, versions, nvm PATH), `~/.imux` perms, socket, watcher status, key hints (VS Code), CLI flag sanity checks via `--help` parsing (never with a prompt). |
| `imux web [open <file\|url>\|stop]` | The live preview (D47): the folders served and their pages; open a page; stop the servers. |
| `imux env [ls\|new [<name>]\|edit <name>\|rm <name>\|apply <name> [--pane %N] [--yes]\|clear [--pane %N] [--yes]]` | Environments (D84): list them (names and keys, never values), make one (with no name, in a terminal: the New environment dialog) or edit one in the editor, delete one, apply one to a pane or remove it (an agent asks first unless `--yes`). |
| `imux editor [install [--yes]\|use auto\|micro\|nano\|nvim]` | Which editor files open in (i-mux's own by default, D138); get micro (D45); choose one, as Settings → Editor does. |
| `imux plugin [list\|install <source>\|update\|link <folder>\|remove\|enable\|disable\|run <id> <command>\|dialog\|menu <id>]` | Plugins (D190–D192): those installed, their commands and keys; installed and updated from GitHub at a commit, after showing what they run; a folder linked while writing one; the Plugins view's dialog and menu. |
| `imux notify <text> [--title T]` | A plugin's notification (D190): on the attached windows' status line, and as i-mux's notification when notifications are on. |
| `imux choose [--title T] [--pane P] [--client C]` | A Quick Pick of stdin's lines; prints the one chosen, exit 1 when none (D190). |
| `imux edit <file> [--line N] [--pane P] [--client C]` | The file in the editor files open in, as a click in Files opens it (D190). |
| `imux config [init\|path\|show]` | Write a commented default config / print the path / print the effective config. |
| `imux version` | Version, commit, build date. |
| internal | `__exec <spec>`, `__menu [--sessions\|--session <agent>:<id>]`, `__click <range-arg>`, `__pane-died`, `__watch run\|ensure\|stop\|status`, `__status`, `__edit [--line N] [--pane P] <path>` (a file in the editor: its pane, or inline), `__editor [--root DIR] [--line N] [--preview] <path>` (i-mux's editor, D138), `__editor-op <op> --pane P [--slot N]` (an OPEN FILES menu's item: an operation on that editor's tabs, its file in the menu's slot, D124, D142) |

Session naming: `<sanitized basename(cwd)>-<first 4 hex of sha256(cwd)>`. The engine forbids `.` and `:`
in session names.

## 14. Sequence flows

### 14.1 Start

```mermaid
sequenceDiagram
  actor U as User
  participant A as imux (CLI)
  participant T as the engine server (-L imux)
  participant X as imux __exec
  participant C as claude
  participant W as watcher
  U->>A: imux claude (in project dir, interactive shell)
  A->>A: load config, resolve abs bin + PATH, update bin cache, (re)write engine.conf
  A->>A: uuid := new v4; write launch spec (0600)
  A->>T: new-session -d -s proj-1a2b -c CWD -P -F '#{pane_id}' IMUX __exec SPEC
  T->>X: spawn in pane %1
  X->>C: execve(claude --session-id uuid)
  A->>T: set -p -t %1 @imux_agent/@imux_start/@imux_cwd/@imux_label/@imux_trail, remain-on-exit on
  A->>W: __watch ensure (start, or SIGUSR1 if running)
  A->>T: execve(the engine -L imux attach -t proj-1a2b)
```

### 14.2 Manual switch

The flow below starts from the keyboard. A click on the agent bar (§14.7) or on a session in the
picker (§14.8) enters the same `imux switch` path.

```mermaid
sequenceDiagram
  actor U as User
  participant T as the engine
  participant M as imux __menu
  participant S as imux switch
  participant P as claude provider
  participant H as handoff builder
  participant G as gemini
  U->>T: Ctrl+\
  T->>M: run-shell -b "imux __menu --pane %1 --client C"
  M->>T: display-menu -c C -t %1 (items from state + installed agents)
  U->>T: "Switch to Gemini (with context)"
  T->>S: run-shell -b "imux switch gemini --pane %1 --reason manual"
  S->>T: take @imux_lock, read @imux_* options
  S->>P: Find(ID from trail) + Load(head 1 MiB, tail 8 MiB)
  P-->>S: Session
  S->>H: Build(full, budget, gitinfo(cwd))
  H-->>S: markdown → ~/.imux/handoffs/…-claude-to-gemini.md (0600)
  S->>T: respawn-pane -k -t %1 -c CWD IMUX __exec SPEC
  T->>G: (via __exec) execve(gemini -i "<handoff>")
  S->>T: set @imux_agent=gemini, push trail, release lock
  S->>T: display-message "Switched to Gemini · 21.4K chars of context"
```

### 14.3 Limit-triggered switch

```mermaid
sequenceDiagram
  participant W as watcher
  participant T as the engine
  participant C as claude (pane %1)
  actor U as User
  participant S as imux switch
  loop every 2.5 s while a client is attached
    W->>T: list-clients ; list-panes -a  (1 exec)
    W->>T: capture-pane ×N, bottom 25 lines  (1 exec)
  end
  C-->>T: renders "5-hour limit reached ∙ resets 3pm"
  W->>W: match (severity=limit), past grace, not seen, no cooldown
  W->>W: state.json limits.claude = {at, text, reset_at 15:00}
  W->>T: set -g @imux_status "Claude ⛔15:00 · Gemini ● · Codex ●"
  alt on_limit = ask (default)
    W->>T: display-menu -c C -t %1 "Claude hit its limit (resets 15:00): continue in …"
    U->>T: picks Gemini
    T->>S: run-shell -b "imux switch gemini --pane %1 --reason limit"
  else on_limit = auto
    W->>S: spawn "imux switch <first available> --pane %1 --reason limit"
  else on_limit = off
    W->>T: display-message only
  end
  Note over S: continues as in 14.2 (parse → handoff → respawn)
```

### 14.4 Return with native resume

```mermaid
sequenceDiagram
  actor U as User
  participant S as imux switch
  participant T as the engine
  participant P as providers
  participant C as claude
  Note over T: pane %1 trail: claude(A, t0–t1) → gemini(G, t1–now)
  U->>S: switch claude (menu or CLI)
  S->>S: trail has claude A, same cwd, file exists → resume path
  S->>P: Load gemini G with Since = t1
  S->>S: Build delta handoff ("Welcome back. While you were away …")
  S->>S: write full-handoff fallback spec → @imux_fallback
  S->>T: respawn-pane -k … IMUX __exec SPEC(claude --resume A "<delta>")
  T->>C: execve
  alt claude exits non-zero within 10 s
    T->>S: pane-died hook → imux __pane-died %1 STATUS
    S->>T: respawn with fallback spec (new session + full handoff), notify
  end
```

### 14.5 Standalone handoff (no engine)

```mermaid
sequenceDiagram
  actor U as User
  participant A as imux handoff
  participant P as claude provider
  participant G as gemini
  U->>A: imux handoff --from claude --to gemini
  A->>P: Find(cwd) → newest session; Load
  A->>A: Build handoff (+ gitinfo), write file (0600)
  alt --print
    A-->>U: markdown on stdout
  else
    A->>G: execve(gemini -i "<handoff>") in the same terminal
  end
```

### 14.6 Agent message

```mermaid
sequenceDiagram
  participant C as claude (pane %1)
  participant A as imux send / wait / read
  participant T as the engine
  participant G as gemini (pane %2)
  C->>A: (shell tool) imux send gemini "please review src/a.ts"
  A->>T: list-panes → @imux_agent=gemini → %2 ; rate-limit + size checks
  A->>T: load-buffer -b imux-r1 TMPFILE ; paste-buffer -p -d -b imux-r1 -t %2
  A->>T: (150 ms) send-keys -t %2 Enter
  T->>G: "[from claude %1] please review src/a.ts"
  C->>A: imux wait %2 --timeout 600
  A->>T: capture-pane every 1 s until unchanged for 5 s
  C->>A: imux read %2 -n 80
  A-->>C: last 80 lines of gemini's screen
```

### 14.7 Click on the agent bar

```mermaid
sequenceDiagram
  actor U as User
  participant T as the engine
  participant K as imux __click
  participant S as imux switch
  participant G as gemini
  Note over T: agent bar: ▶ Claude │ Gemini │ Codex │ ⧉ Sessions │ ☰
  U->>T: left click on "Gemini"
  T->>T: MouseDown1Status, mouse_status_range = "imux:gemini"
  T->>K: run-shell -b "imux __click imux:gemini --pane %1 --client C"
  K->>K: gemini installed? limited? (state.json)
  alt installed, not limited
    K->>S: in-process call: switch gemini --pane %1 --reason manual
    S->>T: (as in 14.2) parse → handoff → respawn-pane -k … __exec
    T->>G: execve(gemini -i "<handoff>")
    S->>T: set @imux_agent=gemini → the agent bar re-renders "▶ Gemini"
  else limited
    K->>T: display-menu "Gemini is limited until 15:00. Switch anyway?" (y / n)
  else not installed
    K->>T: display-message "Gemini CLI is not installed: npm i -g @google/gemini-cli"
  end
```

### 14.8 Session picker

```mermaid
sequenceDiagram
  actor U as User
  participant T as the engine
  participant M as imux __menu
  participant P as providers
  participant S as imux switch
  U->>T: click "⧉ Sessions" (or prefix S)
  T->>M: run-shell -b "imux __menu --sessions --pane %1 --client C"
  M->>P: Find(cwd) for each installed agent; head-read first user message (≤ 50 files)
  M->>T: display-menu: "Claude 12 min ago fix the login…" (1) …
  U->>T: picks row 2 (a Gemini conversation)
  T->>M: run-shell -b "imux __menu --session gemini:<id> --pane %1 --client C"
  M->>T: display-menu: Continue in Gemini (resume) / Continue in Claude (with context) / …
  U->>T: "Continue in Claude (with context)"
  T->>S: run-shell -b "imux switch claude --pane %1 --from-session gemini:<id>"
  S->>S: handoff built from the PICKED conversation (not the pane's current one)
  S->>T: respawn-pane -k … __exec (claude --session-id <uuid> "<handoff>")
```

## 15. Files on disk

| Path | Mode | Writer | Content |
|---|---|---|---|
| `~/.imux/` (or `$IMUX_HOME`) | 0700 | i-mux | root; tightened to 0700 at every start when looser; i-mux leaves the umask as it is (D215) |
| `config.toml` | 0600 | user / `imux config init` | configuration (§16) |
| `engine.conf` | 0600 | i-mux (generated) | The engine config for the `imux` socket |
| `engine.local.conf` | user's choice | user | optional overrides, sourced last |
| `state.json` (+ `state.lock`) | 0600 | CLI and watcher (flock + atomic rename) | limits, bin cache, one-time notices, schema version |
| `watch.pid` | 0600 | watcher | pid; the flock is the real singleton |
| `watch.log` | 0600 | watcher | lifecycle and errors only; rotated at 1 MB (one `.1` kept) |
| `handoffs/` | 0700 | i-mux | `*.md` handoffs, 0600, pruned after `keep_days` |
| `launch/` | 0700 | i-mux | launch specs, 0600, deleted by `__exec` on read; leftovers older than 1 h are swept |
| `tools/` | 0700 | `imux editor install` | micro (`micro-2.0.15/micro`, 12 MB) when i-mux got it (D45) |
| `web/` | 0700 | `imux __web-serve` | one `<hash>.json` per served folder (folder, port, pid, token), 0600, removed when it stops |
| `schedules.toml` (+ `schedules.lock`) | 0600 | the Scheduler view (flock + atomic rename); the user may edit it | what runs when: project, agent or skill, CLI, model, time, access (D61) |
| `auto/<id>/` | 0700 | `imux __auto exec` | a schedule's runs: `runs.json` (the last 20, with their command line), `<start>.log` each (the CLI's output, line by line), `current.json` and `run.lock` while one runs |
| `models.json` | 0600 | the Scheduler's Run panel | each agent CLI's models, for a day (D61) |
| `commit/<hash>.txt` | 0600 | the Git view's commit message box (atomic rename) | a project's commit message while it is written; gone once committed (D65) |
| `editor/unsaved/` | 0700 | i-mux's editor | `<hash>-<pid>.json` (0600): a file's unsaved edits in one editor (path, text, when, the file's time they were made over), written every 5 s and when the pane goes; given back by the next editor that opens the file once that editor is gone, and deleted then, on saving, on Don't Save, and when undone (D138) |
| `env/` | 0700 | the Env view, `imux env`; the user edits them | `<name>.env` (0600): an environment's `KEY=VALUE` lines (D84); `.apply-<random>` (0600) while a shell takes one, deleted by the shell |
| The engine socket | engine-managed | The engine | `/tmp/imux-core-<uid>/imux` (dir 0700) |

Read-only access (never written): `~/.claude/projects`, `~/.gemini/{projects.json,tmp}`,
`~/.copilot/session-state`, `~/.codex/sessions`.
**Never read:** credential files (`~/.gemini/oauth_creds.json`, `~/.codex/auth.json`, Claude
credentials, `~/.copilot/config.json`). Each provider has an explicit path allowlist.

`state.json` sketch:

```json
{
  "version": 1,
  "limits": {
    "claude": {"at": "2026-11-05T12:01:07Z", "text": "5-hour limit reached ∙ resets 3pm",
               "reset_at": "2026-11-05T12:00:00Z", "expires_at": "2026-11-05T12:00:00Z",
               "source": "screen", "pane": "%1", "severity": "limit"}
  },
  "bins": {
    "claude": {"path": "/…/bin/claude", "path_env": "/…/bin:/opt/homebrew/bin:…",
               "version": "1.0.110", "checked_at": "2026-11-05T11:00:00Z"}
  },
  "notices": {"cross_provider_ack": true}
}
```

## 16. Configuration

`~/.imux/config.toml`. Every key is optional; defaults are built in. `imux config init` writes
this file with comments.

```toml
order         = ["claude", "gemini", "copilot", "codex"]  # menu order and auto-switch priority
default_agent = ""          # "" = first installed in order
on_limit      = "ask"       # ask | auto | off
on_exit       = "shell"     # shell | close   (what a pane does when its agent exits)
locale        = ""          # "" = from IMUX_LANG/LANG; "en" (tr later)

[handoff]
budget_chars   = 30000
max_arg_bytes  = 102400
inject         = "argv"     # argv | paste
redact_secrets = true
include_git    = true
include_source_path = true
keep_days      = 30
head_bytes     = 1048576
tail_bytes     = 8388608

[limits]
poll_interval  = "2.5s"
idle_interval  = "15s"      # when no client is attached
grace          = "20s"
cooldown       = "10m"
scan_lines     = 25
default_expiry = "5h"

[bus]
enabled           = true
confirm           = false
idle_after        = "5s"
max_message_bytes = 16384
rate_per_minute   = 20

[workspace]
menu_key_root   = 'C-\'     # "" disables the root binding
menu_key_prefix = "a"
picker_key_prefix = "S"     # session picker
agent_bar       = true      # clickable second status line (§9.3)
mouse           = true
history_limit   = 50000

[agents.claude]
bin         = ""            # "" = auto-resolve on PATH
args        = []            # inserted before template args, e.g. ["--model", "opus"]
new_args    = ["--session-id", "{uuid}", "{prompt}"]
resume_args = ["--resume", "{id}", "{prompt}"]
home        = ""            # "" = $CLAUDE_CONFIG_DIR or ~/.claude
patterns    = []            # extra patterns: [{ re = '(?i)my limit', severity = "limit" }]
replace_default_patterns = false

[agents.gemini]
new_args    = ["-i", "{prompt}"]
resume_args = ["--resume", "{id}", "-i", "{prompt}"]

[agents.copilot]
new_args    = ["-i", "{prompt}"]
resume_args = ["--resume", "{id}"]

[agents.codex]
new_args    = ["{prompt}"]
resume_args = ["resume", "{id}", "{prompt}"]
home        = ""            # "" = $CODEX_HOME or ~/.codex
```

Validation at load:
- unknown keys produce a warning;
- regexes compile (RE2) or the config is rejected with a line reference;
- `order` entries must be known agent ids;
- `{prompt}` must appear at most once per template.

## 17. Performance budget

| Metric | Budget | How it is measured |
|---|---|---|
| Watcher RSS | < 15 MB (target < 10 MB) | `scripts/measure-watch.sh`: `ps -o rss=,%cpu= -p $(cat ~/.imux/watch.pid)` every 5 s for 10 min with 4 fake-agent panes and one attached client; report max RSS and mean CPU. On macOS also `footprint <pid>`. |
| Watcher CPU, attached, 4 agent panes | < 0.5% mean of one core | same script |
| Watcher CPU, detached | ~0% (≤ 1 the engine exec / 15 s) | same script with no client attached |
| The engine execs per tick | ≤ 2 | unit test on the engine wrapper (counts invocations) |
| Per-pane resident i-mux processes | 0 | e2e: `pgrep -f "imux __exec"` is empty after launch |
| Menu open latency (key or click) | < 100 ms p95 | e2e: timestamp `__menu` / `__click` start → `display-menu` exec, 50 runs |
| Session picker open latency | < 150 ms p95 with 50 candidate files | e2e with synthetic sessions for all four agents |
| Agent bar re-render on focus change | 0 i-mux execs | e2e: change the active pane; the recorder shows no i-mux invocation |
| Sidebar process | ≤ 8 MB RSS, 0% CPU idle (blocked on signals and stdin) | `ps -o rss=,%cpu=` of `imux __sidebar` over 10 min |
| Sidebar redraw after an event | < 50 ms, one engine exec | e2e: focus another pane, measure until the sidebar shows it |
| Switch latency (key → new agent exec), 64 MB Claude session | < 1.5 s | e2e with a generated synthetic 64 MB fixture |
| `imux handoff --print`, 64 MB session | < 1 s, peak RSS < 80 MB | `go test -bench` + `/usr/bin/time -l` |
| Parser throughput | ≥ 100 MB/s on JSONL tail scan | `go test -bench ./internal/session/...` |
| Binary size | < 24 MiB (stripped, `-trimpath -s -w`; 15 MiB until v0.87, D138; 16 MiB until v0.98, D166) | `make size`: the Linux amd64 binary, here and in CI |

Numbers are recorded in `docs/PERF.md` at the end of M3 and re-checked before each release.
Reference points on the dev machine: idle Node process 37 MB RSS; one Claude Code process 303 MB.
If the watcher misses its CPU budget, the planned fix is a single control-mode client
(control mode (`-C`) with `refresh-client -f no-output`) instead of exec per tick.

## 18. Failure modes and fallbacks

| Failure | Detection | Behavior |
|---|---|---|
| Source session not found | provider `Find` returns nothing | Fallback transcript from the pane's own scrollback (`capture-pane -S -3000 -J`, ANSI stripped, marked "reconstructed from terminal scrollback"). If that is empty too, the handoff carries only the repo state + "no transcript found". Notify. Never block the switch. |
| Format changed / partial parse | warnings count, zero entries, unknown `version` | Use what parsed. If < 2 entries, add the scrollback fallback. Warnings go in the `display-message` and `imux handoff --print` stderr, never in the handoff body. |
| Target agent not installed | bin cache / LookPath | Menu item disabled. CLI error with an install hint (`npm i -g @google/gemini-cli`, `npm i -g @github/copilot`, …). |
| Target agent also limited | `state.json` | Menu shows "(limited until HH:MM)" but stays selectable. `auto` skips it. If all are limited: notify only. |
| Handoff too large for argv | byte guard | Shrink the Conversation until it fits; `inject=paste` has no limit. |
| Target exits immediately (bad flag, auth, trust dialog) | `pane-died` with status ≠ 0 within 10 s | Resume attempt: run the fallback spec (new session + full handoff). Otherwise: drop to a shell with a message pointing to `~/.imux/handoffs/<file>` and `imux doctor`. |
| Double key press / concurrent switch | `@imux_lock` (pid, checked for liveness) | Second invocation exits with "switch already in progress". |
| Two panes, same agent, same cwd | discovery ambiguity | Claude: pre-assigned ids. Others: exclude files claimed by other panes' trails and pick the newest. If still ambiguous, show a warning in the menu. |
| Git missing, not a repo, or slow | exec error / 2 s timeout | Section says "not a git repository" / "git status timed out". |
| Another git holds `.git/index.lock` (an agent, an editor, the sidebar's own refresh) | git says `index.lock': File exists` | i-mux's background reads take no lock: `git status` and `git diff` rewrite the index as a side effect, `git diff` even with `GIT_OPTIONAL_LOCKS=0`, so reads pass `GIT_OPTIONAL_LOCKS=0` and `-c diff.autoRefreshIndex=false`. A Source Control action waits for someone else's lock for up to 2 s (as VS Code does), then shows git's message. |
| Unparseable reset time | parser returns zero | `expires_at = at + 5h`. |
| Handoff write fails (disk full) | error | Abort before killing the source agent. |
| The engine server killed | exec error | Watcher exits. The next `imux` invocation starts a new server and watcher. |
| Watcher crashed | flock free | Restarted by the next `imux` command or `client-attached` hook. |
| nvm PATH missing in the server env | bin cache empty / exec fails | Use the cache. `imux doctor` explains how to run `imux` once from an interactive shell. |
| `Ctrl+\` swallowed by the host terminal (VS Code) | user report / doctor hint | `prefix a` always works. Key configurable. |
| The engine < 3.2 | The engine's `-V` | doctor fails. Popups degrade to `new-window`. |
| Gemini / Copilot use the alternate screen | empty scrollback | The scrollback fallback only gets the visible screen. Documented limitation. |

## 19. Security and privacy

- **Local only.** i-mux makes no network calls and has no telemetry. (install.sh and Homebrew download
  the binary; that is all.)
- **No credential access.** Providers read session stores via an explicit path allowlist; credential
  files are never opened. i-mux never calls model APIs or reuses OAuth tokens.
- **File permissions.** `~/.imux` 0700 (tightened at every start); its folders 0700 and handoffs, specs, state and logs 0600, by explicit modes; the umask is the user's, so what agents make in a project is as in their own terminal (D215). Handoffs
  can contain code and secrets.
- **Cross-provider disclosure.** A switch sends excerpts of one provider's conversation, plus
  repository state, to another provider. Mitigations:
  - the default `on_limit = "ask"`;
  - a one-time notice on the first switch (`state.notices.cross_provider_ack`);
  - a README section;
  - best-effort secret redaction (§8.5).
- **argv exposure.** In `inject = "argv"` mode, the prompt is visible in `ps` to other local users on
  multi-user machines. `inject = "paste"` avoids this. The doctor mentions it when other human users exist.
- **Agent bus = prompt-injection channel.** An agent that read untrusted content could be steered into
  messaging another agent with more permissions. Mitigations:
  - the snippet is opt-in and never auto-installed;
  - a sender tag on every message;
  - `bus.enabled` and `bus.confirm`;
  - rate and size limits;
  - targets restricted to the i-mux socket.
- **Watcher** keeps only hashes and normalized limit lines in memory. Logs contain no screen content.
- **the engine socket** lives in the per-uid 0700 directory, the same trust boundary as the user's shell.
- **Generated engine.conf** embeds the absolute i-mux path. The doctor warns if that path or its
  directory is writable by others.
- **Tests and fixtures** are synthetic only. CI greps `testdata/` for home-directory paths
  (`/Users/`, `/home/`) other than the fake `/home/test`, and for real-looking secrets.
- **Environments** (D84) hold API keys in `~/.imux/env/*.env` (0600). Their values are never
  shown or logged and never put on a command line; programs get them through 0600 files.
- **Source path in handoffs** reveals the home directory to the target provider. Minor;
  `handoff.include_source_path = false` removes it.

## 20. Open questions and unverified assumptions

| # | Question / assumption | Impact | How to verify |
|---|---|---|---|
| Q1 | `Ctrl+\` reaches tmux in VS Code's integrated terminal (macOS and Linux), iTerm2, Terminal.app, Ghostty. | Main hotkey | Manual test (TASKS T2.13): bind it on a scratch socket and press it in each terminal. If VS Code eats it, document `terminal.integrated.commandsToSkipShell` / keybinding removal. |
| Q2 | `gemini --resume <uuid> -i "<prompt>"` resumes the session *and* submits the prompt, appending to the same chat file. | Resume-back for Gemini | Read 0.30.0's arg handling in `dist/src/gemini.js`. Then a manual run in a scratch dir by the user (costs one request). |
| Q3 | Copilot CLI flags: does `-i/--interactive <prompt>` exist? `--resume <id>`? A positional prompt? | Copilot launch | `npm i -g @github/copilot`, then `copilot --help` (no prompt). |
| Q4 | Copilot **CLI** writes the same `session-state/<id>/events.jsonl` as VS Code's agent, or moves to `session-store.db`. | Copilot parser | After installing, start and quit one session; inspect the structure only. |
| Q5 | Copilot task list lives only in `session.db` (SQLite). Acceptable to depend on an optional `sqlite3` CLI? | Task list for Copilot | Check `sqlite3` availability on target Linux distros. Alternative: `modernc.org/sqlite` (+~6 MB binary). Decide in M1. |
| Q6 | Claude 2.x `--resume <id> "<prompt>"` submits the prompt interactively and appends to the same file (vs forking a new session id). | Resume-back + trail ids | `claude --help` on 2.x. Manual run by the user. Discovery handles both: newest file in the project dir after the resume start. |
| Q7 | Claude's project-dir encoding for very long cwds (truncation + hash?). | Locating Claude sessions | Grep the current Claude bundle for the sanitizer, or compare with `continues`' implementation. The fallback scan by `"cwd"` covers it either way. |
| Q8 | Semantics of Claude's `compactMetadata.preservedMessages` / `preservedSegment` (are the listed uuids the kept pre-boundary messages?). | Correct compaction handling | Inspect a session compacted in a 2.x build (structure only); compare uuids before and after the boundary. |
| Q9 | Claude 2.x task-list tool names and shapes (`TodoWrite` vs newer task tools). | Task list for Claude | Inspect `tool_use.name` and input keys in a session where a plan was made. |
| Q10 | Claude's `isApiErrorMessage` line uses `error: "rate_limit"` (or similar) on a usage limit. | Reason detection from the session | Next time a limit happens: `jq 'select(.isApiErrorMessage) \| .error'` on the session file. |
| Q11 | Shape of `system/api_error.error.rateLimits` (null in all local samples). | Possible richer limit data | Same as Q10. |
| Q12 | Gemini/Copilot limit messages beyond the verified Gemini strings. | Detection recall | Gemini: grep newer bundles. Copilot: grep the CLI bundle after install. Collect real screenshots when a limit occurs. |
| Q13 | Codex writes `rate_limits` in `token_count` events (absent in 0.38.0). | Codex limits panel | Update Codex, run one session, inspect the `token_count` payload keys. |
| Q14 | `codex resume <id> "<prompt>"` submits the prompt immediately in interactive mode. | Codex resume-back | Manual run by the user. |
| Q15 | Codex `shell` call `arguments.command` is an argv array. | Tool summaries | Inspect a session's `function_call.arguments` keys and types. |
| Q16 | Gemini `.jsonl` `$set.messages`: full replacement or incremental? Do bare message lines exist? | Gemini parser | Read `chatRecordingService` in a newer gemini-cli release. The parser is designed to handle both. |
| Q17 | Argument shapes of Gemini `write_todos` and Codex `update_plan`. | Task list | Read the CLIs' tool schemas (Gemini source, Codex binary strings), or a real session. |
| Q18 | Agents' sandboxes (Codex seatbelt `workspace-write`, Gemini `--sandbox`) allow `imux` to reach the tmux socket. | Agent bus from sandboxed agents | M5 e2e with a sandboxed fake, then a manual check. If blocked, document it. |
| Q19 | First-run dialogs (Claude folder trust, Gemini auth, Codex login) keep the initial prompt and submit it afterwards. | First switch into a new folder | Manual test per CLI in a fresh scratch directory. If the prompt is lost, use `inject=paste` after the dialog. |
| Q20 | `extended-keys on` + `terminal-features *:extkeys` makes Shift+Enter work in Claude and Gemini inside i-mux's tmux. | Usability | Manual test in iTerm2, Ghostty and VS Code (T2.13). |
| Q21 | Watcher CPU with 4–8 panes on exec-per-tick is within budget. | Lightness | M3 measurement (§17). |
| Q22 | Agents write transcripts incrementally, so SIGHUP from `respawn-pane -k` loses nothing that was already shown. | Data loss on switch | e2e can't prove it for real CLIs; manual: switch mid-session and compare file vs screen. |
| Q23 | ~~Final name, GitHub owner/module path, license, Homebrew tap name.~~ **Closed (2026-11-05):** binary `imux`; repository `github.com/hamzayogurtcuoglu/i-mux`, Go module `github.com/hamzayogurtcuoglu/i-mux`; license MIT; Homebrew tap `hamzayogurtcuoglu/homebrew-tap` (`brew install hamzayogurtcuoglu/tap/imux`). | M0, M7 | Decided. |
| Q24 | A `display-menu -c <client>` issued from a detached process (watcher) shows on that client. | `ask` mode | **Answered (2026-11-06, tmux 3.2a, e2e T3.8):** yes. The menu appears on the pty-attached client. Note: `display-menu` keeps its own tmux client waiting until the menu closes, so i-mux spawns that client and does not wait. |
| Q25 | Copilot `session.resume.data.sessionLimits` carries limit data when it is non-null. | Copilot limits | Inspect after a Copilot limit occurs. |
| Q26 | Lowest tmux version supporting `#[range=user\|X]` + `mouse_status_range` (present in 3.8). | Clickable agent bar on older tmux (Ubuntu 22.04 ships 3.2a) | **Partly answered (2026-11-06):** absent from tmux 3.2a (its man page lists only `range=left\|right\|window`). i-mux assumes 3.4 (`tmux.ClickMinVersion`); below it the bar is an indicator and the menus carry the switching. The e2e click test runs on CI tmux ≥ 3.4. |
| Q27 | Mouse clicks on the status line reach tmux in VS Code's integrated terminal, iTerm2, Terminal.app and Ghostty (mouse reporting on). | Click-to-switch | Manual test (T2.13). Terminal.app needs no setting; VS Code forwards mouse events to TUI apps when mouse mode is requested. |
| Q28 | `run-shell` and `if -F` in a `MouseDown1Status` binding expand `#{pane_id}` to the active pane, and `run-shell -t =` in `MouseDown3Border` expands it to the pane under the mouse. | Correct target pane on click | **Answered (2026-11-06, tmux 3.2a, e2e T2.8d):** `run-shell -t =` targets the pane that owns the clicked border. A "Border" is a pane's right or bottom edge, so the vertical border between side-by-side panes opens the left pane's menu. Clicks on the `pane-border-status` line itself are ignored by 3.2a. |
| Q29 | A two-line status bar fits small terminals; the agent bar text does not overflow when 5 agents and limit markers are shown. | Layout | Visual check at 80 columns. Overflow rule: drop "(not installed)" entries first, then use short names (`Cl Ag Ge Cx Cp`). |
| Q30 | `agy -i "<prompt>"` accepts a 30K-character handoff as its first prompt, and `agy --conversation <id> -i "<prompt>"` resumes and submits it. | Switching to Antigravity | Both flags are in `agy --help` (1.5.2, verified). Remaining: one manual Claude → Antigravity → Claude → Antigravity round trip by the user. |
| Q31 | Antigravity CLI's on-screen text when a quota runs out. | Limit detection for Antigravity | Note the exact line the next time it happens and add it to `limits.Defaults`. |
| Q32 | ~~Aider as documented: `--read=<file>` outside the repository, `--restore-chat-history`, a bracketed paste of a 30K handoff into its prompt, the history file's lines, its question format and its rate-limit text.~~ **Closed (2026-11-18):** Aider was removed (D82). | Aider as an agent (D81) | A real Aider with a fake OpenAI-compatible server: Claude → Aider → Claude → Aider round trip by the user (USER). |
| Q33 | ~~With `auto_approve` (D109), each CLI's approve-everything switch starts it interactively and it never asks.~~ **Closed (2026-11-26):** Approve all was removed (D109). Copilot with `--allow-all` still asked under an organization policy with "ask" rules. | Approve all | — |

## 21. Verification log (2026-11-05, dev machine)

Checked read-only. No agent CLI was started with a prompt. No conversation content was copied;
only file names, key names, type names, counts and CLI help text were inspected.

- **Machine:** macOS 26.3.1 (Darwin 25.3), arm64, Homebrew; tmux **3.8** at `/opt/homebrew/bin/tmux`;
  git 2.39.5; Go not installed. The project lives in the `i-mux` git repository (docs at its root).
- **nvm:** Node v22.15.0. `claude`, `gemini` and `codex` live in `~/.nvm/versions/node/v22.15.0/bin/`
  next to `node`. `copilot` is **not installed**.
- **Versions:** claude **1.0.110**, gemini **0.30.0**, codex-cli **0.38.0**.
- **CLI flags (from `--help`):**
  - claude: positional `prompt`, `-r/--resume [sessionId]`, `-c/--continue`, **`--session-id <uuid>`**, `--model`.
  - gemini: positional `query` (interactive), **`-i/--prompt-interactive`**, `-r/--resume`
    ("latest" or index in the help text; the source also accepts a UUID), `--list-sessions`, `-m`.
  - codex: positional `PROMPT`; **`codex resume [SESSION_ID] [PROMPT]`** with `--last`;
    **`-i` is `--image`**; `-m`, `-C/--cd`.
- **Claude store:**
  - 6 project dirs, all names match `^[A-Za-z0-9-]+$`, max length 166.
  - A workspace path of the form `/Users/<user>/Documents/<a-b>` maps to
    `-Users-<user>-Documents-<a-b>`, as documented.
  - Session files are `<uuid>.jsonl`; the largest is about **64 MB**.
  - The files were written by **Claude Code 2.1.x** (`entrypoint`: claude-desktop / claude-vscode), not by the CLI.
  - Line types, common fields, one-block-per-assistant-line, usage dedupe by `message.id`,
    the two error shapes and the compaction structure (boundary → attachments → summary;
    `preservedMessages`) were all confirmed as described in §7.1.
  - `<task-notification>` and `<system-note>` wrappers occur in user text.
- **Claude limit strings** (in the 1.0.110 bundle):
  - "5-hour limit reached", "Weekly limit reached", "Opus weekly limit reached", "Usage limit reached";
  - "Approaching 5-hour limit", "Approaching weekly limit", "Approaching Opus weekly limit";
  - "Claude usage limit reached. Your limit will reset at …", "Limit reached – contact an admin…";
  - "Claude Opus limit reached, now using …";
  - separator " ∙ resets <time>", and a legacy `<text>|<epoch>` format.
- **Gemini store:**
  - `projects.json` maps cwd to a short id; the tmp dirs mix legacy sha256 names and short ids.
  - `.project_root` files exist; `projectHash == sha256(cwd)` holds.
  - `.json` chats match the 0.30.0 `ConversationRecord` type (`toolCalls` defined in the type
    but absent from local files).
  - `.jsonl` chats with a `{kind:"main", …}` header + `{"$set":{…}}` patches exist from a newer producer.
  - 0.30.0 limit strings: "Usage limit reached for <model>.", "You have exhausted your daily quota on this model."
- **Copilot store:**
  - Sessions from VS Code's agent; `workspace.yaml` keys and event types as in §7.3.
  - Per-session `session.db` with a `todos` table; global `session-store.db`.
  - One session dir has no `events.jsonl`.
- **Codex store:**
  - `sessions/YYYY/MM/DD/rollout-<ts>-<uuid>.jsonl`, written by 0.38.0 (`originator: codex_cli_rs`).
  - Line and payload types as in §7.4; `function_call` `shell` with string arguments.
  - `token_count` has **no** `rate_limits`.
  - Limit text in the binary: "You've hit your usage limit. … Try again in …".
- **tmux 3.8 man page:**
  - `display-menu -c`, `display-popup`, `respawn-pane -k -c -e`;
  - multi-argument commands run **without `sh -c`**;
  - `paste-buffer -p` (bracketed only if the app requested it), `capture-pane -J/-N`;
  - `extended-keys` (+ `extended-keys-format`), `remain-on-exit [on|off|failed|key|failed-key]`;
  - hooks `pane-died`, `client-attached`, `client-detached`, `session-closed`;
  - formats `pane_dead_status`, `pane_dead_time`, `client_activity`, `client_session`,
    `client_control_mode`, user options `@…`.
  - **Clickable UI:** `status [off|on|2|3|4|5]` and `status-format[]` (multi-line status);
    style ranges `range=user|X` (X ≤ 15 bytes) trigger the `Status` mouse key with X in
    `mouse_status_range`.
  - Also `range=control|N` (N 0–9) → `ControlN` keys, and `range=pane|X` / `range=window|X`.
  - Mouse key locations include `Pane`, `Border`, `Status`, `StatusLeft`, `StatusRight`;
    `{mouse}` / `=` targets the pane or window under the mouse.
- **terminfo:** `tmux-256color` present. `getconf ARG_MAX` = 1048576.
- **2026-11-06/07, Antigravity CLI 1.5.2** (installed by the user with Google's installer):
  `agy --help` lists `-i/--prompt-interactive`, `--conversation`, `-c/--continue`, `-p/--print`.
  The transcript layout in §7.6 was read from the user's own conversations (structure only) and
  from the CLI's bundled docs (`builtin/skills/agy-customizations/docs/rules.md`: rules come from
  `GEMINI.md` and `AGENTS.md`). A handoff built from a real conversation by the new reader carries
  the user and assistant turns, and no terminal chrome or account e-mail (the scrollback fallback
  carried both).

**2026-11-07, `--add-dir` (D18):** checked with help output only (no session started).
`claude --add-dir=/tmp mcp --help` prints the `mcp` subcommand's help: the `=` form takes one value.
`claude --add-dir /tmp mcp --help` prints the root help: the space form swallows the following
arguments (it is variadic). `copilot --add-dir=/tmp --help` and `agy --add-dir=/tmp --help` accept
the `=` form. Whether each agent reads the file without asking in a real session is a USER check
(T9.6).

**2026-12-02, usage reporting (D139):** checked on the owner's WSL machine, structure only (key
names, versions, counts). Copilot CLI: no `quotaSnapshots` in any event written by 1.0.115 to
1.0.118 (the newest, of 1.0.114, was 2026-11-26); `model.model_call_success` is gone from new
sessions; each model call writes `session.usage_record` with `usage.copilotUsage.totalNanoAiu`
and `usage.cost`; `session.usage_checkpoint` and `session.shutdown` carry `totalNanoAiu` and
`totalPremiumRequests`, which keep growing when a session is resumed. The owner's
`premium_interactions` quota (200000) was AI credits: by 2026-11-26 this machine alone had spent
about 128000 AI credits of the 169400 used, but about 4400 premium requests, more than the 1694
the quota would have meant in hundredths of a request.
`copilot help` (1.0.118) documents the status-line input (no plan usage in it), `/usage` (Plan,
Session and Weekly bars) and the rate-limit messages. Claude Code 2.1.333: its status-line help
documents `rate_limits.five_hour`, `seven_day` and `spend_limit` (`used_percentage`, `resets_at`,
`used_usd`, `limit_usd`, `period`), the last only when signed in through a Claude gateway; with
`ANTHROPIC_BASE_URL` and `apiKeyHelper` (a company gateway) the owner's status line got no
`rate_limits` since 2026-11-24, and that gateway's own status-line command printed its weekly
budget.

## 22. Prior art (studied, not copied)

| Project | Language | Relevant takeaway |
|---|---|---|
| continues (`yigitkonur/cli-continues`) | TypeScript | Parsers for 16 CLI session formats; edge cases. |
| claude-squad, agent-deck | Go + tmux | Closest architecture: tmux sessions per agent, Go CLI. |
| CodexBar | Swift | How provider limits can be read; recommended for exact plan percentages. |
| mcp_agent_mail | Python | Agent messaging model (identities, inbox), inspiration for the bus. |
