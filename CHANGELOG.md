# Changelog

All notable changes to i-mux are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.127.8] - 2026-12-31

Menus close without leaving anything on the screen.

### Fixed

- The Commander's menus left a corner or an edge of their frame on the screen after they closed. So did the
  menu of a file, a chat or a project whose name has an emoji such as ❤️.

## [0.127.7] - 2026-12-31

Git gets the time it needs, and a connection that hangs does not.

### Fixed

- A commit whose hook takes longer than 10 seconds is made now; it was stopped with "signal: killed", and
  so were a checkout or a merge of a big repository. Such an action has 10 minutes, and git takes its lock
  files away when it is stopped.
- A pull or push from the phone whose connection hangs ends after 90 seconds and says so. It waited as long
  as the other side said nothing.
- When an agent finishes a task another one gave it, i-mux counts what changed without git's lock, so an
  agent committing at that moment is not turned away.
- On Windows, comparing files, searching a project and asking a CLI for its models or its newest version
  left programs running when they took too long.

### Changed

- On Windows the i-mux that waits beside each agent gives its memory back while it waits: 0.4 MB
  in place of 8 (measured on Windows).
- i-mux allocates 2 MB less each time it starts.

## [0.127.6] - 2026-12-30

i-mux no longer wears the computer out with git, on Windows above all.

### Fixed

- On Windows i-mux could take most of the processor in a big project. Where git needed longer than two
  seconds, i-mux stopped only the program that starts git; the real one went on, and the next look
  started another. They piled up, with nobody looking too. A git that takes too long now ends whole.
- In such a project the panel could stand still for up to a minute. It keeps what it showed last now.

### Changed

- The panel asks git one question where it asked four or five, and counts the changed lines of the
  changed files only, when one of them changed.
- A repository that answers slowly is asked less often. Refresh and your own actions in Source Control
  still show at once.
- The panels of projects you are not looking at ask git nothing; another project's branch in the list
  may be some seconds late.

## [0.127.5] - 2026-12-30

Lighter sidebars while agents work.

### Changed

- The sidebars of projects you are not looking at no longer turn their spinner; it turns again as soon
  as you switch to one.
- A sidebar writes only the rows that changed, not the whole panel 8 times a second. With five
  projects at work, i-mux took about 3% of a processor core in place of 7% (measured on an M4).

### Fixed

- After changing from a theme to the terminal's own colors, the sidebar's first row kept the old
  theme's for a moment.

## [0.127.4] - 2026-12-30

What a phone that was just removed or locked may still see.

### Fixed

- A phone removed on the computer at the very moment i-mux read a screen for it still got that one
  screen before it was cut off. Whether it may see something is now checked again right before
  anything is sent, for answers and notifications too.
- The same for a phone that gets locked: it is told that it is locked, and nothing else.
- A project's whole window, open on a device that gets locked, went on sending its output. It waits
  for the unlock now, and then comes in order.

## [0.127.3] - 2026-12-30

The Commander's work on your computer under WSL, tried on a real WSL 2.

### Fixed

- Nothing it typed reached a Linux program's window under WSL, and it was not told. It is typed with
  your keyboard's keys now, Turkish letters and AltGr signs too; a letter your keyboard does not have
  (an emoji) is refused by name before anything is typed.
- In Auto it worked in a Linux terminal's window under WSL without asking, as Windows does not tell
  which program such a window is. Every step in one is asked now, and in remote desktops and Hyper-V's.
- With Windows' folders not on WSL's PATH (`appendWindowsPath=false`), or drive C mounted elsewhere than
  `/mnt/c`, it did not start. Pasting pictures finds PowerShell there too.
- It did not start from a folder that was deleted meanwhile.
- With WSL's interop turned off it says so, and where to turn it on.

## [0.127.2] - 2026-12-30

The Commander's work on your computer on Linux (X11), tried for the first time under six window
managers.

### Fixed

- With one window chosen, every click landed too far right and down, by the window's title bar.
- A line's end in what it types was dropped, so a message was not sent; letters your keyboard does not
  have (ş, é, Cyrillic, emoji) were sometimes lost or, for Ü, Ö and Ç, small; Caps Lock turned the case
  around.
- It could wait without end for a window whose own question was open.
- On newer GNOME a window's frame was listed beside the window, and nothing could be typed in it.
- A window that reaches over the screen's edge was clicked in the wrong place.
- GNOME's Settings and Console, JetBrains editors and more of Linux's terminals, settings and password
  prompts were not among the windows in which every step is asked.
- Alt+F2, which opens "run a command", and Ctrl+Alt combinations are refused, as the Windows key is.
- In a Wayland session it says that it needs X11, in place of clicking into nothing.
- A tool of the desktop's that hangs is given up after 30 seconds.
- A locked screen is noticed in Codex too, and with i3lock, slock, xsecurelock and xtrlock.
- A program it opens no longer takes itself for a pane of i-mux's.

### Changed

- On Linux `xwininfo` and `xprop` (`x11-utils`) are now needed with one window chosen too, and
  `xmodmap` (`x11-xserver-utils`) to type letters the keyboard does not have. What is missing is named.

## [0.127.1] - 2026-12-30

### Fixed

- On macOS the Commander got stuck in the address bar of Chrome and Safari with one window chosen: the
  list of suggestions under it, a window of its own, was taken for another window in front, and nothing
  was typed or Enter not pressed.
- In Claude Code's Manual the terminal could stay behind the window when the Commander looked again
  after several steps in one go, with its next question there.
- With one window chosen, a click no longer goes to another window that lies over that point and that
  the Commander's picture does not show, such as i-mux's own terminal kept always on top. It is told,
  and nothing is done. An open menu is clicked as before.
- Windows' Control Panel is now among the windows in which every step is asked, in every language: it
  is a folder of File Explorer's, so the firewall, user accounts and programs were worked in without
  asking in Auto.

## [0.127.0] - 2026-12-29

### Added

- The Commander can do up to eight steps in your window in one go, such as click, type, Enter, and
  no longer has to think before each. i-mux looks in between in its place, and stops when another
  window comes to the front, the window moves or changes its title, the place of a click looks
  different, typed text shows nowhere, or you take the mouse. What cannot be undone is never among
  them, and is asked as before.

### Changed

- The Commander's single steps are faster too: measured on macOS, a click takes about 0.7 s in i-mux
  instead of 2.7 s. In Auto only a message still waits a second and a half before it goes (moving the
  mouse or a key stops the others); macOS is asked through one helper that stays open; and the picture
  after a step is taken when the window has come to rest, not always after half a second.
- After your yes in i-mux's box a step goes on at once; it waited three seconds for your hands.

## [0.126.6] - 2026-12-29

### Fixed

- The Commander on Windows and WSL always asks before it works in Windows' own Settings, whatever
  language Windows is in, in Auto too. It knew the window by its English or Turkish title only.

## [0.126.5] - 2026-12-29

### Fixed

- The Commander on macOS:
  - An emoji or é in its text came out as "a", and so did ğ and ş on a US keyboard layout, and all
    Latin text on one without Latin letters. On such a layout a shortcut such as Cmd+S was Cmd+A.
  - A text that starts with a dash was not typed, and a click on a screen left of the main one failed.
  - When the app in front had no window left, what was typed, and Cmd+Q, went to that app and not to
    the window you picked.
  - Terminals, System Settings, password managers and the like are known by their file too, so also
    when macOS shows their names in a language other than English or Turkish.
  - Apple's Passwords app is closed to it, like the other password managers.
  - A click without the Accessibility permission, or the whole screen's picture without Screen
    Recording, says which permission is missing.

### Changed

- The Commander does not press Cmd+Space, Cmd+Tab, Cmd+Shift+Q (log out) or Ctrl+Cmd+Q (lock).

## [0.126.4] - 2026-12-29

### Fixed

- The Commander on Windows and WSL:
  - After a step stopped with Esc, or one Windows did not answer, every later step in a window failed
    until the Commander was opened again. The next step works.
  - Text could go to the window's menu instead of the window, and run what is in it.
  - With the mouse's buttons swapped in Windows, a click was the other button.
  - At a screen scale such as 125 % or 150 %, clicks in older programs missed, and on two monitors with
    different scales in any program.
  - Visual Studio, Android Studio, Git Bash, ConEmu and every console window are always asked about,
    in Auto too, like the other programs that run commands.

### Changed

- The Commander does not press Ctrl+Escape, Alt+Tab or Alt+Escape: they reach outside the window, as
  the Windows key does, which it never pressed.

## [0.126.3] - 2026-12-29

### Fixed

- Resizing the window just as an agent ended could give its pane's size to a pane opened after it,
  whose text then broke at the wrong column. Close i-mux fully and start it again after the update.
- On Windows, i-mux waited for ever when its engine did not start. It says so after 5 seconds, as on
  macOS and Linux.

## [0.126.2] - 2026-12-29

### Fixed

- On older Windows builds (seen on 20348) every pane and popup that had closed left a small system
  resource open until i-mux was closed. Close i-mux fully and start it again after the update.
- On Windows, a client that connected just as i-mux was closing could make it close something twice.

## [0.126.1] - 2026-12-29

### Fixed

- On Windows, selecting text with the mouse in Claude Code froze its pane: nothing it drew afterwards
  showed, and Esc did not help. The pane goes on, and the selection is copied. Close i-mux fully and
  start it again after the update: a pane that is already open keeps the old engine.

## [0.126.0] - 2026-12-27

### Changed

- In Auto the window the Commander works in stays in front: the terminal no longer comes back
  after every step, only when i-mux has to ask you. Move the mouse or press a key to stop
  it. After it answers a message it was watching for, the window you were in comes back.
- On the phone, **+** lists each CLI once, with a switch **🎙️ As the Commander** above them.

## [0.125.0] - 2026-12-27

### Added

- **🖥️ Everything** at the top of the Commander's window box, on the phone too: it sees the whole
  screen, clicks anywhere on it, and opens programs that are not open. The terminal i-mux runs in and
  password managers stay closed to it (the latter black in its pictures), what cannot be undone is
  still asked, and in Auto your own hand on the mouse or the keyboard stops it. On Linux it needs
  `xprop` too.

### Changed

- The Commander asks before it types where text can start a program (File Explorer, the Start menu's
  search, Spotlight), and for each step in the system's own password and permission windows.

### Fixed

- With the computer's screen locked the Commander said that another window was in front, and what it
  typed could have gone to the lock screen. It says that the screen is locked, and does nothing in a
  window until you unlock it.

## [0.124.0] - 2026-12-27

### Added

- The Commander from the phone: **+** on a project opens an agent **🎙️ As the Commander**, and what
  i-mux asks for it (which window, a purchase, closing an agent) shows on the phone too. Only your
  own phone, locked with Face ID, a fingerprint or its PIN, can do so, and each yes is signed with
  it for that one question.

### Security

- Someone else's phone or i-mux (a guest) that you allowed control could type to an open Commander,
  and so reach your windows. A guest does not see a Commander any more, and may not watch, read or
  type to one.

### Fixed

- With many tabs open on a very busy computer, a click on a tab could scroll the tab bar back to the
  first tabs, the one clicked out of sight.

## [0.123.0] - 2026-12-27

### Added

- Jobs that start by themselves: in ⏰ a job's time can also be new commits, a new pull request on
  GitHub, a red CI run, an agent that finishes, or another job's report. The run is told what
  happened (the commits, the pull request with its diff, the red jobs). Private repositories work
  through `gh`; an outsider's pull request is always looked at read only; a job's own commits start
  nothing.

## [0.122.0] - 2026-12-27

### Added

- The Commander can answer when a message comes: with Auto on, "when Ada writes on WhatsApp, answer
  her in my style". i-mux watches the part of the window with the messages, without the model, and
  wakes the Commander when it changes. It works for any window. The pane's label shows 👁 while it
  watches; the pane's menu, or telling it, ends it. A step then waits until your keyboard and mouse
  have rested, and nothing is typed over a line you are writing in the Commander.

### Fixed

- The Commander typed a text without the Enter at its end, so a message stayed unsent in its box
  until a second step.

## [0.121.0] - 2026-12-27

### Changed

- In Auto the Commander sends the messages you ask for without i-mux asking about each one: an
  answer in a chat, a mail, a comment. It still asks before it buys, pays, deletes, installs, signs
  in, submits a form, shares files or changes a permission, and before every step in a terminal, a
  code editor or the system's settings. In Manual, and when the mode is not known, messages are
  asked as before.

### Fixed

- The Commander took a message field named "mesaj giriş alanı" for signing in, and asked before
  typing in it.

## [0.120.0] - 2026-12-27

### Added

- Open an agent as the Commander, whichever CLI it is (Claude Code, Codex, Antigravity, Copilot,
  OpenCode): the menu that asks where it opens has a row **🎙️ As the Commander: off / on**. On, the
  pane is the Commander: it directs your other agents and works in a window of your computer, and
  can do nothing else. Left off, the CLI opens as always. It is a pane like the others, marked 🎙️ in
  the sidebar, on its label and on the phone; a restart or a resume keeps it the Commander. Codex
  must be 0.100 or newer for it: an older one cannot leave its shell out, and i-mux says so.
- The Commander has a Manual and an Auto mode. In Manual every step is asked; in Auto it goes on by
  itself, and i-mux still asks before it closes an agent, answers another agent's question, sends,
  buys, deletes or installs something, or works in a window that can run commands. In Claude Code
  they are its own modes (Shift+Tab); for the others i-mux asks, and Auto is a choice in its box and
  a row in the pane's menu.

### Changed

- `prefix Space` goes to the open Commander, or asks which CLI it is and where it opens.

### Removed

- The Commander's bar at the bottom of the window, with its plan and its Computer mode: the
  Commander's pane does both.

## [0.119.2] - 2026-12-26

### Fixed

- The Commander's Computer mode listed only the windows on screen. It now lists every open one:
  minimized windows and those on another desktop or in full screen come after the others, marked
  "not on screen", and are restored and brought to the front when Claude works in them.

## [0.119.1] - 2026-12-26

### Fixed

- The phone took a message of at most 4,000 bytes (about 2,000 Turkish characters) and lost a
  longer one with only "Not sent". It now takes 16,000 bytes, pastes a long message into the
  agent as a desktop paste does, says when one is too long, and keeps a message that was not
  sent in the box.

## [0.119.0] - 2026-12-26

### Added

- The Commander's 🖥️ Computer mode: Tab in the bar, choose a window, and say what to do in it.
  Claude sees pictures of that window only; every click, typed text, key or scroll waits in the
  bar word for word, Enter does it, n refuses it, Esc stops. Input reaches only the chosen window,
  and the terminal comes back to the front after each step. Windows and WSL, macOS, and Linux on
  X11.

## [0.118.0] - 2026-12-25

### Added

- The Commander: `prefix Space` (or 🎙️ Commander… in an agent's menu) opens a bar at the bottom;
  say what you want done with your agents ("answer the api one's question with yes", "tell the
  codex in web to run the tests"). i-mux's own Claude looks at them, shows what it looks at, and
  lists its plan word for word: Enter does it, Esc drops it. It can only message agents, press
  their keys, open, close or restart them, never run a command or touch a file.

## [0.117.1] - 2026-12-25

### Fixed

- The phone's 🎤 wrote nothing: it listened while held, and a phone's browser gives the
  microphone only to a finished tap. Now a tap listens, a pause or a second tap stops, and a long
  press switches Turkish / English; a failure says why.

## [0.117.0] - 2026-12-25

### Added

- The phone app: hold 🎤 beside the message box and speak; the words come into the box to read
  and send (nothing is sent by itself). A tap switches Turkish / English. It shows on a relay's
  or Tailscale's `https://` link.

## [0.116.0] - 2026-12-23

### Added

- A linked computer's window: files dropped on it are sent to that computer (after you press
  Enter, at most 8 MB each) and their paths there pasted, so its agent gets the file, or its
  Files copies it. Esc pastes the paths as text, as before.

## [0.115.0] - 2026-12-22

### Added

- Files: **Download** in a file's or folder's menu copies it into your Downloads folder (under
  WSL, Windows' own Downloads) and shows it there; **Upload…** in a folder's menu opens the
  system's file picker and copies the chosen files into the folder; files dropped on Files
  while it has the keyboard are copied into the selected folder. Nothing is overwritten.

## [0.114.2] - 2026-12-19

### Fixed

- An environment a pane still runs with is not deleted: Delete lists those panes to take it off
  first. Deleting it left the agent on that provider without its 🔑, and its limits were
  counted against your own subscription.

## [0.114.1] - 2026-12-19

### Fixed

- Files made inside i-mux are as the same command makes them in your own terminal: i-mux set a
  private umask (077) that every pane, agent, build and git command inherited, so their files
  were readable by you alone (0600) and a web server, Docker or another user could not read
  them. i-mux's own files in `~/.imux` stay private by their own modes. Restart i-mux for
  running panes to get it.

- Money limits are read only from the agent's own message: the same words in code an agent
  shows, or in the output of your own program it runs ("insufficient_quota", "exceeded your
  current quota", "credit balance is too low"), no longer mark the agent limited or start a
  switch. Codex's quota is matched by its own wording.
- A reset time with seconds ("2026-11-21T00:00:00Z") keeps its UTC zone, and "resets Dec 1,
  2026" no longer reads the year as an hour.
- A spend reading without a reset time no longer shows the last period's dollars.

## [0.114.0] - 2026-12-19

### Added

- Limits are kept per account: a Claude pane with an environment (🔑 glm, 🔑 work) has its own
  limit and its own usage reading, so a GLM or gateway quota no longer marks the subscription
  limited, and a switch from such a pane only skips that account's limited agents. The limits
  panel has a row for each account.
- Money limits: a gateway's "spend limit reached · resets Dec 1", "credit balance is too low",
  "out of credits", "insufficient_quota" and similar messages are limits for Claude, Codex,
  OpenCode and Antigravity, with their reset dates. A spend or plan window at 100 % or more
  marks the account limited until it resets.
- The phone's Limits shows what the computer shows: bars with percentages and reset times, the
  dollars of a spend limit, Copilot's quota, OpenCode Go's windows, and each account's name
  (`imux limits --json` rows carry `env` and `lines`).

### Fixed

- A spend limit's dollars no longer flicker away between Claude's readings: a reading without
  them keeps the last ones of the same period.

## [0.113.10] - 2026-12-19

### Fixed

- A linked computer's window shows its first output at once: output written while the window
  was still being opened waited for the next one (on a quiet window, until something changed).

## [0.113.9] - 2026-12-19

### Fixed

- Two agent switches in the same second (auto mode switching every pane at a limit) no longer
  share one handoff file: each new agent reads its own pane's conversation, never another's.
- A linked computer's window no longer freezes after a short network drop: the old
  connection, found gone after the window had connected again, closed the new connection's
  window too (its output stopped, typing was refused).

## [0.113.8] - 2026-12-19

### Fixed

- A weekly limit message still on the screen after its reset ("resets Nov 8, 9am" read on
  Nov 10, when i-mux restarts after an update) no longer records a limit until next year's
  Nov 8: a date just past is a reset already gone.

## [0.113.7] - 2026-12-17

### Fixed

- The phone names an agent as the sidebar does: the title the agent gives its conversation
  (the one `claude --resume` lists) instead of "Claude", until you rename it; your name stays.
  A linked computer shows the same names.

## [0.113.6] - 2026-12-17

### Fixed

- On the phone, a full-screen agent's earlier conversation looks like its terminal (the same
  font, size and colours as the live screen, `>` before your messages and `●` before the
  answers) and goes on right above the live screen, instead of chat bubbles (D209).

## [0.113.5] - 2026-12-17

### Fixed

- Scrolling a full-screen agent on the phone is smooth: its conversation now sits right above
  its live screen and the phone scrolls it itself, under your finger, as a terminal's scrollback.
  Before, each swipe paged Claude Code half a screen and waited for the computer, so it jumped,
  and going back down mixed the two (D209).

## [0.113.4] - 2026-12-16

### Fixed

- The phone no longer opens the conversation view from **Earlier** on a full-screen agent: the
  button is gone there, since a swipe scrolls it; the whole conversation is **⋯ → ☰ Whole
  conversation**. Two swipes in a row no longer read as a double tap, which switched to the
  whole-screen view and left half the phone black; the saved view starts readable again
  (D209).

## [0.113.3] - 2026-12-16

### Fixed

- On the phone, a swipe scrolls an agent's conversation in Claude Code's fullscreen renderer,
  which i-mux starts by default: it draws on the alternate screen, where nothing is kept to
  scroll back to, so a swipe moved nothing, while `claude` typed in a terminal scrolled. Past
  the screen's edge a swipe (or a wheel on a computer) now sends Page Up / Page Down to the
  program, and ↓ takes Claude Code back to its latest message (D209).

## [0.113.2] - 2026-12-16

### Fixed

- An agent's row shows the title the agent gives its conversation (Claude Code's, the one
  `claude --resume` lists) until you rename it; a name you give stays whatever the agent does.
  A fork of an agent you never named stayed "Claude ⑂" for good; it now shows the fork's own
  title with ⑂. History lists a conversation by your name, else Claude Code's title (its
  `/rename` first), else its first request (D208).

## [0.113.1] - 2026-12-16

### Fixed

- Ctrl+Z in an agent's pane no longer leaves the agent stuck as if closed. Claude Code and
  OpenCode suspend themselves on Ctrl+Z and wait for `fg`, but an agent's pane has no shell to
  run it. Now Ctrl+Z is Claude Code's undo there (the last edit of your message taken back);
  another agent gets nothing, and the status line says why. In a shell pane Ctrl+Z works as
  before (D207).

## [0.113.0] - 2026-12-15

### Added

- Ctrl+click a link in a pane to open it in your browser: a link the program marked, or an
  http or https address written there, whole even when an agent broke it over two lines. The
  terminal's own Ctrl+click never saw the click while i-mux had the mouse. Other kinds of
  links never open; the status line says what opens, or that there is no link (D206).

## [0.112.0] - 2026-12-15

### Added

- Sort the sidebar with the mouse: press an agent and drag it up or down to move it among its
  project's agents, or drag a project (in PROJECTS, or its row in AGENTS) to move it, with its
  agents, among the projects. The list moves as you drag; the order is set when you let go and
  stays after i-mux restarts. A press that stays on its row is a click, as before (D205).

### Fixed

- Terminals brought back with a project open in the folder they were in, and a pane running a
  program you started no longer comes back as a terminal: the snapshot never asked the engine for
  either, since terminals came back (T179.1).

## [0.111.1] - 2026-12-15

### Changed

- Browse 0.4.0 (`imux plugin update browse`): Browse runs [Termium](https://github.com/codr1/termium),
  which sends the whole page to the terminal as one sharp picture (sixel), Chromium as on the
  desktop, with tabs, the mouse and Vimium's keys; it offers to install Termium the first time it
  opens (Linux x86-64, WSL included, and macOS; native Windows points to WSL). Your agent drives
  it as before, on the tab Termium shows. Browse's own drawing of pages is gone (T177.1, T177.2).

### Fixed

- i-mux no longer freezes with pictures on screen (Browse on Google, the whole width of the
  window): a frame of more than 1 MiB of pictures stopped the engine's output to that window for
  good, so it kept its last screen and took no keys until it was closed. The engine now sends
  such a frame in pieces; a terminal too slow for the pictures is drawn less often instead of
  being cut off, and a window the engine does let go is always told why (T178.1).
- Browse 0.4.1: Termium starts a second sooner in i-mux, which tells it the terminal shows sixel.
- Browse 0.3.4 (`imux plugin update browse`): a picture's image takes the cells its edges cross
  where no text is drawn, so icons are sharp to their edges instead of ringed with half blocks;
  up to 12 pictures a page; it draws everything again when its pane is shown again (T176.4).
- Browse 0.3.5: icons a page draws with CSS (Google's banana chip, Wikipedia's icons) are pictures,
  one that loads late is taken again, and an invisible checkbox no longer hides what is under it
  (T176.5).

## [0.111.0] - 2026-12-14

### Added

- A plugin's rail icon can be a Nerd Font glyph in the nerd icon theme (`rail_nerd = "\ueb01"`),
  drawn in the colours of the rail's own icons; `rail` stays the emoji theme's (D203). Browse 0.3.3
  uses the codicon globe, instead of a blue 🌐 among one-colour icons.

### Fixed

- Browse (0.3.1) no longer draws a page in pieces with sixel pictures: it cuts them from one
  screenshot of the whole view, since a screenshot of a part made Chrome show that part zoomed,
  and the page was drawn from it (D200, M176).

## [0.110.0] - 2026-12-14

### Added

- **Agents find Browse on their own.** A plugin's commands for agents (`in = "here"`) are tools
  of i-mux's MCP server: an agent sees `browse_agent` among its tools and can open a browser
  beside itself, read pages, click and type, while you watch (D202).

## [0.109.0] - 2026-12-14

### Added

- **Browse's pictures as pictures.** The engine keeps a program's sixel images and draws them in
  a terminal that shows sixel (Windows Terminal, WezTerm, foot, iTerm2), as tmux built with sixel
  does; Browse 0.2.3 draws a page's pictures with them. A terminal without sixel gets half-block
  pictures. On WSL in Windows Terminal, which does not say its cell size, the engine asks it as
  you attach. Not on native Windows, whose console drops sixel (i-mux-core C12.19, C12.20).

## [0.108.0] - 2026-12-14

### Added

- A plugin command can put its icon on the left panel's rail (`rail = "🌐"` in its manifest): a
  click runs it, as **Plugins…** does (D201).

### Changed

- A plugin's details say first how to use it, in plain words ("Press Ctrl+B, then u: Open a
  page, in a new tab"; **Plugins…**; what your agent runs; what runs by itself). Where it comes
  from and what it runs follow under **Details**, dimmed (D201).
- A plugin found in **DISCOVER** that is installed says "Installed, up to date" with **Close**,
  or offers **Update** when a newer commit is out, instead of **Install** (D201).

### Fixed

- Control characters in a plugin's manifest are no longer drawn in its details.

## [0.107.0] - 2026-12-14

### Added

- **Your agent drives Browse.** Browse 0.2.0 (in
  [imux-plugins](https://github.com/hamzayogurtcuoglu/imux-plugins/tree/main/browse)): an agent
  opens pages, reads them with each link, button and field numbered, clicks, fills in forms,
  presses keys and takes screenshots (`imux plugin run browse agent -- help`), each step shown
  in the browser as it happens. Pages read better: pictures are boxes that say what they show
  (pictures as pictures once sixel is in, Alt+P half blocks), text under a dialog or a sticky bar
  is no longer drawn over it, and the browser opens in a tab on prefix `u`.
- **A plugin command an agent can run:** `in = "here"` runs a command in the terminal that runs
  `imux plugin run <id> <command> [-- args…]`, with those arguments, its output and its exit
  status. An agent uses a plugin from its shell this way (Browse's `agent` command).

## [0.106.0] - 2026-12-13

### Added

- **Two new plugins in [imux-plugins](https://github.com/hamzayogurtcuoglu/imux-plugins).**
  **Browse**: a real browser (Chrome, headless) in a pane, its text as text, with tabs, find and
  the console; point at an element and send it, the page's errors or a screenshot to an agent.
  **Telegram**: your agents in a Telegram group, a topic each, their replies, questions and
  limits there and your answers typed back; the questions' choices are buttons.
- **`imux keys <pane> <key>...`** presses keys in an agent as typed: `1`–`9`, `y`, `n`, `a`,
  `Enter` and `Escape`, eight at most, with no `[from user]` and no Enter of its own. For you
  and plugins, to answer an agent's numbered question (the Telegram plugin's buttons); an agent
  cannot use it.

## [0.105.0] - 2026-12-13

### Added

- **Plugin collections.** A repository with several plugins, a folder each and the topics
  `imux-plugin` and `imux-plugin-collection`, shows each of them on its own row in the Plugins
  view, installed from its folder. i-mux's own are one:
  [imux-plugins](https://github.com/hamzayogurtcuoglu/imux-plugins), with **Notify** (a push
  notification on your phone through ntfy when an agent needs you, finishes or hits its limit)
  and **Reviewr**.
- **`imux peer ping <name>`** measures the way to a linked computer and back: the first answer,
  which includes connecting, then the fastest, median and slowest of the others (10 by default,
  `-n` for more).

### Changed

- **Reviewr moved** to `hamzayogurtcuoglu/imux-plugins/reviewr`. Installed from its old address
  (`hamzayogurtcuoglu/i-mux/plugins/reviewr`), it no longer updates: `imux plugin remove
  reviewr`, then `imux plugin install hamzayogurtcuoglu/imux-plugins/reviewr`.
- **The left panel's rail is two columns wider**, so its icons and labels sit in the middle:
  "Plugins" and "Settings" no longer touch an edge. The panel's default width is 45 (was 43), so
  the views keep their room; a width you set or dragged stays as it is.
- **A linked computer's project answers sooner.** What you type into it no longer waits for each
  key's answer before the next goes: several are on their way at once, and the other computer
  types them in order (one lost on the way is sent again). Its screen comes back compressed, a
  fraction of its size, which counts on a slow network. The other computer no longer lists every
  project (and, every 30 s, runs git for each) at every key you type, and sends its screen
  before it looks at its panel's width. The typing and the compression need this version on both
  computers (with an older one on either side they work as before); the rest needs it only on the
  computer you reach.

### Fixed

- **A linked computer's window no longer writes over its side panel.** While an agent there wrote
  or you scrolled, its lines could start at the window's left edge, over the other computer's
  panel: the tab's terminal turned each line feed into a new line. Needs this version on the
  computer you look from.

## [0.104.0] - 2026-12-13

### Added

- **Plugins.** A plugin adds commands to i-mux, and can act when an agent finishes, asks you
  something, hits its limit, or a project opens. It is a folder with an `imux-plugin.toml` and
  any program, kept in its author's GitHub repository, and it works through the `imux` command
  line, so any language will do. Its commands are in the pane menu's **Plugins…** and on their
  keys after the prefix, and run in a popup, a pane, a tab or the background. `imux plugin
  install owner/repo` shows what a plugin runs before it asks; `list`, `update`, `link` (while
  writing one), `disable`, `enable` and `remove` do the rest. A plugin runs as you, unreviewed
  and not fenced in. How to write one: [docs/PLUGINS.md](docs/PLUGINS.md).
- **The Plugins view.** 📦 on the left panel's rail finds plugins on GitHub (the topic
  `imux-plugin`, the most stars first), shows one's details with **Install**, installs one from a
  link, and manages those installed: Details…, Disable / Enable, Update…, Remove….
- **`imux notify`, `imux choose` and `imux edit`**, for plugins and your own scripts: a message
  on the status line (and the system's notification, when notifications are on), a Quick Pick of
  the lines on standard input that prints the one chosen, and a file opened where files open.
- **Reviewr**, the first plugin, reviews an agent's changes like a pull request: prefix R writes
  them to a review in the editor, you write comments on lines that start with `>`, and **Send
  review** sends them to the agent, each with its file and line. Install it with
  `imux plugin install hamzayogurtcuoglu/i-mux/plugins/reviewr`.
- **An environment from your phone.** **🔑 Environment** in an agent's or a terminal's **⋯** on
  the phone gives it one of your computer's environments, or removes its own, as the Env view
  does: an agent asks first, then restarts with it and continues its conversation. An agent's row
  on the phone says the environment it runs with. Only the names reach the phone: the values
  never leave your computer, and a guest or a phone that only watches gets none of it.

### Fixed

- **The phone says "Done" after an action again.** Renaming, closing or switching an agent from
  the phone, and a git action with no output, ended with "Also when an agent finishes" (a
  notification setting's name) instead of "Done".

## [0.103.1] - 2026-12-12

### Fixed

- **The phone's QR code shows in a smaller window.** In a terminal under about 38 rows, the
  Connect a device dialog had no room for a relay's code and showed only the link. It now draws
  the code a third smaller when the usual one does not fit (18 rows instead of 27), so it shows
  in windows down to about 29 rows; the link stays under it.
- **On Windows, turning the relay off no longer fails with "being used by another process".**
  When the Remote server read the relay's settings at that moment, turning the relay off failed,
  and the relay's old state could stay behind. i-mux now waits a moment and tries again, as it
  already did when it replaces a file.

## [0.103.0] - 2026-12-11

### Changed

- **An editor names its file once.** The file's name showed three times, one under the other:
  on the pane's border, on the editor's tab and in a path row. The tab names the file; the
  border now says where it is, as VS Code's breadcrumbs do (`i-mux › internal › editview`,
  `~ › .imux › env` outside the project, cut from the left when the pane is narrow), and the
  path row is gone, so the text starts a row higher. The border's label is still the pane's
  handle: drag it to move the pane, right-click it for its menu. An editor in a popup keeps a
  path row, with the folders only.
- **A click in the left panel leaves the focus where it was.** A left, right or middle click on
  the panel no longer takes the keyboard and the blue frame from the pane you were in, so you
  can see which agent a click applies to. The panel takes the keyboard only to be typed in (its
  search box, the commit box); Esc gives it back. The Env view now names the pane it applies to
  (`Applies to: ✻ claude`) and marks the environment it runs with `● in use`.
- **The projects keep their order.** Moving to another project no longer takes it, and its
  agents, to the top of the panel: projects stay listed by name, and keep their colors.

## [0.102.0] - 2026-12-10

### Added

- **Alt and the wheel scroll the editor sideways.** Windows Terminal, the Windows console and
  VS Code's terminal never pass a wheel turned with Shift on to a program, so Shift and the wheel
  could not scroll the editor sideways there. Alt and the wheel do now, as Shift and the wheel do
  in the terminals that pass it on.

### Fixed

- **The panel's lists scroll without lag.** On WSL, scrolling Files (or any list of the panel)
  went on after the wheel had stopped: every notch looked for the agents' programs in every
  folder on PATH, Windows' folders too. A notch now only draws, and it scrolls 5 rows instead
  of 3.
- **A slow config no longer stops i-mux starting.** On a busy machine, or with a slow line in
  `~/.imux/engine.local.conf`, the first project could fail to start (`engine: signal: killed`).
  The engine now opens its socket first, as tmux does, and i-mux waits up to 30 s for its config.

## [0.101.2] - 2026-12-10

### Fixed

- **The engine keeps up under heavy output.** Once it had fallen behind, on a slow machine with a
  lot of output, it went on drawing for clients that had already left until their removal got
  through, and on the slowest machines it never caught up. A client is now dropped the moment its
  connection ends.
- **An agent's finished work stays marked until you look.** After a client left at a bad moment
  the engine could count a session's clients one too few: the sidebar then took an agent's
  "✓ N" as seen and cleared it while nobody looked, and `imux ls` could show a session in use as
  detached.

### Changed

- **Each pane takes less memory.** A pane with a full 50,000-line history now takes 28.7 MiB
  instead of 31.2 MiB.

## [0.101.1] - 2026-12-09

### Fixed

- **A program's output can no longer stop the engine.** One escape sequence (`ESC[b`, repeat the
  last character) with the cursor past the right edge, where a pane made narrower can leave it,
  ended the engine's server, and every pane of every project with it. It now writes nothing
  there, as tmux does. Every version since mid-November had it.
- **A tab clicked right after another is switched to.** Clicking one tab and then another within
  300 ms switched to the first only. A double click on a tab still switches to it once, whatever
  the switch moved under the pointer.
- **Input a program does not read no longer grows the engine without limit.** At most 64 MiB of it
  waits; a paste beyond that is dropped, and the status line says so.
- **On Windows, a file i-mux updates is no longer lost when another program reads it at that
  moment.** The Remote relay's state, for one, could stay "connecting" after the relay refused it.

### Changed

- **The Remote server rests while nothing changes.** It no longer looks four times a second for a
  phone or a linked computer that has nothing new: it wakes for a request, a change or a look that
  is due, and sends the same things at the same moments. With a linked computer connected it used
  1.1 ms of CPU a second, now 0.4 (measured on Linux). Removing a device, or making it read only,
  reaches its open screens at once, from another terminal too.

## [0.101.0] - 2026-12-07

### Changed

- **A linked computer's project looks like every tab.** Its side panel now reaches the top of the
  screen and your tabs sit beside it, as in every tab of i-mux, so going back is a click on your
  own tab. Before, your tabs started at the screen's left edge, a "── imux ──" line came under them
  and the other computer's own tab bar and Exit under that. When the other computer shows a
  question there (a new name for an agent), its row comes to the front until you answer. The
  other computer needs this version too for its panel's exact width; an older one gets yours.
  Restart i-mux once after updating: the engine server that is already running draws the old
  look.

## [0.100.6] - 2026-12-06

### Fixed

- **The engine no longer freezes when a pane's program stops reading its input.** Keys, pastes
  and terminal replies were written to the program from the engine's main loop, and a program
  that was busy, or itself waiting for the engine (as the sidebar does), could hold that write,
  and with it every command after it: on Windows a `kill-pane` never answered. Each pane's input
  is now written by its own goroutine, in order, as tmux does; on every system.

## [0.100.5] - 2026-12-06

### Fixed

- **Background processes no longer act for the pane that started them.** The Remote server, the
  limit watcher, the web server and scheduled jobs kept the environment of wherever they were
  started: turned on from an agent's pane, the Remote server ran a here agent's `remote_run`
  commands with that pane's id and that agent's session variables. They now start without them.
- **`remote_run`'s timeout stops everything the command started**, not just its shell: a test
  runner or build it launched no longer keeps running on the other computer.
- **An update no longer cuts a running remote command.** The Remote server restarts onto a new
  binary once no `remote_run` command runs (at the latest after the longest one could take), and
  starting i-mux with that binary leaves it to do so.
- **Removing a linked computer stops your agents working on its projects from here** and clears
  what i-mux wrote in their folders (your own files there stay). The confirmation says so.
- **Linked computers' changes are saved one at a time**: two at once (linking, disconnecting,
  removing) no longer undo each other, and a removed computer's state no longer comes back.
- **A `state.json` that cannot be read is kept as `state.json.broken`** before it is replaced,
  so pins, names and recent folders in it can still be recovered.

### Changed

- **`imux peer` and `imux machine` alone list** their computers, as `imux remote` alone shows
  its state, instead of printing their usage as an error.

## [0.100.4] - 2026-12-06

### Changed

- **The phone server is now the Remote server.** It serves phones, your other computers and the
  remote tools, so its background process is `imux __remote-serve` (was `__phone-serve`, still
  accepted) and its messages say "Remote server". Pairings are kept: nothing to pair again.

## [0.100.3] - 2026-12-06

### Fixed

- **A linked computer's agent shows its cursor.** Its screen in a tab here had no cursor in the
  prompt, so it was not clear where typing goes; the cursor is now where it is on the other
  computer, as in your own agents' panes.

## [0.100.2] - 2026-12-06

### Fixed

- **Closing the last tab no longer closes the project.** Its agents stop and the project stays
  open with **No agents**, as when its last agent is closed; the project's own Close closes it.
- **A "here" agent is listed once.** With this computer linked to itself, a here agent showed both
  under your projects and under the linked computer, where a click opened a second left panel. A
  here agent's folder (under `~/.imux/remote/`) works on another computer's project, so it is no
  longer offered to linked computers as a project of this one.

## [0.100.1] - 2026-12-06

### Added

- **A + on a linked computer's project** opens New agent… (there, or here on its files), no
  right-click needed. It shows when you are allowed to act there.

### Fixed

- **A "here" agent's tools failed with "the other computer answered 400" after an update.** The
  phone server kept running the version it was started with until imux was started again in a
  terminal, and that version did not know the remote tools. It now restarts by itself with a new
  binary, as the background watcher does; phones and linked computers reconnect. A remote tool
  refused by an older i-mux now says so, and a missing file or folder is said in the other
  computer's words instead of "not connected to its relay".

## [0.100.0] - 2026-12-06

### Added

- **A new agent for a linked computer's project, there or here.** Right-click its project →
  **New agent…** asks where it runs: **There**, one of the CLIs installed on that computer, with
  its account; or **Here, on its files**, one of your CLIs, with your account, working on that
  computer's project. A "here" agent opens as a project of its own, "<project>@<computer>", in an
  empty folder under `~/.imux/remote/`, and reaches the project through i-mux's tools:
  `remote_list`, `remote_read`, `remote_write` and `remote_run` (commands, tests and git run on
  that computer, in the project's folder). i-mux adds its own MCP server to the CLI first when it
  is not there; no sign-in leaves your computer. A guest's or read-only pairing gets neither.
  `imux peer agent <computer> <session> <cli> --there|--here`.

## [0.99.1] - 2026-12-06

### Fixed

- **A computer linked to itself no longer opens a tab that shows itself.** Opening one of its
  agents attached to the very project the click was made in, so the tab showed itself, nested,
  and the left panel was gone. This computer, linked to itself, now opens an agent's or a
  terminal's screen beside the left panel; other computers open their projects whole as before.

## [0.99.0] - 2026-12-06

### Added

- **A linked computer's project opens whole.** Click its project in Agents and the tab shows the
  other computer's own window for it, drawn by its engine: every pane and its layout, its left
  panel with Agents, Files, Git, History and Continue in, its menus and the mouse. Clicking one
  of its agents or terminals opens the project with it selected; right-click → **Only this
  agent's screen** keeps the single screen. A guest's pairing, or a computer on an older i-mux,
  gets the single screen as before; a read-only pairing sees the window and cannot type. Only
  the screen's own sequences come through from it: no title, clipboard, links or window
  operations reach your terminal.

## [0.98.1] - 2026-12-06

### Fixed

- **A linked computer's tab is no terminal.** With a computer linked to itself, the tab that
  shows one of its agents was listed among its terminals ("imux"), and opening it opened another
  tab, and so on; it also showed in AGENTS as "Terminal". Views of other computers are now left
  out of both.
- **On Windows, a connected phone or linked i-mux no longer drops for nothing.** A moment when
  the devices file could not be read, while the server updated it, ended the stream as if the
  device had been removed.

### Changed

- The binary's size budget is 24 MiB, and `make size` measures the Linux binary on every system.

## [0.98.0] - 2026-12-05

### Added

- **Linked computers in the Agents view.** A computer linked with its i-mux's link has a section
  of its own under your projects: its name with its state, its projects, their agents and, when
  it was paired as one of its owner's devices, their terminals. Click one to open it in a tab;
  several can be open at once. Right-click an agent or a terminal to close it there, or a project
  for a new terminal there, when its owner allows control.

### Changed

- **Remote only manages linked computers.** OTHER COMPUTERS lists each as one row whose menu
  connects, disconnects or removes it; removing it takes it out of Agents too.

### Fixed

- **A removed device sees nothing more.** A browser or a linked i-mux removed while it was
  connected could no longer send anything, but its open stream still showed the screens; it now
  ends at once.
- **A linked computer's tab keeps the left panel.**

## [0.97.1] - 2026-12-05

### Fixed

- **A copied link stays valid after its dialog closes.** Closing Connect a device dropped its
  code, so a link copied and sent on, or pasted into this computer's own With a link…, was
  refused. Once Copy link took it, it now stays valid for its two minutes, once. A link that is no
  longer valid says why instead of "refused".
- **The phone server follows an update.** A server started before an update kept running the old
  code; i-mux now restarts it from the new binary when it starts. Phones reconnect by themselves.
- **A device removed while it is connected stays removed.** The server's record of when a device
  was last seen could write it back over the removal.

## [0.97.0] - 2026-12-05

### Added

- **Link someone else's i-mux with a link.** On their computer, Remote → Connect a device →
  **Someone else**, then Copy link; on yours, Remote → OTHER COMPUTERS → **+** → **With a link
  from its i-mux…** (or `imux peer add <link>`). Their computer is listed with 🔗, its projects and
  agents with their states, and its agents' questions and finished work are notified. Click an
  agent to open it in a tab: its screen, live, and what you type goes to it once you are allowed
  (Ctrl+Q closes the tab). Right-click for Disconnect (Connect follows it again without a new
  link) or Remove. Only colors come through from its screen: nothing else it sends reaches your
  terminal.
- **A code for someone else.** The Connect dialog asks who the code is for. Someone else sees
  your agents only — no terminals, files or git — and watches until you allow control; they show
  as "guest" in your devices.

### Changed

- A device made read only, or allowed control, while it is connected learns it at once, on the
  phone too.

## [0.96.2] - 2026-12-05

### Changed

- **Remote labels its parts.** Under THIS COMPUTER, **CONNECTION** says what reaches this
  computer (a relay and its host, Tailscale's https, or this network) with its state on the
  right, colored, or that access is off; **DEVICES** lists the paired devices with their count,
  or says none is connected.

## [0.96.1] - 2026-12-04

### Fixed

- **The QR code shows in the Connect dialog.** Through a relay the code was too tall for the
  popup, so only its link showed. It is smaller now (made for a screen, with a thinner white
  border), drawn first with the link under it, and the dialog makes room for it on a short
  window.
- **Remote says one thing per row.** The line under THIS COMPUTER only says how devices reach
  it (a click on it opened the same page as the settings); the title's **+** connects a device;
  Connection settings is now **Access settings**, so it is not read as connecting a device.

## [0.96.0] - 2026-12-04

### Added

- **Open i-mux on another computer too, not only on a phone.** The Connect dialog shows the QR
  code and its link; **Copy link** puts it on the clipboard, and opening it in any browser pairs
  that computer as a phone would (once, within two minutes). On a window at least 900 px wide
  the agents are listed on the left with the agent's screen beside them; click the screen and
  type straight into the pane (Enter, Backspace, Tab, Esc, the arrows, Home/End, Page Up/Down,
  Ctrl with a letter), Esc twice to stop.

### Changed

- **Phone is now Remote, and the rail's other Remote is part of it.** Remote (above Limits)
  opens a view: THIS COMPUTER, with an On / Off switch, how devices reach it and the paired
  devices (each with Read only and Remove), and OTHER COMPUTERS, your machines over SSH as
  before. `imux remote` takes every `imux phone` command, which still works; paired devices keep
  working.
- **A real Connect dialog instead of a list of letters.** It has a Connect page (the code, the
  link, how it goes and the time left; it says when a device connected and closes) and a
  Connection page (access on or off, a relay, Tailscale's HTTPS, the devices), all with buttons,
  the mouse and the keyboard, in the theme's colors.

## [0.95.0] - 2026-12-04

### Added

- **Two editors merge back into one**, as in VS Code: drag a file's tab onto the other editor's
  tabs and it joins them where you let go, unsaved changes and all; the editor it left closes
  with its last file. Before, the drop made a third editor above the other one.
- **The tab bar takes drops.** Drop a file's tab, a file of Files or a row of OPEN FILES on a tab
  to open it in that tab, or on the bar past the tabs to open it in a new tab of its own. Drag an
  agent, a terminal or an editor by its label onto the bar past the tabs and it gets a tab of
  its own, with its sidebar. Restart i-mux once after updating: the engine server that is
  already running does not know these drops.
- **Fork a conversation.** Right-click an agent in the left panel (or open the pane menu, or a
  conversation in History) and choose **⑂ Fork…**: i-mux asks where to open it (right, left,
  down, up or a new tab) and starts the same CLI there on a copy of the conversation, with its
  whole history; the original keeps going in its own pane. Claude Code and Codex fork it
  themselves, Copilot with its own `/fork`; OpenCode and Antigravity have no fork of their own,
  so theirs starts with i-mux's summary of the conversation (**⑂ Fork (summary)…**). The fork
  is named after its source (`backend ⑂`) and starts in the same folder and environment, and
  History marks forks with ⑂. Also `imux fork --place right|left|down|up|tab`; `fork_args` and
  `fork_command` under `[agents.<name>]` set how each CLI forks.

### Changed

- **The editor is named after its file:** its border and its tab in the tab bar show the file's
  name (`main.go`) instead of "Editor".

## [0.94.0] - 2026-12-04

### Added

- **Terminals come back with their project.** Quitting i-mux and choosing Restore last session
  now brings back the terminals that were open too, not only the agents and editors: each one is
  a new shell in the folder it was in, in its tab and place, with its name. What ran in it (a dev
  server, ssh) is not started again.
- **Vim is one of the editors** in Settings → Editor (`imux editor use vim`), beside micro, nano
  and Neovim.

### Changed

- **i-mux's own editor is shown first, as the default**, in Settings → Editor. A config written
  before i-mux had its own editor said above `editor` that an empty value means micro; that
  comment now says what it means: i-mux's editor.

### Fixed

- **Two agents of one project no longer end up with the same name.** A name already used in the
  project becomes the next free one (`backend 2`), whether it comes from a rename, History, the
  phone or a restore. Two agents of the same CLI in the same folder could take each other's
  conversation, and with it each other's name, in the sidebar and in History; a conversation is
  now named only when i-mux knows which agent it belongs to.

## [0.93.0] - 2026-12-03

### Changed

- **The left panel goes up to the top, beside the tabs**, as VS Code's side bar beside its editor
  tabs: its first row is the screen's first row, with no blank row or "i-mux" line above it, and
  the tabs stay past it, above the agents. Restart i-mux once after updating: the engine server
  that is already running draws the old layout.

## [0.92.0] - 2026-12-03

### Changed

- **Claude Code starts in its fullscreen renderer in i-mux**, so text you select in it with the
  mouse is copied as soon as you let go, and the wheel scrolls its conversation. Claude picked
  its classic renderer for some users, which left the mouse to i-mux: a click there jumped the
  pane to the bottom instead of copying. A renderer you chose yourself (Claude's `/tui`,
  `CLAUDE_CODE_NO_FLICKER`, `CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN`) is kept, your settings files
  are not changed, and `[workspace] claude_fullscreen = false` turns it off. A Claude already
  running changes when it restarts.

## [0.91.1] - 2026-12-03

### Fixed

- **The tabs are back beside the left panel**, above the agents, as before v0.91 (which had moved
  them over the panel). They keep scrolling with the wheel and ‹ ›, and + and ⏻ Exit stay in
  sight.

## [0.91.0] - 2026-12-03

### Added

- **The tab bar scrolls, as VS Code's tabs.** With more tabs than fit, only the tabs are cut:
  **+** and **⏻ Exit** always stay in sight and work, and **‹** or **›** at the strip's ends shows
  where tabs are hidden. The mouse wheel over the tab bar scrolls it a tab at a time (it no
  longer switches tabs there), a click on ‹ or › scrolls a page, a click on a tab switches to it
  without moving the strip (a tab cut at an end comes whole into sight), and a tab you switch to
  by keys comes into sight.
- **The Agents view scrolls.** When PROJECTS, AGENTS and OPEN FILES do not fit the panel, they
  scroll under a scroll bar (the wheel, the keys, a click on the bar) instead of losing their
  last rows; "Continue this chat in" and the toolbar stay at the bottom.

### Changed

- **The tabs start at the window's left edge**, over the sidebar too: the blank above the
  sidebar is gone, so more tabs fit.

### Fixed

- A click on a tab near its end could ask to close it: the tab bar's buttons now act only when
  the button is released where it was pressed.

## [0.90.0] - 2026-12-03

### Added

- **OPEN FILES in the sidebar, as VS Code's Open Editors.** Under AGENTS, every file open in the
  project's editors, in every tab: its name and folder, ● while it has unsaved changes, the one
  on screen highlighted, a preview in italics, a group per editor when there are two. Click a
  file to bring it up in its editor, × (where the pointer is) or Delete to close it (with
  changes, the editor comes up and asks first), double-click to keep a preview; right-click for
  Close, Close Others, Close Saved, Close All, Copy Path, Copy Relative Path and Reveal in Files.
  The title's buttons save and close every file.
- **Files in a tab of their own.** Settings → Editor → **Open files in their own tab**
  (`editor_open = "tab"`): one "📝 Editor" tab per project, the editor at full width beside the
  sidebar. Every file you open goes there and that tab comes up; the tab comes back after a
  restart. **Beside the agent** stays the default.
- **Drag files where you want them, as in VS Code.** Drag a tab along the editor's strip to
  reorder it (Ctrl+Shift+PgUp / PgDn too). Drag it off the strip and drop it on an agent to give
  it the file (its path is typed in, nothing is sent until you press Enter), on another editor to
  move it there, or on a side of any pane, the editor's own included, to open a second editor
  there; unsaved changes move with it. A colored zone shows where it will go. Files and OPEN
  FILES rows drag the same way. Needs the engine that comes with this release.
- Two editors side by side each keep their tabs, and both come back after a restart in their
  places.

### Changed

- A file of Files or OPEN FILES opens when the mouse button comes up, so a drag carries it
  instead of opening it.
- An agent started from the Editor tab (+, an agent's key, History) opens beside the editor, never
  in its place.

## [0.89.0] - 2026-12-02

### Added

- **Move a pane with the mouse, as in VS Code.** Drag a pane by its label (its title on the top
  border): a colored zone shows where it goes. Drop it on another pane's side and it goes there,
  on its middle and the two swap, on a tab and it moves into that tab (a tab left empty closes).
  `Esc` cancels. Needs the engine that comes with this release.

## [0.88.0] - 2026-12-02

### Added

- **Search in the side panel, like VS Code's.** The rail's 🔍 shows a Search view in the panel,
  beside the editor, instead of a popup over the panes. Type in its box and the project is
  searched as you type, several files at a time. **Aa** matches case, **ab** whole words and
  **.\*** a regular expression (Alt+C, Alt+W, Alt+R). **⋯** adds files to include and to
  exclude, with VS Code's patterns (`*.go`, `src`, `./docs`). Results are grouped by file with
  its icon and count; a file with many matches starts folded. Click a match, or ↓ and Enter, to
  open the file in the editor at that place with the match selected.
- **Replace in files.** **›** opens the replace box and each match shows what it becomes. ↪
  replaces one match, ⇉ on a file its matches, and ⇉ beside the box all of them after asking;
  `$1` works with a regular expression, and × hides a result. Each file is checked as it is now
  (a line that changed since the search is left alone) and written as the editor saves it, its
  line ends and encoding kept.

### Changed

- **Find in Folder…** in Files opens the Search view on that folder instead of a popup.
- The search keeps its query when the sidebar restarts, for example after an update.

### Removed

- The search popup (`imux __search`).

## [0.87.0] - 2026-12-02

### Added

- **i-mux's own editor, beside the agent, with tabs.** A click on a file in Files opens it in a
  pane between the panel and the agent, as VS Code opens a file between its explorer and its
  chat, instead of a popup that covered the panel. A click opens a preview tab that the next
  click replaces; typing in it or a double click keeps it. VS Code's keys and mouse, your
  system's clipboard both ways, Find (Ctrl+F) and Go to Line (Ctrl+G); BOM and CRLF stay as the
  file has them. When an agent changes a file you have open it shows at once, and saving over
  an agent's change asks first; edits left unsaved when the pane goes come back next time.
  Search results, Go to File (Ctrl+P), New File and merge conflicts open there too.
- **Colors for code**, VS Code's dark colors on the i-mux theme (your theme's otherwise): Go,
  Python, JavaScript and TypeScript, Rust, C and C++, Java, C#, shell, YAML, JSON, Markdown, HTML,
  CSS, SQL and some twenty more.
- **More of VS Code's editing:** Replace (Ctrl+R; `$1` with a regular expression), Toggle Line
  Comment (Ctrl+/), moving, copying and deleting lines (Alt+↑ ↓, Shift+Alt+↑ ↓, Ctrl+Shift+K),
  brackets and quotes closed as you type, word wrap (Alt+Z), right-click menus on the tabs and
  the text, and the lines that differ from what git has staged marked in the gutter.
- **The editor comes back with its tabs** when i-mux restores a project, each file on the line
  it was.
- **Limits shows Claude's spend limit and your own status line's budget.** Behind a Claude
  gateway the spend limit is drawn with its dollars; with an API key or a gateway of your own,
  which give no plan windows, the panel shows the budget line of your Claude status line.

### Changed

- **Files open in i-mux's editor unless you chose another.** Settings → Editor still offers
  micro, nano, Neovim and Neovim + Copilot, which open in a popup as before; the first file
  no longer offers to download micro.

### Fixed

- **Limits no longer shows readings that ended.** A Claude window whose reset has passed is not
  drawn at 0 %; Copilot's plan reading is the newest one, and once its reset date has passed
  it is named with its date instead of drawn (newer Copilot versions no longer write it;
  `/usage` in Copilot shows it). "This month" counts only this month's AI credits and premium
  requests.
- **Copilot's rate-limit messages are recognized:** its session, weekly and model limits mark
  the agent limited, and "You've used over N% of your usage limit" is a warning.

## [0.86.2] - 2026-12-02

### Fixed

- **The computer switcher at the top of the phone's list looks like a title again.** With
  several computers paired, 0.86.1 drew it as a small switch at the right, with a white knob over
  the computer's name.
- **`imux phone` says where the phone opens i-mux through a relay**: the app on GitHub Pages,
  not the relay's old page, which only says to pair again.

## [0.86.1] - 2026-12-01

### Changed

- **The phone's settings are switches.** Notifications, finished notifications, the lock and
  Auto-approve show their name with an on/off switch instead of "on — turn off" text.

## [0.86.0] - 2026-12-01

### Added

- **The phone is told when an agent finishes.** An agent that worked at least 30 seconds and
  stopped sends a notification; the app's menu turns it off.
- **Allow or Deny from the notification.** When an agent asks permission, its notification has
  Allow and Deny buttons; the answer goes only if the same question is still on the screen.
  Android and desktop browsers show the buttons; on an iPhone a tap opens the agent as before.

## [0.85.0] - 2026-12-01

### Security

- **The phone's app comes from GitHub Pages; a relay carries only the encrypted messages.**
  Through a relay the QR code now opens i-mux's app at `hamzayogurtcuoglu.github.io/i-mux`,
  published with each release, and i-mux serves no page through the relay. Before, the relay
  handed the phone its app, and every computer on a relay shared one origin: whoever had a
  relay's link could have the phone open a page of theirs there, which used its keys, and a
  relay's server could change the app (D136). Phones paired through a relay pair again once
  (their old page says so); then forget their old entries (`f` in the Phone popup).

### Fixed

- **A photo from the phone goes through a relay.** The relay refused any request over 64 KiB,
  so 📎 failed whenever the phone reached the computer through a relay (D135). Update the relay
  to imux-relay v0.1.2 (run its install line again); behind nginx, the relay's README now sets
  `client_max_body_size 17m`.

## [0.84.2] - 2026-11-30

### Fixed

- **A new agent or terminal from the phone opens in a tab of its own**, behind the one your
  computer shows. It used to split the agent's tab, and the phone, which shows a pane at its
  own size, then showed that agent in about ten lines. `imux tab --behind` does the same from
  the command line.

## [0.84.1] - 2026-11-30

### Fixed

- **Auto-approve answers under a long change.** OpenCode draws what it asks about — a command,
  a code patch — between its "Permission required" header and its buttons, and the header was
  looked for only among the 12 non-blank lines above them: a long command or a big diff hid it,
  and a prompt the owner could see on his screen was left to him with nothing said. Up to 50
  lines are read now, and the buttons are looked for among the last 6.
- **A prompt Auto-approve leaves says why in the watcher's log.** One line per screen, once it
  holds still (an agent still writing about permissions writes none), naming the pane, the
  agent and the words: the choices do not end the screen, none of them holds one
  of the words, or OpenCode's colors show another button. Nothing of a screen is written to the
  log, as before; the next stuck prompt — a link prompt, code, a long text — names its reason
  there, so it can be fixed where it hurts.

## [0.84.0] - 2026-11-30

### Added

- **Turn phone access off from the phone.** ⏻ at the top of the phone's list turns this
  computer's phone access off, as `imux phone off` does, after asking: handy at night or when
  you leave. Only the computer turns it on again (Phone → o, or `imux phone on`).

## [0.83.4] - 2026-11-30

### Fixed

- **Copilot's input box reads on the phone with larger text.** Its top and bottom edges
  (`▄▄▄`, `▀▀▀`) stay one thin line instead of wrapping into rows of blocks, and the `┃` at
  the right edge of its lines no longer drops onto a row of its own.

## [0.83.3] - 2026-11-30

### Fixed

- **Turning the relay off and pasting its link again keeps the computer's place on it**, so the
  phone's page for that computer keeps working. Before, it got a new place and the phone's old
  page only said "This computer is not connected to the relay".
- **A computer the phone cannot reach can be removed from its list**: tap it, and the phone says
  it is not connected and offers to remove it (it may only be asleep, so it asks first).

## [0.83.2] - 2026-11-30

### Fixed

- **Switching computers on the phone works across versions again.** After 0.83.1 moved a
  computer's key, a page served by an older i-mux on the same relay no longer listed that
  computer, so the phone could not switch back to it. Older pages list it again, and the list
  says when a computer is off or asleep instead of opening a page that cannot load.
- `imux phone on` names the relay's address where it lists how a phone reaches i-mux.

## [0.83.1] - 2026-11-30

### Security

- **A relay's room is its computer's.** The computer proves a room key of its own each time it
  connects, so another computer that holds the relay's link can no longer take its room and
  serve its phones (needs i-mux-relay with room keys; older relays still work as before).
- **The phone server leaves the LAN when it is not the way in.** While a relay or Tailscale's
  https is set up it listens on this computer only, and moves back to the Wi-Fi when both are
  removed, without a restart.
- **The phone's key cannot be read out.** On an `https://` address the app keeps the device key
  in the browser's WebCrypto, where no page can copy it; a pairing kept before moves there when
  its page opens. Plain `http://` pages work as before.
- **Only a real PDF opens on the phone.** A downloaded file's type is its content's; anything
  but a PDF is saved, never shown as a page.
- **Notifications go only to browsers' push services** (Google's, Mozilla's, Apple's,
  Microsoft's), never to an address on your network, and no redirect is followed.
- **A message seen before a restart cannot be sent again after it.**
- The guide and READMEs say what a relay is trusted with, and to give it a domain of your own.

## [0.83.0] - 2026-11-29

### Added

- **Download a project's file to the phone.** Every file the phone opens (text, a picture, a PDF,
  an archive) has a Download button, and a PDF an Open one; up to 25 MB.

## [0.82.0] - 2026-11-29

### Added

- **Every computer on one phone page.** Computers that use the same relay are listed together on
  the phone: the title is this computer's name with ▾, and a tap switches to another. With more
  than one, notifications say which computer they come from.

## [0.81.0] - 2026-11-29

### Added

- **The phone shows an agent's earlier messages.** Claude Code and other CLIs draw on the
  alternate screen, where no earlier lines are kept, so Earlier lines showed nothing; on an agent
  the button is now Earlier messages, the conversation read from the agent's own session file.
- **The project's files at hand on the phone:** a Files button on each project, and Files, Git and
  Changes in an agent's ⋯ menu.
- **Edit a text file on the phone.** A text file the phone shows whole has an Edit button; Save
  writes it only if it did not change meanwhile (an agent writing it too), else asks whether to
  reload or overwrite. Line endings and the file's permissions are kept.

### Changed

- **The engine is named for what it is.** i-mux runs only on its own engine, i-mux-core, so its
  settings, files and messages now say so: the `[tmux]` section of `config.toml` is
  `[workspace]`, `~/.imux/tmux.local.conf` is `engine.local.conf` and `IMUX_TMUX_*` are
  `IMUX_ENGINE_*`. Nothing to do: the old section is renamed in the file by the next `imux`
  (keys and comments kept), the old local config is renamed, and the old variable names still
  work.

### Fixed

- **Deleting a skill could leave its link for Claude behind**, pointing at nothing, when the Jobs
  view refreshed at that moment.
- **A setting saved under a section header with a comment** (`[workspace]  # mine`) started a
  second section of that name, which broke the config file.
- **The phone's Files and Git showed an empty folder**, and a closed project could be offered
  back as interrupted: the project's folder was read with a target that names no pane.
- **A menu acts on what it is about.** The explorer's, skill, Source Control and git menus and
  the rename, name, machine, worktree and web prompts kept their target in one option shared by
  every menu; another menu, sidebar or terminal meanwhile could change it, so a confirmation could
  act on another file, skill or branch. Each menu and prompt now has its own.
- **A key, button or menu item that fails says so.** Their commands' output went nowhere, so a
  failure looked like nothing happened; now it shows as a message and is kept in
  `~/.imux/logs/ui.log`, and `imux doctor` lists the last ones.

## [0.80.0] - 2026-11-29

### Added

- **Agents ask each other.** An agent asks another live agent a question, or gives it a task, in
  any project and any CLI, and gets the answer back, read from that agent's own conversation (a
  task's ends with `git diff --stat`). Turn on **i-mux agents** in the new 🔌 MCP view and your
  agents get the tools; `imux ask api/codex "…"` and `imux task …` do it from a terminal. A
  request to another project waits for your **Deliver** (`[bus] cross_project`).
- **The MCP view (🔌 on the sidebar):** every CLI's MCP servers in one table, a column per CLI.
  Copy a server to the CLIs without it, remove it from one, or add one to several at once; each
  CLI's own `mcp` command writes its settings. Also `imux mcp ls`, `copy`, `rm`, `add`, `self`.
- Targets of `imux send`, `read` and `wait` can be `<project>/<agent>` or a pane's name, and
  `imux panes` shows each pane's address.
- **Info on an MCP server:** a row's menu in the 🔌 view has **Info**: what the server is, where
  it is on, and the tools it offers, asked of the server itself.
- `imux limits clear [<agent>]` forgets recorded limits.

### Fixed

- **An agent stayed red a day after its limit reset.** A limit message still on the screen after
  its reset time, read again when i-mux restarted, was taken as the next day's limit
  ("resets 1:30pm" seen at 13:30 became tomorrow 13:30). A reset time up to 12 hours ago is now
  over, such a message is ignored, the same limit read again is not asked about twice, and limits
  recorded wrongly before are set right when the watcher starts.
- **Deleting a skill acts on the skill you asked about.** Its confirmation read the skill again
  from the server's options, which another sidebar's menu could change meanwhile; it now names
  the skill itself, and a failure says so instead of doing nothing.

## [0.79.1] - 2026-11-29

### Fixed

- **Text selected in a shell or an SSH session reaches the clipboard** in every terminal. i-mux
  now writes what you copy to the system clipboard itself too, so it pastes in macOS's Terminal,
  which ignores the terminal's clipboard request (OSC 52). Copying out of agents already worked.

## [0.79.0] - 2026-11-29

### Changed

- **The phone app reads well and manages your agents.** An agent's screen is wrapped to the
  phone at a readable size instead of shrunk to fit (a double tap shows the whole screen, and
  back). While an agent asks, only its answers show, with one button for the keys and the message
  box; ↵ and Ctrl+C come first on the key bar. An agent that needs you is listed once, at the top.
- **⋯ on an agent** continues it in another CLI, renames it or closes it, and **+ on a project**
  opens a new agent, from the phone. A phone that only watches cannot.

### Added

- **Notifications on the phone** when an agent needs you, sent by your computer itself through the
  phone's push service and encrypted so only your phone can read them. Turn them on in the app's
  menu (⋯ on the list); they need the app opened from an `https://` address (a relay's, or
  Tailscale's, below), and on an iPhone from the home screen.
- **Lock the phone app with Face ID or a fingerprint.** A locked app shows nothing and does
  nothing until you unlock it; your computer checks the unlock itself. It locks again after 10
  minutes unused.
- **Changes on the phone:** ⋯ → Changes lists what an agent's project changed, and a tap shows
  the file's diff.
- **Send a photo to an agent** with 📎: a screenshot or a picture of an error, kept with your
  pasted images and handed to the agent as one.
- **HTTPS for the phone over Tailscale:** Phone → h (`imux phone https on`) serves i-mux at your
  machine's `https://….ts.net:7643/` inside your tailnet, so a phone on Tailscale gets
  notifications and the lock without a relay. It never touches your own `tailscale serve` setup.
- **Terminals on the phone:** a project's terminals are listed with its agents; open one and type
  commands, or start a new one.
- **Files and git on the phone:** a tap on a project's name opens its menu: browse its files,
  read a file or an image, and see its branch and commits; commit, pull, push and switch branch.
- **Limits and Auto-approve on the phone**, in the app's menu, and **projects with no agent**
  listed with + to start one.

### Fixed

- **An agent opened again on the phone showed an empty screen** until something on it changed
  (an idle agent: never). Opening an agent now always brings its screen.

## [0.78.1] - 2026-11-27

### Fixed

- **Text you select in Copilot reaches your clipboard**, as it does without i-mux. A
  program's copy (OSC 52) now goes on to the terminal's clipboard (`set-clipboard on`, over SSH
  and VS Code tunnels too), and Copilot is started with `COPILOT_MULTIPLEXER=none`, so it copies
  that way instead of through a `tmux` passthrough i-mux's engine drops. Restart a Copilot that
  was already running. `set -s set-clipboard external` in `~/.imux/tmux.local.conf` turns it off.

## [0.78.0] - 2026-11-27

### Added

- **Auto-approve's words are yours.** The answer is the first choice, in the order listed, whose
  text holds one of `approve_words` (default `["yes", "allow"]`, case-insensitive) — so the plain
  yes, choice 1, on every CLI today, and a plan or a trust question too, for their first choice
  says yes. Edit the list in `config.toml` (Settings → **Config file…**); empty restores the
  defaults. Matching is literal, not a regular expression; a matching choice can also approve
  future actions or change an agent's mode.

## [0.77.0] - 2026-11-27

### Added

- **Auto-approve.** Settings → Agents → **Auto-approve** (`on_permission = "approve"`) makes
  i-mux answer the agents' permission prompts itself, from the prompt on the agent's screen:
  Claude Code's and Copilot's `1`, Codex's `y`, Antigravity's `y`, OpenCode's Enter. Once per
  prompt, and only the yes for this once — never "don't ask again" or "Allow always" — so your
  rules and sessions stay untouched; the agent's row shows `✓ N`, what i-mux answered since you
  last looked. Off by default: an agent whose prompts are answered can change and delete files
  and run any command. Prompts an organization's policy makes Copilot ask are answered too — the
  ones `--allow-all` never silenced (Approve all, 0.74.0).

## [0.76.0] - 2026-11-26

### Changed

- **The phone app is easier to use.** Quick prompts above the message box send a saved
  sentence with one tap (+ saves your own, a long press removes one); swipe left or right to
  move to the next agent, and the header says which one of how many; a bar says when the
  connection is down, and a notice when something could not be sent; numbered pairing steps;
  a one-time tip on adding it to the home screen; a double tap fits the screen again.

## [0.75.0] - 2026-11-26

### Changed

- **A better phone app.** It takes your i-mux theme's colors; the list starts with who needs you
  and shows each agent's state with how long it has been in it; when an agent asks something
  ("1. Yes / 2. No"), its choices are big buttons; more keys (⇧Tab, ←, →, ⌫), a message box
  that grows, A− / A+, a button back to the bottom and earlier lines of the pane; a banner and
  a buzz when an agent starts waiting for you. The desktop is never changed by the phone.

## [0.74.1] - 2026-11-26

### Removed

- **Approve all** (from 0.74.0). It did not help where it was wanted: Copilot under an
  organization policy still asks whatever `--allow-all` says. A config that still has
  `auto_approve` loads with no warning. To have an agent approve everything, put its switch in
  `[agents.<id>] args` (for example `args = ["--dangerously-skip-permissions"]` for Claude).

## [0.74.0] - 2026-11-26

### Added

- **Approve all.** Settings → Agents → **Approve all** (or `auto_approve = true`) starts every
  agent i-mux starts with its CLI's own switch for approving everything itself, in its
  interactive pane too: Claude Code and Antigravity `--dangerously-skip-permissions`, Copilot
  `--allow-all`, Codex `--dangerously-bypass-approvals-and-sandbox`, OpenCode `--auto`. Off by
  default; it applies to agents started after it is turned on.

## [0.73.0] - 2026-11-25

### Added

- **i-mux on your phone.** **Phone** on the sidebar (or `imux phone pair`) shows a QR code; scan
  it and your phone lists your agents, shows their screens live and answers them (1, 2, 3, Enter,
  Esc, arrows, Ctrl+C, a message). At home on the same Wi-Fi, anywhere with Tailscale. Every
  message is encrypted with a key only the computer and the phone hold. Off until turned on;
  phones can be made watch-only or forgotten.

## [0.72.0] - 2026-11-24

### Added

- **A new agent can start with an environment.** The Agents **+** → an agent → **🔑 With glm…**
  → where: the agent starts once, with that environment's variables, instead of being opened
  and then restarted from the Env view. The split and New tab menus list the environments too,
  an environment's menu in the Env view has **New agent with it…**, a terminal's shell starts
  with them, and `imux split`, `imux tab` and `imux worktree new` take `--env <name>`.

### Fixed

- **A project opened from a command in a pane gets its own agent settings.** `imux worktree
  new`, `imux open` or restoring a project from a shell in an i-mux pane set the new agent's
  pane settings (its name on the border, its history for switching back) on a pane of the
  window the command ran in. They now go to the new project's pane. Menus were not affected.

## [0.71.5] - 2026-11-23

### Changed

- **Updates: i-mux always has its letter.** In Settings → Updates, `u` runs `imux update`
  whether or not a newer i-mux is known; it checks and says when this one is the newest. The
  i-mux-core row is gone: the engine comes and updates with i-mux.

## [0.71.4] - 2026-11-23

### Fixed

- **i-mux can be updated from Settings as soon as a release is out.** Settings → Updates read
  only the once-a-day check, so a release out since then showed i-mux as the newest, with no
  letter to update it. It now asks GitHub when it opens, and keeps the letter when it cannot
  ask.

## [0.71.3] - 2026-11-23

### Fixed

- **A theme stays on GitHub Copilot's pane.** Copilot's GitHub theme sets the terminal's
  background to GitHub's near-black, which covered i-mux's theme in its pane. While a theme colors
  the panes, a program can no longer change its pane's background or text color, so every agent
  sits on the theme. OpenCode paints with its own theme: `/theme system` in OpenCode takes i-mux's
  colors.
- **Close agent… asks and stays.** The confirmation a menu item opens (Close agent…, Close
  project…) vanished as soon as it appeared, closed by the release of the click that opened it.
  A menu is now chosen by the press only.
- **Windows: machines can be added.** Every `ssh` i-mux started failed at once on Windows
  (`getsockname failed: Not a socket`): Windows' OpenSSH cannot share one connection per
  machine. There, each question to a machine now connects on its own, so the machine needs SSH
  key sign-in, and adding it says so when only a password worked. macOS and Linux are
  unchanged.

## [0.71.2] - 2026-11-23

### Fixed

- **A development build is offered the newer releases.** An i-mux built from a checkout
  (`v0.65.0-3-ga514af6`) said it was the latest even when 0.71.1 was out, and showed no ⬆. It now
  counts as its tag plus some commits: Settings → Updates, the rail and `imux update` offer every
  release above that tag, and `imux update` replaces the build with it.
- **No install or release from an old checkout.** `make install-local` fetches first and stops
  when the checkout is behind `origin` (`git pull` first, or `STALE_OK=1`), and the release steps
  start with a fetch, so a version is never built or tagged from a tree that missed a release
  made on another machine.

## [0.71.1] - 2026-11-22

### Fixed

- **Updates no longer offers letters that do nothing.** A row with nothing to run (i-mux when it
  is the newest, i-mux-core, which comes with i-mux) shows no letter, and typing one says why
  instead of "Nothing to run".

## [0.71.0] - 2026-11-22

### Changed

- **A simpler Settings.** Nine short rows under Appearance, Agents and Editing, with their values
  in one column, instead of sixteen sentences. Following the terminal's light/dark is in the Theme
  menu, the Nerd Font install in Icons, the sound in Notifications (On, Silent, Off), and Update
  and Versions are one Updates row.
- **The Nerd Font ships with i-mux.** Every release carries JetBrainsMono Nerd Font, so installing
  and updating set it up without a download, behind company proxies too.

### Fixed

- **Windows: icons showed as `?`.** The Nerd Font is now set in every Windows Terminal profile,
  not only the defaults (a Command Prompt profile with its own font kept it), and the sidebar
  shows the editor's icons only when the profile you run in really draws with an installed
  Nerd Font; otherwise emoji. Each new version checks the font again.

## [0.70.0] - 2026-11-22

### Changed

- **`go install` alone is enough.** `imux` now carries its engine: installed with
  `go install …/cmd/imux@latest` and nothing else, it runs i-mux-core from itself
  (`~/.imux/engine/imux-core`). Releases and the installers still ship `imux-core` beside it.
- **Faster everywhere, much faster on Windows.** i-mux asks its engine from inside its own
  process instead of starting an `imux-core` process for every question. Clicks, pane switches
  and the sidebars no longer wait for process starts, which on Windows machines with endpoint
  security cost about a quarter of a second each. On macOS `imux ls` takes 14 ms instead of 49.

## [0.69.1] - 2026-11-22

### Changed

- **The tab bar looks like an editor's tabs.** The open tab sits on the pane's colour and opens
  onto it, the bar behind the tabs is a shade darker, and the first tab starts at the pane's
  edge, as in VS Code.

## [0.69.0] - 2026-11-22

### Changed

- **Agents show their project's colour.** In the sidebar's AGENTS list, each project carries its
  letter avatar and every agent under it a thin bar in the same colour, so you see at a glance
  which project an agent works in. Open projects no longer share a colour.

## [0.68.0] - 2026-11-22

### Changed

- **The Nerd Font comes with i-mux.** The installers (`install.sh`, `install.ps1` and the
  Windows `setup.exe`) install it and set your terminals to it without asking; installed another
  way (`go install`, Homebrew), the first `imux` does it once. `--no-font`, `-NoFont`, `/NOFONT`,
  `IMUX_NO_FONT=1` or `icons = "emoji"` skip it; nothing is installed over SSH.

### Fixed

- **Windows: the Nerd Font works in the console window.** When PowerShell or cmd opens i-mux in
  the classic console window rather than Windows Terminal, `imux font install` now sets that
  window's font too (the old setting is kept in `~/.imux/console-font.imux-backup.reg`; open it
  to put it back), `imux` switches the window to the font when a shortcut opened it with
  another, and the sidebars show the editor's icons there.
- **Windows: switching panes is faster.** A switch starts one background `imux` instead of two,
  every `imux` starts faster, and the engine no longer reads the system's process list on every
  frame.
- **Windows: menus stay open under the mouse.** In the console window, moving the mouse over a
  menu or popup closed it, or chose an item; it now stays open until you click.
- **A theme colours the agents' panes too.** The engine now applies the theme's pane colours
  (`window-style`, `window-active-style`, `pane-colours`) as tmux does. On Windows only the
  sidebars took the theme before.

## [0.67.0] - 2026-11-21

### Changed

- **Updating from tmux moves your projects.** The first `imux` after updating from a version that
  ran on tmux moves the projects still open there to i-mux's own engine: it closes that one tmux
  server and offers Restore last session, which reopens them with their agents resuming their
  conversations. tmux itself is left installed and untouched.

## [0.66.0] - 2026-11-21

### Changed

- **i-mux runs on its own engine, i-mux-core, and no longer on tmux.** The engine ships with
  i-mux (`imux-core`, next to `imux`) and is used on every system, whether tmux is installed or
  not; the installer and the Homebrew formula no longer install tmux. An `[engine] backend =
  "tmux"` left in your config is ignored with a warning, and the Settings engine row is gone.
  Sessions an earlier i-mux still runs on tmux are not seen any more: your projects come back
  from i-mux's snapshots (Restore last session), and `tmux -L imux kill-server` closes the old
  server (the installer says so when it finds one).

### Fixed

- **A theme chosen right after another stays.** Choosing two themes quickly could leave the first
  one in tmux: the watcher, restarting for the first change, took the second for the one it had
  read. On i-mux-core, a command that reaches a server while it is closing now says "no server
  running", as tmux does, and the engine's server uses at most two threads, which keeps key
  latency low on small machines.
- **Windows: the engine in the Windows builds runs.** The imux-core that i-mux's Windows builds
  carried predated the engine's Windows server and refused to start one; i-mux now builds the
  engine that has it, which also works from an elevated ("Run as administrator") terminal.
- **Windows: removing a worktree whose agents run in it works.** The project now closes before
  its folder is removed (Windows deletes no folder a program works in). On every system, a
  worktree with changes still asks first.
- **Windows: the shell after an agent exits stays.** With a shell under `C:\Program Files` (Git
  for Windows' sh, among others) the pane closed instead, and with the last one the session.
- **Windows: a `file:///C:/…` URL opens the file** in the web view, and a schedule's past runs
  move with it when its skill's file moves.

- **A dead watcher comes back on its own.** The limit watcher is the only writer of the panes'
  working/idle states (the sidebar's spinners and "N working" count, `imux panes`). When it died
  with the tmux server living on — an `imux quit` that stopped it before failing to close the
  server, a crash — every state froze: a client that stayed attached never runs `client-attached`
  again, and working inside tmux runs no command that would bring it back, so agents stopped
  showing as working at all (one stale spinner could stay forever). Every sidebar now checks the
  watcher's lock every 15 s and at startup, and starts it when it finds it gone; `imux <agent>`
  inside tmux ensures it as well. Nothing else changes: OpenCode's busy line ("esc interrupt")
  was matched all along, whatever the provider (Z.ai included).

### Added

- **Native Windows on i-mux-core.** i-mux runs natively on Windows 10 and 11 (x64 and ARM64) on
  the i-mux-core engine, without WSL. Install with the per-user installer
  (`imux_<version>_windows_amd64_setup.exe`, which installs `imux.exe` and `imux-core.exe` into
  `%LOCALAPPDATA%\Programs\i-mux`, adds it to your user `PATH`, adds a Start menu entry that opens
  i-mux in Windows Terminal, and registers an uninstaller in Apps & features), the PowerShell
  one-liner (`irm https://raw.githubusercontent.com/hamzayogurtcuoglu/i-mux/main/install.ps1 | iex`)
  or WinGet (`packaging/winget/hamzayogurtcuoglu.i-mux.yaml`); update in place from Settings →
  Update or `imux update`. Until the Windows installer is signed with a code-signing certificate,
  Windows SmartScreen shows an "Unrecognized app" prompt on first run: click **More info → Run
  anyway** (or verify the file's SHA-256 against the release's `checksums.txt`).

### Changed

- **Env's + asks in a popup.** A new environment's name is typed in a New environment popup in
  the middle of the screen, which shows the file it makes and warns when the name is taken,
  instead of tmux's prompt on the status line. Then the editor opens in that popup, on the line
  where its variables go. Environments are for any program: the new file's examples start with
  a token and a proxy, Claude Code on another endpoint being one use. `imux env new` with no
  name shows the same dialog in a terminal.

## [0.65.0] - 2026-11-19

### Added

- **Environments for a pane: 🔑 Env on the rail.** Save sets of variables (an API key, another
  endpoint for Claude Code, a proxy) as `KEY=VALUE` files in `~/.imux/env/`, then click one to
  apply it to the pane you are in. An agent asks first, then restarts with it and continues the
  same conversation (a native resume; the whole handoff if that fails); a shell at its prompt
  gets it at once; a pane running another program is left alone. What i-mux starts in that pane
  later keeps it, and the pane's border shows `🔑 name`. One use: Claude Code on a Z.ai GLM
  Coding Plan or OpenRouter in one pane while your own Claude subscription runs in the others,
  with no global setting and no proxy. Values are never shown, logged or put on a command line.
  Also `imux env ls | new | edit | rm | apply | clear`; the view's key is `7`.
- **A second engine, i-mux-core (beta).** i-mux can run on i-mux-core, a tmux-compatible engine
  made for i-mux, instead of tmux. It ships in the same release and Homebrew formula
  (`imux-core`, next to `imux`), and `imux update` and `make install-local` install both
  together. tmux stays the default: choose Settings → Engine (beta), or set
  `[engine] backend = "core"` in `~/.imux/config.toml`. The engines keep their sessions apart,
  so i-mux asks to close the running sessions before it switches; choosing tmux again goes back
  the same way. `imux doctor` shows the engine in use and its version, and warns about an
  imux-core older than i-mux needs. Please report what differs from tmux with the "Engine (beta)"
  issue template.

## [0.64.0] - 2026-11-18

### Removed

- **Aider is no longer an agent.** i-mux runs Claude Code, Antigravity, Copilot, Codex and OpenCode
  again, as before 0.63.0; OpenCode works with any model, as Aider did. With Aider go the changes
  that were only there for it: a handoff that is pasted no longer waits while the agent asks a
  question, and the handoff file is again given to an agent by its folder. A config that still
  names `aider` loads with a warning; an Aider pane that is still open keeps running, shown under
  its name; Aider's own files (`.aider.chat.history.md`) stay in your repositories. OpenCode keeps
  its short name `Oc` on a narrow agent bar.

## [0.63.0] - 2026-11-18

### Added

- **Aider is the sixth agent.** Aider joins Claude Code, Antigravity, Copilot, Codex and OpenCode
  everywhere an agent is: the agent bar and menus (letter `i`), new tabs and splits, switching with
  the whole conversation in both directions, History, the limits panel, `imux doctor`, Versions
  and updates (it installs with `curl -LsSf https://aider.chat/install.sh | sh` and updates with
  `aider --upgrade`) and Jobs. Aider takes no first message on its command line, so i-mux gives it
  the handoff file with `--read` and types the handoff in once Aider is ready. Its conversations
  are read from `.aider.chat.history.md` in the repository; coming back to Aider restores that
  history.

### Fixed

- **A handoff typed into an agent waits for its question.** When the agent asked something first
  (a yes/no question), the handoff was typed in as the answer and lost. It now waits until the
  question is answered; an answered yes/no question still on the screen no longer counts as one,
  for the "needs you" mark too.

## [0.62.6] - 2026-11-16

### Fixed

- **OpenCode Go's limits show in the limits panel.** With an OpenCode Go plan, OpenCode's row only
  said that your model provider's limits apply. It now draws Go's 5-hour, weekly and monthly use
  as bars with their reset times, and shows OpenCode as limited while a window it stops at is
  full. i-mux asks OpenCode for them (`opencode api experimental.usage.limits`, OpenCode 2), so
  it reads no keys and makes no request of its own; without Go the row is as before.

## [0.62.5] - 2026-11-16

### Fixed

- **Versions and updates installs a missing agent.** Its letter said "Nothing to run" for an
  agent that is not installed, though the list says a letter runs its command. Now the row shows
  the command that installs it (the one **Install now** runs, or `[agents.<id>] install`) and its
  letter runs it right there; when that command needs npm, curl or Homebrew and it is not here,
  the row says how to get it.
- **OpenCode installs as OpenCode 2.** i-mux's install command for OpenCode gave OpenCode 1, which
  i-mux does not support; it is now OpenCode 2's own installer
  (`curl -fsSL https://opencode.ai/v2/install | bash`). An agent its own install script put in
  `~/.opencode/bin` (OpenCode) or `~/.local/bin` (Antigravity) is found there at once, without a
  new terminal.

## [0.62.4] - 2026-11-16

### Fixed

- **A working Antigravity shows as working.** Antigravity's CLI now writes "esc to cancel" at the
  bottom while it works instead of "Press esc to interrupt generation.", so i-mux never showed it
  at work. Every agent was checked against its CLI as it is now: Antigravity's "esc to cancel"
  (and "Esc disabled during file edits") counts, and when it asks "Do you want to proceed?" it
  is **Needs you** even with that hint still showing; Codex counts whichever key interrupts it;
  OpenCode counts while its footer says "esc interrupt", so moving through its menus no longer
  looks like work. Claude Code (since 0.62.2) and Copilot were already right.

## [0.62.3] - 2026-11-16

### Fixed

- **Themes fill the whole terminal.** With a theme on its own colors (Nord, Catppuccin, …), the
  terminal's edges kept its own background: black bands at the top, bottom and sides in Windows
  Terminal, where the terminal pads the text and leaves a strip too small for a whole character.
  The terminal's background now takes the theme's color while i-mux is open in it, and gets its
  own back when you leave i-mux. A theme that follows the terminal's light or dark leaves the
  terminal's background as it is.

## [0.62.2] - 2026-11-16

### Fixed

- **A working Claude shows as working again.** Claude Code 2.1 no longer writes "esc to
  interrupt" on its progress line, so a few seconds after each prompt the sidebar showed a
  working Claude as idle: no spinner, and not counted in "N working", while Copilot's spinner
  turned. i-mux now also reads the line Claude Code shows now
  (`· Thinking… (30m 46s · ↓ 139.3k tokens)`).

## [0.62.1] - 2026-11-16

### Fixed

- **Projects without agents come back with the last session.** After you quit i-mux (or the
  computer restarted), **Restore last session** brought back only the projects that had agents;
  a project left with its "No agents" pane, or with only terminals, stayed closed. Now every
  project that was open comes back. One without agents opens as you left it, with its "No
  agents" pane and its sidebar, and no agent starts in it. Opening such a folder on its own
  still starts your default agent.

## [0.62.0] - 2026-11-15

### Changed

- **Machines have a view of their own: 💻 Remote on the rail, after Git** (Agents · Files ·
  Search · Git · Remote · Jobs). It is a plain tree, as VS Code's Remote Explorer: each machine
  with its state, its projects under it and their agents under them. A click on a project or an
  agent opens it here, a click on a machine folds it, a right-click opens its menu, and **+** in
  the title adds a machine. The rail's icon counts the machines' working agents and its label
  turns yellow while one needs you. Machines are no longer listed among this computer's
  projects and agents, and Settings has no Machines… row. Keys: `5` is Remote, `6` is Jobs.

## [0.61.0] - 2026-11-15

### Added

- **Other computers' agents in the same sidebar.** Settings → **Machines…** → **Add a machine…**
  (or `imux machine add user@host`) adds a computer you reach with `ssh`: it shows in PROJECTS
  with its state (● connected, ✕ offline, needs sign-in), its projects under it and their agents
  in AGENTS, and its agents' questions and finished work are notified here. A click on one of its
  projects opens it in a tab here, attached over SSH (it connects again when the connection
  drops). A machine's menu opens a folder there as a project, opens a terminal there, reconnects
  or removes it. `imux machine add|ls|rm|reconnect|open|project|terminal`.
- **Security.** i-mux runs your own `ssh`, with your keys, `~/.ssh/config` and known hosts (i-mux
  never accepts a host key for you); no agent, X11 or port is forwarded; one connection per
  machine is shared and closed after 10 idle minutes; the background never asks for a password.
  A destination can never be read as an ssh option; the commands run there are fixed and their
  words quoted; what a machine reports is limited in size and stripped of control characters;
  `~/.imux/machines.json` and the machines' states are readable by you only. The machine needs
  i-mux 0.61 or later (adding it offers to install it there).

## [0.60.0] - 2026-11-14

### Added

- **An agent in a worktree of its own.** The Agents **+** → an agent → **🌿 In a new worktree…**
  asks a branch name and opens `<project>.worktrees/<branch>` (a new branch from HEAD, or the
  branch when it exists) as a project with that agent in it, so two agents never edit the same
  files or run each other's half-done code. It is listed under its project in PROJECTS, and its
  menu has **Diff against main** (what the agent committed), **Merge into main…** (refused while
  it has uncommitted changes) and **Remove worktree…** (its project closes; the branch stays).
  From a terminal: `imux worktree new <branch> [agent]`, `imux worktree diff|merge|remove`.

## [0.59.0] - 2026-11-14

### Added

- **Agents tell i-mux what they do.** Claude Code and Codex started by i-mux report their state
  through their hooks: a permission prompt is **Needs you** at once, the end of a turn is **Done**
  at once, and a screen that only redraws no longer looks like work. i-mux adds the hooks when it
  starts them (Claude's `--settings` file, Codex's `-c notify=…`); your own settings files are not
  changed, and a Codex config with its own `notify` keeps it. Other agents are read from their
  screen as before. Settings → **Agent states from their hooks** (`hooks.enabled`) turns it off.

### Fixed

- **A handoff after `/clear` in Claude Code takes the conversation you are in.** i-mux kept the
  session Claude was started with; Claude's hooks now tell it the session it writes.

## [0.58.2] - 2026-11-14

### Fixed

- **A theme colors the whole window.** Only the sidebar and the tab bar took the theme, so a
  light theme on a dark terminal showed a light sidebar beside dark agents. Every pane, the
  agents' and terminals' too, is now on the theme's background and text color, its programs get
  the theme's 16 colors (tmux 3.3 or later), and the borders are on the same background, as with
  a terminal theme. What an agent draws in its own colors stays its own (Claude Code: `/theme`).
  i-mux and Terminal keep your terminal's colors.
- Following the terminal's light/dark live takes tmux 3.6 or later: with the panes in a
  theme's colors, an older tmux cannot tell i-mux the terminal's background.

## [0.58.1] - 2026-11-14

### Changed

- **i-mux's own look is the default theme again.** A theme named **i-mux** has the colors from
  before themes, exactly, and leaves tmux's own borders, menus and messages; the other 18 themes
  are a choice in Settings → **Theme**. With **Follow the terminal's light/dark** on, i-mux uses
  Catppuccin Latte on a light terminal.

### Fixed

- **Text that could not be read in some themes.** A dark theme's light text sat on a light
  terminal's white background (and a light theme's dark text on a dark one), so it showed only
  under the pointer or on the selected row. The sidebar and the "No agents" pane are now drawn on
  the theme's own background and text color.
- **Themes whose own colors did not read.** Tokyo Night Day's text, the selection in Solarized
  Light and Kanagawa Lotus, search matches and the diff's lines in some themes were too faint;
  every built-in theme now keeps readable contrast on every background i-mux draws it on (a test
  checks each one). The Terminal theme's hints are bright black, which reads on light terminals.
- **Following the terminal's light/dark with tmux 3.4 and 3.5.** The answer to the sidebar's
  background question is the terminal's again, not the sidebar's own color.

## [0.58.0] - 2026-11-14

### Added

- **Color themes.** The sidebar, the pager and diff viewer, menus, Quick Picks, the other popups,
  and tmux's tab bar, borders, messages and popups now draw with one palette from a theme. 18 are
  built in: Catppuccin (Mocha, the new default) and Catppuccin Latte, Tokyo Night and Tokyo Night
  Day, Dracula, Nord, Gruvbox and Gruvbox Light, One Dark and One Light, Solarized and Solarized
  Light, Kanagawa and Kanagawa Lotus, Rosé Pine and Rosé Pine Dawn, Vesper, and Terminal, which
  uses your terminal's own ANSI colors. Settings → **Theme** picks one.
- **Light and dark following the terminal.** With `theme.auto_switch = true` (Settings → **Follow
  the terminal's light/dark**) i-mux uses the theme's light version on a light terminal and its
  dark version on a dark one, or `theme.light_name` / `theme.dark_name`. It asks the terminal for
  its background (OSC 11), and with tmux 3.6 or later it switches the moment your terminal does.
- **Your own colors.** `[theme.custom]` changes any of the 19 colors (`accent`, `panel_bg`,
  `text`, `green`…), and `[theme.custom.light]` / `[theme.custom.dark]` in one mode only; a
  color is `#rrggbb`, `#rgb`, `rgb(r,g,b)`, a name such as `blue`, or `reset`.

### Changed

- i-mux's colors are now 24-bit (the theme's); the Terminal theme keeps to the 16 ANSI colors.
  The item under the pointer in the sidebar is a shade between the current row and the
  selection, so it is never mistaken for the selection.

## [0.57.0] - 2026-11-14

### Added

- **Swap panes from the keyboard.** `prefix H` / `J` / `K` / `L` swaps the active pane with the
  one on its left, below, above or on its right, and the focus stays on the pane you moved. A
  sidebar is never moved, and nothing goes around the window's edge.
- **A resize mode.** `prefix r`, then `h` `j` `k` `l` or the arrows resize the active pane (with
  Shift, 10 cells at a time) until `Esc`, `Enter` or `q`; any other key leaves the mode and does
  what it does.
- **Searchable help.** `prefix ?`, the sidebar's `?` and the rail's Help list every action with
  its keys, as the keys are set in your config. Typing filters the list, and Enter runs the
  action: a switch, a split, a swap, the resize mode and more.
- **Keys without the prefix, if you want them.** With `tmux.direct_pane_keys = true`,
  `Ctrl+arrows` move to the pane there and `Ctrl+Alt+arrows` split that way after asking which
  agent. They are off by default: shells and agents use `Ctrl+←/→` to jump words, and macOS uses
  `Ctrl+arrows` for its Spaces.
- New settings: `tmux.swap_pane_keys`, `tmux.resize_key_prefix`, `tmux.help_key_prefix` and
  `tmux.direct_pane_keys` (see docs/CONFIG.md). `prefix L`, `prefix r` and `prefix ?` were tmux's
  own last session, redraw and key list; set a key to "" (or the swap keys to false) to keep
  tmux's.

### Fixed

- **`prefix ,` (name the tab) is unbound when a reload changes it.** The list of bound keys is
  joined with commas, and the comma key was read as two empty entries.

## [0.56.4] - 2026-11-14

### Fixed

- **Claude conversations in folders with non-ASCII names** (such as `~/Masaüstü/proje`) are
  found by their folder again. i-mux named Claude Code's project folder with one `-` per UTF-8
  byte where Claude Code writes one per character, so only a scan of the 200 newest
  conversations could find them, and a handoff from an older one fell back to the terminal's
  scrollback.
- **Claude conversations of a project whose path is very long** are found in the folder Claude
  Code cuts at 200 characters and marks with a hash.

## [0.56.3] - 2026-11-14

### Fixed

- **Sharing a scheduled skill keeps its schedule.** Share with all agents moves a skill to
  `.agents/skills`, which gives it a new id: its schedule and runs stayed behind as a "gone"
  row, and every scheduled run was skipped as "definition gone". They now move with it.
- **A schedule's time shows its seconds** in Jobs: one saved as `90s` read "every 1 min".

## [0.56.2] - 2026-11-14

### Fixed

- **Links to folders in the explorer** are folders: listed with them and opened in place, as
  VS Code shows them (such as the `.claude/skills` links i-mux makes), instead of files that
  open nothing.
- **n and N in the diff viewer and file viewer** go through every match. On the last page they
  stopped at the first match below its top and never went around to the first one.
- **Settings save into a config.toml without a last line break** (as VS Code saves it): a new
  setting was written on the end of the last line and the change failed with "expected value
  but found …". A line ending in `\r\n` keeps it when its value changes.

## [0.56.1] - 2026-11-14

### Fixed

- **A file renamed in the work tree** (shown as ` R` after `git add -N`) no longer adds a
  second, garbled row to Source Control made of its old name.
- **Pasting a folder into one of its own folders whose name starts with `..`** (such as
  `..cache`) is refused as pasting into itself, instead of copying the folder into itself
  until the path is too long.
- **The agent bus's Deliver and Discard** work when the i-mux home folder has a space in its
  path: the parked message's path is quoted for the shell.

## [0.56.0] - 2026-11-14

### Added

- **Skills are written and managed from Jobs again.** Since the Skills tab left the rail
  (v0.52), New skill, the front-matter warnings and a skill's actions could not be reached.
  Now **✨** in the Jobs title opens the New skill dialog (a right-click on the title or the
  view's empty space offers New skill… and Blank SKILL.md…), a skill whose front matter has a
  problem is marked **⚠** with the problem under its name, and a skill's **⋯** menu has **Add to
  Agent**, **Improve with Agent**, **Share with all agents** and **Delete skill…**.
- **↑/↓ scroll the sidebar's lists.** In Files, Git and Jobs, the keyboard selection moving
  past the last (or first) row shown scrolls the list instead of jumping back to the top of the
  screen, so every row of a long list can be reached without the mouse.

### Fixed

- **MERGE CHANGES folds** when its title is clicked, as the other sections do.
- **Skills are linked for Claude Code again.** A skill in `.agents/skills` gets its
  `.claude/skills` link while Jobs shows; nothing made it since the Skills tab went.
- **Every Jobs row has ⋯.** An agent or skill that was never scheduled or run had no menu
  button, only a right-click.
- **Line counts of files with non-ASCII names.** A changed file named with Turkish letters (or
  with quotes) showed `+0 -0` in Git and the Agents view, and lost its color in the explorer:
  git quoted its name. Every path is now read as it is.
- **The wheel stops at the end of a list.** Scrolling down past the last row went on counting,
  so scrolling back up did nothing for a few turns.
- **A config saved with an error no longer stops the watcher.** It restarted to read the new
  config and exited on the error, leaving agent states and sidebars without updates until the
  next imux command; it now logs the error to `watch.log` and keeps the config it has.
- **The diff viewer and search take no git lock**, so they never get in the way of a commit an
  agent makes meanwhile.
- **Discard on an untracked folder** passes `-d`, as Discard All does.
- **The help (`?`)** names OpenCode's `e`, the sidebar's `4 git` and `5 jobs` keys, and
  Ctrl+V / Alt+V for pasting an image into an agent.

## [0.55.0] - 2026-11-13

### Added

- **Source Control has VS Code's commit message box.** Above the Commit button a box says
  "Message (Enter to commit)": click it and write the message there, as in VS Code, instead of
  in the prompt at the bottom of the screen. It wraps and grows up to six rows; **Enter**
  commits, **Ctrl+J** (or Alt+Enter, where the terminal lets it through) starts a new line, and
  **Esc** leaves the box with the message kept. Commit with nothing typed puts the cursor in the
  box. The commit items of ▾ and ⋯ › Commit (Commit & Push, Commit & Sync, Commit Staged, Commit
  All, the signed-off ones) commit its message too; with none, the box asks for it and its hint
  names the command ("Message (Commit & Push)"). Amend with an empty box keeps the last commit's
  message. While it is written, the message is kept per project in `~/.imux/commit/`: every
  sidebar of the project shows it, a restart keeps it, and a commit made with it clears it.

### Removed

- **✨ AI commit messages.** The ✨ button, the Settings row "Commit messages by" and the
  `[git] commit_agent` / `commit_model` keys are gone; a config that still has them loads
  without a warning.

## [0.54.0] - 2026-11-13

### Added

- **The diff shows where its changes are, beside the scroll bar, as VS Code does.** Two thin
  lanes left of the diff viewer's scroll bar map the whole file: red where lines were removed,
  green where lines were added (a replaced line has both). Click a mark to go straight to that
  change instead of scrolling through the file; **]** and **[** go to the next and previous
  change, and the bottom row says which ("change 2 of 5"). The whole file still shows.

## [0.53.1] - 2026-11-13

### Changed

- **The explorer's title has no Search button any more**, and its ⋯ no Search…: the rail's 🔍
  opens search, as it always did. Go to File stays in ⋯, and its button comes back to the title
  wherever there is room (from 43 columns with the editor's icons, the default width, and from
  47 with emoji).

## [0.53.0] - 2026-11-13

### Added

- **The explorer's title has VS Code's buttons.** New File…, New Folder…, Refresh Explorer and
  Collapse Folders sit in the Files view's title as they do in VS Code (the editor's icons with
  a Nerd Font, 📝 📁 🔄 ⊟ otherwise), with **⋯** (More Actions) after them. A new file or folder
  goes into the selected folder (or the selected file's folder), else into the project's, and
  opens or shows selected as from the right-click menu. Refresh reads the files and their git
  colors at once; Collapse Folders closes every open folder. While the pointer is on a button,
  the title says what it does.
- **Show Hidden Files.** ⋯ → **Show Hidden Files** shows the files and folders whose names start
  with a dot (`.github`, `.gitlab-ci.yml`, `.vscode`, `.env`); ✓ marks it while on, and choosing
  it again hides them. It is saved in the config (`[explorer] show_hidden`), so it stays after a
  restart, and every sidebar follows at once. `.git`, `.svn`, `.hg`, `CVS`, `.DS_Store` and
  `Thumbs.db` stay hidden, and `node_modules` and the other folders the explorer skips stay out
  of the tree, as in VS Code.

### Changed

- **Search and Go to File look into hidden folders** while Show Hidden Files is on, outside git
  repositories too (in one, they already found files such as `.github/…`, and still do). They
  never list `.git`, `.DS_Store` or `Thumbs.db`.
- **Go to File and Search moved into ⋯** in the explorer's title at the default width (Ctrl+P
  and 🔍 on the rail still open them); a sidebar wide enough (46 columns with the editor's icons,
  51 with emoji) shows their buttons again.

## [0.52.0] - 2026-11-12

### Changed

- **The ⏰ Schedule tab on the sidebar rail is now named Jobs (`İşler`), and the separate 🧩 Skills rail tab is removed.** Jobs already lists and runs the project's skills alongside its agents, both on demand (🚀) and on a schedule.

## [0.51.0] - 2026-11-12

### Added

- **Scheduler: your agents and skills, now or on a schedule.** A new ⏰ **Schedule** view on
  the sidebar's rail lists the project's own agents (Claude Code's `.claude/agents/`, Copilot's
  `.github/agents/`, OpenCode's, `.agents/agents/` for any CLI, and your personal ones) and its
  skills. There is no form and no prompt to write: the agent or skill already says what to do.
  🚀 opens one Run panel where everything is chosen already: the installed CLI (Claude,
  Antigravity, Copilot, Codex or OpenCode; the agent's own first), the model (the CLI's list,
  the ones used before, or a name you type), when (now, every 5 or 15 minutes, every hour, every
  day at 09:00, or one such as `10m`, `2h`, `09:00 18:30`; `5 dk` and `2 saat` work too) and the
  access. Enter runs it, and its output opens and follows the run as it goes: each tool the
  agent calls with its result, then its answer; `s` stops it, Esc leaves it running. i-mux
  runs it headless in the project while it is open, gives each run the last report so it can
  tell what is new, and shows each one's time, CLI, model, last report and next run, with a
  spinner and a badge on ⏰ while one runs; a click shows its output. A report notifies you;
  "nothing new" stays quiet. Its menu shows the output and the history, continues a run's
  conversation in a pane, changes the schedule, pauses, opens or removes it.

## [0.50.0] - 2026-11-12

### Removed

- **Native Windows.** The port on psmux that came in 0.49.0 is gone, with its `install.ps1` and the
  Windows release archives. On Windows, run i-mux in WSL 2, as before 0.49: open a WSL terminal
  and run the one-line `install.sh`. Nothing changes on macOS, Linux or WSL. A native install from
  0.49 cannot update itself: delete `%LOCALAPPDATA%\Programs\imux`, remove that folder from your
  user PATH, and `winget uninstall marlocarlo.psmux` if you installed psmux for i-mux.

### Fixed

- **Git actions no longer fail with "index.lock: File exists".** The sidebar's own refresh ran
  `git diff`, which rewrites git's index under `.git/index.lock`, so a stage, commit or checkout
  clicked at that moment could fail. i-mux's background reads take no lock now, and an action
  waits up to two seconds for another program's git (an agent's, an editor's), as VS Code does.

## [0.49.1] - 2026-11-12

### Fixed

- **Add to .gitignore in a project opened through a symlink.** It said the file was outside the
  repository when git spelled the project's folder differently: a folder reached through a
  symlink (on macOS, anything under `/tmp` or `/var`) or, on Windows, by its short (8.3) name.
- **Windows: saving the state and settings waits for a file in use.** Windows refuses for a moment
  to replace a file another process has open, often the virus scanner checking a file just
  written; i-mux's state, settings and usage writes now try again for up to two seconds instead of
  failing.

## [0.49.0] - 2026-11-12

### Added

- **Source Control like VS Code.** **⋯** in the Git view's title opens VS Code's menu: Pull, Push,
  Clone…, Checkout to…, Fetch, Show Git Output, and the Commit (Staged, All, Amend, Signed Off,
  Undo Last Commit, Abort), Changes, Pull/Push (Pull (Rebase), Pull from…, Push to…, Push Tags,
  Fetch (Prune), Fetch From All Remotes), Branch (Merge, Rebase, Create, Create From, Rename,
  Delete, Delete Remote, Publish), Remote, Stash (Include Untracked, Staged; Apply, Pop, Drop,
  View), Tags and Worktrees submenus, with View & Sort (a list or a tree; by name, path or status).
  Branches, tags, stashes, remotes and worktrees are chosen in a Quick Pick that filters as you
  type; in Checkout to…, what you typed names a new branch. The Commit button gets a ▾ (Commit &
  Push, Commit & Sync, Amend) and turns into Continue / Commit Merge during a rebase or merge;
  conflicts get a MERGE CHANGES section; a branch without an upstream shows Publish; a click on the
  branch opens Checkout to…; a right-click on a file or a commit opens its menu; HISTORY is a graph
  with branch and tag labels and ↑ ↓ for outgoing and incoming commits; outside a repository,
  Initialize Repository and Clone Repository…. Every git command run from the view, with what git
  said, goes to `~/.imux/git.log` (Show Git Output).
- **Native Windows (experimental)**, by @yusatll (#2): i-mux runs without WSL on
  [psmux](https://github.com/marlocarlo/psmux), with `install.ps1`, PowerShell in the panes, the Nerd
  Font set up for Windows Terminal and VS Code, and Windows in CI. psmux 3.4.0, its current release,
  stops running i-mux's keys and clicks: build psmux from its main branch
  (`scripts\build-psmux.ps1`) until a newer release. WSL 2 stays the recommended way on Windows.

### Fixed

- **Discarding a file named like a command is safe.** The discard confirmation put the file's path
  unquoted into a shell command line, and the commit prompt and the branch menu put the folder and
  branch names into tmux commands; a name like `$(…)` could run. Paths, names and messages now reach
  imux through tmux options or as arguments, never in a command line.

## [0.48.0] - 2026-11-11

### Removed

- **The Image button** next to History in the sidebar. Ctrl+V in an agent's pane already pastes a
  copied image (Alt+V where the terminal keeps Ctrl+V for itself, as Windows Terminal does).

## [0.47.0] - 2026-11-11

### Fixed

- **Menus take clicks on every tmux.** Before tmux 3.5 (Ubuntu 22.04 has 3.2a, Ubuntu 24.04 3.4) a
  click on a menu closed it without choosing anything, so menus needed the keyboard. There i-mux now
  draws its menus itself, in a small popup where the menu was: the item under the pointer lights
  up; a click, Enter or the item's key chooses; Esc, `q` or ✕ closes it. tmux 3.5+ keeps its own
  menus.
- **The spinner turns only while an agent works.** Claude Code, Codex, Copilot and Antigravity count
  as working only while they show their own busy line (`esc to interrupt`, `ctrl+c interrupt`), so
  moving through a list in the Copilot CLI no longer turns it.

### Changed

- **A short HTML menu.** A click on an HTML file offers **Open in browser**, **Open in a new tab**,
  **Edit** and **View**, without the 🌐 and the "live" on each line (pages still reload by
  themselves).
- **No dots in the sidebar.** The yellow dot (uncommitted changes) and the green dot (an agent
  finished while you were elsewhere) are gone; a finished agent shows as idle, and its notification
  still says it finished. The Git icon on the rail counts the changed files.
- **tmux 3.4 is no longer "old"** in Versions and updates: with menus clickable everywhere, it has
  every feature.

## [0.46.1] - 2026-11-11

### Fixed

- **A double click on another project or tab stays there** with tmux 3.7 and later (Homebrew's
  tmux on macOS is 3.8): its second press reached the new project's sidebar and switched straight
  back.

## [0.46.0] - 2026-11-11

### Added

- **An Exit button.** **⏻ Exit** at the right of the tab bar opens a small menu: **Back to the
  terminal** takes you back to your shell while the agents keep working (`imux` brings you back to
  them), and **Quit i-mux and stop every agent…** asks once, saves the session, stops the live
  preview servers and closes i-mux (`imux` → **Restore last session** reopens it all). `imux quit`
  does the same from a shell.
- **Pick your editor.** Settings → **Editor**: Auto, micro (got for you when missing), nano, Neovim
  (when it is missing, it says how to install it and offers to) or Neovim + Copilot (AI
  completion). `imux editor use auto|micro|nano|nvim` from a shell.

### Changed

- **Settings rows open a menu.** Enter or a click on a row lists its values with the current one
  marked ●; pick one, or press its number. Rows no longer flip through their values. AI completion
  and getting micro are now in the Editor menu.
- **`imux` asks which project again.** Outside an open project's folder, while projects are open or
  a last session can be restored, `imux` shows the picker: **Restore last session** first, then
  **this folder**, then your recent projects. In an open project's folder it goes straight there.
- **A click on an HTML file asks how to open it:** in a window of its own, live; in a browser tab,
  live; to edit; or to view. The Settings row for it is gone.
- **The tabs start over the terminal**, past the sidebar, and follow it when the panel opens,
  closes or is resized (at the left edge with the pane zoomed or no sidebar).

## [0.45.0] - 2026-11-11

### Added

- **micro comes with i-mux.** Without an editor of your own, the first file you open asks once
  whether to get micro (5 MB): an editor with the mouse, Ctrl+S / Ctrl+Q, Ctrl+C / Ctrl+V and
  colors for code. Enter gets it and opens the file in it; **Use nano** keeps nano. Settings →
  **Get the micro editor…** and `imux editor install` get it later.
- **Scroll bars in the editor.** micro shows its scroll bar, and nano (5.0 and later) its
  position indicator at the right edge; nano also takes the mouse.
- **A badge on the Agents icon.** While agents work, the rail's 🤖 icon has their number on a blue
  badge, as an editor's activity bar does, so you see it with the panel on another view or closed.

### Changed

- **Web pages open in your browser, live.** A click on an HTML file serves its project on
  `localhost` and opens the page in a window of its own (Chrome's or Edge's app window: no tabs, no
  address bar; under WSL, Windows' browser), or a tab (Settings). The page reloads by itself when
  it or a file it uses changes, and a click on another page shows it in that window. Pages load
  what `file://` blocks (a report's data next to it). From VS Code's terminal, also over a tunnel,
  they open where VS Code runs. Nothing to download. `imux web` lists the served folders, `imux
  web stop` stops them.

### Removed

- The in-terminal browser of 0.44.0 (Carbonyl), which drew pages too coarsely; its 170 MB folder in
  `~/.imux/tools` is deleted.

## [0.44.0] - 2026-11-10

### Added

- **Web pages in a pane.** A click on an HTML file in the explorer opens it in a pane beside your
  agent, in Carbonyl (a Chromium that draws in the terminal, so it works over SSH and a VS Code
  tunnel too); another page loads in the same pane, a second click reloads it. **+** next to
  Agents → **🌐 Web page…** opens any address (`localhost:3000`, or just `3000`), and HTML and SVG
  files have **Open Preview** and **Open in Browser** in their menu. The preview is on by default,
  but its browser (a 74 MB download) comes only when you first want it: the click offers to
  install it, to open the page in your browser instead, or to edit the file. Settings →
  **🌐 Web preview** installs, removes, turns it off or on, and opens a page; `imux web` does the
  same from a shell, and `[web] browser` runs another browser instead.

## [0.43.0] - 2026-11-10

### Added

- **Search in History.** History's **🔍 Search their text…** (`/`) opens a window with every
  conversation of the folder; type, and it finds the ones in which anything you or the agent said
  has the text, with the messages that do (the match marked). Enter opens the conversation, as
  in History.

## [0.42.0] - 2026-11-10

### Added

- **Scroll bars.** Everything that scrolls has a thin bar on its right edge that shows where you
  are: the left panel's file tree, Source Control and Skills, the search, Go to File, the folder
  picker, and the diff, file and commit viewers. Click or drag it to jump.
- **A clearer search.** Each file has its icon, its folder and a count of its matches; the
  matches are colored; **⊟ Collapse all** / **⊞ Expand all** in the title folds or opens every
  file, and a search that finds more than 5 files starts folded.

### Changed

- The diff, file, commit and limits viewers are i-mux's own pager instead of `less`, with the same
  keys (↑↓, PgUp/PgDn, Space, g/G, / to search, n/N, q) and the scroll bar.

## [0.41.0] - 2026-11-10

### Added

- **Install a missing agent from its button.** A click on an agent that is not installed under
  **Continue this chat in** (or on the agent bar) opens a small window: what to run, **Install
  now** (it runs the vendor's command and shows its output) and **Close**; once installed, Enter
  continues the chat in it. Without npm (Node.js) or curl it says how to get them first.
  `[agents.<name>] install` replaces the command.
- **Choose where a new agent opens.** The **+** next to **Agents** asks for the agent (or a plain
  Terminal), then where: right, left, below or above the current pane, or in a new tab.

### Fixed

- **The time next to an agent no longer restarts after every update:** a restarted watcher keeps
  the states it finds and writes only changes.

## [0.40.0] - 2026-11-10

### Added

- **The AGENTS title counts the agents at work:** a spinner and "2 working" (in every project;
  folded, also the number of agents).

### Fixed

- **Switching on the left is instant.** A click on a project, on an agent in another tab or
  project, on "Continue this chat in", on a file or on anything that opens a popup acts on the
  press (a project took 350 ms, now a few ms). A double click still acts once: its second press
  reaches the left panel only where the first one went, and i-mux's popups ignore it. Only menus
  (on tmux older than 3.5, as on Ubuntu 22.04 and 24.04) and questions in the status line still
  wait a moment.
- **The left panel stays up to date:** while you look at it, it checks the project every 3 s, so
  files an agent or editor wrote show within a few seconds.
- **The spinner turns only while an agent works.** Typing in an agent's input, the panel opening
  or closing (which resizes the agents' panes) and a restart of i-mux's watcher (after every
  update or settings change) all counted as work: a project's spinner turned although its agent
  did nothing, and after an update every agent showed "Done". Now only the agent's own output
  (its progress line, its answer) counts.

## [0.39.1] - 2026-11-10

### Fixed

- **Clicks in the sidebar act at once.** A view on the rail, a folder, a section and an agent of
  the tab now respond in about 30 ms instead of 350 ms. Every click waited for tmux's double-click
  time, because tmux's own double click selected the sidebar again and took the focus back from
  the agent; i-mux now keeps it from selecting a sidebar (other panes keep tmux's). Clicks that
  open a menu, a popup or a prompt, or go to another tab or project, still wait a moment, so a
  double click cannot close what the first click opened.
- **The text cursor no longer flashes in the sidebar.** While agents work the sidebar redraws in
  the background, and the terminal sometimes showed the cursor there for a moment. tmux now sends
  such updates as one synchronized update (DECSET 2026: Windows Terminal, iTerm2, kitty, WezTerm
  and others support it; other terminals ignore it). It takes effect when the terminal attaches
  again: detach (prefix d) and run `imux attach`.

## [0.39.0] - 2026-11-10

### Added

- **File icons in the explorer.** Every file has the icon of its type, as in the editor: with the
  editor's icons the Nerd Font glyphs of its default file icon theme (Seti) in their colors (Go,
  Markdown, JSON, YAML, TOML, shell, JavaScript, TypeScript, Python, Rust and about 50 more),
  with emoji an emoji per kind. Folders show open or closed, test files a beaker, the agents'
  instructions (`AGENTS.md`, `CLAUDE.md`) the rail's agent icon and `SKILL.md` the skills one;
  README, LICENSE, CHANGELOG, Makefile, Dockerfile and lock files have their own. Faint indent
  guides show the levels of open folders.

## [0.38.0] - 2026-11-10

### Added

- **The Nerd Font comes with i-mux.** `imux font install` downloads JetBrainsMono Nerd Font
  (Nerd Fonts v3.5.1, checked against its checksum), installs it for you alone without
  administrator rights, sets Windows Terminal's and VS Code's terminal font to it (their old
  settings stay in `settings.json.imux-backup`, comments and all kept) and switches the sidebar
  to the editor's icons. On WSL it does this on the Windows side, where the terminal draws the
  text. It asks first; `imux font` shows what is in place. The installer offers it (`--yes`
  installs it, `--no-font` skips it), Settings has **Install the Nerd Font for the icons…**, and
  `imux doctor` says whether it is set up.

### Fixed

- Icons `auto` under WSL: the terminal runs on Windows, so i-mux now reads Windows Terminal's
  font and the Windows user's VS Code settings (also when WSL was started from the Start menu,
  which tells it nothing about the terminal).

## [0.37.0] - 2026-11-10

### Changed

- **Skills: one ✨ New skill… button and a dialog.** The ✨ Write with Agent… and ➕ buttons, and
  tmux's one-line prompt in the status line, are gone. ✨ New skill… opens a popup that asks who
  writes the skill: an agent in a new pane (Claude, Antigravity, Copilot, Codex or OpenCode; the
  current pane's agent first), the agent of the current pane (it knows the conversation), or you,
  from a blank `SKILL.md`. Then it asks what the skill should do in a real text box (wraps, cursor
  keys, Home/End, paste with newlines). The agent starts beside the current pane, named
  "new skill", with i-mux's skill-writing guide as its first message and your description after
  it; left empty, the agent asks you first. A blank skill is named in the same popup (its path is
  shown, a taken name is refused) and opens in the editor there. Right-clicking the Skills view's
  empty space offers New skill… and Blank SKILL.md….
## [0.36.1] - 2026-11-09

### Fixed

- **Sidebars come back.** When imux was killed (on 2026-11-09 a build copied over the running
  `imux` made macOS kill every imux process: Code Signature Invalid), the sidebars' panes closed
  and stayed gone. The watcher now puts a sidebar back in any window that lost one, unless it was
  turned off (prefix b, which is now remembered per tab). `imux update` and the installer were
  never affected: they replace the file instead of writing into it.
- The project skills code from 0.36.0 passes the linter again (CI was red).

### Added

- `make install-local` installs a build into `~/.local/bin` the safe way; CONTRIBUTING and a new
  AGENTS.md say never to copy over the running `imux`.

## [0.36.0] - 2026-11-09

### Added

- **🧩 Skills view on the sidebar rail.** Lists the project's `<name>/SKILL.md` skills across every
  agent CLI's folder, shows which of the five agents see each one (`✻▲◉◎▣`) and any front-matter
  problem (`⚠`), and links `.agents/skills/` into `.claude/skills/` automatically so one skill works
  in Claude Code, Antigravity CLI, Copilot CLI, Codex CLI and OpenCode. **✨ Write with Agent…**
  asks what the skill should teach and sends a structured authoring prompt to the active agent;
  **➕** creates a starter `SKILL.md` and opens it in the editor; a skill's menu has **Open**,
  **View**, **Add to Agent**, **Improve with Agent**, **Share with all agents** and **Delete**.

## [0.35.0] - 2026-11-09

### Added

- **Named conversations in History.** An agent renamed in the sidebar names its conversation too
  (every conversation of that pane, also after it moved to another CLI), and History lists it by
  that name: `backend fix · fix the login redirect…`. A conversation's menu in History has
  **Rename…** (an empty name removes it); an open agent running that conversation takes the new
  name. Continuing a named conversation from History gives the agent its name back. Names are kept
  in `state.json` and survive closing the agent, the tab or the project.

## [0.34.0] - 2026-11-09

### Added

- **Settings → Versions and updates** (and `imux versions`): i-mux, tmux and every agent CLI with
  the version installed and the command that updates it (`claude update`, `copilot update`,
  `agy update`, `opencode upgrade`, npm or Homebrew for Codex, the package manager for tmux); a
  letter runs it right there and the list is read again. An older tmux is marked with what a newer
  one adds, and the Settings row says so (`⚠ … (tmux 3.2a is old)`). Where the package manager has
  no newer tmux (Ubuntu 22.04's apt: 3.2a) it says so and points to Homebrew. Nothing is asked of
  the network: each CLI's own updater knows whether a newer version is out.

## [0.33.0] - 2026-11-09

### Changed

- **Closing a project's last agent no longer closes the project.** Its pane stays and says
  "No agents in <project>", with the agents to start there (a key or a click each, a terminal
  too); the sidebar keeps the project and shows "No agents · + to start one", and the + of
  AGENTS starts an agent in that pane. The same happens when the last pane goes another way (a
  terminal's `exit`). Closing the last agent of one of several tabs still closes that tab; the
  × of the last tab and the project's Close still close the project.

### Fixed

- **The + and × of the tab bar work on tmux 3.2 and 3.3** (Ubuntu 22.04 has 3.2a): a click on
  them did nothing there, as they used click ranges only tmux 3.4 has.

## [0.32.0] - 2026-11-09

### Added

- **Drag the panel's edge to make it wider or narrower,** as in the editor. Up to now the panel
  snapped back to its width at once. The width (20-80 columns) is saved in the config
  (`tmux.sidebar_width`) when the drag ends; every tab's panel takes it, new tabs open at it and
  it stays after a restart. A bigger window or a closed agent next to the panel still leave its
  width as it is.

### Changed

- **Source Control shows each changed file's name first, then its folder in gray,** as in the
  editor (`config.py tests/_bdd`). Paths used to be cut at their start (`…_bdd/config.py`,
  `…omation-framework/`), which hid the names. A short row now cuts the folder first, then the
  middle of a long name, so its start and its extension stay (`blim_s…ps.py`).

## [0.31.0] - 2026-11-08

### Added

- **Go to File (Ctrl+P),** the editor's Quick Open: type a few letters of a file's name (the
  letters in order, not necessarily together: `sbrnd` finds `internal/sidebar/render.go`),
  Enter opens it in the editor; `name:42` opens it at line 42. With nothing typed it lists the
  files changed last. Ctrl+P works in every pane, and 📄 in the Files title opens it too;
  `[tmux] quick_open_key_root` changes the key (`""` turns it off). Ctrl+P is then i-mux's in
  the panes: a shell's or OpenCode's previous command is the up arrow.

### Fixed

- After a search result opened a file, the editor lost the first key typed into it: the search
  popup's reader was still waiting on the terminal.

## [0.30.2] - 2026-11-08

### Changed

- On an Intel Mac the installer says that Homebrew builds tmux from source there (10-30 minutes),
  so the wait does not look like a hang.
- Release checks: the Intel macOS job no longer waits 25-50 minutes for Homebrew to build tmux
  (it tests the Intel archive, the installer and PATH), and every check has a time limit.

## [0.30.1] - 2026-11-08

### Fixed

- The explorer's right-click menu opened slowly (about 0.4 s) and showed up behind the panel
  first. On tmux 3.5 and later it opens on the press (about 30 ms), and the sidebar no longer
  redraws an unchanged screen: a dozen redraws went over an open menu each time, and the whole
  sidebar redraws less often everywhere.

## [0.30.0] - 2026-11-08

### Added

- **The explorer's right-click menus are the editor's.** On a file: Open, Open to the Side, Open
  in VS Code, View, Add to Agent, Reveal in Finder / File Explorer (WSL) / Open Containing Folder
  (Linux), Open in Terminal, Select for Compare / Compare with Selected, Cut, Copy, Paste, Copy
  Path, Copy Relative Path, Rename…, Delete (to the Trash, where it can be restored). On a folder:
  New File…, New Folder…, Find in Folder… and the rest; on empty space: also Collapse Folders.
  New, renamed and pasted files are revealed and selected; a taken name gets " copy".
- **Hover:** whatever a click would act on, in every view, lights up under the pointer; the
  explorer's selected file keeps a blue background.
- **Menus take the mouse** on tmux 3.5 and later: an item lights up under the pointer, a click
  chooses it, a click outside closes the menu. On older tmux, a menu item's letter or ↑↓ and
  Enter.

### Fixed

- A project folder with "#" in its name opened popups (files, search, git) in the wrong folder:
  tmux reads a popup's folder as a format.

## [0.29.1] - 2026-11-08

### Fixed

- **OpenCode 1 is reported:** a new OpenCode tab with OpenCode 1 (what its install script and
  npm still give; Homebrew gives 2) dropped to a plain shell without a word. `imux doctor` now
  says so, with the fix: `opencode upgrade --major`. The install hint says so too.

## [0.29.0] - 2026-11-08

### Added

- **Pasting images into any agent.** Copy a screenshot (or image files) and press Ctrl+V in an
  agent's pane, as often as you like: each paste is saved as a new file under `~/.imux/images/`
  (kept 30 days) and the agent gets its path as a bracketed paste, the way a dropped file arrives
  (`@path` for Antigravity). Alt+V and the sidebar's 📎 do the same where the terminal keeps
  Ctrl+V (Windows Terminal). With no image, or outside an agent's pane, Ctrl+V is untouched.
  Reads the macOS clipboard, Wayland (`wl-paste`), X11 (`xclip`) and, from WSL, the Windows
  clipboard. `[paste] images` (a Settings row) turns it off; `[paste] command` brings your own
  reader; `imux doctor` shows the one in use.

## [0.28.0] - 2026-11-08

### Added

- **Notifications** when an agent finishes (after working 10 s or more) or asks you something,
  unless you are looking at it: macOS's notification center, the Linux desktop's (`notify-send`,
  else D-Bus), or, with no desktop (SSH, a server), the terminal's own (OSC 9 for iTerm2, OSC 777
  for Ghostty, WezTerm, kitty, foot and GNOME Terminal). They come with the terminal closed too.
  Settings turns them and their sound on or off; `[notify] command` sends them anywhere.

## [0.27.3] - 2026-11-08

### Fixed

- A wide character (an emoji like ✨, or Chinese / Japanese / Korean text) in a commit subject, a
  file name or an agent name made its row wider than the sidebar: the row wrapped and the rail
  broke. Widths follow the terminal's wide characters now, text is cut by columns, and every row
  is cut to the sidebar's width before it is drawn.

## [0.27.2] - 2026-11-08

0.27.0 and 0.27.1 were tagged, but their builds could not build the release tool (it needs a
newer Go than the runner had); they were never released. This release holds the same changes.

### Added

- **Update from Settings:** "Update i-mux" installs the newest release (or `imux update`). i-mux
  looks once a day whether a newer one is out; then Settings on the rail turns yellow and its
  first row says which version.

### Changed

- **Icons draw everywhere:** the editor's icons are used only when your terminal's font has
  them (Terminal.app, iTerm2 and VS Code with a Nerd Font; Ghostty, WezTerm, kitty); otherwise
  emoji. Before, an installed Nerd Font was enough, and a terminal using another font showed "?".
- The rail says **Settings** (it is 2 columns wider; the default sidebar width is 43).
- The top right of the tab bar is empty: the agents' states and the clock were already in the
  sidebar.
- Releases no longer fail when GitHub's download of the release tool times out (0.24.0, 0.25.0
  and 0.25.1 were never published; their changes are in this release).

## [0.26.1] - 2026-11-08

### Fixed

- Renaming some agents said "no such pane": tmux's prompt turned `%1` in the command into the
  typed name, so panes numbered %1, %10-%19, %100 and up could not be renamed (often a Claude
  pane opened later). Any pane can be renamed now.

## [0.26.0] - 2026-11-08

### Changed

- **Rename from the agent's row only.** The sidebar's Rename button named the window's current
  pane, not the agent you meant (naming Claude could name OpenCode); it is gone. A click on the
  selected agent (or a right-click on any agent) opens its menu with Rename….
- **Pins are in the History list:** "📌 Pin or unpin…" (key `p`) shows the conversations for
  pinning. The agent column lines up (Antigravity no longer shifts the rest), and previews drop
  `<pasted_content>` tags.

## [0.25.1] - 2026-11-08

### Fixed

- A conversation picked in History and continued in another agent went back to the wrong chat:
  choosing its agent again (for example Continue this chat in → Claude) resumed an older chat
  of that agent in the pane. It now resumes the picked conversation, with what happened in the
  other agent since.

## [0.25.0] - 2026-11-08

### Added

- **Settings** (🔧 Config on the rail, `imux settings`, `,` in the sidebar): AI completion in the
  editor, icons, who writes commit messages, what a new agent does after a handoff, what happens at
  a limit, and the config file. A row changes only its line in `~/.imux/config.toml`; sidebars and
  the watcher pick the change up at once.
- **AI completion in the editor**, like Copilot in VS Code: when it is on, files you edit open in
  Neovim with GitHub's copilot.vim, in a profile i-mux keeps (`imux-nvim`; your own Neovim setup is
  not touched). Tab accepts a suggestion, Ctrl+S saves, Ctrl+Q quits. Turning it on installs Neovim
  (Homebrew) and the plugin when missing and offers the one-time GitHub sign-in.

## [0.24.0] - 2026-11-08

### Added

- **Pin conversations in History.** A conversation's menu has Pin to the top (key `t`); pinned
  ones come first, marked 📌, even when they are older than the 50 newest; Unpin puts them back.

## [0.23.1] - 2026-11-08

0.23.0 was tagged, but its build failed on a network error at GitHub; it was never released.
This release holds the same changes.

### Added

- **✨ Commit message suggestions** in Source Control, like the editor's: the agent of the pane
  you work in (or `git.commit_agent`, with `git.commit_model`) gets the staged changes, or with
  nothing staged all of them, in its print mode and writes a one-line message in the style of
  your recent commits. A menu offers Commit, Edit before committing… (your editor), Write another
  and Cancel; nothing is committed without you. It asks once before the changes go to an agent.
  Claude, Codex, Copilot, Antigravity and OpenCode (for example with a free NVIDIA or Groq key).

## [0.22.0] - 2026-11-08

### Changed

- **Buttons you can see and hit.** The sidebar's buttons use the rail's icons: with a Nerd Font the
  editor's own (add, discard, refresh, pull, push, sync, check, branch, chevrons, edit, history,
  search),
  otherwise emoji that every font draws at full size. Each takes at least 3 columns; before, they
  were 1-column signs (⟳ ↶ ⇅ ⌕ + −) in 2-column cells. The tab bar's × takes 3 columns too.

## [0.21.0] - 2026-11-08

### Added

- **Close the side panel from the rail**, as in the editor: a click on the open view's icon
  narrows the sidebar to the rail and gives the agent the room; a click on any view's icon opens it
  again with that view. Each tab keeps its own state.

## [0.20.0] - 2026-11-08

### Added

- **OpenCode is back** as the fifth agent (key `e`), as in 0.18: chats move to and from it with
  their context, it resumes its own sessions, and its sessions are in History. Add an NVIDIA or
  Groq key inside OpenCode with `/connect` (no account needed) and pick the model with `/models`.

### Fixed

- After a round trip (for example Claude → OpenCode → Claude → Codex) the next handoff carried the
  whole "Welcome back" document, instructions included, as the user's last request. It now shows
  what happened meanwhile in the other agent as a short block, and the last request is a real one.
- Reading the handoff file no longer shows up as work in the next handoff ("Files touched", a
  conversation line).

## [0.19.0] - 2026-11-08

### Removed

- OpenCode support (added in 0.18.0). A pane an earlier version started with it shows under its
  id in the sidebar and can be switched to another agent; it is not restored.

## [0.18.1] - 2026-11-08

### Fixed

- With tmux 3.4 (Ubuntu 24.04) a click on the × of the current tab selected the tab instead of
  asking to close it.
- Under a locale that is not UTF-8, the handoff preview and other pages showed `·` and `→` as
  `<C2><B7>` and `<E2><86><92>`.
- A quick click in the sidebar right after another one on a different row (a file just after the
  Source Control icon) was dropped as a double click.

## [0.18.0] - 2026-11-08

### Added

- **OpenCode** as the fifth agent (key `e`): it works with any model endpoint configured in
  OpenCode (OpenAI-compatible APIs, Anthropic, Ollama ...). Chats move to and from it with their
  context, it resumes its own sessions, its sessions are in History, and the limits panel shows its
  recent tokens. `imux doctor` warns when OpenCode cannot run (a state folder owned by root) and
  when `sqlite3`, used to list its sessions, is missing.

## [0.17.0] - 2026-11-08

### Added

- **The editor's icons on the rail** when the terminal has a Nerd Font (`[tmux] icons = "nerd"`,
  or `"auto"`, the default, which picks them when a Nerd Font is installed or the terminal brings
  its symbols: Ghostty, WezTerm, kitty); emoji otherwise.

### Changed

- A line separates the rail from the view. The default sidebar width is 41.

## [0.16.0] - 2026-11-08

### Added

- **Git like an editor's source control:** staged and unstaged changes, + stage, − unstage and
  ↶ discard (asks first) per file and for all, **Commit…** (with nothing staged it commits every
  change), pull / push / sync with ahead and behind counts, a branch menu (switch, new branch) and
  the recent history (click a commit to see it).
- **Editing:** a file opens in your editor (`editor` in the config, else micro, `$VISUAL`,
  `$EDITOR`, nano, vim with the mouse on); right-click a file to view it or open it in VS Code;
  search results open in the editor at the line.
- Search results fold per file (click the file, ← →) and all at once (Tab).

### Changed

- **Bigger rail:** colored icons with their names under them (🤖 Agents, 📁 Files, 🔍 Search,
  🔀 Git, 📊 Limits, ❓ Help); the default sidebar width is 40.
- The mouse wheel scrolls in the file, diff and limits viewers and in the popups.

### Fixed

- Right-click menus in the sidebar no longer close as soon as they open.

## [0.15.0] - 2026-11-08

### Added

- **Activity bar:** a column of icons on the sidebar's left switches its view, as in an editor:
  ✻ Agents, ▤ Explorer, ⌕ Search, ⑂ Source control, and ◔ Limits and ? Help at the bottom. Keys
  `1`–`4` (and `/` for search) when the sidebar has the focus.
- **Explorer:** the project's files as a tree; folders open on click, files open with line numbers
  (`bat` with colors when installed); files changed in git are colored.
- **Search:** the whole project, results grouped by file as you type, the match highlighted;
  Enter opens the file at the line.
- **Diffs like an editor's:** a changed file opens whole, with line numbers, removed lines on red
  and added ones on green, side by side when the window is wide, starting at the first change.

### Changed

- The default sidebar width is 38 columns (the rail takes 3).
- Source control moved from the Agents view to its own view.

## [0.14.0] - 2026-11-07

### Added

- **Copilot's monthly quota in Limits:** a bar with the share of premium requests used, "N of M
  premium requests used" and the reset date, read from Copilot's own session files (the numbers
  of its last reply).

### Changed

- Clearer limit texts: until an agent has answered once, the panel says to send it a message;
  Antigravity, which keeps its quota to itself, shows only limits it hits.

## [0.13.0] - 2026-11-07

### Added

- **Folding sidebar:** click PROJECTS, AGENTS or SOURCE CONTROL to fold or unfold the section; the
  choice is shared by every sidebar.
- **SOURCE CONTROL** in the sidebar: the branch and the changed files with their added and removed
  lines; click a file for its diff. It replaces the "Changes N" button.
- **Plan percentages in Limits:** a bar per window, e.g. `5-hour ███████░░░ 72% · resets 15:00`
  and `weekly`. Claude's come from its own status line: imux starts Claude with a status line for
  that session only (your settings files are not changed; your own status line still shows).
  Codex's come from its session files. Copilot and Antigravity do not report percentages; the
  panel says so. `[limits] claude_statusline = false` turns Claude's off.

### Changed

- Brighter sidebar text and bold section titles.

## [0.12.0] - 2026-11-07

### Added

- **Plain terminals:** the **+** next to Agents, the tab bar's **+**, `prefix c`, `prefix v` and
  `prefix -` now end with **Terminal (shell)**, which opens your shell in the project folder
  without an agent. `imux split shell` and `imux tab shell` do the same.

## [0.11.0] - 2026-11-07

### Added

- **Agent menu:** right-click an agent in the sidebar (or click the one already selected) to go to
  it, **rename** it or **close** it. The name stays when the chat moves to another CLI; an empty
  name brings back the agent's own. Closing the last agent of a tab closes the tab; both ask first.

## [0.10.0] - 2026-11-07

### Added

- **Recent projects reopen as you left them:** the folder picker lists RECENT projects first, with
  their tabs, agents and when you last used them; choosing one brings back its tabs, pane names,
  layout and agents, each resuming its own conversation. Opening a project folder in any other way
  (`imux` in the folder, `imux open`) does the same.
- **Restore last session:** after a restart (when the tmux server went away), the picker offers to
  bring back every project that was open.
- `imux open -d <folder>` opens a project without showing it.

## [0.9.0] - 2026-11-07

### Added

- **Folder picker:** opening a project (the **+** next to Projects, `o`, `imux open`) shows a list
  that narrows as you type: open and recent projects first, then the git repositories in your
  home folder. Type a path starting with `~/` or `/` to browse folders; Tab goes into one.
- `imux` in the home folder asks which project to open instead of making the home folder one.
- **Close projects and tabs:** click the current project (or right-click any) for its menu with
  **Close project…**; the current tab has a **×**; both ask first. `imux close` from the command
  line. The client moves to another open project.

### Fixed

- Clicks on the tab bar's **+** and **×** (and the agent bar) could open a menu that closed at once
  when the mouse button was released after it appeared; they now act on release.
- The tabs after an agent no longer shift when it starts or stops working.

## [0.8.0] - 2026-11-07

### Added

- **Tabs:** a tab bar at the top shows the project's tabs (tmux windows) with their names and
  states; click one to switch, **+** (or `prefix c`) opens a new tab with the agent you pick, and
  `prefix ,` names it. `imux tab <agent>` does the same from the command line. `[tmux] tabs =
  false` keeps the status line at the bottom.

### Fixed

- After an upgrade, the background watcher and the sidebars of running sessions kept running the
  old version. They now restart with the new binary on their own, and the tmux config is
  refreshed.
- The sidebar takes its width back when a bigger terminal attaches.

## [0.7.0] - 2026-11-07

### Changed

- **New sidebar:** **Projects** with a colored letter, branch, a dot for uncommitted changes and
  the most urgent state of their agents; **Agents** of every project grouped by project, each with
  its icon, name, how long ago its state changed and its state; **Continue this chat in** as
  buttons; a toolbar with Rename, Changes (a menu of changed files with their diffs), History,
  Limits and Help. The default width is 34 columns.
- Agents are named after their terminal title when they set one (Claude Code does), unless you
  name them.

### Added

- **Needs you:** an agent that asks a question (a permission prompt, a numbered Yes choice, y/n)
  is marked in the sidebar.
- **Done:** an agent that finished while you looked elsewhere gets a green dot until you look.
- A working agent's spinner turns; it costs no tmux calls.

## [0.6.0] - 2026-11-07

### Changed

- **A switch shows one short message instead of the whole conversation.** i-mux saves the handoff
  in `~/.imux/handoffs` and the new agent gets three lines: who it continues from, a sentence in
  your language, and the file to read. Claude, Copilot and Antigravity get `--add-dir` for that
  folder so reading it asks nothing. The document no longer appears in the process list either.
  `[handoff] deliver = "inline"` restores the old behavior.
- **New sidebar layout:** PROJECTS, AGENTS (cards with name, state and model), CHANGES and MOVE THIS
  CHAT TO (without the agent already in use), separated by space instead of lines; a small toolbar
  (Rename, History, Limits, Help) stays at the bottom. **+ New agent…** opens a pane side by side
  or below, whichever suits the pane's shape.

### Fixed

- Chained handoffs (A → B → C) keep the original request when the middle agent got the short
  message: i-mux follows it back to the saved file.

## [0.5.0] - 2026-11-07

### Added

- **PROJECTS** in the sidebar: every open project with its agents; click an agent to focus it or
  another project to switch to it. **+ Open a project…** (or `imux open <folder>`) opens a folder as
  a project and switches to it.
- **CHANGES** in the sidebar: the branch and the files `git status` lists; click one for its diff.
- **Pane names:** **✎ Name this pane** (or `imux rename <name>`); the name shows in the sidebar and
  the pane border.
- Agents show who makes them (Anthropic, Google, GitHub, OpenAI); headings use plain words.

### Changed

- **After a switch the new agent waits for you.** It confirms in one sentence that it has the
  context instead of starting work (and spending tokens) on its own.
  `[handoff] on_arrival = "continue"` restores the old behavior.

## [0.4.0] - 2026-11-07

### Added

- **Sidebar** on the left of each window, replacing the bottom agent bar as the
  default: the window's panes with their state (working, idle, limited, exited), the agents the
  active pane can continue in, Split right / Split down buttons that ask which agent to start,
  Sessions, Limits and Keys, all clickable, and usable from the keyboard. `prefix b` hides or shows
  it; `prefix v` / `prefix -` split with an agent chooser. It sleeps until something changes (tmux
  hooks and the watcher wake it). `[tmux] sidebar = false` and `agent_bar = true` bring back the old
  bar.
- The watcher records each agent pane's state (`@imux_state`: working or idle).

### Fixed

- A double click on a sidebar button could close the menu it opened and send the next key to the
  sidebar: click actions now wait out tmux's double-click time and a second click is ignored.

## [0.3.0] - 2026-11-07

### Fixed

- **Clicking "Antigravity" on the agent bar did nothing.** Its range `imux:antigravity` is 16 bytes
  and tmux drops ranges over 15; it is now `imux:agy`. A test covers every agent's range.
- **Chained handoffs cut the original request at the user's own `## ` headings** (e.g. a pasted
  brief): reading a handoff back now splits only at its own section headings.

### Changed

- **Handoffs from Antigravity come from its transcript**, not the screen:
  `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript_full.jsonl` gives the
  user and assistant turns, the commands it ran and the files it read, token usage and its task
  list, without terminal decoration or the account e-mail. Switching back to Antigravity resumes
  its own conversation (`agy --conversation <id>`) with only what happened elsewhere.
- `imux limits` shows Antigravity's requests and tokens today.

### Removed

- **Gemini CLI.** Google stopped serving personal accounts in it on 2026-06-18; use Antigravity CLI.
  A config that still names `gemini` loads with a warning.

## [0.2.0] - 2026-11-06

### Added

- **Antigravity CLI (`agy`)** as a fifth agent: Google's successor to Gemini CLI for personal
  Google accounts. Switching to it passes the handoff with `agy -i`. Its conversations are not
  readable files, so a handoff *from* it is rebuilt from the pane's scrollback and carries its task
  list from `brain/<id>/task.md`. It follows Claude in the default order (`a` in the menu).
- `imux doctor` warns when Gemini CLI is set to sign in with a personal Google account, which
  Google stopped serving in Gemini CLI on 2026-06-18, and points to Antigravity CLI or an API key.
- The release smoke tests now run for every release (they were never triggered for v0.1.0).
- The watcher recognizes Gemini CLI's "no longer supported for Gemini Code Assist for
  individuals" sign-in error and offers to continue in another agent.

## [0.1.0] - 2026-11-06

First release (v0.1 and the MVP). Install with one line on macOS, Linux and WSL:
`curl -fsSL https://raw.githubusercontent.com/hamzayogurtcuoglu/i-mux/main/install.sh | sh`.

### Added

- **Handoff between agent CLIs** (Claude Code, Gemini CLI, GitHub Copilot CLI, Codex CLI): parsers
  for each CLI's session files and a budgeted markdown handoff (original request, task list, files
  touched, repository state, condensed conversation, where it stopped) with best-effort secret
  redaction. `imux handoff [--print]` works without tmux.
- **Workspace in tmux** on a private socket (`tmux -L imux`): `imux [agent]`, `imux attach`,
  `imux ls`, `imux split`, pane labels, and a drop back to the shell when an agent exits.
- **Switching from the UI:** the pane menu (`Ctrl+\`, `prefix a`, right-click on a border), the
  clickable agent bar (tmux ≥ 3.4), and the session picker (`prefix S`) to continue any earlier
  conversation of the project, natively or in another agent. `imux switch` from the command line.
- **Native resume-back:** returning to an agent that already ran in a pane resumes its own session
  with a short "while you were away" delta; a resume that fails falls back to a new session with
  the full handoff.
- **Limit watcher:** detects usage-limit messages on agent screens and, per `on_limit`, asks
  (`ask`), switches (`auto`) or only shows them (`off`); limits appear in the status bar, the agent
  bar and pane borders.
- **`imux limits`:** limits seen on screen and local usage per agent (`--json`).
- **Agent bus:** `imux panes`, `read`, `send`, `wait` and `snippet` let agents work together,
  with sender tags, rate and size limits and an optional confirmation menu.
- `imux doctor`, `imux config init|path|show`, `imux sessions`, `imux pick`.
- Distribution: GoReleaser builds for macOS and Linux (amd64, arm64), `install.sh`, a Homebrew
  formula, and a release smoke test.
