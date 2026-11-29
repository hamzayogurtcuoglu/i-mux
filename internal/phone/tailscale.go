package phone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// HTTPS over Tailscale (D120): `tailscale serve` gives the phone server an
// https address inside the tailnet, so a phone on Tailscale gets the
// notifications and the lock (D117) without a relay.

// HTTPSPort is where Tailscale serves the phone: not 443, so a user's own
// serve is never touched, and outside the phone server's 7655–7674.
const HTTPSPort = 7643

// TailscaleAdmin is where a tailnet's HTTPS certificates are turned on.
const TailscaleAdmin = "https://login.tailscale.com/admin/dns"

// Tailscale is the tailscale CLI.
type Tailscale struct{ Bin string }

// FindTailscale is the tailscale CLI on PATH, else where the macOS app and
// the Windows installer put it; nil when there is none.
func FindTailscale() *Tailscale {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return &Tailscale{Bin: p}
	}
	cands := []string{"/Applications/Tailscale.app/Contents/MacOS/Tailscale"}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		cands = append(cands, filepath.Join(pf, "Tailscale", "tailscale.exe"))
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return &Tailscale{Bin: c}
		}
	}
	return nil
}

// TSStatus is what i-mux needs of `tailscale status`.
type TSStatus struct {
	Running bool
	Name    string // the machine's MagicDNS name, without the final dot
	HTTPS   bool   // the tailnet has HTTPS certificates
}

func (t *Tailscale) run(ctx context.Context, d time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	out, err := exec.CommandContext(ctx, t.Bin, args...).CombinedOutput()
	return string(out), err
}

// Status reads `tailscale status --json`.
func (t *Tailscale) Status(ctx context.Context) (TSStatus, error) {
	out, err := t.run(ctx, 10*time.Second, "status", "--json")
	var raw struct {
		BackendState string
		CertDomains  []string
		Self         struct{ DNSName string }
	}
	if jerr := json.Unmarshal([]byte(out), &raw); jerr != nil {
		if err == nil {
			err = jerr
		}
		return TSStatus{}, err
	}
	return TSStatus{
		Running: raw.BackendState == "Running",
		Name:    strings.TrimSuffix(raw.Self.DNSName, "."),
		HTTPS:   len(raw.CertDomains) > 0,
	}, nil
}

// HTTPSURL is the phone's https address on the machine called name.
func HTTPSURL(name string) string { return "https://" + name + ":" + strconv.Itoa(HTTPSPort) }

// Errors of Serve, each with what the user does about it.
var (
	ErrTSOperator = errors.New("phone: tailscale serve needs root here")
)

// TSApproval means the tailnet asks the user to allow serve, at URL.
type TSApproval struct{ URL string }

func (e *TSApproval) Error() string { return "phone: tailscale serve waits for approval at " + e.URL }

var loginURL = regexp.MustCompile(`https://login\.tailscale\.com/\S+`)

// Serve points Tailscale's https at HTTPSPort to the phone server's port.
func (t *Tailscale) Serve(ctx context.Context, port int) error {
	out, err := t.run(ctx, 20*time.Second, "serve", "--bg", "--https="+strconv.Itoa(HTTPSPort), "http://127.0.0.1:"+strconv.Itoa(port))
	if u := loginURL.FindString(out); u != "" {
		return &TSApproval{URL: u}
	}
	if err == nil {
		return nil
	}
	low := strings.ToLower(out)
	if strings.Contains(low, "access denied") || strings.Contains(low, "permission denied") || strings.Contains(low, "operator") {
		return ErrTSOperator
	}
	if msg := strings.TrimSpace(out); msg != "" {
		return fmt.Errorf("tailscale serve: %s", msg)
	}
	return err
}

// Unserve removes i-mux's serve, and only it.
func (t *Tailscale) Unserve(ctx context.Context) error {
	_, err := t.run(ctx, 10*time.Second, "serve", "--https="+strconv.Itoa(HTTPSPort), "off")
	return err
}

// SetHTTPS records whether the phone is served over Tailscale's https.
func (s *Store) SetHTTPS(on bool) error {
	st := s.Settings()
	st.HTTPS = on
	return s.write("settings.json", st)
}

// TailscaleHTTPS is the phone's https address when it is on and Tailscale
// can serve it now, else "".
func (s *Store) TailscaleHTTPS(ctx context.Context) string {
	if !s.Settings().HTTPS {
		return ""
	}
	ts := FindTailscale()
	if ts == nil {
		return ""
	}
	st, err := ts.Status(ctx)
	if err != nil || !st.Running || !st.HTTPS || st.Name == "" {
		return ""
	}
	return HTTPSURL(st.Name)
}
