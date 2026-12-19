//go:build !windows

package cli

import (
	"syscall"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestSetupKeepsUmask (D215): an imux process leaves the user's umask as it
// is, so the engine, the agents and git it starts make files as the user's
// own terminal would.
func TestSetupKeepsUmask(t *testing.T) {
	testutil.Isolate(t)
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	setup()
	if got := syscall.Umask(0o022); got != 0o022 {
		t.Fatalf("setup set the umask to %o", got)
	}
}
