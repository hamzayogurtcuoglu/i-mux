package phone

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// save sends text as file-save does: in parts of SavePart characters.
func (p *phone) save(path, hash, text string, crlf bool) (int, map[string]any) {
	p.t.Helper()
	r := []rune(text)
	parts := max(1, (len(r)+SavePart-1)/SavePart)
	id := "s" + hash[:8]
	for i := range parts {
		chunk := string(r[min(i*SavePart, len(r)):min((i+1)*SavePart, len(r))])
		c := map[string]any{"op": "file-save", "project": "api", "path": path, "hash": hash, "save": id, "part": i, "parts": parts, "text": chunk, "crlf": crlf}
		if i < parts-1 {
			if code := p.cmd(c); code != http.StatusNoContent {
				return code, nil
			}
			continue
		}
		return p.reply(c)
	}
	return 0, nil
}

// TestFileSave (D127): a text file read whole is editable with its hash; a
// save in parts writes it, its mode kept; a stale hash is refused and the
// file left as it is; outside the project, .git, a new file and a binary
// file are refused, and so is a phone that only watches. CRLF stays CRLF.
func TestFileSave(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(dir, "notes.md"), "old\n")
	if err := os.Chmod(filepath.Join(dir, "notes.md"), 0o640); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "win.txt"), "a\r\nb\r\n")
	writeFile(t, filepath.Join(dir, "bin.dat"), "a\x00b")
	writeFile(t, filepath.Join(dir, ".git", "config"), "[core]\n")
	writeFile(t, filepath.Join(outside, "secret"), "nope")
	p, st := newPhone(t, &folderEngine{dir: dir})

	read := func(path string) map[string]any {
		t.Helper()
		code, m := p.reply(map[string]any{"op": "file", "project": "api", "path": path})
		if code != 200 {
			t.Fatalf("read %s: %d", path, code)
		}
		return m
	}
	m := read("notes.md")
	if m["editable"] != true || m["hash"] != hashOf([]byte("old\n")) {
		t.Fatalf("not editable: %v", m)
	}
	// Long enough for several parts, and not ASCII.
	text := strings.Repeat("ğüşiöç satır\n", 2*SavePart/13+50)
	code, out := p.save("notes.md", m["hash"].(string), text, false)
	if code != 200 || out["hash"] != hashOf([]byte(text)) {
		t.Fatalf("save: %d %v", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "notes.md")); string(b) != text {
		t.Fatalf("written: %d bytes, want %d", len(b), len(text))
	}
	if fi, _ := os.Stat(filepath.Join(dir, "notes.md")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode: %v", fi.Mode())
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".notes.md.imux*")); len(leftovers) > 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}

	// Saved with the hash it was read with before: changed meanwhile.
	if code, _ := p.save("notes.md", m["hash"].(string), "mine\n", false); code != http.StatusConflict {
		t.Fatalf("stale save: %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "notes.md")); string(b) != text {
		t.Fatal("a stale save wrote the file")
	}

	w := read("win.txt")
	if w["crlf"] != true {
		t.Fatalf("crlf not told: %v", w)
	}
	if code, _ := p.save("win.txt", w["hash"].(string), "a\nb\nc\n", true); code != 200 {
		t.Fatalf("crlf save: %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "win.txt")); string(b) != "a\r\nb\r\nc\r\n" {
		t.Fatalf("crlf written: %q", b)
	}

	if m := read("bin.dat"); m["editable"] == true {
		t.Fatal("a binary file is editable")
	}
	h := hashOf([]byte("x"))
	for _, path := range []string{"../" + filepath.Base(outside) + "/secret", ".git/config", "new.txt", "bin.dat", ""} {
		if code, _ := p.save(path, h, "x", false); code == 200 || code == http.StatusNoContent {
			t.Errorf("saved %q: %d", path, code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err == nil {
		t.Fatal("a new file was made")
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "secret")); string(b) != "nope" {
		t.Fatal("a file outside the project was written")
	}

	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	m = read("notes.md")
	if code, _ := p.save("notes.md", m["hash"].(string), "x", false); code != http.StatusForbidden {
		t.Fatalf("a watching phone saved: %d", code)
	}
}
