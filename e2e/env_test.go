//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// envSecret is the fake value of the test's environment: no engine command
// may carry it (D84).
const envSecret = "e2e-env-value-42"

// TestEnvironments (T89.5): an environment applied to an agent pane
// restarts the agent with it, resuming its conversation (after a question,
// unless --yes); a shell at its prompt gets it at once and the apply file
// deletes itself; removing it takes it away; a pane that runs another
// program is left alone; no value is ever on an engine command line.
func TestEnvironments(t *testing.T) {
	h := newH(t, "")
	testutil.WriteFile(t, filepath.Join(h.Homes.Imux, "env", "glm.env"), []byte("# test\nE2E_ENV_PROBE="+envSecret+"\nPATH=/nowhere\n"))
	if out := h.mustImux("env", "ls"); !strings.Contains(out, "glm\tE2E_ENV_PROBE") || strings.Contains(out, envSecret) {
		t.Fatalf("env ls %q", out)
	}

	pane := h.startSession("claude")
	first := h.run("claude", 1)
	claudeID := first[1]
	if env := h.runEnv("claude", 1); env["E2E_ENV_PROBE"] != "" {
		t.Fatalf("no environment yet: %v", env)
	}
	time.Sleep(1100 * time.Millisecond) // whole-second timestamps in the fakes

	// Without --yes an agent pane asks first: nothing restarts.
	_, _, _ = h.imux("env", "apply", "glm", "--pane", pane)
	h.noRun("claude", 2, 1500*time.Millisecond)
	if got := h.paneOpt(pane, "#{@imux_env}"); got != "" {
		t.Fatalf("applied before the answer: %q", got)
	}

	out := h.mustImux("env", "apply", "glm", "--pane", pane, "--yes")
	if !strings.Contains(out, "Claude restarted with 🔑 glm") {
		t.Fatalf("apply output %q", out)
	}
	argv := h.run("claude", 2)
	if len(argv) < 2 || argv[0] != "--resume" || argv[1] != claudeID {
		t.Fatalf("restart argv %q (want --resume %s)", argv, claudeID)
	}
	env := h.runEnv("claude", 2)
	if env["E2E_ENV_PROBE"] != envSecret || strings.HasPrefix(env["PATH"], "/nowhere") {
		t.Fatalf("restarted agent's environment %v", env)
	}
	if got := h.paneOpt(pane, "#{@imux_env}"); got != "glm" {
		t.Fatalf("@imux_env %q", got)
	}
	if border := h.paneOpt(pane, "#{T:pane-border-format}"); !strings.Contains(border, "🔑 glm") {
		t.Fatalf("border %q", border)
	}

	// A switch away and back keeps the pane's environment.
	h.mustImux("switch", "antigravity", "--pane", pane)
	h.run("antigravity", 1)
	if env := h.runEnv("antigravity", 1); env["E2E_ENV_PROBE"] != envSecret {
		t.Fatalf("switched agent's environment %v", env)
	}

	// A shell at its prompt gets it at once.
	shell := strings.TrimSpace(h.mustEngine("split-window", "-d", "-t", pane, "-P", "-F", "#{pane_id}", "sh"))
	h.waitFor("shell prompt", 5*time.Second, func() bool {
		cmd := h.paneOpt(shell, "#{pane_current_command}")
		return (cmd == "sh" || cmd == "bash") &&
			(strings.Contains(h.capture(shell), "$") || strings.Contains(h.capture(shell), "#"))
	})
	out = h.mustImux("env", "apply", "glm", "--pane", shell)
	if !strings.Contains(out, "glm applied to this shell") {
		t.Fatalf("shell apply output %q", out)
	}
	h.waitFor("apply file gone", 5*time.Second, func() bool {
		m, _ := filepath.Glob(filepath.Join(h.Homes.Imux, "env", ".apply-*"))
		return len(m) == 0
	})
	h.mustEngine("send-keys", "-t", shell, "echo probe=[$E2E_ENV_PROBE]", "Enter")
	h.waitFor("the shell has the variable", 5*time.Second, func() bool {
		return strings.Contains(h.capture(shell), "probe=["+envSecret+"]")
	})

	// Removing it from the shell unsets it.
	h.mustImux("env", "clear", "--pane", shell)
	h.waitFor("apply file gone", 5*time.Second, func() bool {
		m, _ := filepath.Glob(filepath.Join(h.Homes.Imux, "env", ".apply-*"))
		return len(m) == 0
	})
	h.mustEngine("send-keys", "-t", shell, "clear; echo cleared=[$E2E_ENV_PROBE]", "Enter")
	h.waitFor("the variable is gone", 5*time.Second, func() bool {
		return strings.Contains(h.capture(shell), "cleared=[]")
	})
	if got := h.paneOpt(shell, "#{@imux_env}"); got != "" {
		t.Fatalf("@imux_env after clear %q", got)
	}

	// Another program is left alone.
	busy := strings.TrimSpace(h.mustEngine("split-window", "-d", "-t", pane, "-P", "-F", "#{pane_id}", "sleep 600"))
	// Started with a command: busy, whether the engine shows "sleep" or the
	// "sh -c" that runs it.
	h.waitFor("sleep runs", 5*time.Second, func() bool { return h.paneOpt(busy, "#{pane_pid}") != "" })
	if _, _, err := h.imux("env", "apply", "glm", "--pane", busy); err == nil {
		t.Fatal("applying to a busy pane must fail")
	}
	if got := h.paneOpt(busy, "#{@imux_env}"); got != "" {
		t.Fatalf("busy pane got %q", got)
	}

	for _, r := range h.records() {
		if strings.Contains(strings.Join(r.Args, " "), envSecret) {
			t.Fatalf("a value on an engine command line: %q", r.Args)
		}
	}
}

// TestNewAgentWithEnv (T106.3, D101): Agents' + → Claude → 🔑 With glm… →
// Right starts Claude once, with the environment's variable, @imux_env and
// the border; a terminal split with --env has it at its prompt, and a
// conversation continued in a new pane with --env too; no value is ever on
// an engine command line.
func TestNewAgentWithEnv(t *testing.T) {
	h := newH(t, sidebarConfig)
	testutil.WriteFile(t, filepath.Join(h.Homes.Imux, "env", "glm.env"), []byte("E2E_ENV_PROBE="+envSecret+"\n"))
	pane, bar := h.startWithSidebar()
	claudeID := h.run("claude", 1)[1]
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)

	time.Sleep(500 * time.Millisecond)
	x, y := h.plusOf(bar, "AGENTS")
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "New agent with:", 5*time.Second)
	c.Write("c")
	c.waitScreenAfter(h, mark, "With glm", 5*time.Second)
	time.Sleep(200 * time.Millisecond)
	mark = c.Mark()
	c.Write("1")
	c.waitScreenAfter(h, mark, "Without glm", 5*time.Second)
	time.Sleep(200 * time.Millisecond)
	c.Write("r")
	h.run("claude", 2)
	if env := h.runEnv("claude", 2); env["E2E_ENV_PROBE"] != envSecret {
		t.Fatalf("the new Claude's environment %v", env)
	}
	newPane := ""
	h.waitFor("the new pane", 5*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_agent} #{@imux_env}"), "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[0] != pane && f[1] == "claude" && f[2] == "glm" {
				newPane = f[0]
			}
		}
		return newPane != ""
	})
	if border := h.paneOpt(newPane, "#{T:pane-border-format}"); !strings.Contains(border, "🔑 glm") {
		t.Fatalf("border %q", border)
	}
	if got := h.paneOpt(pane, "#{@imux_env}"); got != "" {
		t.Fatalf("the first pane got %q", got)
	}
	h.noRun("claude", 3, 1500*time.Millisecond) // started once, not restarted

	// A terminal with it: its shell has the variable at its prompt.
	h.mustEngine("set-option", "-g", "default-shell", posixShell())
	shell := strings.TrimSpace(h.mustImux("split", "shell", "-v", "--env", "glm", "--pane", pane))
	if got := h.paneOpt(shell, "#{@imux_env}"); got != "glm" {
		t.Fatalf("terminal %q: @imux_env %q", shell, got)
	}
	h.waitFor("the terminal's prompt", 10*time.Second, func() bool {
		return strings.ContainsAny(h.capture(shell), "$#")
	})
	h.mustEngine("send-keys", "-t", shell, "echo probe=[$E2E_ENV_PROBE]", "Enter")
	h.waitFor("the terminal has the variable", 10*time.Second, func() bool {
		return strings.Contains(h.capture(shell), "probe=["+envSecret+"]")
	})

	// A conversation continued in a new pane, with it.
	h.mustImux("split", "claude", "-h", "--from-session", "claude:"+claudeID, "--env", "glm", "--pane", pane)
	if argv := h.run("claude", 3); !strings.Contains(strings.Join(argv, " "), claudeID) {
		t.Fatalf("continued argv %q", argv)
	}
	if env := h.runEnv("claude", 3); env["E2E_ENV_PROBE"] != envSecret {
		t.Fatalf("the continued Claude's environment %v", env)
	}

	for _, r := range h.records() {
		if strings.Contains(strings.Join(r.Args, " "), envSecret) {
			t.Fatalf("a value on an engine command line: %q", r.Args)
		}
	}
}

// TestWorktreeEnvFromAPane (D101): `imux worktree new --env` typed in a
// pane (the engine socket variable and the pane id of a shell pane) starts the new project's agent
// with the environment and gives its own pane the agent's options and
// @imux_env; the panes of the window it ran in get none of them:
// new-session -d leaves that window current, so the options name the new
// session's pane.
func TestWorktreeEnvFromAPane(t *testing.T) {
	h := newH(t, "")
	p := h.Homes.Project
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", p}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t",
			"GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	testutil.WriteFile(t, filepath.Join(p, "README.md"), []byte("hi\n"))
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "first")
	testutil.WriteFile(t, filepath.Join(h.Homes.Imux, "env", "glm.env"), []byte("E2E_ENV_PROBE="+envSecret+"\n"))
	pane := h.startSession("claude")
	h.run("claude", 1)
	h.attach(120, 30)
	shell := strings.TrimSpace(h.mustEngine("split-window", "-d", "-t", pane, "-P", "-F", "#{pane_id}", "sh"))
	inside := []string{engine.EnvSocket + "=" + strings.TrimSpace(h.mustEngine("display-message", "-p", "#{socket_path},#{pid},0")), engine.EnvPane + "=" + shell}
	if out, errOut, err := h.imuxEnv(inside, "worktree", "new", "fix-env", "claude", "--env", "glm"); err != nil {
		t.Fatalf("worktree new: %v\n%s%s", err, out, errOut)
	}
	h.run("claude", 2)
	if env := h.runEnv("claude", 2); env["E2E_ENV_PROBE"] != envSecret {
		t.Fatalf("the worktree's Claude: %v", env)
	}
	if got := h.paneOpt(shell, "#{@imux_agent}|#{@imux_env}|#{@imux_label}"); got != "||" {
		t.Fatalf("the pane the command ran in got %q", got)
	}
	if got := h.paneOpt(pane, "#{@imux_env}"); got != "" {
		t.Fatalf("the agent beside it got @imux_env %q", got)
	}
	found, where := "", ""
	h.waitFor("the worktree's pane", 5*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}|#{@imux_agent}|#{@imux_env}|#{session_path}"), "\n") {
			if f := strings.Split(l, "|"); len(f) == 4 && f[1] == "claude" && f[2] == "glm" && strings.HasSuffix(filepath.ToSlash(f[3]), "/fix-env") {
				found = f[0]
				where = f[3]
			}
		}
		return found != ""
	})
	// The worktree is the test's project's, not one of the repository the tests run in (T210.2).
	want, err := os.Stat(filepath.Join(p+".worktrees", "fix-env"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.Stat(where); err != nil || !os.SameFile(got, want) {
		t.Fatalf("the worktree is %s, want the project's (%v)", where, err)
	}
}

// TestEnvNewPopup (T89.7): the Env view's + opens the New environment
// dialog in a popup in the middle of the client: what is typed shows as
// the name it makes; Enter writes the file and opens it in the editor in
// that popup, on the line under its template, and the view lists it. A
// taken name is refused, and Esc closes the dialog making nothing.
func TestEnvNewPopup(t *testing.T) {
	ed := filepath.Join(t.TempDir(), "fake-editor")
	testutil.WriteFile(t, ed, []byte("#!/bin/sh\necho \"EDIT $1 $(basename \"$2\")\"\nread x\n"))
	if err := os.Chmod(ed, 0o755); err != nil {
		t.Fatal(err)
	}
	h := newH(t, "editor = "+tomlStr(ed)+"\n"+sidebarConfig)
	_, bar := h.startWithSidebar()
	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.mustEngine("set-option", "-w", "-t", bar, "@imux_view", "env")
	_, _, _ = h.imux("__sidebar", "--signal")
	h.rowOf(bar, "New environment…")

	open := func() {
		t.Helper()
		time.Sleep(400 * time.Millisecond)
		x, y := h.buttonOf(bar, "ENV", "➕")
		mark := c.Mark()
		c.Click(0, x+1, y)
		c.waitScreenAfter(h, mark, "e.g. glm, work, proxy", 5*time.Second)
		time.Sleep(200 * time.Millisecond)
	}
	// closed waits for the dialog's process to end. version 3.3+ holds a lone
	// Esc 500 ms while a client has not answered its DA queries (this pty
	// never does): a click before then would reach the popup with it.
	closed := func() {
		t.Helper()
		h.waitFor("the dialog closed", 5*time.Second, func() bool {
			out, err := exec.Command("ps", "-A", "-o", "args=").Output()
			return err == nil && !strings.Contains(string(out), "env new --client "+client)
		})
	}
	file := filepath.Join(h.Homes.Imux, "env", "glm-coding.env")

	open()
	mark := c.Mark()
	c.Write("GLM Coding")
	c.waitScreenAfter(h, mark, "~/.imux/env/glm-coding.env", 5*time.Second)
	mark = c.Mark()
	c.Write("\r")
	h.waitFor("the new file", 5*time.Second, func() bool {
		_, err := os.Stat(file)
		return err == nil
	})
	text := h.readFile(file)
	c.waitScreenAfter(h, mark, "EDIT +"+strconv.Itoa(strings.Count(text, "\n")+1)+" glm-coding.env", 5*time.Second)
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 || !strings.Contains(text, "# ANTHROPIC_BASE_URL=") {
		t.Fatalf("file %v %v:\n%s", fi, err, text)
	}
	c.Write("\r")
	closed()
	h.rowOf(bar, "glm-coding")

	// The same name again: refused; Esc closes.
	open()
	mark = c.Mark()
	c.Write("glm-coding")
	c.waitScreenAfter(h, mark, "An environment named glm-coding already exists", 5*time.Second)
	mark = c.Mark()
	c.Write("\r")
	time.Sleep(500 * time.Millisecond)
	if strings.Contains(stripANSI(c.Output()[mark:]), "EDIT ") {
		t.Fatal("a taken name opened the editor")
	}
	c.Write("\x1b")
	closed()

	// Esc with a name typed makes nothing.
	open()
	c.Write("scratch")
	time.Sleep(300 * time.Millisecond)
	c.Write("\x1b")
	closed()
	if _, err := os.Stat(filepath.Join(h.Homes.Imux, "env", "scratch.env")); err == nil {
		t.Fatal("Esc made an environment")
	}

	popups := 0
	for _, r := range h.records() {
		a := strings.Join(r.Args, " ")
		if strings.Contains(a, "command-prompt") {
			t.Fatalf("a command prompt: %q", r.Args)
		}
		if strings.Contains(a, "display-popup") && strings.Contains(a, "-w 78 -h 22 -x C -y C") && strings.Contains(a, "env new") {
			popups++
		}
	}
	if popups != 3 {
		t.Fatalf("%d New environment popups, want 3", popups)
	}
}
