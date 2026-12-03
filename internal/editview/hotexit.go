package editview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Unsaved edits outlive the pane (VS Code's hot exit, D138): when the pane
// goes without asking (its tab or project closed, i-mux quit) and every
// few seconds while a tab has edits, they are written to
// ~/.imux/editor/unsaved/<hash>-<pid>.json, a file per file and editor (two
// editors of one file, Open to the Side or two tabs of i-mux, keep theirs
// apart); the next editor that opens the file gives back the newest left
// by an editor that is gone.

// backups writes and reads the unsaved edits of files.
type backups struct {
	dir     string
	pid     int
	written map[string]string // a file's key: the text this editor last wrote for it
}

// backup is one file's unsaved edits.
type backup struct {
	Path string `json:"path"`
	Text string `json:"text"`
	Disk int64  `json:"disk,omitempty"` // the file's time (unix ns) the edits were made over
	At   int64  `json:"at"`             // when they were written (unix ns)
	PID  int    `json:"pid"`            // the editor that wrote them
}

func newBackups() *backups {
	return &backups{dir: filepath.Join(paths.Home(), "editor", "unsaved"), pid: os.Getpid(), written: map[string]string{}}
}

// prefix is the start of the names of path's backups.
func (b *backups) prefix(path string) string {
	h := sha256.Sum256([]byte(sysx.PathKey(path)))
	return filepath.Join(b.dir, hex.EncodeToString(h[:8]))
}

// file is where this editor keeps path's edits.
func (b *backups) file(path string) string {
	return b.prefix(path) + "-" + strconv.Itoa(b.pid) + ".json"
}

// keep writes d's edits, unless they were written already; a tab undone
// back to its file's text keeps none.
func (b *backups) keep(d *Doc) {
	if b == nil {
		return
	}
	key := sysx.PathKey(d.Path)
	if !d.Dirty() {
		if _, ok := b.written[key]; ok {
			b.drop(d.Path)
		}
		return
	}
	text := d.Buf.Text()
	if t, ok := b.written[key]; ok && t == text {
		return
	}
	k := backup{Path: d.Path, Text: text, At: time.Now().UnixNano(), PID: b.pid}
	if d.disk.ok {
		k.Disk = d.disk.mod.UnixNano()
	}
	data, err := json.Marshal(k)
	if err != nil {
		return
	}
	if err := paths.EnsureDir(b.dir); err != nil {
		return
	}
	if paths.WriteFile(b.file(d.Path), data) == nil {
		b.written[key] = text
	}
}

// handOver writes d's edits for another editor to give back: a tab moved
// there (D144). They are left as by an editor that is gone (pid 0), so the
// next editor that opens the file takes them.
func (b *backups) handOver(d *Doc) error {
	if b == nil {
		return errors.New("no place for unsaved edits")
	}
	k := backup{Path: d.Path, Text: d.Buf.Text(), At: time.Now().UnixNano()}
	if d.disk.ok {
		k.Disk = d.disk.mod.UnixNano()
	}
	data, err := json.Marshal(k)
	if err != nil {
		return err
	}
	if err := paths.EnsureDir(b.dir); err != nil {
		return err
	}
	if err := paths.WriteFile(b.handed(d.Path), data); err != nil {
		return err
	}
	b.drop(d.Path) // this editor's own: the hand-over is the newest
	return nil
}

// takeBack removes the edits handed over for path (the move failed).
func (b *backups) takeBack(d *Doc) {
	if b != nil {
		_ = os.Remove(b.handed(d.Path))
		b.keep(d)
	}
}

// handed is where path's edits handed to another editor go.
func (b *backups) handed(path string) string { return b.prefix(path) + "-0.json" }

// drop forgets this editor's edits of path: saved, or not wanted.
func (b *backups) drop(path string) {
	if b == nil {
		return
	}
	delete(b.written, sysx.PathKey(path))
	_ = os.Remove(b.file(path))
}

// left is the newest of path's edits left by editors that are gone, and the
// files of all they left (ok false: none).
func (b *backups) left(path string) (newest backup, files []string, ok bool) {
	if b == nil {
		return backup{}, nil, false
	}
	names, _ := filepath.Glob(b.prefix(path) + "-*.json")
	for _, f := range names {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var k backup
		if json.Unmarshal(data, &k) != nil || sysx.PathKey(k.Path) != sysx.PathKey(path) {
			continue
		}
		if k.PID == b.pid || k.PID > 0 && sysx.Alive(k.PID) {
			continue // this editor's, or one that runs: it has the file open
		}
		files = append(files, f)
		if !ok || k.At > newest.At {
			newest, ok = k, true
		}
	}
	return newest, files, ok
}

// restore gives a tab just opened the edits left unsaved for its file:
// they become the tab's text, with edits (Undo goes back to the file's).
// Older ones of other editors that are gone go.
func (e *Editor) restore(d *Doc) {
	if d.Problem != "" {
		return
	}
	k, files, ok := e.backups.left(d.Path)
	if !ok {
		return
	}
	if k.Text != d.Buf.Text() {
		d.Buf.ReplaceAll(k.Text)
		d.Buf.SetCursor(d.Buf.Cursor(), false)
		d.Preview = false
		e.backups.keep(d) // now this editor's
		if e.find != nil {
			e.find.stale = true
		}
		if d.disk.ok && k.Disk != 0 && k.Disk != d.disk.mod.UnixNano() {
			d.Changed = true // saving asks first
			e.say(msgWarn, i18n.T("editor.restored_changed"))
		} else {
			e.say(msgOK, i18n.T("editor.restored"))
		}
	}
	for _, f := range files {
		_ = os.Remove(f)
	}
}

// Keep writes the edits of every tab that has some (when the pane goes, and
// every few seconds), and drops those undone back to their files.
func (e *Editor) Keep() {
	for _, d := range e.docs {
		e.backups.keep(d)
	}
}
