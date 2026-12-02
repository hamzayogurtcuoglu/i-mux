package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

// TestPhoneRelayStatus (D136): through a relay the phone opens the app on
// GitHub Pages, not a page of the relay's, which only says to pair again.
func TestPhoneRelayStatus(t *testing.T) {
	t.Setenv("IMUX_PHONE_APP", "")
	old := version.Version
	version.Version = "0.86.2"
	t.Cleanup(func() { version.Version = old })
	st := &phone.Store{Dir: t.TempDir()}
	r, err := st.SetRelay("https://relay.example.com", "secret")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	phoneRelayStatus(&Env{Stdout: &out}, st)
	if s := out.String(); !strings.Contains(s, "https://hamzayogurtcuoglu.github.io/i-mux/app/v0.86.2/") ||
		!strings.Contains(s, "https://relay.example.com") || strings.Contains(s, "/r/"+r.Room) {
		t.Fatalf("relay line: %q", s)
	}
}
