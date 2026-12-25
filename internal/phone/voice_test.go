package phone

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestVoiceButton (D219, T193.1, T193.2): the app has the 🎤, hidden until the
// browser has speech recognition on HTTPS; its script only fills the box
// (never sends, never posts the sound anywhere); no header turns the
// microphone off.
func TestVoiceButton(t *testing.T) {
	s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: &fakeEngine{}}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	get := func(p string) (string, http.Header) {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b), resp.Header
	}
	page, hd := get("/")
	if !strings.Contains(page, `id="mic"`) || !strings.Contains(page, `aria-label="Voice" hidden`) {
		t.Error("no hidden 🎤 in the page")
	}
	if pp := hd.Get("Permissions-Policy"); strings.Contains(pp, "microphone=()") {
		t.Errorf("the microphone is turned off: %q", pp)
	}
	js, _ := get("/app.js")
	start := strings.Index(js, "// --- D219")
	end := strings.Index(js, "// scaled is the photo")
	if start < 0 || end < start {
		t.Fatal("no voice code in app.js")
	}
	code := js[start:end]
	for _, want := range []string{"webkitSpeechRecognition", "window.isSecureContext", "interimResults", `"tr-TR"`, `"en-US"`, "visibilitychange"} {
		if !strings.Contains(code, want) {
			t.Errorf("the voice code lacks %s", want)
		}
	}
	// It listens on a tap that ended (a click): a phone's browser gives the
	// microphone to nothing earlier (T193.2).
	if !strings.Contains(code, `mic.addEventListener("click"`) {
		t.Error("the 🎤 does not listen on a click")
	}
	if i := strings.Index(code, `mic.addEventListener("pointerdown"`); i < 0 || strings.Contains(code[i:i+400], "micStart") {
		t.Error("a finger put down starts listening")
	}
	for _, never := range []string{"fetch(", "seal(", "requestSubmit", ".submit(", "getUserMedia", "send("} {
		if strings.Contains(code, never) {
			t.Errorf("the voice code does %s: it must only fill the box", never)
		}
	}
}
