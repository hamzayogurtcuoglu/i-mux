package phone

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// TestDownload (D131): a file's name, type and bytes; never a folder,
// .git, a file outside the project or one over MaxDownload; a phone that
// only watches may download.
func TestDownload(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	pdf := append([]byte("%PDF-1.7\n"), 0, 1, 2, 255)
	writeFile(t, filepath.Join(dir, "docs", "Spec.pdf"), string(pdf))
	writeFile(t, filepath.Join(dir, ".git", "config"), "[core]\n")
	writeFile(t, filepath.Join(dir, "blob.bin"), "x")
	writeFile(t, filepath.Join(outside, "secret"), "nope")
	if err := os.Truncate(filepath.Join(dir, "blob.bin"), MaxDownload+1); err != nil {
		t.Fatal(err)
	}
	p, st := newPhone(t, &folderEngine{dir: dir})

	code, m := p.reply(map[string]any{"op": "download", "project": "api", "path": "docs/Spec.pdf"})
	if code != 200 || m["name"] != "Spec.pdf" || m["mime"] != "application/pdf" {
		t.Fatalf("download: %d %v", code, m["name"])
	}
	if b, err := base64.StdEncoding.DecodeString(m["data"].(string)); err != nil || !bytes.Equal(b, pdf) {
		t.Fatalf("bytes: %q %v", b, err)
	}
	if code, _ := p.reply(map[string]any{"op": "download", "project": "api", "path": "blob.bin"}); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large: %d", code)
	}
	for _, path := range []string{"docs", ".git/config", "../" + filepath.Base(outside) + "/secret", "nope.txt"} {
		if code, _ := p.reply(map[string]any{"op": "download", "project": "api", "path": path}); code != http.StatusNotFound {
			t.Errorf("%q: %d", path, code)
		}
	}
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if code, _ := p.reply(map[string]any{"op": "download", "project": "api", "path": "docs/Spec.pdf"}); code != 200 {
		t.Fatalf("a watching phone: %d", code)
	}
}
