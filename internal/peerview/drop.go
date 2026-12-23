package peerview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// Files dropped on a linked computer's window (D218): the terminal pastes
// their paths here, which do not exist there. The tab asks, sends the
// files there and pastes the paths they got there instead.

// maxDropFiles is the most files one drop sends.
const maxDropFiles = 20

// askFor is how long the question waits for Enter or Esc.
var askFor = time.Minute

// Dropper finds the files of a paste (fileops.System.DroppedPaths; tests
// replace it).
type Dropper interface {
	DroppedPaths(ctx context.Context, text string) ([]string, bool)
}

// splitPaste cuts b at its first bracketed paste: before it, its text, after
// it. complete is false when the paste has not ended yet; found false when
// there is none.
func splitPaste(b []byte) (before, text, after []byte, found, complete bool) {
	i := bytes.Index(b, []byte(pasteStart))
	if i < 0 {
		return b, nil, nil, false, false
	}
	body := b[i+len(pasteStart):]
	j := bytes.Index(body, []byte(pasteEnd))
	if j < 0 {
		return b[:i], nil, nil, true, false
	}
	return b[:i], body[:j], body[j+len(pasteEnd):], true, true
}

// dropOf reads a paste: the files to send when it is a drop of files here
// that can go; a note when it is a drop that cannot (a folder, a file too
// big, too many); neither for any other text.
func dropOf(ctx context.Context, d Dropper, text string) (files []string, note string) {
	paths, ok := d.DroppedPaths(ctx, text)
	if !ok {
		return nil, ""
	}
	if len(paths) > maxDropFiles {
		return nil, i18n.T("peerview.drop_many", maxDropFiles)
	}
	for _, p := range paths {
		fi, err := os.Stat(p)
		switch {
		case err != nil:
			return nil, ""
		case fi.IsDir():
			return nil, i18n.T("peerview.drop_folder", filepath.Base(p))
		case fi.Size() > phone.MaxImage:
			return nil, i18n.T("peerview.drop_big", filepath.Base(p), phone.MaxImage>>20)
		}
	}
	return paths, ""
}

// bottomLine draws msg on the tab's last row, over the other window, and
// leaves the cursor where it was.
func bottomLine(t Term, write func(string), msg string) {
	cols, rows := t.Size()
	if cols < 1 || rows < 1 {
		return
	}
	if msg == "" {
		write(fmt.Sprintf("\x1b7\x1b[%d;1H\x1b[0m\x1b[2K\x1b8", rows))
		return
	}
	msg = " " + msg + " "
	for sidebar.DisplayWidth(msg) > cols {
		r := []rune(msg)
		msg = string(r[:len(r)-1])
	}
	write(fmt.Sprintf("\x1b7\x1b[%d;1H\x1b[0;7m\x1b[2K%s\x1b[0m\x1b8", rows, msg))
}

// answer reads the reply to the question: Enter sends, Esc or Ctrl+C does
// not; nothing for askFor is no.
func answer(t Term, redraw func()) bool {
	deadline := time.Now().Add(askFor)
	last := time.Now()
	for time.Now().Before(deadline) {
		b, err := t.Read(100 * time.Millisecond)
		if err != nil {
			return false
		}
		switch {
		case bytes.IndexByte(b, '\r') >= 0 || bytes.IndexByte(b, '\n') >= 0:
			return true
		case bytes.Equal(b, []byte{0x1b}) || bytes.IndexByte(b, 0x03) >= 0:
			return false
		}
		if time.Since(last) > 500*time.Millisecond {
			redraw() // the other window may have drawn over it
			last = time.Now()
		}
	}
	return false
}

// sendDrop asks to send files to the linked computer and, on Enter, sends
// them: it gives the text to paste there instead (their paths there), or
// "" with a note (said no: none) to paste the paths as typed.
func sendDrop(ctx context.Context, w Window, c WinConn, t Term, write func(string), files []string) (string, string) {
	var size int64
	names := make([]string, 0, len(files))
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			size += fi.Size()
		}
		names = append(names, filepath.Base(f))
	}
	q := i18n.T("peerview.drop_ask", len(files), w.Name, strings.Join(names, ", "), humanSize(size))
	draw := func() { bottomLine(t, write, q) }
	draw()
	if !answer(t, draw) {
		bottomLine(t, write, "")
		return "", ""
	}
	there := make([]string, 0, len(files))
	for i, f := range files {
		bottomLine(t, write, i18n.T("peerview.drop_sending", i+1, len(files), names[i]))
		data, err := os.ReadFile(f)
		if err != nil {
			return "", i18n.T("peerview.drop_failed", err.Error())
		}
		pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		p, err := c.Put(pctx, names[i], data)
		cancel()
		if err != nil {
			why := err.Error()
			if peer.IsRefused(err) || errors.Is(err, peer.ErrForbidden) {
				why = i18n.T("peerview.drop_refused")
			}
			return "", i18n.T("peerview.drop_failed", why)
		}
		there = append(there, quotePath(p))
	}
	bottomLine(t, write, i18n.T("peerview.drop_sent", len(files), w.Name))
	return strings.Join(there, " ") + " ", ""
}

// quotePath is a path as a terminal pastes a dropped file: as it is when
// it is plain, else in single quotes.
func quotePath(p string) string {
	if strings.IndexFunc(p, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("/._-:", r)
	}) < 0 {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// humanSize is n bytes for a person: 980 B, 12 KB, 1.2 MB.
func humanSize(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1000*1000:
		return fmt.Sprintf("%d KB", (n+500)/1000)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1e6)
}

var _ Dropper = (*fileops.System)(nil)
