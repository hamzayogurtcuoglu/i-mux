package editview

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// MaxFile is the largest file the editor opens.
const MaxFile = 16 << 20

// bom is UTF-8's byte order mark.
var bom = []byte{0xEF, 0xBB, 0xBF}

// stamp is what a file looked like on disk: enough to see that it changed.
type stamp struct {
	ok   bool // it is there
	size int64
	mod  time.Time
}

func statOf(path string) stamp {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return stamp{}
	}
	return stamp{ok: true, size: fi.Size(), mod: fi.ModTime()}
}

// Doc is a file open in a tab.
type Doc struct {
	Path    string // as opened: absolute
	Buf     *textedit.Buffer
	Lang    Lang
	BOM     bool // it starts with a byte order mark, kept on saving
	CRLF    bool // its lines end in CRLF, kept on saving
	Preview bool // a preview tab: the next file opened from Files replaces it
	Top     int  // the first line shown
	TopSeg  int  // with word wrap, its first row shown (a segment)
	Left    int  // the first screen column shown

	// Problem says why the file is not shown (binary, too big, not
	// readable); its tab shows that instead of text.
	Problem string
	// Changed: the file changed on disk while the tab had edits; saving
	// asks first.
	Changed bool
	// Gone: the file is not on disk any more; saving writes it again.
	Gone bool
	// New: the file was not there when the tab opened; saving makes it.
	New bool

	disk  stamp     // the file as last read or written
	hl    *colorer  // its colors (T131.2); nil for plain text
	git   gitState  // the gutter's changes (T131.3)
	wrapc wrapCache // with word wrap, its lines' rows
	// With word wrap, the screen column ↑ and ↓ keep in a row (-1: the
	// cursor's), while the cursor is at wantAt, where they left it.
	wantX  int
	wantAt textedit.Pos
}

// openDoc reads the file at path into a tab. A file that is not there is
// an empty new one, written by the first save.
func openDoc(path string) *Doc {
	d := &Doc{Path: path, Lang: langOf(path), wantX: -1}
	d.hl = colorerFor(d.Lang)
	d.Buf = textedit.New("")
	d.setup("")
	if err := d.read(); err != nil {
		d.Problem = err.Error()
	}
	return d
}

// setup sets the buffer's indentation from text and the language.
func (d *Doc) setup(text string) {
	def := textedit.Indent{Width: 4, Tabs: d.Lang.Tabs}
	d.Buf.Indent = textedit.DetectIndent(text, def)
	d.Buf.IndentAfter = d.Lang.IndentAfter
}

// errNotText and friends are why a file is not shown.
var (
	errBinary = errors.New("binary")
	errBig    = errors.New("big")
)

// read reads the file from disk into the buffer, as a new text (nothing to
// undo). A file that is not there yet is an empty one.
func (d *Doc) read() error {
	text, st, err := readText(d.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		d.New, d.disk = true, stamp{}
		return nil
	case errors.Is(err, errBinary):
		return errors.New(i18n.T("editor.binary"))
	case errors.Is(err, errBig):
		return errors.New(i18n.T("editor.too_big", MaxFile>>20))
	case err != nil:
		return errors.New(i18n.T("editor.unreadable", err.Error()))
	}
	d.BOM, d.CRLF = text.bom, text.crlf
	d.Buf.SetText(text.text)
	d.setup(text.text)
	d.disk, d.Gone, d.Changed, d.New = st, false, false, false
	return nil
}

// decoded is a file's text as the editor holds it, and how it was written.
type decoded struct {
	text string // lines end in "\n"
	bom  bool
	crlf bool
}

// readText reads and decodes the file at path.
func readText(path string) (decoded, stamp, error) {
	f, err := os.Open(path)
	if err != nil {
		return decoded{}, stamp{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return decoded{}, stamp{}, err
	}
	if fi.IsDir() {
		return decoded{}, stamp{}, errors.New(i18n.T("editor.folder"))
	}
	if fi.Size() > MaxFile {
		return decoded{}, stamp{}, errBig
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(f); err != nil {
		return decoded{}, stamp{}, err
	}
	dec, err := decode(buf.Bytes())
	return dec, stamp{ok: true, size: fi.Size(), mod: fi.ModTime()}, err
}

// decode is data as text: UTF-8 without its BOM, CRLF lines as LF ones
// (crlf when most lines ended so). A NUL in the first 8 KB, or bytes that
// are not UTF-8, make it binary.
func decode(data []byte) (decoded, error) {
	var d decoded
	if bytes.HasPrefix(data, bom) {
		d.bom, data = true, data[len(bom):]
	}
	if bytes.IndexByte(data[:min(len(data), 8<<10)], 0) >= 0 || !utf8.Valid(data) {
		return decoded{}, errBinary
	}
	crlf := bytes.Count(data, []byte("\r\n"))
	lf := bytes.Count(data, []byte("\n"))
	d.crlf = crlf > 0 && crlf*2 >= lf
	text := string(data)
	if crlf > 0 {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	d.text = text
	return d, nil
}

// encode is text as the file is written: its lines' ends and BOM kept.
func encode(text string, withBOM, crlf bool) []byte {
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if !withBOM {
		return []byte(text)
	}
	return append(append([]byte{}, bom...), text...)
}

// Dirty reports whether the tab has edits not on disk.
func (d *Doc) Dirty() bool { return d.Problem == "" && d.Buf.Dirty() }

// save writes the tab's text to its file.
func (d *Doc) save() error {
	if err := writeFile(d.Path, encode(d.Buf.Text(), d.BOM, d.CRLF)); err != nil {
		return err
	}
	d.Buf.MarkSaved()
	d.disk, d.Gone, d.Changed, d.New, d.Preview = statOf(d.Path), false, false, false, false
	return nil
}

// changedOnDisk reports whether the file is no longer what the tab read
// or wrote.
func (d *Doc) changedOnDisk() bool {
	st := statOf(d.Path)
	return st != d.disk
}

// overDisk reports whether saving would write over a file that changed
// since the tab's text was its: seen changed (an agent wrote it under
// edits, or edits older than it were given back), changed now, or made
// since a new tab opened.
func (d *Doc) overDisk() bool {
	switch {
	case d.Changed:
		return true
	case d.disk.ok:
		return !d.Gone && d.changedOnDisk()
	}
	return statOf(d.Path).ok
}

// writeFile writes data to the file at path through a temporary file
// beside it, renamed over it, its mode kept and a link followed; where that
// cannot be done (a folder not ours to write in, a file another program
// holds open on Windows) it writes the file in place.
func writeFile(path string, data []byte) error {
	real := target(path)
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(real); err == nil {
		mode = fi.Mode().Perm()
	} else if dir := filepath.Dir(real); !exists(dir) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(real), "."+filepath.Base(real)+".imux-*")
	if err != nil {
		return os.WriteFile(real, data, mode)
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil && cerr == nil {
		_ = os.Chmod(name, mode)
		if err := os.Rename(name, real); err == nil {
			return nil
		}
	}
	_ = os.Remove(name)
	if werr != nil {
		return werr
	}
	return os.WriteFile(real, data, mode)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// target is the file a path names: links followed, to a file that may not
// be there yet (a link made before its target was written).
func target(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	p := path
	for range 40 {
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return p
		}
		to, err := os.Readlink(p)
		if err != nil {
			return p
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(p), to)
		}
		p = to
	}
	return p
}
