package oldnames

import "testing"

func TestEnv(t *testing.T) {
	t.Setenv(EnvPrefix+"BIN", "")
	t.Setenv(oldEnvPrefix+"BIN", "/old/imux-core")
	if got := Env("BIN"); got != "/old/imux-core" {
		t.Fatalf("the old name: %q", got)
	}
	t.Setenv(EnvPrefix+"BIN", "/new/imux-core")
	if got := Env("BIN"); got != "/new/imux-core" {
		t.Fatalf("the new name first: %q", got)
	}
}
