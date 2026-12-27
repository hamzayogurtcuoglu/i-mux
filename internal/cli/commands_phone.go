package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/qr"
	"github.com/hamzayogurtcuoglu/i-mux/internal/remotedialog"
	"github.com/hamzayogurtcuoglu/i-mux/internal/selfexec"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:    "remote",
		Summary: "cmd.remote",
		Args:    "[on | off | toggle | connect [--guest] | settings | devices [--json] | readonly <device> on|off | forget <device> | relay [<link> | <url> --secret S | off] | https [on|off]] [--popup]",
		Run:     runPhone,
	})
	// Its name before D155, for scripts.
	register(&command{
		Name:   "phone",
		Hidden: true,
		Run:    runPhone,
	})
	register(&command{
		Name:   phone.ServeCommand,
		Hidden: true,
		Run:    runPhoneServe,
	})
	// Its name before D174: a server an older i-mux started restarts with
	// a new binary under it (D171).
	register(&command{
		Name:   "__phone-serve",
		Hidden: true,
		Run:    runPhoneServe,
	})
}

const phoneUsage = "remote [on | off | toggle | connect [--guest] | settings | devices [--json] | readonly <device> on|off | forget <device> | relay [<link> | <url> --secret S | off] | https [on|off]] [--popup]"

// runPhone is `imux remote` (D155; `imux phone` before it, D104): the
// server on and off, pairing a device with a QR code or its link, and the
// paired devices.
func runPhone(e *Env, args []string) error {
	fs := newFlags(e, "remote")
	popup := fs.Bool("popup", false, "the Connect dialog (Remote's Connect a device…)")
	asJSON := fs.Bool("json", false, "devices: print JSON")
	secret := fs.String("secret", "", "relay: the relay's secret (imux-relay prints it)")
	paneF := fs.String("pane", "", "device-menu: the sidebar's pane")
	clientF := fs.String("client", "", "device-menu: the client")
	confirm := fs.Bool("confirm", false, "device-menu: ask before removing it")
	guestF := fs.Bool("guest", false, "connect: the code is for someone else: agents only, watching first (D160)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	st := phone.DefaultStore()
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if *popup {
		// The Connect dialog (D156): Remote's Connect a device… and
		// Connection settings….
		page := remotedialog.PageConnect
		if len(pos) > 0 && pos[0] == "settings" {
			page = remotedialog.PageConnection
		}
		return remoteDialog(e, st, self, page)
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", phoneUsage)}
	if len(pos) == 0 {
		phoneStatus(e, st)
		return nil
	}
	// What changes access or a device shows in the Remote views at once.
	defer func() {
		switch pos[0] {
		case "on", "off", "toggle", "readonly", "forget", "relay", "https":
			refreshRemote(e)
		}
	}()
	switch pos[0] {
	case "on":
		return phoneOn(e, st, self)
	case "off":
		phoneOff(st)
		fmt.Fprintln(e.Stdout, i18n.T("phone.turned_off"))
		return nil
	case "toggle":
		// The Remote view's On / Off pill (D155).
		if st.Settings().On {
			phoneOff(st)
			return nil
		}
		return phoneOn(&Env{Stdout: discard{}, Stderr: e.Stderr}, st, self)
	case "device-menu":
		if len(pos) != 2 {
			return usage
		}
		w, _, err := newWorkspace(e, false)
		if err != nil {
			return err
		}
		m := w.DeviceMenu(st, pos[1], *paneF, *clientF)
		if *confirm {
			m = w.DeviceRemoveMenu(st, pos[1], *paneF, *clientF)
		}
		return w.Show(context.Background(), m, *clientF, *paneF)
	case "pair", "connect":
		return phonePair(e, st, self, false, *guestF)
	case "settings":
		phoneStatus(e, st)
		return nil
	case "devices":
		ds, err := st.Devices()
		if err != nil {
			return err
		}
		if *asJSON {
			for i := range ds {
				ds[i].Key = "" // never printed
			}
			if ds == nil {
				ds = []phone.Device{}
			}
			enc := json.NewEncoder(e.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(ds)
		}
		phoneDevices(e, ds)
		return nil
	case "readonly":
		if len(pos) != 3 || (pos[2] != "on" && pos[2] != "off") {
			return usage
		}
		d, err := findDevice(st, pos[1])
		if err != nil {
			return err
		}
		return st.SetReadOnly(d.ID, pos[2] == "on")
	case "forget":
		if len(pos) != 2 {
			return usage
		}
		d, err := findDevice(st, pos[1])
		if err != nil {
			return err
		}
		if err := st.Forget(d.ID); err != nil {
			return err
		}
		fmt.Fprintln(e.Stdout, i18n.T("phone.forgotten", d.Name))
		return nil
	case "https":
		switch {
		case len(pos) == 1:
			phoneHTTPSStatus(e, st)
			return nil
		case len(pos) == 2 && pos[1] == "on":
			return phoneHTTPSOn(e, st, self)
		case len(pos) == 2 && pos[1] == "off":
			return phoneHTTPSOff(e, st)
		}
		return usage
	case "relay":
		switch {
		case len(pos) == 1:
			phoneRelayStatus(e, st)
			return nil
		case len(pos) == 2 && pos[1] == "off":
			if err := st.ClearRelay(); err != nil {
				return err
			}
			fmt.Fprintln(e.Stdout, i18n.T("phone.relay_off"))
			return nil
		case len(pos) == 2:
			u, sec := pos[1], *secret
			if sec == "" {
				// The link imux-relay prints: https://host#secret.
				var err error
				if u, sec, err = phone.ParseRelayLink(u); err != nil {
					return &UsageError{Msg: i18n.T("phone.relay_needs_secret")}
				}
			}
			return phoneSetRelay(e, st, self, u, sec)
		}
		return usage
	}
	return usage
}

// phoneSetRelay checks the relay, saves it and turns the server on, which
// dials it (D115).
func phoneSetRelay(e *Env, st *phone.Store, self, rawURL, secret string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := phone.CheckRelay(ctx, rawURL, secret); err != nil {
		return err
	}
	r, err := st.SetRelay(rawURL, secret)
	if err != nil {
		return err
	}
	if err := st.SetOn(true); err != nil {
		return err
	}
	if _, err := st.Ensure(self); err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.relay_set", r.URL))
	// The server reads the relay within seconds; say how it went.
	for i := 0; i < 40; i++ {
		if s := st.RelayState().State; s == "connected" || s == "refused" {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	phoneRelayStatus(e, st)
	return nil
}

// phoneRelayStatus is the relay's line: where the phone opens i-mux through
// it, the app on GitHub Pages (D136), the relay and its state, or how to
// set one up.
func phoneRelayStatus(e *Env, st *phone.Store) {
	r := st.Relay()
	if r == nil {
		fmt.Fprintln(e.Stdout, i18n.T("phone.relay_none"))
		return
	}
	state := i18n.T("phone.relay_connecting")
	rs := st.RelayState()
	switch {
	case st.Running() == nil:
		state = i18n.T("phone.relay_server_off")
	case rs.State == "connected":
		state = i18n.T("phone.relay_connected")
	case rs.State == "refused":
		state = i18n.T("phone.relay_refused", rs.Error)
	case rs.Error != "":
		state = i18n.T("phone.relay_connecting") + " " + rs.Error
	}
	ver, _, _ := version.Info()
	fmt.Fprintf(e.Stdout, "  %s/%s/  (%s, %s: %s)\n", phone.AppBase(), phone.AppVersion(ver), r.URL, i18n.T("phone.via_relay"), state)
}

// runPhoneServe is the Remote server (`imux __remote-serve`, D174; started by `imux phone
// on`).
func runPhoneServe(_ *Env, _ []string) error {
	engine.Detach() // whoever started it (D175)
	eng := &phone.CoreEngine{T: engine.New(paths.EngineConf())}
	// What the phone's actions run, and the CLIs it may pick (D116).
	if self, err := os.Executable(); err == nil {
		eng.Self = self
	}
	// Auto-approve, as the config says now (D118).
	// Allow from a notification takes the approve words (D137).
	eng.Words = func() []string {
		cfg, _, err := config.Load(paths.Config())
		if err != nil {
			return nil
		}
		return cfg.ApproveWords
	}
	eng.ApproveOn = func() bool {
		cfg, _, err := config.Load(paths.Config())
		return err == nil && cfg.OnPermission == "approve"
	}
	if cfg, _, err := config.Load(paths.Config()); err == nil {
		for _, a := range agent.Ordered(cfg) {
			if agent.Resolve(cfg, a.ID, nil).Installed {
				eng.CLIs = append(eng.CLIs, phone.CLI{ID: string(a.ID), Name: a.Short, Commander: workspace.CanCommand(a.ID)})
			}
		}
	}
	// The desktop's theme, read at each phone's connection (D110).
	look := func() phone.Look {
		cfg, _, err := config.Load(paths.Config())
		if err != nil {
			return phone.Look{}
		}
		return phone.LookOf(cfg.Theme)
	}
	// A new imux binary installed: the server stops and starts again with
	// it (D171), as the watcher does, so no old one answers unseen; once no
	// remote command runs, at the latest when the longest could have ended
	// (D175).
	stamp := selfexec.Take()
	upgraded, err := untilUpgraded(context.Background(), stamp.Changed, phone.CloseRemoteWork, 5*time.Second, phone.RWMaxTimeout+time.Minute, func(ctx context.Context) error {
		return phone.ServeFollowing(ctx, phone.DefaultStore(), eng, look, stamp.Path)
	})
	if upgraded {
		// The new binary, under the server's name now (D174).
		return stamp.Exec([]string{os.Args[0], phone.ServeCommand})
	}
	return err
}

// untilUpgraded runs serve until it ends, or until changed (looked at every
// every) says the binary was replaced and idle (force after maxWait) says
// nothing runs that the restart would cut (D175): serve's context is then
// cancelled and waited for, and upgraded is true.
func untilUpgraded(ctx context.Context, changed func() bool, idle func(force bool) bool, every, maxWait time.Duration, serve func(context.Context) error) (upgraded bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	seen := make(chan struct{})
	go func() {
		var seenAt time.Time // when the new binary was seen
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if seenAt.IsZero() {
					if !changed() {
						continue
					}
					seenAt = time.Now()
				}
				if idle(time.Since(seenAt) >= maxWait) {
					close(seen)
					cancel()
					return
				}
			}
		}
	}()
	err = serve(ctx)
	select {
	case <-seen:
		return true, nil
	default:
		return false, err
	}
}

func phoneOn(e *Env, st *phone.Store, self string) error {
	if err := st.SetOn(true); err != nil {
		return err
	}
	info, err := st.Ensure(self)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.turned_on"))
	printAddresses(e, st, info.Port)
	return nil
}

func phoneOff(st *phone.Store) {
	// Tailscale's https goes with it, and comes back with on (D120).
	st.TurnOff(context.Background())
	st.StopServer()
}

// phoneHTTPSOn serves the phone over Tailscale's https (D120), after the
// checks that say what to do when it cannot.
func phoneHTTPSOn(e *Env, st *phone.Store, self string) error {
	ts := phone.FindTailscale()
	if ts == nil {
		return fmt.Errorf("%s", i18n.T("phone.ts_missing"))
	}
	ctx := context.Background()
	status, err := ts.Status(ctx)
	switch {
	case err != nil || !status.Running:
		return fmt.Errorf("%s", i18n.T("phone.ts_not_running"))
	case !status.HTTPS:
		return fmt.Errorf("%s", i18n.T("phone.ts_no_https", phone.TailscaleAdmin))
	}
	if err := st.SetOn(true); err != nil {
		return err
	}
	info, err := st.Ensure(self)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.ts_starting"))
	var approve *phone.TSApproval
	switch err := ts.Serve(ctx, info.Port); {
	case errors.As(err, &approve):
		return fmt.Errorf("%s", i18n.T("phone.ts_approve", approve.URL))
	case errors.Is(err, phone.ErrTSOperator):
		return fmt.Errorf("%s", i18n.T("phone.ts_operator"))
	case err != nil:
		return err
	}
	if err := st.SetHTTPS(true); err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.https_on", phone.HTTPSURL(status.Name)))
	return nil
}

func phoneHTTPSOff(e *Env, st *phone.Store) error {
	if ts := phone.FindTailscale(); ts != nil {
		_ = ts.Unserve(context.Background())
	}
	if err := st.SetHTTPS(false); err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.https_off"))
	return nil
}

func phoneHTTPSStatus(e *Env, st *phone.Store) {
	if u := st.TailscaleHTTPS(context.Background()); u != "" {
		fmt.Fprintf(e.Stdout, "  %s/  (%s)\n", u, i18n.T("phone.via_https"))
		return
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.https_none"))
}

// EnsurePhone brings the phone server back when it is on but not running
// (a restart of the computer), or runs another version (an update, D163):
// imux's start calls it.
func EnsurePhone() {
	st := phone.DefaultStore()
	if !st.Settings().On {
		return
	}
	if self, err := os.Executable(); err == nil {
		_, _ = st.Ensure(self)
	}
}

func printAddresses(e *Env, st *phone.Store, port int) {
	if u := st.TailscaleHTTPS(context.Background()); u != "" {
		fmt.Fprintf(e.Stdout, "  %s/  (%s)\n", u, i18n.T("phone.via_https"))
	}
	if st.Relay() != nil {
		phoneRelayStatus(e, st)
	}
	if st.ListenHost() != "" {
		return // only the relay and Tailscale's https reach it (D132)
	}
	addrs := phone.Addresses()
	if len(addrs) == 0 {
		fmt.Fprintln(e.Stdout, "  "+i18n.T("phone.no_network"))
		return
	}
	for _, a := range addrs {
		via := i18n.T("phone.via_lan")
		if a.Kind == "tailscale" {
			via = i18n.T("phone.via_tailscale")
		}
		fmt.Fprintf(e.Stdout, "  http://%s:%d  (%s)\n", a.IP, port, via)
	}
}

func phoneStatus(e *Env, st *phone.Store) {
	if i := st.Running(); i != nil {
		fmt.Fprintln(e.Stdout, i18n.T("phone.status_on"))
		printAddresses(e, st, i.Port)
	} else {
		fmt.Fprintln(e.Stdout, i18n.T("phone.status_off"))
	}
	ds, _ := st.Devices()
	fmt.Fprintln(e.Stdout)
	phoneDevices(e, ds)
}

func phoneDevices(e *Env, ds []phone.Device) {
	if len(ds) == 0 {
		fmt.Fprintln(e.Stdout, i18n.T("phone.no_devices"))
		return
	}
	fmt.Fprintln(e.Stdout, i18n.T("phone.devices"))
	tw := tabwriter.NewWriter(e.Stdout, 0, 0, 2, ' ', 0)
	for i, d := range ds {
		seen := i18n.T("phone.never")
		if d.Seen > 0 {
			seen = ago(time.Unix(d.Seen, 0))
		}
		ro := ""
		if d.ReadOnly {
			ro = i18n.T("phone.read_only")
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%s\n", i+1, d.Name, i18n.T("phone.seen", seen), ro)
	}
	_ = tw.Flush()
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return i18n.T("phone.just_now")
	case d < time.Hour:
		return i18n.T("phone.minutes_ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return i18n.T("phone.hours_ago", int(d/time.Hour))
	}
	return i18n.T("phone.days_ago", int(d/(24*time.Hour)))
}

// findDevice is a device by its number in the list, its name or its id.
func findDevice(st *phone.Store, which string) (*phone.Device, error) {
	ds, err := st.Devices()
	if err != nil {
		return nil, err
	}
	if n, err := strconv.Atoi(which); err == nil && n >= 1 && n <= len(ds) {
		return &ds[n-1], nil
	}
	for i := range ds {
		if ds[i].ID == which || strings.EqualFold(ds[i].Name, which) {
			return &ds[i], nil
		}
	}
	return nil, fmt.Errorf("%s", i18n.T("phone.no_such", which))
}

// newPairing turns the server on and makes a pairing (D104, D156): its
// link, the way it goes ("relay", "https", "lan", "tailscale") and when it
// expires.
func newPairing(st *phone.Store, self string, guest bool) (remotedialog.Pairing, error) {
	if err := st.SetOn(true); err != nil {
		return remotedialog.Pairing{}, err
	}
	info, err := st.Ensure(self)
	if err != nil {
		return remotedialog.Pairing{}, err
	}
	// Through the relay when one is set up (D115), else the LAN's address
	// (Tailscale's first: it reaches the device anywhere).
	relay := st.Relay()
	addrs := phone.Addresses()
	https := st.TailscaleHTTPS(context.Background()) // D120
	if relay == nil && len(addrs) == 0 && https == "" {
		return remotedialog.Pairing{}, fmt.Errorf("%s", i18n.T("phone.no_network"))
	}
	p, err := st.NewPairingFor(time.Now(), guest)
	if err != nil {
		return remotedialog.Pairing{}, err
	}
	out := remotedialog.Pairing{Expires: time.Unix(p.Expires, 0)}
	switch {
	case relay != nil:
		ver, _, _ := version.Info()
		out.URL, out.Via = phone.RelayPairURL(relay, p, ver), "relay"
	case https != "": // D120
		out.URL, out.Via = https+"/#p="+p.Token+"."+p.Key, "https"
	case addrs[0].Kind == "lan":
		out.URL, out.Via = phone.PairURL(addrs[0].IP, info.Port, p), "lan"
	default:
		out.URL, out.Via = phone.PairURL(addrs[0].IP, info.Port, p), "tailscale"
	}
	return out, nil
}

// pairNotes say how a pairing reaches this computer.
var pairNotes = map[string]string{"relay": "phone.relay_pair", "https": "phone.https_pair", "lan": "phone.lan_only", "tailscale": "phone.tailscale"}

// phonePair turns the server on, makes a pairing and shows its QR code and
// link, then waits for the device (or for the code to expire).
func phonePair(e *Env, st *phone.Store, self string, quiet, guest bool) error {
	before, _ := st.Devices()
	pr, err := newPairing(st, self, guest)
	if err != nil {
		return err
	}
	u, note := pr.URL, i18n.T(pairNotes[pr.Via])
	code, err := qr.Encode(u)
	if err != nil {
		return err
	}
	fmt.Fprint(e.Stdout, code.Terminal())
	fmt.Fprintln(e.Stdout)
	fmt.Fprintln(e.Stdout, i18n.T("phone.scan", int(phone.PairFor/time.Minute)))
	fmt.Fprintln(e.Stdout, "  "+u) // the link, for a browser on another computer (D157)
	fmt.Fprintln(e.Stdout, note)
	if quiet {
		return nil
	}
	deadline := time.Now().Add(phone.PairFor)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		if ds, _ := st.Devices(); len(ds) > len(before) {
			fmt.Fprintln(e.Stdout, "\n"+i18n.T("phone.paired", ds[len(ds)-1].Name))
			return nil
		}
	}
	st.CancelPairing()
	fmt.Fprintln(e.Stdout, "\n"+i18n.T("phone.expired"))
	return nil
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// showPhone opens the Connect dialog on client (`__menu --phone`: the
// rail's Phone before D155, which a sidebar started before an update may
// still ask for).
func showPhone(w *workspace.WS, client string) error {
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	c = append(c, "-E", "-w", "74", "-h", "95%")
	return w.T.Spawn(append(c, engine.Program(w.Self, "remote", "connect", "--popup")...))
}

// refreshRemote redraws the sidebars, whose Remote view reads access and
// the devices when it gathers (D155).
func refreshRemote(e *Env) {
	if w, _, err := newWorkspace(e, false); err == nil {
		w.RefreshSidebars(context.Background())
	}
}
