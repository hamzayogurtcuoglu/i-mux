package cli

import (
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestAloneLists (D177): `imux peer` and `imux machine` alone list, as their
// ls does, where they printed their usage as an error.
func TestAloneLists(t *testing.T) {
	testutil.Isolate(t)
	for _, cmd := range []string{"peer", "machine"} {
		alone, errAlone, code := runCLI(t, cmd)
		ls, _, lsCode := runCLI(t, cmd, "ls")
		if code != ExitOK || lsCode != ExitOK || alone != ls || alone == "" {
			t.Errorf("%s alone: %d %q (stderr %q); ls: %d %q", cmd, code, alone, errAlone, lsCode, ls)
		}
	}
}
