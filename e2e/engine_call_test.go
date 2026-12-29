//go:build e2e

package e2e

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestEngineCallTimeout (T158.11): an engine command that never answers ends
// after the limit with an error that says so, instead of holding the run.
func TestEngineCallTimeout(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(hangEnv, "1")
	start := time.Now()
	_, err = runEngine(time.Second, "", self, "-test.run=^$")
	if err == nil || !strings.Contains(err.Error(), "no answer in 1s") {
		t.Fatalf("a hung call: %v", err)
	}
	if d := time.Since(start); d > scaled(15*time.Second) {
		t.Fatalf("a hung call ended after %v", d)
	}
}
