package phone

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	imuxpaths "github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// sendRunner records the engine's commands and what a load-buffer's file
// held when it ran.
type sendRunner struct {
	calls  []string
	loaded string
}

func (r *sendRunner) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	for i, a := range args {
		if a == "load-buffer" && i+3 < len(args) {
			b, _ := os.ReadFile(args[i+3])
			r.loaded = string(b)
		}
	}
	r.calls = append(r.calls, strings.Join(args, " "))
	return nil, nil, nil
}

// TestSendLong (D222): a short message is typed; a long one is pasted from
// a private file, which is gone after, and its keys follow.
func TestSendLong(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	old := pasteDelay
	pasteDelay = 0
	defer func() { pasteDelay = old }()
	r := &sendRunner{}
	e := &CoreEngine{T: &engine.Client{Bin: "imux-core", Runner: r}}
	if err := e.Send(context.Background(), "%2", "kısa", []string{"Enter"}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || !strings.Contains(r.calls[0], "send-keys -t %2 -l -- kısa ; send-keys -t %2 Enter") {
		t.Errorf("short: %q", r.calls)
	}
	r.calls = nil
	long := strings.Repeat("Şu işi yap, testleri çalıştır. ", 400) // ~13,000 bytes
	if err := e.Send(context.Background(), "%2", long, []string{"Enter"}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || !strings.Contains(r.calls[0], "load-buffer -b imux-phone-") || !strings.Contains(r.calls[0], "paste-buffer -p -d -b imux-phone-") ||
		!strings.HasSuffix(r.calls[0], "-t %2") || !strings.HasSuffix(r.calls[1], "send-keys -t %2 Enter") {
		t.Errorf("long: %q", r.calls)
	}
	if strings.Contains(strings.Join(r.calls, " "), "testleri") {
		t.Error("the long text is on the command line")
	}
	if r.loaded != long {
		t.Errorf("pasted %d bytes, want %d", len(r.loaded), len(long))
	}
	if left, _ := filepath.Glob(filepath.Join(imuxpaths.Launch(), "imux-phone-*")); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
	r.calls = nil
	if err := e.Send(context.Background(), "%2", long, nil); err != nil || len(r.calls) != 1 {
		t.Errorf("no keys: %q %v", r.calls, err)
	}
}

// TestAppLongMessage (D222): the web app knows the computer's limit, checks
// it before sending, and puts a message that was not sent back in the box.
func TestAppLongMessage(t *testing.T) {
	b, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	if !strings.Contains(js, "const MAX_TEXT = "+strconv.Itoa(MaxText)+";") {
		t.Errorf("app.js's MAX_TEXT is not %d", MaxText)
	}
	i := strings.Index(js, `$("#say").onsubmit`)
	if i < 0 {
		t.Fatal("no submit")
	}
	sub := js[i : i+700]
	for _, want := range []string{"bytes(msg) > MAX_TEXT", "T.too_long", "if (!ok && !text.value) { text.value = msg;"} {
		if !strings.Contains(sub, want) {
			t.Errorf("the submit lacks %s:\n%s", want, sub)
		}
	}
	if !strings.Contains(js, "code === 413 ? T.too_long") {
		t.Error("a 413 is not told as too long")
	}
}
