package plugindialog

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// fakeBackend is a Backend over a few plugins, with what it was asked.
type fakeBackend struct {
	fetched   []string
	installed []string
	fetchErr  error
	refuse    error
	newer     bool // FetchUpdate finds a newer commit
	state     string
	ctx       context.Context
}

func staged(id string) *plugin.Staged {
	return &plugin.Staged{Commit: strings.Repeat("a", 40), Manifest: &plugin.Manifest{ID: id, Name: "Hello", Version: "1.2.0"}}
}

func (f *fakeBackend) backend() Backend {
	return Backend{
		Fetch: func(ctx context.Context, src string) (*plugin.Staged, error) {
			f.fetched, f.ctx = append(f.fetched, src), ctx
			if f.fetchErr != nil {
				return nil, f.fetchErr
			}
			return staged("hello"), nil
		},
		FetchUpdate: func(ctx context.Context, id string) (*plugin.Staged, error) {
			f.fetched = append(f.fetched, "update "+id)
			if !f.newer {
				return nil, nil
			}
			st := staged(id)
			st.Manifest.Version = "1.3.0"
			return st, nil
		},
		Install: func(st *plugin.Staged) (string, error) {
			f.installed = append(f.installed, st.Manifest.ID)
			return "Installed " + st.Manifest.Name + " " + st.Manifest.Version + ".", nil
		},
		Describe: func(st *plugin.Staged) []string {
			return []string{st.Manifest.Name + " " + st.Manifest.Version, "", "Commands:", "  Greet · key H", "    runs: hello"}
		},
		Refused: func(*plugin.Staged) error { return f.refuse },
		State:   func(*plugin.Staged) string { return f.state },
		Installed: func(id string) ([]string, error) {
			if id != "hello" {
				return nil, errors.New("no plugin \"" + id + "\" is installed")
			}
			return []string{"Hello 1.2.0 (hello)", "Enabled: its commands and events run."}, nil
		},
	}
}

// screen is the dialog drawn, as plain text.
func screen(m *Model, w, h int) string {
	var b strings.Builder
	for _, l := range m.Render(w, h) {
		b.WriteString(sidebar.Plain(l) + "\n")
	}
	return b.String()
}

// run runs op as Run would and applies what it gives.
func run(m *Model, op Op) {
	if op != nil {
		op()(m)
	}
}

// clickButton clicks the button id where it was drawn.
func clickButton(t *testing.T, m *Model, id string) Op {
	t.Helper()
	for _, b := range m.buttons {
		if b.id == id {
			return m.Click(b.x+1, b.y+1)
		}
	}
	t.Fatalf("no button %q: %+v", id, m.buttons)
	return nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// TestDialogInstall (D192): a source is downloaded and shown with Install
// and Cancel; Install installs it, says so and closes a moment later.
func TestDialogInstall(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{}
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	m := New(f.backend(), ForSource, "acme/hello", c.now)
	op := m.Start()
	if text := screen(m, 70, 20); !strings.Contains(text, "Getting acme/hello from GitHub") || !strings.Contains(text, "Cancel") || strings.Contains(text, "Install") {
		t.Fatalf("fetching:\n%s", text)
	}
	run(m, op)
	text := screen(m, 70, 20)
	for _, want := range []string{"Hello 1.2.0", "Commands:", "Greet · key H", "runs: hello", "Install", "Cancel"} {
		if !strings.Contains(text, want) {
			t.Errorf("details lack %q:\n%s", want, text)
		}
	}
	if len(f.fetched) != 1 || f.fetched[0] != "acme/hello" {
		t.Errorf("fetched %v", f.fetched)
	}
	run(m, m.Key("enter")) // Install has the focus
	if len(f.installed) != 1 {
		t.Fatalf("installed %v", f.installed)
	}
	if text := screen(m, 70, 20); !strings.Contains(text, "✓ Installed Hello 1.2.0.") || !strings.Contains(text, "Close") {
		t.Errorf("done:\n%s", text)
	}
	m.Tick()
	if m.Done() {
		t.Fatal("closed at once")
	}
	c.t = c.t.Add(CloseAfter)
	m.Tick()
	if !m.Done() {
		t.Error("still open after it installed")
	}
}

// TestDialogRefused: one that cannot run here shows why, with Cancel only;
// a failed download says why, with Close.
func TestDialogRefused(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{refuse: errors.New("Not installed: it cannot run here (not made for linux).")}
	m := New(f.backend(), ForSource, "acme/mac", time.Now)
	run(m, m.Start())
	text := screen(m, 70, 20)
	if !strings.Contains(text, "⚠ Not installed: it cannot run here") || strings.Contains(text, "Install") {
		t.Errorf("refused:\n%s", text)
	}
	run(m, m.Press("install"))
	if len(f.installed) != 0 {
		t.Error("installed one refused")
	}
	run(m, m.Key("enter")) // Cancel
	if !m.Done() {
		t.Error("Cancel did not close")
	}
	f = &fakeBackend{fetchErr: errors.New("no GitHub repository acme/gone")}
	m = New(f.backend(), ForSource, "acme/gone", time.Now)
	run(m, m.Start())
	if text := screen(m, 70, 20); !strings.Contains(text, "✕ no GitHub repository acme/gone") || !strings.Contains(text, "Close") {
		t.Errorf("failed:\n%s", text)
	}
}

// TestDialogLink: Install from a link… asks for an address first: none, or
// one that is not GitHub's, is said; a good one is downloaded; Back after
// a failure keeps what was typed.
func TestDialogLink(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{fetchErr: errors.New("no GitHub repository acme/x")}
	m := New(f.backend(), ForLink, "", time.Now)
	if op := m.Start(); op != nil {
		t.Fatal("a link dialog started work")
	}
	if text := screen(m, 70, 20); !strings.Contains(text, "Install from a link") || !strings.Contains(text, "owner/repo") || !strings.Contains(text, "Next") {
		t.Fatalf("link:\n%s", text)
	}
	run(m, m.Key("enter"))
	if text := screen(m, 70, 20); !strings.Contains(text, "Paste a GitHub address first") || len(f.fetched) != 0 {
		t.Errorf("no address:\n%s", text)
	}
	m.Paste("not a repo")
	run(m, m.Key("enter"))
	if text := screen(m, 70, 20); !strings.Contains(text, "not a GitHub repository") || len(f.fetched) != 0 {
		t.Errorf("a bad address:\n%s", text)
	}
	m.Key("ctrl-u")
	for _, k := range []string{"j", "k", "/", "x", "x", "backspace"} { // typed, not scrolling
		m.Key(k)
	}
	if string(m.field) != "jk/x" {
		t.Errorf("typed %q", string(m.field))
	}
	m.Key("ctrl-u")
	m.Paste(" https://github.com/acme/x\n")
	run(m, m.Key("enter"))
	if len(f.fetched) != 1 || f.fetched[0] != "https://github.com/acme/x" {
		t.Fatalf("fetched %v", f.fetched)
	}
	if text := screen(m, 70, 20); !strings.Contains(text, "✕ no GitHub repository acme/x") || !strings.Contains(text, "Back") {
		t.Errorf("failed:\n%s", text)
	}
	run(m, m.Key("enter")) // Back
	if text := screen(m, 70, 20); !strings.Contains(text, "https://github.com/acme/x") || !strings.Contains(text, "Next") {
		t.Errorf("back:\n%s", text)
	}
	f.fetchErr = nil
	run(m, clickButton(t, m, "next"))
	if text := screen(m, 70, 20); !strings.Contains(text, "Hello 1.2.0") || !strings.Contains(text, "Install") {
		t.Errorf("details:\n%s", text)
	}
}

// TestDialogInstalled: an installed plugin's details, with Close; one not
// installed says so.
func TestDialogInstalled(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{}
	m := New(f.backend(), ForInstalled, "hello", time.Now)
	run(m, m.Start())
	text := screen(m, 70, 20)
	if !strings.Contains(text, "Hello 1.2.0 (hello)") || !strings.Contains(text, "Enabled") || !strings.Contains(text, "Close") || strings.Contains(text, "Install") {
		t.Errorf("installed:\n%s", text)
	}
	if len(f.fetched) != 0 {
		t.Errorf("fetched %v", f.fetched)
	}
	m.Key("esc")
	if !m.Done() {
		t.Error("Esc did not close")
	}
	m = New(f.backend(), ForInstalled, "gone", time.Now)
	run(m, m.Start())
	if text := screen(m, 70, 20); !strings.Contains(text, `✕ no plugin "gone" is installed`) {
		t.Errorf("gone:\n%s", text)
	}
}

// TestDialogUpdate: Update shows the newer commit with Update; up to date
// says so.
func TestDialogUpdate(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{}
	m := New(f.backend(), ForUpdate, "hello", time.Now)
	run(m, m.Start())
	if text := screen(m, 70, 20); !strings.Contains(text, "✓ hello is up to date") {
		t.Errorf("up to date:\n%s", text)
	}
	f.newer = true
	m = New(f.backend(), ForUpdate, "hello", time.Now)
	run(m, m.Start())
	text := screen(m, 70, 20)
	if !strings.Contains(text, "Hello 1.3.0") || !strings.Contains(text, "Update") || strings.Contains(text, "Install") {
		t.Errorf("newer:\n%s", text)
	}
	run(m, clickButton(t, m, "install"))
	if len(f.installed) != 1 {
		t.Errorf("installed %v", f.installed)
	}
}

// TestDialogClose: closing while it downloads stops the download.
func TestDialogClose(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{}
	m := New(f.backend(), ForSource, "acme/hello", time.Now)
	op := m.Start()
	m.Key("esc")
	if !m.Done() {
		t.Fatal("Esc did not close")
	}
	run(m, op) // the download ends after the dialog closed
	if f.ctx == nil || f.ctx.Err() == nil {
		t.Error("the download was not stopped")
	}
	if m.staged != nil {
		t.Error("kept a download after closing")
	}
}

// TestDialogScroll: details longer than the dialog scroll, the buttons
// staying at the bottom.
func TestDialogScroll(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{}
	be := f.backend()
	be.Describe = func(*plugin.Staged) []string {
		var out []string
		for i := range 40 {
			out = append(out, "line "+string(rune('A'+i%26))+string(rune('a'+i/26)))
		}
		return out
	}
	m := New(be, ForSource, "acme/hello", time.Now)
	run(m, m.Start())
	rows := m.Render(60, 16)
	if len(rows) != 16 {
		t.Fatalf("%d rows, want 16", len(rows))
	}
	text := screen(m, 60, 16)
	if !strings.Contains(text, "line Aa") || strings.Contains(text, "line Nb") || !strings.Contains(text, "Install") {
		t.Errorf("top:\n%s", text)
	}
	for range 50 {
		m.Key("down")
	}
	text = screen(m, 60, 16)
	if strings.Contains(text, "line Aa") || !strings.Contains(text, "line Nb") || !strings.Contains(text, "Install") {
		t.Errorf("bottom:\n%s", text)
	}
	m.Scroll(true)
	m.Key("pgup")
	m.Key("pgup")
	m.Key("pgup")
	m.Key("pgup")
	if text := screen(m, 60, 16); !strings.Contains(text, "line Aa") {
		t.Errorf("back to the top:\n%s", text)
	}
	// Tab moves the focus between the buttons.
	m.Key("tab")
	if m.focus != "cancel" {
		t.Errorf("focus %q after Tab", m.focus)
	}
	m.Key("tab")
	if m.focus != "install" {
		t.Errorf("focus %q after two Tabs", m.focus)
	}
}

// TestDialogInstalledState (D201): a plugin found again that is installed
// at this commit says so with Close only; at another commit its button is
// Update.
func TestDialogInstalledState(t *testing.T) {
	i18n.SetLocale("en")
	f := &fakeBackend{state: StateCurrent}
	m := New(f.backend(), ForSource, "acme/hello", time.Now)
	run(m, m.Start())
	text := screen(m, 70, 20)
	if !strings.Contains(text, "✓ Installed, up to date.") || !strings.Contains(text, "Close") || strings.Contains(text, "Install ") {
		t.Errorf("up to date:\n%s", text)
	}
	if ids := m.buttonIDs(); len(ids) != 1 || ids[0] != "close" || m.focus != "close" {
		t.Errorf("buttons %v focus %q", ids, m.focus)
	}
	if run(m, m.Press("install")); len(f.installed) != 0 {
		t.Errorf("installed again: %v", f.installed)
	}
	f = &fakeBackend{state: StateNewer}
	m = New(f.backend(), ForSource, "acme/hello", time.Now)
	run(m, m.Start())
	if text := screen(m, 70, 20); !strings.Contains(text, " Update ") || strings.Contains(text, "Install") {
		t.Errorf("newer:\n%s", text)
	}
	run(m, m.Key("enter"))
	if len(f.installed) != 1 {
		t.Errorf("update: %v", f.installed)
	}
}

// TestDialogDimAndControls (D201): a Dim line is drawn faint, and control
// characters in a manifest's words are left out.
func TestDialogDimAndControls(t *testing.T) {
	i18n.SetLocale("en")
	be := (&fakeBackend{}).backend()
	be.Describe = func(*plugin.Staged) []string {
		return []string{"Hello\x1b]0;owned\x07 there", Dim + "Details:"}
	}
	m := New(be, ForSource, "acme/hello", time.Now)
	run(m, m.Start())
	rows := strings.Join(m.Render(70, 20), "\n")
	if strings.Contains(rows, "\x1b]") || strings.Contains(rows, "\x07") || !strings.Contains(rows, "Hello]0;owned there") {
		t.Errorf("a control character drawn: %q", rows)
	}
	if !strings.Contains(rows, faint+"Details:") || strings.Contains(rows, Dim) {
		t.Errorf("details not faint: %q", rows)
	}
}
