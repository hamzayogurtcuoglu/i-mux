package peer

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// Client talks to a paired computer: every message sealed with the
// pairing's key for its device id (D104).
type Client struct {
	Base string // the computer's API, ending in "/"
	ID   string // the device id it gave
	Key  phone.Key
	HTTP *http.Client
	Now  func() time.Time
}

// Errors of a computer's answers.
var (
	// ErrRefused: the computer no longer takes this pairing (removed there),
	// or a code that is used or expired.
	ErrRefused = errors.New("the other computer refused: it removed this pairing, or the code was used or expired")
	// ErrLocked: the pairing is locked there (D117).
	ErrLocked = errors.New("locked on the other computer")
	// ErrCodeGone: a link's code was used, expired, or dropped with its
	// dialog before it was copied (D163).
	ErrCodeGone = errors.New("this link is no longer valid: it was used, it expired (two minutes), or its dialog was closed before Copy link; make a new one")
	// ErrAway: the relay has no computer for the room: it is off or asleep.
	ErrAway = errors.New("the other computer is not connected to its relay")
	// ErrForbidden: it may not do that (read only, or a guest's limits).
	ErrForbidden = errors.New("not allowed by the other computer")
)

// maxBody bounds what is read of an answer.
const maxBody = 8 << 20

// DefaultHTTP is the client the peers use: the environment's proxy, a
// timeout over a poll's wait.
func DefaultHTTP() *http.Client {
	// A whole window's typing keeps several requests on their way (D197):
	// as many connections stay open for them where there is no HTTP/2.
	return &http.Client{Timeout: 45 * time.Second, Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
	}}
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return DefaultHTTP()
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Pair takes the link's pairing: the computer makes a device of it and
// gives its id; name is how this i-mux shows in its devices.
func Pair(ctx context.Context, hc *http.Client, l Link, name string) (*Client, error) {
	c := &Client{Base: l.Base, Key: l.Key, HTTP: hc}
	body, _ := json.Marshal(map[string]string{"token": l.Token, "name": name})
	req, err := http.NewRequestWithContext(ctx, "POST", l.Base+"api/pair", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the other computer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(resp.StatusCode); err != nil {
		if errors.Is(err, ErrForbidden) {
			return nil, ErrCodeGone
		}
		return nil, err
	}
	var out struct{ ID string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil || out.ID == "" {
		return nil, errors.New("the other computer's answer was not a pairing")
	}
	c.ID = out.ID
	return c, nil
}

// status is the error of an HTTP status, nil for success.
func status(code int) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusUnauthorized || code == http.StatusGone:
		return ErrRefused
	case code == http.StatusForbidden:
		// A pairing's 403 is a used or expired code; a command's, a limit.
		return ErrForbidden
	case code == http.StatusLocked:
		return ErrLocked
	case code == http.StatusServiceUnavailable || code == http.StatusNotFound:
		return ErrAway
	case code == http.StatusBadRequest:
		return errBadRequest
	}
	return fmt.Errorf("the other computer answered %d", code)
}

// errBadRequest is a 400: the computer did not take the command (an older
// i-mux, a command it does not know).
var errBadRequest = errors.New("the other computer answered 400")

// seal is v sealed for the computer, with the time it checks.
func (c *Client) seal(v map[string]any) (string, error) {
	m := make(map[string]any, len(v)+1)
	for k, x := range v {
		m[k] = x
	}
	m["ts"] = c.now().UnixMilli()
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return phone.Seal(c.Key, c.ID, b)
}

// Cmd sends a command (watch, send, conversation, answer …): nil when it was
// done, else why not.
func (c *Client) Cmd(ctx context.Context, v map[string]any) error {
	_, err := c.cmd(ctx, v)
	return err
}

// CmdReply sends a command that answers with a sealed message and decodes
// it into out.
func (c *Client) CmdReply(ctx context.Context, v map[string]any, out any) error {
	b, err := c.cmd(ctx, v)
	if err != nil {
		return err
	}
	var r struct{ M string }
	if err := json.Unmarshal(b, &r); err != nil || r.M == "" {
		return errors.New("the other computer's answer was not sealed")
	}
	plain, _, err := phone.Open(c.Key, c.ID, r.M)
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, out)
}

func (c *Client) cmd(ctx context.Context, v map[string]any) ([]byte, error) {
	sealed, err := c.seal(v)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]string{"d": c.ID, "m": sealed})
	req, err := http.NewRequestWithContext(ctx, "POST", c.Base+"api/cmd", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(resp.StatusCode); err != nil {
		if op, _ := v["op"].(string); strings.HasPrefix(op, "rw-") {
			text, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			return nil, rwError(resp.StatusCode, strings.TrimSpace(string(text)), err)
		}
		return nil, err
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

// Put sends a file dropped on the computer's window here (D218): it keeps
// it (POST api/upload, the phone's photos' way, which a relay lets through
// up to phone.MaxImage) and answers the path it has there.
func (c *Client) Put(ctx context.Context, name string, data []byte) (string, error) {
	if len(data) > phone.MaxImage {
		return "", ErrTooBig
	}
	sealed, err := c.seal(map[string]any{"op": "put", "name": name, "data": base64.StdEncoding.EncodeToString(data)})
	if err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]string{"d": c.ID, "m": sealed})
	req, err := http.NewRequestWithContext(ctx, "POST", c.Base+"api/upload", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := c.http().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(resp.StatusCode); err != nil {
		return "", err
	}
	var r struct{ M string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&r); err != nil || r.M == "" {
		return "", errors.New("the other computer's answer was not sealed")
	}
	plain, _, err := phone.Open(c.Key, c.ID, r.M)
	if err != nil {
		return "", err
	}
	var out struct{ Path string }
	if err := json.Unmarshal(plain, &out); err != nil || out.Path == "" {
		return "", errors.New("the other computer kept no file")
	}
	return out.Path, nil
}

// ErrTooBig is a file bigger than a computer takes (Put).
var ErrTooBig = fmt.Errorf("bigger than %d MiB", phone.MaxImage>>20)

// rwError is a remote tool's refusal in words (D170, D171): what the other
// computer said (no such file, only watches…), and for a 400, which an
// i-mux before 0.100 answers to every rw-*, that its i-mux may be older.
func rwError(code int, text string, err error) error {
	switch {
	case code == http.StatusBadRequest:
		return errors.New("the other computer refused the request (400): its i-mux may be older than 0.100.0; update it there")
	case text != "" && (code == http.StatusNotFound || code == http.StatusForbidden || code == http.StatusUnprocessableEntity || code == http.StatusServiceUnavailable):
		return errors.New("the other computer: " + text)
	}
	return err
}

// Message is one of the computer's messages: hello, agents or screen.
type Message struct {
	T string `json:"t"`
	// hello
	ReadOnly bool   `json:"read_only"`
	Guest    bool   `json:"guest"`
	Locked   bool   `json:"locked"`
	Computer string `json:"computer"`
	Version  string `json:"version"`
	Term     bool   `json:"term"` // it can show a project's whole window (D168)
	// TermSeq: the window's typing may be numbered and several on their
	// way; TermZ: its output may come deflated (D197).
	TermSeq bool `json:"term_seq"`
	TermZ   bool `json:"term_z"`
	// Clis are its installed agent CLIs, a new agent's there (D116, D170).
	Clis []phone.CLI `json:"clis"`
	// agents
	Projects []phone.Project `json:"projects"`
	// screen
	Pane   string       `json:"pane"`
	Screen phone.Screen `json:"screen"`
	// term: the whole window's output (base64), or in Z the window's
	// deflate stream's next part (D197); term-end: why it ended (D168)
	B      string `json:"b"`
	Z      string `json:"z"`
	Reason string `json:"reason"`
	// term-pad: the width of the window's side panel and border, where its
	// tab bar starts, and whether its status line shows a prompt or a
	// message (D178)
	N    int  `json:"n"`
	Busy bool `json:"busy"`
}

// Poll waits for what the computer has not sent yet (at most its PollWait,
// 20 s): hello first, then the agents and the watched screen as they change
// (D115). first starts the computer's feed over.
func (c *Client) Poll(ctx context.Context, first bool) ([]Message, error) {
	sealed, err := c.seal(map[string]any{"op": "poll", "first": first})
	if err != nil {
		return nil, err
	}
	u := c.Base + "api/poll?d=" + url.QueryEscape(c.ID) + "&a=" + url.QueryEscape(sealed)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(resp.StatusCode); err != nil {
		if errors.Is(err, ErrForbidden) {
			return nil, ErrRefused
		}
		return nil, err
	}
	var body struct{ M []string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return nil, errors.New("the other computer's answer was not a poll's")
	}
	out := make([]Message, 0, len(body.M))
	for _, s := range body.M {
		plain, _, err := phone.Open(c.Key, c.ID, s)
		if err != nil {
			return nil, err
		}
		var m Message
		if json.Unmarshal(plain, &m) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

// Watch asks for pane's screen on the stream named stream (D165; "" the
// device's own: its polls and an unnamed stream).
func (c *Client) Watch(ctx context.Context, pane, stream string) error {
	v := map[string]any{"op": "watch", "pane": pane}
	if stream != "" {
		v["stream"] = stream
	}
	return c.Cmd(ctx, v)
}

// Send types text, then keys (the server's key names), into pane.
func (c *Client) Send(ctx context.Context, pane, text string, keys []string) error {
	v := map[string]any{"op": "send", "pane": pane}
	if text != "" {
		v["text"] = text
	}
	if len(keys) > 0 {
		v["keys"] = keys
	}
	return c.Cmd(ctx, v)
}

// IsNoAnswer reports whether err is a request that got no answer (the
// network, a dropped connection), not one the computer refused: one worth
// sending again (D197).
func IsNoAnswer(err error) bool {
	var ue *url.Error
	return errors.As(err, &ue) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// IsRefused reports an error that means the pairing is gone there.
func IsRefused(err error) bool { return errors.Is(err, ErrRefused) }

// Describe is err in a line the sidebar shows.
func Describe(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// Events follows the computer's stream (Server-Sent Events, D104) until
// ctx ends or it fails, calling fn with each message: hello, then the
// agents and the watched screen as they change. The stream has a feed of
// its own on the computer, apart from the polls', so the watcher's polls
// and a tab's stream of the same pairing take nothing from each other.
// stream names it (D165): its watch is its own, so several tabs of one
// pairing watch a pane each.
func (c *Client) Events(ctx context.Context, stream string, fn func(Message)) error {
	sealed, err := c.seal(map[string]any{"op": "events"})
	if err != nil {
		return err
	}
	u := c.Base + "api/events?d=" + url.QueryEscape(c.ID) + "&a=" + url.QueryEscape(sealed)
	if stream != "" {
		u += "&s=" + url.QueryEscape(stream)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	hc := *c.http()
	hc.Timeout = 0 // a stream lasts; ctx ends it
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(resp.StatusCode); err != nil {
		if errors.Is(err, ErrForbidden) {
			return ErrRefused
		}
		return err
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), maxBody)
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		plain, _, err := phone.Open(c.Key, c.ID, line)
		if err != nil {
			return err
		}
		var m Message
		if json.Unmarshal(plain, &m) == nil {
			fn(m)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF // the computer ended it
}

// TermOpts are a whole window's options (D197), for a computer whose hello
// offers them.
type TermOpts struct {
	// Seq is the number of the first term-in to come (term_seq); 0: they
	// are not numbered.
	Seq int64
	// Deflate asks for the output deflated (term_z).
	Deflate bool
}

// TermOpen opens the project's whole window on the stream named stream
// (D168): its output then comes on that stream as term messages. pane
// ("" for none) is selected there first.
func (c *Client) TermOpen(ctx context.Context, stream, session, pane string, cols, rows int, o TermOpts) error {
	v := map[string]any{"op": "term-open", "stream": stream, "project": session, "cols": cols, "rows": rows}
	if pane != "" {
		v["pane"] = pane
	}
	if o.Seq > 0 {
		v["seq"] = o.Seq
	}
	if o.Deflate {
		v["z"] = phone.Deflate
	}
	return c.Cmd(ctx, v)
}

// TermInput types b into the stream's window (at most phone.MaxTermIn); seq
// numbers it (D197), 0 for none.
func (c *Client) TermInput(ctx context.Context, stream string, seq int64, b []byte) error {
	v := map[string]any{"op": "term-in", "stream": stream, "data": base64.StdEncoding.EncodeToString(b)}
	if seq > 0 {
		v["seq"] = seq
	}
	return c.Cmd(ctx, v)
}

// Ping is one way to the computer and back (D197): how long its answer took,
// and older when its i-mux does not know ping (an older one), whose answer
// (bad request, after the same checks) is still a way there and back.
func (c *Client) Ping(ctx context.Context) (d time.Duration, older bool, err error) {
	start := time.Now()
	_, err = c.cmd(ctx, map[string]any{"op": "ping"})
	d = time.Since(start)
	if errors.Is(err, errBadRequest) {
		return d, true, nil
	}
	return d, false, err
}

// TermSize gives the stream's window a new size.
func (c *Client) TermSize(ctx context.Context, stream string, cols, rows int) error {
	return c.Cmd(ctx, map[string]any{"op": "term-size", "stream": stream, "cols": cols, "rows": rows})
}

// TermClose ends the stream's window.
func (c *Client) TermClose(ctx context.Context, stream string) error {
	return c.Cmd(ctx, map[string]any{"op": "term-close", "stream": stream})
}

// The remote work (D170): a project's folder, files and commands, for this
// computer's agent working on it.

// RWEntry is one entry of a folder.
type RWEntry = phone.Entry

// RWList lists the folder path of project (relative to it).
func (c *Client) RWList(ctx context.Context, project, path string) ([]RWEntry, bool, error) {
	var out struct {
		Entries []RWEntry `json:"entries"`
		Cut     bool      `json:"cut"`
	}
	err := c.CmdReply(ctx, map[string]any{"op": "rw-list", "project": project, "path": path}, &out)
	return out.Entries, out.Cut, err
}

// RWRead reads the text file path of project from line from: its text, how
// many lines it has, and whether it was cut.
func (c *Client) RWRead(ctx context.Context, project, path string, from int) (string, int, bool, error) {
	var out struct {
		Text  string `json:"text"`
		Lines int    `json:"lines"`
		Cut   bool   `json:"cut"`
	}
	err := c.CmdReply(ctx, map[string]any{"op": "rw-read", "project": project, "path": path, "from": from}, &out)
	return out.Text, out.Lines, out.Cut, err
}

// RWWrite writes text to path in project, created or replaced, in parts a
// relay takes; it gives the bytes written.
func (c *Client) RWWrite(ctx context.Context, project, path, text string) (int, error) {
	parts := splitText(text, phone.RWPart)
	if len(parts) > phone.RWParts {
		return 0, fmt.Errorf("the text is larger than %d MiB", phone.RWPart*phone.RWParts>>20)
	}
	id := make([]byte, 9)
	_, _ = rand.Read(id)
	save := base64.RawURLEncoding.EncodeToString(id)
	for i, p := range parts {
		v := map[string]any{"op": "rw-write", "project": project, "path": path, "save": save, "part": i, "parts": len(parts), "text": p}
		if i < len(parts)-1 {
			if err := c.Cmd(ctx, v); err != nil {
				return 0, err
			}
			continue
		}
		var out struct {
			Bytes int `json:"bytes"`
		}
		if err := c.CmdReply(ctx, v, &out); err != nil {
			return 0, err
		}
		return out.Bytes, nil
	}
	return 0, nil
}

// splitText is text in parts of at most n bytes, cut between runes; one
// empty part for no text.
func splitText(text string, n int) []string {
	if text == "" {
		return []string{""}
	}
	var out []string
	for len(text) > n {
		cut := n
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		out = append(out, text[:cut])
		text = text[cut:]
	}
	return append(out, text)
}

// RWExec runs command in project's folder there, for at most timeout
// seconds (0: its default): the exit code, the output, whether it was cut
// and whether it timed out.
func (c *Client) RWExec(ctx context.Context, project, command string, timeout int) (int, string, bool, bool, error) {
	v := map[string]any{"op": "rw-exec", "project": project, "command": command}
	wait := phone.RWTimeout
	if timeout > 0 {
		v["timeout"] = timeout
		wait = min(time.Duration(timeout)*time.Second, phone.RWMaxTimeout)
	}
	// The request lasts as long as the command: no client timeout but this.
	hc := *c.http()
	hc.Timeout = wait + 30*time.Second
	cc := *c
	cc.HTTP = &hc
	var out struct {
		Code     int    `json:"code"`
		Output   string `json:"output"`
		Cut      bool   `json:"cut"`
		TimedOut bool   `json:"timed_out"`
	}
	err := cc.CmdReply(ctx, v, &out)
	return out.Code, out.Output, out.Cut, out.TimedOut, err
}
