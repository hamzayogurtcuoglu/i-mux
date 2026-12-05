// Package peer is another computer's i-mux reached with the link its
// Connect dialog shows (D161): i-mux pairs with it as a phone does (D104)
// and follows it with the same sealed messages, through a relay (D115),
// Tailscale or a LAN. What it sends is untrusted.
package peer

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// Link is a pairing link read: where the computer's API is (Base, ending
// in "/"), and the pairing's token and key from the fragment.
type Link struct {
	Base  string
	Token string
	Key   phone.Key
}

// ErrLink means the text is not a link a Connect dialog shows.
var ErrLink = errors.New("not an i-mux link: copy it from the other computer's Remote → Connect a device")

var (
	pairRe  = regexp.MustCompile(`^([A-Za-z0-9_-]{8,64})\.([A-Za-z0-9_-]{43})$`)
	roomRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)
	shortRe = regexp.MustCompile(`^([A-Za-z0-9.-]+(?::\d+)?)/([A-Za-z0-9_-]{22})$`)
)

// ParseLink reads a link in any of its forms (D161): the computer's own
// address with #p=<token>.<key> (its network or Tailscale's, http only for
// a private, Tailscale or loopback address), or the app's address with
// #c=<relay host>/<room>&p=… (a relay's, https). Spaces around it are
// dropped.
func ParseLink(s string) (Link, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || u.User != nil {
		return Link{}, ErrLink
	}
	frag, err := url.ParseQuery(u.Fragment)
	if err != nil {
		return Link{}, ErrLink
	}
	m := pairRe.FindStringSubmatch(frag.Get("p"))
	if m == nil {
		return Link{}, ErrLink
	}
	key, err := phone.ParseKey(m[2])
	if err != nil {
		return Link{}, ErrLink
	}
	l := Link{Token: m[1], Key: key}
	if c := frag.Get("c"); c != "" {
		base, ok := relayBase(c)
		if !ok {
			return Link{}, ErrLink
		}
		l.Base = base
		return l, nil
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !privateHost(u.Hostname()) {
			return Link{}, errors.New("an http link must be to this network, Tailscale or this computer: anything else needs https")
		}
	default:
		return Link{}, ErrLink
	}
	l.Base = u.Scheme + "://" + u.Host + "/"
	return l, nil
}

// relayBase is a relay room's address as the app reads #c=: "host/room"
// (https), or a whole https://host/r/room/ address (http only on this
// computer).
func relayBase(c string) (string, bool) {
	if m := shortRe.FindStringSubmatch(c); m != nil {
		return "https://" + m[1] + "/r/" + m[2] + "/", true
	}
	u, err := url.Parse(c)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return "", false
	}
	room, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/r/")
	if !ok || !roomRe.MatchString(room) {
		return "", false
	}
	return u.Scheme + "://" + u.Host + "/r/" + room + "/", true
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// privateHost is an address plain http may go to: a private network's,
// Tailscale's (100.64/10) or this computer's.
func privateHost(h string) bool {
	ip := net.ParseIP(h)
	if ip == nil {
		return loopback(h)
	}
	return ip.IsPrivate() || ip.IsLoopback() || cgnat.Contains(ip)
}

func loopback(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
