//go:build e2e

package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// writePlugin links a synthetic plugin whose commands write their IMUX_
// variables to files under h.Log: "menu" (background), "key" (background,
// on prefix Y) and "pop" (in a popup). It returns its folder.
func writePlugin(h *H) string {
	h.t.Helper()
	dir := filepath.Join(h.Homes.Root, "plugins-src", "e2e")
	testutil.WriteFile(h.t, filepath.Join(dir, "write.sh"), []byte("env | grep '^IMUX_' > \"$1.tmp\"\nmv \"$1.tmp\" \"$1\"\n"))
	var cmds strings.Builder
	for _, c := range []struct{ id, title, key, in string }{
		{"menu", "Write from the menu", "", "background"},
		{"key", "Write from a key", "Y", "background"},
		{"pop", "Write in a popup", "", "popup"},
	} {
		fmt.Fprintf(&cmds, "\n[[command]]\nid = %q\ntitle = %q\nin = %q\n", c.id, c.title, c.in)
		if c.key != "" {
			fmt.Fprintf(&cmds, "key = %q\n", c.key)
		}
		fmt.Fprintf(&cmds, "run = [%s, \"${IMUX_PLUGIN_DIR}/write.sh\", %s]\n", tomlStr(posixShell()), tomlStr(filepath.Join(h.Log, "plugin-"+c.id)))
	}
	testutil.WriteFile(h.t, filepath.Join(dir, "imux-plugin.toml"), []byte("id = \"e2e\"\nname = \"E2E\"\nversion = \"1.0.0\"\n"+cmds.String()))
	h.mustImux("plugin", "link", dir)
	return dir
}

// pressUntil types keys until cond holds. A popup closes a moment after its
// program ends, on Windows up to seconds later, and keys typed before that
// go to it: each try waits a while for cond before the keys are typed again.
func pressUntil(h *H, c *Client, keys, what string, cond func() bool) {
	h.t.Helper()
	try := scaled(6 * time.Second)
	h.waitFor(what, 40*time.Second, func() bool {
		c.Write(keys)
		for end := time.Now().Add(try); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return false
	})
}

// pluginEnv waits for a command of writePlugin's plugin to have written its
// variables and reads them.
func pluginEnv(h *H, cmd string) map[string]string {
	h.t.Helper()
	return pluginEnvFile(h, filepath.Join(h.Log, "plugin-"+cmd), 10*time.Second)
}

// TestPluginCommands (D190, T166.3): a linked plugin's command runs from the
// pane menu's Plugins… Quick Pick and from its key after the prefix, for the
// pane, with D190's variables; a popup's command runs in a popup.
func TestPluginCommands(t *testing.T) {
	h := newH(t, "")
	pane := h.startSession("claude")
	h.run("claude", 1)
	dir := writePlugin(h)
	session := strings.TrimSpace(h.paneOpt(pane, "#{session_name}"))
	c, client := h.attach(uiCols, uiRows)
	c.waitScreen(h, "fake claude ready", 5*time.Second)

	// The menu's Plugins…, its Quick Pick, the command typed and Enter.
	c.openWith(h, keyCtrlBackslash, "Plugins…")
	mark := c.Mark()
	c.Write("i")
	c.waitScreenAfter(h, mark, "Write from the menu", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	c.Write("from the menu")
	time.Sleep(400 * time.Millisecond)
	c.Write("\r")
	env := pluginEnv(h, "menu")
	for k, want := range map[string]string{
		"IMUX_PLUGIN_ID": "e2e", "IMUX_PANE": pane, "IMUX_SESSION": session, "IMUX_PROJECT": h.Homes.Project,
		"IMUX_PLUGIN_DIR": dir, "IMUX_PLUGIN_DATA": filepath.Join(h.Homes.Imux, "plugin-data", "e2e"),
	} {
		if env[k] != want {
			t.Errorf("%s = %q, want %q (all: %v)", k, env[k], want, env)
		}
	}
	if !strings.HasPrefix(filepath.Base(env["IMUX_BIN"]), "imux") {
		t.Errorf("IMUX_BIN = %q", env["IMUX_BIN"])
	}
	// The log says how the run ended once the process is gone, which can
	// come a while after it wrote its file (on Windows).
	h.waitSeen("the plugin's log to say the run ended well", 10*time.Second, func() (bool, string) {
		log, err := os.ReadFile(filepath.Join(h.Homes.Imux, "plugin-data", "e2e", "log"))
		return err == nil && strings.Contains(string(log), "--- exit 0"), string(log)
	})

	// Its key: prefix Y, once the Quick Pick's popup has closed.
	pressUntil(h, c, keyPrefix+"Y", "the key's command", func() bool {
		_, err := os.Stat(filepath.Join(h.Log, "plugin-key"))
		return err == nil
	})
	if env := pluginEnv(h, "key"); env["IMUX_PANE"] != pane {
		t.Errorf("from the key: %v", env)
	}

	// A popup's command.
	h.mustImux("plugin", "run", "e2e", "pop", "--pane", pane, "--client", client)
	if env := pluginEnv(h, "pop"); env["IMUX_PANE"] != pane || env["IMUX_PLUGIN_ID"] != "e2e" {
		t.Errorf("in the popup: %v", env)
	}
}

// TestPluginEvents (D190, T166.4): the watcher runs a linked plugin's
// entries: agent.done when the fake agent's turn of 13 s ends, then
// agent.needs_you when it asks, project.open for a project opened after,
// each with the event as JSON on stdin and D190's variables.
func TestPluginEvents(t *testing.T) {
	h := newH(t, "")
	dir := filepath.Join(h.Homes.Root, "plugins-src", "ev")
	testutil.WriteFile(t, filepath.Join(dir, "on.sh"), []byte("cat > \"$1.json\"\nenv | grep '^IMUX_' > \"$1.tmp\"\nmv \"$1.tmp\" \"$1\"\n"))
	var on strings.Builder
	for _, ev := range []string{"agent.done", "agent.needs_you", "project.open"} {
		fmt.Fprintf(&on, "\n[[on]]\nevent = %q\nrun = [%s, \"${IMUX_PLUGIN_DIR}/on.sh\", %s]\n", ev, tomlStr(posixShell()), tomlStr(filepath.Join(h.Log, "on-"+ev)))
	}
	testutil.WriteFile(t, filepath.Join(dir, "imux-plugin.toml"), []byte("id = \"ev\"\nname = \"Ev\"\nversion = \"1.0.0\"\n"+on.String()))
	h.mustImux("plugin", "link", dir) // before the watcher starts: it watches the detached session for it
	h.control("claude", workThenAsk)
	pane := h.startSession("claude")
	h.run("claude", 1)
	read := func(ev string) (map[string]string, string) {
		h.t.Helper()
		env := pluginEnvFile(h, filepath.Join(h.Log, "on-"+ev), 40*time.Second)
		b, _ := os.ReadFile(filepath.Join(h.Log, "on-"+ev+".json"))
		return env, string(b)
	}
	env, js := read("agent.done")
	if env["IMUX_PANE"] != pane || env["IMUX_PLUGIN_ID"] != "ev" || env["IMUX_PROJECT"] != h.Homes.Project {
		t.Errorf("agent.done's variables: %v", env)
	}
	for _, want := range []string{`"kind":"agent.done"`, `"pane":"` + pane + `"`, `"agent":"claude"`, `"project":` + tomlStr(h.Homes.Project)} {
		if !strings.Contains(js, want) {
			t.Errorf("agent.done's stdin lacks %s: %s", want, js)
		}
	}
	if _, js := read("agent.needs_you"); !strings.Contains(js, `"kind":"agent.needs_you"`) {
		t.Errorf("agent.needs_you's stdin: %s", js)
	}
	other := filepath.Join(h.Homes.Home, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	h.mustImux("open", other, "-d")
	if _, js := read("project.open"); !strings.Contains(js, `"kind":"project.open"`) || !strings.Contains(js, `"project":`+tomlStr(other)) {
		t.Errorf("project.open's stdin: %s", js)
	}
}

// pluginEnvFile waits for file, written by a plugin, and reads its KEY=value lines.
func pluginEnvFile(h *H, file string, timeout time.Duration) map[string]string {
	h.t.Helper()
	var b []byte
	h.waitFor(filepath.Base(file), timeout, func() bool {
		var err error
		b, err = os.ReadFile(file)
		return err == nil
	})
	env := map[string]string{}
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			env[k] = v
		}
	}
	return env
}

// TestPluginChooseAndEdit (D190, T166.5): imux choose shows stdin's lines in
// a popup command's own terminal, and for a command in the background in a
// popup on its pane's window, and prints the line chosen; imux edit opens a
// file in i-mux's editor beside the agent, at its line.
func TestPluginChooseAndEdit(t *testing.T) {
	h := newH(t, "")
	t.Setenv("EDITOR", "vi") // not an editor chosen: files open in i-mux's
	t.Setenv("VISUAL", "")
	pane := h.startSession("claude")
	h.run("claude", 1)
	dir := filepath.Join(h.Homes.Root, "plugins-src", "pick")
	testutil.WriteFile(t, filepath.Join(dir, "pick.sh"), []byte(`printf 'alpha\nbeta\ngamma\n' | "$IMUX_BIN" choose --title "$2" > "$1.tmp"
echo "exit=$?" >> "$1.tmp"
mv "$1.tmp" "$1"
`))
	manifest := "id = \"pick\"\nname = \"Pick\"\nversion = \"1.0.0\"\n"
	for _, c := range []struct{ id, in, key, title string }{
		{"pop", "popup", "", "Choose in the popup"},
		{"bg", "background", "Y", "Choose from the background"},
	} {
		manifest += fmt.Sprintf("\n[[command]]\nid = %q\ntitle = %q\nin = %q\n", c.id, c.title, c.in)
		if c.key != "" {
			manifest += fmt.Sprintf("key = %q\n", c.key)
		}
		manifest += fmt.Sprintf("run = [%s, \"${IMUX_PLUGIN_DIR}/pick.sh\", %s, %q]\n", tomlStr(posixShell()), tomlStr(filepath.Join(h.Log, "chose-"+c.id)), c.title)
	}
	testutil.WriteFile(t, filepath.Join(dir, "imux-plugin.toml"), []byte(manifest))
	h.mustImux("plugin", "link", dir)
	c, client := h.attach(uiCols, uiRows)
	c.waitScreen(h, "fake claude ready", 5*time.Second)
	chose := func(id string) string {
		h.t.Helper()
		f := filepath.Join(h.Log, "chose-"+id)
		h.waitFor(filepath.Base(f), 15*time.Second, func() bool {
			_, err := os.Stat(f)
			return err == nil
		})
		return strings.ReplaceAll(h.readFile(f), "\r", "")
	}
	// pick starts a command, waits for its Quick Pick and chooses by typing.
	pick := func(start func(), title, typed string) {
		h.t.Helper()
		mark := c.Mark()
		start()
		c.waitScreenAfter(h, mark, title, 10*time.Second)
		time.Sleep(300 * time.Millisecond)
		c.Write(typed)
		time.Sleep(400 * time.Millisecond)
		c.Write("\r")
	}

	// In the popup command's own terminal.
	pick(func() { h.mustImux("plugin", "run", "pick", "pop", "--pane", pane, "--client", client) }, "Choose in the popup", "bet")
	if got := chose("pop"); got != "beta\nexit=0\n" {
		t.Errorf("in the popup: %q", got)
	}

	// From the background (its key), a popup on the pane's window, once the
	// popup command's popup has closed: until then the key goes to it, or
	// the command's popup is refused over it (exit=1, written at once).
	mark := c.Mark()
	pressUntil(h, c, keyPrefix+"Y", "the background command's Quick Pick", func() bool {
		return strings.Contains(stripANSI(c.Output()[mark:]), "Choose from the background")
	})
	os.Remove(filepath.Join(h.Log, "chose-bg")) // a refused try's: this one writes after the choice
	time.Sleep(300 * time.Millisecond)
	c.Write("gam")
	time.Sleep(400 * time.Millisecond)
	c.Write("\r")
	if got := chose("bg"); got != "gamma\nexit=0\n" {
		t.Errorf("from the background: %q", got)
	}

	// imux edit: i-mux's editor beside the agent, at the line.
	notes := filepath.Join(h.Homes.Project, "notes.txt")
	testutil.WriteFile(t, notes, []byte("one\ntwo\nthree\n"))
	h.mustImux("edit", notes, "--line", "3", "--pane", pane)
	ed := ""
	h.waitFor("the editor pane", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
				ed = f[0]
			}
		}
		return ed != ""
	})
	h.waitFor("notes.txt at line 3", 10*time.Second, func() bool {
		s := h.screen(ed)
		return strings.Contains(s, "notes.txt") && strings.Contains(s, "three") && strings.Contains(s, "Ln 3")
	})
}

// TestPluginsView (D192, T166.6): the Plugins view (📦 on the rail) finds a
// plugin on GitHub (a fake one), its click opens the dialog with what it
// runs, Install installs it: INSTALLED shows it, the Plugins… Quick Pick
// has its command; its right-click menu's Remove…, asked, removes it.
func TestPluginsView(t *testing.T) {
	g := plugintest.New(t)
	g.Push("acme", "hello", "main", map[string]plugintest.File{"imux-plugin.toml": {Body: fmt.Sprintf(
		"id = \"hello\"\nname = \"Hello\"\nversion = \"1.2.0\"\ndescription = \"Greets the agent\"\n\n[[command]]\nid = \"greet\"\ntitle = \"Greet the agent\"\nin = \"background\"\nrun = [%s, \"-c\", \"exit 0\"]\n",
		tomlStr(posixShell()))}})
	g.Describe("acme", "hello", "Greets the agent", 12)
	t.Setenv("IMUX_PLUGIN_GITHUB", g.URL) // the sidebars and imux plugin ask it
	h := newH(t, sidebarConfig)
	pane, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	time.Sleep(500 * time.Millisecond)

	x, y := h.rowOf(bar, "📦")
	c.Click(0, x, y)
	h.rowOf(bar, "INSTALLED 0")
	x, y = h.rowOf(bar, "acme/hello")
	if l := h.lineOf(bar, "acme/hello"); !strings.Contains(l, "★ 12") {
		t.Errorf("DISCOVER row %q", l)
	}
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "runs as you", 15*time.Second)
	for _, want := range []string{"Hello 1.2.0 (hello)", "Greet the agent", "Install"} {
		if !strings.Contains(stripANSI(c.Output()[mark:]), want) {
			t.Errorf("the dialog lacks %q", want)
		}
	}
	c.Write("\r") // Install has the focus
	c.waitScreenAfter(h, mark, "Installed Hello 1.2.0.", 15*time.Second)
	time.Sleep(200 * time.Millisecond)
	c.Write("\r") // Close
	h.rowOf(bar, "INSTALLED 1")
	h.rowOf(bar, "✓ installed")
	if out := h.mustImux("plugin", "list"); !strings.Contains(out, "hello") || !strings.Contains(out, "acme/hello@") {
		t.Errorf("plugin list: %q", out)
	}
	mark = c.Mark()
	h.mustImux("__menu", "--plugins", "--pane", pane, "--client", client)
	c.waitScreenAfter(h, mark, "Greet the agent", 10*time.Second)
	c.Write("\x1b")
	time.Sleep(500 * time.Millisecond)

	// Its right-click: Remove…, asked first.
	x, y = h.rowOf(bar, "Hello 1.2.0")
	mark = c.Mark()
	c.Click(2, x, y)
	c.waitScreenAfter(h, mark, "Remove…", 10*time.Second)
	time.Sleep(300 * time.Millisecond)
	c.Write("x")
	c.waitScreenAfter(h, mark, "Remove plugin hello?", 10*time.Second)
	time.Sleep(300 * time.Millisecond)
	c.Write("y")
	h.rowOf(bar, "INSTALLED 0")
	if out := h.mustImux("plugin", "list"); strings.Contains(out, "acme/hello") {
		t.Errorf("still listed: %q", out)
	}
}

// TestPluginsViewCollection (D196, T169.1): a collection on GitHub (a fake
// one) shows each of its plugins as a row of its own in DISCOVER; a row's
// click opens that plugin's dialog, and Install installs it from its
// folder.
func TestPluginsViewCollection(t *testing.T) {
	g := plugintest.New(t)
	man := func(id, name, desc string) plugintest.File {
		return plugintest.File{Body: fmt.Sprintf(
			"id = \"%s\"\nname = \"%s\"\nversion = \"0.3.0\"\ndescription = \"%s\"\n\n[[command]]\nid = \"go\"\ntitle = \"%s now\"\nin = \"background\"\nrun = [%s, \"-c\", \"exit 0\"]\n",
			id, name, desc, name, tomlStr(posixShell()))}
	}
	g.Push("ann", "kit", "main", map[string]plugintest.File{
		"README.md":              {Body: "# kit"},
		"greet/imux-plugin.toml": man("greet", "Greet", "Greets the agent"),
		"tidy/imux-plugin.toml":  man("tidy", "Tidy", "Tidies the project"),
	})
	g.Describe("ann", "kit", "Ann's plugins", 7, "imux-plugin", "imux-plugin-collection")
	t.Setenv("IMUX_PLUGIN_GITHUB", g.URL) // the sidebars and imux plugin ask it
	h := newH(t, sidebarConfig)
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	time.Sleep(500 * time.Millisecond)

	x, y := h.rowOf(bar, "📦")
	c.Click(0, x, y)
	h.rowOf(bar, "Tidies the project")
	x, y = h.rowOf(bar, "ann/kit/greet")
	if l := h.lineOf(bar, "ann/kit/greet"); !strings.Contains(l, "★ 7") {
		t.Errorf("DISCOVER row %q", l)
	}
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "runs as you", 15*time.Second)
	if !strings.Contains(stripANSI(c.Output()[mark:]), "Greet 0.3.0 (greet)") {
		t.Errorf("the dialog: %q", stripANSI(c.Output()[mark:]))
	}
	c.Write("\r") // Install has the focus
	c.waitScreenAfter(h, mark, "Installed Greet 0.3.0.", 15*time.Second)
	time.Sleep(200 * time.Millisecond)
	c.Write("\r") // Close
	h.rowOf(bar, "INSTALLED 1")
	if out := h.mustImux("plugin", "list"); !strings.Contains(out, "greet") || !strings.Contains(out, "ann/kit/greet@") || strings.Contains(out, "tidy") {
		t.Errorf("plugin list: %q", out)
	}
}

// TestPluginRunHere (D200, T173.6): a command in here, run by an agent from
// its pane, gets the arguments after --, the caller's pane as IMUX_PANE and
// its output and exit status back.
func TestPluginRunHere(t *testing.T) {
	h := newH(t, "")
	pane := h.startSession("claude")
	h.run("claude", 1)
	dir := filepath.Join(h.Homes.Root, "plugins-src", "here")
	testutil.WriteFile(t, filepath.Join(dir, "say.sh"), []byte("echo \"args=$*\"\necho \"pane=$IMUX_PANE agent=$IMUX_AGENT\"\nexit 3\n"))
	testutil.WriteFile(t, filepath.Join(dir, "imux-plugin.toml"), []byte(fmt.Sprintf(
		"id = \"here\"\nname = \"Here\"\nversion = \"1.0.0\"\n\n[[command]]\nid = \"agent\"\ntitle = \"For agents\"\nin = \"here\"\nrun = [%s, \"${IMUX_PLUGIN_DIR}/say.sh\", \"first\"]\n",
		tomlStr(posixShell()))))
	h.mustImux("plugin", "link", dir)
	out, errOut, err := h.imuxEnv(append(h.inside(pane), "IMUX_AGENT=claude"), "plugin", "run", "here", "agent", "--", "click", "-x", "two words")
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 {
		t.Fatalf("%v, want exit 3: %q %q", err, out, errOut)
	}
	if !strings.Contains(out, "args=first click -x two words") || !strings.Contains(out, "pane="+pane+" agent=\n") {
		t.Errorf("the command printed %q (stderr %q)", out, errOut)
	}
	if strings.Contains(errOut, "imux:") {
		t.Errorf("i-mux added to its exit: %q", errOut)
	}
}

// TestMCPPluginTool (D202): a plugin's here command is a tool of `imux mcp
// serve`, run for the agent's pane with the words given; its popup command
// is not one.
func TestMCPPluginTool(t *testing.T) {
	h := newH(t, "")
	pane := h.startSession("claude")
	h.run("claude", 1)
	dir := filepath.Join(h.Homes.Root, "plugins-src", "web")
	testutil.WriteFile(t, filepath.Join(dir, "say.sh"), []byte("echo \"args=$*\"\necho \"pane=$IMUX_PANE\"\n"))
	testutil.WriteFile(t, filepath.Join(dir, "imux-plugin.toml"), []byte(fmt.Sprintf(
		"id = \"web\"\nname = \"Web\"\nversion = \"1.0.0\"\ndescription = \"A browser\"\n\n"+
			"[[command]]\nid = \"agent\"\ntitle = \"Drive it\"\nin = \"here\"\nrun = [%[1]s, \"${IMUX_PLUGIN_DIR}/say.sh\", \"first\"]\n\n"+
			"[[command]]\nid = \"show\"\ntitle = \"Show it\"\nrun = [%[1]s, \"${IMUX_PLUGIN_DIR}/say.sh\"]\n",
		tomlStr(posixShell()))))
	h.mustImux("plugin", "link", dir)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"web_agent","arguments":{"args":["click","two words"]}}}`,
	}, "\n") + "\n"
	cmd := exec.Command(h.Bin, "mcp", "serve")
	cmd.Dir = h.Homes.Project
	cmd.Env = append(os.Environ(), h.inside(pane)...)
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("mcp serve: %v\n%s", err, out)
	}
	var names, text string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var m struct {
			ID     int `json:"id"`
			Result struct {
				Tools   []struct{ Name string } `json:"tools"`
				Content []struct{ Text string } `json:"content"`
				IsError bool                    `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not JSON: %s", l)
		}
		switch m.ID {
		case 2:
			for _, tl := range m.Result.Tools {
				names += tl.Name + " "
			}
		case 3:
			if len(m.Result.Content) == 1 && !m.Result.IsError {
				text = m.Result.Content[0].Text
			}
		}
	}
	if !strings.Contains(names, "web_agent ") || strings.Contains(names, "web_show") {
		t.Errorf("tools: %s", names)
	}
	if !strings.Contains(text, "args=first click two words") || !strings.Contains(text, "pane="+pane) {
		t.Errorf("web_agent: %q\n%s", text, out)
	}
}
