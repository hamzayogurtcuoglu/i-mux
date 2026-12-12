package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/qr"
	"github.com/hamzayogurtcuoglu/i-mux/internal/remotedialog"
)

// remoteBackend is what the Connect dialog asks done (D156): `imux
// remote`'s own functions, quiet, and the sidebars redrawn after a change.
type remoteBackend struct {
	e    *Env
	st   *phone.Store
	self string
}

func (b *remoteBackend) quiet() *Env { return &Env{Stdout: discard{}, Stderr: discard{}} }

// Status reads access, the relay, Tailscale's https and the devices from
// the server's files.
func (b *remoteBackend) Status() remotedialog.Status {
	set := b.st.Settings()
	s := remotedialog.Status{On: set.On, Running: b.st.Running() != nil, Via: "lan", HTTPS: set.HTTPS}
	if r := b.st.Relay(); r != nil {
		s.Via, s.Relay, s.RelayState = "relay", relayHost(r.URL), b.st.RelayState().State
	} else if set.HTTPS {
		s.Via = "https"
	}
	ds, _ := b.st.Devices()
	for _, d := range ds {
		dv := remotedialog.Device{ID: d.ID, Name: d.Name, ReadOnly: d.ReadOnly, Guest: d.Guest}
		if d.Seen > 0 {
			dv.Seen = time.Unix(d.Seen, 0)
		}
		s.Devices = append(s.Devices, dv)
	}
	return s
}

// relayHost is a relay's address without its scheme.
func relayHost(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.TrimSuffix(u, "/")
}

func (b *remoteBackend) Pair(guest bool) (remotedialog.Pairing, error) {
	p, err := newPairing(b.st, b.self, guest)
	b.changed()
	return p, err
}

func (b *remoteBackend) CancelPairing() { b.st.CancelPairing() }

// QR is the code's lines: half blocks, dark on light whatever the theme,
// so a camera reads it; level L and a 2-module border, as small as a
// screen allows (D158); and the same code a third smaller in sextants,
// for a popup too short for it (D189).
func (b *remoteBackend) QR(url string) (lines, small []string, err error) {
	code, err := qr.EncodeCompact(url)
	if err != nil {
		return nil, nil, err
	}
	split := func(s string) []string { return strings.Split(strings.TrimRight(s, "\n"), "\n") }
	return split(code.TerminalQuiet(2)), split(code.TerminalSmall(2)), nil
}

// Copy puts text on this computer's clipboard, as the editor's Copy.
func (b *remoteBackend) Copy(text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return (&fileops.System{}).CopyText(ctx, text)
}

func (b *remoteBackend) SetOn(on bool) error {
	defer b.changed()
	if !on {
		phoneOff(b.st)
		return nil
	}
	return phoneOn(b.quiet(), b.st, b.self)
}

func (b *remoteBackend) SetRelay(link string) error {
	u, sec, err := phone.ParseRelayLink(link)
	if err != nil {
		return fmt.Errorf("%s", i18n.T("phone.relay_needs_secret"))
	}
	defer b.changed()
	return phoneSetRelay(b.quiet(), b.st, b.self, u, sec)
}

func (b *remoteBackend) RelayOff() error {
	defer b.changed()
	return b.st.ClearRelay()
}

func (b *remoteBackend) SetHTTPS(on bool) error {
	defer b.changed()
	if on {
		return phoneHTTPSOn(b.quiet(), b.st, b.self)
	}
	return phoneHTTPSOff(b.quiet(), b.st)
}

func (b *remoteBackend) SetReadOnly(id string, ro bool) error {
	defer b.changed()
	return b.st.SetReadOnly(id, ro)
}

func (b *remoteBackend) Forget(id string) error {
	defer b.changed()
	return b.st.Forget(id)
}

// changed redraws the sidebars' Remote views.
func (b *remoteBackend) changed() { refreshRemote(b.e) }

// remoteDialog is the Connect dialog (D156) on this terminal, on page.
func remoteDialog(e *Env, st *phone.Store, self string, page int) error {
	in, ok := e.Stdin.(*os.File)
	out, ok2 := e.Stdout.(*os.File)
	if !ok || !ok2 || !isTerminal(in) {
		return phonePair(e, st, self, false, false)
	}
	m := remotedialog.New(&remoteBackend{e: e, st: st, self: self}, page, time.Now)
	return remotedialog.Run(m, in, out)
}
