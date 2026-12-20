package cli

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/accounts"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestAccountCLI (D217): `imux account ls` lists Main and the environments
// that are Claude accounts, never a value; rename names one; an unknown
// account is an error.
func TestAccountCLI(t *testing.T) {
	testutil.Isolate(t)
	i18n.SetLocale("en")
	testutil.WriteFile(t, envfile.Path("glm"), []byte("ANTHROPIC_AUTH_TOKEN=secret-token-42\n"))
	testutil.WriteFile(t, envfile.Path("proxy"), []byte("HTTPS_PROXY=http://proxy.invalid\n"))
	out, _, code := runCLI(t, "account", "ls")
	if code != ExitOK || out != "main\tMain\nglm\tGlm\n" || strings.Contains(out, "secret") {
		t.Fatalf("ls %d %q", code, out)
	}
	if _, _, code := runCLI(t, "account", "rename", "main", "Work", "plan"); code != ExitOK {
		t.Fatalf("rename exit %d", code)
	}
	if accounts.Label("") != "Work plan" {
		t.Fatalf("label %q", accounts.Label(""))
	}
	if _, errOut, code := runCLI(t, "account", "rename", "proxy", "X"); code == ExitOK || !strings.Contains(errOut, "no Claude account named proxy") {
		t.Fatalf("rename of a non-account: %d %q", code, errOut)
	}
}
