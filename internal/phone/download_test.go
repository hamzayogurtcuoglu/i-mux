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
	// The type is the content's (D132): HTML named .pdf, or a .pdf that links
	// to HTML, is only bytes to save; a PDF under any name is a PDF.
	writeFile(t, filepath.Join(dir, "fake.pdf"), "<html><script>1</script></html>")
	writeFile(t, filepath.Join(dir, "page.html"), "<html></html>")
	writeFile(t, filepath.Join(dir, "spec.data"), string(pdf))
	cases := map[string]string{"fake.pdf": "application/octet-stream", "page.html": "application/octet-stream", "spec.data": "application/pdf"}
	if err := os.Symlink("page.html", filepath.Join(dir, "manual.pdf")); err == nil {
		cases["manual.pdf"] = "application/octet-stream"
	} else {
		t.Logf("no symlink here: %v", err) // Windows without the right to make one
	}
	for path, want := range cases {
		if code, m := p.reply(map[string]any{"op": "download", "project": "api", "path": path}); code != 200 || m["mime"] != want {
			t.Errorf("%s: %d %v, want %s", path, code, m["mime"], want)
		}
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
