# Plugins

A plugin adds commands to i-mux, and can act when an agent finishes, asks you something, hits
its limit, or a project opens. It is a folder with an `imux-plugin.toml` and any program: a
script, a binary. It lives in its author's own GitHub repository and does its work through the
`imux` command line, so it can be written in any language.

- [Installing and managing](#installing-and-managing)
- [Writing a plugin](#writing-a-plugin)
- [The manifest](#the-manifest)
- [What a plugin runs with](#what-a-plugin-runs-with)
- [What a plugin can do](#what-a-plugin-can-do)
- [Events](#events)
- [Publishing](#publishing)
- [Every system](#every-system)

> **A plugin runs as you**, with your files and your access. i-mux does not review it or fence
> it in. Before installing, i-mux shows what each of its commands and events runs: install only
> what you trust.

## Installing and managing

**From the panel.** 📦 on the left panel's rail opens the **Plugins** view. Its search box filters
**INSTALLED** as you type and, after a pause, searches GitHub for public repositories with the
topic `imux-plugin` (**DISCOVER**, the most stars first; answers are kept 10 minutes, and
GitHub's limit for searches without a sign-in is said as such; a collection's plugins are listed
one by one, see [Publishing](#publishing)). A click on a found plugin
downloads it and shows how to use it (its keys, **Plugins…**, its icon on the rail, what runs by
itself), then, dimmed, where it comes from, what it runs and what it needs: **Install** installs
it, **Update** when an older commit of it is installed; one installed at that commit says so. 🔗 in the view's title (**Install from a link…**) takes a GitHub address. An
installed plugin's **⋯** (or a right-click) has **Details…**, **Disable** / **Enable**,
**Update…** and **Remove…**.

**From a terminal.**

```sh
imux plugin install acme/notes             # owner/repo
imux plugin install acme/tools/reviewr     # a folder of a repository
imux plugin install https://github.com/acme/notes --ref v1.2.0
imux plugin list                           # what is installed, and whether it runs here
imux plugin update                         # every plugin from GitHub (or: update notes)
imux plugin disable notes                  # enable notes, remove notes
```

`install` downloads the commit of the branch, tag or commit asked for (the default branch's
otherwise), shows the plugin and asks; `--yes` goes ahead without asking. `update` shows what the
newer commit runs before it replaces the plugin. A plugin made for another system, or for a
newer i-mux, is not installed; one that needs a program that is not on `PATH` is installed and
says what is missing.

Plugins are kept in `~/.imux/plugins/<id>/`, their own files in `~/.imux/plugin-data/<id>/` (kept
when a plugin is updated, removed with it), and the list in `~/.imux/plugins.json`.

**Running a command.** The pane menu's and the agent menu's **Plugins…** list every enabled
plugin's commands, and the help (❓) lists their keys. A command with a `key` runs from that key
after the prefix, unless the key is i-mux's own, the engine's, or another plugin took it first:
then it runs from **Plugins…** only, and `imux plugin list` says so. `imux plugin run <id>
<command> --pane <pane>` runs one from a terminal.

## Writing a plugin

A folder, a manifest, a program:

```toml
# imux-plugin.toml
id = "hello"
name = "Hello"
version = "0.1.0"
description = "Says hello to the agent's project."
requires = ["python3"]
requires_windows = ["py"]

[[command]]
id = "greet"
title = "Say hello"
key = "Y"
in = "background"
run = ["python3", "${IMUX_PLUGIN_DIR}/greet.py"]
run_windows = ["py", "-3", "${IMUX_PLUGIN_DIR}/greet.py"]
```

```python
# greet.py
import os
import subprocess

project = os.path.basename(os.environ["IMUX_PROJECT"])
subprocess.run([os.environ["IMUX_BIN"], "notify", "--title", "Hello", "Hello from " + project])
```

Use it in place while you write it: `imux plugin link ~/code/hello`. A linked plugin runs from
its folder, so a change shows the next time a command runs (a new key, after `imux plugin
link` again). `imux plugin list` reports a manifest's errors with their line; `link` also says
its warnings (a field i-mux does not know is a warning, not an error, so a newer i-mux's fields
do not break an older one).

Complete examples are in [imux-plugins](https://github.com/hamzayogurtcuoglu/imux-plugins), i-mux's
own collection: [Notify](https://github.com/hamzayogurtcuoglu/imux-plugins/tree/main/notify) (events,
a setup in a popup) and [Reviewr](https://github.com/hamzayogurtcuoglu/imux-plugins/tree/main/reviewr)
(two commands, i-mux's editor), each in Python with its own tests.

## The manifest

| Key | |
|---|---|
| `id` | A lowercase letter, then lowercase letters, digits or `-`; 32 at most. Unique: its folder's name when installed. |
| `name`, `version` | Shown in the Plugins view and the menus. Required. |
| `description` | One line. |
| `platforms` | `macos`, `linux`, `windows`; every system when absent. |
| `min_imux` | The oldest i-mux it runs on (`"0.104.0"`). |
| `requires` | Programs that must be on `PATH` (`["python3", "git"]`); `requires_windows`, `requires_macos`, `requires_linux` for one system. |
| `[[command]]` | A command: `id`, `title`, `run` (an argv; `run_windows`, `run_macos`, `run_linux` for one system), `in`, an optional `key`, an optional `rail` and `rail_nerd`. |
| `[[on]]` | An entry for an event: `event` and `run` (with the same per-system forms). |

**`in`**, where a command runs:

- `popup` (the default): in a popup of 80% of the window, as i-mux's dialogs. It closes when the
  program ends well, and stays, with its output, when it fails.
- `pane`: in a pane beside the current one.
- `tab`: in a new tab of the project.
- `background`: on its own, without a terminal. Its output goes to the plugin's `log`.
- `here`: in the terminal that runs `imux plugin run <id> <command> [-- args…]`, with the args
  after `--` added to its `run`, that terminal's input, output and exit status, and no time
  limit; `IMUX_PANE` is the pane it is run from. It has no key and is not in **Plugins…**: it is
  how an agent, which runs commands in its shell, uses a plugin
  (`imux plugin run browse agent -- click 12`).
  Each one is also a tool of i-mux's MCP server (`imux mcp serve`), named `<id>_<command>`
  (`browse_agent`) and described by its title and the plugin's description, so an agent finds
  it among its tools; its one input, `args`, is the words after `--`. A call returns the
  command's output (64 KB at most) and fails when its exit status is not 0 or it runs past
  50 s. Give the command a `help` that says its actions: an agent is told to start there.

**`key`**: a key after the prefix: `R`, `M-r` (Alt), `C-F5`; the function keys, the arrows,
`Home`, `End`, `PageUp`, `PageDown`, `Tab`, `Space`, `Enter`.

**`rail`**: an icon on the left panel's rail, below **Plugins**: one emoji or symbol (`"🌐"`),
with the plugin's name as its label (each command's title when it has more than one). A click runs the command for the panel's pane, as
**Plugins…** does. The rail shows four plugin icons at most, by plugin id; a disabled plugin, or
one that does not run here, shows none; a `here` command has none.

**`rail_nerd`**: the icon in the nerd icon theme, where the rail's own icons are Nerd Font glyphs
of one colour: one Nerd Font glyph, written as its code (`rail_nerd = "\ueb01"`, the codicon
globe; any private-use character, as Nerd Fonts' are). It needs `rail`, which the emoji theme
keeps showing; without it, the nerd theme shows `rail` too. i-mux 0.111.0 or newer; an older one
warns that it does not know the key, and shows `rail`.

**`run`** is an argv, never a shell line: `["python3", "${IMUX_PLUGIN_DIR}/x.py", "--fast"]`.
`${IMUX_PLUGIN_DIR}` and `${IMUX_PLUGIN_DATA}` stand for the plugin's folder and its data
folder; nothing else is replaced. For a shell, run one: `["sh", "-c", "…"]`.

## What a plugin runs with

A command runs in the project's folder, with these variables:

| Variable | |
|---|---|
| `IMUX_BIN` | The i-mux that runs it: call it for everything below. |
| `IMUX_PANE` | The pane it runs for (`%3`): where its menu or key was used (from the left panel, the agent the panel applies to). |
| `IMUX_PROJECT` | The project's folder. |
| `IMUX_SESSION` | The project's session. |
| `IMUX_PLUGIN_ID`, `IMUX_PLUGIN_DIR` | Its id and its folder. |
| `IMUX_PLUGIN_DATA` | A folder for its own files, kept across updates. |
| `IMUX_PLUGIN_TERM` | `1` when it has a terminal of its own (popup, pane, tab), empty in the background. |

`IMUX_AGENT` is empty: a plugin is not an agent, and what it sends to one with `imux send` is
yours (it arrives as `[from user] …`).

A background command's output, and an event entry's, go to `~/.imux/plugin-data/<id>/log` (its
last 256 KB, with a line before and after each run). A background command that fails says so,
with its exit status and its log.

## What a plugin can do

Everything through `"$IMUX_BIN"`:

| Command | |
|---|---|
| `notify <text> [--title T]` | Shows the text on the attached windows' status line, and as i-mux's notification when notifications are on. |
| `choose [--title T]` | A Quick Pick of the lines on its standard input; prints the line chosen, exits 1 when none is. In the plugin's own terminal when it has one, else in a popup on the window that shows `IMUX_PANE`. |
| `edit <file> [--line N]` | Opens the file where files open: i-mux's editor beside the pane, or your editor. |
| `send <pane> <text\|->` | Types the text into an agent and presses Enter (`-`: from standard input). |
| `keys <pane> <key>...` | Presses keys in an agent, as typed: `1`–`9`, `y`, `n`, `a`, `Enter`, `Escape`, eight at most. Answers a question's choices without pasting text or an Enter of its own. |
| `panes --json` | The agents: pane, agent, project, session, idle or busy. |
| `read <pane>` · `wait <pane>` | An agent's screen; waits until it is idle. |
| `ask <agent> <question>` · `task <agent> <task>` | Asks another agent, gives it a task, and prints its answer ([the agent bus](AGENT-BUS.md)). |
| `split <agent\|shell>` · `tab <agent\|shell>` | Opens an agent or a shell beside the pane, or in a new tab. |
| `web open <file\|url>` · `worktree new <branch>` | Shows a page, live; starts work on a branch in a worktree. |

`imux help` lists every command; `imux <command> --help` gives its options. An agent is named
by its pane (`%3`), its name, or `<project>/<agent>`.

## Events

An `[[on]]` entry runs in the background when its event happens, with the event as JSON on its
standard input:

| Event | When |
|---|---|
| `agent.done` | An agent finished its turn, after working 10 s or more (as the notification). |
| `agent.needs_you` | An agent asks you something. |
| `limit.hit` | An agent hit its usage limit. |
| `project.open` | A project was opened. |

```json
{"kind": "agent.done", "pane": "%3", "agent": "claude", "project": "/home/me/code/api", "session": "api-1", "at": "2026-12-13T14:05:00+03:00"}
```

`limit.hit` adds `until` (when the limit lifts, if known); `project.open` has `project` and
`session` only. An entry runs once at a time: an event that comes while it runs is logged and
dropped. It is stopped after 60 seconds.

```toml
[[on]]
event = "agent.done"
run = ["python3", "${IMUX_PLUGIN_DIR}/on_done.py"]
```

## Publishing

1. Put the plugin at the top of a public GitHub repository: `imux-plugin.toml` beside its
   `README.md`.
2. Add the topic `imux-plugin` to the repository, so the Plugins view finds it, and give the
   repository a description: the view shows it.
3. **Several plugins in one repository** (a collection, as
   [imux-plugins](https://github.com/hamzayogurtcuoglu/imux-plugins) is): a folder each at the
   repository's top, with its `imux-plugin.toml` and `README.md`, and the topics `imux-plugin`
   and `imux-plugin-collection`. The Plugins view lists each of them on its own row, with its
   manifest's description (50 folders at most); each installs from its address,
   `owner/repo/folder`. Put the plugins' names in the repository's description: the view's
   search finds a repository by its own words, then keeps the plugins that have them.
4. A plugin in any other folder of a repository installs from its address, `owner/repo/folder`
   (or `owner/repo/a/b`), with `imux plugin install` or **Install from a link…**; the view does
   not list it.

i-mux installs a plugin at a commit and updates it only when asked, showing what the newer
commit runs. Tag releases if you want people to pin one (`--ref v1.0.0`).

## Every system

A plugin runs on macOS, Linux (WSL included) and Windows unless its `platforms` say otherwise:

- There is no shell: `run` is an argv on every system. Give `run_windows` where the program
  differs (`py -3` for Python, `powershell -File` for a script).
- Say what you need with `requires`, and `requires_windows` where it differs (`py` rather than
  `python3`).
- Build paths with your language's path functions; `IMUX_PLUGIN_DIR` and the others are native
  paths.
- `imux choose` reads its own terminal from `/dev/tty` on macOS and Linux and from the console
  on Windows: call it, do not open the terminal yourself.

For tests of i-mux itself, `IMUX_PLUGIN_GITHUB` points the GitHub API at a fake server; it is
not meant for anything else.
