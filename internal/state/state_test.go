package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

const helperEnv = "IMUX_STATE_TEST_HELPER"

func TestMain(m *testing.M) {
	if id := os.Getenv(helperEnv); id != "" {
		n, _ := strconv.Atoi(os.Getenv("IMUX_STATE_TEST_N"))
		for i := 0; i < n; i++ {
			err := Update(func(s *State) error {
				s.SetNotice(fmt.Sprintf("p%s-%d", id, i))
				return nil
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestConcurrentWritersLoseNothing(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	const procs, n = 2, 60
	var cmds []*exec.Cmd
	for p := 0; p < procs; p++ {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), helperEnv+"="+strconv.Itoa(p), "IMUX_STATE_TEST_N="+strconv.Itoa(n))
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for _, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(paths.State())
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(b) {
		t.Fatalf("corrupt JSON: %s", b)
	}
	s, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Notices) != procs*n {
		t.Fatalf("lost updates: %d notices, want %d", len(s.Notices), procs*n)
	}
}

func TestUnknownFieldsSurvive(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	if err := paths.EnsureDir(paths.Home()); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":1,"future_thing":{"a":[1,2]},"limits":{},"zzz":"keep"}`
	if err := os.WriteFile(paths.State(), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Update(func(s *State) error {
		s.SetBin("claude", &Bin{Path: "/x/claude", PathEnv: "/x"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(paths.State())
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var ft bytes.Buffer
	_ = json.Compact(&ft, m["future_thing"])
	if string(m["zzz"]) != `"keep"` || !strings.Contains(ft.String(), "[1,2]") {
		t.Fatalf("unknown fields lost: %s", b)
	}
	if string(m["version"]) != "1" {
		t.Fatalf("version missing: %s", b)
	}
	s, _ := Read()
	if s.Bins["claude"].Path != "/x/claude" {
		t.Fatal("typed field lost")
	}
}

func TestReadMissingAndCorrupt(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	s, err := Read()
	if err != nil || s.Version != SchemaVersion {
		t.Fatalf("%v %+v", err, s)
	}
	_ = paths.EnsureDir(paths.Home())
	_ = os.WriteFile(paths.State(), []byte("{not json"), 0o600)
	s, err = Read()
	if err != nil || s.Version != SchemaVersion {
		t.Fatalf("corrupt file should yield an empty state: %v %+v", err, s)
	}
}

// TestBrokenKeptAside (D177): an unreadable state.json is copied aside
// before an update replaces it; a good one, or none, leaves no copy.
func TestBrokenKeptAside(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	_ = paths.EnsureDir(paths.Home())
	broken := paths.State() + ".broken"
	if err := Update(func(s *State) error { s.Pin("a"); return nil }); err != nil {
		t.Fatal(err)
	}
	if err := Update(func(s *State) error { s.Pin("b"); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(broken); !os.IsNotExist(err) {
		t.Fatalf("a copy of a good file: %v", err)
	}
	bad := []byte(`{"version": 1, "pinned": ["mine"`)
	_ = os.WriteFile(paths.State(), bad, 0o600)
	if err := Update(func(s *State) error { s.Pin("c"); return nil }); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(broken); err != nil || string(b) != string(bad) {
		t.Fatalf("the broken file not kept: %q %v", b, err)
	}
	if s, _ := Read(); !s.IsPinned("c") || s.IsPinned("mine") {
		t.Fatalf("after: %+v", s)
	}
}

func TestLimitsExpire(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	s := &State{}
	s.SetLimit("claude", &Limit{At: now, ExpiresAt: now.Add(time.Hour)})
	s.SetLimit("codex", &Limit{At: now, ExpiresAt: now.Add(-time.Minute)})
	if s.ActiveLimit("claude", now) == nil || s.ActiveLimit("codex", now) != nil {
		t.Fatal("ActiveLimit wrong")
	}
	if !s.DropExpired(now) || len(s.Limits) != 1 {
		t.Fatal("DropExpired wrong")
	}
	if s.DropExpired(now) {
		t.Fatal("second DropExpired should change nothing")
	}
}

func TestUpdateErrorWritesNothing(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	err := Update(func(s *State) error { return fmt.Errorf("boom") })
	if err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Stat(paths.State()); !os.IsNotExist(err) {
		t.Fatal("state written despite error")
	}
}

// Conversation names round-trip through state.json; removing the last one
// leaves no "names" key.
func TestNames(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	if err := Update(func(s *State) error {
		s.SetName("claude:a", "backend fix")
		s.SetName("codex:b", "docs")
		s.SetName("codex:b", "")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s, err := Read()
	if err != nil || len(s.Names) != 1 || s.Names["claude:a"] != "backend fix" {
		t.Fatalf("names %v %v", s.Names, err)
	}
	s.SetName("claude:a", "")
	if s.Names != nil {
		t.Fatalf("empty names %v", s.Names)
	}
	for i := 0; i < MaxNames+3; i++ {
		s.SetName(fmt.Sprintf("claude:%d", i), "n")
	}
	if len(s.Names) != MaxNames {
		t.Fatalf("%d names kept", len(s.Names))
	}
}

// TestLimitKey (D214): an account is the agent, and its environment when the
// pane has one.
func TestLimitKey(t *testing.T) {
	if got := LimitKey("claude", ""); got != "claude" {
		t.Errorf("no environment: %q", got)
	}
	if got := LimitKey("claude", "glm"); got != "claude@glm" {
		t.Errorf("glm: %q", got)
	}
}
