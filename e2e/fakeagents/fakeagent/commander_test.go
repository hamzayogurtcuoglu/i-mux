package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain is also the server TestCommanderServer's fakes start: it says
// what it was given and answers each line.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "__commander-mcp" {
		fmt.Printf("probe=%s own=%s\n", os.Getenv("IMUX_PROBE"), os.Getenv("FAKE_OWN"))
		for sc := bufio.NewScanner(os.Stdin); sc.Scan(); {
			fmt.Println("got " + sc.Text())
			if sc.Text() == "end" {
				os.Exit(0)
			}
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestCommanderServer (T199.4): the fakes start the server that Claude's
// file and Codex's arguments name, on Windows too; Codex's gets the
// variables its arguments give and not the rest.
func TestCommanderServer(t *testing.T) {
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OWN", "mine")
	t.Setenv("IMUX_PROBE", "inherited")
	conf := filepath.Join(t.TempDir(), "commander", "mcp.json")
	_ = os.MkdirAll(filepath.Dir(conf), 0o755)
	if err := os.WriteFile(conf, []byte(`{"mcpServers":{"commander":{"type":"stdio","command":`+quote(self)+`,"args":["__commander-mcp"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		agent string
		args  []string
		want  string
	}{
		{"claude", []string{"--tools", "", "--mcp-config", conf}, "probe=inherited own=mine"},
		{"codex", []string{"-c", "mcp_servers.commander.command=" + quote(self), "-c", `mcp_servers.commander.env={A="1",IMUX_PROBE="C:\\a, \"b\"=c"}`}, `probe=C:\a, "b"=c own=`},
	} {
		log := t.TempDir()
		if err := commanderServer(log, c.agent, c.args); err != nil {
			t.Fatal(err)
		}
		appendLine(filepath.Join(log, "commander.calls"), "one")
		time.Sleep(60 * time.Millisecond)
		appendLine(filepath.Join(log, "commander.calls"), "end")
		want := c.want + "\ngot one\ngot end\n"
		var got string
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && got != want; time.Sleep(20 * time.Millisecond) {
			b, _ := os.ReadFile(filepath.Join(log, "commander.mcp"))
			got = strings.ReplaceAll(string(b), "\r\n", "\n")
		}
		if got != want {
			t.Errorf("%s: the server wrote %q, want %q", c.agent, got, want)
		}
	}
	log := t.TempDir()
	for agent, args := range map[string][]string{"claude": {"--mcp-config", "other.json"}, "codex": {"resume", "x"}} {
		if err := commanderServer(log, agent, args); err != nil || exists(filepath.Join(log, "commander.mcp")) {
			t.Errorf("an ordinary %s started a server (%v)", agent, err)
		}
	}
}
