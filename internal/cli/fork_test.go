package cli

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// imux fork takes a place among right, left, down, up and tab, and no
// positional argument (D154).
func TestForkUsage(t *testing.T) {
	testutil.Isolate(t)
	for _, args := range [][]string{
		{"fork", "--place", "middle"},
		{"fork", "claude"},
	} {
		_, stderr, code := runCLI(t, args...)
		if code != ExitUsage || !strings.Contains(stderr, "fork [--place right|left|down|up|tab]") {
			t.Errorf("%q: exit %d, %q", args, code, stderr)
		}
	}
}
