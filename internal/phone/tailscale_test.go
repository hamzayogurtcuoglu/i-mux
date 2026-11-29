package phone

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The test binary is the fake tailscale CLI when IMUX_FAKE_TAILSCALE is
// set: it records its arguments and answers as the test says (D120).
func TestMain(m *testing.M) {
	if dir := os.Getenv("IMUX_FAKE_TAILSCALE"); dir != "" {
		os.Exit(fakeTailscale(dir, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeTailscale(dir string, args []string) int {
	f, _ := os.OpenFile(filepath.Join(dir, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintln(f, strings.Join(args, " "))
	f.Close()
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	switch {
	case len(args) >= 1 && args[0] == "status":
		fmt.Print(read("status.json"))
		return 0
	case len(args) >= 1 && args[0] == "serve":
		fmt.Print(read("serve.out"))
		if read("serve.fail") != "" {
			return 1
		}
		return 0
	}
	return 2
}

// fakeTS is a fake CLI in a folder the test fills.
func fakeTS(t *testing.T, status, serveOut string, fail bool) (*Tailscale, func() []string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("IMUX_FAKE_TAILSCALE", dir)
	_ = os.WriteFile(filepath.Join(dir, "status.json"), []byte(status), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "serve.out"), []byte(serveOut), 0o600)
	if fail {
		_ = os.WriteFile(filepath.Join(dir, "serve.fail"), []byte("1"), 0o600)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &Tailscale{Bin: exe}, func() []string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
}

const tsRunning = `{"BackendState":"Running","CertDomains":["mac.tail1.ts.net"],"Self":{"DNSName":"mac.tail1.ts.net."}}`

// TestTailscaleStatus: running, the name without its dot, and whether the
// tailnet has certificates.
func TestTailscaleStatus(t *testing.T) {
	ts, _ := fakeTS(t, tsRunning, "", false)
	st, err := ts.Status(context.Background())
	if err != nil || !st.Running || !st.HTTPS || st.Name != "mac.tail1.ts.net" {
		t.Fatalf("status: %+v %v", st, err)
	}
	ts, _ = fakeTS(t, `{"BackendState":"Running","CertDomains":null,"Self":{"DNSName":"mac.tail1.ts.net."}}`, "", false)
	if st, _ := ts.Status(context.Background()); st.HTTPS {
		t.Fatal("no certificates read as HTTPS")
	}
	ts, _ = fakeTS(t, `{"BackendState":"NeedsLogin","Self":{}}`, "", false)
	if st, _ := ts.Status(context.Background()); st.Running {
		t.Fatal("NeedsLogin read as running")
	}
	if HTTPSURL("mac.tail1.ts.net") != "https://mac.tail1.ts.net:7643" {
		t.Fatal(HTTPSURL("mac.tail1.ts.net"))
	}
}

// TestTailscaleServe: serve and unserve touch only i-mux's port; an
// approval link and Linux's operator come back as what to do.
func TestTailscaleServe(t *testing.T) {
	ts, calls := fakeTS(t, tsRunning, "Available within your tailnet:\nhttps://mac.tail1.ts.net:7643/\n", false)
	ctx := context.Background()
	if err := ts.Serve(ctx, 7655); err != nil {
		t.Fatal(err)
	}
	if err := ts.Unserve(ctx); err != nil {
		t.Fatal(err)
	}
	got := calls()
	if len(got) != 2 || got[0] != "serve --bg --https=7643 http://127.0.0.1:7655" || got[1] != "serve --https=7643 off" {
		t.Fatalf("calls: %q", got)
	}

	ts, _ = fakeTS(t, tsRunning, "Serve is not enabled on your tailnet.\nTo enable, visit:\n\n         https://login.tailscale.com/f/serve?node=abc123\n", false)
	var ap *TSApproval
	if err := ts.Serve(ctx, 7655); !errors.As(err, &ap) || ap.URL != "https://login.tailscale.com/f/serve?node=abc123" {
		t.Fatalf("approval: %v", err)
	}
	ts, _ = fakeTS(t, tsRunning, "Access denied: serve config denied\nUse 'sudo tailscale serve ...' or 'tailscale set --operator=$USER'\n", true)
	if err := ts.Serve(ctx, 7655); !errors.Is(err, ErrTSOperator) {
		t.Fatalf("operator: %v", err)
	}
	ts, _ = fakeTS(t, tsRunning, "something else broke\n", true)
	if err := ts.Serve(ctx, 7655); err == nil || !strings.Contains(err.Error(), "something else broke") {
		t.Fatalf("other: %v", err)
	}
}

// TestHTTPSSetting: on and off are kept apart from the server's own on.
func TestHTTPSSetting(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	if err := st.SetHTTPS(true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetOn(true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetOn(false); err != nil {
		t.Fatal(err)
	}
	if s := st.Settings(); s.On || !s.HTTPS {
		t.Fatalf("settings: %+v", s)
	}
}
