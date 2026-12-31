# i-mux: Task plan

> Companion to [ARCHITECTURE.md](ARCHITECTURE.md). Section references (§N) point there;
> open questions are `Q1`…`Q29` in ARCHITECTURE §20.
> Last updated 2026-12-19. M0–M45 come first, in order; then the newer milestones, newest first
> (M188 down to M40). See **What's next** for the open tasks in the order planned.

## What's next (updated 2026-12-25)

M172 (`imux keys`) is released in 0.106.0, with the Browse and Telegram plugins; M173's
`in = "here"` in 0.107.0, with Browse 0.2.0 (an agent drives it); M174 (a plugin says how it
is used, its icon on the rail) in 0.108.0; Browse's pictures as sixel (T173.4) in 0.109.0; M175
(agents find Browse among their tools) in 0.110.0; M176 (Browse drawn right with sixel, its rail
icon in the nerd theme) in 0.111.0, with Browse 0.3.3; M177 (Browse is Termium) with Browse
0.4.0, M178 (a slow terminal never freezes i-mux) in 0.111.1; M179 (agents and projects sorted with the
mouse) in 0.112.0; M180 (Ctrl+click opens a link) in 0.113.0; M181 (Ctrl+Z never closes an agent) in 0.113.1; M182 (an agent's own title names it) in 0.113.2; M183 (a full-screen agent scrolls on the phone) in 0.113.3 to 0.113.6. M184 (the phone names an agent by its own title) in 0.113.7. M185 (a stale weekly limit is never a year long) in 0.113.8. M186 (a linked window survives a short drop) and M187 (every handoff gets a file of its own) in 0.113.9. T186.2 (a linked window's first output is never held) in 0.113.10. M188 (limits per account, money and percentages, on the phone too) in 0.114.0. T188.5 (money patterns only on the agent's own lines) and M189 (files made inside i-mux as in the user's terminal) in 0.114.1. M190 (an environment in use is not deleted) in 0.114.2. M192's T192.1–T192.3 (Files download, upload and take dropped files) in 0.115.0. T192.5 (a drop on a linked computer's window sends the files there) in 0.116.0. M193 (the phone app takes a message by voice) in 0.117.0, T193.2 (tap to talk) in 0.117.1, M194 (the Commander: say what you want, it does it with your agents after you approve) in 0.118.0, M195 (the Commander's Computer mode: one window, every step approved) in 0.119.0, M196 (a long message from the phone is pasted, never lost) in 0.119.1, M197 (Computer mode lists every open window) in 0.119.2. The open tasks, in the order the owner and
the agents plan to take them:

0. **The owner's checks:** T165.2 (the small pairing code on a phone), a linked computer's
   window seen from the Mac (M171), the Telegram plugin with a real bot, and Browse's pictures
   as sixel in Windows Terminal (T173.4, M176: the page whole, the pictures where they belong).
1. **A linked computer's window answers sooner:** T170.5 once `imux peer ping` and use say how
   much is left.
2. **M164, the owner's request of 2026-12-11:** a guest agent beside another project's
   (T164.1–T164.4, T164.6; the board, T164.5, decided once they are in use).
3. **Worktrees, small:** T122.8 (unused worktrees cleaned up), T122.9 (a branch named from its
   task).
4. **Worktrees, ready:** T122.1 (setup, copied files, a port per worktree).
5. **Pull requests and CI:** T122.4.
6. Then, to be picked: Second opinion (T110.4–T110.6), Recipes (T110.7–T110.8), Broadcast
   (T110.9–T110.10), T122.3 (an agent starts another), T134.2 (moving a pane without the mouse),
   T115.5–T115.6 (the phone's notifications through the relay), T122.6 and T122.7 (agents in a
   box, on a server).

The owner's checks (USER): T105.3 (signing certificates), T124.9 (the relay on its own domain),
T115.7 (a real phone through a real relay), T112.5 and T114.3 (real CLIs), T90.10 (Windows), and
the old T1.16, T2.13, T6.1, T9.6.

**Hard requirement:** the user switches a conversation between agents **directly from the UI**,
with one click on the agent bar or one keystroke in the menu. The CLI is secondary. Every
milestone up to v0.1 serves this.

## Conventions

- **Sizes:**
  - **S** ≤ half a day
  - **M** 1–2 days
  - **L** 3–5 days

  Split anything bigger.
- **Task format:** `- [ ] **ID Title** · size · deps`, followed by acceptance criteria (AC).
  A task is done when every AC holds and CI is green.
- **Definition of done (every task):**
  - code has `go vet` / lint clean, with tests in the same PR;
  - UI strings go through `internal/i18n`;
  - no real user data in tests or fixtures;
  - no network access in tests;
  - no real agent CLI is launched by tests.
- **Manual (USER) tasks** need real agent CLIs or a real terminal, and may spend the user's quota.
  The user runs them. Their results update ARCHITECTURE §20/§21.

## Decisions needed before or during M0

| Ref | Decision | Default if not decided |
|---|---|---|
| Q23 | Final name, GitHub owner / Go module path, license, Homebrew tap name | **Decided:** binary `imux`, module `github.com/hamzayogurtcuoglu/i-mux`, MIT license, tap `hamzayogurtcuoglu/homebrew-tap` |
| Q5 | Copilot todos: optional `sqlite3` CLI vs pure-Go SQLite driver | **Decided:** optional `sqlite3` CLI (no driver in the binary) |

## Milestones at a glance

| Milestone | Outcome | Est. |
|---|---|---|
| M0 | Repo, CI, config/state/i18n foundations | ~4 d |
| M1 | All four session parsers + `imux handoff --print` / standalone handoff (F5) | ~3 wk |
| M2 | tmux workspace + **switching from the UI**: clickable agent bar, pane menu, session picker (F1 manual, F3, F6) | ~3 wk |
| **v0.1** | **= M0 + M1 + M2: the user switches a pane's conversation to another agent from the UI, with context** | |
| M3 | Watcher, limit detection, `ask`/`auto`/`off`, limit markers in the agent bar (F1 auto, F2 part 1) | ~1.5 wk |
| **MVP** | **= M0 + M1 + M2 + M3** | |
| M4 | `imux limits` panel (F2 part 2) | ~4 d |
| M5 | Agent bus (F4) | ~1 wk |
| M6 | Native resume-back with delta handoff (D4) | ~1 wk |
| M7 | GoReleaser, install.sh, Homebrew tap | ~4 d |
| M8 | README and docs | ~4 d |

Critical path to v0.1 (UI switching):
T0.2 → T1.1 → T1.2 → T1.5 → T1.12 → T1.14 → T2.1 → T2.4 → T2.6 → T2.8 → T2.8a → T2.8b → T2.8d.

Critical path to the MVP: the v0.1 path → T3.3 → T3.4 → T3.5.

**Acceptance for v0.1:** in a running i-mux workspace, the user clicks "Gemini" on the agent bar
(or presses `Ctrl+\` `g`) while Claude is running. The same pane restarts with Gemini, which
received the handoff, and the agent bar shows "▶ Gemini". The same works from the session picker
for an older conversation. No command is typed.

---

## M0: Repo and CI skeleton

- [x] **T0.1 Record project decisions (Q23)** · S · deps: none
  - AC: the module path, license and tap name are written into ARCHITECTURE §20 (Q23 closed).
  - AC: `LICENSE` file added.
- [x] **T0.2 Go toolchain and CLI skeleton** · S · deps: T0.1
  - `brew install go`, then `go mod init`. Set the `go` directive to the current stable release.
  - Add `cmd/imux/main.go` and the `internal/cli` dispatcher (stdlib `flag`).
  - AC: `go build ./...` succeeds with `CGO_ENABLED=0`.
  - AC: `imux version` prints version, commit and date injected via `-ldflags`.
  - AC: `imux help` lists the commands. Unknown command → exit code 2 with help.
  - AC: the only third-party module in `go.mod` is `github.com/BurntSushi/toml` (D13).
- [x] **T0.3 `internal/paths`** · S · deps: T0.2
  - AC: `IMUX_HOME` overrides `~/.imux`.
  - AC: umask is set to 077 at startup; directories are created 0700 and files 0600. A test asserts the modes. (D215 since: no umask; the modes alone.)
- [x] **T0.4 `internal/config` (TOML)** · M · deps: T0.3
  - Built-in defaults (§16), merging of user values, validation, plus `imux config init|path|show`.
  - AC: unit tests cover defaults only, partial overrides, per-agent overrides, and an unknown key (warning).
  - AC: an invalid RE2 regex is rejected with its line number. `{prompt}` may appear at most once per template.
  - AC: `config init` writes a commented file and refuses to overwrite it without `--force`.
  - AC: `config show` prints the effective merged config.
- [x] **T0.5 `internal/i18n`** · S · deps: T0.2
  - AC: `T(key, args...)` works with an `en` catalog. Locale comes from config `locale`, then `IMUX_LANG`, then `LANG`.
  - AC: a test fails if code uses a key that is missing from the `en` catalog.
- [x] **T0.6 `internal/state`** · S · deps: T0.3
  - AC: `state.json` writes go temp file → fsync → rename, under `flock(state.lock)`.
  - AC: a test with two concurrent writer processes never produces corrupt JSON or lost updates.
  - AC: unknown top-level fields survive a read-modify-write. A `version` field is present.
- [x] **T0.7 Build tooling** · S · deps: T0.2
  - AC: the Makefile (or justfile) has targets `build`, `test`, `e2e`, `lint`, `bench`, `fuzz-short`.
  - AC: the golangci-lint config enables vet, staticcheck, errcheck, gofumpt and misspell.
- [x] **T0.8 GitHub Actions CI** · M · deps: T0.7
  - AC: lint and `go test -race ./...` run on `ubuntu-latest` and `macos-latest`.
  - AC: an e2e job installs tmux (apt / brew) and runs `go test -tags e2e ./e2e/...`. It is a placeholder until M2.
  - AC: the job fails if the stripped binary exceeds 15 MB.
- [x] **T0.9 Test infrastructure and fixture privacy guard** · S · deps: T0.2
  - AC: `internal/testutil` provides a temp `IMUX_HOME`, fake agent homes and a frozen clock.
  - AC: `scripts/check-fixtures.sh` fails if `testdata/` contains `/Users/` or a `/home/` path other than `/home/test`.
  - AC: it also fails on real-looking secrets (same regexes as T1.11) or email addresses. It runs in CI.

## M1: Session parsers and `imux handoff --print`

Earliest standalone value: works without tmux (F5).

- [x] **T1.1 Session model and Provider interface** · S · deps: T0.2
  - AC: the types from §6 live in `internal/session`, with a registry `session.Providers()`.
  - AC: the doc comments state the "never panic, warnings instead" contract.
- [x] **T1.2 `session/jsonl` bounded reader** · M · deps: T1.1
  - Head window, tail window (starting at the first full line), reverse line scanner, per-line size cap.
  - AC: tests cover window boundaries that split a line, CRLF, an empty file, and a final line
    without a newline (file being written).
  - AC: a 17 MiB line is skipped with a warning.
  - AC: the benchmark reaches ≥ 100 MB/s tail scan on the dev machine.
- [x] **T1.3 `internal/agent` registry and binary resolution** · M · deps: T0.4, T0.6
  - IDs, display names, install hints, default templates (§7.5), and `{prompt}/{id}/{uuid}` expansion.
  - Resolution uses `LookPath` and captures `PATH` into the bin cache (§9.1).
  - AC: config `bin` overrides win. A symlinked binary keeps its *unresolved* dir for `PATH` prepend.
  - AC: version probing (`<bin> --version`, 5 s timeout, the whole process group killed on timeout) is cached in state and **never** run with a prompt.
  - AC: table tests cover template expansion, including a prompt containing quotes, newlines and `$()`.
- [x] **T1.4 `handoff/clean`** · S · deps: T1.1
  - AC: data-driven tag stripping (§7.1 list).
  - AC: `<command-name>`/`<command-args>` become `/name args`.
  - AC: a `<task-notification>` becomes a one-line notice.
  - AC: middle truncation is rune-safe (tests with Turkish `ğüşıöç` and emoji at the cut points), with an omitted-count marker.
- [x] **T1.5 Claude provider** · L · deps: T1.1, T1.2, T1.4
  - Find: by id, by encoded cwd, fallback scan by `"cwd"`; honors `CLAUDE_CONFIG_DIR`.
  - Load: implements every rule in §7.1.
  - AC: synthetic fixtures and tests cover:
    - string and block content;
    - consecutive one-block assistant lines merged by `message.id`;
    - usage counted once per `message.id`;
    - sidechain and meta lines skipped;
    - both error shapes excluded from entries, with shape 1 captured in `Errors`;
    - compaction with and without `preservedMessages`, with the summary several lines after the boundary;
    - the latest `TodoWrite` wins;
    - slash commands and `<local-command-stdout>` dropped;
    - `<synthetic>` model ignored;
    - unknown line types and malformed JSON lines counted in `Warnings`;
    - chained-handoff first message detected.
  - AC: the `FuzzClaudeLoad` fuzz target runs 60 s in `fuzz-short` without panics.
- [x] **T1.6 Gemini provider** · M · deps: T1.1, T1.2
  - Project-id resolution: `projects.json`, then sha256 dir, then `.project_root` scan.
  - Parsers for `.json` and for `.jsonl` (header + `$set` patches + bare message lines, keyed by id).
  - AC: fixtures cover both directory layouts and both file formats.
  - AC: `toolCalls` map to `ToolCall` (status `error` → `Failed`).
  - AC: `info`/`warning` messages become notices; `error` messages go to `Errors`.
  - AC: string vs `[{text}]` content handled; non-text parts become `[attachment]`.
  - AC: a fuzz target exists.
- [x] **T1.7 Copilot provider** · M · deps: T1.1, T1.2
  - `workspace.yaml` top-level scalar reader, events parser, `toolCallId` → success mapping,
    `report_intent` skipped, todos via optional `sqlite3` CLI (Q5).
  - AC: the fixture covers every event type in §7.3.
  - AC: a session dir without `events.jsonl` is skipped by Find.
  - AC: a missing `sqlite3` gives a warning only.
  - AC: `cwd` comes from `workspace.yaml`, else from `session.start.data.context.cwd`.
  - AC: a fuzz target exists.
- [x] **T1.8 Codex provider** · M · deps: T1.1, T1.2
  - Find: date-directory walk newest first with early stop (by `--since`), matching cwd from
    `session_meta`; honors `CODEX_HOME`.
  - AC: the transcript comes from `response_item` only (an `event_msg` duplicate test proves no doubles).
  - AC: `<environment_context>` / `<user_instructions>` user messages are skipped.
  - AC: JSON-string `arguments` are decoded; argv `command` arrays are handled.
  - AC: `token_count.rate_limits` is parsed when present and ignored when absent.
  - AC: a fuzz target exists.
- [x] **T1.9 `handoff/toolsum`** · M · deps: T1.1
  - AC: table-driven tests over the §8.4 rules, using each agent's real tool names:
    - Claude: Bash, Read, Edit, Write, Grep, Glob, WebFetch, WebSearch, TodoWrite, `mcp__srv__tool`;
    - Gemini: the §7.2 list;
    - Copilot: view, rg, bash, create, edit, report_intent;
    - Codex: `shell` argv, apply_patch headers.
  - AC: `FileActivity` classification is correct, failed calls are suffixed, and paths are shown relative to cwd.
- [x] **T1.10 `internal/gitinfo`** · S · deps: T0.2
  - AC: branch, `status --short` (capped at 40 lines plus "+N more") and `diff --stat` (capped at 25).
  - AC: a 2 s timeout per git call. A non-repo and a missing git binary both return a typed result, not an error.
  - AC: tests use a temp repo created in the test.
- [x] **T1.11 `handoff/redact`** · S · deps: T0.2
  - AC: positive and negative tests per pattern (§8.5). Ordinary identifiers such as `skip`, `sk_test_var` and `AKIAlike` in prose are not mangled.
  - AC: output is `[REDACTED:<kind>]`.
- [x] **T1.12 Handoff builder** · L · deps: T1.4, T1.9, T1.10, T1.11
  - Sections, budget allocator (§8.3), newest-first Conversation fill, omitted counts, chained
    carry-over, reason line, delta mode, argv byte guard.
  - AC: golden files (`-update` flag) cover: short session, long session (truncation), compacted
    session, chained handoff, chain of a chain (original request preserved), delta mode, empty
    transcript, and a non-git cwd.
  - AC: property tests (random sessions) show:
    - the rune count is ≤ `budget_chars` and the UTF-8 byte length is ≤ `max_arg_bytes`;
    - line 1 is always the marker; output is valid UTF-8;
    - output is deterministic for a fixed clock.
- [x] **T1.13 `internal/launch` core** · S · deps: T1.3
  - LaunchSpec → argv/env, argv-size check, `syscall.Exec`.
  - AC: argv is never passed through a shell. `PATH` is prepended correctly.
  - AC: a spec over `max_arg_bytes` is rejected before exec.
- [x] **T1.14 `imux handoff` and `imux sessions` commands** · M · deps: T1.5–T1.8, T1.12, T1.13
  - AC: flags as in §13.
  - AC: the file is written to `handoffs/` with mode 0600; `--print` writes to stdout and warnings to stderr.
  - AC: without `--print`, the target CLI is exec'd in the current terminal (F5); in tests it is a fake agent.
  - AC: `--from` defaults to the newest session of any agent for the cwd.
  - AC: `imux sessions` lists agent, id, updated time, size and a first-request preview (40 chars).
  - AC: handoffs older than `keep_days` are pruned at most once a day.
- [x] **T1.15 Large-fixture generator and benchmarks** · S · deps: T1.5, T1.12
  - AC: `scripts/gen-large-fixture` creates a synthetic 64 MB Claude session at test time; it is not committed.
  - AC: `imux handoff --print` on it takes < 1 s with peak RSS < 80 MB (§17).
- [ ] **T1.16 (USER) Quality review on real data** · S · deps: T1.14
  - The user runs `imux handoff --print --from claude` (and gemini/codex) on their own sessions
    and judges whether the result is usable. Nothing is committed from this.
  - AC: findings are filed as issues, and parser or budget tweaks are made.

## M2: tmux workspace and manual switch

- [x] **T2.1 `internal/tmux` wrapper** · M · deps: T0.2
  - Socket and config flags (`IMUX_TMUX_SOCKET`), command batching with `;`, delimiter-based
    output splitting, typed errors (no server / no session / no pane), version parsing.
  - A **command recorder** (`IMUX_TMUX_RECORD=<file>`) is used by tests.
  - AC: unit tests use a fake runner. An integration test runs against a real tmux on a random socket.
- [x] **T2.2 tmux.conf generator** · M · deps: T2.1, T0.4
  - AC: the golden test matches §9.2. The file is regenerated only when its content hash changes, and the
    running server reloads via `source-file`.
  - AC: `tmux -L <test> -f <generated> start-server` loads without errors on CI tmux versions (≥ 3.2).
  - AC: the user's `tmux.local.conf` is sourced last.
- [x] **T2.3 `imux __exec <spec>`** · S · deps: T1.13
  - AC: the spec file is deleted after reading.
  - AC: `IMUX_PANE`, `IMUX_AGENT` and `PATH` are set.
  - AC: e2e: the fake agent receives byte-exact argv, including quotes, newlines, `$()`, backticks and Turkish text.
- [x] **T2.4 Start and attach** (`imux [agent]`, `imux attach`, `imux ls`) · M · deps: T2.1–T2.3, T1.3
  - Session naming (§13), pane options (§9.4), `remain-on-exit on`, and a pre-assigned Claude `--session-id`.
  - Bin cache refresh, `__watch ensure` (a no-op until M3), exec into `tmux attach`.
  - AC: e2e shows the pane options are set and the fake claude got `--session-id <uuid>`.
  - AC: a second `imux` in the same cwd attaches instead of creating a new session.
  - AC: inside i-mux, `imux gemini` opens a new window.
- [x] **T2.5 Pane trail and session discovery for a pane** · M · deps: T2.4, T1.5–T1.8
  - AC: trail JSON is capped at 10 entries.
  - AC: discovery order is pre-assigned id → newest file with mtime ≥ `@imux_start` and matching cwd →
    exclude files claimed by other panes' trails.
  - AC: e2e with two fake-claude panes in the same cwd resolves each correctly.
- [x] **T2.6 `imux switch`** · M · deps: T2.5, T1.12
  - AC: `@imux_lock` blocks a concurrent second switch (with a message).
  - AC: the source is parsed and the handoff file written **before** `respawn-pane -k`. A parse or write
    failure leaves the old agent running.
  - AC: options and trail are updated, and a `display-message` reports the result.
  - AC: e2e: fake claude → fake gemini; the gemini argv contains the handoff with the marker and the expected sections.
- [x] **T2.7 `inject = "paste"` mode** · S · deps: T2.6
  - AC: waits for the screen to be stable (1.5 s, max 20 s), then `load-buffer` + `paste-buffer -p -d` + Enter.
  - AC: e2e: the fake agent reading stdin receives the full document.
  - AC: the prompt does not appear in argv.
- [x] **T2.8 Menu (`__menu`) and key bindings** · M · deps: T2.6, T2.2
  - AC: items follow §9.3. Not-installed agents are disabled; limited agents get the suffix.
  - AC: the recorder shows the expected `display-menu` arguments.
  - AC: the preview popup and the limits popup item are wired (limits shows "coming soon" until M4).
  - AC: Close pane works.
  - AC: menu latency is < 100 ms p95 (§17), measured in e2e.
- [x] **T2.8a Agent bar (clickable second status line)** · M · deps: T2.2, T2.8
  - Generate `status-format[1]` (§9.3) from `order` and the bin cache, with `#[range=user|imux:<x>]` regions.
    Add the `MouseDown1Status` binding that falls back to `switch-client -t =` for other ranges.
  - AC: golden test of the generated format.
  - AC: every range argument is ≤ 15 bytes (a test enforces it).
  - AC: the active pane's agent is highlighted by tmux formats alone; changing focus runs no i-mux process (recorder shows none).
  - AC: not-installed agents are dimmed; `@imux_lim_<agent>` markers render next to the names.
  - AC: with `tmux.agent_bar = false` there is a single status line and no binding.
  - AC: at 80 columns the overflow rule (Q29) applies.
- [x] **T2.8b `imux __click`** · S · deps: T2.8a, T2.6
  - AC: `imux:<agent>` → `switch` in-process for an installed, non-limited agent.
  - AC: a limited agent → a confirm menu; a not-installed agent → an install hint.
  - AC: `imux:cur` / `imux:menu` → pane menu; `imux:sessions` → picker.
  - AC: a plain-shell pane starts the agent there, with context from the trail if available.
- [x] **T2.8c Session picker (`__menu --sessions`, `__menu --session`, `imux pick`, `prefix S`)** · M · deps: T2.8, T1.5–T1.8
  - AC: shows up to 9 rows per page across installed agents for `@imux_cwd`, newest first, with "More…" paging.
  - AC: the preview is the first user request, cleaned, one line, 40 characters.
  - AC: the second-level menu offers resume (own agent, if supported), continue in other agents
    with context, preview, and new-pane variants.
  - AC: `imux switch --from-session <agent>:<id>` builds the handoff from the picked conversation.
  - AC: < 150 ms p95 with 50 synthetic candidate files (§17).
- [x] **T2.8d UI e2e: real client, simulated keys and clicks** · M · deps: T2.8a–T2.8c
  - The test starts a pty-backed `tmux attach` client on the test socket at a fixed size (e.g. 120×40).
    It writes key bytes (`Ctrl+\` = `0x1c`, then `g`) and SGR mouse sequences
    (`ESC[<0;X;YM` / `ESC[<0;X;Ym`) at the computed column of "Gemini" on the agent bar.
  - AC: the click switches the fake-claude pane to fake-gemini, whose argv log holds the handoff.
  - AC: the key path does the same.
  - AC: right-click on a border opens the menu for *that* pane (Q28).
  - AC: picker → row → "Continue in Codex" launches fake-codex with a handoff built from the picked session.
- [x] **T2.9 `imux split`** · S · deps: T2.4
  - AC: `-h`/`-v`, same cwd, pane options set, and the label shows in the border.
- [x] **T2.10 Pane-died handling** · M · deps: T2.4
  - AC: an agent exit falls back to the login shell in `@imux_cwd` with `@imux_agent` cleared and the trail closed.
  - AC: `on_exit = "close"` kills the pane instead.
  - AC: `@imux_fallback` + exit within 10 s with status ≠ 0 respawns from the fallback spec. M6 uses this; it is tested here with a fake agent.
- [x] **T2.11 Scrollback fallback transcript** · S · deps: T2.6
  - AC: when no session is found, the handoff uses `capture-pane -S -3000 -J` text, marked as
    reconstructed, and the user is notified.
  - AC: e2e with a fake agent that writes no session file.
- [x] **T2.12 `imux doctor`** · M · deps: T2.2, T1.3
  - AC: it checks:
    - tmux presence and version (≥ 3.2), and the `tmux-256color` terminfo;
    - each agent: installed, path and version, and an "outdated" hint (e.g. Claude 1.0.x);
    - nvm `PATH` issues and `~/.imux` permissions;
    - watcher status, and whether the imux binary path is writable by others.
  - AC: it prints key hints (VS Code `Ctrl+\`). Exit code is non-zero on a hard failure.
  - AC: it never launches an agent with a prompt.
- [ ] **T2.13 (USER) Manual terminal checklist** · S · deps: T2.8
  - Covers Q1 (`Ctrl+\` in VS Code, iTerm2, Terminal.app, Ghostty), Q27 (clicking the agent bar
    and menus with the mouse in the same terminals), Q29 (layout at 80 columns),
    Q20 (Shift+Enter in Claude and Gemini), Q19 (first-run dialogs keep the prompt) and
    Q22 (switch mid-session loses nothing visible).
  - AC: results are recorded in ARCHITECTURE §20/§21. Defaults change if needed (e.g. key, inject mode).
- [x] **T2.14 M2 e2e suite** · L · deps: T2.3–T2.11
  - AC: covers start, attach, split, manual switch (argv and paste), menu items, pane-died fallback and
    scrollback fallback, on Linux and macOS CI.

## M3: Watcher and limit-triggered switch

- [x] **T3.1 Limit pattern sets** · S · deps: T0.4
  - AC: the §10.1 defaults have `limit` / `warn` / `ignore` severities.
  - AC: config can add patterns or replace the defaults.
  - AC: tests run real-world strings against each severity, including Claude's ` ∙ ` separator and the Opus fallback (ignore).
- [x] **T3.2 Reset-time parser** · M · deps: T0.2
  - AC: table tests cover:
    - `∙ resets 3pm`, `resets 3:45pm (Europe/Istanbul)`, `reset at 15:00`;
    - the legacy `|<epoch>` form;
    - `resets Nov 8, 9am`, `try again in 2 days 3 hours`;
    - rollover past midnight and a DST transition;
    - unparseable text → zero value.
  - AC: `time/tzdata` is embedded. A fuzz target exists.
- [x] **T3.3 Watcher lifecycle** · M · deps: T0.6, T2.1
  - AC: `__watch run|ensure|stop|status`.
  - AC: the singleton uses a pidfile `flock`; `ensure` either starts the daemon (`Setsid`, detached stdio) or sends SIGUSR1.
  - AC: the watcher exits 0 when the i-mux server is gone.
  - AC: `watch.log` rotates at 1 MB.
  - AC: e2e: killing the server ends the watcher within one tick; a second `ensure` does not start a second watcher.
- [x] **T3.4 Tick and detector** · M · deps: T3.1, T3.3
  - Batched list and capture, hash skip, ANSI strip, grace, seen-set, cooldown, idle back-off when detached.
  - AC: unit tests with a fake tmux runner assert ≤ 2 execs per tick and 0 captures when no client is attached.
  - AC: grace, seen and cooldown behave as in §10.
- [x] **T3.5 Actions (`ask` / `auto` / `off`)** · M · deps: T3.4, T2.6, T2.8
  - AC: `ask` shows `display-menu` on the right client (the one showing the session, else the most recently
    active one) with a title containing the reset time.
  - AC: `auto` picks the first installed, non-limited agent in `order`.
  - AC: `off` notifies only. If every agent is limited, it notifies only.
  - AC: the `state.json` limit record follows §15.
- [x] **T3.6 Status bar and pane flag** · S · deps: T3.4
  - AC: `@imux_status` and `@imux_flag` are set only when they change. Expired limits are cleared on the next tick.
  - AC: `warn` shows `◐`.
- [x] **T3.7 Switch reason from the session** · S · deps: T1.5, T2.6
  - AC: a manual switch whose source's last `APIError` is limit-like reports reason "limit" in the handoff.
- [x] **T3.8 M3 e2e** · L · deps: T3.5, T3.6
  - The fake agent prints a limit line after 3 s.
  - AC: `auto`: the fake target's argv holds a handoff whose reason mentions the limit and reset time.
  - AC: `ask`: the recorder shows the expected `display-menu`. A real attached client (pty) on the test socket
    shows the menu (Q24).
  - AC: a limit line printed within the grace period → no action. A repeat line → no second prompt (seen-set + cooldown).
  - AC: the status bar shows the limit, which clears after expiry (with a fake clock).
- [x] **T3.9 Performance measurement** · S · deps: T3.8
  - AC: `scripts/measure-watch.sh` reports max RSS and mean CPU for both the attached and detached cases.
  - AC: the numbers are recorded in `docs/PERF.md` and are within §17. If not, an issue with the control-mode plan exists (Q21).
- [x] **T3.10 The sidebars bring a dead watcher back** · S · deps: T3.3, T10.1; D86
  - The watcher can die with the tmux server living on (an `imux quit` that stopped it before
    failing to close the server, a crash), and a client that stayed attached runs `client-attached`
    never again: every sidebar checks the watcher's lock every 15 s (`IMUX_WATCH_CHECK`) and at
    startup, and starts the watcher when it finds it gone.
  - AC: `NewWindow` ensures the watcher, as Start, Restore and attach do.
  - AC: e2e: a watcher killed with the server alive comes back on a sidebar's check with a new pid.

### ── MVP cut (M0–M3) ──

At this point the core story works end to end: start agents in i-mux, see limits in the status bar,
get the "continue in …" prompt, and switch manually or automatically with context, in the same pane.

## M4: Limits panel

- [x] **T4.1 Claude 5-hour usage** · M · deps: T1.2, T1.5
  - AC: files modified in the window are reverse-scanned until timestamps fall outside it.
  - AC: usage is deduped by `message.id`.
  - AC: the 64 MB fixture is handled in < 300 ms.
- [x] **T4.2 Gemini usage today** · S · deps: T1.6
  - AC: requests and tokens across all project dirs with chats modified today, in the local time zone.
- [x] **T4.3 Copilot premium requests this month** · S · deps: T1.7
  - AC: per session, the latest `session.shutdown` or `session.usage_checkpoint` total, summed per calendar month.
- [x] **T4.4 Codex rate limits** · S · deps: T1.8
  - AC: shows the newest `rate_limits` (percentages and resets) when present, otherwise "n/a (update Codex)".
- [x] **T4.5 `imux limits` rendering** · S · deps: T4.1–T4.4, T3.6
  - AC: table output, `--json` (schema documented) and `--pager`.
  - AC: the tmux popup is wired into the menu.
  - AC: the CodexBar hint appears in the footer.

## M5: Agent bus

- [x] **T5.1 Target resolution and `imux panes`** · M · deps: T2.1
  - AC: `%N` or an agent name, resolved in the caller's session first, then server-wide. Ambiguity → error listing the candidates.
  - AC: idle/busy and "seconds since change" come from two captures 1 s apart, or from the watcher's
    hash timestamps when it is running.
  - AC: `--json` is supported.
- [x] **T5.2 `imux read`** · S · deps: T5.1
  - AC: `-n` lines, ANSI stripped, wrapped lines joined (`-J`).
- [x] **T5.3 `imux send`** · M · deps: T5.1
  - AC: the sender prefix comes from `TMUX_PANE` / `IMUX_AGENT`.
  - AC: a 0600 temp file → `load-buffer` → `paste-buffer -p -d` → Enter.
  - AC: guards per §12 (enabled, size, rate, no self-send, i-mux socket only); `--wait-idle`; `bus.confirm` menu.
- [x] **T5.4 `imux wait`** · S · deps: T5.1
  - AC: exit 0 when idle, 124 on timeout. `--print` outputs the final screen.
- [x] **T5.5 `imux snippet`** · S · deps: T5.3, T5.4
  - AC: prints CLAUDE.md, GEMINI.md and AGENTS.md variants.
  - AC: a test asserts that no code path writes to those files.
- [x] **T5.6 M5 e2e and sandbox check** · M · deps: T5.1–T5.4
  - AC: two fake agents exchange messages, including a multi-line one received intact.
  - AC: the rate limit stops a ping-pong loop.
  - AC: (USER) Q18: whether a sandboxed Codex/Gemini can call `imux send` is recorded.
  - Status (2026-11-06): the automated part is done; the Q18 sandbox check is still open (USER).

## M6: Native resume-back with delta handoff

- [ ] **T6.1 (USER) Verify resume semantics** · S · deps: none (can run any time)
  - Covers Q2 (Gemini `--resume <uuid> -i`), Q6 (Claude 2.x `--resume <id> "<prompt>"`, append vs
    fork), Q14 (Codex `resume <id> "<prompt>"`), Q3 (Copilot flags).
  - AC: the §7.5 template table is updated with the results.
- [x] **T6.2 Delta builder over multi-hop trails** · M · deps: T1.12, T2.5
  - AC: for a trail `A → B → C → A`, the delta concatenates B and C entries after A's end.
  - AC: the delta budget applies. An empty delta means resume without a prompt.
- [x] **T6.3 Resume launch path** · M · deps: T6.1, T6.2, T2.10
  - AC: the resume is chosen only when the trail has the agent with an id, the same cwd and an existing file.
  - AC: the fallback spec (full handoff, new session) is written to `@imux_fallback`.
  - AC: `--no-resume` and per-agent `resume = false` disable it.
- [x] **T6.4 Post-resume session discovery** · S · deps: T6.3
  - AC: the trail entry records the session that is actually written to, whether the CLI appends or forks.
- [x] **T6.5 M6 e2e** · M · deps: T6.3, T6.4
  - AC: fake claude → fake gemini → fake claude gives argv `--resume <id> "<delta>"`, and the delta contains only gemini's part.
  - AC: a resume that fails fast (exit 1 in < 1 s) respawns with the full handoff.

## M7: Distribution

- [x] **T7.1 GoReleaser config** · M · deps: T0.2
  - AC: `CGO_ENABLED=0`, darwin/linux × amd64/arm64, `-trimpath -s -w`, version ldflags, tar.gz archives and `checksums.txt`.
  - AC: `goreleaser release --snapshot --clean` works locally and in CI.
- [x] **T7.2 Release workflow** · S · deps: T7.1, T0.8
  - AC: a `v*` tag publishes a GitHub release with the artifacts.
- [x] **T7.3 `install.sh`** · M · deps: T7.2
  - AC: detects OS and arch (and WSL), finds the latest release through the `/releases/latest`
    redirect (no API rate limit; API as fallback), downloads it, verifies sha256, and installs to
    `~/.local/bin` (or `--prefix`).
  - AC: adds the install directory to PATH in the profile of the user's shell (zsh, bash, fish,
    else `~/.profile`) exactly once; `--no-modify-path` only prints the line.
  - AC: if tmux is missing, it offers to install it via brew / apt / dnf / pacman / apk, with confirmation (`--yes` to skip).
  - AC: shellcheck clean, works under `sh` (POSIX).
  - AC: never runs `sudo` without saying so first.
- [ ] **T7.4 Homebrew tap** · S · deps: T7.1 · (USER: create `hamzayogurtcuoglu/homebrew-tap`, add the
  `HOMEBREW_TAP_GITHUB_TOKEN` secret and the `HOMEBREW_TAP_ENABLED=true` variable; until then the
  release skips the formula upload)
  - AC: the formula is generated by GoReleaser with `depends_on "tmux"`.
  - AC: `brew install OWNER/tap/imux && imux doctor` works on macOS arm64 and amd64.
- [x] **T7.5 Release smoke test** · S · deps: T7.2–T7.4
  - AC: CI runs the README's one-line installer (`curl … | sh`) in a clean environment on macOS
    (arm64 and Intel, zsh), Ubuntu (x86_64 and arm64, bash) and Debian, Ubuntu 22.04, Fedora, Alpine
    and Arch containers; a new shell finds `imux` on PATH; `imux version` and `imux doctor --ci`
    (which skips the agent checks) pass.
  - Note (2026-11-08): on Intel macOS the job installs without tmux. Homebrew has no Intel bottles
    of tmux and its libraries and built them from source, 25-50 minutes every release; the job
    keeps testing the darwin_amd64 archive, the installer and PATH. Every smoke job has a timeout.

## M8: Docs and README

- [x] **T8.1 README** · M · deps: MVP
  - AC: pitch, demo GIF (recorded with fake or real agents, no private content), install
    (brew / curl), quick start, keys, `on_limit` modes, privacy section (cross-provider disclosure, redaction, argv).
  - Status (2026-11-06): written; the demo GIF is still to be recorded (needs a real terminal).
- [x] **T8.2 `docs/CONFIG.md`** · S · deps: T0.4
  - AC: generated from the built-in defaults by `go generate`; CI fails if it is stale.
- [x] **T8.3 `docs/HANDOFF.md`** · S · deps: T1.12
  - AC: the format spec plus a synthetic example document.
- [x] **T8.4 `docs/AGENT-BUS.md`** · S · deps: T5.5
  - AC: commands, target syntax, the snippet, and security notes (prompt injection, `bus.confirm`).
- [x] **T8.5 `docs/TROUBLESHOOTING.md`** · S · deps: T2.12, T2.13
  - AC: covers VS Code `Ctrl+\`, the nvm PATH, extended keys / Shift+Enter, terminfo, outdated CLIs, and "session not found".
- [x] **T8.6 CHANGELOG and CONTRIBUTING** · S · deps: none
  - AC: CONTRIBUTING states the fixture privacy rules and the "never launch real agents in tests" rule.
- [x] **T8.7 Turkish locale (optional)** · M · deps: T0.5
  - AC: a `tr` catalog with full key coverage (test-enforced) and a `README.tr.md`.


## M9: Antigravity CLI (added 2026-11-06)

Google stopped serving personal Google accounts in Gemini CLI on 2026-06-18 (ARCHITECTURE §7.6).

- [x] **T9.1 `antigravity` agent** · M · deps: T1.3, T2.6
  - AC: `agy` is a registered agent (menu key `a`, bar short name `Ag`), after Claude in the
    default order; new conversations start with `agy -i <handoff>`.
- [x] **T9.2 Agent-bar range fits tmux's limit** · S · deps: T2.8a
  - AC: every agent's range is ≤ 15 bytes (`imux:agy` for Antigravity); a test covers every
    registered agent, and the e2e test clicks "Antigravity" with a real mouse event.
- [x] **T9.3 Transcript reader** · M · deps: T1.1, T1.2
  - AC: `internal/session/antigravity` reads `brain/<id>/.system_generated/logs/transcript_full.jsonl`
    (turns, tools with mapped argument names, failed tools, tokens, task list, chained handoff) and
    finds the directory through `history.jsonl`; synthetic fixtures only.
  - AC: e2e round trip Claude → Antigravity → Codex → Antigravity: the handoff from Antigravity is
    built from the transcript (not the scrollback), and the way back resumes with
    `--conversation <id> -i <delta>`.
- [x] **T9.4 Remove Gemini CLI** · M · deps: T9.1
  - AC: no Gemini agent, provider, patterns or doctor check; a config naming `gemini` loads with a
    warning; tests and screenshots use Antigravity.
- [x] **T9.5 Chained handoffs keep headings in the user's text** · S · deps: T1.12
  - AC: reading a handoff back splits only at its own section headings, so a request with `## `
    lines survives every hop whole (unit test, plus a check on a real handoff).
- [ ] **T9.6 (USER) Verify agy for real** · S · deps: T9.1–T9.3
  - One real round trip Claude → Antigravity → Claude → Antigravity (Q30), and note agy's quota
    message when it appears (Q31).

## M10: Sidebar UI (added 2026-11-07)

The user found the bottom agent bar awkward and splitting unclear; the primary UI becomes a
sidebar (ARCHITECTURE D17, §9.3 "Sidebar").

- [x] **T10.1 Sidebar model and rendering** · M
  - AC: a pure `Render(model, width, height)` draws the mockup in §9.3; golden tests for typical,
    narrow, limited, not-installed and many-pane states; Unicode width handled.
- [x] **T10.2 Terminal input** · M
  - AC: raw mode via termios (darwin, linux), alternate screen, SGR mouse; a parser for keys,
    arrows, Enter, Esc and mouse press/release with unit tests; hit-testing maps a click to a row.
- [x] **T10.3 `imux __sidebar` process** · M · deps: T10.1, T10.2
  - AC: redraws on SIGUSR1, SIGWINCH (keeping its width) and a 15 s safety tick; actions focus,
    switch (with context), split (agent chooser menu), sessions, limits, keys; focus returns to
    the target pane; exits when it is the window's last pane.
- [x] **T10.4 Workspace integration** · M · deps: T10.3
  - AC: every new imux window gets a sidebar (`tmux.sidebar`); `prefix b` toggles them;
    `prefix v` / `prefix -` split with an agent chooser; commands and menus given the sidebar pane
    act on the target pane; the sidebar is never listed as a pane by `imux panes`, the bus or the
    watcher.
- [x] **T10.5 Pane state** · S · deps: T3.4
  - AC: the watcher sets `@imux_state` working/idle on change and signals the sidebars.
- [x] **T10.6 E2E with a real client** · M · deps: T10.4
  - AC: the sidebar shows the panes and targets; a real mouse click on "Antigravity" switches the
    target pane with context; "Split right" + an agent opens a new pane with it; `prefix b` hides
    and shows the sidebar; closing the last agent pane closes the window.
- [x] **T10.7 Docs and screenshots** · S · deps: T10.6
  - AC: README keys and screenshots show the sidebar; CONFIG.md lists the new keys.

## M11: Friendlier sidebar (added 2026-11-07)

User feedback on v0.4 (ARCHITECTURE §9.3 "Sidebar v2", §8.2a).

- [x] **T11.1 Wait on arrival** · S
  - AC: `handoff.on_arrival = "wait"` (default) asks the new agent for a one-sentence
    acknowledgement and to wait; `continue` keeps the old text; golden tests for both.
- [x] **T11.2 Makers and plain headings** · S
  - AC: agent rows show Anthropic / Google / GitHub / OpenAI; headings read as plain words.
- [x] **T11.3 Pane names** · M
  - AC: `imux rename [--pane] <name>`; ✎ in the sidebar and `n` ask with `command-prompt`; the name
    shows in the sidebar and the pane border; quotes in names are safe.
- [x] **T11.4 CHANGES** · M
  - AC: git status files (≤ 8 + "+N more") with a diff popup per file; hidden outside git.
- [x] **T11.5 PROJECTS** · M
  - AC: all imux sessions with their agents; click switches project or focuses an agent;
    **+ Open a project…** with `imux open <dir>`.
- [x] **T11.6 E2E and docs** · M
  - AC: real-client tests for project switching, renaming and a diff popup; README, screenshots.
## M12: Quiet handoffs and sidebar v3 (added 2026-11-07)

User feedback on v0.5: the handoff showed as a wall of text, and the sidebar should look more like
an agent workspace with an agents section (ARCHITECTURE D18, §8.2b, §9.3 "Sidebar v3").

- [x] **T12.1 Short handoff message** · M
  - AC: `handoff.deliver = "file"` (default) sends the marker, one localized sentence and the path;
    `--add-dir=` for Claude, Copilot and Antigravity; delta, fallback, paste and `imux handoff`
    use it too; `inline` keeps the old text; unit tests for the message and argv.
- [x] **T12.2 Chained handoffs through the file** · S · deps: T12.1
  - AC: `ParseChained` follows the path on the message's last line (handoff files only); an e2e
    chain Claude → Codex → Claude keeps the original request.
- [x] **T12.3 Sidebar v3** · M
  - AC: PROJECTS, AGENTS cards, + New agent (auto direction), CHANGES, MOVE THIS CHAT TO without
    the current agent, a bottom toolbar of two-button rows with per-button clicks and keyboard
    selection; height trimming as in §9.3; golden tests.
- [x] **T12.4 E2E, docs, screenshots** · M · deps: T12.1–T12.3
  - AC: existing sidebar e2e tests pass on v3; README, CONFIG.md and screenshots updated.

## M13: Agent workspace sidebar (added 2026-11-07)

User request with a reference screenshot (ARCHITECTURE D19, §9.3 "Sidebar v4").

- [x] **T13.1 States: Needs you, Done, times** · M
  - AC: the watcher writes `blocked` for an idle screen that asks a question (unit tests with
    synthetic screens of each agent's prompt and of plain output) and `@imux_state_at` on every
    change; the sidebar writes `@imux_seen` for the pane being looked at and shows Done until then.
- [x] **T13.2 Projects and Agents** · M
  - AC: avatars, branches, dirty dots, roll-up states; agents of all projects grouped by project
    with icons, names (pane name, agent title, agent), times and states; + buttons in the headers.
- [x] **T13.3 Continue block and toolbar** · M
  - AC: switch buttons without the current agent; Rename, changed-files menu with diffs, History,
    Limits, Help; spinner animation without tmux execs; golden tests.
- [x] **T13.4 E2E, docs, screenshots** · M · deps: T13.1–T13.3
  - AC: the sidebar e2e tests on v4 (switch, new agent, rename, open project, diff via the files
    menu, a Needs you state from a fake agent's question); README, CONFIG.md, screenshots.

## M14: Tabs and restart on upgrade (added 2026-11-07)

User request: tabs like the reference workspace, and an old version that kept running after an
upgrade (ARCHITECTURE D20, D21, §9.3 "Tabs").

- [x] **T14.1 Restart on upgrade** · S
  - AC: the watcher and the sidebars exec the new binary when the imux file changed (complete,
    executable, not being written); the watcher rewrites the tmux config on start; unit tests.
- [x] **T14.2 Tab bar** · M
  - AC: `tmux.tabs` (default on): status line at the top with tabs (number, name, state glyph,
    current highlighted) and a **+**; clicks select tabs; the conf golden test covers it.
- [x] **T14.3 New tab, names, states** · M
  - AC: `imux tab <agent>`; **+** and `prefix c` ask for the agent; `prefix ,` names the tab; the
    sidebar keeps `@imux_tab_auto` and `@imux_tab_state` up to date (only on change).
- [x] **T14.4 E2E and docs** · M · deps: T14.2, T14.3
  - AC: a real click on **+** opens a tab with the chosen agent and a sidebar; the bar shows both
    tabs with their names; a click on the first tab goes back; README, CONFIG.md, screenshots.

## M15: Open and close projects easily (added 2026-11-07)

User feedback: "why does i-mux show up on its own", "how do I close a project", "finding the path
in Open project is hard" (ARCHITECTURE D22, D23, §9.3 "Open and close projects").

- [x] **T15.1 Folder candidates** · M
  - AC: recent folders in state (written on start); git repositories under home with the skip list
    and budgets; ranking and path browsing as pure functions with unit tests on a temp tree.
- [x] **T15.2 Picker UI** · M · deps: T15.1
  - AC: a filter line, a list with the selection, Tab completion, Enter, Esc; UTF-8 input,
    Backspace, Ctrl+U; golden render tests; used by the sidebar's **+**, `o`, `imux open` without
    a folder and `imux` in the home folder.
- [x] **T15.3 Close projects and tabs** · M
  - AC: `imux close`; project menu (click the current project, right-click any) with a confirm;
    × on the current tab with a confirm; the client moves to another project first.
- [x] **T15.4 E2E and docs** · M · deps: T15.2, T15.3
  - AC: real-client tests: open a project by typing part of its name in the picker; close a
    project from its menu (the client lands on the other one); close a tab with ×; README.

## M16: Recent projects and restore (added 2026-11-07)

User request: a VS Code-like Recent list that reopens a project as it was last closed
(ARCHITECTURE D24, §9.3 "Recent and restore").

- [x] **T16.1 Snapshots** · M
  - AC: `workspace.json` written by the watcher (30 s, attached) and on Close; open/closed by
    server identity; unit tests with a fake tmux.
- [x] **T16.2 Restore** · M · deps: T16.1
  - AC: tabs, panes, names, layout and native resume per agent; fresh when no session; opening a
    folder with a snapshot restores it; Restore last session restores every project of an earlier
    server.
- [x] **T16.3 Picker sections** · S · deps: T16.1
  - AC: Restore row, RECENT with details, ON THIS MAC; headers not selectable; golden tests.
- [x] **T16.4 E2E and docs** · M · deps: T16.2, T16.3
  - AC: a project with two tabs and a named pane is closed, reopened from the picker and comes
    back with both tabs, the name and each fake agent resumed with its session id; README.

## M17: Agent menu (added 2026-11-07)

User request: rename an agent from its row and close an agent (ARCHITECTURE §9.3 "Open and close
projects", agent menu).

- [x] **T17.1 Agent menu** · M
  - AC: right-click on an agent row, or a click on the selected one, opens Go to / Rename… /
    Close agent…; rename prefills the name; close asks first and closes the tab or project when it
    was the last agent; unit tests for the sidebar actions and the close rules.
- [x] **T17.2 E2E and docs** · S · deps: T17.1
  - AC: real-client tests: right-click → Rename names the pane; right-click → Close removes it;
    README.

## M18: Plain terminals (added 2026-11-07)

User request: the + menus should offer a plain shell too (ARCHITECTURE §9.3, plain terminals).

- [x] **T18.1 Terminal in the menus** · S
  - AC: split and tab menus end with Terminal (shell); `imux split shell [-h|-v]` and
    `imux tab shell` open the shell in the project folder with a sidebar for a new tab; unit
    tests for the menus; an e2e test opens a shell tab and a shell split from the menus.

## M19: Folding sidebar, source control, clear limits (added 2026-11-07)

User feedback with a screenshot (ARCHITECTURE D25, §9.3 "Sidebar v5").

- [x] **T19.1 Folding and contrast** · S
  - AC: section titles fold / unfold on click, shared through `@imux_fold`; brighter colors;
    golden tests.
- [x] **T19.2 SOURCE CONTROL** · M
  - AC: branch, changed files with +/− lines, diff on click, "+N more" opens the full menu; the
    Changes button is gone; unit tests for numstat parsing.
- [x] **T19.3 Claude percentages** · M
  - AC: `--settings=` for Claude launches; `imux __statusline claude` records `rate_limits` and
    chains the user's status line; unit tests with synthetic status-line input (both timestamp
    forms, missing windows).
- [x] **T19.4 Limits panel** · S · deps: T19.3
  - AC: bars and percentages per window for Claude and Codex, plain words for the others;
    golden test; README.

## M20: Copilot quota and clearer limit texts (added 2026-11-07)

- [x] **T20.1 Copilot monthly quota** · S
  - AC: the newest `quotaSnapshots.premium_interactions` of Copilot's session files shows as a
    monthly bar with "N of M premium requests" and the reset date; unlimited plans say so; unit
    tests with synthetic events.
- [x] **T20.2 Clear waiting texts** · S
  - AC: "send it a message in imux: the percentages show after its first reply" for Claude,
    Codex and Copilot; Antigravity: "keeps its quota to itself; a limit hit shows here".

## M21: Activity bar, explorer, search and diffs (added 2026-11-08)

User request with a screenshot of an editor (ARCHITECTURE D26, §9.3 "Sidebar v6").

- [x] **T21.1 Diff viewer** · M
  - AC: whole-file diffs with line numbers and colored lines, side by side when wide; untracked
    and deleted files; starts at the first change; golden tests.
- [x] **T21.2 File viewer** · S
  - AC: `imux __view [--line N] <file>` with bat or less; unit test for the command it builds.
- [x] **T21.3 Search** · M
  - AC: smart-case search over the project's files with the caps; a popup UI with live results
    and Enter to open; unit tests on a temp tree.
- [x] **T21.4 Activity bar and views** · L · deps: T21.1–T21.3
  - AC: rail with Agents, Explorer, Search, Source Control, Limits, Help; explorer tree with
    folding, git colors and scrolling; source control view; `@imux_view`; golden tests.
- [x] **T21.5 E2E and docs** · M · deps: T21.4
  - AC: real clicks: explorer opens a folder and a file; source control opens a diff with the
    whole file; search finds a word and opens it; README, screenshots.

## M22: Bigger rail, full source control, editing, mouse (added 2026-11-08)

User feedback (ARCHITECTURE D27, §9.3 "Sidebar v7").

- [x] **T22.1 Git operations** · M
  - AC: `internal/gitops` (status split, numstat per side, ahead/behind, history, stage, unstage,
    discard, commit with smart staging, checkout, new branch) with tests on temp repos; `imux __git`.
- [x] **T22.2 Source control view** · L · deps: T22.1
  - AC: the layout in §9.3 with every button; discards confirm; push/pull/sync popups; branch menu;
    history with commit view; golden tests.
- [x] **T22.3 Editing** · M
  - AC: editor choice and line argument per editor; explorer click, search Enter and the viewers'
    `v` edit; right-click file menu with VS Code; unit tests for the editor command.
- [x] **T22.4 Rail and mouse** · M
  - AC: emoji rail with labels (compact on short windows); `less --mouse`; wheel in the popups;
    search results fold; golden tests.
- [x] **T22.5 E2E and docs** · M · deps: T22.1–T22.4
  - AC: real clicks: stage a file, commit it with a message, discard a change (confirmed); a file
    opens in the editor; search folds a file; README.

## M23: Editor icons and the rail's line (added 2026-11-08)

- [x] **T23.1 Icon themes** · S
  - AC: `tmux.icons` auto | nerd | emoji; auto from installed Nerd Fonts and the terminal; unit
    tests for the detection and the nerd theme's widths.
- [x] **T23.2 Separator** · S
  - AC: a line between the rail and the view on every row; default width 41; golden tests.

## M24: Closing the side panel (added 2026-11-08)

- [x] **T24.1 Toggle from the rail** · S
  - AC: a click on the active view's icon closes the panel (pane width 6, rail without its line);
    any view's icon opens it with that view; `@imux_collapsed` per window; the width is kept
    while closed; unit tests for the closed rail.
- [x] **T24.2 E2E and docs** · S · deps: T24.1
  - AC: real clicks close and open the panel; the agent pane grows and shrinks; README.

## M25: OpenCode (added 2026-11-08; removed in 0.19, back in 0.20)

User request: an agent that works with any model endpoint (ARCHITECTURE D28, §7.7). Taken out
in 0.19 and put back in 0.20 at the user's request: its `/connect` adds an NVIDIA or Groq key
without an account.

- [x] **T25.1 Agent and launch** · S
  - AC: registry entry (key `e`), templates with an imux-chosen `ses_` id, resume; unit tests.
- [x] **T25.2 Session provider** · M
  - AC: Find via sqlite3 (cwd, since, id), Load via `session export`: text, tools, model, tokens,
    chained handoffs; tests with synthetic exports and a synthetic database.
- [x] **T25.3 Limits, doctor, UI** · S
  - AC: limit patterns; panel row with recent tokens; doctor warns about an unwritable state
    folder; sidebar icon; i18n.
- [x] **T25.4 E2E and docs** · M · deps: T25.1–T25.3
  - AC: a fake opencode; Claude → OpenCode → Claude round trip keeps the context; README.

## M26: Buttons you can see and hit (added 2026-11-08)

- [x] **T26.1 Icons and sizes** · S
  - AC: every sidebar button uses the theme's icon (codicons or emoji) and takes ≥ 3 columns;
    lines keep their width in both themes; unit tests.
- [x] **T26.2 Tab bar and e2e** · S · deps: T26.1
  - AC: the tab's × takes 3 columns (tmux 3.4 gap kept); goldens; e2e clicks still stage,
    discard and close; README.

## M27: Commit message suggestions (added 2026-11-08)

User request: like the editor's "generate commit message" (ARCHITECTURE D29).

- [x] **T27.1 Collect, prompt, clean** · M
  - AC: `internal/commitmsg`: staged or work-tree changes with untracked files, 48 KB cut,
    redaction, recent subjects; the prompt; reply cleaning; unit tests with a temp repository.
- [x] **T27.2 Agents** · S
  - AC: argv / stdin / output file per agent (Claude, Codex, Copilot, Antigravity, OpenCode) from
    their `--help`; agent choice (`git.commit_agent`, `commit_model`); unit tests.
- [x] **T27.3 UI** · M · deps: T27.1, T27.2
  - AC: ✨ button; `__git suggest` with the first-use question, progress message, the offer menu
    (Commit, Edit…, Write another, Cancel) and `__git edit-message`; i18n.
- [x] **T27.4 E2E and docs** · M · deps: T27.3
  - AC: headless modes in the fake agents; real clicks: ✨ → consent → menu → commit with the
    suggested message, the fake got the diff; the real OpenCode with a fake model; README.

## M28: Pinned conversations (added 2026-11-08)

- [x] **T28.1 Pins** · S
  - AC: `state.pinned`; Pin to the top / Unpin in a conversation's menu; the picker lists the
    folder's pinned conversations first (📌, looked up by id), then the rest; unit tests.
- [x] **T28.2 E2E and docs** · S · deps: T28.1
  - AC: pin an old conversation from the menu, it comes first; unpin; README.

## M29: Settings and AI completion in the editor (added 2026-11-08)

User request: a Settings place next to Help with switches, and Copilot-like completion while
editing a file (ARCHITECTURE D30).

- [x] **T29.1 Config writer** · S
  - AC: set one key in config.toml keeping comments and other lines; creates the file from the
    commented default; sidebars and the watcher reload a changed config; unit tests.
- [x] **T29.2 Settings menu** · M · deps: T29.1
  - AC: ⚙ on the rail and `imux settings`; rows with values; cycling and the commit-agent
    submenu; reopens; i18n; unit tests.
- [x] **T29.3 AI completion** · M
  - AC: `[completion]`; the imux-nvim profile and copilot.vim setup with Neovim / Node.js checks
    and the sign-in; edits open Neovim in the profile when on; unit tests with fake commands.
- [x] **T29.4 E2E and docs** · M · deps: T29.2, T29.3
  - AC: real clicks: Settings toggles icons and the arrival mode in the file; with completion on
    an edit runs nvim with the profile (a fake nvim); the real Neovim loads copilot.vim; README.

## M30: Rename on the row, pins you can find (added 2026-11-08)

User report: the toolbar's Rename named the wrong pane ("Claude does not rename"), and the pin
in History was not found.

- [x] **T30.1 Toolbar and rows** · S
  - AC: no Rename in the toolbar (History alone); e2e renames from the agent's row.
- [x] **T30.2 Pins in the list** · S
  - AC: "📌 Pin or unpin…" (p) in the picker opens the rows for pinning; aligned agent column;
    `<pasted_content>` tags out of previews; unit and e2e tests.

## M31: Icons that draw, Settings, updates (added 2026-11-08)

User report: a friend's terminal drew "?" for the icons; "Config" should be "Settings"; people
should not have to update by hand.

- [x] **T31.1 Icons** · S
  - AC: `auto` from the terminal's actual font (Terminal.app, iTerm2, VS Code; Ghostty, WezTerm,
    kitty); `@imux_terminal`; unit tests with sample profiles.
- [x] **T31.2 Rail** · S
  - AC: 9-column rail, "Settings"; default width 43; tests.
- [x] **T31.3 Updates** · M
  - AC: `imux update [--check]`; the watcher's daily check (`update_check`); the rail and the
    Settings row show a newer release; unit tests without network.
- [x] **T31.4 Releases** · S
  - AC: GoReleaser from the module proxy in the release workflow.

## M32: Notifications (added 2026-11-08)

User request: notifications on every platform i-mux supports, switchable in Settings.

- [x] **T32.1 Events** · S
  - AC: finished (after ≥ 10 s of work) and needs-you transitions; not while the user looks
    at the pane; one per pane per 30 s; unit tests.
- [x] **T32.2 Delivery** · M
  - AC: command, osascript, notify-send, gdbus, terminal OSC 9 / 777 with tmux message; argument
    escaping; unit tests per platform with fake commands.
- [x] **T32.3 Settings and e2e** · S · deps: T32.1, T32.2
  - AC: `[notify] enabled, sound, command`; Settings rows; e2e on macOS and Linux: a fake agent
    works then stops → the command gets the title; Linux without a desktop → OSC 777 on the
    client; README.

## M33: Pasting images (added 2026-11-08)

User request: Ctrl+V a copied screenshot into any agent, every time, on macOS, Linux and WSL.

- [x] **T33.1 Clipboard** · M
  - AC: images (and copied image files) from macOS, Wayland, X11 and WSL; a new file per paste;
    unit tests with fake tools; a real X11 clipboard in the Linux container; macOS for real.
- [x] **T33.2 Keys and delivery** · M · deps: T33.1
  - AC: Ctrl+V / Alt+V bindings that fall through outside agent panes or without an image;
    📎 in the sidebar; bracketed paste of the path (`@path` for Antigravity); `[paste] images`
    in Settings; doctor line.
- [x] **T33.3 E2E and docs** · S · deps: T33.2
  - AC: e2e with a fake clipboard tool: Ctrl+V twice gives two files in the agent's input; no
    image passes Ctrl+V through; README.

## M34: Explorer like the editor's (added 2026-11-08)

User request: right-click on files and folders gives the editor's menu (paths, relative paths,
everything similar); what the pointer is over lights up.

- [x] **T34.1 Hover and selection** · M
  - AC: motion reports (`?1003h`) parsed; the item under the pointer drawn with a background in
    every view, redrawn only on change; cleared on the edge columns and when the pointer was on
    its way out (no motion for 150 ms, the last step would leave); the selected explorer row kept;
    unit tests on parsing, painting and the way out.
- [x] **T34.2 Menus and file operations** · L · deps: T34.1
  - AC: file, folder and empty-space menus at the pointer with the items of §9.3 "Explorer
    menus"; `imux __file` (new-file, new-folder, rename, delete → Trash, cut / copy / paste,
    copy-path, copy-relative-path, reveal, terminal, side, compare, add-to-agent, collapse); paths
    through options; `@imux_reveal`; `__diff --compare`; unit tests with temp folders.
- [x] **T34.3 E2E and docs** · M · deps: T34.2
  - AC: e2e on macOS and Linux: hover background on a row, kept at rest, gone on the way out; right-click
    menus list the items; New File, Rename, Delete (into `IMUX_TRASH_DIR`), Copy / Paste, Copy
    Relative Path (`IMUX_COPY_COMMAND` and the tmux buffer) do what they say; README.

## M35: Go to File (added 2026-11-08)

User request: find a file in the open project the way the editor's Ctrl+P does; in the Files
view too. Key chosen by the user: Ctrl+P (it is taken from shells and OpenCode in their panes).

- [x] **T35.1 Finder** · M
  - AC: fuzzy matching and ranking of §9.3 "Go to File" with unit tests (name over folders,
    consecutive, word starts, shorter paths, smart case, parts, `:line`); empty query by change
    time; the popup with ↑↓, wheel, click, Enter, Esc; highlighted letters.
- [x] **T35.2 Key, button, e2e and docs** · S · deps: T35.1
  - AC: `quick_open_key_root` (default `C-p`) bound in tmux.conf; the explorer's title button;
    the pane's project folder (the sidebar's target on the sidebar); e2e: Ctrl+P in an agent pane,
    type, Enter opens the file in the editor at the line; the button; README.

## M36: A panel you can widen, whole file names in Source Control (added 2026-11-09)

User request: in the Git view the changed files show as `…omation-framework/`,
`…ls/.env.example`: paths cut at their start hide the names; and the panel cannot be made wider
by dragging its edge (it snaps back).

- [x] **T36.1 File names** · S
  - AC: §9.3 "Resizing the panel, file names in Source Control": the name first, its folder in
    gray, the folder cut first, then the middle of the name; unit tests at the default width and
    wider; every row exactly the panel's width.
- [x] **T36.2 Dragging the edge** · S · deps: T36.1
  - AC: a dragged width is kept (20-80), saved to `tmux.sidebar_width` once the drag rests and
    taken by the other tabs' panels and new tabs; a resized window, a closed neighbor and the
    closed rail keep the width (unit test against a real tmux); e2e: a real mouse drag on the
    border through tmux; README.

Status: done in b7dbff8 ("Drag the panel wider; file names first in Source Control"); the boxes were ticked on 2026-11-21.

## M37: A project without agents, the tab bar on tmux 3.2 (added 2026-11-09)

User report: closing the agents closed the project ("I did not close the project"); it should
stay and say that it has no agents. And the + of the tab bar does nothing (tmux 3.2a, Ubuntu
22.04's).

- [x] **T37.1 The tab bar's + and × before tmux 3.4** · S
  - AC: §9.3 "A project without agents, the tab bar on tmux 3.2": status-left / status-right
    ranges and their MouseUp1 bindings below 3.4, golden configs; the tab e2e tests pass on tmux
    3.2a.
- [x] **T37.2 "No agents"** · M · deps: T37.1
  - AC: Close agent… on the project's last agent and the last pane going otherwise leave the
    "No agents" pane; its keys and clicks start an agent or a terminal in its place, and so do
    `imux split` and the + of AGENTS; the sidebar lists the project with "No agents" and offers
    nothing to continue; snapshots skip it; another tab's last agent still closes its tab; unit
    tests (drawing, Gather against a real tmux) and e2e.

Status: done in 1236452 ("Closing the last agent keeps the project; tab + on tmux 3.2"); the boxes were ticked on 2026-11-21.

## M38: Versions and updates in Settings (added 2026-11-09)

User request: a place in Settings that shows the versions of what i-mux runs on (tmux was old, a
CLI was old) and updates them, or at least gives the command and a warning.

- [x] **T38.1 The list** · S
  - AC: §9.3 "Versions and updates": i-mux, tmux, the agents in config order with the version read
    now; tmux's thresholds (3.2 needed, 3.4 agent bar clicks, 3.5 menus with the mouse) and the
    package manager's command, apt's candidate compared by upstream version; each agent's own
    updater (Codex: npm or Homebrew by its path; OpenCode 1: `upgrade --major`); unit tests.
- [x] **T38.2 Settings row and popup** · S · deps: T38.1
  - AC: the row (with the tmux warning) opens `imux versions --popup`; a letter runs the command
    with the terminal, the list is read again and the bin cache takes the new versions; e2e with
    the fake agents' updaters; README.

Status: done in 1ee892a ("Versions and updates in Settings"); the boxes were ticked on 2026-11-21.

## M39: Named conversations in History (added 2026-11-09)

User request: agents can be named in the sidebar, but History does not show those names, so a
conversation is hard to find again ("I forget which name I gave"); maybe rename in History too.

- [x] **T39.1 Names on conversations** · S
  - AC: §9.3 "Named conversations": `state.json` names by conversation key; a named pane's trail
    runs take its name (on rename, when History opens, before an agent, tab or project closes, on
    `on_exit = "close"`); History rows show the name before the preview; unit tests.
- [x] **T39.2 Rename in History, the name back** · S · deps: T39.1
  - AC: the conversation menu's Rename… (options, never the prompt's template, carry the key and
    the pane); the open agent running it takes the name; continuing a named conversation names its
    pane; e2e through the real menu and prompt.

Status: done in 77b20cf ("Named conversations in History"); the boxes were ticked on 2026-11-21.

## M41: Sidebars come back (added 2026-11-09)

User report: after v0.36.0 was installed, the left panel was gone everywhere. Cause: the build was
copied over the running binary in place; macOS killed every imux process (Code Signature
Invalid), and nothing restored the sidebars. The skills feature itself was not the cause.

- [x] **T41.1 Restore and remember off** · S
  - AC: `sidebar off` sets `@imux_sidebar_off`, `on` clears it; the watcher restores a sidebar
    in a window seen without one (and not off) in two checks in a row; unit tests; e2e: a killed
    sidebar comes back, one turned off does not, a new tab never gets two.
- [x] **T41.2 Safe local install** · XS
  - AC: `make install-local` (a new file, then `mv`); CONTRIBUTING and AGENTS.md say never to copy
    over a running binary.

## M45: Clicks at once, no cursor in the sidebar (added 2026-11-10)

User report: the text cursor sometimes shows in the left panel, and clicks between panels feel
slow (about a second).

- [x] **T45.1 Clicks at once** · S
  - AC: D36, §9.3 "Clicks at once": a click on a view, a folder, a fold or an agent of the window
    acts at once; menus, popups, prompts and other windows or projects wait `OpenAfter`;
    `DoubleClick1Pane` and `TripleClick1Pane` keep tmux's defaults except over a sidebar (no
    `select-pane`), listed in `@imux_keys`; unit tests (which clicks wait; the config: golden,
    mouse off, loads in a real tmux); e2e: a double click on an agent keeps its pane focused (fails
    without the bindings), a double-clicked menu stays open.
- [x] **T45.2 Synchronized output** · XS
  - AC: D37: `terminal-overrides` gets the DECSET 2026 `Sync` once (guarded by `@imux_sync`, also
    on reload); checked on tmux 3.2a that background updates arrive between `\e[?2026h` and
    `\e[?2026l`; the config test checks it is there once after reloads.

## M226: Menus leave nothing behind (added 2026-12-31, at the owner's request)

Seen while the film was recorded: a corner of the Commander's menu stayed on the screen after it closed. D252.

- [x] **T226.1 Texts measured as they are drawn** · S · D252
  - AC: a menu whose title or row has 🎙️, or a file's name with ❤️, closes without a trace; the command behind
    a row still carries the file's name as it is; every menu and popup title goes through `engine.BoxText`.

## M225: A logo and a film (added 2026-12-31, at the owner's request)

The README opened with the handoff's icon, and the owner had made a logo. D251.

- [x] **T225.1 The logo** · S · D251
  - AC: the README's head and the picture of a shared link show the logo, readable on a light and on a
    dark page; the handoff's icon stays where the features are listed.
- [x] **T225.2 The film** · S · D251
  - AC: the README plays the film under its first lines; no video file is in the repository; `demo.svg`
    stands where the handoff is explained.
- [x] **T225.3 The full film** · S · D251
  - AC: a link under the README's film opens the full one, on i-mux's own YouTube channel.

## M224: Git's own time (added 2026-12-31, at the owner's request)

"Any other bugs, or something to optimize?" after M223: what was found, each tried first. D250.

- [x] **T224.1 Actions get enough time** · S · D250 (1)
  - AC: tests: a commit whose hook outlasts the reads' limit is made; an action at its own limit ends, leaves
    no `index.lock`, and says that it was stopped; a hook's child that holds the output does not hold i-mux.
- [x] **T224.2 A hanging connection ends** · S · D250 (2)
  - AC: tests: a pull and a push whose transport hangs return at the limit and leave nothing behind; a pull
    brings files as `git pull --ff-only` does, and says the same without an upstream and when the branches
    went apart.
- [x] **T224.3 No lock for what a task changed** · XS · D250 (3)
  - AC: tests: counting it leaves git's index as it was; every read of git that has a limit goes through
    `gitops.Output` or ends whole.
- [x] **T224.4 Other CLIs end whole** · XS · D250 (4)
- [x] **T224.5 Less memory** · S · D250 (5)
  - AC: measured on Windows before and after; the agent still gets its exit code, Ctrl+C and environment.
  - Status: done, on GitHub's Windows machine: the process beside an agent holds 0.4 MB of RAM of its own in
    place of 7.6 (0.9 in place of 18 with what it shares), after two and a half minutes too; what it reserves,
    51 MB, stays.

## M223: Git does not wear the computer out (added 2026-12-30, at the owner's request)

"i-mux takes a lot" on a Windows computer: gits that hit their limit went on and piled up. D249.

- [x] **T223.1 A git at its limit ends whole** · S · D249 (1)
  - AC: unit tests on every system: a command whose child does the work leaves no process behind when its
    context ends; the reads of gitinfo, gitops, the panel and the triggers use it.
- [x] **T223.2 One git a look** · M · D249 (2)
  - AC: a panel's look at a repository runs one git, and one more only when a changed file changed; what it
    shows (branch, files, counts, renames, a repository without commits, a detached HEAD, names with spaces
    and quotes, a subfolder) is what the old reads gave, compared in tests with git's own answers.
- [x] **T223.3 Slow and unseen repositories rest** · M · D249 (3) (4)
  - AC: unit tests with a clock: the rest after a slow look and after one at its limit, the last known state
    kept, Refresh and actions at once, a hidden panel asks nothing, one other project a look, the longest
    waiting first.
- [x] **T223.4 The activity file is not forced to the disk** · S · D249 (5)
- [x] **T223.5 Measured again** · S · D249
  - AC: the measurement that showed it, on Windows, before and after: the stale repository no longer keeps
    a core busy, no git is left behind, and the small projects start fewer processes.
  - Status: done, five projects on GitHub's Windows machine (4 cores), share of one core: the stale
    repository 255–370% before, 4–12% after; nobody attached 300–371% and 1–4%; small projects 20–30% and
    6–14%; processes started a second 12 and 1; gits left behind up to 22 and 0.

## M222: A repository people can find (added 2026-12-30, at the owner's request)

The repository had no description, topics or preview image, and the README never named the Commander.
D248.

- [x] **T222.1 The README and its pictures** · S · D248
  - AC: the README names the Commander and the phone among its first features, says what the
    Commander asks before and that it can be wrong, and opens with a picture that shows a handoff
    happening; both moments of it draw correctly; every link in the README leads somewhere.
- [x] **T222.2 One README, in English** · S · D248
  - AC: `README.tr.md` is removed, and nothing links to it.

## M221: A shorter CI (added 2026-12-30, at the owner's request)

A push waited 11 minutes, of which `windows` took 11.3, `fuzz` 9.6, `e2e` 7.0 and 5.6. D247.

- [x] **T221.1 The long jobs in parts** · S · D247
  - AC: on a try branch every e2e test and every fuzz target ran exactly once per system, counted against the
    list of all; a failing test in a part still fails the job and is named; the longest job takes about
    half of what it took.

## M220: Lighter sidebars (added 2026-12-30, at the owner's request)

"Where could we optimize?" "Do both." D246.

- [x] **T220.1 A hidden sidebar's spinner rests** · S · D246 (1)
  - AC: e2e: with an agent at work in two projects only the shown project's sidebar turns; after a
    switch, and after a detach and an attach, the shown one turns within a second or two.
- [x] **T220.2 Only the changed rows are written** · S · D246 (2)
  - AC: in a real engine pane the panel drawn by its changes is the same, colors too, as drawn whole, over
    many changes of the model; a turn of the spinner writes only its rows; a resize, a theme and the
    first change after a `Safety` tick write the whole.

## M219: A device removed or locked in the middle of a look (added 2026-12-30, at the owner's request)

A removed phone could get one more screen, when it was removed while the server read it. D245.

- [x] **T219.1 Looked up again before anything is sent** · S · D245 (1)
  - AC: a device removed, or locked, while the engine reads gets none of it: on a stream, a poll and
    in a command's answer; after an unlock the hello, the agents and the screen come again.
- [x] **T219.2 A locked device's whole window waits** · XS · D245 (2)
  - AC: no output while locked, all of it in order after the unlock, and the stream does not spin meanwhile;
    none after a removal whose wake has not come yet.
- [x] **T219.3 Notifications for the device as it is now** · XS · D245 (3)
  - AC: removed during the look at the agents: none; locked during it: no names.

## M218: CI names the failed Windows test (added 2026-12-30, at the owner's request)

A Windows e2e test failed once in v0.127.2's run, and its name is only in a log that needs a sign-in. D244.

- [x] **T218.1 The failed tests are named on the run's page** · XS · D244
  - AC: on a try branch, a failing unit test, a failing e2e test and one that hangs until the timeout
    are each named in the `windows` job's annotation, and the job still fails; the whole suite still passes.

## M217: The Commander's WSL code (added 2026-12-30, at the owner's request)

"Look at the Commander's WSL code too, and fix what is wrong." D243.

- [x] **T217.1 Text reaches Linux's windows under WSL** · S · D243 (1)
  - AC: in CI, on WSL 2, a text with capitals, signs, Turkish letters and two lines, and one of 2,000
    letters, reach a GTK window equal, with Caps Lock on too; one with a letter the keyboard lacks types nothing and names it.
- [x] **T217.2 Linux's windows and remote desktops are always asked about** · S · D243 (2)
  - AC: every step in a window of `msrdc`, `mstsc`, `vmconnect` or `wslsettings` is asked in Auto too.
- [x] **T217.3 PowerShell starts wherever i-mux runs** · S · D243 (3, 4, 5)
  - AC: in CI, on WSL 2, the desktop opens without Windows' folders on the PATH and from a deleted
    folder; with interop off the error says how to turn it on.

## M216: The Commander's Linux code (added 2026-12-30, at the owner's request)

"Look at the Commander's Linux code too, and fix what is wrong." D242.

- [x] **T216.1 Clicks and pictures are of the window's own place** · S · D242 (1, 4, 5)
  - AC: in CI, under two window managers, a click on what the picture shows arrives within 2 pixels of
    it, over the screen's edges too; a window is listed once, without its frame.
- [x] **T216.2 What is typed is what comes out** · S · D242 (2, 3, 7)
  - AC: in CI, Turkish and Russian text, “ ”, an emoji and line ends reach a text field equal, with Caps
    Lock on too; a window with a question of its own does not hold a step; Alt+F2
    and Ctrl+Alt+T are refused.
- [x] **T216.3 Programs, the lock and Wayland are known for what they are** · S · D242 (6, 8, 9, 10)
  - AC: a window of GNOME's Settings, Console or a JetBrains editor is always asked about; a Wayland
    session with a `DISPLAY` is refused with its reason, and a missing tool by name; i3lock counts as
    locked; Codex's helper knows the session; an opened program has none of i-mux's variables.

## M215: Four more bugs of the Commander's (added 2026-12-30, at the owner's request)

"Are there other bugs?" "Fix them all, and make sure nothing breaks." D241.

- [x] **T215.1 A browser's address list is not another window** · S · D241 (1)
  - AC: on macOS a tall window without a title over the app's own is not in front while the keys go to
    the window under it, and is when they go to it; in CI, text reaches a window under such a list.
- [x] **T215.2 The terminal comes back after a list in Manual** · XS · D241 (2)
  - AC: in Manual, after `do_steps` and after a picture that follows it, the terminal is in front.
- [x] **T215.3 A click goes to the chosen window only** · S · D241 (3)
  - AC: a click and a scroll at a point under the terminal, another terminal, a password manager,
    another program's window or a tall list do nothing and say why; under a menu, a bubble or the
    Dock's layer, or beside the terminal, they are done; so are keys. X11 without `xprop` works.
- [x] **T215.4 Control Panel is always asked about** · S · D241 (4)
  - AC: in CI on Windows, Control Panel and Network Connections are told as `explorer (Control
    Panel)`, a folder as `explorer`; steps in the first are asked in Auto.

## M214: A faster Commander on the computer (added 2026-12-29, at the owner's request)

"How could we speed this Commander up?" "Do all of it." D240.

- [x] **T214.1 No waits that nobody needs** · S · D240 (2, 3, 5)
  - AC: in Auto, with the hands told, a step does not wait `Pause`, a message does; without them, or
    with the terminal in front, every step does. A click takes no picture before it, and still does
    nothing in a window that moved. The picture after a step waits for the window to rest: one that
    reacts late is seen as it became, one that never rests ends the wait.
- [x] **T214.2 One helper on macOS** · M · D240 (4)
  - AC: the desktop test in CI (typing, keys, clicks, which window is in front as apps come and go)
    passes through it; a stopped call ends the typing; a helper that ended, hangs or lacks a
    permission is replaced; its memory does not grow without end.
- [x] **T214.3 Several steps in one call** · M · D240 (1)
  - AC: `do_steps` clicks, types and presses Enter in one call, in one window and in Everything; it
    stops with a picture and the reason for each case of D240, and before a step that cannot be
    undone; each step is asked as it is alone; e2e.

## M213: Windows' Settings in every language (added 2026-12-29, at the owner's request)

- [x] **T213.1 Settings is known by its app's id** · XS · D239
  - AC: a Settings window titled "Einstellungen" is always asked about; in CI on Windows the window of
    Settings is told as `SystemSettings`, on screen and minimized.

## M212: The Commander's macOS code (added 2026-12-29, at the owner's request)

"Look at the Commander's Mac code too, and fix what is wrong." D238.

- [x] **T212.1 What is typed is what comes out** · S · D238
  - AC: Turkish, Russian, “ ”, — and an emoji, after a dash, reach a window on a Russian keyboard
    layout, Cmd+S is Cmd+S there, and a click left of the main screen is no error, in CI on macOS;
    2,465 bytes in one go come out equal (tried on macOS 15 and 26).
- [x] **T212.2 The keys go to the window in front** · S · D238
  - AC: with an app without a window active, no window is in front, and the chosen one is brought there
    before a step, in CI on macOS.
- [x] **T212.3 A program is known in every language** · XS · D238
  - AC: Terminal named "Терминал" is asked about, Passwords and Keychain Access are not offered under
    a translated name.
- [x] **T212.4 A missing permission is said, and keys that leave the window are refused** · XS · D238
  - AC: Cmd+Space, Cmd+Tab, Cmd+Shift+Q and Ctrl+Cmd+Q are refused; a click without the permission
    fails with where to allow it (read, not tried: CI's Macs have it).

## M211: The Commander's Windows code (added 2026-12-29, at the owner's request)

"Look at the Commander's Windows code too, and fix what is wrong." D237.

- [x] **T211.1 A stopped step does not end the helper** · S · D237
  - AC: after a call stopped in the middle the next one gets its own answer from the same helper; a
    helper that ended or hangs is replaced; the command line is short. With a stand-in for
    PowerShell on macOS and Linux, with the real one in CI on Windows.
- [x] **T211.2 Text goes to the window, not to its menu** · S · D237
  - AC: a window brought to the front twice, then typed into, has the text, in CI on Windows.
- [x] **T211.3 Clicks land where the picture shows** · S · D237
  - Swapped buttons; a window drawn at another scale than its monitor's.
  - AC: left and right are what they say with the buttons swapped, in CI on Windows; at 150 %, with a
    helper from before and after the change, clicks at two corners of a panel reach it, in a program
    that scales itself and one that does not (tried on both builds).
- [x] **T211.4 What is asked and refused goes by Windows' names** · XS · D237
  - AC: `devenv`, `studio64`, `mintty`, ConEmu and any console window are asked; Ctrl+Escape, Alt+Tab
    and Alt+Escape are refused.

## M210: Bugs like the freeze on Windows (added 2026-12-29, at the owner's request)

"Are there other bugs like this one?" Two in the engine (D236) and one in i-mux's own tests.

- [x] **T210.1 The engine that leaves ended panes alone and gives up on a start** · XS · D236
  - Pin i-mux-core's C12.25 and C12.26.
  - AC: the engine's `TestResizeAfterClose`, `TestConPTYResizeAfterClose` and `TestWaitStartedLimit`
    pass on their systems; CI passes on every system.
- [x] **T210.2 The e2e tests stay out of the repository** · XS
  - The harness ran the engine's commands in the test process's folder, `e2e/`, so a pane a test
    split off started there, and `TestWorktreeEnvFromAPane` made the branch and worktree `fix-env`
    of i-mux's own repository (and failed where that is none). They run in the test's project now.
  - AC: that test checks that the worktree is its own project's; the repository has no new branch or
    worktree after the e2e tests.

## M209: Handles left by closed panes on older Windows (added 2026-12-29, at the owner's request)

Found while checking M208: on Windows build 20348 the engine's server kept a handle for every pane
that had closed. D235.

- [x] **T209.1 The engine that closes the console host's handle** · XS · D235
  - Pin i-mux-core's C12.23 and C12.24.
  - AC: the engine's `TestConPTYHandles`, `TestConPTYHandlesTogether` and `TestPipeCloseWhileConnecting`
    pass on Windows builds 20348 and 26100; CI passes on every system.

## M208: Selecting text freezes Claude on Windows (added 2026-12-28, at a user's report)

A user on Windows: "when I select with the cursor like this the screen freezes, it never comes back,
Esc does not help either". D234.

- [x] **T208.1 The engine that ends a wrapped copy on Windows** · S · D234
  - Pin i-mux-core's C12.22.
  - AC: an agent that copies as Claude Code does (a plain OSC 52, then tmux's passthrough) goes on
    drawing and its copy is in the paste buffer, in e2e on macOS, Linux and Windows; Claude Code
    itself, on a pretend API, goes on drawing and typing after a selection on Windows builds 20348
    and 26100.

## M207: The Commander without the back and forth (added 2026-12-27, at the owner's request)

Goal: in Auto the program worked in stays in front until the Commander is done, and the phone's **+** has
one list of CLIs with a switch for the Commander.

- [x] **T207.1 The chosen window stays in front in Auto** · S · D232
  - One window as Everything: no way back to the terminal between steps in Auto and from the phone, no
    second focus on a window already in front, the user's hands pause it; Manual as before.
  - A watch's answer: the window the user was in comes back once, when the turn is over.
- [x] **T207.2 The Commander as a switch on the phone** · S · D233
  - The switch above the CLIs, off at each opening; the lock is set from it; one list.

## M206: The Commander on the whole screen (added 2026-12-27, at the owner's request)

The owner: "let there be something like Everything at the top, so that I can have it click on
anything on the screen, and open apps too, open or not". D231.

- [x] **T206.1 The screen and the programs of each system** · M · D231
  - AC: the windows drawn on the screen front to back, a picture of the screen, the installed
    programs and starting one, on macOS, Windows (WSL) and X11. Tests: the real ones on CI's
    machines, as far as each has a desktop.
- [x] **T206.2 Everything in the box, and `open_app`** · M · D231 · after T206.1
  - AC: the box starts with Everything; a click goes anywhere but to i-mux's terminal and a password
    manager, which is black in the picture; what is asked stays asked; a screen that changed since the
    picture takes no click; the user's hands stop it in Auto. Tests: each refusal, the black part,
    a changed screen, a menu left open in Auto, the watch, and the whole way in e2e.

## M205: The Commander and a locked screen (added 2026-12-27, at the owner's report)

The owner, from the phone: "I tried, it did not work, another window stayed in front". D230.

- [x] **T205.1 A locked screen is said** · S · D230
  - AC: with the screen locked `choose_window` opens no box, a step is not asked and nothing is
    pressed, also when it locks while the user is asked; the answer says the screen is locked and
    nothing else. Tests: each of them with the fake desktop; the real question on macOS and Windows.

## M204: The Commander from the phone (added 2026-12-27, at the owner's request)

The owner: "let me open it on the phone too, but no security hole, everything cryptographic". D229.

- [x] **T204.1 A guest has no Commander** · S · D160, D229
  - AC: a guest is not sent a Commander, and may not watch, read, answer or type to one, with
    control or without; it gets no notification about one. Tests: each of them.
- [x] **T204.2 Open it and answer its box on the phone** · L · D229
  - AC: only the owner's phone with control and a lock opens one, is sent the question and answers
    it; a yes needs a passkey's signature made for that question and that choice, once; the first
    answer, the computer's or the phone's, counts; with no terminal attached the phone's is waited
    for. Tests: a yes without a signature, with an unlock's, with one for another choice, question
    or phone, one used twice, a late one and a changed question are all refused; a phone that only
    watches, has no lock or is a guest sees and does nothing; e2e: a Commander opened with the
    phone's command asks, the phone answers, the step runs and the computer's box closes.

## M203: Red runs of the e2e tests on Ubuntu (added 2026-12-27)

CI's e2e job went red on two of four pushes. On loaded machines two tests failed: one read a file
in the middle of `git stash`, the other found a fault of the tab strip's.

- [x] **T203.1 The strip keeps the current tab in sight; the tests wait** · S · D145
  - AC: the engine gives up on a format after 100 ms, which a busy machine with many tabs reaches:
    the strip's place is then empty or wrong, and after a click it follows the current tab instead
    of starting at the first one. `TestSourceControlMenus` waits for the stash to end. On GitHub a red e2e run names its
    tests in the run's annotations, which need no sign-in to read. Tests: `TestTabStrip` with an
    empty place; the whole suite on loaded Ubuntu machines.

## M202: A job starts when something happens (added 2026-12-27, at the owner's request)

The owner: "or can git or another trigger start it". D228.

- [x] **T202.1 Commits, agents and other jobs** · L · D228
  - AC: `on commit`, `on agent` and `after <job>` are stored, typed and chosen in the Run panel, and
    start the job once per event with what happened in its prompt; a job's own commit, a change of
    branch, a circle of jobs and the first look start none; 12 an hour at most. Tests: each of them
    with a real git repository in a temporary folder; e2e: a commit starts a job, whose report
    starts the next one.
- [x] **T202.2 Pull requests and CI from GitHub** · L · D228
  - AC: a new pull request and a red run start the job once, through `gh` or without signing in;
    3 red in a row at most; an outsider's pull request runs read only; a private repository without
    `gh` and GitHub's limit are said on the row. Tests: a fake GitHub and a fake `gh`; e2e: a pull
    request opened on the fake starts a job, read only.

## M201: The Commander answers when a message comes (added 2026-12-27, at the owner's request)

The owner: "when something comes from WhatsApp or elsewhere, answer it". D227.

- [x] **T201.1 Watch a window** · L · D227
  - AC: `watch_window` and `stop_watching`; a change of the part that stays wakes the Commander
    once, a small one or one that goes on moving does not; a change while it works wakes it after;
    nothing is typed over a half-typed line, a question or a working Commander; it ends as D227
    says, the label and the menu row with it. Tests: each of them with the fake desktop; e2e: a
    message comes, the Commander is woken and answers in Auto.
- [x] **T201.2 Not over the user's hands** · M · D227
  - AC: with a watch on a step waits for the user's hands to rest, on macOS and Windows, on X11
    with `xprintidle`; the Commander's own input does not count; given up, it is woken again.
    Tests: the wait, giving up, no way to tell; each system's answer read.

## M200: Auto sends messages without asking (added 2026-12-27, at the owner's report)

The owner: "write by itself, in Auto it still asks me". D226.

- [x] **T200.1 A message goes on in Auto** · S · D226
  - AC: with Auto known, a step that sends a message is not asked and waits 1.5 s; one that buys,
    pays, deletes, installs, signs in or allows is, whatever it says of itself; with the mode not
    known and in Manual as before. Tests: each effect in each mode, both languages' words, a
    message field named "giriş"; e2e: Claude Code's hook saying auto, and Codex's Auto.

## M199: Every CLI can be the Commander (added 2026-12-27, at the owner's request)

The owner: "all of them can be it, why should it not be the Commander". D225.

- [x] **T199.1 The lock of each CLI** · L · D225
  - AC: the 🎙️ row shows for every agent CLI; on, the pane opens with the Commander's tools only, in
    its folder, with none of the user's `args`; a resume, a restart and a restore stay locked.
    Tests: each CLI's arguments and files, new and resumed, with MCP servers of the user's own;
    a Codex too old for the lock refused; the pane reaching the server; e2e with a CLI other than Claude Code.
- [x] **T199.2 Manual and Auto by i-mux** · M · D225
  - AC: for a CLI other than Claude Code the box asks once before each acting tool, and its third
    choice goes on by itself; the menu row switches it, the label shows it, a restart is Manual;
    what D224 asks in Auto is still asked. Tests: each of them; e2e: ask, Auto, off again.
- [x] **T199.3 `prefix Space` asks which CLI** · S · D225
  - AC: with one CLI installed its place menu, with more the list first; the "No agents" pane's
    🎙️ row the same; the guide and the changelog follow.
- [x] **T199.4 The Commander's e2e tests on Windows** · S · D225, T90.9
  - AC: `TestCommander`, `TestCommanderComputer` and `TestCommanderCodex` leave
    `e2e/skips_windows_test.go` and pass on CI's `windows` job. What starts the Commander's server
    moves out of the tests' sh scripts into the fake agents, `fake.sh` and its Go port alike; the
    port answers `codex features list` too. Tests: the port starts the server Claude's file and
    Codex's arguments name, on every system.

## M198: The Commander is an agent you open, with Manual and Auto (added 2026-12-27, at the owner's request)

The owner: "not a small popup at the bottom: when opening an agent, choose the CLI, then where it
opens, and there whether it opens as the Commander; not ticked, it opens as always"; and "a manual
and an auto mode". D224.

- [x] **T198.1 As the Commander in the place menu** · M · D224
  - AC: the row shows for Claude Code only, flips and keeps the menu open; on, the pane opens
    locked to the Commander's tools, in its own folder, marked 🎙️ in the sidebar, on the label and
    on the phone; off, nothing changes. A resume, a restart and a restore keep it a locked
    Commander; no fork, no switch in its place, no auto-approval, no message from another agent.
    Tests: the menu, the argv, the resume, each of those refusals; e2e: opened from the menu, and
    an ordinary agent beside it.
- [x] **T198.2 Its tools act when approved** · L · D224
  - AC: the agents' and the computer's tools in one server, without the plan and the gate;
    looking is allowed, acting is asked by Claude Code; `choose_window` is i-mux's box of the
    open windows; Esc in Claude Code cancels a waiting step; no
    Commander acts on a Commander. Tests: each tool with the fakes, the allowed list.
- [x] **T198.3 Auto, and what still asks** · M · D224
  - AC: in auto mode the steps go on, a computer step after 1.5 s; i-mux's box asks for a `final`
    step, a word of the list, closing an agent and windows that run commands, in every mode, and
    for keys that answer an agent's question in auto; the box starts on No and letters
    never answer it; no answer is a no. Tests: each of them, both languages; e2e: "the Send
    button" asks in auto mode.
- [x] **T198.4 `prefix Space` goes to it; the popup goes away** · S · D224
  - AC: it focuses the open Commander or opens the place menu with the row on; the popup, its plan
    and its gate are removed; the guide and the screenshots follow.

## M197: Computer mode lists every open window (added 2026-12-26, at the owner's report)

The owner: "only Notes shows; I want to see everything that is open". D223.

- [x] **T197.1 Minimized windows and those on another desktop, listed and worked in** · M · D223
  - AC: macOS, Windows and X11 list windows that are not on screen after those that are, marked
    so, without helper windows; a picture the system cannot take where the window is is taken
    with it in front, and the terminal comes back; bringing one to the front restores it and
    goes to its desktop. Tests: the order and the mark, the filter, the picture's way round,
    the front window under a full-screen app's toolbar.

## M196: A long message from the phone is pasted, never lost (added 2026-12-26, at the owner's report)

The owner: "the phone has a character limit, I could not send a long message". D222.

- [x] **T196.1 16,000 bytes, pasted, kept until sent** · S · D222
  - AC: the phone's send takes up to 16,000 bytes (413 above it); over 1,000 bytes it is pasted
    (load-buffer from a private file, paste-buffer -p -d, keys after); the phone says a message
    is too long before sending and keeps a message that was not sent in the box. Tests: the
    limit, the paste route and its file removed, the web app's length check.

## M195: The Commander's 🖥️ Computer mode: one window, every step approved (added 2026-12-25, at the owner's request)

The owner: "full control too, like Skydive"; asked, they chose approval of every step and only a
chosen window. D221.

- [x] **T195.1 The desktop: windows, pictures and input on every system** · L · D221
  - AC: `internal/desktop` lists windows (password managers and the terminal left out), takes
    a picture of one window scaled to at most 1280 px, focuses it, tells the foreground window,
    clicks, types, presses an allowed key combination and scrolls: PowerShell with a C#
    helper on Windows and WSL, JXA/screencapture on macOS, xdotool/import on X11; Wayland and
    a missing tool say why. Tests: the scripts each system runs, the key list, the scaling of
    coordinates, the recording fake.
- [x] **T195.2 Computer mode in the bar: pick a window, approve each step** · M · D221
  - AC: Tab switches the bar to 🖥️ Computer; it lists the windows to choose from; Claude runs
    with only the computer tools; each action waits in the bar (Enter does, n refuses, Esc
    stops); a step outside the window or with another window in front is refused; the
    terminal comes back to the front after each step. Tests: the gate (ask, answer, timeout),
    the tools with the fake desktop; e2e: a fake claude clicks and types in the fake desktop
    only after Enter, n refuses, Esc stops.

## M194: Commander: say what you want, it does it with your agents after you approve (added 2026-12-25, at the owner's request)

The owner: "something like OpenAI's Skydive in i-mux, so good that I use it". D220.

- [x] **T194.1 The commander's tools (MCP) and its plan** · M · D220
  - AC: `imux __commander-mcp --plan <file>` serves list_agents, read_agent, show_agent at
    once and queues send_message, press_keys, new_agent, close_agent, use_environment into
    the plan; read and act tint the pane for a moment; bad targets, keys outside the list
    and empty messages are refused. Tests: each tool with a fake backend, the queue, the
    protocol (initialize, tools/list, tools/call).
- [x] **T194.2 The bar: ask, watch, approve** · M · D220
  - AC: `prefix Space` and the agent menu open a popup 12 rows high at the bottom; Enter runs
    Claude locked to the tools (`--tools ""`, strict MCP config, dontAsk, allowed
    `mcp__imux__*`, its own folder) and streams its words and steps; a plan is listed in
    full, Enter does it, Esc drops it; Esc stops a run; a follow-up resumes the
    conversation for 15 minutes; no Claude: said. Tests: the command line; the bar's states
    with a fake CLI (e2e: a fake claude that calls the MCP server and proposes a message,
    approved, reaches the agent; Esc drops it).

## M193: The phone app takes a message by voice (added 2026-12-25, at the owner's request)

The owner: "a microphone on the phone", safe: hold to talk, shown before it goes, never sent by
itself. D219.

- [x] **T193.1 Hold 🎤 to talk into the message box** · S · D219
  - AC: a 🎤 beside the message box where the browser has speech recognition and the page is
    on HTTPS; held, what is said comes into the box live after the typed text; released, it
    stays there and nothing is sent; a tap switches Turkish / English (the phone's language
    first, remembered) with a toast; a refused microphone and nothing heard are said; the
    app going to the background stops it; hidden for a watching phone with the message box.
    Tests: the app's files serve the button and its script (Go); checked in a browser.
  - Status: done 2026-12-25. The 🎤 (`#mic`) and the D219 block of `app.js` (`micStart`, `micStop`, `micUp`). `TestVoiceButton` (it only fills the box: no fetch, seal, submit or recording); checked in headless Chrome with a fake recognizer: live text after the typed, kept on release, a tap switches the language, a refusal said, the background stops it.
- [x] **T193.2 Tap to talk: the phone's browser gives the microphone only to a tap** · XS · D219
  - AC: a tap starts listening (red), a second tap or a pause stops it, the words stay in the
    box, nothing sent; a long press switches the language; a failure is said with the
    browser's reason. Tests: the script starts on a click (not on a finger put down), stops
    on a second; checked in headless Chrome with a fake recognizer.
  - Status: done 2026-12-25. `click` starts and stops (`continuous = false`: a pause ends it), a 600 ms press switches the language, every failure toasts its reason. `TestVoiceButton`; headless Chrome with a fake recognizer: a finger put down starts nothing, a tap listens, a pause or a second tap stops with the words kept, a long press switches the language, a refusal said.

## M192: Files take files in and give them out, as VS Code's Explorer (added 2026-12-22, at the owner's request)

The owner: drop a file from Windows or the Finder into Files, and download one with a
right-click, "like VS Code". D218.

- [x] **T192.1 Download** · S · D218
  - AC: a file's and a folder's menu has Download where the machine has a desktop; it copies
    the file or the tree into the Downloads folder (macOS `~/Downloads`; Windows and WSL
    Windows' Downloads; Linux `xdg-user-dir`, else `~/Downloads`) under a free name, says so
    and shows it in the file manager; a link in a folder is copied as its file, a link to a
    folder left out. Tests: the Downloads folder on every system (fake commands), a file, a
    folder with links, a name taken; the menu has it only with a desktop.
  - Status: done 2026-12-22. `fileops.Downloads` (each system; checked on WSL: Windows' Downloads under /mnt/c), `fileops.CopyInto`, `__file download`. `TestDownloads`, `TestCopyInto`, `TestFileMenus`.
- [x] **T192.2 Upload…** · S · D218
  - AC: a folder's and the project's menu has Upload… where a picker exists; the system's
    picker (osascript; PowerShell's OpenFileDialog on Windows and WSL; zenity or kdialog)
    chooses several files, copied into the folder under free names, the last shown; Cancel
    does nothing. Tests: each picker's command line and output read (fake commands), WSL
    paths converted, a cancel, the copies.
  - Status: done 2026-12-22. `fileops.PickFiles`, `CanPick`, `__file upload`. `TestPickFiles`, `TestUpload` (e2e).
- [x] **T192.3 A drop on Files** · S · D218
  - AC: text pasted into the Explorer that is only existing paths (plain, quoted, escaped,
    `file://`, `C:\…` under WSL) is copied into the selected folder and the last one shown;
    other text is ignored. Tests: the forms of every terminal parsed, a missing path makes it
    plain text, the copy (e2e: a bracketed paste into the sidebar).
  - Status: done 2026-12-22. `fileops.DroppedPaths` (`splitDropped`; checked on WSL: `"C:\Windows\win.ini"` became `/mnt/c/Windows/win.ini`), the sidebar's `dropped`, `__file drop`. `TestSplitDropped`, `TestDroppedPaths`, `TestDropOnExplorer` (e2e). It works while the sidebar has the keyboard; T192.4 makes a drop reach it otherwise.
- [ ] **T192.4 A drop reaches Files while an agent has the focus** · M · D218
  - AC: measured first in the owner's terminals (Windows Terminal, macOS): what a terminal
    sends while a file is dragged over it and dropped (pointer motion, focus); then a drop
    over Files goes to Files and one over an agent to the agent.
- [x] **T192.5 A drop on a linked computer's window sends the files there** · M · D218, D161
  - AC: a linked window's tab that receives a paste of only paths of files here asks on its
    last row (names, size); Enter sends each file (≤ 8 MiB) with `POST /api/upload` op `put`,
    kept there in `~/.imux/dropped/<id>/<name>` (0700, pruned after 30 days), and pastes the
    paths it answered, quoted; Esc, a folder, a bigger file or an older i-mux paste the text
    as before, with a note. A watching, guest or locked device is refused. Tests: the server
    keeps the file under a clean name and answers its path, refuses watching and guest
    devices, bad names and too big data; the client's put; the tab asks, sends and pastes
    the answered paths, Esc pastes the text, a refusal pastes the text.
  - Status: done 2026-12-23. `phone.Server.put` (op `put` on `POST /api/upload`, `DropName`, `keepDropped`, `paths.Dropped`), `peer.Client.Put`, the linked window's `splitPaste`, `dropOf`, `sendDrop` (asks on the last row, `quotePath`). `TestPut` (direct and through a relay's prefix), `TestKeepDropped`, `TestDropOnWindow`, `TestAnswerTimesOut`, `TestQuotePath`.

## M190: An environment in use is not deleted (added 2026-12-19, at the owner's request)

The review of 2026-12-19: a deleted environment stayed in its panes' programs while its 🔑 and
its limit key went away. D216.

- [x] **T190.1 Delete refuses while a pane runs with the environment** · XS · D216
  - AC: `imux env rm <name>` fails naming the panes that have `@imux_env` = name and changes
    nothing; Delete… shows those panes and Remove from this pane instead of Yes; with no such
    pane it deletes as before. Tests: in use refused (file kept, option kept), not in use
    deleted; the menu.
  - Status: done 2026-12-19. `DeleteEnv` returns `ErrEnvInUse` naming the panes
    (`EnvPanes`, `envPaneName`); `EnvDeleteMenu` lists Remove from each pane instead of Yes.
    `TestDeleteEnv` (the old test expected the panes' option unset).

## M189: What i-mux starts makes files as the user's terminal would (added 2026-12-19, at the owner's request)

The review of 2026-12-19: the umask 077 of every imux process reached every pane, agent and git
command, so their files were 0600. D215.

- [x] **T189.1 Leave the umask to the user; keep i-mux's own files private by their modes** · S · D215
  - AC: no imux process changes the umask; `~/.imux` is tightened to 0700 at start when it
    exists and is looser; the plugins' folder is made with `paths.EnsureDir`. Tests: an agent
    started by i-mux and a shell in a pane create files with the test's umask (e2e, macOS and
    Linux); `~/.imux` and its files stay 0700/0600 under umask 022; a loose `~/.imux` is
    tightened at start.
  - Status: done 2026-12-19. `paths.SetUmask` (and `sysx.SetUmask`) are gone; `setup` calls
    `paths.TightenHome`; the plugins' folder uses `paths.EnsureDir`. `TestUserUmask` (e2e: the
    agent's file was 0600 before, 0644 now; a pane's shell makes 0644 and 0755),
    `TestPrivateUnderUserUmask`, `TestSetupKeepsUmask`.

## M188: Limits per account, money and percentages, on the phone too (added 2026-12-19, at the owner's request)

The owner: "fix the limit part for the phone and i-mux, all the combinations we use; some
accounts have a money limit, some a percentage; it should be resilient". D214.

- [x] **T188.1 A limit is its account's** · M · D214
  - AC: a limit seen on screen is recorded as `<agent>` or `<agent>@<env>` by the pane's
    `@imux_env`; a pane's mark, a switch's reason and reset, a handoff's reset and the targets
    a pane may switch to ask about the pane's account; agent-level questions ask about the
    agent without an environment. Tests: a limit in a 🔑 glm Claude pane leaves the plain Claude
    unlimited and the reverse; switch targets of a 🔑 pane skip that environment's limited
    agents.
  - Status: done 2026-12-19. `state.LimitKey`; the watcher reads `#{@imux_env}` and records
    `ev.Key()`; menus, switches, handoffs, the sidebar and the status ask with the pane's
    environment (`LimitedUntilIn`); `imux limits clear claude` clears its accounts too.
    `TestLimitPerAccount`, `TestSwitchTargetsOfAnAccount`.
- [x] **T188.2 Claude's reading is its account's; money kept; 100 % is limited** · S · D214
  - AC: the status-line hook writes `claude.json` or `claude@<env>.json` (`IMUX_ENV`, set at
    launch, else the pane's `@imux_env`); a reading without dollars keeps the dollars of the
    same reset time; a live window at ≥ 100 % marks its row limited until its reset; the
    report has a row per account with a reading or a limit. Tests for each.
  - Status: done 2026-12-19. i-mux sets `IMUX_ENV` (pane-only, also in `imux env` scripts);
    `imux __statusline` records into `paths.ClaudeUsageOf(env)`; `usage.Record` keeps the
    dollars of the same reset; `planLimited`; account rows in `Collect`. `TestStatuslineAccount`,
    `TestRecordKeepsDollars`, `TestPlanLimited`, `TestAccountsInThePanel`.
- [x] **T188.3 Money limits on screen** · XS · D214
  - AC: spend and credit messages are limits for Claude, Codex, OpenCode and Antigravity, and
    a model's fallback is still ignored. Pattern tests with the real wordings and near misses.
  - Status: done 2026-12-19. Spend, credit and quota patterns; the reset of "resets Dec 1"
    (00:00 UTC) and "resets 2026-08-08 00:00 UTC". Pattern tests with near misses and
    "spend limit unavailable"; `TestParseResetMoney`.
- [x] **T188.4 The phone draws the panel's lines** · S · D214
  - AC: each report row carries `lines` (bar: label, percent, resets_at; text), the table is
    drawn from them (unchanged), and the phone draws them, the old short line kept for a
    report without them. Tests: the JSON lines for a subscription, a gateway with and without
    dollars, Copilot's quota, OpenCode Go, Codex; the table unchanged; the page checked in
    headless Chromium.
  - Status: done 2026-12-19. `Row.Env`, `Row.Lines`; the table draws the lines;
    `limitLine` in the phone page draws bars and texts (the bar capped at full, red at 100 %).
    `TestLinesOfEveryKind`; the lines rendered in headless Chrome.
- [x] **T188.5 Money patterns only on the agent's own lines** · XS · D214
  - AC: the money patterns match a line beginning with the message (or Claude Code's
    "API Error"), not code or a program's output quoting it; the Codex wording is its own
    ("Quota exceeded. Check your plan and billing details."); an ISO reset with seconds keeps
    its zone; "resets Dec 1, 2026" is Dec 1 00:00 UTC; a spend reading without a reset time
    keeps no dollars. Tests: diff and test-output lines with the words are not limits; the
    resets; keepDollars with zero reset times.
  - Status: done 2026-12-19. The money patterns begin with `^` (an optional "API Error …"
    before Claude's); Codex's is "Quota exceeded. Check your plan and billing"; `isoRe` takes
    seconds; `datedRe` needs a word's end after the hour; `keepDollars` needs a reset time.
    Pattern tests with diff, code and test-output lines; reset and keepDollars tests.

## M187: Every handoff gets a file of its own (added 2026-12-19, at the owner's request)

The review of 2026-12-17: two switches in the same second could share one handoff file. D213.

- [x] **T187.1 Reserve a handoff's name before writing it** · XS · D213
  - AC: `handoff.Save` creates the file with `O_CREATE|O_EXCL` (0600), the next number when the
    name is taken, then writes the document over it atomically. Test: many saves at once with
    the same time and agents each get their own file holding their own text.
  - Status: done 2026-12-19. `Save` reserves the name with `O_CREATE|O_EXCL` (0600) and tries
    the next number when it is taken, then `paths.WriteFile` replaces the empty file.
    `TestSaveSameSecond` (20 saves at once) found two saves sharing a file without the change.

## M186: A linked window survives a short drop (added 2026-12-19, at the owner's request)

The review of 2026-12-17: the old connection's end closed the new connection's window. D212.

- [x] **T186.1 Only a stream's own connection cleans up after it** · XS · D212
  - AC: when an `events` connection ends, the name's watch and window client go only if the
    stream under that name is still that connection's. Test: a window reconnects under its
    stream's name, the old connection ends, and typing into the new window still works (409
    before the change).
  - Status: done 2026-12-19. `closeStream` forgets the watch and closes the window's client only
    while `s.streams[key]` is still the ending connection's; the `events` handler's own watch
    delete is gone. `TestStreamReconnectKeepsNew` got 409 three times in three without the
    change, and passes with it.
- [x] **T186.2 A window's first output is never held** · XS · D212
  - AC: after `term-open` takes the window as the stream's, the stream is woken, so output the
    client wrote while it attached goes out at once. Test: a client that writes while it
    attaches, on a server that looks at nothing on its own, has its output sent (CI's
    `TestTermInNoListing` failed on this, 2026-12-19).
  - Status: done 2026-12-19. `termCmd`'s term-open pokes the stream's wake-up once the window is
    in `s.terms`. `TestTermFirstOutputWhileAttaching` (a client that writes, then returns from
    Attach 300 ms later, on a quiet server) failed every time without it.

## M185: A stale weekly limit is never a year long (added 2026-12-19, at the owner's request)

The review of 2026-12-17: a "resets Nov 8" still on screen, read on Nov 10, recorded a limit
until Nov 8 of next year. D211.

- [x] **T185.1 The nearest year for a dated reset** · XS · D211
  - AC: `ParseReset` gives a dated reset the year that puts it nearest now: "resets Nov 8, 9am"
    read on Nov 10 is this year's (past, so the watcher ignores it), "resets Dec 31, 11pm" read
    on Jan 1 is last year's, "resets Jan 2" read on Dec 30 is next year's. Unit tests.
  - Status: done 2026-12-19. `ParseReset` picks, of last year, this year and next year, the one
    nearest now. `TestParseReset` has the two stale cases (both gave next year without the
    change) and "resets Jan 2" read on Dec 30.

## M184: The phone names an agent as the sidebar does (added 2026-12-17, at the owner's request)

The owner: "on the phone the agent names still say Claude; why?" D210.

- [x] **T184.1 The agent's own title on the phone** · S · D210
  - AC: the phone's projects carry, for an agent the user never named (or named only by a
    fork's default name), the cleaned terminal title its CLI set, with ⑂ for a fork; a name the
    user gave stays; no title leaves the name empty (the phone shows the CLI). The rule is
    `internal/agentname`, which the sidebar uses too. Tests: unit tests of the rule; the engine's
    projects name an agent by its pane title and keep a user's name (e2e).
  - Status: done 2026-12-17. `internal/agentname` (CleanTitle, DefaultName, Name, Cut) holds the
    rule; the sidebar's `CleanTitle`, `DefaultName` and `Display` call it. `CoreEngine.Projects`
    reads `#{pane_title}` and names agents with `agentname.Name`, the title cut to 80
    characters. Tests: `agentname` unit tests; `TestPhoneAgentNames` (e2e) fails without the
    change.

## M183: A swipe scrolls a full-screen agent on the phone (added 2026-12-16, at the owner's request)

The owner: "on the phone, Claude opened in a terminal scrolls; an agent i-mux created does not".
D209.

- [x] **T183.1 Swipe to PgUp/PgDn on the alternate screen** · S · D209
  - AC: the phone's screen carries `alt` (`#{alternate_on}`); there a vertical swipe (or a
    wheel) past the view's edge sends `PPage` / `NPage`, one per quarter of the screen's
    height; after scrolling up in Claude Code the ↓ button sends `C-End`; on the normal
    screen nothing changes. Tests: the engine's screen says `alt` for a pane on the alternate
    screen and not for another (e2e); `C-End` is a key the phone may send.
  - Status: done 2026-12-16. `Screen.Alt` from `#{alternate_on}`; `phone.Keys["C-End"]`; in
    `app.js` the swipe (touchmove past the view's edge) and wheel handlers send `PPage`/`NPage`,
    at most eight at once, and `altUp` turns ↓ into `C-End` for Claude Code. The page's
    handlers were not run in a browser here; the e2e test covers the flag and the keys.
- [x] **T183.2 No Earlier on the alternate screen; a double tap is a tap** · S · D209
  - AC: the owner: "Earlier opens that screen again; half the screen stays black". On the
    alternate screen Earlier is hidden and the conversation is ⋯ → ☰ Whole conversation; a
    swipe never counts toward a double tap; the saved view is read anew; paging up keeps the
    view at its top. Checked in headless Chromium at a phone's size against a synthetic
    131×44 screen: swipes send PgUp, ↓ sends C-End, a swipe up sends PgDn, the view stays
    readable.
  - Status: done 2026-12-16. `renderScreen` hides `#earlier` when `sc.alt`; the agent's ⋯ has
    `T.earlier_msgs` ("Whole conversation"); the double tap needs a touch that moved ≤ 10 px
    in ≤ 300 ms; `VIEW` is `imux-phone-view-2`; `altPage` sets `stick = down`.
- [x] **T183.3 The conversation above the live screen, scrolled by the phone** · S · D209
  - AC: the owner: "scrolling is not smooth; it jumps up, and going down is odd". On an agent
    on the alternate screen the conversation (`op: conversation`) is drawn above the screen
    with a "now on screen" line; it loads on opening and again at most every 15 s while the
    view is at the bottom; no PgUp/PgDn or `C-End` is sent; `C-End` leaves `phone.Keys`.
    Checked in headless Chromium at a phone's size: the history shows above the screen, a
    swipe sends no key, the view opens at the bottom.
  - Status: done 2026-12-17. `#history` above `#earlier` and `#screen`; `histOn`, `loadHistory`
    (`cmdReply` with `op: conversation`, 15 s), `drawHistory` with the `hist-now` line;
    `convNodes` shared with the conversation view; the swipe and wheel paging removed. Checked
    in headless Chromium against a synthetic 30-message conversation: no key sent, the view
    held still while frames came in.
- [x] **T183.4 The conversation above the screen looks like the terminal** · XS · D209
  - AC: the owner: "make it like the terminal; you turned it into that silly screen again".
    `termNodes` draws the entries as lines in `#screen`'s font, size (set with it) and colours:
    `> ` user (a faint band), `● ` answer, `⎿ ` tools, a blank line between; no bubbles, no
    divider. Status: done 2026-12-17; checked in headless Chromium at a phone's size.



## M182: An agent's own title names it until the user does (added 2026-12-16, at the owner's request)

The owner: "the agent names itself while we write; here it stays Claude; if we rename it, that
name must stay whatever happens". D208.

- [x] **T182.1 The agent's title over i-mux's default names; History lists Claude Code's title** · S · D208
  - AC: a row whose name is the agent's name with ⑂ marks and a number ("Claude ⑂", "Claude ⑂ 2")
    shows the agent's title with ⑂ when it has one, else that name; any other name the user
    gave is shown as it is, whatever the title. History: the user's name, else Claude Code's
    `custom-title`, else its latest `ai-title`, else the first request. Tests: `Display` for
    user names, default names, no title; the default-name check; Claude Code's title from a
    synthetic file (custom over ai, the latest ai, none); History's order.
  - Status: done 2026-12-16. `sidebar.DefaultName` and `PaneRow.Display`; `session.Titler`,
    Claude Code's `Title` (64 KiB of the head, 256 KiB of the tail), `Finder.Title`; History in
    `WS.History`. The phone and notifications still name an agent by the user's name or its CLI.

## M181: Ctrl+Z never closes an agent (added 2026-12-16, at the owner's request)

The owner: "when I press Ctrl+Z or Ctrl+Y the agent closes; can you fix it?" D207.

- [x] **T181.1 Ctrl+Z in an agent's pane: undo in Claude Code, nothing elsewhere** · XS · D207
  - AC: in a pane with `@imux_agent` set, Ctrl+Z sends `C-_` to Claude Code and nothing to
    another agent (the status line says Ctrl+Z would suspend it); in a shell pane, and the
    shell an agent exited to, Ctrl+Z goes on. Tests: the generated config's binding and
    `@imux_keys`; e2e: a fake agent's pane gets `\x1f` for claude and no `\x1a`, a shell pane
    gets `\x1a`.
  - Status: done 2026-12-16. `bind -n C-z` in the generated config: `send-keys C-_` where
    `@imux_agent` is `claude`, `display-message` where another agent runs, `send-keys C-z`
    elsewhere; "root C-z" in `@imux_keys`. The e2e test's pane is `stty raw; dd` with
    `@imux_agent` set by hand (skipped on Windows: sh).

## M180: Ctrl+click opens a link (added 2026-12-15, at the owner's request)

The owner: "links in a CLI: clicking one does not go there; I wish it opened in Windows". D206.

- [x] **T180.1 Ctrl+click on a link opens it in the browser** · S · D206
  - AC: with the mouse on, Ctrl+click in a pane (not a sidebar, not in copy mode) opens the
    OSC 8 link of the cell, else the http(s) URL written under the pointer, joined when an
    agent broke it over two lines; other schemes never open; ending punctuation dropped; the
    status line says what opens or that there is no link. Tests: OSC 8, plain, wide
    characters before it, a URL broken over lines (indented or not), a sentence's end, unsafe
    schemes; e2e: a real client's Ctrl+click on a URL a pane printed opens it
    (`IMUX_BROWSE_COMMAND`), one beside it does not.
  - Status: done 2026-12-15. `internal/links` reads the captured rows (`capture-pane -e`) as
    cells with their OSC 8 links, else finds the URL covering the click, joining rows an agent
    broke (the row before filled to the edge, the next indented at most four); `Safe` lets only
    http and https with a host through. `imux __open-link` (hidden) runs from the
    `C-MouseDown1Pane` binding with the pane-relative `mouse_x`/`mouse_y` and opens it with
    `fileops.OpenPage` (explorer.exe on Windows and WSL, `open` on macOS, xdg-open on Linux).
    A Ctrl+double-click opens it once: the second click is a SecondClick, unbound.

## M179: Agents and projects sorted with the mouse (added 2026-12-15, at the owner's request)

The owner: "let the agents be sorted, with the mouse, or the projects too: press on one and drag
it up or down; an agent only within its own project, projects among themselves". D205.

- [x] **T179.1 Drag an agent or a project to its place** · M · D205
  - AC: in the sidebar, an agent row pressed and dragged up or down moves among its project's
    agents, a project row (PROJECTS, or its row in AGENTS) among the projects with its agents
    and worktrees, the list moving with the pointer; the order is set on release: agents by
    `@imux_rank` (kept in snapshots, set again by Restore), projects in `state.json`'s
    `project_order` by folder; a press that stays on its row is a click as before. Every
    sidebar shows the new order at once. Tests: the order from ranks and `project_order`
    (worktrees under their repository), a drag's moves and their limits (an agent kept in its
    project, a worktree among its siblings), a click still a click, the snapshot's rank.
  - Also: the snapshot's format lacked `pane_current_path` and `pane_start_command`, which
    D150's terminals read (since T139.2): every terminal came back in the project's folder,
    and a pane running a program the user started came back as a shell.
  - Status: done 2026-12-15. `Move` on the rows of PROJECTS and AGENTS, `moving` (the order
    from the rows as they were when the drag began, so the list moving under the pointer does
    not move the target), `setOrder` (`@imux_rank`, `project_order`), the order read in
    `Gather` (`projectBefore`, `SortPanes`); the snapshot asks for the terminal's folder, its
    start command and the rank. Unit tests: `TestDragAgentInItsProject`,
    `TestPressWithoutDragClicks`, `TestDragProject`, `TestDragWorktreeAmongItsOwn`,
    `TestOrderFromRanksAndPlaces`, `TestCaptureRestoreTerminals` (failed before the format
    fix); e2e `TestSidebarDragToSort` (a real client's mouse: an agent and a project dragged, a
    click still a click).

## M178: A slow terminal never freezes i-mux (added 2026-12-15, at the owner's report)

The owner, after some minutes of Google in Browse 0.4.0 (Termium) in Windows Terminal on WSL:
"i-mux froze, I could not press keys, I had to close it and open it again." No "too slow" was
shown.

- [x] **T178.1 The engine draws a slow terminal less, and never leaves it frozen** · S ·
  i-mux-core C12.21
  - Cause: a frame drawing several pictures (Google in Termium the whole width of the window:
    1.06 MB) is over the engine's 1 MiB frame; its write failed, the engine's writer for that
    client stopped without a word, and the connection stayed open: i-mux went on showing its
    last screen, its keys read and dropped. Behind it, the engine detached the client `too
    slow` once 4 MiB waited, but that frame went through the same full queue and was refused.
    Reproduced in an isolated engine with a client like the owner's Windows Terminal: after 15 s
    of a Google soak nothing more reached the client; after 52 s the engine listed no client
    while the connection stayed open.
  - AC: i-mux pins the engine with C12.21: output over 1 MiB in several frames, a connection
    whose write fails closed; as tmux's `TTY_BLOCK`, a client behind is drawn less
    (not detached); an ended client is always told why, and one that does not go within 5 s
    loses its connection. The same soak runs its whole length with the client attached. `make
    ci`.
  - Status: done 2026-12-15 with i-mux-core 842e1c1 (C12.21). The soak again, 5 minutes on the
    pinned engine: the client attached all along, 1,328 pictures (125 MB) drawn, the engine
    answering in 3 ms (208 ms at most); before, nothing more reached the client after 15 s.
    Browse 0.4.1 tells Termium the terminal's sixel, sparing its second of asking.

## M177: Browse is Termium (added 2026-12-14, at the owner's request)

The owner, after Browse 0.3.5: "still not what I wanted"; then asked which browsers run in a
terminal and chose Termium: "make Termium the browser plugin, remove ours, agents open it". D204.

- [x] **T177.1 Browse runs Termium** · M · D204 · imux-plugins
  - AC: the pane execs an installed Termium, else asks and installs the pinned v0.2.4 (its
    SHA-256, no unsafe member, Termium's `--install-bundle` without a profile edit, libraries
    that need a newer glibc than the system's set aside); `about:termium`, no splash, the pane's
    title kept; on native Windows a message; the text, half-block and sixel drawing and its
    key-driven tools removed; `show` and `doctor` kept. Checked on Ubuntu 22.04 in an isolated
    engine through a client like the owner's Windows Terminal, Termium installed in a scratch
    home: the page sharp. Tests: the pinned SHA-256, unsafe members, the glibc check, Termium's
    environment.
  - Status: done 2026-12-14 in imux-plugins 49b6a79 and 44763d4 (Browse 0.4.0); CI green on
    Linux, macOS and Windows. Checked on Ubuntu 22.04 with Termium installed by Browse in a
    scratch home (glibc 2.35: libcups, libexpat and libstdc++ set aside; Termium's own checks
    pass; no shell profile written), then through a client like the owner's Windows Terminal in
    an isolated engine: the page sharp as sixel, the pane's title kept; a client without sixel
    gets Termium's page in characters, not the engine's placeholder. Left: the engine drops a sixel string over 1 MiB (tmux's
    `input-buffer-size`, which the engine does not read yet): at 1880x880 pixels a photo-like
    texture is 750 KB, noise 1.5 MB (not shown). Tests: 40, among them the pinned SHA-256,
    unsafe members, the glibc check, an install from a fake release, the client's sixel.
- [x] **T177.2 An agent drives Termium's browser** · M · D204 · imux-plugins
  - AC: Browse's launcher shares Termium's Chromium pipe (Browse's ids from 2^30, its browser
    session, each side its own answers and events); D200's actions on the tab Termium shows, a
    new tab and `tab n` shown by Termium; the agent's action outlined on the page; checked: an
    agent opens a page, clicks and types while Termium shows it, and Termium's own keys go on
    working. Tests: the routing (pipes), the actions in a real Chromium.
  - Status: done 2026-12-14 in imux-plugins 49b6a79. Checked in the same engine: 16 actions
    (url, open, fill, select, click, wait, screenshot, console, open --new, tabs, tab, eval,
    close, tabs again, press, scroll) while Termium shows each, the first during Termium's
    start; after `tab n` Termium shows the tab in 0.2 to 0.4 s (3 s before its hidden page's
    capture was refused); the owner's own keys (Ctrl+L, an address) between the agent's steps. Tests: the mux (order
    kept while Browse attaches, Termium's messages unchanged, Browse's session and events,
    messages over 64 KB, the hidden page's capture, either end closing), the actions in a real
    Chromium (Chrome 159 and Termium's Chromium 152).

## M176: Browse drawn right with sixel, its rail icon a Nerd Font glyph (added 2026-12-14, at the owner's request)

The owner, in Windows Terminal with the nerd icon theme: Browse on google.com drawn in pieces
(the page's pixels shifted and zoomed against its text and pictures, the bars gone), and its 🌐 a
blue emoji among the rail's one-colour icons. Cause: each sixel picture was a screenshot of its
own part of the page, and while Chrome takes one it shows the view zoomed to that part; the
screencast sent that zoomed view as a frame, drawn as the whole page. D200 (how a picture is
made), D203 (the icon).

- [x] **T176.1 Browse's pictures from one screenshot of the whole view** · M · D200 · imux-plugins
  - AC: the pictures waiting are cut from one screenshot of the whole view (its page position from
    the visual viewport, at the terminal's pixels, twice the CSS pixels at most); a frame of
    another shape than the view is skipped (a second at most); an image is made for the cell size
    the pane's pixels give, one made for another size is dropped, and none reaches the screen's
    last line; a picture is captured again only when what the screencast shows of it changed, and
    sent again only when its pixels did; the agent's screenshot is the view where the page is
    scrolled. Checked in an engine at the owner's size (137×44, cells 10×20, a client that answers
    14t) on google.com and a scrolled Wikipedia page: the grid whole, the logo's image right.
    Tests: the cut, one screenshot for two pictures, a frame's shape, a new cell size, the last
    line, the same picture not sent again.
  - Status: done 2026-12-14 in imux-plugins 2f1d1ab (Browse 0.3.1): `_pic_capture` (one
    screenshot of the view, a full-view clip at a scale, its rows only decoded), `frame_fits`,
    `pic_cell_check` (the pane's pixels), the last line kept free. Checked in an isolated engine at
    137×44 with a client that answers 14t: Google whole with its logo's image (8 images in 20 s,
    322 before), a scrolled Wikipedia page whole, a new cell size (9×18) mid-run giving new images;
    the old Browse drew the zoomed map behind the page there. 0aa11ec: the tests end cleanly on
    Windows (a closed WebSocket is shut down first), CI green on the three systems.
- [x] **T176.2 A plugin's rail icon in the nerd theme** · S · D203
  - AC: `rail_nerd` (one private-use character) is drawn in the nerd theme, `rail` in the emoji
    theme; refused without `rail`, on a `here` command, or when it is not one private-use
    character; tests (manifest, the rail in both themes); PLUGINS.md, the CHANGELOG.
  - Status: done 2026-12-14 (0.111.0): `Command.RailNerd`, `plugin.NerdIcon`,
    `PluginRailItem.Nerd`, `pluginRail(items, theme)`. Tests: manifest cases, `TestNerdIcon`,
    `TestPluginRail` (both themes).
- [x] **T176.5 Icons drawn with CSS are pictures, and a late one is taken again** · S · D200 · imux-plugins
  - AC: the owner's check of 0.3.4: "still the same". Seen through a client like the owner's
    (an isolated engine, 188 x 46 cells of 10 x 20, sixel, Browse beside a 56-column pane, the
    stream drawn as a sixel terminal draws it): Google sometimes gives its first chip a banana
    icon in a 20-pixel element's `background-image`, which Browse did not take (a background
    picture had to be 40 pixels); Wikipedia's icons are `mask-image`s, under an invisible checkbox
    that also hid "56 languages". Icons drawn by a background or a mask (an element of 12 to 64
    pixels without words, or its `::before`/`::after`) are pictures; an element one cannot see
    covers nothing; a picture whose cells changed is captured again when its second is up even
    on a still page (the banana loaded after its capture, and the picture stayed empty); frames'
    small differences change neither the cells nor a picture (on Wikipedia a capture asked for
    the next: 126 images in 16 seconds). Tests: the icons in a real browser, the invisible
    checkbox, the paint asked for, the noise.
  - Status: done 2026-12-14 in imux-plugins f2cb6af (Browse 0.3.5); CI green on Linux, macOS and
    Windows. Checked through that client: Google's banana and every icon sharp, Wikipedia's
    menu, contents, appearance, language and tools icons sharp and "56 languages" back, 21
    images in 16 seconds there; the 62-second engine run without a problem. Left: the soft
    edges of boxes, buttons and shadows are half blocks (two pixels a cell); only a page drawn
    as pictures would make them sharp, which Python encodes in about a second a view.
- [x] **T176.4 Pictures sharp to their edges, and more of them** · S · D200 · imux-plugins
  - AC: the owner's check of 0.111.0 in Windows Terminal: the page whole, but grey half blocks
    at the edges of Google's icons and two icons still blurred (8 images a page at most). An
    image also covers the cells its picture's edges cross where no text is drawn there (a
    caption sharing the row keeps its text); one that would then overlap another picture keeps
    to the cells wholly inside; 12 images a page at most; Browse asks for focus reports and,
    when its pane is shown again, draws everything again, its images too (the engine keeps 20
    images for all its panes and frees the oldest). Tests: an edge taken, an edge left for
    text, an overlap falling back, a repaint on focus. Checked on google.com.
  - Status: done 2026-12-14 in imux-plugins 6944080 (Browse 0.3.4). The text as drawn decides
    (the images' cells are placed after it), so a label right after an icon leaves it its edge.
    The colour of the cells under a shown image now stays through the screencast's small
    changes (48 at most over the three channels): writing them again removed the image and
    sent it again, 273 images to the client in the 62-second engine run against 75 before;
    now 122, most of the rest a page's first seconds (the engine writes again the cells
    between two changed ones up to 6 apart, an image's too). Checked: google.com drawn as a
    sixel terminal shows it, every icon sharp to its edges; the engine run, the bars whole.
- [x] **T176.3 Browse's rail icon is the codicon globe** · XS · D203 · imux-plugins
  - AC: Browse's `show` says `rail_nerd = "\ueb01"`; its version and `min_imux` follow.
  - Status: done 2026-12-14 in imux-plugins fc519b5 (Browse 0.3.3); `min_imux` stays 0.108.0:
    an older i-mux warns that it does not know the key and shows 🌐 (checked with 0.110.0).

## M175: A 10/10 browser that agents use on their own (added 2026-12-14, at the owner's request)

The owner: "make it a 10 out of 10 browser", and an agent should open a browser and do things
in it while the owner follows and looks closer. D202 for the agent's side; Browse's side in
imux-plugins.

- [x] **T175.1 A plugin's agent commands are MCP tools** · M · D202
  - AC: `imux mcp serve` lists a tool per `here` command of each plugin that runs (`browse_agent`,
    input `args`, a list of words); a call runs it for the caller's pane and returns its output
    (64 KB at most, cut said) and exit status; 50 s at most; a disabled or removed plugin is not
    listed and its call is refused; a popup, pane, tab or background command is never a tool.
    Tests: the list with a fake plugin's commands, a call's output and exit status, the cut, the
    time limit, a disabled plugin. PLUGINS.md, the CHANGELOG.
  - Status: done 2026-12-14 (0.110.0): `mcpserver.Plugins`, `pluginTools`, `callPlugin`;
    `mcpPlugins` runs `imux plugin run`. Tests: `TestPluginTools`, `TestMCPPluginToolsList`, e2e
    `TestMCPPluginTool`.
- [x] **T175.2 Browse's key and icon bring the open browser to the front** · S · imux-plugins
  - AC: prefix `u` and 🌐 show the project's open Browse when one runs (its tab chosen), and open
    one when none does; a new window is a palette command; tests.
  - Status: done 2026-12-14 in imux-plugins a14b267 (Browse 0.3.0): `show` in the background asks
    the open Browse (`front`, over its control server) to select its own window, else opens one
    in a tab; checked live in an engine; test `test_show_brings_the_open_one`.
- [x] **T175.3 Browse's pictures with a palette of their own** · M · imux-plugins
  - AC: a sixel picture's colours come from the picture (up to 255, median cut), not a fixed
    252-colour cube with a dither pattern; a photo's error against the original is smaller than
    with the cube; encoding a 400×300 picture stays under a second in Python; tests.
  - Status: done 2026-12-14 in imux-plugins a14b267: `sixel.quantize`; the test picture's error is
    under half the cube's, 0.2 s for 400×300; a Wikipedia photo checked end to end.

## M174: A plugin says how it is used (added 2026-12-14, at the owner's request)

The owner opened Browse's details: `runs: python3 …` everywhere, not which key opens it; an
installed plugin found in DISCOVER still said **Install**; and a plugin could have an icon on
the left panel. D201.

- [x] **T174.1 How to use first, the details after** · S · D201
  - AC: the dialog and `imux plugin install`'s preview lead with each command's key as the
    prefix spells it ("Ctrl+b, then u"), **Plugins…** when it has none or its key is taken, a
    `here` command as what an agent runs, an event as running by itself; source, runs, PATH and
    folder follow under **Details**, dimmed; control characters are left out. Tests: the lines of
    a fake plugin with a key, without one, a `here` command and an event.
  - Status: done 2026-12-14 (0.108.0): `pluginHow`, `pluginAbout` with `plugindialog.Dim`;
    `printable` in the dialog. Tests: `TestPluginHow`, `TestDialogDimAndControls`, the preview in
    `TestPluginInstall` and `TestPluginDialogBackend`.
- [x] **T174.2 Installed, Update or Install** · S · D201
  - AC: a plugin downloaded from DISCOVER that is installed from the same source at the same
    commit says "✓ Installed, up to date" with Close only; another commit makes the button
    Update; another source keeps Install. Tests: the three, in `plugindialog`.
  - Status: done 2026-12-14 (0.108.0): `Backend.State`, `pluginStanding`. Tests:
    `TestDialogInstalledState`, the states in `TestPluginDialogBackend`.
- [x] **T174.3 A plugin's icon on the rail** · M · D201
  - AC: `rail = "…"` on a `[[command]]` (one emoji or symbol, two columns at most, no control
    characters, else refused); the rail shows up to four below Plugins, labeled with the plugin's name (each title when it has more);
    a click runs the command for the sidebar's pane; none for a disabled plugin or one that
    cannot run here; PLUGINS.md; Browse's `open` gets one. Tests: the manifest, the rail's
    cells and action, the sidebar's run arguments.
  - Status: done 2026-12-14 (0.108.0): `Command.Rail`, `plugin.RailIcon`, `gatherPluginRail`
    (read again when plugins.json changes, or after 10 s), `ActPluginRail`. Tests: the manifest's
    rail cases, `TestRailIcon`, `TestPluginRail`. Browse's `open` has 🌐 (imux-plugins).

## M173: Browse that reads well (added 2026-12-13, at the owner's report)

The Browse plugin (`imux-plugins/browse`) is hard to read: pictures are half blocks, 47 columns
beside a sidebar and an agent make a page a blur, text under an overlay is drawn over it, and
its key, prefix `B`, is one Shift away from prefix `b`, which hides the panel. The owner: "it
has to be a proper browser, nobody uses this". A decision (D200) comes first: what is drawn as
text and what as a picture, where it opens, and pictures through sixel. Added 2026-12-14: an
agent drives it (clicks, types, reads), D200.

- [x] **T173.1 Text under what covers it is not drawn** · S
  - AC: a run whose middle the page's topmost element at that point does not contain (a dialog,
    a captcha frame, a sticky bar) is left out; a test page with an overlay shows only it.
  - Status: done 2026-12-14 in imux-plugins 0484a76 (Browse 0.2.0): the snapshot keeps a run,
    field or picture only when `elementFromPoint` at its middle is it, inside it or around it;
    `DriveTest` checks a fixed bar hides the text under it.
- [x] **T173.2 A text view** · M
  - AC: pictures as a one-line `[picture: alt]` in the page's colors, the text and boxes sharp;
    the default below 80 columns, a key and the palette switch it; the choice is kept.
  - Status: done 2026-12-14 in imux-plugins 0484a76: pictures are boxes of their colour with
    their description or file name (`render.page_pictures`), the default without sixel; Alt+P
    and the palette switch to half blocks or sixel; `"pictures"` keeps the choice. Not tied to
    80 columns: boxes read better at every width.
- [x] **T173.3 Where it opens, and its key** · S
  - AC: the key, prefix `u` (for URL), opens it in a tab at full width (beside the agent from
    the palette); `U` is free, so a Shift does nothing else; the help and the README say it.
  - Status: done 2026-12-14 in imux-plugins 0484a76: `open` in a tab on prefix `u`, `beside` in
    a pane; the README and the help say it.
- [x] **T173.4 Pictures through sixel** · L · i-mux-core
  - AC: i-mux-core keeps a pane's sixel images and draws them to a client whose terminal has
    `sixel` (Windows Terminal, WezTerm, foot, iTerm2), cleared and moved as the pane's text is;
    `sixel_support` says so. Browse draws pictures as sixel when the engine has it, half blocks
    otherwise. Planned in i-mux-core as C12.19; Windows' ConPTY checked.
  - Status: done 2026-12-14 (0.109.0): i-mux-core C12.19 (sixel kept and drawn as tmux built with
    sixel; `sixel_support` 1, 0 on Windows, K16) and C12.20 (a terminal without a pixel size, WSL
    in Windows Terminal, asked as it attaches, K18); Browse 0.2.3 asks the engine
    (`#{sixel_support}`, `#{client_termfeatures}`, the window's cell) rather than DA1, which the
    engine answers for itself. Checked end to end: a picture reaches a sixel client as sixel, a
    client without sixel gets half blocks, never the placeholder. The owner's check in Windows
    Terminal is open.
- [x] **T173.6 `in = "here"`: a plugin command in the caller's terminal** · S · D200
  - AC: `imux plugin run <id> <cmd> [-- args…]` runs a `here` command with the args appended,
    the caller's standard input, output and error and exit status, no time limit, `IMUX_PANE` the
    caller's pane; the manifest refuses a key on it; **Plugins…** does not list it. Unit tests:
    the manifest, the args, the exit status, the environment. e2e: a fake plugin's `here` command
    prints its args and `IMUX_PANE` and exits 3. PLUGINS.md, the CHANGELOG.
  - Status: done 2026-12-14. `plugin.InHere`; `pluginRunHere`; the menus leave it out
    (`pluginCommands`); `parseFlags` keeps what follows `--` as arguments. Tests:
    `TestPluginRunHere`, `TestPluginRunArgs`, `TestPluginCommandsLeaveHere`, the manifest's "key
    in here"; e2e `TestPluginRunHere`.
- [x] **T173.7 An agent drives Browse** · M · D200
  - AC: Browse listens on `127.0.0.1` with a token file (0600); `imux plugin run browse agent --
    <action>` opens, snapshots (numbered `[n]`), clicks, types, presses, selects, scrolls, waits,
    screenshots, lists tabs, reads the console, evals; finds the Browse beside the caller or starts
    one; refuses a request without the token, with an `Origin`, or another `Host`; shows each
    action with the agent's name; the palette turns it off; **Let the agent drive** sends the
    agent the commands. Tests: a fake browser for the protocol, the real one for a form an agent
    fills and submits.
  - Status: done 2026-12-14 in imux-plugins 0484a76: `browselib/control.py` (the server and the
    agent's side), `driver.py` (the actions), `AGENT_SNAPSHOT`; tests `ControlTest` (token,
    Origin, Host, a gone browser), `KeysTest`, `DriveTest` (a real browser: fill, select, click,
    screenshot 0600, eval, driving off).
- [x] **T173.5 Pages that refuse a headless browser** · S
  - AC: a page that answers with a robot check (Google's "unusual traffic") says so in the
    status line and offers the search engine of the settings or the system's browser.

  - Status: done 2026-12-14 in imux-plugins 0484a76: `robot_check` (Google's sorry page, "Just a
    moment", "unusual traffic", …) says so on the status line once a page.
## M172: A key pressed in an agent, for plugins (added 2026-12-13, at the owner's request)

The Telegram plugin answers an agent's questions from buttons; `imux send` pastes and presses Enter,
which would take the highlighted choice (D199).

- [x] **T172.1 `imux keys <target> <key>...`** · S · D199
  - AC: presses `1`–`9`, `y`, `n`, `a`, `Enter`, `Escape` (`esc`/`enter` in any case), eight at
    most, in the target agent pane, each its own `send-keys`; anything else refused before a key is
    pressed; refused when `IMUX_AGENT` is set and for the caller's own pane; the target named as for
    `send`. Unit tests: the keys allowed and refused, the agent refused, the commands sent. e2e: a
    key reaches a fake agent as typed, without `[from user]` and without an Enter after it.
  - Status: done 2026-12-13. `bus.Keys` and `imux keys`; unit tests `TestKeyName`, `TestKeys`;
    e2e `TestKeys`.
- [x] **T172.2 Docs** · XS · deps: T172.1
  - AC: PLUGINS.md's commands, AGENT-BUS.md, the CHANGELOG's Added.
  - Status: done 2026-12-13.

## M171: A linked computer's window keeps its columns (added 2026-12-13, at the owner's report)

An agent's lines showed over the linked computer's side panel while it wrote or while scrolling:
the tab's terminal turned the other engine's line feeds into new lines (D198).

- [x] **T171.1 The tab's terminal takes its output as it is** · S · D198
  - AC: `peerview.OpenTTY` also puts its output's terminal in raw output: `OPOST` cleared on macOS
    and Linux, `DISABLE_NEWLINE_AUTO_RETURN` on Windows' console; restored when the tab ends.
    e2e: in a linked tab, a pane right of the other panel redraws rows as an agent does and is
    scrolled in copy mode; the tab shows the other panel's rows as they are, none of the pane's
    text over them.
  - Status: done 2026-12-13. `sidebar.RawOutput` (termios `OPOST` on macOS and Linux,
    `sysx.RawOutput` on Windows); e2e `TestLinkedTabKeepsColumns`, which fails without it.
- [x] **T171.2 Docs** · XS · deps: T171.1
  - AC: the CHANGELOG's Fixed.
  - Status: done 2026-12-13.

## M170: A linked computer's window answers sooner (added 2026-12-13, at the owner's request)

Typing into a linked computer's project tab through a relay showed each letter late; i-mux's
own share of the delay goes, measured with a ping of its own (D197).

- [x] **T170.1 `imux peer ping`** · S · D197
  - AC: `imux peer ping <name> [-n N]` (10 by default, 1 to 100) prints the first round trip
    (with connecting) and the fastest, median and slowest of the others in ms; the server
    answers `ping` 204 after the device, key and time checks, 423 when locked, and does not
    touch the device's last use; a 400 (an older i-mux) is counted and said. Unit tests: the
    server's answer (paired, unpaired, locked, not touched), the client's numbers with a fake
    server, an older server's 400.
  - Status: `peer.Client.Ping` (a 400 is `older`), `imux peer ping` (`internal/cli/peer_ping.go`);
    the server answers `ping` after the lock check, before `keepUnlocked`, and `Touch` skips it.
    Tests: `TestPing` (phone: answered, not touched, an unpaired device refused; peer: direct and
    through a relay, a forgotten pairing refused, an older server's 400), `TestLock` (a locked
    phone's ping is 423), `TestIsNoAnswer`, `TestPingPeer` (the numbers, one ping to an older
    i-mux, a failure).
- [x] **T170.2 Typing without waiting** · M · D197
  - AC: hello says `term_seq` with `term`; term-open takes `seq`, term-in carries it; the
    server types them in order, one before its turn waiting at most 1 s, drops one at or below
    the last typed; the tab keeps up to 8 on their way (1 when hello does not say it), sends
    one that failed on the way again after 50 and 200 ms (only with `term_seq`), and a reopened
    window counts on. Unit tests: out-of-order requests typed in order, a duplicate typed once,
    a gap given up after its wait, an older client without `seq` typed as it comes; the tab
    with a slow fake keeps several on their way in order, retries a failure, and keeps one at a
    time without `term_seq`.
  - Status: `term.input` (a `turn` channel closed at each one typed, `inWait` 1 s); the tab's
    flushes take their numbers and their room (`inFlight` 8) under one lock, so a message never
    waits for room behind those numbered after it (8 later ones waiting there for it would
    otherwise hold every place until the server gave up on it); `peer.IsNoAnswer` (a
    `*url.Error` that is not this side giving up); the client keeps 8 idle connections for
    HTTP/1.1. Tests: `TestTermInOrder`, `TestTermInGap`, `TestTermInUnnumbered`,
    `TestRunWindowNumbered`, `TestRunWindowOneAtATime`, `TestRunWindowRetry`; race detector
    clean.
- [x] **T170.3 Nothing else on a key's way** · S · D197
  - AC: the server lists the projects only for a command naming a pane; the window's output
    is sent before its pad is read. Unit tests: term-in makes no listing (a counting engine),
    output reaches the stream while the pad's read is held.
  - Status: the pane check runs only for `c.Pane != ""`; `sendTerm` sends the output, then reads
    the pad. Measured here (WSL, 10 projects): the listing is a few ms, git each project's
    branch under 10 ms; on Windows each git is 20 to 50 ms. Tests: `TestTermInNoListing` (it
    fails with 6 listings for 5 term-in and a term-size on the code before),
    `TestTermOutputBeforePad` (no output in 5 s on the code before).
- [x] **T170.4 Smaller output** · M · D197
  - AC: hello says `term_z` with `term`; term-open's `z: "deflate"` makes the output come in
    `z` (one stream per term-open, level 1, flushed per message); the tab asks when hello says
    it and decodes each message as it comes; `b` otherwise. Unit tests: the server's messages
    decode whole one by one, a new term-open starts a new stream, no `z` without asking; the
    tab shows a compressed window as an uncompressed one, and a reconnect's new stream.
  - Status: `term.output` (flate level 1, `Flush` per message); the tab's `inflater`
    (`internal/peerview/inflate.go`: a pipe and a goroutine, one per connection, closed before
    a term-end is acted on; a stream that does not decode reconnects). `sendTerm` sends only the
    window whose wake-up is its stream's (D197's last rule), so a stream left behind by a
    dropped connection never shares the deflate stream. Tests: `TestTermDeflate`,
    `TestSendTermOwnStream`, `TestRunWindowDeflate` (filtered, part by part),
    `TestRunWindowDeflateReconnect` (a new stream after a drop, the count going on).
- [ ] **T170.5 Letters shown before the echo** · L · D197 · deps: T170.1–T170.4
  - AC: to be decided once the numbers are in: a model of the other screen (i-mux-core's),
    guesses at the cursor that the echo confirms or puts back, off by default.
- [x] **T170.6 Docs** · XS · deps: T170.1–T170.4
  - AC: CHANGELOG (Added: `imux peer ping`; Changed: typing and output of a linked computer's
    window), the CLI's usage, GUIDE.md's linked computers.
  - Status: CHANGELOG, `peerUsage` and the command's Args, GUIDE.md ("How quick it is").

## M169: i-mux's plugins in one repository, collections in DISCOVER (added 2026-12-13, at the owner's request)

The owner's plugins are folders of `hamzayogurtcuoglu/imux-plugins`; DISCOVER lists a
collection's plugins one by one; i-mux keeps no plugin (D196).

- [x] **T169.1 DISCOVER lists a collection's plugins** · M · D196
  - AC: a found repository with the topic `imux-plugin-collection` (five a search at most) is
    read with one API request (its tree at its default branch) and its top folders'
    manifests from raw.githubusercontent.com (64 KB each, 50 folders at most); each becomes a
    `Found` with its folder (`Name` is `owner/repo/folder`) and its manifest's description,
    the repository's stars; the search box's words filter them (all when none matches); a tree
    that cannot be read leaves the repository's row. The fake GitHub serves trees and raw
    files. Unit tests: a collection's rows, the filter, a manifest that does not read, a tree
    refused, the cache; e2e: the Plugins view lists a collection's plugins and installs one.
  - Status: `plugin.CollectionTopic`; `Found.Path` (`Name` is `owner/repo/folder`); `Search`
    reads each item's topics and default branch, a collection through `collection` (the tree
    with `?recursive=1`, the top folders with a manifest, `pluginFolder`; 30 s for it) and
    `rawManifest` (`rawBase`: raw.githubusercontent.com, or a fake GitHub's `/raw`); the fake
    GitHub keeps each commit's files and serves `git/trees` and `/raw`, `Untree` refuses a tree.
    Tests: `TestSearchCollection` (the rows, their source, the words, a broken, a deeper and a
    large manifest left out, kept with the search, a refused tree); e2e
    `TestPluginsViewCollection` (two plugins of a collection listed, one installed from its
    folder).
- [x] **T169.2 imux-plugins** · S · D196 · deps: T169.1
  - AC: `hamzayogurtcuoglu/imux-plugins` with `notify/` (from `imux-notify`) and `reviewr/`
    (from i-mux's `plugins/reviewr`, its README with the new address), a README listing them,
    the MIT license, a CI running each folder's tests on Linux, macOS and Windows, the topics
    `imux-plugin` and `imux-plugin-collection`, a description; commits by the owner's public
    address. Both folders linked with `imux plugin link` without an error or a warning.
  - Status: published 2026-12-13 at 284e94c by i-mux/copilot (public; topics `imux-plugin`,
    `imux-plugin-collection`, `i-mux`, `ntfy`), its CI's six jobs (two plugins, three systems)
    green; both folders linked without an error or a warning (a throwaway `IMUX_HOME`); against
    GitHub itself, `plugin.Search` lists `imux-plugins/notify` and `imux-plugins/reviewr`.
    `imux-notify` stays published until the owner archives or deletes it.
- [x] **T169.3 i-mux without plugins/** · S · D196 · deps: T169.2
  - AC: `plugins/` removed, with `make plugins-test` (and `ci`'s use of it), CI's steps for it,
    `TestBundledPlugins` and the e2e `TestReviewr` (and helpers only it used); `make ci` green.
  - Status: `plugins/reviewr` removed; `make plugins-test` and `ci`'s use of it; CI's two steps
    (the fixtures job's, the Windows job's Python); `TestBundledPlugins`; e2e `TestReviewr` and
    `python3()` (Unix and Windows); misspell still ignores `reviewr` (the tests' plugin).
    `make ci` green.
- [x] **T169.4 Docs** · XS · deps: T169.3
  - AC: docs/PLUGINS.md (the collection as the example; publishing a collection: the two
    topics, a folder per plugin), GUIDE.md's Reviewr line, the CHANGELOG (Added: collections
    in DISCOVER; Changed: Reviewr's address, installed again from it).
  - Status: PLUGINS.md (DISCOVER lists a collection's plugins; imux-plugins as the example;
    Publishing: a collection, its two topics and a folder each, the plugins' names in the
    description; any other folder from its address), GUIDE.md (Notify and Reviewr from
    imux-plugins), the CHANGELOG's Unreleased (Added: plugin collections; Changed: Reviewr
    moved, installed again).

## M168: A symmetric rail (added 2026-12-13, at the owner's request)

"Plugins" on the activity rail looked pushed left; the owner asked for the rail wider and every
item on it symmetric (D195).

- [x] **T168.1 The rail: 11 columns, icons and labels centered** · S · D195
  - AC: `railW` 11 (a 10-column item and the line); the icon in the item's 5th and 6th columns,
    the badge in its 8th and 9th; each label centered with a column or more on each side
    ("Settings", "Plugins", "Eklenti"); the closed panel 10 columns; the default
    `sidebar_width` 45; the click on the rail and the boxes placed after it follow `railW`.
    Unit tests: every rail label of both languages and both icon themes has a blank on each
    side, the icon's middle is the item's; e2e widths follow.
  - Status: `railW` 11; `badgeAt` follows the icon (`(railW-1-2)/2 + 3`); the default
    `sidebar_width` 45 (`Default()`, `default.toml`, CONFIG.md generated); an explorer row that
    cannot fit the narrowest panel (20 columns: a 9-column view with emoji) is cut to it. Tests:
    `TestRailSymmetric` (every rail item, English and Turkish, emoji and Nerd Font icons: a
    blank on each side of the label, the icon in the middle; it fails on the 9-column rail with
    "Plugins" and "Settings"); the sidebar's and the workspace's tests at 45 columns and their
    columns two further right; the e2e tests' widths (45; the edge dragged 15 columns to 60).
    `TestDropFiles` read the agent's screen line by line, and its typed path, two columns
    narrower, now wraps: it reads the lines joined (`capture-pane -J`).
- [x] **T168.2 Docs** · XS · deps: T168.1
  - AC: CONFIG.md's default width, the CHANGELOG.
  - Status: CONFIG.md's default (45, generated in T168.1); the CHANGELOG's Unreleased: Changed,
    the wider rail.

## M167: An environment from the phone (added 2026-12-13, at the owner's request)

The phone applies an environment to an agent or a terminal, as the desktop's Env view does,
without an environment's values ever leaving the computer (D194).

- [x] **T167.1 The server: environments by name, applied with the desktop's command** · S · D194
  - AC: `{"op":"envs"}` answers the environments' names (the file names in `~/.imux/env`, no
    file opened: `envfile.Names`); `act` `env` with a name, or none to remove, on a listed
    agent's or terminal's pane runs `imux env apply <name> --pane P --yes` (`imux env clear
    --pane P --yes`); the agents' list carries each pane's `env` (`@imux_env`); hello says
    `envs` to an owner's phone with control. Refused: a guest (both ops, and no `env` in its
    list), a phone that only watches (403), a locked one (423), a name that is not valid (400)
    or not one of the list (422), a pane not listed (404). Unit tests: `envfile.Names`, the
    ops and each refusal, a guest's list; e2e: from the phone's engine, an agent restarts with
    the environment's variable and `@imux_env`, then without it; no value in any answer.
  - Status: `envfile.Names` (the `.env` file names, valid names only, sorted; `List` reads
    those); `phone.Enver` (`Envs`), `Server.envsFor` (an Enver and a Manager, not a guest, not
    read only: hello's `envs`, and the `envs` op's 403 / 501); `act` `env` (`envfile.ValidName`,
    then one of `Envs`, else 400 / 422; a terminal's pane allowed as for rename); `forGuest`
    clears its agents' `env`; `Agent.Env` and `Shell.Env` from `#{@imux_env}`;
    `CoreEngine.Envs` and `Act` `env` (`imux env apply <name> --pane P --yes`, `imux env clear
    --pane P --yes`). Tests: `TestEnvs`, `TestEnvsGuest`, `TestNoEnvs`, `TestLock` (both ops
    423 while locked), `TestFiles` (`Names`); e2e `TestPhoneEnv` (restarted with `--resume`
    and the variable, the list says `glm`, removed; no value in the list).
- [x] **T167.2 The app: 🔑 Environment in an agent's and a terminal's ⋯** · S · D194 · deps: T167.1
  - AC: the ⋯ sheet's **🔑 Environment** (the one in use under it) opens the environments by
    name, the one in use marked, and **Remove the environment** when there is one; an agent
    asks first (and says its turn stops when it is working); the result as a toast ("This
    environment is gone" for one deleted meanwhile); an agent's row says its environment
    (`🔑 glm`); none of it without hello's `envs` (a guest, a phone that only watches). English
    and Turkish.
  - Status: `canEnvs` from hello; the ⋯ sheet's **🔑 Environment** (its note the one in use,
    or "none"); `envMenu` (the `envs` op; the one in use marked `on`, "in use"; **Remove the
    environment**; "No environments: add one in i-mux's 🔑 Env view" when there are none);
    `applyEnv` (an agent asks, with the working warning; a terminal does not), `act`'s answers
    of its own (422: "This environment is gone"); `stateText` adds `🔑 name`. The success toast
    said "Also when an agent finishes": `T.done` was defined twice, the second now `done_too`.
    No JS tests in CI: checked by hand in headless Chromium against the server and a fake
    engine, in English and Turkish (the rows, the sheets, the questions, the acts sent).
- [x] **T167.3 Docs** · XS · deps: T167.2
  - AC: GUIDE.md's phone steps, the CHANGELOG.
  - Status: GUIDE.md's phone step 3 (**🔑 Environment** in an agent's or a terminal's ⋯, names
    only) and its Env row (from the phone too); the CHANGELOG's Unreleased: Added, an
    environment from the phone; Fixed, the phone's "Done".

## M166: Plugins (added 2026-12-13, at the owner's request)

i-mux extended without changing it, by anyone, as herdr's plugins do: a folder with an
`imux-plugin.toml` (D190), installed from its author's GitHub repository (D191), found and
managed in a Plugins view (D192); the first plugin, reviewr, is ours (D193).

- [x] **T166.1 The manifest and the installed plugins** · M · D190
  - AC: `internal/plugin` reads `imux-plugin.toml` (every field of D190; errors with their line:
    a missing or bad `id`, a command without `run`, an unknown `in` or event, a key that is not
    one, a key used twice) and keeps `~/.imux/plugins.json`; `imux plugin list [--json]`, `link <folder>`,
    `remove <id>`, `enable <id>`, `disable <id>`. A plugin for another system, needing a newer
    i-mux or a program not on PATH is listed with why it does not run. Unit tests with synthetic
    manifests and a temp home.
  - Status: `plugin.Parse` (unknown keys are warnings, errors carry the line of their key or
    `[[table]]`), `plugin.Store` over `plugins.json` (`List`, `Get`, `Link`, `Remove`,
    `SetEnabled`, `Check`: the folder, the manifest, the system, `min_imux`, `requires` on
    PATH), `imux plugin list|ls [--json]|link|remove|rm|enable|disable`; `pluginChanged` is the
    hook T166.3 fills. misspell ignores `reviewr`. Tests: `TestParse*`, `TestSystem`,
    `TestLinkAndList`, `TestProblems`, `TestEnableAndRemove`, `TestLinkRefusesAnother`,
    `TestPluginCommand`, `TestPluginListSaysWhy`.
- [x] **T166.2 Install and update from GitHub** · M · D191 · deps: T166.1
  - AC: `imux plugin install owner/repo[/subdir…] [--ref R] [--yes]` and `update [id]` as D191
    says, against a fake GitHub (httptest: the commit API and the archive; the base addresses
    overridable only in tests); the preview lists the commands, keys, events and `requires`;
    the limits refuse a large archive, a path out of its folder and a link; a failed download
    leaves the installed plugin as it was. Unit tests for each.
  - Status: `plugin.ParseSource` (owner/repo[/folder], or a github.com link to the repository,
    a `tree/<ref>/<folder>` or the manifest's `blob`), `Resolve` (`/repos/o/r` for the default
    branch, `/repos/o/r/commits/<ref>`: 404 no repository, 422 no such ref), `Store.Fetch` (the
    `tarball` of that commit, read as it arrives into `plugins/.install-*`: 20 MB downloaded,
    5,000 files, 200 MB unpacked, no `..` or absolute path, no link, read to gzip's sum),
    `Install` (the old folder renamed aside, then the new one into place, its being off kept),
    `FetchUpdate` (nothing downloaded at the same commit; another id refused); GitHub's limit
    is a `LimitError` with its time. `imux plugin install … [--ref] [--yes]` and `update [id…]
    [--yes]` show the plugin (commands with key, where and argv; events; requires; that it runs
    as the user) and ask (`[y/N]`, `[e/H]`); no answer is an error that says `--yes`; another
    system or a newer i-mux is refused, a program missing from PATH said. The plugin
    messages are in the catalogs (en, tr). `internal/plugin/plugintest` is a fake GitHub (the
    API's repository, commits, tarball and topic search); `IMUX_PLUGIN_GITHUB` points a built
    imux at it (the e2e tests). Tests: `TestParseSource`, `TestInstallFromGitHub`,
    `TestInstallSubfolderAndRef`, `TestFetchErrors`, `TestArchiveLimits`, `TestUpdate`,
    `TestInstallRefusesAnotherSource`, `TestPluginInstall`, `TestPluginInstallRefused`.
- [x] **T166.3 Commands in the menus and on keys** · M · D190 · deps: T166.1
  - AC: the pane menu and the agent menu have a **Plugins…** item (none enabled: no item) that
    opens a Quick Pick of the enabled plugins' commands grouped by plugin, and the help's list of
    keys has them; a command's `key` is bound after the prefix in the engine's config (golden
    files), and listed in `BoundKeys`, unless i-mux or the engine binds it, or another plugin took
    it first (`plugin list` says so); a command runs in a popup (80%, closed when it ends well), a
    pane beside, a tab or the background with D190's environment, argv only, `run_<system>`
    first, `${IMUX_PLUGIN_DIR}` and `${IMUX_PLUGIN_DATA}` replaced; a background run's
    output goes to the plugin's `log`, cut to its last 256 KB. Unit tests (argv, environment,
    the menu items, the bindings); e2e: a synthetic plugin's command run from the menu writes
    a file with its environment.
  - Status: the pane menu and the agent menu's **Plugins…** (`i`, `__menu --plugins`) open
    `WS.PluginsPick`; the help's Plugins group lists the bound keys. `engine.ConfInput.PluginKeys`
    are bound after the prefix (`plugin run <id> <command> --pane --client`) and listed in
    `BoundKeys`, unless `KeyTakenBy` says i-mux, the engine (`engine.EngineKeys`, tmux's
    defaults from i-mux-core) or an earlier plugin has the key; `plugin list` and `--json`
    (`key_taken_by`) say so. `imux plugin run` runs a command: `background` here, through
    `plugin.Run` (stdin, timeout, the process group stopped) into the plugin's `log`
    (`plugin.Log`: cut to its last 256 KB once twice that); `popup` (`display-popup -EE`, 80%),
    `pane` (beside) and `tab` (named, with a sidebar) through `WS.OpenPlugin`, whose program
    is `imux __plugin-exec --dir --env… -- argv` (no shell; an npm shim's program; sysx.Exec).
    `pluginChanged` writes the engine's config again (`EnsureConf`), which a running engine
    reloads. The workspace and cli tests' plugins are a store in a temp folder. Tests:
    `TestPluginKeys` (and `engine.plugins.conf.golden`), `TestConfLoadsInEngine` (the keys
    bound in the engine), `TestArgvAndEnviron`, `TestCommands`, `TestRun`, `TestLogCut`,
    `TestPluginsMenus`, `TestOpenPlugin`, `TestPluginRunBackground`, `TestPluginRunNeedsPane`,
    `TestPluginExec`, `TestPluginKeyTaken`; e2e `TestPluginCommands` (from the menu's Quick
    Pick, from prefix Y, in a popup).
- [x] **T166.4 Events** · M · D190 · deps: T166.1
  - AC: the watcher runs the `on` entries of enabled plugins for `agent.done`,
    `agent.needs_you`, `limit.hit` and `project.open`, the event as JSON on stdin (its kind,
    pane, agent, project, and for a limit its until), in the background, one run per entry at a
    time, stopped after 60 s, logged. Unit tests with a fake runner; e2e: a fake agent's turn
    ending runs a synthetic plugin's `agent.done` entry.
  - Status: `plugin.EventRunner` (`Wants`, `Fire`: every enabled plugin's entries for the
    event, the `plugin.Event` as JSON on stdin, D190's variables, in the project's folder,
    stopped after `EventTimeout`, one run per entry at a time, a drop said in the plugin's log
    and the watcher's) and `plugin.Projects` (the sessions new since the last look). The
    watcher's `pluginWatch`: PaneStates' finished and needs-you events (the ones notifications
    get: a turn of 10 s or more) are `agent.done` and `agent.needs_you` with the pane's agent,
    session and folder; a limit the Actor had not recorded, and not over, is `limit.hit` with
    its reset as `until`; a session the last tick had not is `project.open` (none for the
    sessions open when the watcher starts). Detached sessions are watched when a plugin had an
    agent's event as the watcher started (as with notifications on, the default). Tests:
    `TestEventRunner`, `TestProjects`, `TestPluginWatch`; e2e `TestPluginEvents` (agent.done
    after the fake's 13 s turn, agent.needs_you, project.open for a project opened after).
- [x] **T166.5 What plugins call: notify, choose, edit** · S · D190
  - AC: `imux notify <text> [--title T]` shows the text on the attached windows' status line,
    and as i-mux's notification when notifications are on; `imux choose [--title T] [--pane P]
    [--client C]` shows stdin's lines in a Quick Pick and prints the one chosen (exit 1 when
    none): in the plugin's own terminal (`IMUX_PLUGIN_TERM=1`, which popup, pane and tab
    commands get), else in a popup on the window that shows the pane
    (`--pane`, `IMUX_PANE`), or the one used last; `imux edit <file> [--line N] [--pane P]
    [--client C]` opens the file as a click in Files does, in the pane's project: i-mux's
    editor beside it or in the Editor tab, another editor in a popup (in the plugin's own
    terminal when it has one); with no pane, here. The terminal is `/dev/tty`, or `CONIN$` and
    `CONOUT$` on Windows (`sysx.OpenTerminal`). Unit tests; e2e for `edit` and `choose`.
  - Status: `imux notify` (`notifyAll`: the status line of every client but control-mode ones;
    `notifySystem`, the system notification else the terminals' as `notifier.Send` does, when
    `notify.enabled`, titled i-mux unless given a title); `imux choose` (`readChoices`: blank
    lines left out, 10,000 at most, labels on one line without control characters; with
    `IMUX_PLUGIN_TERM=1`, `chooseTerminal` on `sysx.OpenTerminal`, on the alternate screen;
    else `workspace.Choose`: `quickpick.Save`, a popup over the pane on `ClientFor`'s client
    running `imux __choose <id>`, waited on with `engine.Client.Waiting(ChooseWait)` (an hour),
    `quickpick.SetChosen` / `Chosen` telling what was chosen and whether the popup showed:
    `choose.popup_open` when another was open); `imux edit` (i-mux's editor through
    `editBuiltin`; another editor in Files' popup, `editPopup`, or here with no pane or in the
    plugin's own terminal); `plugin.Where.Term` gives popup, pane and tab commands
    `IMUX_PLUGIN_TERM=1` and clears it for the others. Tests: `TestWaiting`, `TestChosen`,
    `TestChoose`, `TestNotify`, `TestChooseCommand`, `TestReadChoices`, `TestEditFile`,
    `TestArgvAndEnviron`; e2e `TestPluginChooseAndEdit`.
- [x] **T166.6 The Plugins view** · L · D192 · deps: T166.2
  - AC: the rail's Plugins view as D192 says: the search box, INSTALLED with ⋯ (Disable /
    Enable, Update, Remove, asked first), DISCOVER from GitHub's search for the topic
    `imux-plugin` (kept 10 minutes; its limit said as such), a row's details dialog with
    Install and Cancel, **Install from a link…**; i18n (en, tr). Unit tests against a fake
    GitHub; e2e: a synthetic plugin installed from the fake GitHub through the view shows in
    INSTALLED and its command in the Plugins… Quick Pick.
  - Detail (D192 refined): `plugin.Search` (topic and words, by stars, 50 at most) kept by
    `Store.SearchNow` / `Cached` in `~/.imux/plugin-search.json` (10 minutes; a refusal until
    GitHub's limit ends); the view's rows and box in `sidebar` (the search box filters
    INSTALLED at once and searches DISCOVER after a pause, in the background); the dialog in
    `internal/plugindialog` (`imux plugin dialog [<source>] [--id ID | --update ID |
    --link]`: download, details, Install / Update and Cancel, then closed); the ⋯ menu
    `imux plugin menu <id>` (Details…, Disable / Enable, Update, Remove… asked).
  - Status: `plugin.Search`, `SearchKey`, `Store.SearchNow` / `Cached` / `Lookup` (`Searched`:
    the answer, GitHub's limit or the error, `Fresh` for 10 minutes; 20 searches kept, a stopped
    one not at all); the rail's 📦 (`ViewPlugins`, `renderPlugins`: the title's 🔗, the box on
    `fieldCell` and `Field.clickAt`, shared with Search's boxes; INSTALLED rows with ⋯ and a
    right-click, DISCOVER rows with ★ or "installed"); `pluginsRun` (each key a timer of
    `PluginSearchAfter`, 600 ms, the newest one searching; one search at a time, in the
    background, its answer to the loop); `internal/plugindialog` (stages link, fetching,
    details, installing, done or error; Install, Update, Cancel, Close, Next, Back; details
    scrolled; closed 2.5 s after it installed; closing stops a download and removes it);
    `imux plugin dialog` (`pluginBackend`: `pluginAbout`, the lines `imux plugin install`
    prints too, `Store.Clash` refusing one whose id another source has before Install) and
    `imux plugin menu` / `confirm-rm` (`workspace.PluginRowMenu`, `PluginRemoveMenu`); a change
    refreshes the sidebars (`pluginChanged`). Tests: `TestSearch`, `TestSearchKept`,
    `TestInstallRefusesAnotherSource`, `TestPluginsView`, `TestPluginsSearch`, the dialog's
    `TestDialog*`, `TestPluginDialogBackend`, `TestPluginDialogCommand`, `TestPluginRowMenu`;
    e2e `TestPluginsView` (found on a fake GitHub, installed from the dialog, in the Plugins…
    Quick Pick, removed from its menu).
- [x] **T166.7 reviewr** · M · D193 · deps: T166.3, T166.5
  - AC: `plugins/reviewr` with its manifest, README and Python 3 program: **Review changes**
    and **Send review** as D193 says. Its tests (Python's unittest) run in CI where Python 3 is;
    e2e: installed with `link`, a change reviewed and a comment sent to a fake agent.
  - Detail (D193 refined): `plugins/reviewr/imux-plugin.toml` (Review changes on prefix R,
    in the background; Send review, no key), `reviewr.py` (the review file in the plugin's data,
    `#` header lines with the pane it was made for, comments as runs of `>` lines read with each
    diff line's file and line, kept across reviews by the line's text; the message, or a file
    over 15,000 bytes; the agent: the pane, else the review's, else the session's only one),
    `test_reviewr.py`; `make plugins-test` in `make ci` and CI's Linux and Windows jobs; i-mux
    clears `IMUX_AGENT` in a plugin's environment (D190), so what it sends is the user's.
  - Status: `plugins/reviewr` (`imux-plugin.toml`, `reviewr.py`, `README.md`, `test_reviewr.py`):
    `changes` (`git diff HEAD` with `--no-ext-diff --no-textconv` and fixed prefixes, the empty
    tree before a first commit, each new file with `--no-index`), `walk` / `parse` (lines on
    `\n` only, each diff line's file and line from the hunk's counts, renames and quoted paths
    read, an edited hunk read on as headers), `place` (a kept comment under the same file, kind
    and text, the nearest of several; one with no place at the top), `message`, `agent_for`
    (`imux panes --json`), `review` / `send` (`imux edit`, `imux send` without `TMUX_PANE` and
    `IMUX_AGENT`, `imux notify`); `plugin.Store.Environ` gives `IMUX_AGENT=`; `make
    plugins-test` (in `make ci`, CI's fixtures job, and the Windows job with setup-python).
    Tests: 13 in `test_reviewr.py`, `TestBundledPlugins` (the manifests under `plugins/` read
    without a warning, each with a README), `TestArgvAndEnviron`; e2e `TestReviewr` (skipped
    when git or Python 3.8 is not on the suite's PATH).
- [x] **T166.8 Docs** · S · deps: T166.6, T166.7
  - AC: docs/PLUGINS.md (writing a plugin: the manifest, the environment, the commands, the
    events, publishing with the topic), GUIDE.md's Plugins view, README and README.tr, the
    CHANGELOG.
  - Status: docs/PLUGINS.md (installing and managing, from the panel and a terminal; writing
    one, with a Python example that runs on every system; the manifest's fields, `in`, keys and
    `run`; the variables, `IMUX_AGENT` empty; the commands it calls; the events and their JSON;
    publishing with the topic `imux-plugin`; every system; `IMUX_PLUGIN_GITHUB` for i-mux's
    tests only); GUIDE.md's 📦 row in the sidebar's table and its Plugins section, with
    Reviewr; README and README.tr: a Plugins row in Features and in Documentation; the
    CHANGELOG's Unreleased: plugins, the Plugins view, `imux notify` / `choose` / `edit`,
    Reviewr.
- [ ] ~~**T166.9 i-mux's own plugins first in DISCOVER** · S · D192 · deps: T166.6, T166.7~~
  **Dropped (2026-12-13):** i-mux's plugins live in one repository, a collection DISCOVER lists
  by its folders (D196, M169).
  - AC: DISCOVER lists first, marked as i-mux's, the plugins in i-mux's repository (`plugins/`:
    Reviewr), from a list built into i-mux: shown when no repository carries the topic, with no
    network and when GitHub's search is refused or limited; filtered by the search box's words;
    "installed" when installed; a click or **Install** opens the dialog for its folder
    (`hamzayogurtcuoglu/i-mux/plugins/<id>`, the default branch). A test checks the list against
    the manifests under `plugins/` (id, name, description), so one added there is listed. Unit
    tests; e2e: on a fake GitHub where no repository carries the topic, the view shows Reviewr
    and installs it from the dialog.
  - Why: DISCOVER finds repositories with the topic `imux-plugin` and installs one from its
    top; none carries it yet, and Reviewr lives in a folder of i-mux's repository, so after a
    push the view would show nothing to install and Reviewr would install only from a link
    (found 2026-12-13, after T166.8).

## M165: The owner's requests of 2026-12-12

- [x] **T165.1 The pairing code fits a smaller window** · S · D189
  - AC: the Connect page draws the code with half blocks where D158's steps fit it, else with
    sextants (`qr.Code.TerminalSmall`: 2×3 modules a character, black on white), else says the
    window is too small; the link is under the code in each case; the printed code is unchanged.
    Unit tests: the small drawing read back module by module equals the code, its quiet zone
    included, with only sextants, space, `█`, `▌` and `▐`; the page at 74×34 (half blocks),
    74×32 and 74×28 (the small code, the link under it) and 74×24 (too small, the link kept).
  - Why: the owner's terminal (156×36) was 2 rows short of a relay's code; the dialog showed only
    the link (D189).
  - Status: `qr.Code.TerminalSmall` and `qr.Sextant`; the Connect page tries D158's steps with
    the half blocks, then with the small code (`fitStep`). Measured here: a relay-length link
    (155 characters) is 49 modules, 27 rows in half blocks, 18 rows of 27 columns small; the
    engine and `cellwidth` take U+1FB00–U+1FB3B as one column. `TestTerminalSmall` (read back
    module by module), `TestCodeFits` (34 rows and up half blocks, 33 to 25 small, 24 too
    small). `make ci` green here.
- [ ] **T165.2 (USER) The small code read by a phone** · XS · deps: T165.1
  - AC: on the owner's terminal, the Connect dialog in a window too short for the half blocks
    shows the small code, and a phone's camera reads it and pairs.

## M164: A guest agent beside another project's (added 2026-12-11, planned)

The owner wants one project's agent beside another project's, in one tab, without the agent
leaving its project (D188). Not started: the design is D188's.

- [ ] **T164.1 An agent's home project** · S · D188
  - AC: every agent pane carries `@imux_home`, the session of the project it was started in (set
    at start, and for agents running from before by their session at first sight); the sidebar
    groups agents by it, not by the session their pane is in. Unit tests: a pane in another
    session's window is listed under its home; without moves nothing changes (the sidebar's
    tests unchanged).
- [ ] **T164.2 Move beside…** · M · deps: T164.1
  - AC: **Move beside…** in an agent's menu lists the other projects' agents; picking one moves
    the agent's pane into that agent's tab, beside it (`join-pane -h`); dropping an agent's row
    on another project's pane does the same. Its folder, conversation and Env are unchanged. The
    sidebar lists it under its own project, marked `↗ <project>`; a click on it goes to the tab
    it is in. e2e: move, the marks, the click, the agent still answering in its folder.
- [ ] **T164.3 A guest goes home** · M · deps: T164.2
  - AC: **Return to its project** in a guest's menu moves it back (`break-pane` into its home
    session: beside its project's agents, or a tab of its own when it has none); closing the tab
    a guest is in, or its host project, sends its guests home instead of ending them; closing the
    guest's own project ends it with the project, as today. e2e for each.
- [ ] **T164.4 Guests and the rest** · S · deps: T164.3
  - AC: handoff, fork, worktrees, Env, the bus and the Remote server's lists treat a guest as its
    home project's agent; a linked computer's agent offers no **Move beside…**; the phone app and
    linked computers see it under its home. Tests for each that applies.
- [ ] **T164.5 A board: a tab of no project** · M · deps: T164.3
  - AC: **New board** makes a tab of no project, where agents of any projects can be moved as
    guests and laid out side by side; it closes with its guests sent home. Decided after
    T164.1–T164.4 are in use.
- [ ] **T164.6 Docs** · XS · deps: T164.3
  - AC: GUIDE.md: moving an agent beside another project's, and back.

## M163: The owner's requests of 2026-12-11

- [x] **T163.1 An editor names its file once** · S · D185
  - AC: an editor pane's border label is where its file is: the project's folder and the folders
    down to it (from home or the root outside the project), cut from the left to the pane's width,
    a `#` doubled; it follows another tab and a resize. In a pane the editor draws no path row (its
    text starts under its tabs); in a popup the row shows the same place, without the file's name.
    The Editor tab keeps the file's name. Unit tests: the place and its cut; the layout with and
    without a host; the label set once per change. e2e: the border shows the place and not the
    file's name, and the label still drags the pane.
  - Why: the owner saw the file's name three times, one under the other (D185).
  - Status: `editpane.Place` and `Label` (`TestPlace`); the pane is made with that label, and
    the editor sets it through `Host.SetLabel` when it changes (`syncLabel`), `Publish` no
    longer; no path row with a host, the popup's row the place (`TestNamesTheFileOnce`, which
    fails with the path row in a pane). e2e: `TestEditorTab` (the border shows `proj`, not the
    file's name), `TestEditorPane` (the text a row higher), `TestDragPaneToNewTab` (the label still the
    handle).
- [x] **T163.2 A click in the panel leaves the focus where it was** · S · D186
  - AC: a left, right or middle press on a sidebar does not select it: the pane the user was in
    stays active, and the click acts in the panel as before. A click in the panel's search box or
    commit box gives it the keyboard. Other panes keep the engine's defaults for those presses (e2e
    compares the right press's with the engine's own binding). The Env view names its target pane
    under its title, as Agents does, and marks the environment it runs with `● in use`. Unit test:
    the Env view's target line. e2e: a click on the rail and on an environment leaves the agent pane
    active; a click in the search box makes the sidebar active.
  - Why: a click in the left panel took the frame off the right one, and Env did not say which
    agent a click applies to (D186).
  - Status: `MouseDown1Pane` passes a sidebar's press on without `select-pane`; `MouseDown2Pane`
    and `MouseDown3Pane` do so for a sidebar and keep the engine's own bindings for other panes
    (`engineMouseDown2Pane`, `engineMouseDown3Pane`). The sidebar selects itself for a click in
    the commit or Search's boxes, and after a click that leaves the cursor in a box (Search's
    toggles, the commit box asking for a message). Env's `Applies to:` line, `● in use`.
    `TestPanelClickKeepsFocus` (fails at the rail's click with the old bindings; compares the
    middle and right presses with a plain engine's), `TestEnvView`.

- [x] **T163.3 The projects keep their order** · XS · D187
  - AC: the sidebar's projects (and their agents) are listed by name, then by session, whatever
    project is current; a worktree stays under its repository's project. Unit tests: switching
    the current project leaves the order and the colors as they were; two projects of the same
    name keep theirs; a current worktree no longer takes its group to the top. The current
    project is still marked and unfolded.
  - Why: the owner saw the agents of the project moved to jump to the top, for nothing (D187).
  - Status: `Gather` sorts by name, then session; `nestWorktrees` no longer lifts the current
    group. `TestGatherOnEngine` (seen from another project's pane, and three projects two of one
    name seen from each: the order and colors unchanged) and `TestNestWorktrees` fail with the
    old rule.

## M162: The owner's requests of 2026-12-10

- [x] **T162.1 Alt+wheel scrolls the editor sideways** · XS · D183
  - AC: in the editor, Alt+wheel scrolls sideways as Shift+wheel does (six columns a notch, not
    with word wrap on); over the tabs it scrolls the tabs as before; the plain wheel, Shift+wheel
    and a sideways wheel act as before. Unit test next to `TestMouse`.
  - Why: the owner wants the wheel to scroll the editor sideways with a key held, as in VS Code.
    Windows Terminal, the Windows console and VS Code's terminal never send a wheel turned with
    Shift to a program (D183); with Alt it arrives.
  - Status: `Editor.wheel` takes Alt as Shift. Checked here with the engine: a pane gets 64, 68
    and 69, 66 and 67, 72 as the terminal sent them. `TestWheelSideways` (fails without it).
- [x] **T162.2 The panel's lists scroll without lag** · S · D184
  - AC: a wheel notch and ↑ or ↓ (j, k, Tab, Shift+Tab) draw from the panel's model: no engine
    call and no gather; a notch scrolls 5 rows; the agents' programs are looked up at most every
    30 s, and again when the config or the programs recorded in state change. Unit tests: which
    events gather, and the lookups' cache. e2e: in Files, wheel notches make no engine call from
    the panel and move 5 rows each.
  - Why: the owner's Files lagged: each notch gathered, waiting 130–190 ms on WSL for the agents'
    lookups on a PATH that holds Windows' folders (D184).
  - Status: `sidebar.gatherFor` (a notch and a move draw only), `scrollStep` 5,
    `Source.resolved` (`ResolveEvery` 30 s, the config and state's programs as its key). Measured
    here: `exec.LookPath` of an agent not installed 97 ms on this WSL's PATH (42 folders, 28
    Windows'), the five 130–190 ms, at every notch before. `TestNavigationDrawsOnly`,
    `TestAgentLookupsKept`; e2e `TestFilesWheelIsLocal` (10 notches: 10 engine calls before, none
    now; 5 rows each), 5 runs and 3 on one CPU here.

## M161: A tab clicked quickly after another (added 2026-12-09)

Found while fixing T159.2, and the owner wants it fixed: clicking one tab and then another within
300 ms switches to the first only. The second press is a second click to the engine
(`SecondClick1Status`), which i-mux did not bind on the tabs (D145).

- [x] **T161.1 A quick second or third press on a tab switches to it** · S · D181
  - AC: `SecondClick1Status` and `TripleClick1Status` on a window range do what
    `MouseDown1Status` does there (the switch, the strip kept or showing the tab whole, the press
    recorded) when they are at least 2 columns from the press before; within a column of it (a
    double or triple click in place) and elsewhere on the status line (the ×, +, ⏻ Exit, the
    agent bar) they do nothing. Every press on a range of the status line records its client and
    column (`@imux_spress_at`). With the tab bar off, the engine's switch. `BoundKeys` lists them,
    so a reload that turns clicks off unbinds them. `MouseDown1Status` acts as before.
  - AC: unit test: the bindings in the config with and without the tab bar, none when the status
    line is not clickable. e2e: tabs clicked 30 ms apart switch to each (the second and third press
    fail without the bindings); a double click on the end of the name of a tab after the current
    one switches to it once and asks to close nothing; a double click on a tab whose switch moves
    the bar (the side panel's width) brings another tab under the pointer and still switches once.
  - Status: `GenerateConf` binds both with `MouseDown1Status`'s own switch (`switchTab`); every
    press on a range records `@imux_spress_at`, the only change to `MouseDown1Status` (as the
    goldens show); `statusNear` is the column test; `BoundKeys` lists them. A review found the
    first version (a quick press acting on any tab) switching a double click on a tab › cuts on to
    the next tab, as the strip scrolls to a tab's start: hence the column rule. Tests:
    `TestQuickStatusPresses`, `TestStatusNear` (in the engine); e2e `TestTabQuickClicks` (fails
    without the bindings) and `TestTabDoubleClickMoved` (fails without the column rule; it checks
    that another tab's name is under the presses), each 10 runs in a row and 5 on one CPU here.
  - Why: a click on a tab must always switch to it, however soon after the last, and a double
    click must not switch twice.

## M160: A linked computer's project tab like every tab (added 2026-12-07)

User report: going to a linked computer is fine, but coming back is not: in that tab our tab bar
starts at the screen's left edge, a "── imux ──" line comes under it, and the other computer's own
tab bar and Exit under that. The tabs should stay, but look as in every tab.

- [x] **T160.1 The other computer sends its pad** · S · D178
  - AC: the Remote server sends `term-pad` with the stream client's pad width (`#{w:TabPad}`) and
    whether its status line shows a prompt or a message (`busy`) when its window first draws and
    when either changes, checked at most 4 times a second while output comes (and once more after
    the last), never while the window is still.
  - AC: unit test: a stream whose pad changes, then shows a prompt, gives one `term-pad` per change.
  - Status: `phone.Padder` / `TermPad`, `CoreEngine.Pad` (`engine.TabsPad()` and
    `engine.StatusBusy`, i-mux-core's `client_prompt` and `client_message`), read in
    `termMessages` at most every `padEvery`. `TestTermPad`.
- [x] **T160.2 The tab shows the other panel at the top, our tabs beside it** · M · D178 · needs
  i-mux-core E24
  - AC: `__peer-attach` gives its pane `@imux_peer_pad` and `pane-over-status-columns` from
    `term-pad` (our side panel's width + 1 until one comes; at most two thirds of the tab); while
    the other window is busy, two thirds of its first row show; TabPad counts `@imux_peer_pad`; no
    label line shows above the other window; an engine without E24 keeps the old look.
  - AC: unit tests: TabPad (goldens), peerview passes a `term-pad` on and drops a bad one; e2e:
    two projects of one engine, the second opened as a linked computer's project: its pane reaches
    the top, our tabs start at the other window's pad, a click on our first tab comes back, and the
    other panel closed there moves our tabs to its rail.
  - Status: `peerview.Window.Pad` (bounded, given again on a resize), `peerPad` in
    `commands_peer.go` (`pane-over-status-columns` first, then `engine.OptPeerPad`), `TabPad`
    counts it. `TestRunWindowPad`; e2e `TestLinkedProjectTabs` (the panel closed by a click
    through the tab bar's row). Machines' tabs over SSH (D73) keep their look.

## M159: Follow-ups from the second review (added 2026-12-06)

What a second look at the app, its CI history and the engine's nightly runs found after M158.
Open features already planned elsewhere (M122 worktrees and PRs, M110 Arena, second opinion,
recipes and broadcast, T115.5 phone notifications, T134.2) and the owner's own checks (T7.4,
T124.9, T90.10, T112.5, T115.7) stay where they are.

- [x] **T159.1 The engine keeps up under load** · M · deps: i-mux-core C12.14
  - AC: i-mux pins an engine whose nightly soak passes on Linux and macOS (i-mux-core C12.14).
  - Why: the engine's 1-hour soak failed two nights in a row (2026-12-05 on Linux, 2026-12-06 on
    macOS, both before C12.13): on macOS the server's loop did not answer for over a minute at
    45 min; on Linux its event queue filled (18 → 256 of 256) and attached clients grew 2 → 21.
    The goroutine dump shows the loop waiting in `render.Compose` for a pane's lock while the
    pane readers hold it parsing heavy output: the loop falls behind the output. The last good
    night (2026-12-04 04:25 UTC) came before i-mux-core C12.9–C12.11, a lead, not a finding.
  - Status: i-mux-core 9dd9f25 (C12.14), pinned with f964a53. Under the soak the server's loop ran
    90–95% busy (with -race), and after any slowdown, clients that had already gone kept getting
    full redraws until their removal got through the backed-up queue; on the slowest runners that
    never ended (6ad336f had it too, so not C12.9–C12.11). A client is now marked closed the moment
    its connection ends and is drawn no more. The soak's heap drift was the test's own
    connections (0a81415). The 1-hour soak with -race passed on Linux and macOS, with every fuzz
    target (run 48486635777, on f964a53). i-mux's `make ci` green against it.
- [x] **T159.2 Flaky e2e tests** · S · D179
  - AC: `TestTabStrip` and `TestRemovedDeviceSeesNothing` find the cause of their red runs and
    wait for the state they check, not for time; each run 30 times in a row here, and CI green.
  - AC (added 2026-12-09, from CI's history since 2026-12-03): the others that went red and
    passed on a rerun too: `TestEnvironments` and `TestExecByteExactArgv` (macOS), `TestRunRelay`
    and `TestRelayRoomKey` (Windows).
  - Status: the causes, from CI's logs:
    - `TestEnvironments` and `TestExecByteExactArgv`: the fake agents wrote their `.env` a line
      at a time and the harness read it as soon as it was there, half written. They now write it
      aside and rename it into place (`fake.sh`, `fakeagent`'s `writeWhole`).
    - `TestRunRelay` and `TestRelayRoomKey` (Windows): the relay's "refused" state was lost
      when the test read `relay-state.json` during its rename (D179). `paths.WriteFile` renames
      with `sysx.Rename` (`TestRenameWaitsForAReader`, run by Windows CI).
    - `TestRemovedDeviceSeesNothing` (Windows, 2026-12-05): a failed read of `devices.json`
      during its rename was taken for the device's removal. T150.1 fixed that 11 minutes later
      (f4ddf47), and it has not failed since.
    - `TestTabStrip` (Windows, 2026-12-06): `@imux_tabs_x` read empty once, on the engine from
      before C12.13, the fix of its freeze. It has not failed since, nor in 60 runs here, 30 of
      them on one CPU. It now waits for the strip's state and, on a miss, prints the whole of it.
    - Each test 30 times in a row here, the unit tests under `-race`: all passed.
  - Why: they turned release CI red and passed on a rerun (`TestTabStrip` in v0.100.2's run,
    `TestRemovedDeviceSeesNothing` around v0.98.0). M158 fixed the same kind in `TestPhoneAnswer`
    and `TestSidebar`.
- [x] **T159.3 The Remote server rests when idle** · S · D180
  - AC: the Remote server waits for events (a change, a request, a timer that is due) instead of
    looking every 250 ms; its idle CPU measured before and after.
  - AC (added 2026-12-09): nothing it sends changes, nor when: the agents every 2 s, a watched
    screen every 250 ms, a whole window's output and pad, a removed device's stream ending at
    once (from this process and from another), the heartbeat and the poll's end; every phone and
    linked-computer test, unit and e2e, passes unchanged.
  - Status: `Server.wakeup`, `wake` and `wakeAll` (a device's wake reaches all of its streams),
    `idleFor`, `term.padWait`; `Store.changed` and `serverPID`/`holdServerLock`
    (`internal/phone/wake.go`), and SIGUSR1 in `ServeFollowing`. Measured on Linux, one linked
    computer polling, nothing changing: the server 1.0–1.1 ms of CPU a second before, 0.4 after;
    the engine unchanged. With the real server, `imux phone readonly` and `forget` from another
    process reached an open stream in 13–18 ms. `TestDeviceChangeWakesStreams` (fails without
    `Store.changed`), `TestRequestWakesEveryStream`, `TestServerPID`.
  - Status (review): two findings, both fixed. A phone turning its lock on could be shown its
    lock screen for up to 2 s: the lock's saving woke its stream before the unlock was recorded
    (`lock-set` records the unlock first; `TestLockSetStaysUnlocked` caught it in 6 of 10 runs
    without the fix). A watched screen was looked at 250 ms after the last look ended rather than
    began (`feed.nextScreen`, as the ticker kept it; `TestScreenEveryFromItsLook`). And a server
    starting while another process looks at `server.lock` waits that out (at most 0.1 s).
  - Why: it is always on (it serves the phone and linked computers), so its polling costs a
    little CPU all day, on every computer.
- [x] **T159.4 Less memory per pane** · S · deps: i-mux-core C12.16
  - AC: i-mux pins an engine with less memory per filled pane (i-mux-core C12.16).
  - Why: the engine's benchmark measures 30.3 MiB per pane with a full 50,000-line history
    against tmux's 24.8 MiB: within the 2× target, but i-mux keeps many panes open.
  - Status: i-mux-core 45a638b (C12.16), pinned with f964a53: a history line's header takes 56
    bytes instead of 64, and a full history keeps no spare lines, so a filled pane takes 28.7 MiB
    instead of 31.2 (same-round −1.9 MiB, lower in 5 of 5 rounds; tmux 21.6). Throughput,
    key→screen, startup and program start are unchanged, the round trip too over 12 rounds
    (−0.01 ms). A pane of colourful output still takes about 3× tmux's memory (40-byte extended
    cells against tmux's 24, and Go's GC headroom): left for later.
- [x] **T159.5 A bound on a pane's waiting input** · XS · deps: i-mux-core C12.15
  - AC: i-mux pins an engine that bounds a pane's pending input (i-mux-core C12.15).
  - Status: i-mux-core fcf8038, pinned with 75f323f (T159.6): no more than 64 MiB of input waits
    for a program, a pane's or a popup's; a write that would pass it is dropped whole and returns
    at once, and the clients of the pane's session see "Input to pane %N dropped: its program is
    not reading" once per overflow. Nothing in i-mux changed. Verified here from an export: i-mux's
    `make ci`. The engine's benchmark against d5fb8cf (Linux, 10 rounds in alternating order):
    startup median 248 → 253 ms within each one's own spread (229–263 and 235–286 ms, 5 rounds
    slower and 5 faster, tmux 3 ms slower in the same runs), key→screen p99 the same, throughput
    1.69 → 1.63 s, round trip 1.29 → 1.27 ms.
  - Why: since C12.13 (T158.12) input to a program that never reads it waits in memory without
    a limit, as in tmux; a stuck program fed a large paste should not grow the engine forever.
- [x] **T159.6 A program's output never stops the engine** · XS · deps: i-mux-core 75f323f
  - AC: i-mux pins an engine where REP (`CSI b`, repeat the last character) with the cursor past
    the right edge writes nothing, as in tmux, instead of ending the server (i-mux-core 75f323f,
    with a regression test on the exact input its fuzzing found).
  - Why: the engine's nightly fuzzing failed on 2026-12-07 (FuzzTerminal, not the soak): with the
    cursor past the right edge (a narrower alternate screen leaves it there), REP got a negative
    count, and the panic in a pane's reader ended the whole server, every pane of every project
    with it. Every engine since 2026-11-15 (i-mux-core C1.4) has it, v0.101.0's too. Reproduced
    here: a pane that printed `ESC[?1047h ESC[1;10H 0`, was narrowed to 5 columns by
    `split-window` and printed `ESC[b` ended a d5fb8cf server; a 75f323f one stayed up.
  - Status: pinned (75f323f: REP repeats nothing there, as tmux's loop runs zero times;
    `TestRepeatPastTheRightEdge` and FuzzTerminal's input as a seed). i-mux's `make ci` green
    against an export of it. The engine's benchmark against fcf8038 (5 rounds): every number within
    fcf8038's own spread.
- [x] **T159.7 A slow config or a busy machine never stops the engine starting** · S · deps:
  i-mux-core C12.18
  - AC: i-mux pins an engine that opens its socket before it runs its config, as tmux 3.8 does
    (`server_create_socket` first), the first client's command waiting until the config has
    loaded; a slow `run-shell` in a sourced config (`engine.local.conf`) delays that command, not
    the server's start. Then i-mux's wait for a starting server is checked against it.
  - AC (added 2026-12-10, D182): a command list that can start the server (`new-session`,
    `start-server`, `attach-session`, `list-keys`, `list-commands`) waits up to 30 s, every other
    command 5 s as before; no retry. Unit test: the limits each command list gets; e2e: with
    `run -d 6` in `engine.local.conf`, `imux claude -d` starts the project 6 s later instead of
    failing.
  - Status: pins i-mux-core 6791472 (C12.18: the socket first, as tmux 3.8; its CI, the 1-hour
    soak on Linux and macOS and every fuzz target green). `Client.Run` gives a list with a
    server-starting command `StartTimeout` (30 s), others 5 s. `TestStartingCommandWaits`; e2e
    `TestSlowConfigStillStarts` (`run -d 6`: started after 6.2 s; with 5 s it failed as on
    2026-12-09, `engine: signal: killed`).
  - Why: the engine ran its whole config before it listened, so a starved machine or a slow
    shell job in a sourced file left no socket for seconds: on 2026-12-09 three e2e tests here
    failed at once (`imux claude -d: engine: signal: killed`, the server up 5 s without its
    socket) while the machine was busy compiling and swapping. A slow Windows machine, or a slow
    line in a user's `engine.local.conf`, could stop i-mux from starting the same way.
- [x] **T159.8 An agent's finished work stays unseen until someone looks** · XS · deps: i-mux-core
  f100553
  - AC: i-mux pins an engine that ends a client once (i-mux-core f100553), so a session's
    `session_attached` never goes below 0.
  - Why: ending a client sends it its last output, and when that send failed too (a client too
    slow, or its connection gone) the client was ended again inside the first end: its session's
    count went down twice, to −1, which the formats' tests read as attached. The sidebar then
    marked an agent's finished work seen and reset its "✓ N" while nobody looked, and with a
    second client attached the count read 0, so `imux ls` showed the session detached. Every engine
    since i-mux-core C2.7 had it, v0.101.1's too.
  - Status: pinned (f964a53 carries f100553: a client's end runs once; `TestClientEndedOnce`
    fails before it with "-1 attached"). i-mux's `make ci` green against it.

- [ ] **T159.9 Windows: a test's folder still in use at its end** · S
  - AC: the Windows e2e tests whose temp folder cannot be removed at their end ("being used by
    another process") find which process still holds it, and the harness ends it (or waits for
    it) before the folder is removed; CI's Windows job green three runs in a row.
  - Why: `TestPaneDiedFallbackSpec` went red that way on Windows twice (runs 48390118377 with
    `TestRecentInPicker`, and 48833449101, v0.103.0's), passing on a rerun; its own checks had
    passed. `TestLinkedProjectTabs` went red twice too (48517344848, 48828595245): to be read.
  - Status: the cause, from i-mux-core: kill-server answers before the engine and its panes'
    programs have ended (a pane's job is ended with `TerminateJobObject`, which does not wait),
    and Windows cannot remove a folder a running program works in (the pane's shell, in the
    project's folder) or a file one holds open (the watcher's log). The harness's cleanup now
    removes the test's folders itself (`H.release`), again until nothing holds them, up to 15 s;
    what still holds them after that fails the test by name, with whether imux or the engine
    still runs. On Linux and macOS the first try removes them.
    `TestLinkedProjectTabs`: read, two other waits (Windows: back in the peer's tab; Ubuntu: the
    other panel closed by its icon), 20 runs in a row green here; its waits now name what they
    saw (`H.waitSeen`), and the first checks our client's project, not only tab 0, which the
    other project has too. Open until CI's Windows job is green three runs in a row.
  - AC (added 2026-12-11, from the second of those runs): `TestRunRelay` (unit) went red on
    Windows: `ClearRelay` could not remove `relay.json` while the server read it. A file
    removal is tried again while the file is open elsewhere, as a rename is (`sysx.Remove`,
    D179), with a Windows test like `TestRenameWaitsForAReader`.
  - Status: `sysx.Remove` (Windows: tries again while in use, up to a second; Unix:
    `os.Remove`), used for the phone store's shared files (`relay.json`, `relay-state.json`,
    `relay-last.json`, `pending.json`, `server.json`); `TestRemoveWaitsForAReader` (Windows).

## M158: Fixes from a review (added 2026-12-06)

The owner asked for a review of the app and for each problem found to be fixed, surely and
without breaking anything.

- [x] **T158.1 Detached processes start clean** · S · D175
  - AC: the Remote server, the watcher, the web server and a scheduled run start without
    `TMUX`, `TMUX_PANE`, `IMUX_PANE`, `IMUX_AGENT` and the agent session markers; the user's
    own variables stay; unit tests (the filter; each command gets it), each failing without the
    filter; the installed server, turned on from an agent's pane, checked to start clean.
  - Status: `engine.DetachedEnv`; `phone.serveCmd`, `watch.runCmd`, `webview.serveCmd`,
    `auto.launchCmd` and `autoEnv` use it. `TestDetachedEnv`, `TestDetachedCommandEnv` (phone,
    watch, webview, auto), `TestAutoEnv`. Checked live: the installed server, restarted onto the
    new binary from one started in this agent's pane, runs `remote_run`'s `env` without any of
    them (`AI_AGENT` added after that check found it).
- [x] **T158.2 `remote_run`'s timeout ends what it started** · S · D175
  - AC: the command runs in a group of its own; the timeout ends the group;
    `KillGroupOnCancel` keeps a command's own process attributes (Windows' command line); a
    unit test: a child started by the shell is gone after the timeout.
  - Status: `rwExec` calls `sysx.KillGroupOnCancel`, which now keeps `SysProcAttr`.
    `TestRWExecTimeoutEndsChildren` (fails without it: the child outlives the timeout),
    `TestRWExecEndsOnItsOwn`.
- [x] **T158.3 An update waits for running remote commands** · M · D175
  - AC: the server restarts on a new binary once no `remote_run` runs, at the latest
    `RWMaxTimeout` + 1 min after it saw it; `server.json` has `follows` and `exe`; `Ensure`
    leaves a following server of the same binary to restart itself, and restarts the others as
    before; unit tests for each.
  - Status: `phone.CloseRemoteWork` and the gate `rwEnter`/`rwLeave` (a command while it
    restarts: 503 with why, shown by the other computer); `untilUpgraded` takes `idle` and
    `maxWait`; `ServeFollowing` writes `follows`/`exe`; `Info.followsBinary` in `Ensure`. The
    Remote server, the watcher and the web server `engine.Detach()` at start (T158.1).
    `TestRemoteWorkGate`, `TestRemoteWorkGateForced`, `TestFollowsBinary`,
    `TestEnsureLeavesFollowingServer`, `TestUntilUpgradedWaits`, `TestRWError`, `TestDetach`;
    the wait and `Ensure` tests fail without their change.
- [x] **T158.4 Removing a linked computer ends its here agents** · M · D176
  - AC: `imux peer rm` closes that computer's here projects and clears what i-mux wrote in their
    folders, leaving other files; the confirmation says so; unit tests (the cleanup keeps a
    stranger's file); e2e: a here agent's project is gone after `peer rm`.
  - Status: `endHereWork` (`hereSessions`, `clearHereFolders`) after `peer.Remove`;
    `peer.remove_title` says it. `TestClearHereFolders`; in e2e `TestLinkedNewAgent` (fails
    without the call), this computer's own project kept.
- [x] **T158.5 peers.json under a lock** · XS · D177
  - AC: every change of peers.json holds `peers.lock`; a test: concurrent adds all stay.
  - Status: `peer.locked` around `Add`, `update` (`SetOff`) and `Remove`.
    `TestConcurrentChanges` (without the lock 1 or 2 of 24 stayed).
- [x] **T158.6 A broken state.json is kept aside** · XS · D177
  - AC: `state.Update` copies an unparsable state.json to `state.json.broken` before writing;
    a test.
  - Status: `state.keepBroken` under Update's lock. `TestBrokenKeptAside` (fails without it).
- [x] **T158.7 `imux peer` and `imux machine` alone list** · XS · D177
  - AC: both print their list; tests.
  - Status: no argument is `ls`. `TestAloneLists` (fails without it).
- [x] **T158.8 Tests clean up after themselves** · S · D177
  - AC: a stopped test engine's socket file is removed; a test binary sweeps test servers and
    sockets older than an hour, and the engines built more than an hour ago; a test of the sweep
    (a fresh one stays).
  - Status: `testutil.StopEngine` (the e2e harness, the machines e2e, the engine's and the
    sidebar's real clients) and `testutil.SweepEngines` (from `testutil.Engine` and the e2e
    `engineBin`); only `imux-test-*` and `imux-sidebar-test-*` sockets, a socket removed only
    once nothing answers on it. `TestSweepSockets`, `TestSweepStopsLeftServer` (fails without the
    stop), `TestStopEngineRemovesSocket`, `TestSweepBuilt`. Its first run here cleared about 10,500
    socket files, two left test servers with their watchers and agents, and 179 built engines.
    The stop runs with the test's environment, which tells the engine where its socket is
    (`LOCALAPPDATA` on Windows): with the binary's own it missed every Windows e2e server in
    v0.100.5's CI. `TestStopEngineWithTheTestsEnvironment`.
- [x] **T158.12 The engine never stops on a program not reading its input** · XS · D177
  - AC: i-mux pins the engine with i-mux-core's C12.13: a pane's input is written by a
    goroutine of its own, so a program that does not read it (busy, or waiting for the engine
    itself, as the sidebar does) no longer stops the engine and every command after it.
  - Why: the `kill-pane` that never answered on v0.100.5's Windows CI (T158.11): a diagnostic run
    on Windows found closing a pseudo console never waits, but a write to a program not reading
    its input does, every time; a raw-mode program on macOS too.
  - Status: `go.mod` pins i-mux-core 66cbe64 (C12.13, with C12.12); its tests fail without the
    fix on macOS (`TestWriteToProgramNotReading`) and the Windows one in its CI.
- [x] **T158.11 A hung engine call fails its test, not the run** · XS · D177
  - AC: every engine command an e2e test runs ends after a time limit (30 s, times
    `IMUX_E2E_SCALE`) with an error that names the command, so the test fails at once with its
    dump, and the other tests go on; a test: a call that never answers returns that error.
  - Why: on v0.100.5's CI one `kill-pane` on Windows never answered and held `TestSidebar` for 41
    minutes, until the 45-minute limit ended the whole run with no word of what hung (the rerun
    passed).
  - Status: the e2e harness's `runEngine` (`h.engine`, the machines test's other engine), with
    `WaitDelay`. `TestEngineCallTimeout` runs the test binary as a call that never answers
    (without the limit it holds until go test's own).
- [x] **T158.10 A removed computer's state stays removed** · XS · D177
  - AC: the watcher writes a computer's state under `peers.lock`, only while the same pairing
    is linked; a test: no state file after removal.
  - Status: `peer.WriteStateOf` in `watchPeer`. `TestStateAfterRemove` (fails with a plain
    write).
- [x] **T158.9 Dead code** · XS
  - AC: `rwWrite.size` and the translation keys nothing uses removed; `make ci`.
  - Status: `rwWrite.size`; 11 keys in both languages (`cmd.phone`, `rail.phone`, `file.edit`,
    `git.branches`, `git.new_branch`, `machine.add_tip`, `prompt.open`, `sidebar.help`,
    `sidebar.limits`, `sidebar.rename`, `split.title`), found by no literal in the code.

## M157: The phone server is the Remote server (added 2026-12-06)

The owner asked that the server's name say what it is: phones, other computers and the remote
tools all reach it.

- [x] **T157.1 `__remote-serve`** · XS · D174
  - AC: the server starts as `imux __remote-serve` and restarts with a new binary under that
    name; `__phone-serve` stays a hidden alias; its messages say "the Remote server"; its folder
    and package unchanged; a test.
  - Status: `phone.ServeCommand`; `Ensure` and the restart (D171) use it; `__phone-serve`
    registered beside it. `TestRemoteServeName`.

## M156: A linked computer's agent shows its cursor (added 2026-12-06)

User report on v0.100.2: the prompt of a linked computer's agent had no cursor, where an agent
of this computer shows one.

- [x] **T156.1 The cursor in the screen and in the tab** · S · D173
  - AC: the screen message carries the cursor (column, line in the text, shown); the screen-alone
    tab puts the terminal's cursor there, below its status line, the lines down to it in sight;
    unit tests; e2e: the tab's cursor where the agent's is.
  - Status: `phone.Screen` `CursorX`, `CursorY`, `Cursor` (`CoreEngine.Screen`);
    `peerview.FitAt`, `View.RenderCursor`, the tab's draw places it. `TestViewCursor`; in e2e
    `TestLinkedComputer`.

## M155: The last tab's × keeps the project; a here agent once (added 2026-12-06)

User report on v0.100.1: closing a here agent's tab closed its project, where "No agents" was
expected; and with this computer linked to itself the here agent was listed twice, its second row
opening another left panel.

- [x] **T155.1 The last tab's × leaves "No agents"** · S · D172
  - AC: `CloseTab` of the only tab stops its panes and leaves the "No agents" pane; the
    confirmation says the project stays; e2e.
  - Status: `WS.emptyTab` (its "No agents" pane kept, else its first pane, the others killed);
    `close.last_tab_title`; `TestCloseTab` closes the last tab too.
- [x] **T155.2 A here agent's folder is not a linked computer's project** · S · D172
  - AC: the phone server marks projects under `~/.imux/remote/`; `peer.Projects` leaves them out;
    tests.
  - Status: `paths.Remote`, `phone.IsMirror`, `Project.Mirror`; `TestIsMirror`,
    `TestProjectsLeaveMirrors`, and in e2e `TestLinkedNewAgent`.

## M154: The phone server follows an update; a + for a linked project's new agent (added 2026-12-06)

User report on v0.100.0: a "here" agent's remote tools all failed with "the other computer answered
400" (this computer linked to itself, its phone server still the one started before the update);
and the New agent… item was hard to find behind a right-click.

- [x] **T154.1 The phone server restarts with a new binary** · S · D171
  - AC: `__phone-serve` stops and starts again with the new executable when `selfexec` sees one;
    a 400 to `rw-*` is said as an older i-mux there; a test.
  - Status: `untilUpgraded` in `runPhoneServe` (every 5 s), then `selfexec` `Exec`; `peer.rwError`
    (a 400: an older i-mux there; a 404, 403 or 422: the other computer's own words).
    `TestUntilUpgraded`, `TestRWError`, the missing folder in `TestRemoteWorkFolder`.
- [x] **T154.2 A + on a linked computer's project** · S · D171
  - AC: the row has a + when the pairing may act; its click opens New agent…; a test.
  - Status: `MachineView.CanAct`; the row's + (`peerNewAgent`) → `peer agent-menu`; in
    `TestLinkedComputers`.

## M153: A new agent for a linked computer's project, there or here (added 2026-12-06)

User request: use this computer's Claude (any CLI) on a linked computer's project; when a new agent
is opened for a linked computer, ask whether it runs there or here on its files.

- [x] **T153.1 The other computer's side: rw-list, rw-read, rw-write, rw-exec** · M · D170
  - AC: paths inside the project (new files' folders made inside it); writes in parts, put
    together, written beside and renamed; exec with a timeout and a cut output, `sh -c` /
    `cmd /C` behind build tags; a guest refused all, a read-only pairing lists and reads only;
    hello's `clis` kept in the linked computer's state; tests.
  - Status: `internal/phone/remotework.go` (`remoteWork`, `rwRead`, `insideNew`, `writeText`,
    `rwExec`, `capped`), `shell_other.go` / `shell_windows.go`; `peer.State.Clis`, `CleanClis`.
    `TestRemoteWork`, `TestRemoteWorkLimits` (".." stops at the project's folder, a link out of
    it and .git are refused).
- [x] **T153.2 The remote tools in i-mux's MCP server** · M · D170
  - AC: `.imux-remote` honoured only under `~/.imux/remote/`; four tools more, their calls over
    the pairing; the instructions say where the project is; tests with a fake remote.
- [x] **T153.3 New agent… asks where** · M · D170
  - AC: the project menu's New agent… lists "There" (its CLIs) and "Here" (this computer's);
    `imux peer agent <name> <session> <cli> --there|--here`; here: the folder, its files, i-mux's
    MCP registered in the CLI when it is not, the agent started as a project of its own; e2e:
    a "here" agent's folder and its marker, a "there" agent started on the other side.
  - Status: `WS.PeerNewAgentMenu` (and New agent… in `PeerProjectMenu`); `peer agent-menu`,
    `peer agent` → `agentThere` (act new with the CLI, refused when it is not installed there) or
    `agentHere` (`ensureSelfMCP`, `remoteFolder` with `.imux-remote`, AGENTS.md, CLAUDE.md and
    GEMINI.md; Start, or one window more when the folder's project is open; shown on the
    client). `TestRemoteFolder`, menus in `TestPeerItemMenus`, e2e `TestLinkedNewAgent`.

## M152: This computer linked to itself opens no project whole (added 2026-12-06)

User report on v0.99.0 (screenshot): with the computer linked to itself, a click on its agent
opened a tab that showed itself, nested, and the left panel was gone.

- [x] **T152.1 Linked to itself: the screen alone** · XS · D169
  - AC: a peer whose device id is one of this computer's phone devices opens its agents and
    terminals as D162 and its projects as their menu; the menus offer no whole window; a test
    with a phone store holding the peer's device id.
  - Status: `wholeWindow` / `linkedToSelf` (`internal/cli/commands_peer.go`). `TestLinkedToSelf`;
    e2e `TestLinkedToSelfScreenOnly` (no stream client, the agent's screen beside the left panel).

## M151: A linked computer's project, whole (added 2026-12-06)

User report: opening a linked computer's project shows one screen, not its window; no git, no
Continue in. Wanted: nearly the same as being there; then the phone alike.

- [x] **T151.1 The server attaches a stream client** · M · D168
  - AC: `term-open`, `term-in`, `term-size`, `term-close` on a named stream; `term` and
    `term-end` messages on it; refused for a guest, typing refused for a read-only pairing; the
    client ends with its stream and the device's removal; hello says `term`; tests with a fake
    attacher.
  - Status: `internal/phone/term.go` (`Attacher`, `termCmd`, `termMessages`), named streams in
    `events`, hello's `term`; `CoreEngine.Attach` and `engine.AttachStream` (`internal/engine/
    attach.go`), `cmd/imux` gives it i-mux-core's `engine.Attach` (E19, which bounds only the
    attach with its context). `internal/phone/term_test.go`.
- [x] **T151.2 The untrusted output filtered** · S · D168
  - AC: a stateful filter keeps text, CSI (not `t`), ESC with one final or a charset, and drops
    OSC, DCS, APC, PM, SOS and C1, across chunk boundaries; tests.
  - Status: `peerview.Filter` (`internal/peerview/filter.go`); `TestFilter` splits every case
    at every byte.
- [x] **T151.3 The tab: `__peer-attach`** · M · D168
  - AC: raw mode; output filtered to the terminal; input and the mouse sent in order, sizes on
    resize; reconnects; ends on `term-end`; restores the terminal; `peer project <name>
    <session>` opens it (sidebar-off, `@imux_peer`, `@imux_remote`); a project's click and an
    agent's or terminal's click open it when the hello said `term` and the pairing is not a
    guest's, else as before; e2e with a computer linked to itself.
  - Status: `peerview.RunWindow` (`window.go`) and `OpenTTY` (`tty.go`); `peer.Client.Term*`,
    `State.Term` from hello; `imux peer project`, `peer open` (whole unless `--screen`),
    `__peer-attach`, `openPeerProject` (`commands_peer.go`); the project row's click and the
    menus' "Open the project" / "Only this agent's screen". `TestWindow*` (`window_test.go`),
    `TestPeerItemMenus`, `TestLinkedComputers`; e2e `TestLinkedProjectWhole` (the stream client
    there, the agent's screen in the tab, typing reaches it, closing the tab ends the client).

## M150: Views of other computers are no terminals; removal on Windows (added 2026-12-06)

User report: with the computer linked to itself, opening its agent made a tab the linked computer
listed as a terminal, whose click opened another; CI's Windows job failed
`TestRemovedDeviceSeesNothing` (the stream ended at once).

- [x] **T150.1 A device is gone only when the file says so** · XS · D164
  - AC: `Store.Lookup` tells a device that is not there from a read that failed; `collect` ends
    a stream only for the first; a test with a devices file that cannot be read keeps the stream.
  - Status: `Store.Lookup`, `collect`. `TestUnreadableDevicesKeepTheStream`.
- [x] **T150.2 Views of other computers left out** · S · D167
  - AC: the phone server's projects leave out panes with `@imux_peer` or `@imux_remote`; the
    sidebar's AGENTS too; tests for both (the e2e: a linked computer's own tab is not among its
    terminals).
  - Status: `CoreEngine.Projects` (`internal/phone/engine.go`) and the sidebar's `raw.view`
    (kept for its window, so its sidebar does not take the tab for empty). e2e
    `TestLinkedComputer` checks both (without the change the tab was listed as terminal "imux").

## M149: The binary's budget at 24 MiB, measured on Linux (added 2026-12-05)

CI's size job failed on v0.98.0 (16,785,568 bytes, over 16 MiB) while `make ci` here passed: it
measured macOS's smaller binary. The owner set the budget to 24 MiB.

- [x] **T149.1 24 MiB, the Linux binary** · XS · D166
  - AC: `make size` builds `bin/imux-linux-size` (GOOS=linux GOARCH=amd64) and fails above
    25,165,824 bytes; CI's step and the check-before-push skill say 24 MiB; CI's size job passes.
  - Status: the Makefile's `size` (and `clean`), `.github/workflows/ci.yml`, the skill. Here:
    16,806,048 bytes for linux/amd64.

## M148: Linked computers in the Agents view (added 2026-12-05)

User request: open the other computer's projects in the Agents panel, with terminals and whatever
else is allowed, safely; Remote only for connected / disconnected / remove; removing takes it out
of Agents; opening its terminal took the left panel away.

- [x] **T148.1 A stream per tab** · S · D165
  - AC: `/api/events?s=<id>` and `watch`'s `stream`: the watched pane is kept per stream; without
    them, per device as before; `peer.Client` sends both; tabs of one computer no longer close
    each other; a test watches two panes of one device on two streams.
  - Status: `Cmd.Stream`, `watchKey`, `streamRe`, `feed.stream` (`internal/phone/server.go`);
    `Client.Events(ctx, stream, …)`, `Client.Watch(ctx, pane, stream)`; `streamName` in the tab.
    `TestStreamsWatchTheirOwn`. The tab no longer closes the computer's other tabs nor the left
    panel.
- [x] **T148.2 Agents and terminals in the Agents view** · M · D165
  - AC: the linked computers' sections in the Agents view (title, state, fold; projects, agents,
    terminals); Remote's row per linked computer opens its menu; menus for an agent or terminal
    (Open, Close…), a project (New terminal), the title (Connect / Disconnect / Remove…); acting
    only when the pairing may (`imux peer act`); the tab keeps the left panel.
  - AC: tests: the view with a connected, an offline and a disconnected computer; a guest's
    menus have no actions; the actions' commands; the e2e opens an agent from the Agents view and
    the window keeps its sidebar.
  - Status: `linkedSections` / `peerRow` (`internal/sidebar/machines.go`), terminals in
    `peer.Projects` (`machine.Pane.Shell`, `Project.NewIn`), `PeerItemMenu` / `PeerProjectMenu` /
    `PeerCloseMenu`, `imux peer item-menu|project-menu|act`, `peerCanAct`; the tab adds the
    window's sidebar. `TestLinkedComputers`, `TestPeerItemMenus`, `TestPairAndFollow`; e2e
    `TestLinkedComputer` (Agents, Remote's row, the tab's left panel); docs/GUIDE.md.

## M147: A removed device sees nothing more (added 2026-12-05)

User report on v0.97.1: after the owner removed a friend's browser, its commands were refused but
it still saw the owner's screens.

- [x] **T147.1 The stream ends with the device** · S · D164
  - AC: `collect` reports a device that is gone; `events` ends its stream, `poll` answers 401.
  - AC: tests: a device removed while its stream is open gets no message after it and the
    stream ends; a waiting poll gets 401 (both fail before the change).
  - Status: `collect` returns `gone`; `events` returns, `poll` answers 401
    (`internal/phone/server.go`). `TestRemovedDeviceSeesNothing` (without the change the removed
    device was sent the next screen).

## M146: A copied link lasts, the phone server follows an update (added 2026-12-05)

User report on v0.97.0: linking this computer to itself said "refused"; the phone server still
ran the morning's binary.

- [x] **T146.1 The copied link and the server's version** · S · D163
  - AC: the Connect dialog's Close drops the code only when it was not copied; a used, expired
    or dropped code is said in words by `imux peer add` and the With a link… dialog.
  - AC: `Info.Version` in `server.json`; `Store.Ensure` restarts a server of another version;
    `EnsurePhone` calls it whenever access is on.
  - AC: tests: closing after Copy keeps the code, closing without it drops it; a server record of
    another version is replaced.
  - Status: `Model.copied` (`internal/remotedialog`), `peer.ErrCodeGone` and `peer.code_gone`;
    `Info.Version` / `Info.Stale`, `Store.Ensure`, `EnsurePhone`. `TestCopiedCodeOutlivesDialog`,
    `TestServerVersion`, `TestPairAndFollow`, `TestPeerCommands`.
- [x] **T146.2 Devices written one at a time** · S · D163
  - AC: Pair, Forget and every update of a device take `devices.lock`; a test removes a device
    while another goroutine touches it many times, and it stays removed (fails without the lock).
  - Status: `Store.locked` (`internal/phone/store.go`) around `Pair`, `Forget` and `update`.
    `TestForgetWhileTouched` fails at its first round without it; `TestWatchPeer` failed under
    load for this reason.

## M145: Another i-mux from a link: guests, linked computers, their agents in a tab (added 2026-12-05)

User request: someone else runs i-mux with a relay, Tailscale or on the same network; they hand
over a link, safely; it goes into our i-mux, which then shows their projects and agents, opens
them, and lets us leave easily.

- [x] **T145.1 Guests** · M · D160
  - AC: the Connect dialog's "This device or one of mine" / "Someone else"; `remote connect
    --guest`; a guest's pairing starts read only; the server filters a guest's projects (no
    shells, no pane) and refuses its terminals, files, git, changes, actions, Approve, off; hello
    says so; THIS COMPUTER and Access settings show "guest".
  - AC: tests in `internal/phone` for every refused op and the filtered projects; the dialog's
    choice.
  - Status: `Pending.Guest`, `Device.Guest`, `NewPairingFor`; `guestOps` and `forGuest` in
    `server.go` (and photos refused in `upload.go`); `forRow` in the dialog. `TestGuest`,
    `TestOwnersDeviceIsNoGuest`, `TestCodeForSomeoneElse`.
- [x] **T145.2 The client and `imux peer`** · M · D161
  - AC: `internal/peer`: the three link forms parsed (http only for a LAN or loopback address,
    https otherwise; a relay's `c=` as the app reads it), pair, sealed commands and polls, the
    store (0600) and state files; `imux peer add|ls|connect|disconnect|rm`.
  - AC: tests against `phone.Server` over httptest: direct and through a relay-like prefix,
    pairing once, a refused token, a removed device seen as refused, the projects turned into a
    machine's state with untrusted text cleaned.
  - Status: `internal/peer` (`ParseLink`, `Pair`, `Client.Poll` / `Cmd` / `Send`, the store and
    its state, `NameOf`), `internal/cli/commands_peer.go`. `TestParseLink`, `TestPairAndFollow`
    (directly and through a relay-like prefix), `TestGuestPeer`, `TestStore`, `TestPeerCommands`.
- [x] **T145.3 Following and the view** · M · D161
  - AC: the watcher follows every connected peer (long poll, retry, notifications as
    machines'); OTHER COMPUTERS lists peers with 🔗, folds, menus (Disconnect / Connect,
    Remove…); its + offers Over SSH… and With a link… (a dialog with a field).
  - AC: unit tests for the view and the menus; e2e: a second i-mux's phone server in the test,
    `imux peer add` with its link, its agent listed in the sidebar.
  - Status: `keepPeers` / `watchPeer` (`internal/cli/peers_watch.go`), peers in the sidebar's
    machines (`MachineView.Peer`, `peerMark`), `AddComputerMenu` / `PeerMenu`, the link dialog
    (`remotedialog.LinkModel`); `Client.Events` for the tab's stream, apart from the polls.
    `TestWatchPeer`, `TestLinkedComputers`, `TestComputerMenus`, `TestLinkDialog`, `TestEvents`;
    the e2e comes with T145.4.
- [x] **T145.4 The agent in a tab** · M · D162
  - AC: `imux __peer-view`: the status line, the screen fitted, keys sent, read-only said; only
    SGR kept (a test feeds OSC 52, a title, cursor moves and C1 bytes and finds none); a click on
    a peer's agent opens it in a tab.
  - Status: `internal/peerview` (`Sanitize`, `Fit`, `Input`, `Batches`, `View`, `Run`);
    `imux peer open`, `__peer-view` (`commands_peer.go`). The server sends a new hello when a
    device is made read only or allowed control. `TestSanitize`, `TestFit`, `TestInput`,
    `TestView`, `TestHelloAgainOnReadOnly`; e2e `TestLinkedComputer` (this i-mux linked to its own
    phone server: listed with 🔗, the agent's screen in a tab, typing refused then allowed,
    Disconnect closes the tab); docs/GUIDE.md "Someone else's i-mux, from a link".

## M144: CONNECTION and DEVICES in the Remote view (added 2026-12-05)

User report on v0.96.1: the relay's row and the devices sit together with nothing saying which is
which.

- [x] **T144.1 Headings in THIS COMPUTER** · XS · D159
  - AC: CONNECTION over the reach row (state on the right, colored), a blank row, DEVICES with
    the count over the devices or "No device connected"; headings without actions; every row as
    wide as the view; `TestRemoteThisComputer` checks them.
  - Status: `subhead` and `reachRow` in `internal/sidebar/remote.go`.

## M143: Remote, clearer, and its code fits (added 2026-12-04)

User report on v0.96.0 (screenshot): the line "Off: no device can reach it" opens the same page as
Connection settings…; Connect a device and Connection settings read alike; the QR code did not
show, only its link.

- [x] **T143.1 One thing per row, Access settings** · S · D158
  - AC: the reach line has no action; the title's button connects a device; the row and the
    dialog's tab say Access settings (Erişim ayarları); the page says what it is for.
  - Status: `thisComputer` / `renderRemote` (`internal/sidebar/remote.go`), `rd.settings_intro`;
    `TestRemoteView`, `TestRemoteThisComputer`.
- [x] **T143.2 The code first, and it fits** · S · D158
  - AC: `qr.EncodeCompact` (level L first) and `Code.TerminalQuiet(2)`; the Connect page: the
    code under the tabs, the link under it, compacted in steps when short; the popup 95% high.
  - AC: tests: the relay's code is drawn in a 74×40 popup, the link under it; at 74×30 the
    window-too-small sentence; a QR at level L decodes the same text (the qr package's test).
  - Status: `qr.EncodeCompact`, `Code.TerminalQuiet`; the steps in `connectPage`
    (`internal/remotedialog`); `TestEncodeCompact` (level L's format is checked by
    `TestVersions`), `TestCodeFits`. A relay's code: 53 columns, 27 rows.

## M142: Remote: other devices and other computers in one place, and a real Connect dialog (added 2026-12-04)

User request: open the pairing link on another PC as well as on a phone; rename Phone to Remote,
take the rail's other Remote (SSH machines) into it; make the popup look professional.

- [x] **T142.1 The Remote view** · M · D155
  - AC: the rail has one Remote item, above Limits, that opens `ViewRemote`; the Phone item and
    the top Remote item are gone; the view shows THIS COMPUTER (On/Off pill that toggles, how it
    is reached, the devices with their menu, Connect a device…, Connection settings…) and OTHER
    COMPUTERS (the machines, + to add); both fold; the badges stay on the icon.
  - AC: `imux remote` with every `imux phone` subcommand; `imux phone` still works, hidden;
    user-facing words say device / Remote.
  - AC: unit tests: the rail's items; the view with access off, on through a relay, with devices
    and with machines; the clicks' actions.
  - Status: `internal/sidebar/remote.go` (`readAccess`, `renderRemote`), `WS.DeviceMenu`
    (`internal/workspace/remote.go`), `imux remote` in `commands_phone.go`. `TestRemoteView`,
    `TestRemoteThisComputer`, `TestDeviceMenu`. Connect / Connection open the old popup until
    T142.2.
- [x] **T142.2 The Connect dialog** · M · D156
  - AC: `internal/remotedialog`: Connect and Connection pages, tabs, buttons, keys and mouse;
    QR, link (cut in the middle), via, countdown, Copy link, New code, Close; "✓ Connected"
    closes it; expired offers New code; Connection: On/Off, relay connect (a field) and
    disconnect, Tailscale https in the background, devices' Read only and Remove (confirmed).
  - AC: unit tests with a fake backend: render at several sizes, clicks and keys on each
    button, pairing seen, expiry, the relay field.
  - Status: `internal/remotedialog` (Model, Render, Run); its Backend is
    `internal/cli/commands_remotedialog.go`; `newPairing` split out of `phonePair`, which prints the
    link too; the old letter popup is gone. `TestConnectPage`, `TestConnectionPage`;
    docs/GUIDE.md and the READMEs say Remote.
- [x] **T142.3 The app on a computer** · M · D157
  - AC: at ≥ 900 px the list and the screen side by side, the watched agent marked; a click on
    the screen takes the keyboard (keys and text sent, 25 ms batches), Esc Esc gives it back;
    narrower nothing changes.
  - AC: the server allows Home, End, PPage, NPage, DC and C-a … C-z; a read-only device is still
    refused; a test for the new keys and for an unknown one.
  - Status: `phone.Keys` grows in `server.go`; `wide()`, `setTyping` and `flushKeys` in
    `web/app.js`, `body.wide` in `app.css`; `TestServer` sends the new keys and refuses `M-x` and
    a key with a command. Tried in Chrome against a fake engine at 1470 px: the list beside the
    screen, "ls -la" sent as one text, then Enter and Ctrl+C as keys.
## M141: Fork a conversation (added 2026-12-04)

User request: a right-click on an agent in the left panel offers Fork, as the CLIs have: a
second conversation that keeps the first one's context, opened where the user says, with its
history there. Order: T141.1, then T141.2.

- [x] **T141.1 Fork from the sidebar, the pane menu and History** · M · D154
  - AC: ⑂ Fork… in the agent's menu (sidebar row), the pane menu and History's conversation
    menu opens the places (right, left, below, above, new tab); `imux fork` does the same. Claude
    starts with `--resume <id> --fork-session --session-id <uuid>`, Codex with `fork <id>`,
    Copilot resumes and gets `/fork` once its screen is still, OpenCode and Antigravity start
    with a summary ("Fork (summary)…"); `fork_args` and `fork_command` in `[agents.<id>]`. The
    fork has the source pane's folder and environment and the name `<name> ⑂`; nothing to fork
    says so; the source pane is not touched. Unit tests: launch arguments and trail entry per
    kind, the places, the menus, a summary fork's handoff, Copilot's keys.
  - Status: `WS.Fork` and `ForkMenu` (`internal/workspace/fork.go`), `imux fork`
    (`internal/cli/commands_fork.go`); `TestForkSpec`, `TestForkClaudePane`, `TestForkPlaces`,
    `TestForkNothing`, `TestForkSummary`, `TestForkCommandCopilot`, `TestForkMenus`. Not run with
    the real CLIs (tests never start them); Codex is not installed here.
- [x] **T141.2 Forks found and marked in History** · S · D154 · deps: T141.1
  - AC: a fork's trail entry (`fo`) is discovered as its own conversation, never the source's
    (by id for Claude, as a resumed run's fork for Codex and Copilot); the state's `forks`
    remembers its origin; History and its search show ⑂ on forks. Unit tests: discovery with
    the source and the fork both written, History rows.
  - Status: `Discover` returns no conversation for a fork not written yet, `forkOf` leaves the
    source out and takes one written since the run began; `RememberNames` fills `forks`.
    `TestDiscoverFork` (fails without the change) and `TestHistoryMarksForks`.

## M140: Editors merge back, the tab bar takes drops, the editor named after its file (added 2026-12-04)

User report: a file split off into a second editor cannot be put back: dropped on the other
editor's tabs it makes a third editor. A file dragged up onto the tab bar, or an agent dragged
there by its label, should open in a new tab. The big "Editor" on the editor's tab and border says
nothing; the file's name would.

- [x] **T140.1 The editor named after its file** · S · D153
  - AC: an editor pane's label is the name of the file it shows and follows it; an Editor tab's
    name in the tab bar is the file its editor used last shows; a `#` in a name shows as `#`.
  - AC: unit tests: the label set with the tabs (the host's commands), the Editor tab's name from
    the sidebar's model, a name with `#`.
  - Status: `editpane.Title` / `Tabs.Title`; `Host.Publish` sets `@imux_label`, `makeTab` and
    `run` name a new editor and its tab; the sidebar's `Gather` names an Editor tab from the
    window's `@imux_editor`. `TestPublishNamesTheEditor`, `TestGatherEditorTab`; e2e
    `TestEditorTab`. The `editor.label` / `editor.tab` strings went.
- [x] **T140.2 A file dropped on another editor's tabs moves into it** · S · D152 · needs
  i-mux-core C12.9
  - AC: editors set `pane-drop-header 1`; `__drop` reads `drop_x`/`drop_y`; a file dropped on an
    editor's first line goes into that editor at that place (moved from an editor, opened from
    the sidebar); the editor left without files closes.
  - AC: unit tests: the place from the column (before, after, last; an open file's tab moved);
    e2e: two editors, a tab dropped on the other's strip leaves one editor with both files in
    order.
  - Status: `NewHost` sets `pane-drop-header 1`; `__drop --x --y` gives `Request.At`;
    `Editor.dropPlace` and `Open`. `TestDropOnTheStrip`; e2e `TestMergeEditors` (fails on an
    engine without E23).
- [x] **T140.3 Files dropped on the tab bar** · M · D152 · needs i-mux-core C12.10
  - AC: on a tab: opened in that tab's editor, else in a new editor beside its agent, the tab
    shown; outside the tabs: a new Editor tab at the end of the bar with the file and a sidebar;
    from an editor the file moves with its edits, from the sidebar it only opens.
  - AC: unit tests: the editor's move for `window` and `new`; e2e: an editor's tab dropped on the
    bar's blank part makes a tab, a file of Files dropped on another tab opens there.
  - Status: `editpane.OpenIn`, `editpane.NewTab` (`new-window -a -t <session>:{end}`, the
    sidebar as wide as the drag's tab's), `Host.MoveTo`'s `window` and `new`, `__drop`'s sides.
    `TestDropOnTheTabBar`, `TestNewTab`, `TestOpenIn`; e2e `TestDropFilesOnTabBar`.
- [x] **T140.4 A pane dropped on the tab bar makes a tab** · S · D152 · needs i-mux-core C12.11
  - AC: an agent dragged by its label onto the bar outside the tabs gets a tab of its own, with a
    sidebar; the tab it left closes when only its sidebar is left; an editor moved so makes an
    Editor tab; a pane moved within a window whose sidebar is hidden gets none.
  - AC: e2e: one of two agents of a tab dragged onto the bar's blank part.
  - Status: the `pane-moved` hook passes `#{hook_pane}`; `__pane-moved`'s `movedToNewTab` adds
    the sidebar (an editor's window marked first). e2e `TestDragPaneToNewTab` (an agent, then an
    editor).

## M139: Names that stay apart, terminals that come back, i-mux's editor first (added 2026-12-04)

User report: on a friend's computer two agents of one project, named differently, both ended up
with the same name, and History shows the same name again and again. After quitting i-mux the
terminals that were open were gone. Files should open in i-mux's editor unless another is chosen,
with Vim still a choice, and without the menu comparing it to another editor.

- [x] **T139.1 Unique names in a project** · M · D149
  - AC: `WS.SetName` gives a pane its name, or the next free `name N` when another pane of its
    project has it (case ignored); rename, History and `imux name`, a conversation brought back,
    a named start and Restore all use it; a rename that had to change the name says so.
  - AC: a conversation is named from a pane's current run as Discover finds it, from an earlier
    run only by its recorded file or id; one claimed by two named panes gets no name.
  - AC: unit tests: two panes renamed to one name end up `x` and `x 2`; two Claude runs of one
    folder without recorded files do not take each other's names (fails before the change).
  - Status: `WS.SetName`, `FreeName` and `runRef` in `internal/workspace/names.go`; `RefFor`'s
    recorded part is `refKnown` (`delta.go`). `TestUniqueNames`, `TestNamesOfSameFolderRuns`
    (fails with the old guess).
- [x] **T139.2 Terminals restored** · M · D150
  - AC: Capture records live non-agent panes (`Shell`, their folder, their name); Restore makes
    a shell in that folder in its tab and place, with its name; a tab of terminals only comes
    back; a project without agents but with terminals comes back with them; old snapshots
    restore as before.
  - AC: unit tests for Capture and Restore with a terminal (the recorded engine commands).
  - Status: `PaneSnap.Shell` / `Dir` from `pane_current_path` and an empty
    `pane_start_command`; `panesOf` and `shellDir` in `internal/workspace/snapshot.go`.
    `TestCaptureRestoreTerminals`; the engine's default shell itself is e2e's.
- [x] **T139.3 i-mux's editor first, Vim a choice** · S · D151
  - AC: Settings → Editor: "i-mux (default)" first, then micro, nano, Vim, Neovim, Neovim +
    Copilot; `editor use vim`; `__settings set editor vim`; EditorChoice knows `vim`.
  - AC: a config whose `editor` comment is the pre-D138 one gets the new comment once on load;
    unit test with a synthetic config.
  - Status: `EditorMenu` / `EditorChoice` (`internal/workspace/settings.go`), `useEditor`,
    `setEditor`; `newEditorComment` in `MigrateFile` (`internal/config/legacy.go`).
    `TestEditorMenu`, `TestMigrateEditorComment`; docs/GUIDE.md and docs/CONFIG.md.

## M138: Claude Code in its fullscreen renderer (added 2026-12-03)

User report: on the owner's machine, text selected in Claude Code is copied at once; on a
friend's, a click made the pane jump to the bottom. The friend's Claude used its classic
renderer, which leaves the mouse to the engine; `/tui fullscreen` fixed it. The owner wants
i-mux to start Claude that way by itself.

- [x] **T138.1 Claude starts fullscreen** · S · D148
  - AC: a Claude launch spec has `CLAUDE_CODE_NO_FLICKER=1`; none with
    `[workspace] claude_fullscreen = false`, with either variable already in the environment,
    or with a `tui` key in Claude's user settings (the configured home, `$CLAUDE_CONFIG_DIR`);
    a pane's environment (D84) overrides it; other agents get nothing; on Windows
    `CLAUDE_CODE_ALT_SCREEN_FULL_REPAINT=1` too. The template and docs/CONFIG.md have the key.
    Unit tests with a synthetic Claude home; CHANGELOG, README.md and README.tr.md.
  - Status: `WS.claudeFullscreen` (`internal/workspace/claudetui.go`) fills the spec's
    environment before the pane's; the Windows extra in `claudetui_windows.go`.
    `TestClaudeFullscreen` (also on Windows) and `TestClaudeFullscreenSpec`, which fails without
    the change. Not tried on a real Windows machine.

## M137: The panel at the top, the tabs beside it (added 2026-12-03)

User report, after v0.91: the tabs ran over the left panel. The owner meant the opposite: "the
tabs stay where they were; the panel and what it opens go up to the top", as VS Code's side bar
beside its editor tabs.

- [x] **T137.1 The tabs back beside the panel, the panel up to the top** · M · D147 · needs an
  i-mux-core pane option that gives a pane the rows above it
  - AC: the tabs start past the sidebar again (D52), with D145's scrolling; the sidebar's first
    row is the screen's first row, beside the tab bar, with no label line above it; clicks,
    hover, the wheel and drags on that row are the sidebar's; zoomed windows and windows
    without a sidebar as before; an older engine shows the v0.90 layout. Unit tests (the
    generated configuration); e2e: the first tab past the sidebar (`TestTabsOverTheTerminal`),
    the strip with the blank (`TestTabStrip`), a click on the screen's first row over the panel
    reaches the panel.
  - Status: done. The tabs past the sidebar again in v0.91.1 (`TabPad` before the list,
    `TabsRoom` and the ‹ › columns offset by `TabsPad`; `TestTabsOverTheTerminal` back,
    `TestTabStrip` with the blank). The panel at the top: i-mux-core 6ad336f's
    `pane-over-status` (E22, C12.7), pinned; the sidebar sets it on its pane when it starts
    (`engine.OptOverStatus`, `set -pq`, so an older engine ignores it); the agent bar starts past
    the sidebar as the tab bar. `TestTabsOverTheTerminal` checks that the panel's first row is
    the screen's first and that a click there reaches it. Windows not tried by hand: the
    engine draws and routes it alike there.

## M136: The tab bar and the Agents view scroll (added 2026-12-03, v0.91)

User report: with many tabs open they run over ⏻ Exit, and tabs past the edge cannot be
reached ("let me scroll them left and right"); the blank at the top of the left panel is room
the tabs need; and what happens when the left panel has more rows than fit. Order: T136.1,
then T136.2.

- [x] **T136.1 The tab bar scrolls, + and Exit always in sight** · M · D145
  - AC: the first tab is at the window's left edge (no blank over the sidebar); with more tabs
    than fit, + and ⏻ Exit stay whole and work, and ‹ / › show the side where tabs are
    hidden; the wheel over the tab bar scrolls one tab per notch without switching tabs; a
    click on ‹ or › scrolls a page; a click on a tab switches and keeps the strip where it is;
    switching by keys shows the current tab. No process per wheel notch. e2e with many tabs:
    Exit opens its menu, the wheel and ‹ › scroll to the expected column, a tab click keeps it.
  - Design (D145, §9.3 "Many tabs: the strip scrolls"): the engine's status list with its
    markers; `@imux_tabs_x` / `@imux_tabs_for` (session options); the strip placed by a focus
    as wide as the list; the bindings' positions computed in formats (`#{=N:}`, `#{w:}`,
    `s/…/\1/`), the current place substituted once into formulas kept in options;
    `pane-focus-in` clears the place after another switch.
  - Status: done (`internal/engine/tabstrip.go`: `TabFormat` as the engine's list with ‹ and ›,
    the scrolled strip as a focus as wide as the list, the formulas in `@imux_tabs_right`,
    `_left`, `_pright`, `_pleft`, `_keep` and `_show`, `tabsSet`; `conf.go`: the wheel and ‹ › on
    status line 0, the click on a tab that keeps the strip and shows a cut tab whole, a release
    that acts only on the range pressed, quick presses on ‹ › paging, the engine's wheel defaults on the other
    lines and with the tabs off, the `pane-focus-in[9]` hook; e2e `TestTabStrip` replaces
    `TestTabsOverTheTerminal` (D52)). Forgetting the place after a switch by keys needs the
    engine to fire `pane-focus-in` when the current window changes, as tmux 3.8 does: i-mux-core
    500bcaf (`session_set_current`'s focus update and `session-window-changed`), pinned.
    Windows not tried by hand: engine formats and bindings only, the same there; the e2e tests
    pass with Windows' argv form here.
- [x] **T136.2 The Agents view scrolls** · S · D146
  - AC: when PROJECTS, AGENTS and OPEN FILES do not fit after the blank rows, the folded
    projects and OPEN FILES' "+N more…", they scroll under a scroll bar (wheel, keyboard, a
    click on the bar) instead of being cut; "Continue this chat in" and the toolbar stay at the
    bottom. Unit tests: nothing is cut, the bar and the list's place are reported.
  - Status: done (`renderAgents` returns the view's list: after the blank rows, the folded
    projects and OPEN FILES' limit, the top is drawn a column narrower with `withList`; the
    wheel, the keys and the bar use the views' code; `TestAgentsScroll`).

## M135: Open files in sight, and files moved like VS Code's (added 2026-12-02, v0.90)

User report: "I cannot see the open file anywhere"; a file should open where it can be found,
the sidebar should list the open files under PROJECTS and AGENTS, and files should move as in
VS Code. Each task gets its decision in ARCHITECTURE.md when it starts (extends D138, D141).
Order: T135.1, T135.2, T135.3, T135.4, then T135.5.

- [x] **T135.1 OPEN FILES in the sidebar** · M · D142
  - AC: a section OPEN FILES under AGENTS, as VS Code's Open Editors: every file open in the
    editor panes of the project, its name and folder, ● when unsaved; a click shows it (the
    editor pane opens if it was closed), × closes it (asking when unsaved), a right-click offers
    Close, Close Others, Close Saved and Reveal in Files; it folds like the other sections and
    follows the editor at once (the editor publishes its open files, e.g. a pane option, and
    wakes the sidebars). Unit tests of the section's rows and actions; e2e: a file opened from
    Files is listed, a click on its row shows it, × closes it.
  - Design (D142, §9.3 "Open files in the sidebar"): a group per editor pane when there are two
    or more; previews in italics; the file the editor used last shows on the selection's
    background; the menu also has Close All, Copy Path and Copy Relative Path, and the title
    Save All and Close All; "+N more…" when the panel is short. The editor records its tabs
    (with `dirty`) at once when they change and wakes the sidebars; requests carry an `op`
    (`close`, `close-others`, `close-saved`, `close-all`, `save-all`); an editor that asks
    shows itself. A row whose editor is gone opens the file in a new editor pane.
  - Status: done (`internal/sidebar/openfiles.go`: the section, its rows, the hovered row's ×,
    "+N more…", the menu; `Gather` reads `@imux_editor_files`, the tab's name and the window's
    `@imux_editor` with the panes; `editpane.Send`, `Request.Op`, `Tabs.View`, `Host.Publish`
    and `Host.Raise`; `Editor.Do` and `publish`; `imux __editor-op`; a click that shows an
    editor in another tab marks the client, D53). `TestOpenFilesSection`, `TestOpenFilesRoom`,
    `TestOpenFilesActions`, `TestOpenFilesMarkTheClient`, `TestGatherOpenFiles` (on the
    engine), `TestPublishForOpenFiles`, `TestOperationsFromOpenFiles`, `TestSend`; e2e
    `TestOpenFiles` (files opened from Files listed, ● on the edited one, a click shows it and
    focuses the editor, × closes a saved file, the menu's Close Saved, × on an edited file makes
    the editor ask in sight, the section goes with the last file), three times in a row. Not
    tried on Windows here: the wake is the editor's and sidebars' existing one.
- [x] **T135.2 Where files open: beside the agent or in their own tab** · S · deps: T135.1 · D143
  - AC: Settings → Editor → "Open files": beside the agent (today's editor pane, the default) or
    in a tab of their own ("📝 Editor" in the tab bar, the editor at full width, one per
    project); a file opened from anywhere goes there and that tab is shown. The editor pane
    dragged into another tab (D141) stays the project's editor. e2e for both.
  - Design (D143, §9.3 "Where files open"): `editor_open = "beside" | "tab"`; files go to the
    project's editor used last (`@imux_editor_last`), else the Editor tab's, else any, its tab
    shown; the first makes the tab (`@imux_editor_tab`, the opener's view) with its sidebar;
    the tab's sidebar targets its editor and never opens "No agents"; snapshots record the tab
    and a restore makes it again in its place.
  - Status: done (`config.EditorOpen`, Settings → Editor's two rows, `__settings set
    editor_open`; `editpane.Target.Tab`/`Sidebar`, `openInTab`, `projectEditor`, `makeTab` (the
    editor's options and files in the window's own engine call, then its sidebar with its role
    set at once), `ReopenTab`, `@imux_editor_last` set on focus and cleared on close, the client
    marked when the file's tab is another (D53); `WS.EditorTarget` for the CLI's openers;
    `Window.EditorTab` and the Editor tab's target and name in `Gather`; `TabSnap.EditorTab`
    and its restore after the session is made). `TestOpenInTab`, `TestGatherEditorTab` (on the
    engine), `TestCaptureEditorTab`, `TestRestoreEditorTab`, `TestEditorMenu`; e2e
    `TestEditorTab` (the tab made, shown, named, its sidebar on Files, the editor at full
    width, no "No agents" pane; a file from the agent's tab goes there; the editor joined into
    the agent's tab stays the project's and its tab closes) three times and with the argv
    forms; the beside mode stays `TestEditorPane`'s. From the review: an editor pane is never
    replaced by an agent (an agent's key or History in the Editor tab opens it beside the
    editor: `Switch` splits, `TestSwitchKeepsAnEditor`; environments leave editors alone), and a
    project left with only its Editor tab stays in PROJECTS (`TestGatherEditorTab`).
- [x] **T135.3 File tabs reordered by dragging** · S · D144
  - AC: in the editor's tab strip a file's tab dragged left or right takes that place, as in
    VS Code; the order is kept with the open files (and OPEN FILES follows it). Unit tests in
    `internal/editview`.
  - Status: done (`dragTab`: a press on a tab arms it, a drag along the strip moves it to the
    place where the pointer would be over it, so tabs of other widths never swap back and
    forth; ‹ › move it on a place; Ctrl+Shift+PgUp / PgDn, VS Code's Move Editor Left / Right;
    the tabs' widths and offset kept from the last frame; the order is published with the
    tabs). `TestTabDrag` (to the end, a wide tab over a narrow one, a narrow tab over a wide
    one's end and start, the keys, the published order, past ‹).
- [x] **T135.4 A file dropped on an agent** · M · deps: T135.1 · D144, i-mux-core E21/C12.6
  - AC: a file's tab (or an OPEN FILES row, or a file in Files) dragged onto an agent's pane gives
    the agent that file: its path typed into the agent's input as a pasted image's is (no Enter),
    the agent focused. Needs the engine to tell the editor where a drag that left its pane ended
    (a drop target outside the pane), as E20 does for panes: planned with i-mux-core first. e2e
    with a fake agent.
  - Design (D144, §9.3 "Moving files with the mouse"): the engine's `drag-item` (i-mux-core's
    E21, C12.6) follows a file dragged out of the editor or the sidebar; `imux __drop` runs on
    every end: the path typed into an agent or a terminal, the file moved into another editor,
    or (T135.5) a new editor on a pane's side. A tab with unsaved edits moves with them (a
    hand-over backup the receiving editor gives back, as its hot exit does).
  - Status: done (`editpane.DragOut`, `DropCommand`, `SplitAt`, `OptDrag`, `OpDrop`,
    `Request.Moved/Target/Side`, `Host.DragOut/MoveTo`; the editor asks the engine once when a
    tab leaves the strip and draws its own zones over its text; `Editor.moveOut` with the
    hand-over backup (`backups.handOver`, `takeBack`), `Open` giving moved edits back to an open
    tab without edits; `imux __drop`: the path typed into an agent (`ImageText`) or a terminal
    (`typedPath`), a sidebar's file opened in the editor or a new one on the side, an editor told
    to move its file; the sidebar's `EvDrag`/`EvRelease`, file rows opening on the release,
    `dragFrom`). `TestDragTabOut`, `TestMovedIntoAnOpenTab`, `TestDragOutAndSplitAt`,
    `TestDragFileOut`, `TestTypedPath`, `TestClickAtOnce`, `TestParse`; e2e `TestDropFiles` (a
    tab onto the agent's centre types its path, onto its right side moves it into a new editor
    there; a file of Files onto the agent is typed and opens nowhere), three times and with the
    argv forms. The engine pinned with i-mux-core's C12.6 (eca421a). From the review: a
    hand-over that cannot be written cancels the move; a file with edits in both editors does
    not move; a path typed into a terminal is single-quoted per shell (POSIX, PowerShell); a
    press clears what a drag out left and a late drop ends only its own drag; no zone at the
    pane's edge; the pager and Quick Open take drags as motions (`TestDragLeftovers`,
    `TestPagerScrolls`).
- [x] **T135.5 Two editors side by side** · L · deps: T135.3, T135.4 · D144
  - AC: a file's tab dropped on a pane's side opens a second editor there with that file (VS
    Code's split editor); each editor pane keeps its own tabs, OPEN FILES groups them by editor,
    and a file opened from Files goes to the editor used last. e2e.
  - Status: done (a tab dropped on a side of any pane, its own editor's included, opens a new
    editor there and leaves the one it came from, which closes with its last file; each keeps
    its tabs; OPEN FILES groups them; files go to the editor used last; snapshots record every
    editor of a tab, `TabSnap.Editors`, and `ReopenBeside` brings them back side by side). e2e
    `TestDropFiles` (a second editor made by a drop on the agent's left side, each with its
    files, OPEN FILES' "Editor 1" and "Editor 2", a file of Files in the editor used last);
    `TestCaptureEditorTab` (two editors recorded), `TestReopen` (the next one beside). From
    the review: snapshots record the panes' order and a restore puts them back in it before the
    layout (`TestArrange`); the Editor tab's other editors come back too.

## M134: Moving a pane with the mouse, like VS Code (added 2026-12-02)

User request: "can we move the windows with the mouse, anything anywhere, as VS Code does?": a
pane dragged by its title to another pane's side, its centre or another tab (D141). The drag and
its drop zones are the engine's (i-mux-core's E20, C12.3 and C12.4); i-mux binds it and follows
the moves.

- [x] **T134.1 Panes dragged by their title** · M · deps: i-mux-core's C12.3 and C12.4 (its E20)
  - AC: D141, §9.3 "Moving a pane with the mouse": the pin moved to the engine with the pane
    drag; the labels as `#[range=control|0]` and `MouseDrag1Control0` → `move-pane -M` (a drag
    elsewhere on a border resizes); `drag-drop off` on sidebars; `pane-drop-style` from the
    theme; the dropped pane focused; after a move the sidebars keep their width, tab names and
    labels follow, a tab left empty behaves as when its last pane exits, the editor pane stays
    its window's editor. e2e on the engine: a title dropped on another pane's left part joins
    it there, on its centre swaps them, on a tab moves it into that tab; Esc cancels; a drag on
    a border away from a title still resizes. GUIDE and README.
  - The hook: `pane-moved` (i-mux-core fires it as tmux 3.8) runs `__pane-moved`, which closes a
    tab left with only its sidebar and redraws the sidebars; `MouseDown1Control0` focuses the
    pane and `MouseDown3Control0` opens its menu, as on the border.
  - Status: done (`engine.PaneLabel` as a `control|0` range; `MouseDrag1Control0 move-pane -M`,
    `MouseDown1Control0` focuses (not a sidebar), `MouseDown3Control0` the menu; `pane-moved` runs
    `__pane-moved` (`OnlySidebars`: a tab left with only its sidebar closes) and redraws the
    sidebars; sidebars get `drag-drop off` quietly, when added and when their program starts; the
    theme's `pane-drop-style` (selection under the text), quiet and last; the engine pinned with
    E20). `TestOnlySidebars`, `TestThemeDropStyle`, `TestThemeKeepsPanes` (the engine's own options
    last and quiet); e2e `TestDragPaneByLabel` (a label dropped on the other agent's left part:
    it goes there and is focused, the sidebar stays, it has `drag-drop` off) and
    `TestDragPaneToTab` (a tab's only agent dropped on another tab joins it, and its tab closes),
    three times in a row. GUIDE's keys table.
- [ ] **T134.2 Moving a pane without the mouse** · S · deps: T134.1
  - AC: the pane menu's "Move to…" offers the same places (left, right, above or below another
    pane, another tab) for terminals that report no drags and for the keyboard.

## M133: Search in the side panel, like VS Code's (added 2026-12-02)

User request: the search opened a large popup over the panes, "not like VS Code"; it should be a
view of the side panel, its results beside the editor (D140).

- [x] **T133.1 The Search view** · L
  - AC: D140, §9.3 "Search in the side panel": the rail's 🔍, `3` and `/` show the view, the
    cursor in the query box; the title's Refresh, Clear Search Results, Collapse / Expand All;
    the query box with Aa ab .* (clicks, Alt+C/W/R), ⋯ with files to include and exclude
    (VS Code's globs); results as you type, several files at a time, every match of a line, at
    most 10,000; the message; the tree (a file's icon, folder and count; 10 matches or more
    start folded; the match highlighted); a click or Enter opens a match in the editor pane at
    it, the match selected (`editpane.Request.Len`), a double click keeps the tab; the file menu
    on a right-click; Find in Folder… shows the view with `./<folder>` to include
    (`@imux_search_in`); `@imux_search` keeps the query across a restart of the sidebar; the
    popup (`__search`, `internal/searchview`) removed. Unit tests (the matcher's options, globs,
    results in order from parallel workers, the view at 30, 34 and 60 columns, the boxes' keys,
    opening, Find in Folder's option, the state kept); e2e: 🔍 shows the view, typing finds a
    word, a click opens it in the editor at its line with the word selected.
  - Status: done (`search.Compile`, `Matcher` (`Wants`, `Line`, `Find` by up to 8 workers in
    the files' order), VS Code's globs; the sidebar's `SearchState`, `searchRun` (a search 200 ms
    after the last change, in the background, the newest one's results only; the file list kept
    10 s), `renderSearch` drawing only the rows shown; `ViewSearch` on the rail; Alt+C/W/R in the
    key parser; `editpane.Request.Len`, `__editor --len`; `__file find` → `@imux_search_in`;
    `@imux_search`; `imux __search` and `internal/searchview` removed). Unit tests: `TestFind`,
    `TestFindInOrder` (300 files, the first 100 the same every time), `TestGlobs`, `TestTemplate`,
    `TestSearchView` (30, 43 and 69 columns, the question, narrow toggles), `TestSearchField`,
    `TestSearchFlow` (typing, Alt+C, Enter to the results and open, Delete, fold, kept and taken
    back), `TestSearchOptions`, `TestFindInFolder`; the rail's and the key parser's. e2e:
    `TestExplorerAndSearch` (the view finds as typed, folds, opens at the line in the chosen
    editor), `TestSearchOpensInTheEditor` (i-mux's editor at the match, "(6 selected)"). Seen on
    the engine: the view in the theme's colors. Found by a review and fixed, each with its test:
    names that are not ASCII in the files to include (`./Masaüstü`) matched nothing; Find in
    Folder on `[slug]` or a name with a comma searched other files (`search.EscapeGlob`); a
    minified file's 1 MB line took 15 s and went on after a cancel (runes counted on from the
    match before, the line's matches up to the limit, the cancel looked at per line; the walk
    not started for a cancelled search; `TestFindLongLine`); after Dismiss the row coming under
    the pointer had no buttons, so a second click opened it (`TestSearchRowButtons`); a
    replacement's preview drew the file's control characters (`TestSearchPreviewControls`).
- [x] **T133.2 Replace in files** · M · deps: T133.1
  - AC: D140: › opens the replace box; the matches previewed struck through with the
    replacement; ↪ one match, ⇉ a file's, ⇉ all after the panel's question; × dismisses a result
    or a file; only the results shown are replaced, each checked against the file as it is now
    (a changed line skipped and counted); `$1` `$&` as the editor's (`search.Template`, shared);
    the file written as the editor saves (`fileops.WriteKeep`: mode, link; BOM and CRLF kept);
    the search runs again. Unit tests (one, a file's, all; a changed line skipped; BOM and CRLF
    kept; a link followed; groups); e2e: Replace All writes the files.
  - Status: done (`Matcher.Replace`, `ReplacementAt`, `search.Template` / `Unescape` (the
    editor's Replace uses them now), `fileops.WriteKeep` (the editor's save, shared); the
    sidebar's `replaceMatches` in the background, `confirmRows`, the rows' ↪ ⇉ × under the
    pointer). Unit tests: `TestReplace` (a changed line skipped, `$1px`, `$1` taken as it is
    without .\*, a new line as CRLF, BOM kept, nothing written when nothing is left, through a
    link), `TestSearchReplace` (one, a file's, Enter asks, Esc cancels, all, the messages); e2e
    `TestSearchReplaceAll` (› opens the box, each match previewed, Enter asks, Enter replaces in
    two files, CRLF kept).

## M132: Limits that still hold (added 2026-12-02)

Owner's report: the Limits panel shows old data: Copilot at 78 % "as of Nov 23" with its reset
date (Dec 1) already past, and Claude at "weekly 0 %" while Claude's own status line shows a
weekly budget in dollars ("why did these break again?"). Newer Copilot versions no longer write
their plan quota and count AI credits; Claude reports no plan windows through a company gateway
(D139).

- [x] **T132.1 Claude: windows that hold, the spend limit, the user's status line** · S
  - AC: D139: a window whose reset has passed is not drawn, nor sent in `--json`; with none left,
    "no report from Claude since <date>"; `rate_limits.spend_limit` recorded and drawn with its
    dollars; `imux __statusline claude` keeps the first line of the user's status line that has a
    percentage or money (colors removed) and the panel shows it while no window holds; unit tests
    (parsing, a reset window left out, an old reading, the status line kept and shown, Claude's
    own windows winning over it).
  - Status: done (`usage.Live`, `Spend`, `Line`, `Record`, `BudgetLine`, a temporary file per
    writer in `Save`; `__statusline` passes the user's line on and keeps it, `WaitDelay` 1 s;
    `panel.claudePlan`, `claudeLines`, `money`). `TestParseClaudeStatusline`,
    `TestParseSpendLimit`, `TestRecord`, `TestBudgetLine`, `TestStatusline`,
    `TestTableReadingsThatHold`. On the owner's machine (read only) the panel says when Claude
    last reported instead of "weekly 0 %". Not tried here: a real Claude gateway's
    `spend_limit`; macOS and Windows (CI runs the tests there; the status line runs through
    `sysx.UserShell` as before).
- [x] **T132.2 Copilot: the newest reading, past periods, this month only** · S
  - AC: D139: the newest quota snapshot by its time; a snapshot past its reset date is not drawn
    but named with its date, value and `/usage`; no unit on the quota's figures; this month's AI
    credits (`session.usage_record`) and premium requests (growth of the session totals since the
    month began), files read backwards; unit tests (an older session with a newer snapshot, a
    past period, a session resumed this month counting only this month, AI credits).
  - Status: done (`CopilotQuotaNow` by the snapshot's time, `copilotQuotaIn` backwards,
    `CopilotQuota.Expired`, `copilotMonthIn`, `Month.AICredits`, `copilotLines`; no session is
    loaded, so no `sqlite3` per session). `TestCopilotQuota`, `TestCopilotMonth`,
    `TestTableReadingsThatHold`. On the owner's machine the quota is named with the date Copilot
    last wrote it, and this month's premium requests are this month's part of each session.
- [x] **T132.3 Copilot's rate-limit messages** · XS
  - AC: D139: the session, weekly, model and plain rate-limit lines of `copilot help limits` are
    limits, "You've used over N% of your … usage limit" a warning; unit tests with each line.
  - Status: done (two patterns, `’` too). `TestDefaultPatterns` with each line and a prompt that
    names a rate limit.

## M131: i-mux's own editor, in a pane with tabs (added 2026-12-02)

User request: the editor that opened from Files was not liked: it covered the left panel, which
looked closed, and had no tabs as VS Code has ("the Files view is a bit useless"). Asked whether
to write an editor of our own or use VS Code's; VS Code's (Monaco) cannot run in a terminal, so
i-mux gets its own, like VS Code's, in three steps (D138).

- [x] **T131.1 The editor pane and its tabs** · L
  - AC: D138, §9.3 "The editor": `imux __editor` (`internal/editview` on `internal/textedit`):
    tabs with a preview tab, the path, line numbers, the current line, the scroll bar, the
    status bar; VS Code's keys and mouse; the clipboard both ways; UTF-8, BOM and CRLF kept;
    saving through a temporary file; an agent's change shown at once, Overwrite / Reload when
    saving over one; Save / Don't Save / Cancel; unsaved edits kept in `~/.imux/editor/unsaved`
    and given back; Find and Go to Line. The pane (`internal/editpane`): Files, search, Go to
    File, the viewer's `v`, Open, New File, MERGE CHANGES and Config file open in it, made
    beside the target pane and handed later files through `@imux_editor_open` and a wake;
    Files selects the file shown; editor panes are left out of the agents, the target, the
    phone and snapshots, and a tab left with an editor keeps its sidebar. Settings → Editor:
    i-mux (the default), micro, nano, Neovim, Neovim + Copilot; the first file no longer offers
    micro. Unit tests (the text and its undo, words, indentation, the keys' decoding, drawing,
    reading and writing files, the hand-over); e2e: a click in Files opens the pane beside the
    agent with the file, a second file is a second tab, typing and Ctrl+S write it, an agent's
    change shows, Ctrl+W on the last tab closes the pane; README and GUIDE.
  - Status: done (`textedit`, `editview`, `editpane` and `cellwidth`, the sidebars' width
    table moved there; `__editor`; `--pane` on `__edit`, `__search`, `__view` and `__goto
    --run`; `fileops.PasteText`; the sidebar's `edit`, `Window.Editor`; `Pane.IsEditor`).
    Unit tests: `textedit` (undo a word at a time, Backspace to the indent stop, words,
    columns with tabs and wide characters, Enter's indent, Tab, line copy and paste, find
    with İ), the decoder (CSI modifiers, CSI u and `27;m;k~`, SGR presses, releases, drags),
    the editor (preview tabs, BOM and CRLF kept, a link followed and its mode kept, an agent's
    change with and without edits, the conflict question, hot exit given back and dropped,
    binary files, the clipboard, Find and Go to Line, every row as wide as the pane at 30, 61
    and 120 columns, the mouse) and the hand-over (the option, the split before the agent,
    above it when narrow, beside a lone sidebar, one engine call). e2e `TestEditorPane` on
    i-mux-core, also with Windows' argv forms: the pane between the sidebar and the agent,
    focused, not an agent; a double click selects a word (the engine's late double click is
    no third); the preview replaced; Ctrl+S; two tabs; an agent's change shown; Ctrl+W twice
    closes the pane and the agent gets its width back. Seen in a real pane: the tab strip,
    the path, Enter's tab after `{`, the conflict box, Find's marks. Not tried here: Windows
    and macOS terminals (CI's jobs run the test there), pasting from macOS's, Wayland's and
    Windows' clipboards. imux is 15.73 MB on Linux (v0.86.2: 15.44 MB), past 15 MiB: the
    gate went to 16 MiB with it (T131.2's first AC). A review found, and tests now cover: F3 on
    a tab without text, two editors of one file dropping each other's unsaved edits (now a
    backup per editor), saving over a newer file without asking (edits given back that are
    older, a file an agent made), a link to a file not yet there replaced by a file, a double
    click's pin arriving alone, Find's marks after a reload, a question wider than the pane.
- [x] **T131.2 Colors for code** · M · deps: T131.1
  - AC: D138: the size gate at 16 MiB (`make size`, CI's size job, §17), as the editor alone
    passes 15 MiB. Syntax colors from the theme (VS Code's Dark+ on the i-mux theme) for Go, Python,
    JavaScript and TypeScript, JSON, YAML, TOML, Markdown, shell, Rust, C, C++, C#, Java,
    Kotlin, Swift, HTML and XML, CSS, SQL, Makefile, Dockerfile, Ruby, PHP, Lua, PowerShell,
    ini and `.env`, diffs; block comments and strings that span lines; only the lines shown
    are worked out, from states kept per line. Unit tests per language.
  - Status: done (the gate with T131.1; `internal/syntax`: the C-like colorer and its tables,
    Markdown, HTML and XML, YAML, ini and TOML, diff, ignore files, and Batch, Makefile and CSS
    on the C-like one; Scala, Dart, Kotlin, Swift, C#, Java, PHP, Perl, R, Lua, Ruby, SQL,
    PowerShell, Protocol Buffers, Terraform, go.mod too; the editor's `colorer` per tab,
    `Buffer.Changed`, `syntaxStyles`). Unit tests: `TestLanguages` (each language's pieces,
    strings and comments across lines, Rust's lifetimes not strings, `0x1F` and `1.5e-3`),
    every colorer on odd lines in every state, `TestColors` (func and var in their color, a
    `/*` coloring the lines below until undone, plain text uncolored), every language of the
    status bar colored. Seen in a real pane on the i-mux theme: VS Code's Dark+. A 100,000-line
    Go file: open 18 ms, its end 42 ms, a key and its frame 0.14 ms. imux 15.85 MB.
- [x] **T131.3 More of VS Code's editing** · L · deps: T131.1
  - AC: §9.3 "The editor", "More of VS Code's editing": Replace (⇄, Ctrl+H where it is told
    apart, Ctrl+R; Enter one, Alt+Enter all, `$1` with a regular expression); Toggle Line
    Comment (Ctrl+/, block comments for CSS, HTML, XML, Markdown); move, copy and delete lines
    (Alt+↑↓, Shift+Alt+↑↓, Ctrl+Shift+K); brackets and quotes closed, stepped over, deleted in
    pairs and surrounding a selection; word wrap (Alt+Z); the tab and text menus; the gutter's
    changes against the index; tabs back after a restart (`@imux_editor_files`, the snapshot's
    `editor`). Unit tests for each; README and GUIDE.
  - Status: done (`textedit`'s `Version`, `ToggleComment`, `MoveLines`, `CopyLines`,
    `DeleteLines`, `Pair`, `StepOver`, `DeletePair`, `ReplaceMatches`; the editor's `typeKey`
    and `lineKey`, Replace in the finder (`replacer`: `$1`, `\n`, `\t`), word wrap by rows
    (`segments`, `Doc.TopSeg`), the menus (`closeTabs` asks first, Cancel keeps every tab),
    the gutter (`gitops.Staged`, `lineMarks`, Myers' `diffLines`), the tabs on the pane
    (`editpane.Tabs`, `Host.SetTabs`, `Reopen`, `__editor --restore`, the snapshot's `editor`)).
    Unit tests: `TestPairs`, `TestLineKeys`, `TestReplace`, `TestMenus`, `TestWordWrap`,
    `TestGutter` (diffs of random texts), `TestTabsRecorded`, the buffer's, `TestReopen`,
    `TestTabsThere`, `TestCapture`, `TestStaged`, the keys' decoding; e2e `TestEditorPane` (the
    tabs recorded) and `TestRestoreProject` (the editor back on its file's line), also in
    Windows' argv form. Seen in a terminal: Replace, both menus, word wrap, the gutter's colors.
    Found by a review and fixed, each with its test: the text menu doing nothing while Find had
    the focus, `$1px` read as a group named `1px`, Alt+↓ of whole lines to the end shrinking
    the selection, ↑ ↓ keeping a column from before Go to Line, and word wrap working out a
    whole line per row (a minified file's 1,000,000-character line: from 1 s a key to 10 ms; the
    rows are kept per line). A 100,000-line file: a key and its frame with word wrap and the
    gutter 0.2 ms. imux 15,999,136 bytes. Not tried: macOS's and Windows' terminals (CI's e2e
    runs the editor pane on both).

## M130: The phone told when work is done, and answering from the notification (added 2026-12-01)

User request: two of the phone apps' features i-mux lacked: a notification when an agent finishes, and Allow / Deny on a permission prompt's notification (D137).

- [x] **T130.1 Finished** · S
  - AC: D137: working at least `DoneAfter`, then idle, is pushed once (locked: generic); `no_done` turns it off; the app's menu item. Unit tests: pushed after a long run, not after a short one, not with `no_done`, locked text.
  - Status: done (`DoneAfter`, `seen`, `Server.finished`, `Subscription.NoDone`; the app's
    `subscription`, `toggleDone` and its menu item). `TestNotifyFinished`; `TestNotify` unchanged.
- [x] **T130.2 Allow and Deny from the notification** · M
  - AC: D137: the push of a prompt carries its hash and actions (not locked, not watching); the `answer` op (agent pane, same hash or 409, Allow as Auto-approve's key, Deny Escape, 403 watching); the app's `ctx:` record; the worker seals and sends it, else opens the agent. Unit tests of the op and the payload; the worker checked in Chrome at a phone's size against a fake engine.
  - Status: done (`Answerer`, `ErrPromptChanged`, `withActions`, the `answer` op; `CoreEngine`'s
    `PromptHash` and `Answer` with `capture-pane -p -J` as the watcher reads, the approve words,
    OpenCode's highlight; the app's `keepAnswers`; the worker's `answer`). `TestNotifyActions`,
    `TestAnswer`; e2e `TestPhoneAnswer` on the real engine (another hash presses nothing, Allow
    `1`, Deny Escape; skipped on Windows as `TestAutoApprove`, for the fake agent's stty). In
    Chrome against a fake engine the worker read the key from IndexedDB (not extractable), sealed
    and sent Allow and Deny (pressed) and a stale hash (refused). Found by it: a confirmation that
    could not show made a taken answer look failed and open the app; it no longer counts. Not
    tried: a real phone's notification buttons (headless Chrome has no push service).
- [x] **T130.3 Settings as switches** · XS
  - AC: the app's menu shows each setting (notifications, finished, the lock, Auto-approve) as
    its name with an on/off switch, not "on — turn off" text (owner's request: "— off" read as an
    action). Checked at a phone's size.
  - Status: done (`toggle` items in `openSheet`, `role="switch"`, `.switch`).
- [x] **T130.4 The computer switcher looks like a title again** · XS
  - AC: owner's report (2026-12-02, a screenshot): with several computers paired, the title at
    the top shrank to a 46-pixel pill at the right, with a white knob over the computer's name:
    T130.3's `.switch` style for a setting's switch also caught the title, whose class for the
    switcher (D130) was `switch` too. The title's class is its own (`picker`) and the switch's
    style stays inside the menu's items. Checked at a phone's size: the name and ▾ at the left
    as before, the settings' switches unchanged.
  - Status: done. `.titles.picker`; `.sheet-item .switch`. Checked in Chromium at 412 × 915
    with two computers paired: in 0.86.1's app the title was 46 pixels wide at x 246 with the
    knob drawn over it, as in the owner's screenshot; now it is at x 14, 278 pixels wide, no
    knob; the menu's switches the same in both.

## M129: The phone's app from GitHub Pages (added 2026-12-01)

User request: the relay must not hand the phone its program, since a relay's secret or its server
could reach the phone's keys through a page of the relay's origin. The app comes from GitHub
Pages; the relay carries only sealed messages (D136).

- [x] **T129.1 The computer** · M
  - AC: D136: through a relay the QR code opens `<app>/<version>/#c=…&p=…` (`RelayPairURL` with
    the version; `IMUX_PHONE_APP`); the API answers `Access-Control-Allow-Origin: *`; through a
    relay (`X-Imux-Relay`) no app (`410` and the short page) and only phones paired through a
    relay; hello carries the version. Unit tests for each; `TestRunRelay` with the app elsewhere.
    Every system: the same Go code.
  - Status: done. `RelayPairURL(r, p, version)`, `AppBase`, `AppVersion`; `headers` adds the
    header to `/api/`; `static` answers a relay `410` (`movedPage`); `Device.Relay`, set by
    `pair` through a relay, and `device(r, id)`; `Server.Version`. `TestAppAddress`,
    `TestHelloNamesComputer`; `TestRunRelay` through the fake relay (which
    leaves `X-Imux-Relay` off, as a taken relay might): `410`, a phone paired through the relay
    is marked and its API answers carry the header, one paired on the computer is refused
    through the relay and taken there. A review found three more, fixed: the computer trusted
    the relay's header (now `fromRelay` marks what comes over the relay's connection); the longer
    address no longer fit the QR code for a long relay name, such as a Cloudflare tunnel's (now
    `c=` is short and unescaped for an https relay, and `internal/qr` takes level L where M cannot
    hold it: up to 271 bytes; codes at both levels decoded by OpenCV); and Go's own build stamp,
    `v0.85.1-0.<time>-<hash>`, sent the phone to a release not out yet (now `latest`).
- [x] **T129.2 The app** · M · deps: T129.1
  - AC: D136: on the Pages origin the app calls the computer at the address it was paired with
    (`#c=`), keeps each pairing under it, opens the last one, switches between computers on any
    relay, goes to the computer's version, registers a service worker per computer, sends no
    header of its own, sets its CSP and does not run in a frame; on the LAN and Tailscale it works
    as before. Checked in Chromium, Firefox and WebKit against the real relay with the app on
    another origin: pairing, the list, a pane, sending, a photo, a reload, two computers, a
    version change.
  - Status: done. Checked with the app on another origin (a static server, as GitHub Pages),
    the real relay binary and two computers (a Go harness): in Chromium and Firefox here and in
    WebKit in Playwright's image (its libraries are not on this machine), pairing from an older
    version's page goes to the computer's, a pane, sending, a photo, a reload, the app's address
    alone opening the last computer, a second computer and the switcher, no frame, a service
    worker per computer (`app/c/<room>/`, Chromium), `410` from the relay's origin; no preflight
    and no CORS or CSP error. The computer's own page (LAN, Tailscale) as before on a loopback
    origin and on the LAN's address (no WebCrypto: noble). Found by it: a QR code opened in the
    tab of the app only changed the fragment and paired nothing (`hashchange`). Not tried: a real
    iPhone or Android phone, and notifications end to end (headless browsers have no push
    service).
- [x] **T129.3 Publishing** · S
  - AC: D136: a release publishes the app to the `gh-pages` branch
    (`scripts/publish-phone-app.sh`, a job in `release.yml`): `app/<tag>/` kept, `app/latest/`
    and `app/sw.js` the newest's; GitHub Pages serves the branch. Checked: the release's address
    serves the app.
  - Status: done. The script, tried on a scratch repository: each tag in its folder, an older
    release leaving `latest/` and `sw.js` to the newest, the same tag twice publishing nothing,
    other tags refused. `gh-pages` made (`.nojekyll`) and GitHub Pages serving it
    (`hamzayogurtcuoglu.github.io/i-mux/`). The job asks Pages for a build and fails unless
    `app/<tag>/app.js` is served within 10 minutes.
- [x] **T129.4 Docs** · XS · deps: T129.1, T129.2, T129.3
  - AC: GUIDE (the phone through a relay, trusting a relay), the relay's README, CHANGELOG.
  - Status: done. README and README.tr too.
- [x] **T129.5 `imux phone` names the app's address** · XS
  - AC: D136: through a relay, `imux phone` (and the Phone popup, `imux phone on`, `imux phone
    relay`) gave the relay's own page, `<relay>/r/<room>/`, which since D136 only says to pair
    again (found 2026-12-01 after the release); it gives the app's address on GitHub Pages and
    the relay. A test: the line names the app, the relay, and not the room's page.
  - Status: done. `phoneRelayStatus`; `TestPhoneRelayStatus` fails on the old line.

## M128: Photos through the relay (added 2026-12-01)

User request: fix it. A photo from the phone never went through a relay: the relay refused a
request body over 64 KiB, and a photo is about 0.5–1.5 MB (found while trying the relay behind
nginx; D135).

- [x] **T128.1 The relay takes a photo** · S
  - AC: D135: in i-mux-relay, `POST /r/R/api/upload` takes up to 17 MiB (`MaxUpload`), every
    other request 64 KiB as before, by `Content-Length` and while reading; a test: a 2 MiB photo
    reaches the computer whole, one over `MaxUpload` and a big body anywhere else get `413`.
    Released as relay v0.1.2. Every system: the relay's own code; i-mux unchanged.
  - Status: done. `MaxUpload` for `POST api/upload` in `forward`; `TestUploadLimit` (a 2 MiB
    photo, with its length and without, reaches the computer whole; over `MaxUpload`, and a big
    body anywhere else, `413`) fails before it ("a 2 MiB photo: 413"). Relay v0.1.2.
- [x] **T128.2 Behind a proxy, and the docs** · XS · deps: T128.1
  - AC: the relay's README: nginx's `client_max_body_size 17m`; checked: a photo-sized body
    through the README's nginx block and the real relay reaches the computer. RELAY-PROTOCOL's
    request bodies; CHANGELOG (Unreleased).
  - Status: done. Checked here: the README's nginx block (its TLS lines out, plain HTTP on
    loopback) in Docker in front of the real relay binary; a sealed 1.5 MB photo from the phone
    code reaches the agent byte for byte (`204`), and without `client_max_body_size` nginx
    answers `413`. TLS in front of the relay, nginx's own part, was not tried here.

## M127: A new agent from the phone in a tab of its own (added 2026-11-30)

User request: the phone showed about 10 lines of an agent: another agent had been opened beside
it, and a pane shows on the phone at its own size. A new agent (or terminal) from the phone's +
opens in a new tab instead, behind the desktop's (D116, refined).

- [x] **T127.1 `imux tab --behind`, and the phone uses it** · S
  - AC: D116: `imux tab <agent|shell> --behind` opens the tab without showing it (`new-window
    -d`); the phone's `new` runs it instead of `imux split`. e2e: a new agent and a terminal
    from the phone are in tabs of their own, the agent's pane keeps its height and the
    session's current tab does not change. Every system: the same engine command everywhere.
  - Status: done. `newWindowCmd`; a tab opened behind gets its pane options by id
    (`afterCreate`), since options without `-t` landed on the shown tab's pane (the e2e test
    caught it: the old agent was labelled with the new one's CLI). `TestNewWindowBehind`;
    `TestPhoneActions` fails on the old split ("23 to 11 rows") and passes now.
- [x] **T127.2 Docs** · XS · deps: T127.1
  - AC: D116, GUIDE, CHANGELOG (Unreleased).
  - Status: done.

## M126: Auto-approve under a long change (added 2026-11-30)

User request: Auto-approve gets stuck when code arrives or a long text asks approval — the one
in the list is not approved; link prompts (WebFetch and the like) get no key either (D134).

- [x] **T126.1 The prompt is read under a long change** · S
  - AC: `approve`: the lines above the choices are kept up to 50 — OpenCode's "Permission
    required" header sits above what it asks about, and a long command or a code diff pushed it
    out of the old 12 — and its buttons are looked for among the last 6 lines. Unit tests with
    synthetic long-change screens (paths under /home/test).
  - Status: done. `aboveLines` 12 → 50 (`approve.go`), the button window 4 → 6 lines
    (`openCodeLines` call). `TestAnswer`'s "opencode under a long change" fails on the old
    window and passes now.
- [x] **T126.2 What is left to the user is said** · S · deps: T126.1
  - AC: the Approver writes one line per screen to its log when Auto-approve is on and a screen
    that asks the user something gets no answer: no prompt ends the screen, no choice holds one
    of the words (the words named), or OpenCode's colors show another button. Nothing of a
    screen is written, as D112 keeps. Unit tests: each note once per screen, keyed by the
    screen's hash.
  - Status: done. `Approver.note` (`watch/approve.go`), an FNV hash of the screen per pane
    instance; `TestApproverNotes` covers the three notes and their once-per-screen rule.
- [x] **T126.4 A note only for a screen that holds still** · XS · deps: T126.2
  - AC: D134: the Approver keeps each pane's last screen hash and notes only a screen that is
    the same as at the last tick, so an agent writing text that reads like a question ("Allow
    once", "Do you want to proceed?") while its screen changes writes nothing. Unit test: a
    changing screen writes no note; the same screen once still writes one.
  - Status: done. `Approver.seen`, `screenSum`; `TestApproverNoteStill` wrote five notes for
    five changing screens before and none now; `TestApproverNotes` passes unchanged.
- [x] **T126.3 Docs** · XS · deps: T126.2
  - AC: D134, CHANGELOG (Unreleased).
  - Status: done. The next prompt left to the user names its reason in `~/.imux/watch.log`, so
    the owner's report ("a link", "code", "a long text") meets the parser's word for it.

## M125: Phone access off from the phone (added 2026-11-30)

User request: a button on the phone's main screen that turns phone access off on the computer,
as Phone → o does there, so he can close it from anywhere, at night or whenever he wants (D133).

- [x] **T125.1 The `off` command** · S
  - AC: D133: `off` from a full-access, unlocked device answers 204, then turns the setting off,
    drops a pending pairing, takes Tailscale's https down when on and stops the server; 403 for a
    read-only device, 423 when locked, 501 where the server cannot stop itself. Tests: each.
  - Status: done. `Server.Off`, `Store.TurnOff` (which `imux phone off` uses too).
    `TestTurnOffCommand`, `TestTurnOff`.
- [x] **T125.2 The button** · S · deps: T125.1
  - AC: D133: ⏻ beside ⋯ on the list, not for a read-only phone; a question naming the computer
    and how it comes back; after 204 the app says access is off and stops reconnecting. Checked
    in a browser.
  - Status: done. In Chromium and Firefox at a phone's size: the button beside ⋯, Cancel does
    nothing, OK sends `off` once, the banner stays (no reconnect), no button when read-only.
- [x] **T125.3 Docs** · XS · deps: T125.2
  - AC: D133, GUIDE, CHANGELOG (Unreleased).
  - Status: done.

## M124: The phone and the relay trust less (added 2026-11-30)

User request: after a security review of the relay and the phone, fix everything it found
(D132).

- [x] **T124.1 Room keys on the relay** · S · (i-mux-relay)
  - AC: D132, docs/RELAY-PROTOCOL.md: a connection with `X-Imux-Room-Key` claims a room that
    has no key (its SHA-256 kept in `<data>/rooms`, 0600, written atomically, loaded at start; a
    file that cannot be read stops the relay with its name); a claimed room is taken only with
    its key (409 otherwise, logged without the key); no key takes an unclaimed room as before;
    a malformed key is 400; a replaced connection is logged. Tests: claim, the same key
    replaces, another key and no key are refused, no key on a free room, kept across a restart,
    malformed, the claims' limit.
  - Status: done in i-mux-relay (`keys.go`, `--max-keys`, keys in `<data>/rooms`). Its tests
    also found that replacing a connection could hang (the room's HTTP/2 state hook closed the
    room again inside the same `sync.Once`), fixed there. Checked with the real binary and
    i-mux's computer side: another key and no key get 409, the room's own key is taken, and
    all of it holds after the relay restarts.
- [x] **T124.2 Room keys on the computer** · S · deps: T124.1
  - AC: D132: `Relay.RoomKey` made with a room (and for a room set up before), sent with every
    connection; 409 stops the dialing with a message that says to connect the relay again.
    Tests: the header, the key kept with the room, a key made for an old `relay.json`, 409.
  - Status: done. `keyedRelay` gives an old `relay.json` its key; `ErrRelayRoom`; connecting
    the relay again after a 409 makes a new room. `TestSetRelay`, `TestRelayRoomKey` against
    the fake relay, which now keeps room keys as the protocol says.
- [x] **T124.3 The LAN only when it is the way in** · S
  - AC: D132: 127.0.0.1 while a relay or Tailscale's https is set up, every interface
    otherwise, switched without a restart; the Phone popup's LAN addresses follow. Tests: the
    host for each setting, the switch.
  - Status: done. `Store.ListenHost`; `follow` moves the listener on the same port within
    `relayPoll`; `printAddresses` lists the LAN only while the server listens there.
    `TestListenHost`, `TestFollow`. Not tried on a Windows or macOS machine (same calls).
- [x] **T124.4 Keys the page cannot read** · M
  - AC: D132: on a secure page the key is a non-extractable WebCrypto key in IndexedDB, sealing
    and opening async and in order; a raw key kept before is moved when its own page opens;
    `http://` pages and a refused IndexedDB keep the raw key; forgetting removes both. Checked
    in a browser: pairing, the stream, a command, moving an old pairing, the `http://` path.
  - Status: done. Checked in Chromium and Firefox (Playwright) against a test server: a new
    pairing keeps only `{id, k}` in localStorage and a CryptoKey whose export fails; a reload
    and a moved old pairing watch a pane and send text; the LAN's `http://` page keeps the raw
    key and works. Safari (WebKit) could not run here.
- [x] **T124.5 Only a PDF opens** · XS
  - AC: D132: a download's type from its content (`%PDF-`), else `application/octet-stream`;
    Open only for `application/pdf`. Tests: a PDF, HTML named `.pdf`, a `.pdf` symlink to HTML.
  - Status: done. `TestDownload` (the symlink case is skipped where symlinks cannot be made).
- [x] **T124.6 Pushes go to push services** · XS
  - AC: D132: the endpoint's host from the push services' list, port 443, no IP address,
    checked on save and on send; no redirects. Tests: each service, an IP, a LAN name, a port,
    a redirect not followed.
  - Status: done. `atPushService`, `noRedirect` on whatever client sends. `TestPushServices`,
    `TestPushNoRedirect`, `TestPushCommand`.
- [x] **T124.7 No replay across a restart** · XS
  - AC: D132: a message sealed more than 5 s before the server's start is refused. Tests: before
    and after the start, the nonce still once.
  - Status: done. `Guard.Start`, `StartGrace`. `TestGuardRestart`.
- [x] **T124.10 An older page still lists a moved computer** · XS · deps: T124.4
  - AC: D132: a moved pairing keeps `key: "idb"` (no key) with `k`, so a page of i-mux 0.83.0
    on the same relay lists it; the app never takes `idb` for a key. Checked in a browser with
    a 0.83.0 computer and a new one on one relay: each page lists both and switches.
  - Status: done. Checked in Chromium and Firefox with the relay binary, a computer built
    from v0.83.0 and one from this tree: each page lists both, switching from the 0.83.0 page
    to the new one (the owner's case) and back works.
- [x] **T124.11 A computer away is said to be** · XS
  - AC: D130, D132: the list of computers asks the page first and, on 503 or 404 (or no
    answer), says the computer is not connected instead of leaving. Checked in a browser with
    one computer stopped.
  - Status: done (`switchTo`). With the 0.83.0 computer stopped, the new page showed the toast
    and stayed, in Chromium and Firefox.
- [x] **T124.12 The same relay again keeps the room; a computer away can be removed** · S
  - AC: D132: `ClearRelay` keeps the room and key aside unless the room was refused for another
    key; `SetRelay` with that relay's address takes them back. The list's away computer offers
    removal (confirmed), which drops its pairing and IndexedDB key. Tests: off and the same
    relay again, another relay, after a 409. Checked in a browser: an away computer removed.
  - Status: done (`relay-last.json`, `roomTaken`, `forgetComputer`). `TestSetRelayAgain`; in
    Chromium and Firefox through the relay binary an old room's entry asked first, stayed on
    Cancel, and went with its IndexedDB key on OK.
- [x] **T124.13 Copilot's input box reads on the phone** · XS
  - AC: D116 (refined): lines of half blocks and half lines are clipped like other borders; a
    border after two or more spaces at a line's end is dropped. Checked in a browser at a
    phone's size, text made larger, with Copilot's lines.
  - Status: done (`RULE`, `EDGE`). At 390 px and 24 px text, in Chromium and Firefox, Copilot's
    `╻▄▄▄…` and `╹▀▀▀…` took one row each (they had taken four) and no line ended with its `┃`.
- [x] **T124.8 Docs** · XS · deps: T124.1–T124.7
  - AC: D132, docs/RELAY-PROTOCOL.md, GUIDE, README, the relay's README, CHANGELOG (Unreleased).
  - Status: done.
- [ ] **T124.9 (USER) The relay updated, on a domain of its own** · XS · deps: T124.1
  - AC: the owner's relay runs the release with room keys, on its own domain, and both phones
    pair again there.

## M123: Files from the computer to the phone (added 2026-11-29)

User request: download a project's file to the phone, any kind, and open a PDF (D131).

- [x] **T123.1 Download and open** · S
  - AC: D131: the `download` op (inside the project, at most `MaxDownload`, 413 above); the file view's Download for every file and Open for a PDF. Unit tests: a file's bytes and type, a folder, `.git`, outside the project, too large; checked at a phone's size.
  - Status: done (`downloadFile`, `MaxDownload`, the `download` op; the file bar's Download, Open
    for a PDF, Edit as before). `TestDownload`; in Chrome at a phone's size the PDF was saved
    byte for byte the same as on the computer.

## M122: What tools like i-mux have and it lacks (added 2026-11-29, planned)

User request: a list of what similar tools for parallel coding agents offer that i-mux does not,
to pick from next. Each task gets its decision in ARCHITECTURE.md when it starts. Recommended
first: T122.1, T122.2 and T122.4. Updated 2026-12-12: T122.5 is done by M141 (Fork); T122.2 is
dropped (the owner does not want one task given to several agents); T122.8 and T122.9 come
first, being small (see **What's next** at the top).

- [ ] **T122.1 A worktree comes ready** · M
  - Seen in: Conductor, Superset (setup and run scripts per workspace).
  - AC: a project's setup (e.g. `.imux/setup` or a config key) runs when a worktree is made:
    the files it names (`.env` and the like) copied from the main checkout, its install command
    run, and each worktree's dev server given a port of its own; failures shown, not hidden.
- [ ] ~~**T122.2 One task to several agents, the best one kept** · L · deps: T122.1~~
  **Dropped (2026-12-12):** the owner does not want one task given to several agents (D105
  dropped with M110's Arena).
  - Seen in: Cursor (best-of-N).
  - AC: one prompt goes to two or more CLIs at once, each in its own worktree; their results
    side by side (changes, tests, the agents' last words); the one picked is merged and the
    others' worktrees removed.
- [ ] **T122.3 An agent hands work to a new agent** · M
  - Seen in: workmux (`/worktree`), Omnara (sub-agents).
  - AC: i-mux's MCP server lets an agent start another agent (a CLI it names or the default)
    in a new worktree with a prompt, within the bus's guards (D122), and later read its result.
- [ ] **T122.4 Pull requests and CI** · M
  - Seen in: Conductor, Claude Squad.
  - AC: a worktree's branch opens a pull request in one step (`gh`); its checks (passing,
    failing, running) show in the sidebar and on the phone; review comments can be sent to
    the agent. Without `gh`, the step says how to get it.
- [x] **T122.5 A conversation in two branches** · M
  - **Done by M141 (2026-12-04, D154):** Fork from the sidebar, the pane menu and History
    (T141.1), forks found and marked in History (T141.2).
  - Seen in: Nimbalyst (sessions branched).
  - AC: from History, a conversation continues as a second one (the CLI's own fork where it
    has one, else a handoff), the first left as it was; both listed, each with its origin.
- [ ] **T122.6 Agents in a box** · L
  - Seen in: workmux (Docker, Podman, Apple Container, Lima).
  - AC: an agent can run in a container that sees only its worktree (and the CLI's own
    login); Auto-approve offers it; macOS, Linux and Windows each say what they use or that
    it is not there.
- [ ] **T122.7 Agents on a server** · L
  - Seen in: Superset 2.0 (remote workspaces), Omnara.
  - AC: a project's agents run on a server of the user's (the relay's, or another over SSH,
    building on D73's machines) and keep running when the laptop sleeps; the sidebar and
    the phone show and drive them as local ones.
- [ ] **T122.8 Worktrees nobody uses, cleaned up** · S
  - Seen in: agent-deck (`worktree cleanup`).
  - AC: worktrees and branches left by closed work are listed (merged or not, last change)
    and removed in one step, never one with uncommitted changes without asking.
- [ ] **T122.9 A worktree's branch named from its task** · S
  - Seen in: workmux.
  - AC: a new worktree's branch name is made from its prompt (`fix-login-page`), short, valid
    and free; the user can change it before it is made.

## M121: Every computer on one phone page (added 2026-11-29)

User request: one relay, several computers; the phone should switch between them in one place (D130).

- [x] **T121.1 The computer switcher** · M
  - AC: D130: hello's `computer`; the app keeps it with its pairing, lists the pairings of its origin, and with more than one shows the computer's name with ▾ and a sheet that opens another; the manifest's scope `../`. Unit test of hello's name; checked at a phone's size with two computers on one origin.
  - Status: done (`Server.Computer`, `ComputerName`; the app's `computers`, `listTitle`,
    `computerMenu`; manifest scope `../`). `TestHelloNamesComputer`; checked in Chrome at a phone's
    size with two servers behind one origin (`/r/a/`, `/r/b/`): one paired shows `i-mux` and its
    name, two show the name with ▾, the sheet lists both and opens the other.
- [x] **T121.2 Notifications name the computer** · S
  - AC: D130: the subscription's `many`, sent again when the count changes; with it the notification names its computer (locked too). Unit tests.
  - Status: done (`Subscription.Many`; `syncMany` after hello and when notifications are turned on;
    `notification` names the computer). `TestNotificationNamesComputer`.

## M120: Steady before the release (added 2026-11-29)

User request: release what is done, after the e2e that failed on Ubuntu is fixed at its cause (D129).

- [x] **T120.1 Deleting a skill leaves no link** · S
  - AC: D129: the folder goes before its links; `Sync` takes back a link whose skill went meanwhile. Unit tests of both; `TestSkillsInJobs` passes repeatedly under load on Ubuntu (Docker, 2 CPUs).
  - Status: done (`__skill trash` and `delete-permanently`: links found, folder gone, links
    removed; `skills.Sync` takes back a link whose `SKILL.md` went). `TestSyncSkillGone`. In Docker
    (Ubuntu 24.04, 2 CPUs, six at once, scale 3) the test failed 7 times in 30 before, the link to
    the trashed skill left behind; after, 36 in 36 passed.
- [x] **T120.2 Release v0.81.0** · XS · deps: T120.1
  - AC: CHANGELOG's Unreleased as 0.81.0, tag pushed, release built, installed here.
  - Status: done (tag v0.81.0 after CI passed on 85972e8).

## M119: The engine named for what it is (added 2026-11-29)

User request: i-mux runs on i-mux-core alone; the old multiplexer's name need not appear any more, history aside (D128).

- [x] **T119.1 Code** · M
  - AC: D128: `internal/engine`; types, functions, tests and comments name the engine; external names (`TMUX`, `TMUX_PANE`, the terminal type, the `-V` line) and the old-name readers kept in one place each.
  - Status: done (`internal/engine`; `engine.EnvSocket`, `EnvPane`, `TermProgram`, `TermType`,
    `PaneOfEnv`, `SocketOfEnv`; `internal/oldnames` for the old names; the old server's move in
    `workspace/legacy.go`). The comments' wording was swept, then read line by line where it named
    the old program itself. Only the engine's `-V` line, the names above and the old-name readers
    keep the word.
- [x] **T119.2 Settings, files and environment** · S · deps: T119.1
  - AC: D128: `[workspace]` (the old section read, the header renamed once, `[workspace]` wins); `engine.conf`, `engine.local.conf` (renamed once, never overwritten); `IMUX_ENGINE_*` with the old names as fallbacks. Unit tests of each move.
  - Status: done (`config.Workspace`, `oldNames.read`, `MigrateFile`, called by every command's
    config load and by `config.Set`; `paths.MoveOldConfs` in `EnsureConf`; `oldnames.Env`).
    `TestOldSection`, `TestMigrateFile`, `TestMoveOldConfs`, `TestEnv`. Found on the way: a section
    header with a comment (`[x]  # …`) was not found by `config.Set`, which added a second one and
    broke the file.
- [x] **T119.3 Docs and messages** · S · deps: T119.1
  - AC: D128: README, docs, CONTRIBUTING, AGENTS, skills, messages, Makefile, scripts and CI name the engine; released CHANGELOG entries, earlier decisions and milestones stay as written.
  - Status: done (README, GUIDE, TROUBLESHOOTING, AGENT-BUS, CONTRIBUTING, AGENTS, the skills, the
    messages in both languages, install.sh, the measure and screenshot scripts, which now drive
    imux-core, CI, the engine issue template). PERF.md's dated measurement and ARCHITECTURE's open
    questions and verification log are records and stay.

## M118: The phone's conversation and files at hand (added 2026-11-29)

User report: on the phone, an agent's earlier lines never came, and the project's files were not to be found (D126).

- [x] **T118.1 Earlier messages** · M
  - AC: D126: `imux __conversation --pane %N` (JSON: the last 80 entries, capped); the phone's `conversation` op for agent panes, hello's `conversation`; the app's Earlier messages view, falling back to earlier lines. Unit tests of the command's JSON and of the op (only agent panes).
  - Status: done (`__conversation`, `cli.ConvOf`; `Conversationer`, the `conversation` op; the
    app's Conversation view: bubbles, the tools of text-less turns on one line, code blocks, Refresh
    and the screen's earlier lines). `TestConvOf`, `TestExtras`; e2e `TestPhoneActions` reads the
    fake Claude's conversation through the engine. Checked at a phone's size in Chrome.
- [x] **T118.2 Files at hand** · XS
  - AC: D126: Files, Git and Changes in an agent's ⋯ menu; a Files button in a project's header.
  - Status: done; and the folder they read: `=<session>:` (phone and closing a project). e2e
    `TestPhoneActions` (the project's folder) and `TestRestoreProject` (a closed project's snapshot
    is not open) fail without it.
- [x] **T118.3 Edit a text file on the phone** · M
  - AC: D127: `file` gives `hash` and `editable` (and `crlf`); `file-save` in parts, written only
    when the hash still holds (409 otherwise), only an existing file inside the project, never
    from a watching phone; mode kept; the app's Edit, Save, Cancel, and Reload / Overwrite on a
    conflict. Unit tests: a save in parts, a stale hash, outside paths and `.git`, a watching
    phone, CRLF and the mode kept.
  - Status: done (`readFile`'s `editable`, `hash`, `crlf`; `saveFile`; `Server.fileSave`, parts
    of `SavePart` characters kept per device `SaveFor`; the app's file bar, text box, Save in
    parts, the conflict's Reload / Overwrite, and Back asking before edits are lost).
    `TestFileSave`; checked at a phone's size in Chrome: edit, save, a conflict, overwrite.

## M117: Correct and steady (added 2026-11-29)

User request: first correctness, then reliability: every menu's target its own, failures that
show, and e2e that neither fails under load nor takes five minutes (D124, D125).

- [x] **T117.1 Slots: a menu's or a prompt's target is its own** · M
  - AC: D124: `tmux.Slot`; the explorer's and HTML menus, skills, Source Control and git, the
    rename, name, machine, worktree and web prompts use one per menu or prompt and name it with
    `--slot`; without it the global options as before; old slots pruned. Unit tests of the slot
    and of each menu's commands; e2e of two menus at once not taking each other's target.
  - Status: done (`tmux.Slot`, `PruneSlots`; the explorer, HTML, skill and Jobs' skill menus,
    Source Control (`scmui.Ctx.Slot`, the view and sort stay global), git, and the rename, name,
    machine, worktree and web prompts; `--slot` on `__file`, `__skill`, `__scm`, `__git`,
    `rename`, `__name-session`, `machine`, `worktree`, `web`). `TestSlot`, `TestPruneSlots`,
    `TestPromptsHaveSlots`; the menus' tests read prompts through `unslot`; e2e
    `TestSlotsKeepTargets` (a menu's Move to Trash takes its own file, not another menu's or the
    global one), and the menus' e2e tests pass.
- [x] **T117.2 Failures show** · S · deps: T117.1
  - AC: D124: `imux --ui`; a failure logged to `~/.imux/logs/ui.log` (bounded) and shown unless
    the command already said something; `imux doctor` lists the last ones. Unit tests; e2e of a
    menu command that fails showing its message.
  - Status: done (`tmux.UIFlag` ends every UI command, both forms; `cli.Run` takes it off;
    `reportUI`, `ui.log`, `tmux.Said`, `imux doctor`'s list). `TestUILog`, `TestUIArgs`; e2e
    `TestUIFailureShows` (on the client, in ui.log, in doctor). The flag goes last, not first:
    the many tests and bindings that name a command keep their prefix.
- [x] **T117.3 Steady and faster e2e** · S
  - AC: D125: waits scaled by `IMUX_E2E_SCALE` (CI 3); `make e2e` in shards (`E2E_SHARDS`);
    CI's e2e jobs in shards. Every test still runs once.
  - Status: done (`scaled` in the harness, `scripts/e2e.sh`, `make e2e`, CI: 2 shards, scale 3;
    Windows scale 3). Here the e2e went from 336 s to about 120 s, `make ci` to 257 s. The three
    latency tests run alone after the shards. Sharding found the limit tests' fixed "resets
    3pm", a past reset from 3pm to 3am since D124's limit fix: they use a reset two hours ahead.

## M115: The phone from anywhere, through a relay the user runs (added 2026-11-28)

User request: the phone reaches i-mux away from home without i-mux depending on any service;
anyone can run the relay on their own server, and it lives in its own repository (D115). Replaces
T109.5.

- [x] **T115.1 The protocol, written down** · XS
  - AC: `docs/RELAY-PROTOCOL.md`: v1's connection, rooms, forwarding, limits, errors and what a
    relay can see; i-mux and i-mux-relay both follow it.
  - Status: done.
- [x] **T115.2 i-mux-relay: the relay** · M · deps: T115.1 · (repository `i-mux-relay`)
  - AC: `imux-relay` (Go, one binary): `--domain` (Let's Encrypt, `:443` and `:80`), `--listen`
    with `--no-tls`, `--data` (certificates and the secret, 0600); the secret made on the first
    start and the `imux phone relay …` line printed; the computer's `Upgrade: imux-relay.v1`
    connection checked against the secret, then spoken to in HTTP/2; `/r/<room>/…` forwarded with
    the limits of the protocol, streamed (SSE), 503 while the computer is away; a newer
    connection for a room replaces the older; `GET /healthz`. Unit tests with a fake computer;
    `go vet`, CI on Linux, macOS and Windows.
  - Status: done (i-mux-relay `1abae54`): `internal/relay`, `cmd/imux-relay`, `make ci`; tests
    with a fake computer over plain HTTP and TLS (the phone in HTTP/2), a dead computer dropped
    by the ping.
- [x] **T115.3 i-mux-relay: one line to install, releases** · M · deps: T115.2
  - AC: D115: `install.sh` (`curl … | sudo sh [-s -- <domain>]`): Linux amd64 or arm64, the newest
    release's binary into `/usr/local/bin`, a systemd service (its own user, `StateDirectory`,
    the right to bind 443), started, and the link printed; run again, it updates and keeps the
    secret. `imux-relay` prints the link `https://<domain>#<secret>`, and with no `--domain`
    takes the server's public IPv4 as `a-b-c-d.sslip.io`. GoReleaser (Linux, macOS, Windows;
    amd64, arm64) on a `vX.Y.Z` tag, a Docker image on GHCR (`docker run` in one line too), the
    README's steps; shellcheck on the script. Tests: the link, the sslip.io name.
  - Status: done (i-mux-relay v0.1.0: six archives, checksums.txt, the image on GHCR). The one
    line was run as written in a systemd Ubuntu container: it downloaded v0.1.0, checked its
    checksum, started the service and printed the link; run again, it kept the domain and secret;
    behind NAT with no domain it stops the service and says to give one. Let's Encrypt itself
    (and sslip.io with it) needs a server with a public address: not tried here.
- [x] **T115.4 i-mux: the computer dials the relay** · M · deps: T115.1
  - AC: `imux phone relay <url> --secret S` (checks it once and saves `~/.imux/phone/relay.json`,
    0600, with a room made then), `imux phone relay off`, `imux phone relay` (its state);
    `__phone-serve` keeps one connection to the relay (proxy from the environment, a backoff of
    1 s to 60 s) and serves its handler over it in HTTP/2, besides the LAN; the app's paths are
    relative so it works under `/r/<room>/`; the QR code carries the relay's address when one is
    set; the Phone popup shows the relay and its state (connected, connecting, the error).
    Standard library only (D13). Unit tests against an in-process relay that follows the
    protocol (the relay's repository is not imported).
  - Status: done (`internal/phone/relay.go`, `imux phone relay`). `TestRunRelay` pairs, streams
    and types through a fake relay, and checks the comeback, a refused secret and clearing the
    relay. Also run here with the real `imux-relay` (`--no-tls`, loopback) and a real `imux` in a
    temporary home, and paired in headless Chromium at `/r/<room>/`.
- [x] **T115.8 i-mux: connect from the Phone popup** · S · deps: T115.4
  - AC: D115: `imux phone relay '<link>'` takes the link (`https://host#secret`); the Phone popup
    shows the relay's state and offers **Connect a relay…** (paste the link) and **Disconnect
    the relay**; English and Turkish. Unit tests of the link.
  - Status: done (`phone.ParseRelayLink`, the popup's `c` and `x`). Run here with the real
    `imux-relay` and `imux phone --popup`: the pasted link connected and the state showed.
- [x] **T115.9 The computer's connection is a WebSocket** · S · deps: T115.4, T115.2
  - AC: D115, RELAY-PROTOCOL v1 as rewritten 2026-11-28: through a Cloudflare quick tunnel the
    relay's own `Upgrade: imux-relay.v1` was refused (`400` from Cloudflare) while the phone's
    requests and streams passed. Both sides speak RFC 6455 (the handshake with its accept and
    subprotocol checked; binary frames carrying the byte stream, masked from the computer;
    ping, pong and close), with no module (standard library in i-mux, D13; the relay too).
    Unit tests of the framing on both sides; the tests of T115.2 and T115.4 pass over it; checked
    again through a Cloudflare quick tunnel.
  - Status: done (`internal/phone/ws.go`; i-mux-relay `75c9e08`). Through a Cloudflare quick
    tunnel with the real binaries: the computer connected through it, a phone paired in headless
    Chromium through it both ways, and the connection held 150 s idle (the relay's HTTP/2 ping).
- [x] **T115.10 Long polling where a stream is held** · S · deps: T115.4
  - AC: D115: with a real phone on mobile data through a Cloudflare quick tunnel the app's dot
    turned green and no project came: Cloudflare held the event stream until it ended (a plain
    SSE server showed the same; the relay is not the cause). `GET api/poll` gives the sealed
    messages the stream gives, at once when there is something new, else after 20 s; `first`
    starts the feed over; feeds kept two minutes after the last poll; the app polls when its
    stream brings no hello within 4 s. Unit tests of the poll (first, changes, the wait, a
    replay, an unknown device); checked through the tunnel and on the owner's phone.
  - Status: written (`Server.poll`, `feed`; the app's `startPolling`); `TestPoll`. Through the
    Cloudflare tunnel in headless Chromium the stream opened empty, the app polled after 4 s,
    and the owner's real projects and agents showed; then on the owner's Android phone on mobile
    data through the same tunnel (2026-11-28).
- [ ] **T115.5 i-mux: notifications on the phone** · M · deps: T115.4
  - AC: D115: a service worker and a **Notify me** button in the app (over HTTPS only); the
    subscription reaches the computer sealed (`op: "push"`) and is kept with the device;
    `__phone-serve` follows the agents' states and pushes when one starts to need the user or
    finishes working; VAPID (ES256, keys in `~/.imux/phone/vapid.json`, 0600) and RFC 8291
    `aes128gcm`; endpoints only on the push services' hosts; a 404 or 410 drops the
    subscription; `[phone] push` = `"names"` (default), `"plain"`, `"off"`; forgetting a device
    drops its subscription. Unit tests: RFC 8291's test vector, the JWT, the hosts, the
    transitions; the app checked in headless Chromium.
- [ ] **T115.6 Docs** · XS · deps: T115.4, T115.5
  - AC: GUIDE ("Your phone": anywhere, step by step), CONFIG (`[phone] push`), README,
    CHANGELOG (Unreleased).
- [ ] **T115.7 A real phone through a real relay (USER)** · S · deps: T115.3, T115.5
  - AC: on a relay on a server, an iPhone and an Android phone pair on mobile data, watch and
    answer an agent, and get a notification with the screen locked.

## M114: Copying text out of an agent (added 2026-11-27)

User request: text selected in Copilot inside i-mux does not reach the clipboard, while it does
in the same terminal without i-mux (D114).

- [x] **T114.1 Programs' copies reach the clipboard** · S
  - AC: the generated config has `set -s set-clipboard on`, for tmux and i-mux-core, on every
    system (golden files); imux puts `COPILOT_MULTIPLEXER=none` in its environment unless set, so
    the server, its panes and the agents it starts have it. An e2e test: an agent pane has the
    variable, and a program's plain OSC 52 there becomes a paste buffer.
  - Status: done. `tmux.SetPaneEnv` in `cli.Main` (i-mux-core has no `set-environment`);
    `TestCopyReachesClipboard` fails without the change. Copilot's tmux path was traced in its
    own code: it runs the system's `tmux` (3.2a here), which cannot talk to i-mux-core.
- [x] **T114.2 Docs** · XS · deps: T114.1
  - AC: D114, §9.2, GUIDE, CHANGELOG (Unreleased).
  - Status: done.
- [ ] **T114.3 Copy from a real Copilot (USER)** · XS · deps: T114.1
  - AC: in a Copilot started after the change, text selected with the mouse pastes elsewhere.
- [x] **T114.4 i-mux's own copies reach the system clipboard** · S · deps: T114.1
  - AC: D121: the `pane-set-clipboard` hook runs `imux __clip` (golden files), which writes the
    newest paste buffer with `fileops.CopyText`, and does nothing under SSH. An e2e test: a
    selection made in copy mode reaches `IMUX_COPY_COMMAND`.
  - Status: done (`imux __clip`, the hook in `conf.go`, golden files). e2e
    `TestSelectionReachesSystemClipboard` fails without the hook and passes with it.

## M113: Auto-approve's own words (added 2026-11-27)

User request: Auto-approve should not be i-mux's fixed rules. It should look at the choices in
order — the first first — and answer the first whose text holds one of a list of words ("Yes,
Allow" and the like, case-insensitive), with the list in config.toml, where he edits it himself
(D113).

- [x] **T113.1 The words drive the choice** · M
  - AC: `approve.Answer(agent, prompt, words)`: the first choice, in the listed order, whose text
    holds one of the words (case-insensitive) is answered with its own key — the key its row
    shows, else its number, Enter on OpenCode's highlighted button, Antigravity's `y` on its
    first choice. The per-CLI wordings and question rules go. Unit tests: each CLI's screen, a
    word of the user's own in another language, the case, the order (the first match wins), none
    matched; a plan, a trust question and an agent's yes/no question answered by the words.
  - Status: done. `answer.go`; the box Copilot draws under an organization policy, the wrapped
    label and the direct-mode footer all covered. Matches are literal substrings, not regular
    expressions; choice order takes priority over word order. The menu warns that a matching
    choice can grant future permissions too.
- [x] **T113.2 The words in config.toml** · S · deps: T113.1
  - AC: `approve_words` (default `["yes", "allow"]`) in config.toml and docs/CONFIG.md, kept
    trimmed, lower-case, without doubles and never none — empty restores the defaults; the
    Auto-approve menu's note names the words and where they live; the watcher takes a change at
    once (it restarts on one already). Unit tests of the normalizing.
  - Status: done. `config.NormalizeWords`; the note names the words and `approve_words` in
    config.toml. `TestAutoApprove` covers defaults and custom case-insensitive words end to end
    on Linux/macOS; its existing Windows skip remains because the fake uses `stty` raw mode.
    Native Windows behavior is covered by parser/state-machine unit tests in CI.
- [x] **T113.3 Docs** · XS · deps: T113.2
  - AC: D113, GUIDE, README, README.tr, CHANGELOG (Unreleased).
  - Status: done.

## M112: Auto-approve (added 2026-11-27)

User request: instead of starting the agents with their approve-everything switch
(D109, removed in v0.74.1), keep them as they are; when **Auto-approve** is on in
Settings, let i-mux itself answer the permission prompts an agent shows, from the
screen (D112).

- [x] **T112.1 The prompt parser** · M
  - AC: `internal/approve` finds the permission prompt at the bottom of a screen:
    the choices (numbered rows, or OpenCode's buttons), followed only by blank
    lines, box borders and key hints, the question line above; and per CLI the key
    for the plain yes, this once (Claude Code and Copilot "1", Codex the key the
    row itself shows, Antigravity "y", OpenCode Enter when a capture with colors
    shows "Allow once" as the highlighted button). Never the "don't ask again"
    choice, never anything whose first choice is not the plain yes. Unit tests with
    synthetic screens of each CLI, and negatives: a transcript's numbered list, a
    list above the input box, a plan approval, an unknown question, a menu.
  - Status: done. `Find`, `Key` and `HighlightedOnce`; `approve_test.go` with each
    CLI's screen and the negatives, the formats from each CLI's own docs and
    source (Codex's keymap defaults, OpenCode's buttons, Antigravity's
    confirmation keys).
- [x] **T112.2 The watcher answers** · S · deps: T112.1
  - AC: with `on_permission = "approve"` (default "wait") the watcher answers one
    prompt per tick in one exec (`send-keys` and `@imux_approved`, the count on
    the pane), once per prompt: a prompt still on screen 10 s later is left to the
    user, never tried again; screens are read while no client is attached, at the
    idle interval; `watch.log` notes each answer (pane and agent, no screen text).
    Unit tests of the state machine.
  - Status: done. `watch.Approver` behind `Detector.Approve`, `WatchDetached` with
    it; `approve_test.go` over the fake server, `IMUX_APPROVE_GIVEUP` for tests.
- [x] **T112.3 Settings → Agents → Auto-approve** · S · deps: T112.2
  - AC: the row (`y`) with Off / On ⚠ and its menu's two values and a note;
    `__settings set on_permission approve|wait`; `on_permission` in config.toml and
    docs/CONFIG.md; the agent's row shows `✓ N`, the prompts i-mux answered since
    the pane was last looked at. i18n (en, tr); unit tests (the row, the menu, the
    key written, the badge).
  - Status: done. `SettingMenu("on_permission")`, `autoApproveLabel`;
    `sidebar.OptApproved` and the badge; settings, setSetting and approved tests.
- [x] **T112.4 Docs and e2e** · S · deps: T112.2
  - AC: GUIDE, README, README.tr, CHANGELOG (Unreleased); an e2e test whose fake
    agent shows a Claude-style prompt and receives "1".
  - Status: done. `e2e/approve_test.go` (the fake agent reads the key with its
    pty in raw mode, as a real CLI does), skipped on Windows with its reason;
    GUIDE, README, README.tr, CHANGELOG, docs/CONFIG.md regenerated.
- [ ] **T112.5 Check each CLI (USER)** · S · deps: T112.1
  - AC: with Auto-approve on, a real Claude Code, Copilot, Codex, Antigravity and
    OpenCode each have one permission prompt answered from the screen, and a
    second one left alone once answered does not take; the formats and keys go
    into §20/§21 as structure only.
  - Status: Copilot verified 2026-11-27, live: an organization policy's
    confirmation draws the question and the choices inside a box, its hint row
    "↑/↓ to navigate · enter to select · esc to cancel" below them, and the
    answer "1" ran the command at once (the "/" of "↑/↓" and key spans are
    hint words since). Claude Code, Codex, Antigravity and OpenCode remain.

## M111: Approve everything (added 2026-11-26)

User request: a setting that makes Claude, Copilot and the other agents approve every tool call
themselves, in their interactive panes too, not only in Jobs' headless runs (D109).

Shipped in v0.74.0 and removed in v0.74.1 at the user's request (D109): Copilot still asked under
the organization's policy, so it did not help where it was wanted.

- [x] **T111.1 The switch on every launch** · S
  - AC: D109: `auto_approve` (top level, default false) in the config, its template and
    docs/CONFIG.md; `agent.ApproveArgs` gives each CLI's switch (Claude Code and Antigravity
    `--dangerously-skip-permissions`, Copilot `--allow-all`, Codex
    `--dangerously-bypass-approvals-and-sandbox`, OpenCode `--auto`); the workspace's launch spec
    and `imux handoff` put it before the agent's `args` when on, once (not when `args` already
    has it), and nothing when off; Jobs unchanged. Unit tests (each agent's argv on and off, a
    resume, the switch already in `args`, the handoff's argv).
  - Status: done. `Info.ApproveFlag` and `agent.ApproveArgs`; `WS.Spec` and `imux handoff`;
    `TestApproveArgs`, `TestSpecAutoApprove`, `TestHandoffAutoApprove`.
- [x] **T111.2 Settings → Agents → Approve all** · S · deps: T111.1
  - AC: D109: the row (`y`) shows Off or On ⚠; its menu has Off and On ⚠ (approve everything) and
    a line saying it applies to agents started after; `__settings set auto_approve on|off` writes
    the key; i18n (en, tr); unit tests (the row, the menu, the key written).
  - Status: done. `approveLabel`, `SettingMenu("auto_approve")`, `settingKeys`;
    `TestSettingsMenu`, `TestSettingMenus`, `TestSetSetting`.
- [x] **T111.3 Docs** · XS · deps: T111.2
  - AC: GUIDE, README and README.tr, CHANGELOG.
  - Status: done (GUIDE Settings, README and README.tr Configuration, CHANGELOG Unreleased).
- [x] ~~**T111.4 Check each CLI (USER)**~~ · XS · deps: T111.1
  - Dropped with the feature (Q33 closed): Copilot 1.0.116 with `--allow-all` still asked,
    "Organization policy requires confirmation".
- [x] **T111.5 Remove Approve all** · S
  - AC: D109: the Settings row, its menu and i18n keys, `auto_approve`, `agent.ApproveArgs` and
    the launch changes are gone; a config with `auto_approve` loads with no warning
    (`removedKeys`, top-level keys too); GUIDE, README, README.tr, docs/CONFIG.md, CHANGELOG
    (Removed). Unit test: the removed key is quiet, a mistyped one still warns.
  - Status: done. The feature commit reverted; `removedKeys` checked for every undecoded key;
    `TestRemovedKeysQuiet`.

## M110: Several agents together (added 2026-11-25)

User request (from a brainstorm): the agents should work together: several on one task, keeping
the best result (D105); another CLI reviewing what an agent just did (D106); one task going
through several agents in turn (D107); and one prompt to many agents at once (D108).

**Arena dropped (2026-12-12):** the owner does not want one task given to several agents;
T110.1–T110.3 (D105) and M122's T122.2 are dropped. Second opinion, recipes and broadcast stay.

- [ ] ~~**T110.1 Arena: worktrees and start** · M~~ **Dropped (2026-12-12):** the Arena (D105).
  - AC: D105: `imux arena new "<task>" --agents a,b[,c,d] [--name N] [--env E]` takes two to
    four installed agents; each gets `<repo>.worktrees/arena-<name>-<agent>` on a new branch
    `arena/<name>/<agent>` from HEAD and starts there with the task as its first message (and the
    environment, D101); the projects are marked as the arena's; a name in use is refused, and
    outside git the worktree message shows. Unit tests (paths, branches, argv, environment) with
    git in a temp folder; e2e with the fake agents.
- [ ] ~~**T110.2 Arena: the dialog and the group** · M · deps: T110.1~~ **Dropped (2026-12-12):** the Arena (D105).
  - AC: D105: Agents' **+** → **⚔ Arena…** opens a popup: the task (several lines), the
    installed agents to tick (a limited one says until when), the name (a slug of the task,
    editable); Enter starts it. PROJECTS lists the contenders under the repository, grouped
    under `⚔ <name>`, each with its state. i18n (en, tr); unit tests (the dialog, the rows).
- [ ] ~~**T110.3 Arena: compare, pick, clean up** · M · deps: T110.1~~ **Dropped (2026-12-12):** the Arena (D105).
  - AC: D105: `imux arena compare <name>` and the group's **Compare…**: per contender its state,
    working time and `git diff --stat` against the base (commits and uncommitted changes), and
    `[arena] test`'s result in its worktree when asked; a row opens its diff, two side by side.
    **Pick <agent>…** (asked first) commits its changes in its worktree and merges its branch
    into the base as D72 does, then offers **Remove the others** (worktrees and projects,
    branches kept). Unit tests (git in a temp folder); e2e: two fake agents write different
    files, one is picked and merged, the other removed.
- [ ] **T110.4 Second opinion: the review run** · M
  - AC: D106: `imux review [--pane P] [--reviewer <cli>]` runs the reviewer headless as Jobs
    run (its read-only flags) in the pane's project, with the fixed prompt over `git diff HEAD`
    and the new files (200 KB at most, else "too large"); the result (`IMUX_LGTM`, else the
    problems and their number) is kept per pane with the turn it reviewed; the reviewer is never
    the agent reviewed. Unit tests with fake CLIs.
- [ ] **T110.5 Second opinion: when a turn ends** · S · deps: T110.4
  - AC: D106: Settings → Agents → **Second opinion** Off / Ask / Auto and the reviewer (another
    CLI, or a fixed one), `[review]` in config.toml; on `working` → idle or Done with
    uncommitted changes the watcher notifies and shows `? review` (Ask) or starts the review
    (Auto), once per turn; nothing runs while Off. Unit tests of the trigger; e2e with a fake
    agent that writes a file.
- [ ] **T110.6 Second opinion: the verdict on the row** · S · deps: T110.4
  - AC: D106: `✓ review` or `⚠ N review` on the agent's row, dimmed once a later turn changed
    the project; a click opens the review in the output view with **Send to <agent>** (pasted
    as the bus pastes, tagged `[review from <CLI>]`, once the agent is idle) and **Dismiss**;
    the agent menu's **Second opinion…** starts one at any time. i18n; unit and e2e tests.
- [ ] **T110.7 Recipes: files and runs** · M
  - AC: D107: recipes in `~/.imux/recipes/*.toml` and `.imux/recipes/*.toml` (steps: `agent`,
    `prompt` with `{task}` `{previous}` `{diff}`, `access`, `model`, `until` and `max`; `[run]
    where`), a file's errors reported with their line; `imux recipe ls|run <name> "<task>"`; a
    run is one `imux __auto exec` running the steps in order as Jobs runs a definition, each
    report going into the next prompt, stopping at a failed step; `until` runs a step again
    while its command fails, `max` times at most. Unit tests with fake CLIs.
- [ ] **T110.8 Recipes: in Jobs** · M · deps: T110.7
  - AC: D107: Jobs lists **RECIPES**; 🚀 opens the Run panel with a **Task** box and when (a
    scheduled recipe keeps its task); the output view shows the steps (`── 2/3 Codex ·
    implement ──`); the report and its notification are a Job's; the three samples are written
    once into `~/.imux/recipes`. i18n; unit tests; e2e: a two-step recipe with fake CLIs passes
    the first step's report to the second.
- [ ] **T110.9 Broadcast: `imux broadcast`** · S · deps: T107.1, T107.2
  - AC: D108: `imux broadcast [--to <target>,…] "<text>"` pastes to each target as the bus does,
    a busy one once it is idle (M107's queue); from the user's terminal it is untagged, from an
    agent's pane it is that agent's message (tag, limits, confirmation); the bus's size limit.
    Unit tests; e2e with the fake agents, one of them working.
- [ ] **T110.10 Broadcast: the popup** · S · deps: T110.9
  - AC: D108: AGENTS' title menu and `prefix B` (`broadcast_key_prefix`) open **Broadcast…**:
    the live agents of every project (the current project's ticked, shells not) under a text
    box; Enter sends; a queued pane shows `⏳ queued`; the last selection is kept. i18n; unit
    tests; e2e.
- [ ] **T110.11 Docs** · XS · deps: T110.6, T110.8, T110.10
  - AC: README and README.tr, the user guide, docs/AGENT-BUS.md for broadcasts, and the
    CHANGELOG with each release.

## M109: The workspace from a phone (added 2026-11-24)

User request: see the terminal and control the agents from the phone, at home and away, and
turn it on and off from the sidebar (D104).

- [x] **T109.1 A QR code in the terminal** · S
  - AC: D104: `internal/qr` encodes text (byte mode, versions 1–10, level M, every mask
    scored) and draws it with half blocks, black on white with its quiet zone; a test decodes
    what it draws with an independent decoder (outside the repository) and checks the
    patterns against the standard.
  - Status: done. OpenCV decoded versions 1, 6, 8 and 10 (`QR_DUMP` writes them); the unit tests
    keep the verified "HELLO" code and check finders, timing and both format copies for
    versions 1 to 10.
- [x] **T109.2 The phone server, pairing and sealing** · L · deps: T109.1
  - AC: D104: `imux __phone-serve` (started by `imux phone on`, recorded like the web view's
    server, stopped by `imux phone off`) serves the app and its API on the LAN; `imux phone
    pair` makes a one-time token and key valid for two minutes and shows the QR code; pairing
    stores the device; every later message is sealed with AES-256-GCM, its timestamp within a
    minute and its nonce never seen; the agents and the watched pane's screen go out by SSE,
    keys and text come in by POST; read-only devices cannot send; `imux phone devices`,
    `readonly` and `forget`. Unit tests of sealing, pairing, replay, read-only and the API with
    a fake engine.
  - Status: done (`internal/phone`, `imux phone`). The daemon was also run here in a temporary
    home with its own engine socket: the app and its headers served, a pairing by its token,
    the device listed, the server stopped by `imux phone off`.
- [x] **T109.3 The phone app** · L · deps: T109.2
  - AC: D104: an embedded PWA: pairs from the URL's fragment and keeps the key in the phone;
    lists projects and agents with their states; shows a pane live (colours, at its size);
    buttons for Yes / No / Enter / Esc / Ctrl+C and arrows; a text box; reconnects by itself;
    works in iOS Safari and Android Chrome. The ciphers are noble-ciphers, vendored (MIT).
  - Status: written and served (`internal/phone/web`); its syntax checked here. Not yet tried
    on a real iPhone or Android phone: the owner tries it first. noble-ciphers is 2.4.0's
    `aes.js` as jsDelivr bundles it, with its licence beside it.
- [x] **T109.4 Phone on the rail** · M · deps: T109.2
  - AC: D104: **Phone** on the rail, above Limits, opens the Phone view: on / off, the
    address(es), **Pair a phone…** (the QR code in a popup), the devices with read-only and
    remove. English and Turkish. Tests of the view.
  - Status: done as a popup (like Limits) rather than a sidebar view: on / off, pair (the QR
    code), read-only and forget by number. The rail shows labels only when every item fits with
    one, so Help never falls off a short pane now that the rail has one more item.
- [x] **T109.7 A better phone app** · M · deps: T109.3
  - AC: D110: `hello` carries the desktop's theme (dark, and light when it follows the
    terminal), as hex per token, read at each connection; `watch` takes `lines` (0–500) and the
    screen then has that much scrollback; the keys `BTab` and `4`–`9`; the app: summary and
    "needs you" first, project cards, CLI marks, state with its time, quick answers from the
    screen's numbered choices, key bar, growing message box, A− / A+, back to the bottom,
    Earlier, a banner and vibration when an agent starts to wait; English and Turkish. Only
    `internal/phone` and the server's start change. Unit tests (the theme in hello, the
    colors' hex, lines clamped and passed on, the new keys); the app's syntax checked
    (`node --check`) and its choice parser tested with node.
  - Status: done. `phone.Look`, `LookOf`, `Colors` (`look.go`); `watch` with `lines`;
    `web/choices.js`; `TestMore`, `TestLookOf`. The app was checked here in headless Chromium at
    a phone's size against a fake engine (the list, a pane with Copilot's question as buttons);
    not yet on a real phone.

- [x] **T109.8 A friendlier phone app** · S · deps: T109.7
  - AC: D111: quick prompt chips (defaults in English and Turkish, + saves, a long press
    removes, kept in localStorage); a swipe opens the next or previous agent, "n/m" in the
    header; an offline bar and a notice when a send fails; numbered pairing steps; a home-screen
    tip once, not in standalone mode; a double tap fits the font. Only `internal/phone/web`
    changes. Checked with `node --check` and in headless Chromium at a phone's size.
  - Status: done (`web/app.js`, `app.css`, `index.html`). Checked in headless Chromium at
    390×844 against a fake engine: the pairing steps, the tip, a swipe on the header moving
    from 1/3 to 2/3, + saving a prompt. Not yet on a real phone.

- [x] **T109.9 The phone app reads well and manages the agents** · M · deps: T109.8
  - AC: D116: wrapped lines at a readable size, a double tap to the fitted screen and back;
    redrawn only on change and never over a selection; only the answers while an agent asks,
    with a button for the keys and the message box; ↵ and ^C first on the key bar, which fades
    while it scrolls on; Earlier right above the lines; an agent that needs you listed once;
    ⋯ on an agent and in a pane's header (Continue in, Rename, Close), + on a project (a new
    agent); hints once. The server's `act` (`switch`, `rename`, `close`, `new`) with its checks
    and the installed CLIs in `hello`; unit tests with a fake engine; the app checked in
    headless Chromium at a phone's size.
  - Status: done (`web/app.js`, `app.css`, `index.html`; `Manager`, `act` in `server.go`;
    `TmuxEngine.Act`). `TestActions`, `TestNoActions`; e2e `TestPhoneActions` runs rename, new,
    switch and close on the real engine from outside the workspace. Checked in headless Chromium at
    390×844 against a fake engine: the list with ⋯ and +, both sheets, a question with only its
    answers, the keys opened and fading, a rename and a close, wrap and fit by double tap. Not yet
    on a real phone.

- [x] **T109.10 Notifications when an agent needs you** · M · deps: T109.9, T115.4
  - AC: D117: VAPID keys made once; `push` stores and drops a device's subscription; while one
    exists the server reads the agents every 3 s and, when one starts to need you, sends RFC 8291
    encrypted Web Push with a VAPID JWT to each subscribed device (generic text for a locked one;
    404/410 drop it); `sw.js` shows it and opens the agent on a tap; the app's menu turns them
    on and off, and says why where the page is not secure. Unit tests: the payload decrypts as a
    browser would, the JWT verifies, a state change sends once, 410 drops.
  - Status: done (`webpush.go`, `notify.go`, `web/sw.js`). `TestWebPushVector` encrypts RFC
    8291's own example to its bytes; `TestNotify` opens each push as a browser would, verifies the
    VAPID token and checks once-per-change, the locked text and a 410; `TestPushCommand`. In
    headless Chromium the menu, the permission and the service worker; a real push service needs
    a real phone, not yet tried.

- [x] **T109.11 A lock with the phone's Face ID or fingerprint** · M · deps: T109.10
  - AC: D117: `lock-challenge`, `lock-set`, `unlock`, `lock-off` and `lock`; the server verifies
    registration and assertion (type, challenge once, origin, RP id hash, UP and UV, signature
    ES256/RS256); a locked device's hello is `locked` and commands get 423; an unlock ends 10 min
    after the last request. Unit tests with a software authenticator (ES256 and RS256), replayed
    and wrong challenges, wrong origin, missing UV.
  - Status: done (`lock.go`). `TestLock` with software authenticators (ES256, RS256): wrong and
    replayed challenges, another origin, no UV, a wrong signature, expiry, lock-off. In headless
    Chromium with Chrome's virtual authenticator: the lock set, the app locked after the unlock
    lapsed (no agent in the page), unlocked again. Not yet on a real phone.

- [x] **T109.12 Changes and photos from the phone** · M · deps: T109.9
  - AC: D118: `changes` (the list) and `diff` (one listed path, capped); `api/upload` (sealed,
    8 MB) saves under the images folder and types the path into the agent; the app's Changes
    view and 📎. Unit tests with a temporary repository and a fake engine; the app checked in
    headless Chromium.
  - Status: done (`gitops.FileDiff`, `upload.go`, the app's Changes view and 📎). `TestFileDiff`,
    `TestExtras`, `TestUpload`; checked in headless Chromium (the list, a diff, a photo typed in).

- [x] **T109.13 Limits, Auto-approve and every project on the phone** · S · deps: T109.9
  - AC: D118: `limits` (the JSON of `imux limits`), `approve` on/off (runs `imux __settings set
    on_permission`, read-only refused), `hello` says whether it is on; projects with no agent
    listed with +. Unit tests with a fake engine; e2e for a new agent in a project without one.
  - Status: done. `TestExtras`; e2e `TestPhoneActions` starts an agent in a project with none on
    the real engine. The menu, the limits and Auto-approve checked in headless Chromium.

- [x] **T109.14 Terminals on the phone** · M · deps: T109.13
  - AC: D119: `Project.shells` (plain panes with their command); watch and send take them; rename
    and close; `new` with `shell`; the app lists them, opens them like an agent, and the
    project's menu (Files, Git, Changes, + Agent, + Terminal). Unit tests with a fake engine; e2e
    for a terminal opened from the phone.
  - Status: done (`Project.Shells`, the server's terminal checks, the app's rows and project
    menu). `TestShells`; e2e `TestPhoneActions` opens a terminal from the phone on the real
    engine. Checked in headless Chromium (the list, the menu, a terminal).

- [x] **T109.15 The project's files on the phone** · S · deps: T109.14
  - AC: D119: `files` (a folder's entries) and `file` (text, binary, image) inside the project
    folder only, symlinks resolved; the app's Files view. Unit tests: `..`, an absolute path and a
    symlink out are refused; `.git` hidden; caps.
  - Status: done (`files.go`, the app's Files view). `TestFiles` (`..`, `/../..`, `.git`, a link out
    refused and not listed; text, binary, image). Checked in headless Chromium.

- [x] **T109.16 Git on the phone** · M · deps: T109.14
  - AC: D119: `git` (branch, upstream, ahead/behind, changes, 20 commits), `branches`, and
    `git-do` commit, pull (`--ff-only`), push, checkout, without a terminal and with git's words
    on failure; read-only refused; the app's Git view. Unit tests on a temporary repository with
    a bare remote.
  - Status: done (`gitview.go`, `gitops.Net`, the app's Git view). `TestGitPhone` on a temporary
    repository with a bare origin: commit, push (the origin has it), pull, checkout, git's words
    on a failure, read-only refused. In headless Chromium a commit and a push from the Git view.

- [x] **T109.17 HTTPS for the phone over Tailscale** · S · deps: T109.10
  - AC: D120: `imux phone https on|off` and the popup's letter; the checks (running, HTTPS
    certificates, the serve's approval link, Linux's operator) with what to do in English and
    Turkish; the setting kept, re-pointed at each start, off with `phone off`; the QR code's https
    address; only i-mux's serve removed. Unit tests with a fake tailscale CLI (status JSON, serve
    output, the arguments); tried on this machine's Tailscale.
  - Status: done (`tailscale.go`, `imux phone https`, the popup's h). `TestTailscaleStatus`,
    `TestTailscaleServe` (the exact arguments, an approval link, the operator, another failure)
    and `TestHTTPSSetting` with the test binary as a fake CLI. On this machine's Tailscale 1.104.7
    it stopped before changing anything and pointed to the admin console: this tailnet has no
    HTTPS certificates yet; the serve itself waits for the owner to turn them on.

- [ ] ~~**T109.5 Anywhere: relay and notifications** · L · deps: T109.3~~ **Moved to M115
  (2026-11-28):** the relay is one the user runs (D115).

## M107: Agents ask each other, across projects and CLIs (added 2026-11-24)

User request: an agent can ask another live agent (in another project, in any CLI) a question or
give it a task, and get the answer back (D102, refined by D122); and every CLI's MCP servers in one
place on the sidebar (D123). Builds on the agent bus (M5, docs/AGENT-BUS.md).

- [x] **T107.1 Targets across projects** · S
  - AC: D122: `<project>/<agent>`, `<project>/<name>`, a pane's name, an agent name or `%N`; an
    ambiguous target fails and lists the matches; `imux panes` shows each pane's address. Unit
    tests.
  - Status: done (`bus.Resolve`, `bus.Address`, `imux panes`' ADDRESS). `TestResolveAcrossProjects`.
- [x] **T107.2 `imux ask` and `imux task`** · M · deps: T107.1
  - AC: D122: delivery after the target is idle, tagged; the reply from the target's session file
    after the request, once it is idle again; a wait for permission said; `task` adds `git diff
    --stat`; `--json` and `--timeout`; across projects the Deliver / Refuse menu, `[bus]
    cross_project` (`ask`, `allow`, `off`); a task chain deeper than two refused. Unit tests with
    fake session files; e2e with the fake agents.
  - Status: done (`internal/bus/ask.go`, `imux ask`, `imux task`, `[bus] cross_project`).
    `TestAskGuards`, `TestAnswerAfter`; e2e `TestAsk` (an answer and a task's JSON from a fake
    agent's session) and `TestAskAcrossProjects` (parked until Deliver; refused when off). The
    fake agents answer typed lines in their sessions when `<agent>.converse` exists.
- [x] **T107.3 `imux mcp serve`: i-mux's MCP server** · M · deps: T107.2
  - AC: D122: MCP over stdio (initialize, tools/list, tools/call, ping); `list_agents`,
    `ask_agent`, `delegate_task`, `get_reply`, a wait of at most 50 s then an id; the caller from
    `TMUX_PANE`. Unit tests of the protocol; e2e: a request through the server reaches a fake
    agent and its reply comes back.
  - Status: done (`internal/mcpserver`, `imux mcp serve`). `TestServer` (versions, the four
    tools, a pending question then `get_reply`, a task's diff stat, errors) under -race; e2e
    `TestMCPServeAsk` asks a fake agent through the server.
- [x] **T107.4 Every CLI's MCP servers: read and write** · M
  - AC: D123: each CLI's files read (user and project levels, home overrides); add, copy and
    remove through each CLI's own command (OpenCode's remove by i-mux, plain JSON, backup); what a
    CLI cannot hold said; `imux mcp ls|add|copy|rm|self`. Unit tests with fake homes and the test
    binary as each fake CLI (the exact arguments); never the real homes.
  - Status: done (`internal/mcpconf`, `imux mcp ls|self|copy|rm|add`). `TestList`, `TestTable`,
    `TestAdd` (each CLI's exact command), `TestRemove` (OpenCode's backup, JSONC refused),
    `TestHomes`; e2e `TestMCPSelf` with the fakes logging their `mcp` commands. Each CLI's file
    and command were checked by running the installed CLIs in an empty home. `opencode mcp add`
    is used (it exits 0); only `opencode mcp list` starts its service.
- [x] **T107.5 The MCP view** · M · deps: T107.3, T107.4
  - AC: D123: the rail's MCP (plug, 🔌), the table, i-mux agents first, a row's menu (copy to one
    or all, remove), + Add; English and Turkish; the rail still fits (labels only when every item
    fits). Tests of the view and the rail.
  - Status: done (`sidebar/mcpview.go`, the rail's 🔌 / codicon plug, `imux mcp menu` and
    `imux mcp dialog`; the menu's actions report as a message and redraw the sidebars).
    `TestMCPView`; the rail tests now count eight views.
- [x] **T107.6 Docs** · XS · deps: T107.2–T107.5
  - AC: docs/AGENT-BUS.md, the user guide, the README and the CHANGELOG describe asking, tasks,
    the MCP server and the MCP view.
  - Status: done (AGENT-BUS.md "Asking and tasks", the guide's "Agents ask each other" and the
    🔌 row, both READMEs' features, CHANGELOG).

## M106: A new agent with an environment (added 2026-11-24)

User request: an agent opened from Agents' **+** should be able to start with an environment,
instead of being opened and then given one from the Env view (which restarts it) (D101).

- [x] **T106.1 The menus list the environments** · S
  - AC: D101: the place, split and New tab menus end with `🔑 With <name>…` (`1`–`9`) for each
    environment, nothing when there are none; `__menu --place|--split|--tab|--new --env <name>`
    opens a menu for it: the title names it, every choice passes `--env` on (the worktree
    prompt's template too), `🔑 Without <name>…` (`0`) goes back; the New agent menu lists none
    and, with `--env`, drops Web page…; the Env view's menu has New agent with it… (`n`); a
    missing name says so; i18n (en, tr); unit tests (items, keys, titles, commands).
  - Status: done. `envItems`, `withEnv` and `envTitle` in `workspace/sidebar.go`, `__menu
    --env`; `TestMenusOfferEnvironments`, `TestEnvRowMenu`.
- [x] **T106.2 Splits, tabs and worktrees start with one** · S · deps: T106.1
  - AC: D101: `imux split|tab <agent|shell> --env <name>` and `imux worktree new … --env
    <name>`: an agent's `Launch.Env` (`@imux_env` in the exec that makes the pane), a terminal's
    shell through `imux __exec` (`shellCmd`) with `@imux_env`, the "No agents" pane's option set
    before it fills; a name with no file stops before anything starts, a bad name is a usage
    error; unit tests (the engine commands, no value on them).
  - Status: done. `newShell` and `shellSpec` (a terminal), `StartEnv`, and `SwitchReq.Env` so
    `split --from-session --env` continues a conversation with it too; `TestNewPanesWithEnv`,
    `TestFillEmptyWithEnv`, `TestEnvFlag`.
- [x] **T106.3 End to end and docs** · S · deps: T106.2
  - AC: e2e: Agents' **+** → Claude → 🔑 With glm… → Right starts Claude once, with the
    variable, `@imux_env` and the border; a terminal split with `--env` has it (`echo`); no
    value on a tmux command line. GUIDE, README and README.tr, CHANGELOG.
  - Status: done. `TestNewAgentWithEnv` (it fails on 0.71.5's binary, which has no 🔑 With
    glm…). `make ci` passed here on Linux; macOS and Windows are checked by CI only.
- [x] **T106.4 A new project's options on its own pane** · XS · deps: T106.2
  - Found in review (the i-mux-core session): `new-session -d` does not make the new pane the
    current one, so `imux worktree new` (since D72), `imux open` or a restore typed in a pane
    set the new agent's pane options, and now `@imux_env`, on the active pane of that window.
  - AC: D101: `launchNew` and `restoreEmpty` give a new session's options its pane
    (`=<session>:`); splits and windows made without `-d` keep the current pane. Unit tests (the
    batch names the session's pane); e2e: `imux worktree new --env` run with a shell pane's
    `TMUX_PANE` leaves that window's panes alone and sets them on the new project's pane.
  - Status: done. `sessionTarget`; `TestStartBatchesOptions` and `TestRestoreWithoutAgents`
    name the target; `TestWorktreeEnvFromAPane` fails before it (the Claude pane beside the
    shell got `@imux_env glm`).

## M105: Signed releases on Windows and macOS (added 2026-11-23)

User report: a company Windows machine would not install i-mux, an unsigned program (D100).

- [x] **T105.1 Windows: Authenticode signing in the release** · M
  - AC: D100: `scripts/sign-windows.sh FILE...` signs `.exe` files with jsign 7.6 (fetched once,
    checked against its SHA-256) from `IMUX_SIGN_*`, timestamped unless `IMUX_SIGN_TSA=none`, and
    does nothing without `IMUX_SIGN_STORETYPE`; GoReleaser's build hooks, `build-installer.sh`
    (binaries and `setup.exe`) and NSIS's `!uninstfinalize` call it; the release workflow passes
    the repository's variables and secret. CI's snapshot signs with a self-signed certificate
    made on the spot, and its Windows job checks that `setup.exe`, `imux.exe`, `imux-core.exe`
    and `uninstall.exe` carry it. shellcheck clean.
  - Status: done; jsign itself runs only in CI (not on the owner's machine), where the
    snapshot's self-signed run checks the whole path. The uninstaller is signed with `--any`:
    NSIS hands `!uninstfinalize` a temporary file.
- [x] **T105.2 macOS: signing and notarization in the release** · S
  - AC: D100: `.goreleaser.yaml`'s `notarize.macos` signs both darwin binaries with
    `MACOS_SIGN_P12` and notarizes them with the App Store Connect key, only when
    `MACOS_SIGN_P12` is set; `goreleaser check` passes; a local snapshot with a self-signed
    certificate signs them (`codesign -dv` shows it).
  - Status: done, but a self-signed certificate cannot test it: quill wants Apple's chain
    ("unable to find remaining chain certificates"). Checked here: `goreleaser check`, and a
    snapshot with `MACOS_SIGN_P12` empty skips the step (GitHub sets an unset secret as an
    empty variable, so `enabled` tests for a non-empty value, not `isEnvSet`). The first
    signed release (T105.3) is its test.
- [ ] **T105.3 (USER) Certificates and secrets** · S · deps: T105.1, T105.2
  - AC: the owner gets a Windows code-signing certificate or service (SignPath Foundation,
    Certum, Azure Trusted Signing …) and an Apple Developer ID, and sets the variables and
    secrets `docs/SIGNING.md` lists; the next release is signed (`Get-AuthenticodeSignature`
    shows Valid, `spctl -a -vv -t install` accepts the macOS binaries).

## M104: Updates, simpler (added 2026-11-23)

User request: the i-mux row should always have its letter, and i-mux-core needs no row of its
own (D99).

- [x] **T104.1 i-mux always has its letter; no i-mux-core row** · XS
  - AC: D99: `versions.Collect` lists i-mux, then the agents; the i-mux row's `u` runs `imux
    update` in every case, its note unchanged; the engine row, its `t` and its messages are
    gone. Unit and e2e tests updated.
  - Status: done. `engineRow`, `Row.Tmux` and four messages removed (en, tr).

## M103: Updates sees a release out today (added 2026-11-23)

User report: Settings → Updates shows no letter on the i-mux row while a newer i-mux is out
(D98).

- [x] **T103.1 Updates asks GitHub when it opens** · XS
  - AC: D98: `imux versions` (and its popup) asks `update.Latest` with `update_check` on and
    remembers the answer; the i-mux row drops its letter only when that live answer says it is
    the newest; without an answer it keeps the letter. Unit tests of the row with and without a
    live answer, and of the environment with the check off and failing (no network in tests).
  - Status: done. `liveLatest` in `commands_versions.go` (`latestRelease` replaced in
    `TestLiveLatest`), `versions.Env.Live`.

## M102: Windows: adding a machine (added 2026-11-23)

User report (Windows 11, a WSL machine at `user@172.x.x.x`): a machine cannot be added; every
`ssh` i-mux starts fails with `getsockname failed: Not a socket`, because Windows' OpenSSH has
no `ControlMaster` (D97).

- [x] **T102.1 Machines on Windows without a master connection** · S
  - AC: D97: on Windows `machine.Options` has no `ControlMaster`, `ControlPath` or
    `ControlPersist`, and Reconnect and Remove run no `ssh -O exit` (`ssh_share_windows.go`;
    macOS and Linux keep them, their tests unchanged); when `imux machine add` or `reconnect`
    signs in but the background check answers `auth`, the message says the machine needs SSH
    key sign-in on Windows (en, tr). Tests: a Windows test that the options hold none of the
    master's and every other one; the POSIX test keeps the master's options; checked by hand
    from Windows 11 against a WSL machine.

## M101: The theme on Copilot's pane, confirmations that stay (added 2026-11-23)

User report: Copilot's pane stays black under a theme, and closing an agent shows a popup that
vanishes when clicked (D96).

- [x] **T101.1 Programs cannot paint over the theme** · S
  - AC: D96: with a theme on its own colors, `ThemeOptions` ends with `set-option -gq
    allow-default-colours off` on i-mux-core (unset quietly with the i-mux and terminal themes;
    nothing on tmux); the generated config writes it; the pin moves to the i-mux-core with E19.
    Unit tests of the commands and their order.
- [x] **T101.2 A confirmation from a menu stays open** · XS
  - AC: D96: the i-mux-core pin with C12.1; checked by hand here: Close agent… from an agent's
    menu, by mouse, opens the confirmation and its Yes closes the agent.
  - Status: done. Pin at i-mux-core dc10d81 (its E19, C12.1, C12.2). Checked here with a pty
    client on a private engine server: a menu opened from a menu item by mouse stays open
    (released at once or 0.6 s later) and its item runs; on the earlier engine and on tmux 3.8
    it closed unchosen. Not yet seen in the user's own window: the running server keeps its
    engine until i-mux restarts.

## M100: Versions that stay in step (added 2026-11-23)

User report: 0.71.x is out, yet the i-mux installed on the WSL machine was a 0.65.0 development
build from a checkout 76 commits behind, and it said it was the latest (D95).

- [x] **T100.1 A development build is offered newer releases** · XS
  - AC: D95: `update.Newer(latest, cur)` reads `cur` in `git describe` form (`vX.Y.Z-N-gHASH`,
    `-dirty`) as `X.Y.Z` plus commits: a release above `X.Y.Z` is newer, the same or older is
    not; `dev` and other forms stay never older; `latest` must be a release. Unit tests.
- [x] **T100.2 No install or release from a stale checkout** · XS
  - AC: D95: `make install-local` fetches the upstream (offline: says so, goes on) and stops
    when HEAD is behind it unless `STALE_OK=1`; the `commit-and-release` and
    `check-before-push` skills fetch first and check HEAD contains `origin/main` and the new
    tag is above every tag on origin. Checked here with a checkout behind its upstream.
  - Status: done. `scripts/fresh-check.sh` checked in a clone 3 commits behind (stops), up to
    date, offline (uses the last fetch), `STALE_OK=1` and a branch without upstream; it runs
    first in `make ci` too.

## M99: The Nerd Font in every install, icons as the terminal draws them (added 2026-11-22)

User report: a fresh install on a company Windows machine showed `?` for every icon (D94).

- [x] **T99.1 The font ships with i-mux** · M
  - AC: D94: `scripts/fetch-font.sh DIR` puts the four styles and `OFL.txt` in `DIR/fonts`,
    from the Nerd Fonts archive checked against its SHA-256; the release workflow runs it; the
    archives carry `fonts/`, `setup.exe` installs it beside imux, `install.ps1` and `install.sh`
    copy it (`<install dir>\fonts`, `<prefix>/../share/imux/fonts`), Homebrew's formula
    installs it under `share/imux/fonts`, and the Windows `imux update` copies it. `imux font
    install` uses those files (each checked against its own SHA-256) before any download.
    Tests: the bundled files found and checked (a wrong one refused, then the download), the
    archive layout, the scripts' copies.
  - Status: done. Checked here: a GoReleaser snapshot's Windows zip holds `fonts/` (the four
    styles, 2.6 MB each, and `OFL.txt`); `install.sh` from a local fake release copied them to
    `~/.local/share/imux/fonts`, and `imux font install --yes` installed them from there with
    the download pointed at nothing. The NSIS installer and `install.ps1` are checked by CI's
    `windows-installer` job and the release smoke tests.
- [x] **T99.2 Every Windows Terminal profile, and icons as drawn** · M
  - AC: D94: `jsonc` reads and writes array elements (`#N` in a path); `imux font install`
    sets Windows Terminal's defaults and each profile with a non-Nerd `font.face` or
    `fontFace` (a `profiles` object or list), keeping the backup as before; `Ready` needs
    them all. `imux` attaching in Windows Terminal passes `WindowsTerminal:<WT_PROFILE_ID>`;
    with `icons = "auto"` the sidebars take the editor's icons only when that profile's font
    (its own, the defaults', else Cascadia Mono) is a Nerd Font and one is installed in the
    user's or the system's fonts; `imux font install` sets `icons = "nerd"` only on Linux.
    Tests: profiles object and list, legacy `fontFace`, the profile in use, no font
    installed.
  - Status: done. `termfont.WTFontSettings` and `WTFace` read the settings, `Terminal.Nerd`
    and `Use` (with `Profiles`) check and set them; tested with fakes here, not yet on a real
    Windows Terminal.
- [x] **T99.3 Every new version checks the font** · S
  - AC: D94: the first interactive start of each version sets the font up when it is not
    ready (`font.auto` holds `done <time> <version>`; a stamp without the version counts as
    older; a failure waits a day as before); unit tests of the rule.
  - Status: done. Every start was considered first and dropped: it would set back, at each
    start, a terminal font the user chose after i-mux set it.

## M98: A simpler Settings, and every system in mind (added 2026-11-22)

User request: Settings is confusing and its texts too long; and a skill so that a change is
thought through for macOS, Linux and Windows alike, not for one of them.

- [x] **T98.1 Settings in three groups, with short rows** · S
  - AC: D93: the menu's rows, headings, aligned values and keys as D93 lists them, in English
    and Turkish; the Theme menu starts with the light/dark switch, the Icons menu ends with the
    Nerd Font install, the Notifications menu has On, Silent and Off (`notifications` sets
    `notify.enabled` and `notify.sound`), the Editor menu's rows are short and hold the Copilot
    sign-in while Neovim + Copilot is chosen; Updates opens the Versions popup. README,
    README.tr and the user guide name the rows as they now read. Unit tests: the menu's rows,
    each submenu, the `notifications` setting.
  - Status: done. Sixteen rows of sentences became nine short rows under three headings; the
    strings for the removed rows are gone from both catalogs.
- [x] **T98.3 Updates: no letter for a row with nothing to run** · XS
  - AC: in the Versions popup (Settings → Updates) a row with no command (i-mux when it is the
    newest, i-mux-core, which comes with i-mux) shows no letter; typing one says why there is
    nothing to do (up to date; updated with i-mux), and a letter no row has says so. Unit tests
    of the rows and the messages.
- [x] **T98.2 A skill for every system** · XS
  - AC: `.agents/skills/every-system/SKILL.md` (linked from `.claude/skills/`) says what to
    check on macOS, Linux (WSL included) and native Windows before and while making any change:
    the questions to ask, the usual differences (paths, shells and argv, process starts,
    signals, consoles and ConPTY, terminals and fonts, clipboard, notifications, file systems),
    where platform code goes (build tags behind small interfaces, D85), and which tests and CI
    jobs show each system; AGENTS.md points to it.

## M97: Engine queries without a process (added 2026-11-22)

User report: on a Windows machine with endpoint security every process start costs about
270 ms, so a click or `imux ls` took about a second (D92).

- [x] **T97.1 Engine queries inside imux** · S
  - AC: D92: `tmux.Client.Run` runs its commands through `tmux.EngineCommand`
    (i-mux-core's `engine.Command`, pinned at its C11.1) when the engine is an existing
    `imux-core` file, the line starts no server and asks no `-V`, and `IMUX_ENGINE_INPROC` is
    not `0`; anything else, and a line the engine leaves to the binary, runs the binary as
    before. `cmd/imux` sets `tmux.EngineCommand`; test binaries do not. Unit tests: which
    lines run in the process and which run the binary, the exit code and stderr reaching
    `Error` as from the binary; the e2e suite runs on it, the imux under test carrying the
    engine.
  - Status: done. `tmux.EngineRunner` is `New`'s runner (the legacy tmux client keeps
    `ExecRunner`); a non-zero code is an `ExitCodeError`. i-mux-core is pinned at e07d98c
    (its C11.1). On macOS `imux ls` against a running server went from 48.5 ms to 13.8 ms
    (20 runs each, `IMUX_ENGINE_INPROC=0` against the default); on Windows each query saved is
    a whole `imux-core.exe` start.

## M96: Tabs like an editor's (added 2026-11-22)

User request: the tab bar does not look like VS Code's; the open tab should be on the panel's
colour.

- [x] **T96.1 The open tab on the panes' colour** · S
  - AC (D91): the tab bar's strip is `tabs_bg`, a shade darker than the panes (`panel_bg`
    darkened until the two can be told apart; 256-color 234 with the i-mux theme); the open tab
    is on `tab_bg`, the panes' own colour (`panel_bg`, the terminal's with the i-mux theme), its
    name bold `text`; the other tabs `subtext0` on the strip; the blank over the sidebar on the
    panes' colour; `terminal` keeps the bar on the terminal's colour and the open tab on
    `surface0`; the first tab at the pane's edge, the tabs' widths unchanged; unit tests for the colours of every built-in
    theme (the strip apart from the panel, the open tab on the panel) and the golden configs.

## M95: Agents in their project's colour (added 2026-11-22)

User request: in the left panel it is hard to tell which project an agent belongs to; the
projects' avatar colours should show in AGENTS too.

- [x] **T95.1 Project colour in AGENTS** · XS
  - AC: §"Agents": a project's group row shows its letter avatar (the same colour as in PROJECTS),
    its name stays muted; every agent row under it starts with `▎` in that colour, with no change
    to the row's width; agents elsewhere (machines) keep their plain row.
  - AC: §"Projects": a project's colour is the one its name hashes to, or, when a project above it
    has that one, the next free one, so open projects never share a colour while there are
    colours enough, and a project keeps its colour; a worktree has its repository's; a theme whose
    accent is one of its colours lists it once.
  - AC: unit tests: the avatar and the bar match, in classic and in a theme; names whose hashes
    collide get different colours; the first project's colour does not move; worktrees.

## M94: Windows: the font, menus under the mouse, themes and switching speed (added 2026-11-22)

User report (Windows 11, i-mux in a classic console window): the Nerd Font does not work, a
popup closes when the mouse moves over it, changing the theme recolours only the side panels,
and switching panes takes at least a second (D89).

- [x] **T94.1 The Nerd Font in the console window** · M
  - AC: on native Windows `imux font` lists "Windows Console" with the font of `HKCU\Console`
    (the defaults and every key with a font of its own); `imux font install` sets them all,
    keeping the old values once in `~/.imux/console-font.imux-backup.reg` (UTF-16, as regedit
    writes it; it puts them back); `imux` started in a console window sets `@imux_terminal` to
    `conhost:<font>` (`GetCurrentConsoleFontEx`) and, when the registry's font is a Nerd Font
    and the window's is not, switches the window to it; a pseudo console (Windows Terminal,
    VS Code, a pane) is not taken for a console window; the font unpacks with Windows' own
    `tar.exe`. Tests: the console among the terminals with a fake setting; the registry in a
    private key of the test's own (never the user's `HKCU\Console`); `termfont` with
    `conhost:` names.
- [x] **T94.2 Menus stay open under a moving mouse** · S
  - AC: i-mux-core C8.10: an SGR motion ending in `m` (the console's report of the mouse moving
    with no button) is a motion, not a release, so a `-M -O` menu neither closes nor chooses;
    parser test and e2e scenario, failing before the fix; i-mux's pin moves to it.
- [x] **T94.3 A theme recolours the agents' panes** · S
  - AC: i-mux-core C8.10: `window-style`, `window-active-style` and `pane-colours` colour a
    pane's cells in the default colours and its palette, in panes already running, as in tmux;
    render test and e2e scenario, failing before the fix; i-mux's pin moves to it.
- [x] **T94.4 One process per pane switch on Windows** · S
  - AC: on Windows the sidebars' hooks are `pane-focus-in`, `after-split-window`,
    `after-kill-pane` and `pane-exited` (`internal/tmux`'s `hooks_windows.go`; macOS and Linux
    keep `window-pane-changed`, and the goldens stay the same everywhere); the web view adds its
    MIME types when it first serves a file, not at every imux start; i-mux-core reuses a pane's
    program name for 250 ms on Windows (a process snapshot per frame stalled its loop); a
    Windows test checks the hooks, one the engine's reuse.
- [x] **T94.5 The Nerd Font comes with the install** · S · deps: T94.1
  - AC: D90: `install.sh` and `install.ps1` install the font with no question (`--no-font` /
    `-NoFont` / `IMUX_NO_FONT=1` skip it; a font in place is left alone); `setup.exe` runs
    `imux font install --yes` unless `/NOFONT`; the first interactive `imux` does it once when
    none of them did (not over SSH, with `icons = "emoji"` or `IMUX_NO_FONT=1`), recorded in
    `~/.imux/font.auto`, a failure tried again a day later and never stopping the start;
    `testutil.Isolate` sets `IMUX_NO_FONT=1`. Tests: the install script runs the font step
    without `--yes`; the first start's rules (unit); the installers' texts.

## M93: A product README (added 2026-11-21)

User request: a short, professional README with Nerd Font icons, ready for a product launch.

- [x] **T93.1 Product README and user guide** · S
  - AC: README.md and README.tr.md are short and scannable: tagline, badges, why i-mux, the
    supported agents, a feature grid, installation per OS (macOS/Linux/WSL, Windows installer
    and PowerShell, from source), the Nerd Font, quick start, key bindings, configuration,
    privacy, uninstall and the docs. Icons are Nerd Font glyphs (Codicons, Font Awesome,
    Material Design) drawn as SVG in `docs/images/icons/`, since GitHub cannot show the font.
    The detailed usage moves, unchanged, to `docs/GUIDE.md`.
  - AC: the screenshots show today's UI with the Nerd Font icons: `scripts/screenshots/shoot.sh`
    runs on i-mux-core at 150x34 with `icons = "nerd"`, and `ansi2svg.py` embeds the Nerd Font in
    each SVG, subset to the characters on screen (`SHOT_FONT`, fontTools), so GitHub shows it.

## M92: i-mux-core only; tmux is gone (added 2026-11-21)

The owner's decision (D87): i-mux runs on i-mux-core on every system, whether tmux is installed or
not; tmux is no longer an engine.

- [x] **T92.1 One engine** · M
  - AC: the engine is always `imux-core` (beside imux, else on `PATH`; `IMUX_TMUX_BIN` still
    wins); `[engine] backend = "tmux"` is ignored with a warning; no engine row in Settings and
    no `imux engine`; doctor and Versions check the engine, not tmux; install.sh and the
    Homebrew formula neither need nor install tmux; CI's e2e runs on i-mux-core only and the
    pinned tmux build is gone; README says so and how to close a tmux server left from before;
    unit and e2e tests pass.
- [x] **T92.2 No tmux compatibility left** · M · deps: T92.1
  - AC: the branches for tmux older than 3.8 (3.2's tab bar ranges, menus without the mouse
    before 3.5, the agent bar before 3.4, the light/dark hooks before 3.6, …) and their golden
    configs are gone; the engine's version is still checked against i-mux's minimum; unit and
    e2e tests pass.
- [x] **T92.3 Updating moves the projects from tmux** · S · deps: T92.1
  - AC: `imux`, started outside tmux, finds the server an earlier i-mux left running on tmux
    (tmux on `PATH`, socket `imux`), records its open projects as interrupted snapshots, closes
    that server and says how many projects moved; Restore last session then reopens them on
    i-mux-core. Nothing happens without tmux or without that server, and nothing from inside
    one of its panes; tmux itself and other servers are never touched; a unit test with a fake
    tmux covers it.
- [x] **T92.4 No tmux left in the docs and messages** · S · deps: T92.1
  - AC: without imux-core the error says to install i-mux again (not tmux), with a unit test;
    the README installs natively on Windows (setup.exe, `install.ps1`) and `go install` builds
    imux-core too; TROUBLESHOOTING drops the tmux-only fixes and explains the move from tmux;
    tests that ran on real tmux are named for the engine and no test leans on tmux's `PATH`.
- [x] **T92.5 imux carries the engine** · S · deps: T92.1
  - AC (D88): `go install …/cmd/imux@latest` alone gives a working i-mux on macOS, Linux and
    Windows; an imux binary named `imux-core` runs as the engine; with no imux-core beside imux
    nor on `PATH`, i-mux makes `~/.imux/engine/imux-core` from itself (a hard link, else a copy)
    and remakes it when imux was replaced; test binaries never do; the README's from-source
    install is the one `go install`; unit tests cover the lookup, the link, the copy and the
    remake with synthetic files; the stripped imux stays under the 15 MB gate.

## M91: CI-green: the watcher's pid and menus after a gesture (added 2026-11-20)

CI has been red on `e2e` since M72: the pane-swap race (fixed with the swap bindings made
synchronous) and, remaining, three failures: a timing bug of i-mux's watcher that the slower
runner exposes on either engine (T91.1), a tmux 3.6 bug that Ubuntu 26.04's runner brought in
(T91.2), and a test that raced tmux's own query timeout on macOS (T91.3).

- [x] **T91.1 The watcher writes its pid without an empty window** · S
  - AC: `internal/watch`: the pid file is space-padded over, never truncated first, so
    `__watch status` cannot read a wiped file and report `pid 0` while the new watcher holds the
    lock (seen on the runner: `status "watcher running (pid 0)"`); a unit test covers the
    overwrite; `TestSidebarRevivesWatcher` waits for the status, not only for the process.
- [x] **T91.2 The tmux 3.6 menu bug is recorded and fenced off** · S
  - AC: `TestSidebarDoubleClick` skips on tmux 3.6 with a pointer to docs/TROUBLESHOOTING.md
    ("Menus close by themselves"), which records the bug and the way out (verified with a
    plain-session probe: no i-mux command, key or mouse involved — 9.3); CI's `e2e` job
    installs a pinned tmux (3.8, built from the release tarball, checksum-checked, cached)
    instead of the runner's, so the suite no longer depends on the distribution's tmux (3.6 on
    Ubuntu 26.04 broke it); the test passes on 3.5a, 3.8 and i-mux-core.
- [x] **T91.3 The theme test waits out tmux's terminal query** · XS
  - AC: `TestThemeTerminalBackground` gives the attach step (`Enfcs`: focus events on and the
    theme's background) more than tmux's 5 s terminal-query timeout: the harness's terminal
    answers no DA query, so tmux writes `Enfcs` only when that timer fires (`TTY_QUERY_TIMEOUT`,
    tty.c; measured 5.01 s after attach on tmux 3.8), while the step waited 5 s from the first
    screen (~0.18 s after attach), a 0.16 s margin that macOS runners lost 4 times in 12 runs. A
    real terminal answers at once; nothing changes for users.

## M90: Native Windows on i-mux-core (added 2026-11-19)

User request: finish the remaining plan — i-mux on Windows (D85). The tasks mirror Phase 9
(C9.1–C9.10) of i-mux-core's plan; the engine's own Windows work is done (its Phase 8), and its
e2e suite passes on Windows 11 (its Windows Terminal check, C8.9, waits for the owner; this
milestone starts before it at the owner's word). All through this, `make ci` keeps passing with
tmux on macOS and Linux, exactly as before.

- [x] **T90.1 Docs** · XS
  - AC: D85 supersedes D60's rule; this milestone; AGENTS.md's rule replaced (Windows code in
    build-tagged files behind small interfaces, Windows CI required, tmux still the default on
    macOS and Linux); CONTRIBUTING's dependency rule and the check-before-push skill follow.
- [x] **T90.2 i-mux builds for Windows** · L
  - AC: `GOOS=windows go build ./...` and `go vet` are clean; lint runs for `GOOS=windows` in
    CI and in `make ci`; every POSIX-only use is behind a small interface in build-tagged files
    (`syscall.Exec`, `Setsid`, `SIGTERM`/`SIGHUP`/`SIGWINCH`, `flock` → `LockFileEx`, Unix file
    modes, `/dev/null`, symlink assumptions, `$HOME` → `USERPROFILE`); the engine is `core` on
    Windows (whatever `backend` says, no engine row in Settings; D85); all existing tests pass
    on macOS and Linux unchanged.
  - Status: `internal/sysx` (D85) holds every call that differs, and the sidebar's terminal on
    Windows is the console through it (`term_windows.go`); `paths.UserHome` and the agents'
    stores read `%USERPROFILE%` there, and `testutil.Isolate` sets it. `make lint-all` and CI's
    `lint-windows` job lint and vet the Windows build (the e2e tests join with T90.9). The
    `sysx` tests pass on Windows 11 as well (run through WSL), and `imux.exe` starts there.
    `/dev/null` remains only in the command lines T90.3 replaces. Symlinks (a skill's link for
    Claude) need Windows' Developer Mode; without it the link is not made, as when its place is
    taken.
- [x] **T90.3 Command strings without a POSIX shell** · M · deps: T90.2
  - AC: `UICommand`, `Silent`, `ShQuote`, `ShJoin`, the `run-shell` strings in the generated
    config, the popups' commands and every `sh -c` use follow E14 (D85, §9.2a): on Windows the
    argv form of `run-shell`/`if-shell` (i-mux-core's X1; the quiet form for
    `… >/dev/null 2>&1 || true`) and popups'/panes' programs as separate arguments, with no
    `rm -f`, pipe or other shell utility (the handoff preview pages itself); on macOS and Linux
    byte-identical to before (golden tests); `TMUX` and `TMUX_PANE` parsed in their Windows
    form; the shell an agent exits to is the engine's choice there; `make e2e-core-argv` runs the
    e2e suite on i-mux-core with the Windows forms (`IMUX_ARGV_FORM=1`). The `sh -c` uses that
    run what an agent or the user set up go with the tasks for them: Claude's status line and
    the install and fix commands (T90.5), the clipboard and the browser (T90.6), the update
    (T90.7).
  - Status: `tmux.ArgvForm` (from `sysx.POSIXShell`, or `IMUX_ARGV_FORM=1`) picks the form.
    `UICommand` gives the quiet argv form, splitting its sh words as sh would; `ShellLine`,
    `Program` and `QuoteProgram` give the plain argv form and programs as separate words, and
    every popup goes through them (`popmenu.Popup` takes an argv). The handoff preview pages
    itself (`--pager`), a menu's answer file is pruned, the watcher's reap nudge is left out,
    the shell an agent exits to is the engine's (`sysx.ShellArgv`), and `TMUX` is read from the
    right. On Linux the sh form is unchanged (its goldens and the menu tests pass as before);
    `tmux-3.8-argv.conf.golden` holds the argv form, and `make e2e-core-argv` passes in full on
    i-mux-core, where the same run on tmux fails, as it must. On Windows 11 the `sysx` tests
    and `internal/tmux`'s goldens pass; its tests of file modes, engine resolution and a real
    tmux wait for T90.9.
- [x] **T90.4 Paths and agents' homes** · S · deps: T90.2
  - AC: `~/.imux` under `%USERPROFILE%`; each agent's config and session paths on Windows
    (Claude Code, Codex, Copilot, Antigravity, OpenCode), each verified from that agent's own
    documentation and recorded in ARCHITECTURE.md (§7.8); path separators (and case) in
    session names, git paths and the sidebar; unit tests with synthetic Windows-style homes,
    reading no real files.
  - Status: every agent keeps its home under `%USERPROFILE%` with the same overrides (§7.8, from
    each agent's docs or source), so `sysx.HomeEnv` (T90.2) was all their resolution needed.
    A file name can no longer leave its folder through `..\` or name a drive (`fileops`: before
    this, on Windows `..\out` was made outside it); the folder picker takes `C:\…`, `~\…` and a
    trailing `\`; the `~` shortening, pane titles that are paths, a run's paths and the search's
    title use the system's separator; `search.Files` lists with `/` without git as with it; and a
    session's name comes from its folder lower-cased on Windows (`sysx.PathKey`). The new
    Windows tests pass on Windows 11 (through WSL), the `..\` one failing before the fix.
- [x] **T90.5 Agents on Windows** · M · deps: T90.3, T90.4
  - AC: detection, installation, starting, resuming and hooking each agent works: npm's `.cmd`
    and `.ps1` shims and `.exe` files are found; install commands for Windows; hook installation
    into each agent's settings with Windows paths and commands; resume commands; an environment
    (D84) applied to PowerShell or cmd.exe at its prompt (a `.ps1` or `.cmd` apply file; until
    then such a pane is left alone, with a message); unit tests; their e2e on Windows comes with
    T90.9's suite, whose fake agents are ported to Go.
  - Status: each agent installs with its maker's Windows command (run by Windows PowerShell,
    `sysx.InstallShell`) and is found on `PATH`, then in that command's folder or npm's, with
    `PATHEXT`; an npm shim runs as what it runs (`sysx.Command`: node and the package's script,
    or its `.exe`), when an agent starts, is probed, lists its models, runs as a job or updates;
    WinGet's Codex updates with `winget upgrade`; a missing winget says how to get it. Claude's
    hooks use its exec form and its status line imux's path with `/` (8.3 when it has a space),
    and the user's own status line runs in Git Bash or PowerShell (`sysx.UserShell`). The
    versions panel shows the engine in tmux's row, with no package manager. An environment
    (D84) reaches PowerShell through a script block read from a `.ps1` apply file and cmd.exe
    through `call` of a `.cmd` one: only the path is typed, the file deletes itself, cmd.exe
    echoes none of its lines (each starts with `@`), and `Reserved` matches Windows' names
    whatever their case, with its folders and shell kept. Windows tests (`sysx`, `agent`,
    `agenthook`, `envfile`, which runs the apply files in Windows PowerShell and cmd.exe) pass on
    Windows 11 build 26200; Linux's behaviour is unchanged.
- [x] **T90.6 Windows integrations** · L · deps: T90.2
  - AC: §7.10; opening URLs and files (`ShellExecute`); clipboard text and image paste (Win32
    clipboard); notifications (a Windows toast); the Nerd Font install as a per-user font with
    the Windows Terminal profile set to it, with the user's consent; the editor launch; git
    (Git for Windows required, `imux doctor` checks); unit tests with fakes and Windows CI e2e
    where the OS allows.
  - Status: native Windows takes the paths i-mux already had under WSL, with Windows' own
    folders and no `wslpath`: the clipboard through PowerShell, Explorer for pages, files and
    Reveal, the default browser's (or Edge's) app window found under `%ProgramFiles%` and
    `%LOCALAPPDATA%`, a window raised with `AppActivate`, the image paste through PowerShell with
    copied files' paths as they are, and the Nerd Font installed and registered for the user with
    Windows Terminal's and VS Code's settings read and set from `%LOCALAPPDATA%` and `%APPDATA%`.
    New for Windows: the Recycle Bin (.NET's `SendToRecycleBin`), a toast through WinRT, micro's
    `win64` and `win-arm64` zips (checksums as GitHub lists them; `fetch.Unzip`), VS Code's
    `code.cmd`, and doctor's git check (Git for Windows there). The test hooks run in PowerShell.
    Unit tests with fakes run everywhere; on Windows 11 build 26200 the toast's script builds its
    toast (not shown), micro's real zip installs and runs, and the new tests pass. Windows CI's
    e2e comes with T90.9.
- [x] **T90.7 Self-update on Windows** · M · deps: T90.2
  - AC: §9.3 "Updates", D85: GoReleaser ships `imux_<version>_windows_<arch>.zip` with `imux.exe`
    and `imux-core.exe`; Settings → Update (`imux update`) downloads and verifies both against
    `checksums.txt`; replacing a running executable renames the current one to `*.old`, writes the
    new one, deletes `*.old` on the next start; rollback if any step fails; a running engine
    server keeps the old binary until its sessions end (Settings says so); an update e2e on
    Windows CI with a local release fixture.
  - Status: GoReleaser builds `imux.exe` and `imux-core.exe` for `windows/amd64` and
    `windows/arm64` into `.zip` archives listed in `checksums.txt`. On Windows `update.Install`
    calls `update.InstallArchive` (on Unix it runs `install.sh` as before): it downloads
    `checksums.txt` and the release zip, checks the SHA-256 sum, unpacks it and calls
    `update.Replace`, which stages each binary to `<name>.new`, renames the existing executable
    to `<name>.old` and puts `<name>.new` in place, rolling back every binary already moved if
    any step fails; `setup()` runs `update.CleanOld()` on each start to remove `*.old` files
    no longer held open by a running process, and `BinVersion` honours the client's 5 s timeout
    so Windows Defender's first-run scan of a newly extracted `imux-core.exe` does not time out
    when `imux update` checks whether an engine server is running. `TestInstallArchiveAndRollback`
    and `TestSelfUpdateEndToEnd` (with a live running `imux.exe` and `imux-core.exe`, cleanup on
    the next start, the running-engine message, and rollback) pass on Linux and on Windows 11
    build 26200.
- [x] **T90.8 Installer** · L · deps: T90.7
  - AC: §7.11, D85: a per-user NSIS installer needing no admin, cross-built on Linux CI
    (`scripts/installer.nsi`, `scripts/build-installer.sh`): installs `imux.exe` and
    `imux-core.exe` to `%LOCALAPPDATA%\Programs\i-mux`, adds it to the user's `PATH`, adds a Start
    menu entry that opens i-mux in Windows Terminal (conhost as the fallback), and an uninstaller
    in Apps & features; `install.ps1` one-liner; a winget manifest
    (`packaging/winget/hamzayogurtcuoglu.i-mux.yaml`); CI builds it and a Windows job installs it
    silently, runs `imux doctor` and uninstalls cleanly.
  - Status: `scripts/installer.nsi` and `scripts/build-installer.sh` cross-build the per-user NSIS
    installers (`imux_<version>_windows_{amd64,arm64}_setup.exe`) on Linux with `makensis` and
    render `packaging/winget/hamzayogurtcuoglu.i-mux.yaml` with the release's version and SHA-256
    sums; `install.ps1` installs `imux-core.exe` and `imux.exe` from the release zip (or builds
    both with `-FromSource`), adds `%LOCALAPPDATA%\Programs\i-mux` to the user's `PATH` and offers
    the Nerd Font; `imux doctor` skips the Unix terminfo check on Windows (where i-mux-core embeds
    its own terminfo, E15); CHANGELOG explains the SmartScreen prompt until a code-signing
    certificate is configured. Checked on Windows 11 build 26200: the cross-built NSIS installer
    installs silently (`/S`), puts both binaries in `%LOCALAPPDATA%\Programs\i-mux`, adds the
    folder to `HKCU\Environment\Path`, creates the Start menu shortcut (`i-mux.lnk` → `wt.exe`),
    registers the Apps & features uninstaller, `imux doctor --ci` passes, and `uninstall.exe /S`
    removes the files, folder, shortcut, `PATH` entry and registry key cleanly; `TestInstallPS1Windows`
    passes on Windows 11 as well. CI's `release-snapshot` and `windows-installer` jobs run the
    same check.
- [x] **T90.9 Windows CI for i-mux** · S · deps: T90.5, T90.6
  - AC: a `windows` job runs the unit tests and the e2e suite on i-mux-core, with tests that
    cannot apply skipped and each skip listed; the fake agents ported to Go (with T90.5's
    agents: installs, shims, hooks); green and blocking; the Windows lint covers the e2e tests
    too; CONTRIBUTING says how to run them on Windows.
  - Plan (2026-11-20): on Windows the harness builds `e2e/fakeagents/fakeagent`, fake.sh ported
    to Go (the agent is the program's name: `fake-claude.exe`, …; a test's control script,
    `A.sh` or `FAKE_SCRIPT`, runs in Git for Windows' sh, as i-mux-core's suite does), and
    drives its clients through ConPTY (`golang.org/x/sys/windows`, no new module). fake.sh
    stays the fake on macOS and Linux; a unit test runs both on the same arguments and compares
    what they log, so the two cannot drift. Tests that cannot apply on Windows skip through one
    list, `e2e/skips_windows_test.go`, each with its reason. The `windows` job runs
    `go test ./...` and `make e2e-core`'s suite.
  - Status (2026-11-20): done. The `windows` job runs `go test ./...` and the e2e suite on
    i-mux-core: all unit tests pass (76 skip on Windows with `testutil.SkipOnWindows` and a
    reason: sh scripts as fakes, POSIX path fixtures, WSL); e2e, 80 pass and 35 are listed in
    `e2e/skips_windows_test.go` with reasons, 3 of them known issues (T90.11). Found on the way:
    the engine pin had no Windows server (031fbf5); three i-mux bugs, fixed in their own commits
    (a schedule's runs could not move, a `file:///C:/…` URL, removing a worktree its agents work
    in); the tests' homes now include `LOCALAPPDATA` and `APPDATA`, so no test touches the
    owner's Windows Terminal settings or engine sockets.
- [x] **T90.11 The Windows e2e known issues** · M · deps: T90.9
  - AC: the three tests T90.9 lists as known Windows issues pass on the `windows` job and leave
    the list: `TestPaneDiedFallsBackToShell` (the server is gone after the agent exits; on
    macOS and Linux the pane falls back to the shell), `TestDiffMarks` (the diff view does not
    show), `TestThemeTerminalBackground` (a theme change's OSC 11 does not reach the client
    through ConPTY). Each: the cause found, a fix or, if it cannot apply, a reason.
  - Status (2026-11-21): done. The shell after an agent was given to the engine as one word, its
    path, which is a shell command line to it: `C:\Program Files\Git\usr\bin\sh.exe` ran as a
    command, failed and closed the pane, and with it the session (fixed: a Windows shell always
    gets an argument, `-l`, `/a` or `-NoLogo`). The diff test respawned its pane with an sh line
    holding a Windows path and looked for "line 1 " with a space Windows' screen does not have
    (fixed in the test: argv, and the row's numbers). A theme change paints attached terminals by
    writing OSC 11 to their tty devices, which Windows clients do not have: they get the
    background when they attach (D77), so that test stays listed, with that reason.
- [ ] **T90.10 Windows check** · XS · deps: T90.9 · USER
  - AC: the owner installs from the installer, opens from the Start menu, installs an agent,
    checks the sidebar, tabs, popups, menus and mouse, image paste, notifications, updates from
    Settings and uninstalls; signs off or files issues.

## M89: Environments for a pane (added 2026-11-19)

User request: an Env view on the left with saved environment files; one can be saved there, and
applying one to the active terminal makes it take effect there: a running CLI restarts after a
short warning, a shell gets it at once. The first use is Claude Code on a Z.ai Coding Plan beside
the Claude subscription, but nothing is specific to a provider (D84).

- [x] **T89.1 Environment files** · S
  - AC: D84: `internal/envfile`: names, `~/.imux/env` (0700) and `<name>.env` (0600); the parser
    (`export`, comments, quotes, no expansion; bad lines and reserved keys reported with their
    line numbers); list, read, create with the commented template, delete; the shell script that
    applies one (POSIX and fish quoting, `unset` of the keys left behind, deletes itself); unit
    tests and a fuzz test for the parser.
- [x] **T89.2 Launches take the pane's environment** · S · deps: T89.1
  - AC: `@imux_env`; `Launch.Env` adds the variables to the spec (reserved ones never); `respawn`
    takes the pane's; the shell an agent exits to starts through `__exec` with them; snapshots
    keep the name and restore it; a split does not inherit it; unit tests.
- [x] **T89.3 Apply and remove** · M · deps: T89.2
  - AC: `imux env apply|clear`: an agent pane asks (a menu; working: its turn stops) unless
    `--yes`, then restarts its agent resuming its session (fallback: the full handoff; fresh when
    it has none); a shell at its prompt gets the apply file through `send-keys`; the "No agents"
    pane only takes the option; other programs are left alone with a message; `imux env ls`,
    `new`, `edit`, `rm` (unsets it from its panes); the border shows `🔑 <name>`; unit tests.
- [x] **T89.4 The Env view** · M · deps: T89.3
  - AC: 🔑 Env on the rail after Jobs (key `7`); `ENV` and **+**; rows with the number of
    variables, `● this pane` for the target's, ⚠ for a file with bad lines; click applies (on
    the target's own: its menu), right-click opens its menu (Apply / Remove from this pane,
    Edit, Delete…); the empty view; i18n (en, tr); unit tests.
- [x] **T89.5 End to end** · S · deps: T89.4
  - AC: e2e with the fake agents: applying to an agent pane restarts it with the variable in its
    environment and its session resumed; applying to a shell pane sets it there (`echo` shows
    it) and the apply file is gone; removing takes it away; no value in any tmux command.
- [x] **T89.6 Docs** · XS
  - AC: README and README.tr, CHANGELOG.
- [x] **T89.7 The New environment popup** · S · deps: T89.4
  - User request (2026-11-19, after v0.65.0): **+** should open a popup to type the name in,
    not ask at the top of the screen; and an environment is for any program, not Claude only.
  - AC: D84: **+** opens the New environment dialog in a popup in the middle of the client
    (`imux env dialog`, as New skill's): a Name box; under it the name what is typed makes
    (`envfile.Slug`), or ⚠ when it is taken; Enter writes the template and opens the editor in
    the same popup, on the line under it; Esc closes; `imux env new` with no name shows the dialog
    in a terminal; the command prompt, `--from-option` and their options go; the template and the
    empty view speak of any program, Claude Code's endpoints as one example; i18n (en, tr);
    README and README.tr, CHANGELOG; unit tests (the name, the dialog, the popup's command).

## M88: The engine switch: i-mux-core, opt-in (added 2026-11-18)

User request: run i-mux on i-mux-core behind a switch, with tmux the default (D83). The tasks
mirror Phase 7 (C7.2–C7.7) of i-mux-core's plan, whose Gate 6 holds; i-mux's `make ci` keeps
passing with tmux, exactly as before, all through this.

- [x] **T88.1 The e2e harness honours `IMUX_TMUX_BIN`** · S
  - AC: `e2e/harness_test.go` uses `IMUX_TMUX_BIN` when set, else `tmux` on `PATH`, as today;
    `make e2e-core` builds or locates `imux-core` and runs the suite with it; `make e2e` is
    unchanged and passes.
- [x] **T88.2 Engine detection and versions** · S · deps: T88.1
  - AC: `ParseVersion` reads `tmux 3.8 (imux-core X.Y.Z)` as tmux 3.8, as today, and gains an
    `Engine` field set from the bracketed part; `imux doctor` shows the engine and its version
    and warns when an imux-core older than i-mux's minimum is found; unit tests; a doctor e2e
    for both engines.
- [x] **T88.3 The engine switch** · M · deps: T88.2
  - AC: D83: `[engine] backend = "tmux" | "core"`, default `tmux`; with `core`, the imux-core
    next to imux's own binary, else the one on `PATH`; `IMUX_TMUX_BIN` still overrides
    everything; the two engines use different socket directories; switching while sessions
    run is refused with an offer to close them; Settings shows the choice as "Engine (beta)";
    unit tests for the resolution order; e2e: the whole suite passes with the default and with
    `core`.
- [x] **T88.4 Packaging and updates** · M · deps: T88.3
  - AC: GoReleaser builds `imux-core` for darwin and linux (amd64 and arm64) into the same
    archives and the Homebrew formula, from `go.mod`'s pin of i-mux-core through `cmd/imux-core`
    (D83); `make install-local` installs both; the self-update
    (Settings → Update, `imux update`) replaces both checksum-verified as one step, rolling
    back if either fails; a running engine server keeps its old binary until its sessions end,
    and the update message says so; a goreleaser snapshot contains both; an update e2e with a
    local release fixture replaces both.
- [x] **T88.5 CI for both engines** · S · deps: T88.4
  - AC: an `e2e-core` job builds i-mux-core at `go.mod`'s pin (`make build`, D83) and runs
    `make e2e-core` on Linux and macOS; `make e2e-core` defaults to that build
    (`IMUX_CORE_BIN` still picks another, such as the engine's working tree); the job is
    blocking and green.
- [x] **T88.6 Beta release** · S · deps: T88.5
  - AC: the release notes explain the switch and how to go back; an "Engine (beta)" issue
    template asks for the terminal, the OS and `imux doctor` output; the owner approves and
    tags (USER).
  - Status: the notes (CHANGELOG, README and README.tr) and the issue template
    (`.github/ISSUE_TEMPLATE/engine-beta.yml`) are in; the release waits for T88.5's green run
    and the owner's tag.

## M87: Aider is removed (added 2026-11-18)

User request: remove Aider, added in v0.63: "I think it's bad, remove it" (D82).

- [x] **T87.1 Aider out of the code** · S
  - AC: D82: M86's code goes (the agent, its session reader, limit patterns, colors and Jobs
    command, `HandoffArgs` and `--read`, the paste's wait while a question shows, `Asking` back
    in `watch`); `aider` in `config.RemovedAgents`, so a config naming it loads with a warning;
    OpenCode's short name `Oc` stays; `docs/CONFIG.md`; unit tests.
- [x] **T87.2 End to end** · XS
  - AC: e2e: the suite passes without the fake Aider and its test.
- [x] **T87.3 Docs** · XS
  - AC: README and README.tr, docs/LIMITS.md; CHANGELOG.

## M86: Aider (added 2026-11-17)

User request: Aider CLI everywhere an agent is, like Claude, Copilot and the others (D81, §7.8).

- [x] **T86.1 Agent, launch and config** · S
  - AC: `session.Aider` ("Aider"), in `AllAgents`, `config.AgentIDs` and the default order (last);
    registry entry: key `i`, bin `aider`, vendor "any model", install `curl -LsSf
    https://aider.chat/install.sh | sh` (hint names aider-install, uv and pipx too), `Dirs`
    `~/.local/bin`, update `--upgrade`; templates: new with no prompt (pasted), resume
    `--restore-chat-history`; with `deliver = "file"` the handoff is passed as `--read=<file>`;
    sidebar icon and the agent bar's short name; default.toml and docs/CONFIG.md; unit tests.
- [x] **T86.2 A paste waits for a question** · S
  - AC: §9.5: `WaitStable` does not paste into a still screen that asks (yes/no, numbered choice,
    Aider's `(Y)es/(N)o`), up to 10 min; `Asking` moves where `workspace` can use it; unit tests.
- [x] **T86.3 Session provider** · M
  - AC: `internal/session/aider`: Find (the folder's `.aider.chat.history.md` or its repository
    root's; runs as sessions, id = start time, `Since`, `ID`, newest first), Load (user, assistant,
    edits, reads, tokens, model, limit-like errors, chained handoff), Preview; `SharedStore`; a
    path to the history file resolves to Aider; the handoff's "full transcript" line names the
    file and the run; tests with synthetic history files only.
- [x] **T86.4 Limits, doctor, Jobs, i18n** · S
  - AC: limit patterns (provider wording and `RateLimitError`); the panel's Aider row says the
    provider's limits apply; doctor checks it like the others; Jobs run it headless (§7.8) and read
    the reply from the run's history file; i18n (en, tr); unit tests.
- [x] **T86.5 End to end** · M · deps: T86.1–T86.4
  - AC: a fake aider (fake.sh): it asks the `.gitignore` question first, then writes a history
    file; Claude → Aider (the handoff is pasted after the question is answered, `--read` names the
    file) → Claude keeps Aider's replies; doctor and the limits panel list Aider.
- [x] **T86.6 Docs** · XS
  - AC: README and README.tr (agent list, keys, an Aider paragraph); docs/LIMITS.md; CHANGELOG.
- [ ] ~~**T86.7 A real Aider** · USER~~ **Dropped (2026-11-18):** Aider was removed (M87).
  - AC: Q32 with a real Aider and a fake model server; results in §7.8 and §21.

## M85: OpenCode Go's limits (added 2026-11-16)

User report: with OpenCode Go, which has 5-hour, weekly and monthly limits, the limits panel does not
show them (D80).

- [x] **T85.1 Go's windows from OpenCode** · S
  - AC: D80: the OpenCode provider runs `opencode api experimental.usage.limits` (5 s timeout) and
    parses `data.go`; null data, null `go`, a failed command or another shape give nothing; unit
    tests with synthetic output and a fake `opencode`.
- [x] **T85.2 The panel** · S
  - AC: the OpenCode row draws 5-hour, weekly and monthly bars with their reset times; a `limited`
    window marks the row limited until its reset; `imux limits --json` has `usage.opencode_go`
    (docs/LIMITS.md); without Go the row is as before; unit tests.
- [x] **T85.3 End to end** · XS
  - AC: e2e: the fake opencode answers `api experimental.usage.limits`; `imux limits` shows the three
    windows.
- [x] **T85.4 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M84: Agents install from Versions and updates (added 2026-11-16)

User report: in Versions and updates, OpenCode's letter says "Nothing to run"; what installs it
there (D79)?

- [x] **T84.1 The letter installs** · S
  - AC: D79, §9.3 "Versions and updates": a missing agent's row shows the command Install now
    runs and its letter runs it (`sh -c`); without npm, curl or brew the row says how to get it
    and nothing runs; an install that finished with the agent still not found says so; unit
    tests.
- [x] **T84.2 OpenCode 2, and the installers' folders** · S
  - AC: D79: OpenCode's install command is `curl -fsSL https://opencode.ai/v2/install | bash`;
    an agent not on the PATH is found in `~/.opencode/bin` (OpenCode) or `~/.local/bin`
    (Antigravity), with that folder first on its PATH; unit tests.
- [x] **T84.3 End to end** · XS
  - AC: e2e: in the popup, a missing agent's letter runs its install command, and the list is
    read again.
- [x] **T84.4 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M83: Every agent shows as working (added 2026-11-16)

User report: a working Antigravity shows no spinner; check Codex, OpenCode and the others too
(D78).

- [x] **T83.1 Each CLI's busy line** · S
  - AC: D78: Antigravity's status line `esc to cancel` / `Esc disabled during file edits`, a
    progress line `(… esc to cancel)` or `esc to interrupt`, and not while a question shows;
    Codex's `… to interrupt` with any key; OpenCode's `esc interrupt` / `esc again to interrupt`
    (no longer D38); unit tests with the screens of the CLIs as they are now.
- [x] **T83.2 End to end** · S
  - AC: e2e: fake Antigravity and OpenCode panes drawing their screens at work are working; an
    Antigravity question with its hint still showing is Needs you.
- [x] **T83.3 Docs** · XS
  - AC: CHANGELOG (the READMEs' "while the agent itself says so" still holds).

## M82: Themes fill the whole terminal (added 2026-11-16)

User report: with a theme, black bands stay at the top, bottom and edges of the terminal (D77).

- [x] **T82.1 The terminal's background** · S
  - AC: D77, §9.3 "Themes": `terminal-overrides[90]` with OSC 11 at the end of `Enfcs` and OSC
    111 at the start of `Dsfcs` for a theme on its own 24-bit colors without `auto_switch`, only
    the `Dsfcs` part otherwise; written to the attached terminals when the theme changes and
    when tmux.conf reloads, and OSC 111 when i-mux quits; control-mode clients skipped; the
    config loads in a real tmux; unit tests.
- [x] **T82.2 End to end** · S
  - AC: e2e: a client attaching with Nord gets OSC 11 with Nord's panel and OSC 111 when it
    detaches; another theme chosen in Settings reaches the attached terminal at once, and the
    i-mux theme gives the terminal its own background back.
- [x] **T82.3 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M81: Claude shows as working again (added 2026-11-16)

User report: the sidebar's spinner turns for a working Copilot but not for a working Claude
(D76).

- [x] **T81.1 Claude Code's spinner line** · XS
  - AC: D76: Claude's busy line is `esc to interrupt` or its spinner line with the time it has
    worked (`· Discombobulating… (30m 46s · ↓ 139.3k tokens · thinking with high effort)`),
    among the last 16 non-blank lines; a line without the time in parentheses is not; unit
    tests.
- [x] **T81.2 End to end** · XS
  - AC: e2e: a fake Claude drawing Claude Code 2.1's spinner line above its input is working
    and counted in the AGENTS title; typing in its input is not work.
- [x] **T81.3 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M80: Projects without agents come back (added 2026-11-16)

User report: after quitting i-mux and starting it again, only the projects with agents came
back; a project that was open without agents should come back too (D75).

- [x] **T80.1 Every open project in the last session** · S
  - AC: D75, §9.3 "Recent and restore": Restore last session counts and restores the projects
    of the earlier server with or without agents; Restore brings a project with no agent to
    start back with the "No agents" pane (its role, folder and label) and a sidebar when one of
    its tabs had one; opening such a folder on its own still starts the default agent; unit
    tests.
- [x] **T80.2 End to end** · S
  - AC: e2e: a project with an agent and one whose last agent was closed; Quit; `imux`
    elsewhere offers "Restore last session · 2 projects"; Enter: both are open again, the
    second with its "No agents" pane and its sidebar, and no agent started in it.
- [x] **T80.3 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M79: The Remote view (added 2026-11-15)

User request: machines in a view of their own on the rail, after Git, plain as VS Code's Remote
Explorer; no Settings row (D74).

- [x] **T79.1 Remote on the rail** · S
  - AC: rail Agents · Files · Search · Git · Remote · Jobs (keys 1–6); the icon's badge counts
    the machines' working agents, its label yellow while one needs you; unit tests.
- [x] **T79.2 The tree** · M
  - AC: `REMOTE` + add; machine rows with state, fold on click (`machine:<name>` in
    `@imux_fold`), menu on right-click; projects and agents under it, open on click; dimmed
    when not connected; an empty view with Add a machine…; machines gone from PROJECTS, AGENTS
    and Settings; `imux machine add` asks the destination when none is given; unit tests and
    e2e.
- [x] **T79.3 Docs** · XS
  - AC: README and README.tr, CHANGELOG.

## M78: Machines over SSH (added 2026-11-15)

User request: the roadmap's eighth planned feature: other computers' agents in the same sidebar,
with no security hole (D73).

- [x] **T78.1 Machines and SSH** · M
  - AC: `machines.json` (0600); names and destinations checked (none read as an ssh option);
    the ssh options of D73 (batch mode in the background, a master per machine, nothing
    forwarded, host keys as configured); the remote command fixed, its words checked or
    quoted; unit tests.
- [x] **T78.2 The machine's side** · S
  - AC: `imux __remote-state` (JSON) and `imux __remote-attach`; unit tests.
- [x] **T78.3 The watcher asks them** · M
  - AC: every 3 s, each machine on its own; state and projects in `machines/<name>.json`;
    untrusted input limited and cleaned; sidebars redrawn on a change; Needs you and finished
    notified; unit tests.
- [x] **T78.4 Sidebar and menus** · M
  - AC: machine rows with their state, projects and agents (dimmed when not connected); the
    machine's menu; Settings → Machines…; add (connects interactively, checks or installs i-mux),
    remove, reconnect, open a project there, a terminal there; English and Turkish; unit tests.
- [x] **T78.5 Opening one** · M
  - AC: a tab `💻 machine · project` attached over SSH, found again when it exists; the root
    keys go on to it; it reconnects when the connection drops; e2e with a fake `ssh` and a
    second i-mux: the machine's projects and states, a question notified, a project opened,
    the connection lost and back.
- [x] **T78.6 Docs** · XS
  - AC: README and README.tr, CHANGELOG.

## M77: Worktrees for agents (added 2026-11-14)

User request: the roadmap's third planned feature: an agent in a worktree of its own (D72).

- [x] **T77.1 New worktree with an agent** · S
  - AC: the place menu's 🌿 In a new worktree… asks a branch and opens `<project>.worktrees/
    <branch>` (new branch, or the existing one) as a project with the agent; `imux worktree
    new`; unit tests (the prompt); e2e.
- [x] **T77.2 Under its project** · S
  - AC: a linked worktree's project shows under its repository's project, indented with 🌿;
    the main worktree found once per folder; unit tests.
- [x] **T77.3 Diff, merge, remove** · M
  - AC: the worktree project's menu has Diff against the base, Merge into it (asked; refused
    with uncommitted changes) and Remove worktree (asked; force asked again; the project
    closes); `imux worktree diff|merge|remove`; English and Turkish; unit tests; e2e.
- [x] **T77.4 Docs** · XS
  - AC: README and README.tr, CHANGELOG.

## M76: Agents report their state through hooks (added 2026-11-14)

User request: the roadmap's fifth planned feature, agents telling their state instead of the
screen being read (D71).

- [x] **T76.1 Hooks at launch** · S
  - AC: Claude's `--settings` file has the hooks (with the status line when that is on);
    Codex gets `-c notify=…` unless its config has a `notify`; `[hooks] enabled`; unit tests.
- [x] **T76.2 `imux __hook`** · S
  - AC: Claude's events and Codex's notify map to working / blocked / idle on the pane named by
    `IMUX_PANE` when it runs that agent; Claude's session id and file go into the trail; no
    output, exit 0; unit tests.
- [x] **T76.3 The watcher takes them** · S
  - AC: `@imux_hook` decides blocked and idle at once, the busy line still wins, working
    lapses without it; other panes as before; unit tests; e2e: a permission hook shows Needs
    you, a stop hook Done.
- [x] **T76.4 Settings and docs** · XS
  - AC: a Settings row (English, Turkish); CONFIG.md; README; CHANGELOG.

## M75: The whole window in the theme (added 2026-11-14)

User request: changing the theme left the agents' panes in the terminal's colors beside a
themed sidebar (D70).

- [x] **T75.1 Panes in the theme** · S
  - AC: a theme on its own colors sets `window-style` / `window-active-style` to its panel and
    text, `pane-colours[0-15]` (tmux 3.3+) to its 16 colors, the borders on its panel; `i-mux`
    and `terminal` unset them; the sidebar asks OSC 11 only while the panes are on the
    terminal's colors; unit tests; e2e (the panes' style, the terminal's DEC 2031 report on
    tmux 3.6+, back to i-mux).

## M74: Themes reviewed (added 2026-11-14)

User request: themes did not read (white text on a light terminal), and the default should be
i-mux's look from before (D69).

- [x] **T74.1 The i-mux theme** · S
  - AC: `i-mux`, the default: the sidebar's colors and the tab bar's grays exactly as before
    themes, tmux's own borders, messages, popups and menus (unset); `catppuccin-latte` as its
    light sibling; unit tests (its escapes, the generated tmux.conf).
- [x] **T74.2 The theme's background** · S
  - AC: the sidebar and the "No agents" pane paint the theme's background and text color on
    every row (no tmux style, so OSC 11 still tells the terminal's background); agents' panes
    are never painted; e2e.
- [x] **T74.3 Legible themes** · M
  - AC: built-in themes adjusted for 4.5:1 text on every background, 3:1 secondary text, 2.2:1
    hints, 2.5:1 accent and states, a visible selection; tints weaker where they must be; the
    terminal theme's quiet colors in bright black; a test over every theme.

## M73: Color themes, and light/dark following the terminal (added 2026-11-14)

User request: the roadmap's second planned feature: themes and automatic light/dark switching
(D68).

- [x] **T73.1 Palettes** · M
  - AC: `internal/theme`: 18 built-in palettes of the 19 named colors, names and aliases, light
    and dark siblings, color parsing (`#rgb`, `#rrggbb`, `rgb()`, ANSI names, reset), the
    resolution order (theme, custom, mode), appearance from a background color; unit tests.
- [x] **T73.2 Config** · S
  - AC: `[theme]` and `[theme.custom]`, `[theme.custom.light|dark]`; an unknown name warns and
    falls back, a bad color is an error at its line; CONFIG.md; unit tests.
- [x] **T73.3 The UI in the palette** · L
  - AC: the sidebar, pager, diff viewer, menus, Quick Picks and the other popups draw with the
    palette; tmux's tab bar, tab states, borders, messages, copy mode, menus and popups too
    (`@imux_c_*` options and styles); unit tests (a theme's colors reach the output).
- [x] **T73.4 Light/dark** · M
  - AC: `@imux_appearance` from the tmux 3.6+ hooks (`imux __theme appearance`) and from a
    sidebar's OSC 11 query (its reply parsed, never read as keys); with `auto_switch` the theme
    changes and applies at once; unit tests; e2e: the appearance changes the colors.
- [x] **T73.5 Settings** · S
  - AC: a Theme row (its list; choosing turns `auto_switch` off) and a Follow the terminal row;
    English and Turkish; unit tests.
- [x] **T73.6 Docs** · XS
  - AC: README and README.tr, CHANGELOG.

## M72: Pane keys and a searchable help (added 2026-11-14)

User request: the first item of the roadmap's planned features: move, swap and resize panes from
the keyboard and search the keys (D67).

- [x] **T72.1 Swap panes** · S
  - AC: `prefix H/J/K/L` (`tmux.swap_pane_keys`, on) run `imux __pane swap <dir>`: the
    neighbor on that side by the panes' edges, nothing at the window's edge, never a sidebar;
    the focus stays on the moved pane; unit tests (the neighbor, the sidebar, the edge).
- [x] **T72.2 Resize mode** · S
  - AC: `prefix r` (`tmux.resize_key_prefix`) enters the `imux-resize` key table: `h j k l` and
    arrows by 2, `H J K L` and Shift+arrows by 10, a status-line note; `Esc` / `Enter` / `q`
    leave; its keys go in `@imux_keys`; unit test of the generated config; e2e: the pane's
    width changes and Esc leaves.
- [x] **T72.3 Keys without the prefix** · XS
  - AC: `tmux.direct_pane_keys` (off): `Ctrl+arrows` move between panes, `Ctrl+Alt+arrows`
    open the split menu that way (`__menu --split h|v --before`); unit test.
- [x] **T72.4 Searchable help** · M
  - AC: `prefix ?` (`tmux.help_key_prefix`), the sidebar's `?` and the rail's Help open a Quick
    Pick of actions and their configured keys; typing filters; Enter runs the action; English
    and Turkish; unit tests; e2e: typing filters and Enter runs a row.
- [x] **T72.5 Docs** · XS
  - AC: CONFIG.md (generated), README and README.tr's keys, CHANGELOG.

## M71: Fixes from the codebase audit (added 2026-11-14)

User request: fix the bugs of ROADMAP.md's audit that hold, and any other found on the way (D66).

- [x] **T71.1 MERGE CHANGES folds** · XS
  - AC: a click on MERGE CHANGES folds and unfolds it (one list of the foldable sections);
    unit test.
- [x] **T71.2 Help keys** · XS
  - AC: the help popup names `e` (OpenCode), the sidebar's `5 jobs` and `4 git`, and Ctrl+V /
    Alt+V pasting an image; English and Turkish.
- [x] **T71.3 Git paths and locks** · S
  - AC: the line counts of Source Control and the Agents view's changes use `--numstat -z`
    (one parser), so non-ASCII and quoted names get theirs; the Agents view's changes and the
    explorer's colors read unquoted UTF-8 paths (`core.quotePath=false`, an escaped name
    unquoted); the diff viewer's `git diff` and search's `git ls-files` take no lock; Discard of
    an untracked file or folder passes `-d`, as Discard All does; unit tests with a
    Turkish and a quoted file name, and an untracked folder.
- [x] **T71.4 Sidebar scrolling** · M
  - AC: `Screen.List`; the wheel stops at the last page, from the top the list was drawn with;
    ↑/↓ scroll the Explorer, Source Control and Jobs lists at the edge of what is shown; unit
    tests.
- [x] **T71.5 Skills from Jobs** · M
  - AC: ⋯ on every Jobs row; ✨ New skill… in the title, a right-click on the title or empty
    space offers New skill… and Blank SKILL.md…; `⚠` and the problem on a skill's row; a
    skill's menu adds Add to Agent, Improve with Agent, Share with all agents and Delete skill…
    (`__auto skill`); the Skills view's code is removed (a stored `skills` view opens Jobs);
    unit tests.
- [x] **T71.6 A broken config keeps the watcher** · S
  - AC: a config change restarts the watcher only when the new one loads; an error is logged
    and the watcher goes on; unit test.
- [x] **T71.7 Docs** · XS
  - AC: CHANGELOG; README and README.tr where they name the keys.
- [x] **T71.8 A second look** · S
  - AC: a rename in the work tree (` R`, after `git add -N`) is one row, its old path no
    second one; a folder pasted into a folder of its own whose name starts with `..` is
    refused, not copied into itself until the path is too long; the agent bus's Deliver and
    Discard quote the parked file's path for sh (an i-mux home with a space); unit tests.
- [x] **T71.9 A third look** · S
  - AC: a link to a folder is a folder in the explorer (listed with them, opens in place); in
    the pager, n and N go through the matches on the last page and around the ends; a
    Settings change saves into a config.toml without a last line break, and a Windows line
    end stays; unit tests.
- [x] **T71.10 A fourth look** · S
  - AC: sharing a scheduled skill moves its schedule and runs to the shared file's id (they
    were left behind, the watcher skipping every run as "definition gone"); a schedule's
    label keeps its seconds ("90s": every 1 min 30 s); unit tests.
- [x] **T71.11 A fifth look** · S
  - AC: Claude's project folder is found for a cwd with non-ASCII letters (one `-` per UTF-16
    code unit, as Claude Code encodes it) and for one past 200 characters (its folders that
    start with the first 200, each file's cwd checked); the e2e client's cleanup cannot hang
    the run; unit tests.

## M70: The commit message box like VS Code's, no AI commit messages (added 2026-11-13)

User request: remove the AI commit messages from Git (✨), and put a text box above the Commit
button, as VS Code has, where the message is written.

- [x] **T70.1 The box** · M
  - AC: D65, §9.3 "The commit message box": the box between the branch row and Commit (VS
    Code's hint, the cursor, wrapping up to six rows); a click places the cursor; typing, the
    keys, a paste, Enter commits, Ctrl+J / Alt+Enter a new line, Esc, Tab and a click elsewhere
    leave it; focus events hide the cursor; the message in `~/.imux/commit/` while it is written,
    read by every sidebar of the project; unit tests (editing, wrapping, drawing at every width
    in both icon themes, clicks, the file).
- [x] **T70.2 Committing from it** · S
  - AC: Commit, Enter and the commit items of ▾ and ⋯ commit the box's message (`__scm ask`,
    `__git commit --draft`), amend keeps the last message with an empty box; with none, the box
    asks (`@imux_commit_ask`, a yellow hint naming the command); the box empties after a commit
    and keeps a message whose commit failed; unit tests.
- [x] **T70.3 No AI commit messages** · S
  - AC: ✨, `__git suggest`, `__git edit-message`, `internal/commitmsg`, `[git] commit_agent` /
    `commit_model` (an old config with them loads without a warning), the Settings row and
    their texts are removed; `docs/CONFIG.md`.
- [x] **T70.4 End to end** · S
  - AC: e2e: a click on the box, a message typed, Enter: committed, the box empty again; Commit
    with an empty box puts the cursor in the box; ▾ → Commit & Push with an empty box asks in the
    box; Settings without "Commit messages by".
- [x] **T70.5 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M69: The diff's changes beside its scroll bar (added 2026-11-13)

User request: in the diff viewer, show where the changes are beside the scroll bar, as VS Code
does, and go there with a click instead of scrolling through the whole file; the whole file stays.

- [x] **T69.1 The marks** · S
  - AC: D64, §9.3 "Scroll bars": `pager.Marks`; two lanes left of the bar (red removed, green
    added) over the whole text; a click on a mark goes to its change, elsewhere as the bar; `]`
    `[` the next and previous change around the ends, "change 2 of 5"; the diff marks its rows (a
    replaced line side by side: both); unit tests (lanes, widths, clicks, keys).
- [x] **T69.2 End to end** · S
  - AC: e2e: a diff in a pane: `]` goes to the second change and `[` back; a click on its mark
    (found on the screen beside the bar) goes there.
- [x] **T69.3 Docs** · XS
  - AC: README and README.tr; CHANGELOG.

## M68: The explorer's title like VS Code's, and hidden files (added 2026-11-13)

User request (through the sil-simulator session): files starting with "." do not show in the
explorer; add a "…" there with "Show Hidden Files", worded as it should be, and VS Code's title
buttons (New File, New Folder, Refresh, Collapse Folders); keep the look.

- [x] **T68.1 Hidden files** · S
  - AC: D63, §9.3 "Explorer title and hidden files": `[explorer] show_hidden` (off by default):
    off, names starting with "." stay out of the explorer as before; on, they show; search and Go
    to File find what they found before (git's list), and look into hidden folders outside git
    while it is on; `.git`, `.svn`, `.hg`, `CVS`, `.DS_Store`, `Thumbs.db` never, and the skip
    list stays out of the tree; every sidebar lists its tree again at once; `docs/CONFIG.md`; unit
    tests (the tree off and on, search's files in a repository and outside one).
- [x] **T68.2 The title's buttons** · M
  - AC: New File… and New Folder… (in the selected folder, else the project's), Refresh
    Explorer (the git status read anew), Collapse Folders and ⋯, codicons with the editor's icons
    and emoji otherwise; Go to File and Search as buttons only while the title has room, else in
    ⋯; the hovered (or keyboard-selected) button's label in the title; a right-click on the title
    opens the root menu; unit tests (layout and actions in both themes at every width, the label,
    which clicks wait).
- [x] **T68.3 The ⋯ menu** · S
  - AC: Go to File…, Search…, the buttons that do not fit and Show Hidden Files with ✓ while on,
    at the button; `imux __file` operations, no path in a command (D58), that save the setting as
    Settings does; unit tests.
- [x] **T68.4 End to end** · S
  - AC: e2e: a dot file is absent at first; ⋯ → a click on Show Hidden Files shows it and `.git`
    stays hidden; config.toml keeps it and a new tab's explorer shows it; off again hides it;
    New Folder… makes a folder through its prompt; Refresh shows a file written outside i-mux;
    Collapse Folders closes the open folders; ⋯ → Go to File… opens Go to File.
- [x] **T68.5 Docs** · XS
  - AC: README and README.tr; CHANGELOG.
- [x] **T68.6 Search only on the rail** · XS
  - AC: user request ("the rail already has Search; Go to File is enough there"): the explorer's
    title has no Search button and its ⋯ no Search…; Go to File keeps its button where the title
    has room (43 columns with the editor's icons, 47 with emoji) and its ⋯ item; unit and e2e
    tests; CHANGELOG (v0.53.1).

## M67: Jobs on the rail, without a separate Skills tab (added 2026-11-12)

User request: rename the Schedule tab to Jobs (since it also triggers skills and agents on demand
and in batch mode) and remove the separate Skills tab from the left rail.

- [x] **T67.1 Jobs on the rail, no Skills rail tab** · XS
  - AC: D62: the ⏰ rail tab is named `Jobs` (`İşler` in Turkish) with header `JOBS` (`İŞLER`),
    opened by key `5`; the separate 🧩 Skills item is removed from the activity rail; unit and
    e2e tests updated; README, README.tr and CHANGELOG updated.

## M66: Scheduler: the project's agents and skills on a schedule (added 2026-11-12)

User request: a rail tab that shows scheduled agents (checks, batch jobs) and makes them; no
form and no prompt: the agent or skill already written says what to do, the user picks when,
which CLI (Claude, Antigravity, whatever is installed) and which model, and sees the output.

- [x] **T66.1 Definitions, times and runs** · L
  - AC: D61, §9.3 "Scheduler": `internal/auto` lists the agent definitions and skills of a
    project, parses times (`5m`, `2h`, `hourly`, `09:00 18:30`) and says when one is due, keeps
    `schedules.toml` and the runs (`auto/<id>/`), builds each CLI's headless command line and
    runs it with a timeout, a lock, a log and a result (ok, quiet, failed, timeout, skipped);
    unit tests with synthetic projects and a fake CLI.
- [x] **T66.2 Menus, Quick Picks and the watcher** · M
  - AC: `imux __auto`: the time, CLI and model steps, run now, stop, last output, history,
    continue, access, pause, remove, open; the model list from the CLIs (cached); the watcher
    starts due runs; notifications; no name or path in a menu command; unit tests.
- [x] **T66.3 The view** · M
  - AC: the Schedule rail tab (⏰, codicon watch) with its running badge; SCHEDULED with time,
    CLI, model, state, first line and next run; AGENTS and SKILLS with 🚀 and ⏰; ✨ New agent…
    (the New skill dialog with its own texts); unit tests (render, actions, widths).
- [x] **T66.4 End to end** · S
  - AC: e2e with the fake agents: 🚀 on a project agent → the Run panel → Enter: it runs with
    `--agent` and Claude's event stream, its output opens with the tool step and the answer, its
    report shows in the view and `schedules.toml` keeps the choice; a time typed in Turkish
    units; a skill every 5 minutes from the panel starts at once; a due schedule runs from the
    watcher; a long run is followed again from its row and stopped with `s`; Output and Remove
    schedule from its menu.
- [x] **T66.5 Docs** · XS
  - AC: README and README.tr; CHANGELOG.
- [x] **T66.6 The Run panel and the output, live** · M
  - AC: D61, §9.3 "Scheduler" (user: "I tried it, it did not work": the runs worked, but
    showed nothing until they ended): 🚀 opens one panel (`internal/autodialog`) where the CLI,
    the model, the time and the access are chosen already and Enter runs it (a typed model or
    time, arrows, letters and clicks); the CLIs stream (Claude `stream-json`, Copilot `json`,
    Antigravity `stream-json`) and `auto.Output` reads their events; a run started from the
    panel opens its output (`internal/autoview` in the pager's `Live` mode), which follows the
    run: each tool call with its result's first line, the answer with its Markdown drawn,
    errors; `s` stops it; no escape or control character from the agent reaches the terminal;
    the log is written line by line; unit tests (panel, parser, drawing, live pager).
- [x] **T66.7 No agent writing** · XS
  - AC: user request ("making an agent in the Scheduler takes too long; leave it"): ✨ New
    agent…, the blank agent file and the view's right-click menu go, and the New skill dialog is
    as before (v0.50.0); the empty view says where definitions go.

## M65: No native Windows (added 2026-11-12)

User request: remove the Windows port on psmux (#2, M62); i-mux need not run natively on Windows,
and nothing else may break.

- [x] **T65.1 Revert the port** · M
  - AC: D60: the merge of #2 is reverted: the psmux adapter, `sysx`, `winx`, `pwshshim`,
    `install.ps1`, the PowerShell scripts, `docs/WINDOWS.md`, the Windows builds and archives, the
    Windows CI job and lint, the `key@windows` messages and `golang.org/x/sys` go; every file the
    port changed is as before it, plus what came after (Source Control, `make ci`) without its
    Windows parts: the Quick Pick takes its signals from `os/signal`, the Windows rename retry
    (T64.4) and `make test-windows` go.
- [x] **T65.2 Nothing else breaks** · S
  - AC: `make ci` passes (lint and vet for Linux and macOS, race, test-macos, size, e2e), the
    GoReleaser snapshot builds darwin and linux only, README, README.tr and CONTRIBUTING say WSL
    for Windows; the check-before-push and commit-and-release skills and AGENTS.md lose their
    Windows steps; CHANGELOG.
- [x] **T65.3 Actions do not trip over the sidebar's index lock** · S
  - AC: §18: v0.49.1's macOS e2e job failed: a checkout from the Quick Pick found
    `.git/index.lock` taken by the sidebar's own refresh (`git diff` rewrites the index, even
    with `GIT_OPTIONAL_LOCKS=0`). gitops' reads, gitinfo and the explorer's numstat take no lock;
    actions wait up to 2 s for one; unit tests: a read leaves the index file as it was, an action
    waits for a lock released after a moment; the e2e tests' own git takes no optional lock.

## M64: CI's checks run before a push (added 2026-11-12)

User request: the pipelines failed again (v0.49.0 on macOS and Windows); coding agents must run
the tests here before code is pushed.

- [x] **T64.1 `make ci`** · S
  - AC: D59: `make ci` runs lint-all (golangci-lint and vet for Linux, Windows and macOS),
    generate-check, check-fixtures, shellcheck (says so when it is missing), race, test-macos
    (`TMPDIR` behind a symlink), test-windows (from WSL on the Windows host with a throwaway
    profile; elsewhere it vets the Windows build and says the tests did not run), size and e2e;
    it stops at the first failure. `PKGS=` narrows the test targets.
- [x] **T64.2 The skill** · XS
  - AC: `.agents/skills/check-before-push` (linked from `.claude/skills`): when and how to run
    `make ci`, what to do with a red CI run, how to write tests that pass on macOS and Windows;
    AGENTS.md, CONTRIBUTING.md and the commit-and-release skill point to it.
- [x] **T64.3 Green on macOS and Windows** · XS
  - AC: Add to .gitignore asks git where the folder is in the working tree (no path comparison, so
    symlinks and 8.3 names do not matter); TestShowLoad and TestMenusCarryNoData build what they
    expect with the platform's shell; tests that run their own binary find it with
    `os.Executable`; `make test-macos` and `make test-windows` pass.
- [x] **T64.4 Writes on Windows wait for a file in use** · XS (removed with the port, M65)
  - AC: §18: atomic writes retry a rename Windows refuses while another process has the file open
    (seen by `make test-windows` on a machine with a virus scanner: TestConcurrentWritersLoseNothing
    failed 4 runs in 5); a Windows unit test holds the file open and Rename waits for it.

## M63: Source Control like VS Code (added 2026-11-12)

User request: the Git view should be VS Code's, every feature of it: the ⋯ menu with its
submenus and the rest.

- [x] **T63.1 Git reads and actions** · L
  - AC: D58, §9.3 "Source Control like VS Code": `gitops` reads conflicts, the operation under
    way, local and remote branches, tags, stashes, remotes, worktrees and the graph (refs, ↑ ↓,
    cached by refs); runs every action of the menus; `~/.imux/git.log`; unit tests on real
    repositories.
- [x] **T63.2 Quick Pick** · M
  - AC: `imux __quickpick`: filter (the best match first), groups, keys, mouse, an argv per item
    run in the popup or once it closed, what was typed naming a new branch; unit tests.
- [x] **T63.3 ⋯ and its submenus** · L
  - AC: `imux __scm menu`: VS Code's items and groups, ‹ Back, prompts, confirmations, Checkout
    to…, the commit dropdown, the file and commit menus; no repository data in a command line;
    unit tests (the items, the argv).
- [x] **T63.4 The view** · M
  - AC: ⋯ and ▾, Continue / Commit Merge, ☁ Publish, MERGE CHANGES, U and !, list / tree and the
    sort, the graph, Initialize / Clone outside a repository, right-click menus, the branch row
    opens Checkout to…; unit tests (render).
- [x] **T63.5 End to end** · S
  - AC: e2e: ⋯ → Stash › Stash… stashes; the branch row → Checkout to… → a typed branch switches;
    a right-click on an untracked file → Add to .gitignore.
- [x] **T63.6 Docs** · XS
  - AC: README and README.tr; CHANGELOG (with the Windows port of M62).

## M61: No Image button (added 2026-11-11)

User request: the Image button next to History is needless, since an image is pasted with Ctrl+V
anyway.

- [x] **T61.1 No Image button** · XS
  - AC: D57: the row under "Continue this chat in" shows History alone; the button's action, icon
    and label go; Ctrl+V and Alt+V still paste images (their e2e tests stay); a unit test (no 📎
    in the toolbar); the button's e2e test goes.

## M60: Menus that take the mouse, a simpler sidebar (added 2026-11-11)

User request: a click on a menu closes it without choosing, so it has to be used with the
keyboard; the HTML menu's labels are long and have a needless icon; the sidebar's green and
yellow dots mean nothing to the user; the spinner should turn only while an agent really works
(it turned while the user moved through a list in the Copilot CLI).

- [x] **T60.1 Menus in a popup before tmux 3.5** · M
  - AC: D54, §9.3 "Menus on tmux before 3.5": every menu goes through `ShowMenu`; before 3.5 a
    popup the size of the menu at its place, with the title, items, keys and separators; hover
    selects, a click, Enter or a key chooses, Esc/q/✕ close; the command runs after the popup
    closed, its formats expanded for the menu's pane and client; the sidebar no longer waits
    `OpenAfter` before menus; unit tests (reading a display-menu, the size, the keys and clicks,
    the command the choice writes); e2e on tmux 3.2a and 3.4: a click on ⏻ Exit opens its menu
    and a click on Back to the terminal detaches; a menu opened while a status-line message is
    shown (the commit message's "Write another") shows its items. Versions and updates calls
    tmux old below 3.4, not 3.5 (menus no longer need it).
- [x] **T60.2 Short HTML labels** · XS
  - AC: D51: Open in browser / Open in a new tab / Edit / View, no 🌐 (en, tr); unit test.
- [x] **T60.3 No dots** · XS
  - AC: D56: no dirty dot on project rows, no "Done" dot on project and agent rows, no green
    glyph in the tab bar; unit tests (the rows, the tab state).
- [x] **T60.4 Working means the agent says so** · S
  - AC: D55: for Claude Code, Codex, Copilot and Antigravity a screen change is work only while
    the screen shows their busy line; OpenCode as before; unit tests (a list moved through
    without the busy line, the busy line of each agent, an unknown agent); e2e: the fake agents
    print a busy line while they work.

## M59: Green CI on tmux 3.8 and Arch Linux (added 2026-11-11)

Report: the CI pipelines fail. The e2e jobs failed on most pushes since 2026-11-09, each time in
other tests (macOS more often); the release smoke test fails on Arch Linux. Run against tmux 3.2a,
3.4 and 3.8 (macOS's Homebrew tmux): three tests failed every time on 3.8 and two now and then on
all three.

- [x] **T59.1 A double click's second press on tmux 3.7+** · S
  - AC: D53, §9.3 "A double click's second press": a sidebar click that shows the client another
    project or tab sets `@imux_moved` to that client, tmux clears it 0.5 s later, and
    `MouseDown1Pane` drops that client's presses on a sidebar while it is set; unit tests (the
    binding in the config golden files, the commands of a switch); e2e: a double click on another
    project stays there on tmux 3.8 (it went there and back).
- [x] **T59.2 e2e tests that hold on tmux 3.8 and a slow runner** · S
  - AC: `rowOf` takes a sidebar frame only when it was drawn for the pane's height as well as its
    width (after a client attaches the rail is still packed for the detached size for a moment,
    and a click on 🔀 hit 🔍), and its timeout shows the sidebar; the project row is found by its
    badge (`B  blog`), not by a working spinner after the name; Settings closes with `q` (tmux 3.8
    holds a lone Escape 500 ms while the terminal has not answered its queries, and the test
    terminal never does: the Escape closed the next menu); a double click on a menu button presses
    twice at once (from tmux 3.5 the menu opens on the first press, and a second press after it is
    drawn closes it); the suite passes on tmux 3.2a, 3.4 and 3.8, the flaky ones 8 times in a row
    on each.
- [x] **T59.3 The release smoke test on Arch Linux** · XS
  - AC: the Arch container installs curl with `pacman -Syu` (a partial upgrade, `-Sy`, pulled
    openssl 4 against packages built for openssl 3 and failed).

## M58: HTML asks, the tabs over the terminal (added 2026-11-11)

User request: a click on an HTML file should ask how to open it (then Settings need not); the tab
bar should start above the terminal, not at the far left, also when the panel opens or closes.

- [x] **T58.1 How to open an HTML file** · S
  - AC: D51: a click on an HTML file opens a menu at the click (window, tab, edit, view); the
    Settings row is gone; unit tests (the menu's items and commands); e2e: the menu's window
    item opens the page live.
- [x] **T58.2 The tab bar over the terminal** · S
  - AC: D52: the bar is padded by the sidebar's width and border (none when zoomed or without a
    sidebar); unit tests (the format, the config golden files); e2e: the first tab starts over the
    agent pane, and moves when the panel closes to the rail.

## M57: Settings as menus, the editor among them (added 2026-11-11)

User request: Settings rows should not flip through values; a click or Enter should open a popup
to choose from, for every row; and an editor choice: micro, nano or Neovim.

- [x] **T57.1 Menus of values, the Editor row** · M
  - AC: D50, §9.3 "Settings": every row with values opens a menu (`●` the current value), the
    choice saves and reopens Settings; Editor: Auto / micro (got when missing) / nano / Neovim /
    Neovim + Copilot, replacing the AI completion row; `imux editor use <editor>`; unit tests
    (the rows and their menus, the editor's choices, the saved keys).

## M56: Leaving i-mux, and coming back (added 2026-11-11)

User request: a button that closes i-mux and goes back to the normal terminal (top right); `imux`
no longer offers the workspace it used to.

- [x] **T56.1 The Exit button** · M
  - AC: D48, §9.3 "Leaving i-mux": ⏻ Exit at the right of the tab bar (a user range from tmux
    3.4, the right range before, the + then outside any range); its menu: back to the terminal
    (detach), quit (confirm, snapshot, live preview servers stopped, server killed); `imux quit
    [--yes]`; unit tests (the tab bar on old and new tmux, the bindings, the menus); e2e: Exit →
    Back to the terminal detaches the client and the agents keep running.
- [x] **T56.2 The picker at start** · S
  - AC: D49: `imux` in an open project's folder attaches; elsewhere with projects open or a last
    session to restore, the picker with Restore first and this folder next; unit tests (when it
    asks, the rows); e2e: `imux` in a new folder while a project is open asks, and Enter opens
    the folder.

## M55: Live preview in the browser (added 2026-11-11)

User request: the terminal browser of M52 draws pages badly ("beyond terrible"); something else.
Replaces M52.

- [x] **T55.1 The live server** · M
  - AC: D47, §9.3 "Live preview in the browser": `imux __web-serve` per folder on 127.0.0.1, a
    port from the folder's path, its record in `~/.imux/web`; Host checked, no dot paths, nothing
    outside the folder, folder lists, no caching; `live.js` injected; pages reload when a served
    file changes; idle exit; `imux web [open|stop]`; unit tests (serving, injection, Host, dot
    paths, links out, listing, reload on change, open with and without the token, the port).
- [x] **T55.2 Opening the browser** · M
  - AC: WSL: an app window of the default browser when Chromium-based, else Edge; a tab with
    `explorer.exe`; VS Code's helper; macOS; Linux; no browser: the URL in the message and the
    clipboard; an open page shows the next one and is raised; Settings cycles window / tab /
    editor; the terminal browser removed, its folder deleted; unit tests (the argv per system,
    the settings row); e2e (a fake browser): a click on index.html opens its URL, the page
    reloads when the file changes, a click on another page shows it in the open page without
    a new browser.

## M54: The Agents icon counts the working agents (added 2026-11-11)

User request: the number of working agents on the rail's Agents icon too.

- [x] **T54.1 A badge on the Agents icon** · S
  - AC: D46: a blue number right of the icon while agents work (all projects, limited ones not
    counted), `9+` above nine, none at zero; with the panel closed and on another view; unit
    tests (the rail with 0, 3 and 12 working; emoji and Nerd Font icons keep their width).

## M53: micro comes with i-mux; the editor shows where you are (added 2026-11-11)

User request: files open in nano, and the README says to install micro by hand; the editor should
have a scroll bar too.

- [x] **T53.1 Getting micro, scroll bars in the editors** · M
  - AC: D45, §9.3 "Editing" and "Getting micro": the first edit without an editor asks once (Get
    micro / Use nano, remembered); micro 2.0.15 downloaded, its SHA-256 checked, unpacked into
    `~/.imux/tools`, used before `$VISUAL`; `imux editor [install]`; Settings → Get the micro
    editor…; micro with `-scrollbar true`, nano 5.0+ with `--indicator --mouse`; unit tests
    (assets, the tarball, the editor's argv, the dialog); e2e: a file opened without an editor
    asks, Use nano opens nano's stand-in and is not asked again.

## M52: Web pages in a pane (added 2026-11-10)

User request: see web pages (an HTML file, for example) in i-mux; on by default but downloaded only
when wanted, installed and turned on or off from Settings. Replaced by M55 (v0.45).

- [x] **T52.1 The browser and `imux web`** · M
  - AC: D44, §9.3 "Web preview": `imux web [install|remove|open]`; Carbonyl 0.0.3 downloaded, its
    SHA-256 checked, unpacked into `~/.imux/tools`, `--version` run, missing Linux libraries named;
    `[web] enabled` and `browser`; the pane's `imux __web-pane`; unit tests (assets, URLs, unzip
    with modes and no path outside, install from a test server, the pane's command).
- [x] **T52.2 Opening pages from the UI** · M
  - AC: a click on an HTML file opens its preview beside the target (not installed: the popup); a
    second click loads it in the same pane; Open Preview and Open in Browser in the file menu;
    **🌐 Web page…** in "+"; the Settings menu; unit tests (menus, popup); e2e with a fake browser
    (`[web] browser`): a click on index.html opens a pane running it with the file's URL, a second
    click reuses that pane.

## M51: Search in History (added 2026-11-10)

User request: a search in History, to find a conversation by text said in it.

- [x] **T51.1 History's search popup** · M
  - AC: D43, §9.3 "Search in History": the menu's **🔍 Search their text…**; the popup lists the
    folder's conversations and finds the ones whose messages have the text (byte search first,
    then parsed), with up to three messages each, folding, the bar; Enter opens the
    conversation's menu; unit tests (search, popup); e2e: a word said later in a conversation
    finds it, Enter opens its menu.

## M50: Scroll bars, and a clearer search (added 2026-11-10)

User request: scroll bars wherever things scroll (search, a git diff, ...) that do not spoil the
look; the search results are colorless, all open, with no way to fold them all and no scroll bar.

- [x] **T50.1 The scroll bar** · S
  - AC: D42: `ScrollBar` / `ScrollTo` / `Cut`; the sidebar's lists (a click scrolls, the keyboard
    skips it), Go to File, the folder picker; unit tests (thumb size and place, clicks, widths).
- [x] **T50.2 i-mux's pager** · M
  - AC: D42, §9.3 "Scroll bars": the diff, file, commit and limits viewers; less's keys, search
    keeping colors, the bar (click, drag), `v` edits the file; unit tests; the viewers' e2e.
- [x] **T50.3 The search, drawn** · S
  - AC: icons, folder, count pill, colored matches, the fold-all button, folded when more than 5
    files, the bar (click); unit tests (render, clicks, folding).

## M49: Install a missing agent from its button (added 2026-11-10)

User request: clicking an agent in "Continue this chat in" that is not installed should show a small
warning popup with how to install it.

- [x] **T49.1 The install popup** · S
  - AC: D41, §9.3 "Not installed": the popup (title, why, command, Install now / Close; keys,
    clicks after 400 ms); the program the command needs missing → how to get it, Close only;
    `[agents.<id>] install`; Install now runs it, then Enter continues the chat; unit tests (the
    popup, the command); e2e: click → popup → Install now (a fake install) → Enter → the pane runs
    the agent.

## M48: Choose where a new agent opens (added 2026-11-10)

User request: after choosing the agent with the "+" of Agents, ask up, down, left, right, or a new
tab.

- [x] **T48.1 The place menu** · S
  - AC: D40: "+" → the agent menu (`__menu --new`) → the place menu (`__menu --place <agent>`):
    right, left, down, up (`split --before` for left and up), new tab; Terminal too; the "No
    agents" pane still fills; unit test (menus and commands); e2e: left, down (Terminal), a new
    tab (double click on "+").

## M47: Faster switching on the left (added 2026-11-10)

User report (after v0.39.1): switching on the left is still slow.

- [x] **T47.1 Every click at once** · S
  - AC: D39: projects, agents elsewhere, Continue in, files and popups act on the press; menus
    (tmux < 3.5) and the command prompt wait; `MouseDown1Pane` notes the pane and
    `SecondClick1Pane` / `TripleClick1Pane` reach a sidebar only from the same pane (checked on
    tmux 3.2a); popups ignore clicks for 400 ms; one gather per click; unit test (which clicks
    wait); config tests (golden, mouse off, real tmux); e2e: a double click on another project
    switches once (fails without the bindings), the switch within 300 ms.
- [x] **T47.2 Fresh while shown** · XS
  - AC: a shown sidebar gathers every 3 s with its project's git status ≤ 2 s old; a hidden one
    does not; e2e: a file written outside shows in Source Control (`TestCommitSuggest`).

## M46: The spinner means work; AGENTS counts it (added 2026-11-10)

User report: a project's spinner turned although its agent did nothing; and the AGENTS title could
show how many agents work.

- [x] **T46.1 Work, not typing, resizes or restarts** · S
  - AC: D38: a change of only the input line and below (Claude Code, Copilot, Codex, Gemini
    layouts), a resize of a quiet pane and its redraw, and a pane met for the first time are not
    work; a resize during work still is; a restarted watcher keeps the last one's times
    (`activity.json`); unit tests (`Typing`, the detector over ticks; fails without the change).
- [x] **T46.3 The time survives a restart** · XS (v0.41)
  - AC: a restarted watcher reads the panes' `@imux_state` first and writes only changes (the
    time next to an agent stayed "<1m" after every install); unit test.
- [x] **T46.2 The working count** · XS
  - AC: the AGENTS title shows a spinner and "N working" (all projects, not limited ones; the
    number alone below 30 columns; folded, "· panes"); nothing extra when none works; i18n en/tr;
    unit test.

## M44: File icons in the explorer (added 2026-11-10)

User request: make the Files view nicer, for example with the file types next to the names.

- [x] **T44.1 Icons by file type, folders, indent guides** · S
  - AC: D35, §9.3 "File icons in the explorer": an icon per entry (whole names, README /
    LICENSE, tests, extensions; folders open and closed), Seti's glyphs and colors with the
    editor's icons and an emoji otherwise, every icon of a theme the same width; faint indent
    guides; git colors and the selection unchanged; unit tests (the lookup, widths, a row in
    both themes) and the explorer e2e.

## M43: The Nerd Font comes with i-mux (added 2026-11-10)

User report: the Nerd Font does not work, and a new PC does not come with it. Cause: i-mux never
installed one (the README only named a Homebrew cask); under WSL the font must be in Windows,
where the terminal draws text, and neither Windows Terminal nor VS Code used one; auto-detection
could not see the terminal from WSL.

- [x] **T43.1 Install and set the font** · S
  - AC: `internal/nerdfont` (D34): Nerd Fonts' JetBrainsMono pinned with its SHA-256, four
    styles for the user alone on macOS, Linux and WSL (the Windows user's fonts and registry);
    Windows Terminal's and VS Code's font set with `internal/jsonc` (comments and formatting
    kept) and a backup; `imux font [install] [--yes] [--check]` asks first and never takes no
    answer for yes; icons become `nerd`; unit tests with fake Windows programs.
- [x] **T43.2 Offer it everywhere, see it from WSL** · S · deps: T43.1
  - AC: the installer offers it (`--yes`, `--no-font`, skipped when `--check` passes); Settings
    → Install the Nerd Font for the icons… (popup); `imux doctor` reports it; `auto` reads
    Windows Terminal's and the Windows user's VS Code fonts under WSL (`IMUX_WINDOWS_HOME`);
    e2e for the installer (a fake imux) and the Settings popup; README.

## M40: Project skills in the sidebar (added 2026-11-09)

User request: a Skills tab on the left to see and monitor the project's skills across agents, edit
them, and have the active LLM agent write or improve them.

- [x] **T40.1 Discovery, validation and cross-agent sharing** · S
  - AC: `internal/skills` (D32, §9.3 "Skills"): finds `<name>/SKILL.md` across `.agents/skills`,
    `.claude/skills`, `.github/skills`, `.opencode/skills`, `.agent/skills` and `.codex/skills`;
    parses YAML front matter and reports missing/invalid `name` or `description`; `Sync` links
    `.agents/skills/<name>` into `.claude/skills/<name>`; `Share` moves a single-agent skill into
    `.agents/skills/` and links it; `Create`, `WritePrompt` and `ImprovePrompt`; unit tests.
- [x] **T40.2 Skills view, menus and agent authoring** · S · deps: T40.1
  - AC: 🧩 **Skills** on the activity rail (`ViewSkills`, key `5`); **✨ Write with Agent…** and
    **➕** template creation; each skill shows its status (`●` / `⚠`), per-agent visibility badges
    (`✻▲◉◎▣`), and description or validation warning; skill menu (Open, View, Add to Agent,
    Improve with Agent, Share with all agents, Delete); unit and e2e tests; README.

## M42: One New skill button and dialog (added 2026-11-10)

User request: writing a skill was poor: a ✨ button and a ➕ next to it, and a tiny prompt in the
status line. One button should ask which agent writes the skill, then open a pane with that
agent, starting with i-mux's skill-writing prompt; a separate popup is fine.

- [x] **T42.1 The New skill dialog** · S
  - AC: `internal/skilldialog` (D33, §9.3 "Skills"): step 1 picks an agent for a new pane (the
    current pane's first; not installed ones cannot be chosen), the current pane's agent or a
    blank template, by arrows, letters or a click; step 2 is a wrapped text box (cursor keys,
    Home/End, Delete, Ctrl+W, Ctrl+U, bracketed paste and unbracketed newlines) or the template's
    name with its path and a taken-name warning; the sidebar's input parser learns Home, End,
    Delete, Ctrl+A/E/W and bracketed paste; unit tests.
- [x] **T42.2 One button, the agent in a new pane** · S · deps: T42.1
  - AC: the Skills view's single ✨ New skill… button (and the empty space's menu) opens the
    dialog in a popup sized to the client; `WritePrompt` puts the guide first and the description
    last (empty: the agent asks first, in the UI's language); `workspace.StartPrompt` opens the
    agent beside the target pane (below when narrow, in the "No agents" pane's place), named
    "new skill"; "this pane" pastes it there; the template is created and edited in the same
    popup; tmux's command-prompt is no longer used for skills; e2e with the fake agents; README.

## M62: Native Windows port on psmux (added 2026-11-11)

Removed in v0.50 (M65, D60).

- [x] **T62.1 Platform abstractions and psmux adapter** · L
  - AC: `internal/sysx`, `internal/winx`, `internal/pwshshim` and the `internal/tmux` psmux
    adapter (`%pane~session` routing across per-session psmux servers, PowerShell command lines,
    menus and popups); `install.ps1`, `scripts/build-psmux.ps1`, `scripts/build-windows.ps1`,
    `docs/WINDOWS.md`; unit tests pass on Linux, macOS and Windows (`ci.yml`).

---

## Testing strategy

### Unit tests (every package)

- **Synthetic fixtures only.**
  - Fixtures are hand-written or generated by builders in `internal/testutil`, using fake
    paths under `/home/test/...`.
  - Real session files are never copied, trimmed or "anonymized" into the repo.
  - `scripts/check-fixtures.sh` enforces this in CI (T0.9).
- **Per-format fixture matrix** (`testdata/<agent>/`):
  - minimal session, multi-turn with tools, compaction (Claude);
  - JSON vs JSONL (Gemini);
  - missing `events.jsonl` (Copilot); `event_msg` duplicates (Codex);
  - API error lines, chained handoff as first message;
  - Turkish and emoji text;
  - unknown line types, malformed lines, a truncated final line;
  - an empty file and a huge line.
- **Golden files** for handoff rendering, `tmux.conf` and `docs/CONFIG.md`, updated with `go test ./... -update`.
- **Property tests** for the handoff builder: budget limits, marker, valid UTF-8, determinism.
- **Fuzzing** (`go test -fuzz`) for each provider's `Load`, the reset-time parser, the tool summarizer
  and the tmux format parser. CI runs a 60 s `fuzz-short`; longer runs are manual. Any crash input is
  committed as a regression seed.
- **Fake clock and fake tmux runner** are injected through interfaces. No sleeps in unit tests.

### End-to-end tests (`go test -tags e2e ./e2e/...`)

- **Isolation:**
  - each test uses its own tmux socket (`IMUX_TMUX_SOCKET=imux-test-<rand>`);
  - its own `IMUX_HOME` and fake agent homes in a temp dir;
  - the server is killed in cleanup.
- **Fake agents** (`e2e/fakeagents/fake-{claude,gemini,copilot,codex}`, POSIX sh). Each one:
  - records its argv (NUL-separated) and selected env to `$IMUX_FAKE_LOG/<agent>-<n>.argv`;
  - optionally writes a synthetic session file into the fake agent home, so discovery and
    parsing run for real;
  - prints a scripted screen, e.g. `FAKE_SCRIPT="sleep 3; echo '5-hour limit reached ∙ resets 3pm'"`;
  - echoes stdin lines to a file (bus and paste tests);
  - exits with a configurable status after a configurable delay (pane-died tests).
- **Wiring:** config sets `agents.<x>.bin` to the fake scripts. `PATH` in e2e contains no real agent
  binaries; the harness fails the test if resolution ever returns a path outside `e2e/fakeagents`.
- **Assertions** use the tmux command recorder (`IMUX_TMUX_RECORD`), pane options (`show -p`),
  `capture-pane` output, and fake-agent argv logs.
- **Attached client** (menus, `ask` mode, Q24): a pty-backed `tmux attach` started by the test (a
  test-only pty helper, kept out of the main binary's dependencies).
- **UI input simulation** (T2.8d): the test writes bytes to that client's pty, exactly like a terminal would:
  - keys (`0x1c` for `Ctrl+\`, menu mnemonics, arrows, Enter);
  - SGR mouse press and release sequences at computed agent-bar or border coordinates.

  This exercises the real tmux bindings, menus and ranges end to end, without a real terminal emulator.
- **CI matrix:** ubuntu-latest (apt tmux) and macos-latest (brew tmux).

### Performance tests

- `go test -bench` for the JSONL reader, providers (64 MB generated fixture) and the handoff builder.
- `scripts/measure-watch.sh` for watcher RSS and CPU (§17), run before each release; results go in `docs/PERF.md`.
- A CI binary-size gate (< 15 MB).

### Manual tests (USER), never automated

Some things need real CLIs, real terminals or the user's quota: T1.16, T2.13, T5.6 (sandbox part)
and T6.1. They are explicit tasks, and their outcomes update ARCHITECTURE §20/§21.

### Never in tests

- launching `claude`, `gemini`, `copilot` or `codex`;
- network access;
- reading the developer's real `~/.claude`, `~/.gemini`, `~/.copilot`, `~/.codex` or `~/.imux`.
  Every test sets `HOME`, `IMUX_HOME`, `CLAUDE_CONFIG_DIR` and `CODEX_HOME` to temp dirs.
