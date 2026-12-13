//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// pluginEnv waits for a command of writePlugin's plugin to have written its
// variables and reads them.
func pluginEnv(h *H, cmd string) map[string]string {
	h.t.Helper()
	file := filepath.Join(h.Log, "plugin-"+cmd)
	var b []byte
	h.waitFor("plugin command "+cmd, 10*time.Second, func() bool {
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
	if log, err := os.ReadFile(filepath.Join(h.Homes.Imux, "plugin-data", "e2e", "log")); err != nil || !strings.Contains(string(log), "--- exit 0") {
		t.Errorf("the plugin's log: %v\n%s", err, log)
	}

	// Its key: prefix Y.
	c.Write(keyPrefix + "Y")
	if env := pluginEnv(h, "key"); env["IMUX_PANE"] != pane {
		t.Errorf("from the key: %v", env)
	}

	// A popup's command.
	h.mustImux("plugin", "run", "e2e", "pop", "--pane", pane, "--client", client)
	if env := pluginEnv(h, "pop"); env["IMUX_PANE"] != pane || env["IMUX_PLUGIN_ID"] != "e2e" {
		t.Errorf("in the popup: %v", env)
	}
}
