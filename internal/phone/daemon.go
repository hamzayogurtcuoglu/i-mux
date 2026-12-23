package phone

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

// Port is where the server listens first (then the next free of 20).
const Port = 7655

// Info is the running server's record.
type Info struct {
	PID  int `json:"pid"`
	Port int `json:"port"`
	// Version is the i-mux the server runs: another one's is restarted
	// (D163).
	Version string `json:"version,omitempty"`
	// Follows: the server restarts itself when the binary Exe is replaced
	// (D171), once no remote command runs (D175).
	Follows bool   `json:"follows,omitempty"`
	Exe     string `json:"exe,omitempty"`
}

// followsBinary reports a server that restarts itself when self, the
// binary at that path, is replaced (D175): it is left to do so.
func (i *Info) followsBinary(self string) bool {
	if !i.Follows || i.Exe == "" || self == "" {
		return false
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	return sysx.PathKey(filepath.Clean(self)) == sysx.PathKey(filepath.Clean(i.Exe))
}

// Stale reports a server of another i-mux version than this one (D163): an
// update was installed while it ran, or it is from before servers said.
func (i *Info) Stale() bool { return i.Version != version.Version }

// Running is the server's record when its process is alive, else nil.
func (s *Store) Running() *Info {
	var i Info
	if err := s.read("server.json", &i); err != nil || i.PID == 0 || !sysx.Alive(i.PID) {
		return nil
	}
	return &i
}

// Settings are the phone's settings: whether the server is on (it comes
// back when imux starts while it is).
type Settings struct {
	On bool `json:"on"`
	// HTTPS serves the phone over Tailscale's https too (D120).
	HTTPS bool `json:"https,omitempty"`
}

// Settings reads them (off when never set).
func (s *Store) Settings() Settings {
	var st Settings
	_ = s.read("settings.json", &st)
	return st
}

// TurnOff is phone access off as `imux phone off` and the phone's ⏻ do it
// (D133), but for stopping the server: the setting off, a pending pairing
// dropped, and Tailscale's https taken down when it was on.
func (s *Store) TurnOff(ctx context.Context) {
	_ = s.SetOn(false)
	s.CancelPairing()
	if s.Settings().HTTPS {
		if ts := FindTailscale(); ts != nil {
			_ = ts.Unserve(ctx)
		}
	}
}

// SetOn records whether the server should run.
func (s *Store) SetOn(on bool) error {
	st := s.Settings()
	st.On = on
	return s.write("settings.json", st)
}

// ListenHost is where the server listens (D132): this computer alone while
// a relay or Tailscale's https reaches it (both come in from here), else
// every interface, the LAN's plain HTTP being then the only way in.
func (s *Store) ListenHost() string {
	if s.Relay() != nil || s.Settings().HTTPS {
		return "127.0.0.1"
	}
	return ""
}

// Serve runs the server until a stop signal: where ListenHost says, moved
// when that changes, at Port or the next free one, recorded in
// server.json. look is the desktop's theme (D110).
func Serve(ctx context.Context, st *Store, eng Engine, look func() Look) error {
	return ServeFollowing(ctx, st, eng, look, "")
}

// ServeFollowing is Serve for a server that restarts itself when the binary
// exe is replaced (D171): server.json says so, and Ensure leaves it (D175).
func ServeFollowing(ctx context.Context, st *Store, eng Engine, look func() Look, exe string) error {
	host := st.ListenHost()
	ln, err := listen(host, Port)
	if err != nil {
		return err
	}
	info := Info{PID: os.Getpid(), Port: ln.Addr().(*net.TCPAddr).Port, Version: version.Version, Follows: exe != "", Exe: exe}
	if err := st.write("server.json", info); err != nil {
		_ = ln.Close()
		return err
	}
	defer func() {
		var cur Info
		if st.read("server.json", &cur) == nil && cur.PID == os.Getpid() {
			_ = sysx.Remove(st.file("server.json"))
		}
	}()
	// Another process's change of the devices wakes the streams (D180): the
	// wake is listened for first, then server.lock says it may be sent.
	usr1 := make(chan os.Signal, 1)
	sysx.Notify(usr1, sysx.SIGUSR1)
	defer sysx.Stop(usr1)
	if lock, err := st.holdServerLock(); err == nil {
		defer lock.Close()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sig := make(chan os.Signal, 1)
	sysx.Notify(sig, sysx.Std()...)
	defer sysx.Stop(sig)
	go func() {
		select {
		case <-sig:
			cancel()
		case <-ctx.Done():
		}
	}()
	ver, _, _ := version.Info()
	srv := &Server{Store: st, Engine: eng, Look: look, Computer: ComputerName(), Version: ver, Done: make(chan struct{})}
	srv.guard.Start = time.Now() // no replay of what came before (D132)
	srv.Off = func() {           // a phone turned access off (D133)
		time.Sleep(300 * time.Millisecond) // its answer goes out first
		st.TurnOff(context.Background())
		cancel()
	}
	srv.Images = paths.Images()   // a phone's photos (D118)
	srv.Dropped = paths.Dropped() // files dropped on another computer's window of this one (D218)
	go func() {
		for {
			select {
			case <-usr1:
				srv.wakeAll()
			case <-ctx.Done():
				return
			}
		}
	}()
	// Tailscale's https points at this port (D120).
	if st.Settings().HTTPS {
		go func() {
			if ts := FindTailscale(); ts != nil {
				_ = ts.Serve(ctx, info.Port)
			}
		}()
	}
	// Notifications (D117): the push keys, and the notifier.
	if v, err := st.VAPID(); err == nil {
		srv.Vapid = v
		go srv.Notify(ctx)
	}
	h := srv.Handler()
	hs := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	// The relay, when one is set up (D115): the same handler, from anywhere.
	go RunRelay(ctx, st, h, ver, nil)
	shut := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(srv.Done) // ends the event streams
		sctx, c := context.WithTimeout(context.Background(), 2*time.Second)
		defer c()
		_ = hs.Shutdown(sctx)
		close(shut)
	}()
	errc := make(chan error, 1)
	serve := func(l net.Listener) {
		go func() {
			if err := hs.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				select {
				case errc <- err:
				default:
				}
			}
		}()
	}
	serve(ln)
	go follow(ctx, st, ln, host, info.Port, serve)
	select {
	case <-ctx.Done():
		<-shut
		return nil
	case err := <-errc:
		cancel()
		<-shut
		return err
	}
}

// follow moves the server's listener when ListenHost changes (a relay or
// Tailscale's https set up or removed), on the same port, within relayPoll.
func follow(ctx context.Context, st *Store, ln net.Listener, host string, port int, serve func(net.Listener)) {
	t := time.NewTicker(relayPoll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		want := st.ListenHost()
		if want == host {
			continue
		}
		_ = ln.Close()
		nl, err := net.Listen("tcp", net.JoinHostPort(want, strconv.Itoa(port)))
		if err != nil {
			// Tried again at the next tick; the relay needs no port.
			fmt.Fprintf(os.Stderr, "phone: cannot listen on port %d: %v\n", port, err)
			continue
		}
		ln, host = nl, want
		serve(nl)
	}
}

func listen(host string, port int) (net.Listener, error) {
	for p := port; p < port+20; p++ {
		if ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p))); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", net.JoinHostPort(host, "0"))
}

// ServeCommand is the Remote server's command: `imux __remote-serve` (D174,
// before it `__phone-serve`, still taken).
const ServeCommand = "__remote-serve"

// serveCmd is the server's command: away from the pane that starts it
// (D175), its errors to logf.
func serveCmd(self string, logf *os.File) *exec.Cmd {
	c := exec.Command(self, ServeCommand)
	c.Env = engine.DetachedEnv(os.Environ())
	c.Stdin, c.Stdout, c.Stderr = nil, nil, logf
	return c
}

// Ensure starts the server (`self __remote-serve`, detached) unless it runs;
// a server of another i-mux version (an update installed while it ran) is
// stopped and started again from this one (D163), unless it follows this
// very binary: it restarts itself once no remote command runs (D175).
func (s *Store) Ensure(self string) (*Info, error) {
	if i := s.Running(); i != nil {
		if !i.Stale() || i.followsBinary(self) {
			return i, nil
		}
		s.StopServer()
	}
	if err := paths.EnsureDir(s.Dir); err != nil {
		return nil, err
	}
	logf, err := os.OpenFile(filepath.Join(s.Dir, "serve.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, paths.FileMode)
	if err != nil {
		return nil, err
	}
	defer logf.Close()
	cmd, err := sysx.StartDetachedCmd(func() *exec.Cmd { return serveCmd(self, logf) })
	if err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return nil, fmt.Errorf("the Remote server stopped: %v (see %s)", err, paths.Shorten(logf.Name()))
		case <-time.After(30 * time.Millisecond):
		}
		if i := s.Running(); i != nil && i.PID == cmd.Process.Pid {
			return i, nil
		}
	}
	_ = cmd.Process.Kill()
	return nil, errors.New("the Remote server did not start")
}

// StopServer ends the running server, if any.
func (s *Store) StopServer() {
	if i := s.Running(); i != nil {
		_ = sysx.Signal(i.PID, sysx.SIGTERM)
		for n := 0; n < 100 && sysx.Alive(i.PID); n++ {
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// Address is a way the phone can reach this computer.
type Address struct {
	Kind string // "tailscale" or "lan"
	IP   string
}

// Addresses are this computer's Tailscale (100.64.0.0/10) and private LAN
// IPv4 addresses, Tailscale first: it reaches the phone anywhere.
func Addresses() []Address {
	var ts, lan []Address
	_, tsNet, _ := net.ParseCIDR("100.64.0.0/10")
	ifs, _ := net.Interfaces()
	for _, in := range ifs {
		if in.Flags&net.FlagUp == 0 || in.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := in.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil {
				continue
			}
			switch {
			case tsNet.Contains(ip):
				ts = append(ts, Address{Kind: "tailscale", IP: ip.String()})
			case ip.IsPrivate():
				lan = append(lan, Address{Kind: "lan", IP: ip.String()})
			}
		}
	}
	return append(ts, lan...)
}

// PairURL is the address a QR code shows: the app at ip:port, with the
// pairing's token and key in the fragment, which browsers never send.
func PairURL(ip string, port int, p Pending) string {
	return "http://" + net.JoinHostPort(ip, strconv.Itoa(port)) + "/#p=" + p.Token + "." + p.Key
}

// ComputerName is this computer's name for the phone (D130): its host
// name without a domain (hamzas-MacBook-Air, not …MacBook-Air.local).
func ComputerName() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(h, ".")
	return name
}
