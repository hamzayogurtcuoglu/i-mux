package commander

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestDialogKeys: the box starts on No; arrows and Tab move, Enter and a
// click answer, Esc is a no, and what is typed for another place never
// answers.
func TestDialogKeys(t *testing.T) {
	at := time.Unix(1000, 0)
	q := Question{Title: "T", Text: []string{"what"}, No: "No", Choices: []string{"Yes, do it", "More"}}
	type step struct {
		keys  string // space separated
		after time.Duration
	}
	for _, c := range []struct {
		name  string
		steps []step
		done  bool
		want  int
	}{
		{"enter as it opens is no", []step{{"enter", time.Second}}, true, -1},
		{"down enter", []step{{"down enter", time.Second}}, true, 0},
		{"tab tab enter", []step{{"tab tab enter", time.Second}}, true, 1},
		{"up wraps", []step{{"up enter", time.Second}}, true, 1},
		{"around", []step{{"down down down enter", time.Second}}, true, -1},
		{"esc", []step{{"down esc", time.Second}}, true, -1},
		{"too early", []step{{"down enter", 100 * time.Millisecond}}, false, 0},
		{"typing", []step{{"o k j k y enter", time.Second}}, false, -1},
		{"typing, then arrows", []step{{"down k enter", time.Second}}, false, -1},
		{"typed, then answered", []step{{"o k", time.Second}, {"down enter", 3 * time.Second}}, true, 0},
		{"a paste", []step{{"paste enter", time.Second}}, false, -1},
	} {
		d := newDialog(q, at)
		for _, s := range c.steps {
			for _, k := range strings.Fields(s.keys) {
				if !d.done {
					d.key(k, at.Add(s.after))
				}
			}
		}
		if d.done != c.done || d.answer() != c.want {
			t.Errorf("%s: done %v answer %d, want %v %d", c.name, d.done, d.answer(), c.done, c.want)
		}
	}
}

func TestDialogRender(t *testing.T) {
	i18n.SetLocale("en")
	q := Question{Title: "🎙️ Asks", Text: []string{"click the Send button (1, 2)", "It may send."}, No: "No", Choices: []string{"Yes, do it"}}
	w, h := BoxSize(q)
	d := newDialog(q, time.Now())
	lines := d.render(w-2, h-2)
	if len(lines) != h-2 {
		t.Errorf("%d lines in %d", len(lines), h-2)
	}
	s := strings.Join(lines, "\n")
	for _, want := range []string{"🎙️ Asks", "click the Send button (1, 2)", "It may send.", " ▶ No", "Yes, do it", "Esc"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	for y, l := range lines { // a click on the line of a choice is that choice
		if strings.Contains(l, "Yes, do it") {
			d.click(y + 1)
		}
	}
	if !d.done || d.answer() != 0 {
		t.Errorf("clicked yes: %v %d", d.done, d.answer())
	}
	// A small window keeps the choices and says the text is cut.
	q.Text = strings.Split(strings.Repeat("line\n", 9)+"end", "\n")
	d = newDialog(q, time.Now())
	if lines = d.render(40, 12); len(lines) > 12 || !strings.Contains(strings.Join(lines, "\n"), "…") || !strings.Contains(strings.Join(lines, "\n"), "Yes, do it") {
		t.Errorf("small:\n%s", strings.Join(lines, "\n"))
	}
	d.click(1)
	if d.done {
		t.Error("a click on the title answered")
	}
}

func TestQuestionFiles(t *testing.T) {
	testutil.Isolate(t)
	id, err := SaveQuestion(Question{Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(questionFile(id)); err != nil || testutil.ModesApply && fi.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", fi, err)
	}
	DiscardQuestion(id)
	DiscardQuestion("../x")
	if _, err := os.Stat(questionFile(id)); err == nil {
		t.Error("not removed")
	}
	if err := RunBox("../x", os.Stdin, os.Stdout); err == nil {
		t.Error("a bad id")
	}
}
