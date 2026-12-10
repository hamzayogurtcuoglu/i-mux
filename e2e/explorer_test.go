//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestExplorerAndSearch (T21.5, T22.5, D140): the rail's 📁 shows the
// project's files; a click opens a folder and another opens a file in the
// editor; 🔍 shows the Search view in the panel, which finds a word as it
// is typed, folds a file's results and opens the file in the editor at
// its line.
func TestExplorerAndSearch(t *testing.T) {
	// A fake editor shows how it was called.
	ed := filepath.Join(t.TempDir(), "fake-editor")
	testutil.WriteFile(t, ed, []byte("#!/bin/sh\necho \"EDIT $*\"\nread x\n"))
	if err := os.Chmod(ed, 0o755); err != nil {
		t.Fatal(err)
	}
	h := newH(t, "editor = "+tomlStr(ed)+"\n"+sidebarConfig)
	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "src", "app.go"), []byte("package app\n\n// the needle is here\nfunc Run() {}\n"))
	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "README.md"), []byte("hello\n"))
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)

	h.openView(c, bar, "📁", "explorer")
	h.rowOf(bar, "EXPLORER · proj")
	if strings.Contains(h.screen(bar), "app.go") {
		t.Fatal("src starts closed")
	}
	time.Sleep(500 * time.Millisecond)
	x, y := h.rowOf(bar, "▸ 📁 src")
	c.Click(0, x, y)
	h.rowOf(bar, "▾ 📂 src")
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "app.go")
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "EDIT src/app.go", 5*time.Second) // a click edits
	c.Write("\r")
	time.Sleep(500 * time.Millisecond)

	// 🔍 shows the Search view in the panel (D140), its query box taking
	// the keys: typing finds the word; a click on the file folds it and
	// another unfolds it; a click on the match opens the file at its line.
	h.openView(c, bar, "🔍", "search")
	h.rowOf(bar, "SEARCH")
	time.Sleep(300 * time.Millisecond)
	c.Write("needle")
	h.waitFor("the match", 5*time.Second, func() bool {
		s := h.screen(bar)
		return strings.Contains(s, "1 result in 1 file") && strings.Contains(s, "app.go  src") && strings.Contains(s, "the needle is here")
	})
	x, y = h.rowOf(bar, "app.go  src")
	c.Click(0, x, y)
	h.waitFor("folded", 5*time.Second, func() bool { return !strings.Contains(h.screen(bar), "the needle is here") })
	time.Sleep(500 * time.Millisecond)
	c.Click(0, x, y)
	h.waitFor("unfolded", 5*time.Second, func() bool { return strings.Contains(h.screen(bar), "the needle is here") })
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "the needle is here")
	mark = c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "EDIT +3 ", 5*time.Second) // at the line
	if !strings.Contains(c.Text(), filepath.Join("src", "app.go")) {
		t.Errorf("the editor's file: %q", c.Text())
	}
	c.Write("\r")
}

// TestSearchOpensInTheEditor (D140): with i-mux's editor, a match of the
// Search view opens in the editor pane at its place, the match selected.
func TestSearchOpensInTheEditor(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "notes.txt"), []byte("one\ntwo needle three\n"))
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "🔍", "search")
	h.rowOf(bar, "SEARCH")
	time.Sleep(300 * time.Millisecond)
	c.Write("needle")
	h.waitFor("the match", 5*time.Second, func() bool { return strings.Contains(h.screen(bar), "two needle three") })
	time.Sleep(500 * time.Millisecond)
	x, y := h.rowOf(bar, "two needle three")
	c.Click(0, x, y)
	ed := ""
	h.waitFor("the editor at the match", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
				ed = f[0]
			}
		}
		return ed != "" && strings.Contains(h.screen(ed), "Ln 2, Col 11 (6 selected)")
	})
}

// TestViewerWheel (T22.5): a right-click on a file offers Edit and View;
// in the viewer the mouse wheel scrolls.
func TestViewerWheel(t *testing.T) {
	h := newH(t, sidebarConfig)
	var b strings.Builder
	for i := 1; i <= 200; i++ {
		b.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "long.txt"), []byte(b.String()))
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)
	x, y := h.rowOf(bar, "long.txt")
	mark := c.Mark()
	c.Click(2, x, y)
	c.waitScreenAfter(h, mark, "View", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	mark = c.Mark()
	c.Write("v")
	c.waitScreenAfter(h, mark, "line 20", 5*time.Second)
	mark = c.Mark()
	for i := 0; i < 30; i++ {
		c.Write(sgrMouse(65, 70, 20, 'M'))
		time.Sleep(10 * time.Millisecond)
	}
	c.waitScreenAfter(h, mark, "line 60", 5*time.Second)
	c.Write("q")
}

// TestSearchReplaceAll (D140): › opens the replace box, Enter in it asks,
// Enter again replaces every match in the files, and the view says so.
func TestSearchReplaceAll(t *testing.T) {
	h := newH(t, sidebarConfig)
	a := filepath.Join(h.Homes.Project, "a.txt")
	b := filepath.Join(h.Homes.Project, "sub", "b.txt")
	testutil.WriteFile(t, a, []byte("cat and cat\r\n"))
	testutil.WriteFile(t, b, []byte("one cat\n"))
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "🔍", "search")
	h.rowOf(bar, "SEARCH")
	time.Sleep(300 * time.Millisecond)
	c.Write("cat")
	h.waitFor("the matches", 5*time.Second, func() bool { return strings.Contains(h.screen(bar), "3 results in 2 files") })
	x, y := h.rowOf(bar, "▸") // Toggle Replace
	c.Click(0, x, y)
	time.Sleep(400 * time.Millisecond)
	c.Write("dog")
	h.waitFor("the preview", 5*time.Second, func() bool {
		s := h.screen(bar)
		return strings.Contains(s, "catdog and cat") && strings.Contains(s, "cat and catdog")
	})
	c.Write("\r")
	h.waitFor("the question", 5*time.Second, func() bool { return strings.Contains(h.screen(bar), "Replace 3 occurrences") })
	c.Write("\r")
	h.waitFor("the files replaced", 5*time.Second, func() bool {
		return h.readFile(a) == "dog and dog\r\n" && h.readFile(b) == "one dog\n" &&
			strings.Contains(h.screen(bar), "Replaced 3 occurrences")
	})
}

// TestFilesWheelIsLocal (T162.2, D184): in Files, wheel notches move the
// list 5 rows each and draw from the panel's model: the panel makes no
// engine call for them (it made one, with a whole gather, at every notch).
func TestFilesWheelIsLocal(t *testing.T) {
	h := newH(t, sidebarConfig)
	for i := range 200 {
		testutil.WriteFile(t, filepath.Join(h.Homes.Project, fmt.Sprintf("f%04d.txt", i)), []byte("x\n"))
	}
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 46)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "📁", "explorer")
	h.rowOf(bar, "f0000.txt")
	time.Sleep(time.Second) // the opening's gathers done
	pid := h.paneOpt(bar, "#{pane_pid}")
	calls := func() int {
		n := 0
		for _, r := range h.records() {
			if strconv.Itoa(r.Pid) == pid {
				n++
			}
		}
		return n
	}
	before := calls()
	for range 10 {
		c.Write(sgrMouse(65, 10, 20, 'M'))
		time.Sleep(30 * time.Millisecond)
	}
	h.waitFor("f0050.txt the list's first file", 5*time.Second, func() bool {
		for _, l := range strings.Split(h.screen(bar), "\n") {
			if strings.Contains(l, ".txt") {
				return strings.Contains(l, "f0050.txt")
			}
		}
		return false
	})
	// A refresh of its own (its timer) may come meanwhile; a notch's is gone.
	if n := calls() - before; n > 1 {
		t.Fatalf("10 wheel notches made %d engine calls from the panel", n)
	}
}
