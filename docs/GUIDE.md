# i-mux user guide

Everything i-mux does, view by view. For installation and a short tour, see the
[README](../README.md).

- [Starting and projects](#starting-and-projects)
- [The sidebar](#the-sidebar)
- [Keys](#keys)
- [Switching agents](#switching-agents)
- [When an agent hits its limit](#when-an-agent-hits-its-limit)
- [Settings](#settings)
- [Themes](#themes)
- [Icons and the Nerd Font](#icons-and-the-nerd-font)
- [The editor](#the-editor)
- [Web pages, live](#web-pages-live)
- [Notifications](#notifications)
- [Agents ask each other](#agents-ask-each-other)
- [Plugins](#plugins)
- [Your phone, or another computer](#your-phone-or-another-computer)
- [Someone else's i-mux, from a link](#someone-elses-i-mux-from-a-link)
- [Pasting images](#pasting-images)
- [OpenCode](#opencode)
- [The engine](#the-engine)

## Starting and projects

```sh
cd ~/code/my-project
imux            # start the first installed agent (or: imux claude)
```

Run `imux` and it asks which project to open: type a few letters of its name. (In an open
project's folder it goes straight there; in another folder, with nothing open or to restore, it
opens that folder.) **Restore last session** comes first after a restart or a quit and brings back
every project that was open, with or without agents; then **this folder**, then **Recent**
projects, which reopen as you left them: the same tabs, names and agents, each agent back in its
own conversation.

**Leaving.** **⏻ Exit** at the right of the tab bar → **Back to the terminal** returns you to your
shell while the agents keep working (`imux` takes you back to them); **Quit i-mux and stop every
agent…** closes it all after asking (`imux quit` from a shell).

## The sidebar

The **sidebar** on the left works like an editor's: a column of icons (with their names under
them) switches its view. A click in it leaves the keyboard, and the frame, in the pane you are in:
what it does to a pane goes to that pane (from the editor, to the agent you were last in). Click
its search box or the commit message box to type there; `prefix ←` moves the keyboard into it.

| Icon | View |
|---|---|
| 🤖 | **Agents:** your projects (with their branch) and every agent working in them, with what each one is doing: a spinner while it works (while the agent itself says so, like Claude Code's progress line), **Needs you** when it asks you something, a ring when idle, and how long ago that changed (Claude Code and Codex tell i-mux themselves through their hooks, so theirs is exact and at once; others are read from their screen); the **Agents** title counts the agents at work, and so does a blue badge on the 🤖 icon, in sight on any view |
| 📁 | **Files:** the project's files, each with the icon of its type as in the editor (Seti's, with a Nerd Font; emoji otherwise), folders open or closed, indent guides for the levels; click a folder to open it, a file to edit it in the editor beside the agent ([below](#the-editor); an HTML file opens in your browser, live: below); changed files are colored. Its title has VS Code's buttons: **New File…** and **New Folder…** (in the selected folder, else the project's), **Refresh Explorer**, **Collapse Folders**, and **⋯** with **Show Hidden Files** (✓ while on: files and folders starting with a dot, such as `.github`, `.env` or `.gitlab-ci.yml`, show here; `.git` and `node_modules` never; saved for next time); the title says what the button under the pointer does. **Ctrl+P** (or ⋯ → Go to File…) finds a file of the project like the editor's Quick Open: type letters of its name (`sbrnd` finds `sidebar/render.go`; `name:42` opens at line 42), Enter opens it. **Right-click** gives the editor's menu: New File / New Folder, Rename, Delete (to the Trash), Cut / Copy / Paste, Copy Path / Copy Relative Path, Reveal in Finder, Open in Terminal, Open to the Side, Find in Folder, Compare, Add to Agent, and Open Preview for HTML and SVG files. **Download** copies a file or folder into your Downloads folder (on WSL, Windows' own) and shows it there; **Upload…** on a folder opens your system's file picker and copies the files you choose into it. Files dropped on Files while it has the keyboard are copied into the selected folder (a terminal hands over a dropped file as its path). On a linked computer's window, dropped files are sent to that computer after you press Enter (at most 8 MB each), and their paths there are pasted. What the pointer is over lights up; the selected file stays marked |
| 🔍 | **Search**, as VS Code's, in the panel beside the editor: type in its box and the project's files are searched as you type; **Aa** matches case, **ab** whole words, **.\*** a regular expression (Alt+C, Alt+W, Alt+R); **⋯** adds files to include and to exclude, as VS Code's patterns (`*.go`, `src`, `./docs`). Results come grouped by file with its icon and number of matches; click a file to fold it (🧹 clears, ⊟ folds all); click a match, or ↓ and Enter, to open the file in the editor at that place with the match selected. **›** opens Replace: each match shows what it becomes, ↪ replaces one, ⇉ on a file its matches, ⇉ beside the box all of them after asking (`$1` with a regular expression); × hides a result. **Find in Folder…** on a folder in Files searches only there. Long lists, diffs and files have a thin scroll bar you can click or drag; beside a diff's bar, red and green marks show where lines were removed and added in the whole file, as in VS Code: click one to go there, or press **]** and **[** for the next and previous change |
| 🔀 | **Git:** VS Code's Source Control, every action of it. **⋯** opens its menu: Pull, Push, Clone, Checkout to, Fetch, Show Git Output and the Commit (amend, signed off, undo), Changes, Pull/Push, Branch (merge, rebase, create, rename, delete, publish), Remote, Stash, Tags and Worktrees submenus, and View & Sort (list or tree; by name, path or status). Branches, tags, stashes and remotes are chosen in a Quick Pick you type to filter. Merge, staged and unstaged changes (each file's name, then its folder in gray) with stage, unstage and discard (asks first) on each file, folder and all; VS Code's message box above **Commit**: click it, type the message, Enter commits (Ctrl+J for a new line; the message is kept per project until it is committed), with ▾ (Commit & Push, Commit & Sync, Amend) and Continue during a rebase; pull / push / sync with ↑↓ counts, Publish for a new branch; a click on the branch: Checkout to…; a right-click on a file or a commit: its menu (Add to .gitignore, Cherry Pick, Revert, Create Tag…); the history as a graph with branch and tag labels. A click on a file shows the whole file with the changes highlighted, side by side when the window is wide |
| ⏰ | **Jobs:** the project's own agents (Claude Code's `.claude/agents/`, Copilot's `.github/agents/`, OpenCode's, `.agents/agents/` for any CLI, and your personal ones) and its skills, run now or on a schedule while i-mux is open, with nothing to fill in: what to do is in the agent or skill already written. **🚀** opens one Run panel where everything is chosen already: the installed CLI (Claude, Antigravity, Copilot, Codex, OpenCode; the agent's own first), the model (the CLI's list, or a name you type), when (now, every 5 or 15 minutes, every hour, every day at 09:00, or one such as `10m`, `2h`, `09:00 18:30`; or when something happens, see [Jobs that start by themselves](#jobs-that-start-by-themselves)) and the access; **Enter** runs it. Its output opens and follows the run: each tool it calls with its result, then its answer; **s** stops it, **Esc** leaves it running. It runs headless in the project; the sidebar shows each one's time, CLI and model, its last report's first line (✓, or ✗ when it failed) and its next run, with a spinner and a badge on ⏰ while one runs; a click shows its output. A report notifies you; "nothing new" does not. **⋯** on every row (or a right-click): Run / Stop, Output, History, Continue in a pane, Schedule (or Change schedule), Pause, Open definition, Remove; for a skill also Add to Agent, Improve with Agent, Share with all agents and Delete skill. **✨** in the title writes a new skill (an agent you pick, or a blank `SKILL.md`); a skill whose front matter has a problem shows ⚠ and what is wrong |
| 🔑 | **Env:** environments: sets of variables for any program in a pane, such as an API key or a token, a proxy, or another endpoint for an agent, each a `KEY=VALUE` file in `~/.imux/env/` (values are never shown). **+** opens a popup that asks the new one's name, then the editor in that popup, with examples (a token, a proxy; Claude Code on Z.ai's GLM Coding Plan or on OpenRouter, beside your own Claude subscription in other panes). Click one to apply it to the pane you are in, which the view names at its top (Applies to: ✻ claude; from the editor, the agent you were last in): an agent asks first, then restarts with it and continues the same conversation; a shell at its prompt gets it at once. Everything i-mux starts in that pane later (a switch, the shell an agent exits to, a restored session) keeps it, and its border shows `🔑 name`. Click the pane's own (● in use), or right-click any, for its menu: Remove from this pane, **New agent with it…**, Edit, Delete (an environment a pane still runs with is not deleted: Delete lists those panes to remove it from first). A new agent can also start with one from the start: Agents' **+** → the agent → **🔑 With name…** → where (no restart). From your phone too: an agent's **⋯ → 🔑 Environment**. Also `imux env ls`, `imux env apply <name>`, `imux env clear`, `imux split <agent> --env <name>` |
| 🔌 | **MCP:** every CLI's MCP servers in one table: a row per server, a column per installed CLI (✓ on, ○ off, – not there); the project's own (`.mcp.json`, `opencode.json`) are marked and only shown. A click opens a row's menu: **Copy to** the CLIs without it (one or all) or **Remove from** one; **+** adds a server (a command or a URL, its variables or headers) to the CLIs you pick. Each CLI's own `mcp` command writes its settings, so nothing else in them changes (OpenCode has no remove: i-mux takes the entry out of `opencode.json`, keeping a `.bak`). The first row, **i-mux agents**, is i-mux's own server: turn it on and your agents can ask each other (below) |
| 📦 | **Plugins:** plugins found on GitHub and those installed ([below](#plugins)). Its box filters **INSTALLED** as you type and searches GitHub's topic `imux-plugin` after a pause (**DISCOVER**, the most stars first, each with its description; "installed" when it is). A click on one shows what it adds and runs, where it comes from and what it needs, with **Install**; 🔗 in the title installs one from a link. An installed one's **⋯** (or a right-click): **Details…**, **Disable** / **Enable**, **Update…** (shows what the newer commit runs) and **Remove…** (asks) |
| 📡 | **Remote** (above Limits): this computer from a phone or another computer (its access, its devices, Connect a device…), and your other computers over SSH (below) |
| 📊 · ❓ | usage limits · every key |

## Keys

| Sidebar / key | What it does |
|---|---|
| click a project · **+** next to **Projects** (or `o`) | switch to it (click the current one, or right-click any, to **close** it) · open another project: type a few letters of its name, Enter |
| right-click an agent (or click the selected one) | its menu: **Rename…** (until you rename it, a row shows the title the agent gives its conversation, as `claude --resume` lists it, on the phone too; your name stays whatever the agent does, also when the chat moves to another CLI, and History lists the conversation by it), **⑂ Fork…** or **Close agent…**. **Fork** asks where (right, left, down, up or a new tab) and opens a second conversation that starts with this one's whole history, the original left as it was: Claude Code and Codex fork it themselves, Copilot with its `/fork`; OpenCode and Antigravity have no fork of their own, so theirs starts with i-mux's summary of the conversation (**Fork (summary)…**). The fork is named `<name> ⑂`, and History marks it ⑂ (a conversation there has ⑂ Fork… too). Also `imux fork --place right\|left\|down\|up\|tab` |
| click an agent · **+** next to **Agents** | go to it (in any project) · open a new agent, or a plain **Terminal**, then pick where: right, left, down, up or a new tab (`prefix v` / `prefix -` for right / down); **🔑 With name…** first starts it with one of your environments (see 🔑 Env); or **🌿 In a new worktree…**: a git worktree of its own (`<project>.worktrees/<branch>`), so two agents never edit the same files; it is listed under its project, whose menu then shows its diff, merges it into your branch or removes it (`imux worktree`); or **🌐 Web page…** |
| **📡 Remote** on the rail → **OTHER COMPUTERS** · its **+** (or `imux machine add user@host`) | your other computers, as VS Code's Remote Explorer: each machine with its state (● connected, ✕ offline), its projects under it and their agents under them; click a project or an agent to open it in a tab here (it connects again when the connection drops), click a machine to fold it, right-click it for its menu (open a folder there, a terminal there, reconnect, remove) · add a computer you reach with `ssh` (your keys, `~/.ssh/config` and known hosts; nothing is forwarded to it). Its agents' questions and finished work are notified here. The machine needs i-mux 0.61 or later (adding it offers to install it there) |
| click an agent under **Continue this chat in** | the active pane continues in that agent, with the conversation (one that is not installed opens a small window with the command that installs it, and **Install now**) |
| a section title (PROJECTS, AGENTS) · the wheel, or the scroll bar, when they do not fit | fold or unfold it · scroll them ("Continue this chat in" and the toolbar stay at the bottom) |
| **⧉ History** (or `prefix S`) · **◔** on the rail | earlier conversations, named ones by their name (a conversation's **Rename…** names it; continuing it gives the agent its name back) (📌 Pin or unpin…, `p`, keeps one at the top; **🔍 Search their text…**, `/`, finds a conversation by anything said in it) · plan usage per window (Claude and Codex: 5-hour and weekly %; Copilot: monthly) |
| the **tab bar** at the top, beside the panel · its **+** (or `prefix c`) · **×** · **⏻ Exit** · with more tabs than fit: the mouse wheel over it, **‹** **›** at its ends | one tab per task, with its agents and state; click to switch · a new tab with the agent you pick (`prefix ,` names a tab) · close the tab · back to the terminal, or quit i-mux · scroll the tabs, a tab per notch · a page; **+** and **⏻ Exit** always stay in sight, and the tab you switch to by keys comes into sight |
| close a project's last agent, or its last tab with **×** | the project stays open and says **No agents**: press an agent's key (or click it) there, or **+** next to AGENTS, to start one; Close in the project's menu closes the project |
| `prefix b` | hide or show the sidebar |
| `prefix Space` (or **🎙️ Commander…** in an agent's menu) | go to the [Commander](#the-commander), the agent that directs your other agents and your computer for you, or choose where it opens |
| drag a pane's **label** (its title, "Claude · opus", on its top border) | move the pane, as an editor group in VS Code: a colored zone shows where it goes as you drag. Drop it on another pane's left, right, top or bottom part and it goes there; on its middle and the two swap places; on a tab of the tab bar and it moves into that tab (a tab it leaves empty closes); on the bar past the tabs and it gets a new tab of its own. `Esc`, or letting go on the pane itself, moves nothing. A click on the label focuses the pane; a right-click opens its menu. The sidebar stays where it is |
| **Ctrl+click** a link in a pane | opens it in your browser: a link the program marked, or an `http`/`https` address written there, whole even when an agent broke it over two lines (other kinds never open); the status line says what opens, or that there is no link under the pointer |
| **Ctrl+Z** in an agent's pane | Claude Code: undo (its `Ctrl+_`, the last edit of your message taken back); another agent: nothing, as Ctrl+Z would suspend it with no shell to bring it back. In a shell pane Ctrl+Z works as always |
| `prefix H` `J` `K` `L` | swap the active pane with the one on that side (left, down, up, right) |
| `prefix r`, then `h` `j` `k` `l` or the arrows (Shift: faster), `Esc` | resize the active pane |
| `prefix ?` (or `?` in the sidebar) | every key: type to find one, Enter runs it |
| `Ctrl+\` (or `prefix a`), then `c` `a` `p` `x` `e` | the pane menu; continue in Claude / Antigravity / Copilot / Codex / OpenCode |

`prefix` is `Ctrl+b`: press it, release, then press the key.

## Switching agents

<table>
  <tr>
    <td width="50%"><img src="images/switched.svg" alt="Antigravity continues the session with i-mux's handoff"></td>
    <td width="50%"><img src="images/menu.svg" alt="The i-mux pane menu"></td>
  </tr>
  <tr>
    <td align="center">Antigravity picks up where Claude stopped</td>
    <td align="center">The pane menu (<code>Ctrl+\</code>)</td>
  </tr>
</table>

After a switch you see one short message, not the whole conversation: i-mux saves it in
`~/.imux/handoffs` and tells the new agent to read that file. The agent reads it, says in one
sentence that it has the context, and waits for you: it does not start working (or spend tokens) on
its own. Set `[handoff] deliver = "inline"` to send the whole document as the message instead,
and `[handoff] on_arrival = "continue"` to let it carry on with an unfinished request right away.

Switching back to an agent that already ran in the pane resumes its own session and tells it only
what happened in the meantime. Run `imux help` for the command line (`switch`, `split`, `ls`, `versions`,
`limits`, `sessions`, `handoff --print`, `editor`, `quit`).

## When an agent hits its limit

A small watcher notices limit messages on agent screens and shows them in the status bar. Choose
what happens next in `~/.imux/config.toml` (`imux config init` writes a commented one):

```toml
on_limit = "ask"   # ask (default) | auto: switch to the next agent in `order` | off: only show it
```

## Settings

**⚙ Settings** on the rail (or `imux settings`, or `,` in the sidebar) opens Settings, in three
groups:

| Group | Rows |
|---|---|
| Appearance | **Theme** (its first item follows the terminal's light/dark), **Icons** (its last item installs the Nerd Font) |
| Agents | **At a limit** (ask, switch, do nothing), **After a handoff** (wait, continue), **Notifications** (on, silent, off), **Auto-approve** (off, on ⚠) |
| Editing | **Editor**, **Image paste** |

Enter or a click on a row opens a menu of its values (● marks the current one); pick one or press
its number. **Updates** (or `imux versions`) lists i-mux, its engine and every agent CLI with its
version and the command that updates it, or installs it when it is missing; press its letter to
run it right there. **Config file…** opens `config.toml`, where the rest is (agent states from
their hooks, `[hooks] enabled`, among them).

**Auto-approve** answers the agents' permission prompts for you (`on_permission = "approve"` in
`config.toml`): when an agent stops at a question with choices, i-mux looks at them in order and
presses the key of the **first choice whose text holds one of `approve_words`** — `yes` and
`allow` by default, matched without regard to case, so "1. Yes" on Claude Code, Copilot, Codex
and Antigravity, "Allow once" on OpenCode. The words are yours: open **Config file…** (or edit
`~/.imux/config.toml`) and change `approve_words = ["yes", "allow"]` — a Turkish "evet", a
narrower word, your own; an empty list goes back to the defaults. The first choice holding a
word wins, so the plain yes stays the one it takes on every CLI today — and a plan to approve or
a trust question is answered too, for their first choice says yes. Matching is literal, not a
regular expression. A matching choice can also allow future actions or change an agent's mode;
there is no separate filter for "don't ask again". Anything whose choices hold
none of the words is left to you. The prompt must be the last thing on the agent's screen, so a
list in the transcript is never taken for one. The agent's row shows `✓ N`, how many prompts
i-mux answered since you last looked at the pane; what each one was is in the pane, where the
CLI prints it. It is off by default: an agent whose prompts are answered can change and delete
files and run any command, so turn it on for projects you trust. Prompts an organization's
policy makes a CLI ask are answered too.

**AI completion in the editor** works like Copilot in VS Code: choose **Editor → Neovim +
Copilot** and files you edit open in Neovim with GitHub's Copilot plugin (Tab accepts a
suggestion, Ctrl+S saves, Ctrl+Q quits). It installs what is missing (Neovim with Homebrew, the
plugin) and signs you in to GitHub Copilot once; the Editor menu signs you in again.

## Themes

The sidebar, popups, menus and tab bar take their colors from a theme: i-mux (its own
colors, the default), Catppuccin, Catppuccin Latte, Tokyo Night (and Day), Dracula, Nord, Gruvbox (and Light), One Dark and
One Light, Solarized (and Light), Kanagawa (and Lotus), Rosé Pine (and Dawn), Vesper, or Terminal
(your terminal's own colors). Settings → **Theme** picks one; **Follow the terminal's light/dark**
switches between a theme's light and dark versions when your terminal does. A
theme colors the whole window, the agents' panes and the terminal's edges too, as a terminal theme
would (your terminal gets its own background back when you leave i-mux); i-mux and Terminal keep
your terminal's own colors. Single colors can be
changed in `[theme.custom]` (see [CONFIG.md](CONFIG.md)).

## Icons and the Nerd Font

The rail shows the editor's icons when your terminal uses a [Nerd Font](https://www.nerdfonts.com),
emoji otherwise. The font comes with i-mux: every installer runs **`imux font install`** (also in
Settings), and when i-mux was installed another way (`go install`, Homebrew) the first `imux` in a
terminal runs it once (not over SSH, not with `icons = "emoji"` or `IMUX_NO_FONT=1`). It downloads
JetBrainsMono Nerd Font, checks it against the release's checksum, installs it for you alone (no
administrator rights) and sets Windows Terminal's and VS Code's terminal font to it, keeping their
old settings in `settings.json.imux-backup`; on Windows it sets the console window's font too
(PowerShell's and cmd's, kept in `~/.imux/console-font.imux-backup.reg`, which puts it back when
opened), and `imux` switches a console window to it as it starts. On WSL it does all this on the
Windows side, where the terminal draws the text. Restart the terminal afterwards; in other terminals (Terminal.app,
iTerm2, GNOME Terminal ...) pick "JetBrainsMono Nerd Font" in their settings. `imux font` shows
what is in place. A click on the open view's icon closes the panel beside the rail, as in the
editor, and gives the agent the room; a click on any view's icon opens it again. Drag the panel's
edge to make it wider or narrower: every tab takes the width, and i-mux remembers it
(`workspace.sidebar_width`).

## The editor

A click on a file in Files opens it in **i-mux's own editor**, in a pane between the panel and the
agent, as VS Code opens a file between its explorer and its chat: the file tree stays where it is,
and the agent beside it. Search results, Go to File (Ctrl+P), New File, the viewer's `v` and a
merge conflict open there too.

- **Tabs** at the top, one per file: a click in Files opens a *preview* tab (its name in italics)
  that the next click replaces; type in it, or double-click it (in Files or on its tab), and it
  stays. ● marks unsaved changes, × closes a tab; Ctrl+W closes the open one, Ctrl+PgDn and
  Ctrl+PgUp go to the next and previous, Alt+1…9 to one. Drag a tab along the strip to move it
  (Ctrl+Shift+PgUp / Ctrl+Shift+PgDn move the open one where your terminal passes them).
  Closing the last tab closes the pane. The tab names the file; the pane's border says where it
  is (its project and folders).
  Right-click a tab for Close, Close Others, Close to the Right, Close Saved, Close All (each tab
  with edits asks first), Copy Path, Copy Relative Path and Reveal in Files. When i-mux brings a
  tab back after a restart, its editor comes back with its files, each where its cursor was.
- **OPEN FILES** in the sidebar's Agents view, under AGENTS, lists every file open in the
  project's editors, in every tab, as VS Code's Open Editors: its name and folder, ● while it
  has unsaved changes, the one on screen highlighted, a preview in italics (with two editors,
  each has its own group). Click a file to bring it up in its editor, × (where the pointer is) or
  Delete to close it (with changes, the editor comes up and asks first), double-click to keep a
  preview; right-click for Close, Close Others, Close Saved, Close All, Copy Path, Copy Relative
  Path and Reveal in Files. The title's 💾 saves every file and ⊠ closes them all. Click the
  title to fold it; a short panel shows the first files and "+N more…".
- **Drag files where you want them**, as in VS Code: drag a tab off the strip and drop it on an
  agent to give it the file (its path is typed in, as a pasted image's; nothing is sent until you
  press Enter), on another editor to move it there, or on a side of any pane, the editor's own
  included, to open a second editor there (the file leaves the first, unsaved changes and all).
  Drop it on the other editor's tabs and it joins them where you let go: two editors become one
  again. Drop it on a tab of i-mux's tab bar to open it in that tab, or on the bar past the tabs
  to open it in a new tab of its own.
  While you drag, a colored zone shows where it will go. Files and OPEN FILES rows drag the same
  way (they stay where they are); Esc or letting go elsewhere does nothing.
- **VS Code's keys:** Ctrl+S saves, Ctrl+Z / Ctrl+Y undo and redo, Ctrl+C / Ctrl+X / Ctrl+V copy,
  cut and paste with your system's clipboard (a line when nothing is selected), Ctrl+A selects
  all and Ctrl+L a line, Ctrl+F finds (Enter next, Shift+Enter previous; Alt+C, Alt+W, Alt+R for
  case, whole words and regular expressions), Ctrl+G goes to a line, Tab and Shift+Tab indent,
  Ctrl and Shift with the arrows move by words and select, Ctrl+Q closes the editor. Enter keeps
  the indentation, one more after `{`.
- **More of VS Code's editing:** Ctrl+R (or Ctrl+H where your terminal tells it from
  Ctrl+Backspace, or ⇄ in the Find box) replaces: Enter replaces a match and goes to the next,
  Alt+Enter replaces them all (`$1` puts in a regular expression's groups). Ctrl+/ comments the
  lines out and back in; Alt+↑ / Alt+↓ move them, Shift+Alt+↑ / ↓ copy them, Ctrl+Shift+K
  deletes them. Brackets and quotes close as you type them, typing the closer steps over it,
  Backspace deletes both, and a selection is wrapped in them. Alt+Z wraps long lines. Right-click
  the text (or Shift+F10) for Cut, Copy, Paste, Find, Replace, Go to Line and Toggle Line
  Comment. On macOS, Alt needs your terminal's Option key as Meta.
- **Changes in the gutter:** in a file git tracks, a green bar marks added lines, a blue one
  changed lines and a red mark where lines were removed, against what is staged (your unsaved
  edits included), as in VS Code.
- **The mouse:** click, Shift+click and drag to select, double-click a word, triple-click a line,
  click a line number; the wheel and the scroll bar scroll; tabs are clicked, middle-clicked to
  close, right-clicked for their menu.
- **When an agent changes a file you have open,** the editor shows the new text at once. If you
  have edits there, they stay, and saving asks whether to overwrite the agent's version or take
  it.
- **Nothing is lost:** closing a tab with edits asks to save; if the pane goes without asking
  (the tab or the project closed, i-mux quit), your edits come back the next time the file opens.
- **Colors for code** in your theme's colors (VS Code's dark colors on the i-mux theme): Go,
  Python, JavaScript and TypeScript, JSON, YAML, TOML, Markdown, shell scripts, Rust, C and
  C++, C#, Java, Kotlin, Swift, HTML and XML, CSS, SQL, Makefiles, Dockerfiles, Ruby, PHP, Lua,
  PowerShell, `.env` and ini files, diffs and more.
- The status bar says where the cursor is, the indentation, `UTF-8`, `LF` or `CRLF` (both kept
  as the file has them) and the language.

Settings → **Editor** also chooses where files open: **beside the agent** (the default) or **in
their own tab**: one tab per project, named after the file you are editing, the editor at full
width beside the sidebar, as VS Code's editor area; every file you open goes there and that tab comes up
(`editor_open = "tab"` in the config). Drag the editor into another tab and it stays the one files
go to; the Editor tab comes back after a restart.

i-mux's editor is the default. Settings → **Editor** chooses another editor instead
(`imux editor use <editor>`): micro (i-mux gets it for you, 5 MB), nano, Vim, Neovim, or Neovim +
Copilot (AI completion, above); those open in a popup over the panes. Binary files and files over 16 MB do not open in i-mux's editor:
right-click them for Open in VS Code or View. The mouse wheel scrolls everywhere.

## Web pages, live

A click on an HTML file in the explorer asks how to open it: **Open in
browser** (its own window, no tabs or address bar; Chrome's or Edge's, under WSL Windows' own),
**Open in a new tab**, **Edit** or **View**. The page is served by i-mux on `localhost`; when an agent rewrites it, or a
file it uses, it reloads by itself. A click on another page shows it in that window. **+** next to
Agents → **🌐 Web page…** opens any address (`localhost:5173`, or just `5173`). Nothing to
install. From VS Code's terminal (also over a
tunnel) pages open where VS Code runs; over plain SSH the address goes to your clipboard.
`imux web` lists what is served, `imux web open <file|url>` opens a page, `imux web stop` stops.

## Notifications

When an agent finishes (after working 10 s or more) or asks you something and you
are not looking at it, a notification comes: macOS's notification center, the Linux desktop's
(`notify-send`), or, over SSH or on a server, your terminal's own (iTerm2, Ghostty, WezTerm, kitty,
GNOME Terminal …). It works with the terminal closed too. Turn it and its sound off in Settings, or set
`[notify] command` to send it anywhere (a push to your phone).

## Agents ask each other

An agent can ask another live agent a question, or give it a task, in any project and any CLI,
and get the answer back: Claude asks Codex in another project how its API works, or hands it a
review. Turn on **i-mux agents** in the 🔌 MCP view (or `imux mcp self on`), restart the agents,
and they have four tools: `list_agents`, `ask_agent`, `delegate_task` and `get_reply`. Just say
"ask the codex in api why …". From a terminal: `imux ask api/codex "…"` and
`imux task api/codex "…"`. An agent is named `<project>/<agent>`, by its name, or by `%N`
(`imux panes` lists them).

The request waits until that agent is free, arrives tagged `[from claude web]`, and its reply is
read from that agent's own conversation, not its screen; a task's reply ends with `git diff --stat`
of its project. A request to **another project** waits for you: a menu on that project's screen,
**Deliver** or **Discard** (`[bus] cross_project`: `ask` by default, `allow`, `off`). A task's
target may hand on a task once more, no further. Details: [the agent bus](AGENT-BUS.md).

## Jobs that start by themselves

In ⏰, **🚀** on an agent or a skill opens the Run panel. The second line of **When** starts it when
something happens, while i-mux is open:

| When | What starts it |
|---|---|
| **on new commits** (`commit`) | a commit, merge, pull or rebase in the project's folder; changing branches does not |
| **on a new PR** (`pr`) | a pull request opened on GitHub |
| **when CI fails** (`ci`) | a red GitHub Actions run of the branch checked out, once per commit |
| **when an agent finishes** (`agent`) | the agents in the project's panes worked and all of them have rested for 30 seconds; at most every 5 minutes |
| **after …** (`after tests`) | another job of the project ended with news; it gets that report |

What to do is in the agent or skill, e.g. `.claude/agents/review.md`: "Look at the new commits and
tell me about real bugs only". i-mux adds what happened: the commits, the pull request and its diff,
the red jobs and steps.

- **GitHub:** a public repository works as it is, looked at every 5 minutes. For a private one
  install [`gh`](https://cli.github.com) and run `gh auth login`; then it is every 3 minutes. i-mux
  asks through `gh` and never sees your token. A problem shows as ⚠ on the job's row.
- **Pull requests are read only** unless you choose Full. One from somebody who is not an owner, a
  member or a collaborator is always read only: anyone can write anything in it.
- **No loops:** a job's own commits start nothing, CI starts at most 3 runs in a row until it is
  green again, and an event starts a job at most 12 times an hour.
- What happened while i-mux was closed starts one run when it opens. What was there before you made
  the job starts none. Every run uses your plan's limit.

## The Commander

The Commander is an agent you open to direct the others, and your computer, for you. Any agent
CLI can be it: Claude Code, Codex, Antigravity, Copilot or OpenCode. Open it as any agent: **+**
next to AGENTS, the CLI, and in the menu that asks where it opens choose **🎙️ As the Commander:
off**: it turns **on** and the menu stays; now choose the place. Left off, the CLI opens as
always. `prefix Space` is the short way: it goes to the open Commander, or asks which CLI and
opens that menu with the row on.

It is a pane like the others, marked 🎙️. Type what you want, or speak it with your system's
dictation (Win+H on Windows, Fn Fn on macOS): "what are my agents doing?", "the api one is asking
something, answer yes", "tell the codex in web to run the tests and fix what fails", "open an
Antigravity in api to review the diff". It scrolls, resumes and closes like any agent, and stays
the Commander after a restart or a resume. It can look at your agents, type a message into one,
press keys in one (Enter, Escape, arrows, Tab, digits, y, n), open a new one in a project, close
one, or restart one with another environment. It cannot run commands, write files or browse (see
below for each CLI); other agents cannot message it, and it cannot act on itself or on another
Commander.

**On your computer.** Ask for something in a window ("search for flights to Izmir in Chrome", "reply
to the last mail with thanks") and i-mux lists your open windows, minimized ones and those on
another desktop too, marked "not on screen" (this terminal and password managers left out): you
choose one, and the Commander sees and works in that window only, or **🖥️ Everything**, the first in
the list (below). In Auto, and when you answer on the phone, the window stays in front, also when
the Commander is done, and the terminal comes back only to ask you something; in Manual it comes back
after each step. It is told never to type passwords, payment details or codes: do those yourself.
The model you use must read pictures. On Windows and WSL it uses Windows itself; under WSL it works
in Linux's own windows too, where every step is asked, as Windows does not tell which program one
is, and it can type only what your keyboard can. On macOS the terminal needs Screen Recording and
Accessibility permission (System Settings → Privacy & Security); on Linux it needs an X11 session
with `xdotool`, ImageMagick, `xwininfo` and `xprop` (`sudo apt install xdotool imagemagick x11-utils
x11-xserver-utils`, the last for letters your keyboard does not have). Wayland, which many systems
start by default, lets no program drive another's window: choose "on Xorg" or "X11" when you log in.
The newest GNOME has no such session any more; another desktop, Xfce for example, has.

With one window chosen, the Commander sees that window alone: where another one lies over it, this
terminal kept always on top for example, it does not click, and tells you.

**To stop it in Auto, move the mouse or press a key**: with the window in front, Esc does not reach
the Commander. It waits until you have not touched them for 3 seconds, and gives up after 2 minutes;
in the terminal, Esc stops it for good. (On Linux this needs `xprintidle`; without it the terminal
comes back after each step.)

**🖥️ Everything** gives it the whole screen: it can click anything on it, the Dock or the taskbar
too, go from one program to another, and open one that is not open ("open Notes and write down the
flight we found"). Pictures of the screen go to the model, with whatever is open on it: close what it
should not see.

- The terminal i-mux runs in takes no click or key of the Commander's: it could answer i-mux's own
  questions there. A password manager is black in the picture and closed to it.
- What is asked is the same as in one window (below), and text typed into Spotlight, the Start menu's
  search or File Explorer too, as it can start a program.
- In Manual the terminal comes back after each step, which closes an open menu.
- With more than one screen it sees the one the window in front is on (on Linux, all as one). Linux
  needs `gio` or `gtk-launch` to open programs.

**Answering when a message comes.** Turn Auto on, then say "when Ada writes on WhatsApp, answer her
in my style". The Commander opens the chat and i-mux watches its messages (every 5 seconds, without
the window coming to the front); when something new shows, i-mux types a line starting `[i-mux]`
into the Commander, which looks and answers. Waiting uses none of your plan's limit, each answer
does. It works for any window: Slack, a mail inbox, a build's page. While it is on, the pane's label
shows **👁** and the program. It ends after 8 hours unless you say another time (24 at most), when
the window is closed, after 30 changes in an hour, by telling it, or in the pane's menu, **👁 Stop
watching**.

- The computer has to stay awake and unlocked, the Commander open, and the chat's window open on
  your desktop: a minimized one, or one on another desktop, is not watched until it is back.
- To answer, the window comes to the front, and the one you were in comes back when the Commander is
  done (in Manual, the terminal does). It waits until your keyboard and mouse have rested for 3
  seconds, so that nothing you type lands in the chat (on Linux with `xprintidle` installed; without
  it, it does not wait).
- With a line half typed in the Commander's pane, i-mux waits until you send or clear it.
- It leaves to you anything about money, a promise, a meeting or a private matter, and what it is
  not sure of. It can be wrong: nobody reads an answer before it goes out.

**Manual and Auto.** It always opens in Manual. Looking (the agents' list and screens, a picture
of the window) is not asked in either.

- **Manual**: every step that does something is asked first, with its text word for word. In
  Claude Code, Claude Code itself asks. For the other CLIs i-mux asks, in a box: **No**, **Yes, do
  it**, or **Yes, and go on by itself (Auto)**.
- **Auto**: it goes on without asking, a message you asked it to send included ("answer Ada in my
  style" in WhatsApp). On your computer a message waits a second and a half first, so that you can
  stop it (above); other steps go on at once (on Linux without `xprintidle` every step waits). It
  can do up to eight steps in one go, such as click, type, Enter: i-mux checks between them that
  the right window is still in front and unchanged and stops if not, and what cannot be undone is
  never among them. In Claude Code it is its own auto mode (where your plan and model have it):
  **Shift+Tab** switches, and the line under its input shows it. For the other CLIs choose it in the
  box, or in the pane's menu, **🎙️ Auto (goes on by itself)**, which also turns it off; the pane's
  label shows **Auto**. Their own modes change nothing here.

In both, i-mux itself asks, in a box that starts on **No** (↑↓ choose, Enter answers, Esc is a no;
what you happen to be typing does not answer it), before the Commander

- closes an agent;
- submits a form, buys, pays, deletes, installs, signs in, shares files or changes a permission in
  a window (in Claude Code's Manual such a step, or sending a message, may be asked twice, by
  Claude Code and by i-mux);
- does anything in a window that can run commands or change the system: a terminal, a code
  editor, System Settings, Control Panel, Registry Editor, Task Manager, the system's password and
  permission windows;
- types where text can start a program: File Explorer, the Start menu's search, Spotlight;

and in Auto also before it answers another agent's question, and after every 50 steps on your
computer. No answer within ten minutes, or nowhere to ask (no terminal open and no phone that may
answer, see below), is a no.

What a step does is told by the Commander, and by words i-mux knows in English and Turkish: both
can miss one, and a page or a message can try to mislead it. In Auto nobody reads a message before
it goes out: stay and watch.

**What keeps it to these tools** is each CLI's own way: i-mux starts it with its own tools and your
other MCP servers turned off, and without the arguments your `config.toml` gives that CLI.

- **Codex** must be 0.100 or newer: an older one cannot leave its shell, your MCP servers and its
  web search out, so i-mux does not open it as the Commander and asks you to update it. Some
  versions (0.100 and 0.130 among those tried) can still look at a picture file.
- **Antigravity**: an MCP server that comes with one of your plugins is not turned off;
  Antigravity asks you itself before it uses it, unless a rule of yours allows it.

**From your phone** ([Your phone](#your-phone-or-another-computer)): **+** on a project has the
switch **🎙️ As the Commander** above the CLIs: turn it on, then choose one. What i-mux asks (which
window, a purchase, closing an agent) shows on the phone and on the computer at once; the first
answer counts, and the computer says which phone gave it. With no terminal open it waits for the
phone, up to 10 minutes.

- The phone has to be yours, with control, and locked with Face ID, a fingerprint or its PIN (the
  switch sets the lock first). That needs an `https://` address: a relay's or Tailscale's.
- Each yes asks for Face ID, the fingerprint or the PIN again, and the computer checks the phone's
  signature for that very question and answer: a phone left open in someone else's hands cannot say
  yes to them. A no needs none. What Claude Code asks itself in Manual is answered as any agent's
  question, without it.
- A phone that only watches is not shown the question, and a guest does not see the Commander at
  all.
- The computer has to be awake and unlocked for it to work in a window: a locked one lets no
  program see or use another's windows, and the Commander tells you so.

The CLI must be installed and signed in. The first time it may ask whether you trust the folder it
runs in, `~/.imux/commander`: it is i-mux's own. `[commander] model` picks Claude Code's model (the
others use the one they are set to), `workspace.commander_key_prefix` its key.

## Plugins

Plugins add commands to i-mux, and can act when an agent finishes, asks you something, hits its
limit, or a project opens. Each lives in its author's GitHub repository. The **📦 Plugins** view
finds them (the topic `imux-plugin`), shows what one runs before you install it, and manages
those installed; their commands are in the pane menu's **Plugins…** and on their keys after the
prefix (❓ lists them). From a terminal: `imux plugin install owner/repo`, `imux plugin list`,
`imux plugin update`, `imux plugin remove <id>`. A plugin runs as you, unreviewed and not
fenced in: install only what you trust.

i-mux's own are in [imux-plugins](https://github.com/hamzayogurtcuoglu/imux-plugins), listed
in the view: **Notify** sends a push notification to your phone ([ntfy](https://ntfy.sh)) when an
agent needs you, finishes or hits its limit (`imux plugin install
hamzayogurtcuoglu/imux-plugins/notify`, then **Plugins… → Notify → Set up notifications**).
**Reviewr** reviews an agent's changes like a pull request: **prefix R** writes
them (`git diff HEAD` and the new files) to a review opened in the editor; write comments on lines
that start with `>`, under the lines they are about; **Plugins… → Send review** sends them to the
agent, each with its file and line, and clears them. Install it with
`imux plugin install hamzayogurtcuoglu/imux-plugins/reviewr` (both need Python 3; Reviewr, git).

Writing one, its manifest, the variables it gets and the commands it calls:
[Plugins](PLUGINS.md).

## Your phone, or another computer

**Remote** on the rail (above Limits), or `imux remote`, lets a phone or another computer see and
answer your agents (D104, D155). It is off until you turn it on. Its view has two parts: **THIS
COMPUTER** — the **On / Off** pill turns access on and off, the line under it says how devices
reach it, and each paired device is listed (a click: read only, or remove) — and **OTHER
COMPUTERS**, the computers you reach over SSH ([Keys](#keys)).

1. **Remote → Connect a device…** (or `imux remote connect`) turns access on and opens the Connect
   dialog: a QR code, its link, how it reaches this computer and the time left. Scan the code
   with a phone's camera within two minutes, or press **Copy link** and open the link in a browser
   on another computer; the page that opens is i-mux, and the dialog says **✓ Connected** and
   closes. A code works once; **New code** makes another. On a phone, add the page to the home
   screen to open it like an app. On a computer's wide window the agents are listed on the left
   and the agent's screen beside them; click the screen to type straight into it (Esc twice
   gives the keyboard back).
2. The phone lists your projects and agents with their state (working, needs you, idle); one
   that needs you is at the top. Tap one to see its screen live, its lines wrapped to the phone at
   a readable size (A− / A+ change it; a double tap shows the whole screen instead, and back).
   When it asks something, its answers show as large buttons; **⌨ Keys and message** opens the
   keys (↵, Ctrl+C, Esc, arrows …) and the box that sends a message. Swipe left or right for the
   next agent. Swipe down to scroll back: an agent drawn full screen (Claude Code's fullscreen
   renderer, i-mux's default) has its conversation right above its live screen, scrolled by the
   phone itself; ↓ comes back to the live screen. **⋯ → ☰ Whole conversation** opens it on its own.
3. **⋯** next to an agent (or at the top of its screen) continues it in another CLI, renames it
   or closes it; **+** on a project opens a new agent of the CLI you pick, as the sidebar would.
   **🔑 Environment** in an agent's or a terminal's **⋯** gives it one of your computer's
   environments (see 🔑 Env), or removes its own: an agent asks first, then restarts with it and
   continues the same conversation; a terminal at its prompt takes it at once; its row then says
   `🔑 name`. Only the names reach the phone, never the values. A phone that only watches, and a
   guest, have none of these. **⋯ → Changes** lists what the agent's project changed
   and shows each file's diff; **📎** next to the message box sends a photo or screenshot to the
   agent (its path is typed in, as a pasted image's; add your words and send). **Tap 🎤** and
   speak: your words come into the message box; it stops when you pause or tap again; read them
   and send with ➤ (nothing is sent by itself). A long press on 🎤 switches Turkish / English. The phone's browser turns the speech
   into text (Google's service in Chrome, Apple's in Safari), not i-mux; it shows on a relay's or
   Tailscale's `https://` link, not on a home network's `http://` one. Projects with no
   agent are listed last, with **+** to start one.
4. A project's terminals are listed under its agents: tap one to see it and type commands. A tap
   on a project's name opens its menu: **Files** (browse the project and read a file or an image),
   **Git** (the branch, the changes and the last commits; **Commit**, **Pull**, **Push** and
   **Branch**), **Changes**, **+ New agent** and **+ New terminal** (each in a new tab, behind the
   one your computer shows, so no agent's screen is halved). Pull only fast-forwards; push
   and pull use your computer's own credentials and stop with git's message when they need a
   password.
5. **⋯ at the top of the list** is the app's menu: **Limits** (each CLI's state and usage, as
   `imux limits`: the same bars, money and reset times, a row for each account), **Auto-approve** on or off (the setting in Settings; turning it on asks first),
   **Notify me when an agent needs me** and **Lock with Face ID / fingerprint**. The last two need
   an `https://` address: a relay's (the app then opens from GitHub Pages), or Tailscale's with **Remote → Access settings… → Tailscale HTTPS** (`imux remote https on`, then
   pair the phone again; your tailnet needs HTTPS certificates turned on once, which i-mux points
   you to). On an iPhone, open the app from the home screen too.
   Notifications come straight from your computer through your phone's push service, encrypted so
   that only your phone can read them; a locked app shows nothing until Face ID, a fingerprint or
   the phone's PIN unlocks it, and locks again after 10 minutes unused. A lost lock: forget the
   phone on the computer (its **Remove** in Remote) and connect it again.
6. **At home** the phone reaches i-mux on the same Wi-Fi. **Anywhere**: with
   [Tailscale](https://tailscale.com) on the computer and the phone, the QR code carries its
   address and the phone reaches i-mux wherever it is, while the computer is on; or through a
   relay you run on a server of your own
   ([i-mux-relay](https://github.com/hamzayogurtcuoglu/i-mux-relay), **Remote → Access
   settings… → Connect a relay…**). Through a
   relay the QR code opens i-mux's app from GitHub Pages
   (`hamzayogurtcuoglu.github.io/i-mux/app/…`), the same for every computer you pair, and only
   the encrypted messages go through the relay; **▾** next to the title switches computers.

Every message between the two is encrypted with a key that only they hold (it is in the QR code
and never crosses the network); on an `https://` address the phone keeps it where not even the
app's own code can read it out. In Remote, a device's menu (or **Access settings…**) makes it
only watch or removes it, and the **On / Off** pill turns access off. On the phone, **⏻** at the
top of the list turns it off from wherever you are (it asks first; only the computer turns it on
again, with the pill or `imux remote on`, over a remote session too). While a relay or Tailscale's https is set up, i-mux serves the
phone only to this computer (they reach it from here), so the Wi-Fi's address no longer opens
it; with neither, it listens on the Wi-Fi, and the first time Windows and macOS ask whether imux
may accept incoming connections: allow it on private networks.

**A relay only carries the messages.** The phone's app comes from GitHub Pages, published from
this repository with each release, not from the relay: the relay passes encrypted messages it
cannot read and never hands your phone a program, so neither its link nor its server reaches your
phone's keys. Keep the link as you would a password all the same: a computer that has it can use
the relay. A phone paired through a relay before i-mux 0.85.0 pairs again once (its old page says
so); then remove its old entry in Remote.

## Someone else's i-mux, from a link

Another person's i-mux (or another of your computers) can be linked to yours with the same kind of
link a phone uses (D160–D162), through their relay, Tailscale or the same network.

**On their computer:** Remote → **Connect a device…**, choose **Someone else**, then **Copy link**
and send it to you (it works once, for two minutes). Someone else sees their agents only — no
terminals, files or git — and only watches until they allow control (the device's menu, or
Access settings). They see your i-mux in their devices and can limit or remove it at any time.

**On yours:** Remote → OTHER COMPUTERS → **+** → **With a link from its i-mux…**, paste the link
and press **Link** (or `imux peer add <link>`). The computer then has a section of its own in the
**Agents** view, under your projects: "🔗 its name" with its state, its projects, their agents and
(when its owner paired it as one of their devices, not for someone else) their terminals; its
agents' questions and finished work are notified here. Click a project to open it whole, as it is
there: its own window with every pane and its layout, its left panel (Agents, Files, Git, History,
Continue in), its menus and the mouse; click an agent or a terminal to open its project with it
selected (right-click → **Only this agent's screen** for its screen alone, beside the left panel;
a guest's pairing, or the other computer on an older i-mux, always gets that). What you type goes
there once you are allowed; the other computer's own detach key, or closing the tab, leaves it.
Several tabs can be open at once. Right-click an agent or a terminal to close it there, or a
project for a new terminal there, when you are allowed to act. Its agents run on their computer,
with their accounts: closing a tab, disconnecting or quitting i-mux leaves them running.

A project's **+** (on its row, when you are allowed to act), or right-click → **New agent…**, asks
where the agent runs:

- **There, on <computer>**: one of the CLIs installed there, started there with its account, as
  its owner would start it.
- **Here, on its files**: one of your CLIs, with your account (your subscription), working on
  that computer's project. It opens as a project of its own, "<project>@<computer>", in an empty
  folder under `~/.imux/remote/`, and reaches the project through i-mux's tools (`remote_list`,
  `remote_read`, `remote_write`, `remote_run`: commands, tests and git run there, in the
  project's folder). i-mux adds its own MCP server to that CLI first when it is not there (as
  Settings → i-mux tools does). Nothing of yours, no sign-in, goes to the other computer.

Neither is offered while you only watch. `imux peer agent <computer> <session> <cli>
--there|--here` does the same.

In **Remote**, OTHER COMPUTERS lists it as one row: click it, or right-click its title in Agents,
for **Disconnect** (its tabs close; **Connect** follows it again, without a new link) or
**Remove…** (it leaves Agents, and your agents working on its projects from here stop, their
conversations kept in History; a new link is needed to link it again). `imux peer ls`, `imux peer
disconnect|connect|rm <name>`. Only colors come through from its screen: no other escape
sequence it sends reaches your terminal.

**How quick it is.** What you type goes out at once, several keys on their way together, and the
other computer types them in order; its screen comes back compressed. `imux peer ping <name>`
measures the way there and back (10 times; `-n` for more): the first answer includes connecting,
the others show the network itself. Typing reaches the screen there and back once, plus the time
the agent takes to draw. Through a relay every key goes by the relay's server; a computer you reach
over Tailscale directly, or a machine over SSH (Remote → OTHER COMPUTERS → **+** → **Over SSH…**),
skips that hop.

## Pasting images

Copy a screenshot (or image files in Finder / your file manager) and press
**Ctrl+V** in any agent's pane, as many times as you like: i-mux saves the image under
`~/.imux/images/` and gives the agent its path, the way a dropped file arrives (Antigravity gets
`@path`). **Alt+V** does the same; use it where the terminal keeps Ctrl+V for itself (Windows
Terminal). With no image on the clipboard Ctrl+V reaches the agent as usual.
It reads the macOS clipboard, Wayland's (`wl-clipboard`), X11's (`xclip`), and from WSL the
Windows clipboard: copy on Windows, paste in WSL. Over SSH the clipboard is on the other machine,
so it cannot work there. `imux doctor` says what it uses; Settings turns it off.

## Copying text

Text you select in an agent goes to your clipboard as it does without i-mux: the CLI copies it
with OSC 52 and i-mux passes that on to the terminal, over SSH and VS Code tunnels too (the
terminal has to allow it; most do). Text you select with the mouse in a shell or an SSH session
(the selection clears when you let go: it is copied) goes there too, and i-mux also writes it to
the system clipboard itself (`pbcopy`, PowerShell's `Set-Clipboard`, `wl-copy` or `xclip`), so it
pastes even in a terminal that ignores OSC 52, such as macOS's Terminal. A Copilot started before i-mux 0.78.1 needs a restart for it.
To keep programs off your clipboard, put `set -s set-clipboard external` in
`~/.imux/engine.local.conf`.

## OpenCode

**OpenCode** works with any model endpoint you set up in OpenCode (OpenAI-compatible APIs such as
NVIDIA's or Groq's free tiers, Anthropic, Ollama on your machine ...): a handy place to continue
when the others hit their limits. i-mux needs OpenCode 2: Settings → **Updates**
installs it (its letter, `e`), as do `curl -fsSL https://opencode.ai/v2/install | bash`, `npm i -g
@opencode/cli` and `brew install opencode`. OpenCode's first install script and npm's `opencode-ai`
give OpenCode 1; after them, run `opencode upgrade --major`. `imux doctor` checks that it can run.
With an OpenCode Go plan, the limits panel shows its 5-hour, weekly and monthly use. Add a key inside OpenCode with `/connect` (pick NVIDIA or Groq,
paste the key from build.nvidia.com or console.groq.com; no account needed), then choose a model
with `/models`.

## The engine

i-mux runs on **i-mux-core**, a terminal engine made for i-mux; it ships in the same release
(`imux-core`, next to `imux`) and is the only engine, whatever else is installed. imux carries it too: installed with `go install` alone, i-mux runs it from
`~/.imux/engine/imux-core`, made from imux itself. `imux doctor` shows its version. An `[engine] backend` other than `"core"`
left in `~/.imux/config.toml` from an earlier version is ignored, with a warning.

Updating from a version that ran on another multiplexer: the next `imux` moves the projects that
server still runs to the engine. It closes that server and offers **Restore last session**, which
reopens them with their agents resuming their conversations. That program, and its other servers,
stay as they are.

