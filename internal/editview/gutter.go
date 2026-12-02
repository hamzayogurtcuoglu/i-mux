package editview

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// Changes in the gutter (T131.3): the lines of a tab that differ from its
// file as staged in git (the index, as VS Code's quick diff): added lines,
// changed lines, and where lines were removed. The staged text is read in
// the background when the tab opens and when the pane gets the focus; the
// marks are worked out from the tab's text, edits included.

// A line's marks.
const (
	gitAdded        byte = 1 << iota // the line is new
	gitChanged                       // the line changed
	gitRemoved                       // lines were removed below it
	gitRemovedAbove                  // lines were removed above it (the first line)
)

// gitState is a tab's staged text and its marks.
type gitState struct {
	base    []string // the staged text's lines (nil: none to compare with)
	marks   []byte   // a line's marks, per line of the tab
	version int      // the text's Version the marks are of (-1: none yet)
	at      time.Time
	loading bool // a read is under way
	stale   bool // read it again when the tab shows
}

// gitBase is a staged text read in the background.
type gitBase struct {
	doc  *Doc
	text string
	ok   bool
}

// bigText is how many lines make marks wait for a pause in typing.
const bigText = 20000

// stagedInGit is path's text as staged in its repository; false for a
// file git does not track (untracked, ignored, outside a repository) and
// for a symbolic link, whose blob is its target's path.
func stagedInGit(path string) (string, bool) {
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink != 0 || fi.Size() > MaxFile {
		return "", false
	}
	out, err := gitops.Staged(context.Background(), path)
	return out, err == nil && len(out) <= MaxFile
}

// loadBase reads d's staged text in the background.
func (e *Editor) loadBase(d *Doc) {
	if e.staged == nil || d.Problem != "" || d.git.loading {
		return
	}
	d.git.loading, d.git.stale = true, false
	read, path := e.staged, d.Path
	e.async(func() {
		text, ok := read(path)
		e.gitMu.Lock()
		e.gitDone = append(e.gitDone, gitBase{doc: d, text: text, ok: ok})
		e.gitMu.Unlock()
	})
}

// async runs f in the background (at once in tests).
func (e *Editor) async(f func()) {
	if e.syncGit {
		f()
		return
	}
	go f()
}

// Tick takes what was read in the background; it reports whether the
// screen changes.
func (e *Editor) Tick() bool {
	e.gitMu.Lock()
	done := e.gitDone
	e.gitDone = nil
	e.gitMu.Unlock()
	for _, g := range done {
		d := g.doc
		d.git.loading = false
		d.git.base, d.git.marks, d.git.version = nil, nil, -1
		if g.ok {
			d.git.base = baseLines(g.text)
		}
	}
	changed := len(done) > 0
	if d := e.doc(); d != nil && d.git.base != nil && d.git.version != d.Buf.Version() {
		changed = true // marks held back while typing in a big text
	}
	return changed
}

// baseLines are a staged text's lines as the editor reads a file's: no
// byte order mark, lines ending in "\n" alone.
func baseLines(text string) []string {
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(text, "\n")
}

// gitMarks are d's marks, worked out again after an edit (in a big text,
// once typing pauses); nil when it has none.
func (e *Editor) gitMarks(d *Doc) []byte {
	g := &d.git
	if g.base == nil {
		return nil
	}
	v := d.Buf.Version()
	if g.version == v {
		return g.marks
	}
	now := e.now()
	if g.version >= 0 && d.Buf.Lines() > bigText && now.Sub(g.at) < 300*time.Millisecond {
		return g.marks
	}
	g.marks, g.version, g.at = lineMarks(g.base, d.Buf), v, now
	return g.marks
}

// lineMarks marks the lines of b that differ from base: the ends both
// share are left out first, the rest is a line diff.
func lineMarks(base []string, b *textedit.Buffer) []byte {
	n, m := len(base), b.Lines()
	marks := make([]byte, m)
	pre := 0
	for pre < n && pre < m && sameLine(base[pre], b.Line(pre)) {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && sameLine(base[n-1-suf], b.Line(m-1-suf)) {
		suf++
	}
	ids := map[string]int{}
	id := func(s string) int {
		if v, ok := ids[s]; ok {
			return v
		}
		ids[s] = len(ids)
		return len(ids) - 1
	}
	a := make([]int, n-pre-suf)
	for i := range a {
		a[i] = id(base[pre+i])
	}
	c := make([]int, m-pre-suf)
	for i := range c {
		c[i] = id(string(b.Line(pre + i)))
	}
	hunks, ok := diffLines(a, c, maxEdits)
	if !ok {
		hunks = []hunk{{0, len(a), 0, len(c)}}
	}
	for _, h := range hunks {
		switch {
		case h.al == 0:
			for j := 0; j < h.bl; j++ {
				marks[pre+h.bs+j] |= gitAdded
			}
		case h.bl == 0:
			if at := pre + h.bs - 1; at >= 0 {
				marks[at] |= gitRemoved
			} else if m > 0 {
				marks[0] |= gitRemovedAbove
			}
		default:
			for j := 0; j < h.bl; j++ {
				marks[pre+h.bs+j] |= gitChanged
			}
		}
	}
	return marks
}

// sameLine reports whether s and r are the same text.
func sameLine(s string, r []rune) bool {
	i := 0
	for _, c := range s {
		if i >= len(r) || r[i] != c {
			return false
		}
		i++
	}
	return i == len(r)
}

// maxEdits bounds the line diff: beyond it, what differs is one change.
const maxEdits = 500

// hunk is lines a[as:as+al] that became b[bs:bs+bl].
type hunk struct{ as, al, bs, bl int }

// diffLines is the shortest edit from a to b (Myers' diff) as hunks; false
// when it takes more than maxD edits.
func diffLines(a, b []int, maxD int) ([]hunk, bool) {
	n, m := len(a), len(b)
	switch {
	case n == 0 && m == 0:
		return nil, true
	case n == 0 || m == 0:
		return []hunk{{0, n, 0, m}}, true
	}
	maxD = min(maxD, n+m)
	off := maxD + 1
	v := make([]int, 2*off+1)
	// trace[d] is v[off-d-1 : off+d+2] before round d: what the way back
	// needs of it.
	var trace [][]int
	end := -1
	for d := 0; d <= maxD && end < 0; d++ {
		trace = append(trace, append([]int(nil), v[off-d-1:off+d+2]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				end = d
				break
			}
		}
	}
	if end < 0 {
		return nil, false
	}
	// The way back, from the end: each round's step and the snake after it.
	var ops []byte // backwards: '=', '-' (a line of a), '+' (a line of b)
	x, y := n, m
	for d := end; d > 0; d-- {
		vd := trace[d]
		at := func(k int) int { return vd[k+d+1] }
		k := x - y
		pk := k - 1
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			ops = append(ops, '=')
			x--
			y--
		}
		if x == px {
			ops = append(ops, '+')
			y--
		} else {
			ops = append(ops, '-')
			x--
		}
	}
	for ; x > 0 && y > 0; x, y = x-1, y-1 {
		ops = append(ops, '=') // the first round's snake
	}
	var hunks []hunk
	ai, bi := 0, 0
	for i := len(ops) - 1; i >= 0; {
		if ops[i] == '=' {
			ai, bi, i = ai+1, bi+1, i-1
			continue
		}
		h := hunk{as: ai, bs: bi}
		for ; i >= 0 && ops[i] != '='; i-- {
			if ops[i] == '-' {
				h.al, ai = h.al+1, ai+1
			} else {
				h.bl, bi = h.bl+1, bi+1
			}
		}
		hunks = append(hunks, h)
	}
	return hunks, true
}

// gutterMark draws a line's mark beside its number: a bar for an added or
// a changed line, on each of its rows; a line where lines were removed,
// under its last row (over the first line's first row).
func gutterMark(m byte, first, last bool) string {
	switch {
	case m&gitAdded != 0:
		return st.bg + st.gitAdded + "▎"
	case m&gitChanged != 0:
		return st.bg + st.gitChanged + "▎"
	case m&gitRemoved != 0 && last:
		return st.bg + st.gitRemoved + "▁"
	case m&gitRemovedAbove != 0 && first:
		return st.bg + st.gitRemoved + "▔"
	}
	return " "
}
