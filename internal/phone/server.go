package phone

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
)

// Agent is an agent pane as the phone lists it.
type Agent struct {
	Pane  string `json:"pane"`
	CLI   string `json:"cli"`
	Name  string `json:"name,omitempty"`
	State string `json:"state,omitempty"` // working, idle or blocked (the watcher's)
	Since int64  `json:"since,omitempty"` // unix seconds of the state's change
	Env   string `json:"env,omitempty"`   // the environment its pane runs with, by name (D194)
	// Commander is the Commander's pane (D224), marked 🎙️.
	Commander bool `json:"commander,omitempty"`
	// Ask is the question i-mux asks for it, for a device that may answer
	// (D229).
	Ask *Ask `json:"ask,omitempty"`
}

// Project is a project (an imux session) and its agents.
type Project struct {
	Name    string  `json:"name"`
	Session string  `json:"session,omitempty"` // the key Changes takes (D118)
	Pane    string  `json:"pane,omitempty"`    // a pane a new agent splits (D118)
	Branch  string  `json:"branch,omitempty"`
	Agents  []Agent `json:"agents"`
	Shells  []Shell `json:"shells,omitempty"` // its terminals (D119)
	// Mirror: a here agent's folder, another computer's project (D170): a
	// linked i-mux leaves it out (D172).
	Mirror bool `json:"mirror,omitempty"`
}

// Shell is a project's terminal: a plain pane (D119).
type Shell struct {
	Pane string `json:"pane"`
	Name string `json:"name,omitempty"`
	Cmd  string `json:"cmd,omitempty"` // the command it runs now (zsh, npm …)
	Env  string `json:"env,omitempty"` // the environment its pane runs with, by name (D194)
}

// Folders gives a project's folder, for its files and git (D119).
type Folders interface {
	ProjectDir(ctx context.Context, session string) (string, error)
}

// Change is a changed file of a project (D118).
type Change struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Added     int    `json:"added,omitempty"`
	Removed   int    `json:"removed,omitempty"`
	Staged    bool   `json:"staged,omitempty"`
	Untracked bool   `json:"untracked,omitempty"`
}

// Changer shows a project's changes (D118).
type Changer interface {
	Changes(ctx context.Context, session string) ([]Change, error)
	Diff(ctx context.Context, session, path string, untracked bool) (string, bool, error)
}

// Conversationer gives an agent's conversation from its session file
// (D126), as `imux __conversation --json`.
type Conversationer interface {
	Conversation(ctx context.Context, pane string) (json.RawMessage, error)
}

// Answerer reads and answers an agent's permission prompt (D137).
type Answerer interface {
	// PromptHash is the hash of the permission prompt that ends pane's
	// screen, "" when there is none.
	PromptHash(ctx context.Context, pane string) (string, error)
	// Answer allows (yes) or denies the prompt on pane's screen, only
	// while its hash is hash; else ErrPromptChanged.
	Answer(ctx context.Context, pane, cli string, yes bool, hash string) error
}

// ErrPromptChanged is a prompt answered after it changed or went (D137).
var ErrPromptChanged = errors.New("phone: the prompt changed")

// Limiter gives the CLIs' limits, as `imux limits --json` (D118).
type Limiter interface {
	Limits(ctx context.Context) (json.RawMessage, error)
}

// ApproveSetter reads and sets Auto-approve (D118).
type ApproveSetter interface {
	Approving() bool
	SetApprove(ctx context.Context, on bool) error
}

// Screen is a pane's visible screen, with its colors (SGR escapes).
type Screen struct {
	Text   string `json:"text"`
	Width  int    `json:"w"`
	Height int    `json:"h"`
	// The cursor (D173): its column and its line in Text, when the pane
	// shows it (an agent's prompt).
	CursorX int  `json:"cx,omitempty"`
	CursorY int  `json:"cy,omitempty"`
	Cursor  bool `json:"cursor,omitempty"`
	// Alt: the pane is on the alternate screen (D209), where the engine
	// keeps no scrollback; a swipe scrolls the program itself there.
	Alt bool `json:"alt,omitempty"`
}

// Engine is what the server needs of the workspace; tests replace it.
type Engine interface {
	Projects(ctx context.Context) ([]Project, error)
	// Screen is pane's screen with lines of its scrollback above it (0:
	// what is visible).
	Screen(ctx context.Context, pane string, lines int) (Screen, error)
	// Send types text (literally) and then keys (the engine key names) into pane.
	Send(ctx context.Context, pane, text string, keys []string) error
}

// CLI is an installed agent CLI, for Continue in and a new agent (D116).
type CLI struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Commander: it can be one (D225).
	Commander bool `json:"commander,omitempty"`
}

// Action is what the phone asks done to an agent (D116): switch (continue
// it in CLI), rename (to Name), close, or new (an agent of CLI beside it, as
// the Commander or not).
type Action struct {
	Op, Pane, CLI, Name string
	Commander           bool
}

// Manager is an Engine that can also act on the agents (D116); the phone
// offers the actions only when its engine is one.
type Manager interface {
	Installed() []CLI
	Act(ctx context.Context, a Action) error
}

// Enver is a Manager whose engine has the desktop's environments (D194):
// the phone lists them by name and applies one with the "env" action
// (Name: the environment, "" removes the pane's). No value is ever read
// for the phone.
type Enver interface {
	Envs(ctx context.Context) ([]string, error)
}

// envsFor reports whether device d may list and apply environments
// (D194): the owner's, with control, on an engine that applies them.
func (s *Server) envsFor(d *Device) bool {
	_, en := s.Engine.(Enver)
	_, m := s.Engine.(Manager)
	return en && m && !d.Guest && !d.ReadOnly
}

// MaxName is the longest name the phone may give an agent.
const MaxName = 60

// Keys the phone may send, by the names its buttons use.
var Keys = map[string]string{
	"Enter": "Enter", "Escape": "Escape", "Tab": "Tab", "BSpace": "BSpace", "Space": "Space",
	"Up": "Up", "Down": "Down", "Left": "Left", "Right": "Right", "C-c": "C-c",
	"1": "1", "2": "2", "3": "3", "4": "4", "5": "5", "6": "6", "7": "7", "8": "8", "9": "9",
	"y": "y", "n": "n", "BTab": "BTab",
	// A computer's keyboard typing into the pane (D157).
	"Home": "Home", "End": "End", "PPage": "PPage", "NPage": "NPage", "DC": "DC",
}

func init() {
	// Ctrl with a letter, as a computer's keyboard sends it (D157).
	for c := 'a'; c <= 'z'; c++ {
		k := "C-" + string(c)
		Keys[k] = k
	}
}

// MaxLines is the most scrollback the phone may ask for (D110).
const MaxLines = 500

// MaxText is the longest message the phone may send at once, in bytes
// (D222).
const MaxText = 16000

// MaxCommand is the longest command a remote work runs (D170).
const MaxCommand = 4000

//go:embed web
var webFS embed.FS

// Server is the phone's side of imux: the app, pairing and the sealed API.
type Server struct {
	Store  *Store
	Engine Engine
	// Look is the desktop's theme, sent in hello (D110); nil for none.
	Look func() Look
	// Computer is this computer's name as the phone shows it (D130).
	Computer string
	// Version is i-mux's, sent in hello: the app goes to its own (D136).
	Version string
	Now     func() time.Time
	// Every is how often the watched screen is looked at; Agents how often
	// the agents are (tests shorten them).
	Every, AgentsEvery time.Duration
	// Vapid is the push key pair (D117); nil: no notifications.
	Vapid *VAPID
	// PushClient sends them (tests replace it); NotifyEvery is how often
	// the agents are read for them.
	PushClient  *http.Client
	NotifyEvery time.Duration
	// Images is where a phone's photos are kept, as pasted images are
	// (D118); "" takes none.
	Images string
	// Dropped is where files dropped on a linked computer's window of this
	// one are kept (D218); "" refuses them.
	Dropped string
	// Off turns phone access off when a phone asks (D133), after the
	// answer has gone out; nil where the server cannot stop itself.
	Off func()

	guard Guard
	mu    sync.Mutex
	watch map[string]watch         // device → the pane it watches
	wakes map[string]chan struct{} // device → closed at its streams' next wake-up (T159.3)
	feeds map[string]*feed         // device → its polls' feed (D115)
	Done  chan struct{}            // closed when the server stops

	challenges map[string]challenge    // device → its passkey challenge (D117)
	unlocked   map[string]time.Time    // device → when its unlock ends
	saves      map[string]*pendingSave // device → its save arriving (D127)

	rw      rwWrites                 // the remote work's writes arriving (D170)
	streams map[string]chan struct{} // named stream (watchKey) → its wake-up (D168)
	terms   map[string]*term         // named stream → its whole window's client
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Handler routes the app's files and the API.
func (s *Server) Handler() http.Handler {
	if s.Done == nil {
		s.Done = make(chan struct{})
	}
	// A change of the devices in this process wakes the streams at once
	// (D164, T159.3).
	watchStore(s.Store, s)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pair", s.pair)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("POST /api/cmd", s.cmd)
	mux.HandleFunc("GET /api/poll", s.poll)
	mux.HandleFunc("POST /api/upload", s.upload)
	mux.HandleFunc("GET /", s.static)
	return headers(mux)
}

// headers keeps the app to its own files, out of frames and caches, and
// never sends a referrer (the pairing key is in the fragment, which no
// browser sends; this keeps the address out of logs too). The API answers
// the app from GitHub Pages too (D136): every answer is sealed for one
// phone or only says it is refused, nothing uses cookies, and a relay drops
// Origin, so any origin may read it.
func headers(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			hd.Set("Access-Control-Allow-Origin", "*")
		}
		h.ServeHTTP(w, r)
	})
}

// viaRelay reports whether the request came through a relay, which marks
// what it forwards (docs/RELAY-PROTOCOL.md).
func viaRelay(r *http.Request) bool { return r.Header.Get("X-Imux-Relay") != "" }

// movedPage is what a relay gets for a page (D136): the app comes from
// GitHub Pages, and a relay's own pages are no place for its keys.
const movedPage = `<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>i-mux</title></head>
<body>
<h1>i-mux</h1>
<p>Pair this phone again: on your computer, Phone → Pair a phone, and scan the QR code. Then forget this phone's old entry there (f in the Phone popup).</p>
<p lang="tr">Bu telefonu yeniden eşleştirin: bilgisayarda Telefon → Telefon eşleştir'i seçip QR kodu okutun. Sonra oradaki eski kaydını silin (Telefon penceresinde f).</p>
</body></html>
`

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if viaRelay(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusGone)
		_, _ = io.WriteString(w, movedPage)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if strings.HasPrefix(name, "LICENSE") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	b, err := fs.ReadFile(webFS, "web/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" && w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.HasSuffix(name, ".webmanifest") {
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	_, _ = w.Write(b)
}

// pair takes the QR code's token: the device it pairs, whose key the phone
// already has from the code (it never crosses the network).
func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var req struct{ Token, Name string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	d, err := s.Store.Pair(req.Token, req.Name, viaRelay(r), s.now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"id": d.ID})
}

// device is the paired device id and its key, or an error for the reply.
// Through a relay only a phone paired through one is taken: another's key
// may sit where a relay's pages reach it (D136).
func (s *Server) device(r *http.Request, id string) (*Device, Key, int) {
	d := s.Store.Device(id)
	if d == nil || (viaRelay(r) && !d.Relay) {
		return nil, Key{}, http.StatusUnauthorized
	}
	k, err := ParseKey(d.Key)
	if err != nil {
		return nil, Key{}, http.StatusUnauthorized
	}
	return d, k, 0
}

// Cmd is a message from the phone.
type Cmd struct {
	TS   int64    `json:"ts"`
	Op   string   `json:"op"`             // events, watch, send, conversation …
	Pane string   `json:"pane,omitempty"` // watch, send
	Text string   `json:"text,omitempty"` // send: typed first
	Keys []string `json:"keys,omitempty"` // send: then these keys
	// Lines is watch's scrollback above the screen (D110), at most MaxLines.
	Lines int `json:"lines,omitempty"`
	// Stream is the stream a watch is for (D165): a linked i-mux's tabs
	// each watch a pane of their own; none: the device's one.
	Stream string `json:"stream,omitempty"`
	// Act, CLI and Name are an action's (D116): switch, rename, close, new.
	Act  string `json:"act,omitempty"`
	CLI  string `json:"cli,omitempty"`
	Name string `json:"name,omitempty"`
	// Commander opens the new agent as one; Ask and Choice (its place, -1
	// for No) are ask-challenge's and ask-answer's, Prompt the question's
	// hash (D229).
	Commander bool   `json:"commander,omitempty"`
	Ask       string `json:"ask,omitempty"`
	Choice    *int   `json:"choice,omitempty"`
	// Push is the device's notifications' subscription; none turns them
	// off (D117).
	Push *Subscription `json:"push,omitempty"`
	// Cred is a passkey or an unlock's assertion (D117).
	Cred *Cred `json:"cred,omitempty"`
	// Project and Path are changes' and diff's; On is approve's (D118).
	Project string `json:"project,omitempty"`
	Path    string `json:"path,omitempty"`
	On      *bool  `json:"on,omitempty"`
	// Message and Branch are git-do's (D119).
	Message string `json:"message,omitempty"`
	Branch  string `json:"branch,omitempty"`
	// Yes and Prompt are answer's (D137): allow or deny the prompt of
	// that hash.
	Yes    *bool  `json:"yes,omitempty"`
	Prompt string `json:"prompt,omitempty"`
	// Save, Part, Parts, Hash and CRLF are file-save's (D127): Text is the
	// part, of Parts, of the save Save of Path, read with Hash.
	Save  string `json:"save,omitempty"`
	Part  int    `json:"part,omitempty"`
	Parts int    `json:"parts,omitempty"`
	Hash  string `json:"hash,omitempty"`
	CRLF  bool   `json:"crlf,omitempty"`
	// Data, Cols and Rows are the whole window's (D168): the bytes typed
	// (base64), and its size.
	Data string `json:"data,omitempty"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
	// Seq numbers the whole window's typing (D197): term-in's own, term-open's
	// the first to come; Z is the output's compression term-open asks for
	// (Deflate).
	Seq int64  `json:"seq,omitempty"`
	Z   string `json:"z,omitempty"`
	// From, Command and Timeout are the remote work's (D170): rw-read's
	// first line, rw-exec's command and its timeout in seconds.
	From    int    `json:"from,omitempty"`
	Command string `json:"command,omitempty"`
	Timeout int    `json:"timeout,omitempty"`
}

// A save from the phone comes in parts (D127): a relay takes 64 KiB a
// request.
const (
	SavePart  = 6000 // the most characters of a part
	SaveParts = 64   // the most parts
	SaveFor   = 2 * time.Minute
)

// pendingSave is a save whose parts are arriving.
type pendingSave struct {
	id, project, path, hash string
	crlf                    bool
	parts                   []string
	have                    []bool
	got, size               int
	at                      time.Time
}

// watch is what a device watches: a pane, with lines of scrollback.
type watch struct {
	pane  string
	lines int
	gen   int // counts the device's watch commands: each one sends the screen again
}

func (s *Server) cmd(w http.ResponseWriter, r *http.Request) {
	var req struct{ D, M string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	d, k, code := s.device(r, req.D)
	if d == nil {
		http.Error(w, "not paired", code)
		return
	}
	var c Cmd
	if err := OpenChecked(k, d.ID, req.M, &s.guard, s.now(), &c); err != nil {
		http.Error(w, "refused", http.StatusUnauthorized)
		return
	}
	if c.Op != "term-in" && c.Op != "term-size" && c.Op != "ping" {
		s.Store.Touch(d.ID, s.now()) // not at every key typed (D168), nor a ping (D197)
	}
	ctx := r.Context()
	// The lock (D117): a locked device may only unlock.
	switch c.Op {
	case "lock-challenge":
		out := map[string]any{"challenge": b64u.EncodeToString(s.newChallenge(d.ID))}
		if d.Lock != nil {
			out["id"] = d.Lock.ID
		}
		s.answer(w, k, d.ID, out) // a locked device's too
		return
	case "unlock":
		if d.Lock == nil || c.Cred == nil || s.assert(d.ID, d.Lock, *c.Cred) != nil {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		s.keepUnlocked(d.ID)
		s.wake(d.ID)
		w.WriteHeader(http.StatusNoContent)
		return
	case "lock":
		s.relock(d.ID)
		s.wake(d.ID)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if s.isLocked(d) {
		http.Error(w, "locked", http.StatusLocked)
		return
	}
	if c.Op == "ping" {
		// The way there and back, measured (D197): nothing is done, and its
		// use does not keep a lock open.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if d.Lock != nil {
		s.keepUnlocked(d.ID)
	}
	if d.Guest && !guestOps[c.Op] {
		// Someone else's (D160): the agents only.
		http.Error(w, "a guest may not", http.StatusForbidden)
		return
	}
	switch c.Op {
	case "lock-set":
		p, err := s.register(d.ID, derefCred(c.Cred))
		if err != nil {
			http.Error(w, "refused", http.StatusBadRequest)
			return
		}
		// Unlocked before the lock is saved: the saving wakes its streams
		// (D180), which must find it in use, not locked.
		s.keepUnlocked(d.ID)
		if s.Store.SetLock(d.ID, p) != nil {
			http.Error(w, "refused", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	case "lock-off":
		if err := s.Store.SetLock(d.ID, nil); err != nil {
			http.Error(w, "could not save", http.StatusInternalServerError)
			return
		}
		s.relock(d.ID)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if d.Guest && c.Pane != "" {
		// The Commander is not there for a guest (D229).
		if a := s.agent(ctx, c.Pane); a == nil || a.Commander {
			http.Error(w, "no such agent", http.StatusNotFound)
			return
		}
	}
	newHere := c.Op == "act" && c.Act == "new" && s.isProjectPane(ctx, c.Pane)
	// A terminal may be watched, typed into, renamed, closed, split (D119)
	// or given an environment (D194); not by a guest (D160).
	shellOK := !d.Guest && (c.Op == "watch" || c.Op == "send" || c.Op == "term-open" || c.Op == "act" && (c.Act == "close" || c.Act == "rename" || c.Act == "new" || c.Act == "env"))
	// Only a command that names a pane lists the projects: not every key
	// typed into a whole window (D197).
	if c.Pane != "" && !newHere && !s.isAgent(ctx, c.Pane) && (!shellOK || !s.isShell(ctx, c.Pane)) {
		http.Error(w, "no such agent", http.StatusNotFound)
		return
	}
	switch c.Op {
	case "term-open", "term-in", "term-size", "term-close":
		s.termCmd(w, ctx, d, c) // the whole window (D168)
		return
	case "rw-list", "rw-read", "rw-write", "rw-exec":
		s.remoteWork(w, r, k, d, c) // another computer's agent on a project (D170)
		return
	case "watch":
		s.mu.Lock()
		if s.watch == nil {
			s.watch = map[string]watch{}
		}
		// A new watch sends the screen even when it has not changed: the app
		// showed nothing when it opened an idle agent a second time.
		key := watchKey(d.ID, c.Stream)
		s.watch[key] = watch{pane: c.Pane, lines: min(max(c.Lines, 0), MaxLines), gen: s.watch[key].gen + 1}
		s.mu.Unlock()
		s.wake(d.ID)
	case "send":
		if d.ReadOnly {
			http.Error(w, "this phone only watches", http.StatusForbidden)
			return
		}
		if c.Pane == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if len(c.Text) > MaxText {
			http.Error(w, "too long", http.StatusRequestEntityTooLarge)
			return
		}
		var keys []string
		for _, k := range c.Keys {
			tk, ok := Keys[k]
			if !ok {
				http.Error(w, "unknown key", http.StatusBadRequest)
				return
			}
			keys = append(keys, tk)
		}
		if err := s.Engine.Send(ctx, c.Pane, c.Text, keys); err != nil {
			http.Error(w, "could not send", http.StatusBadGateway)
			return
		}
		s.wake(d.ID)
	case "push":
		if s.Vapid == nil {
			http.Error(w, "no notifications here", http.StatusNotImplemented)
			return
		}
		if c.Push != nil {
			if err := c.Push.Check(); err != nil {
				http.Error(w, "bad subscription", http.StatusBadRequest)
				return
			}
			if c.Push.Lang != "tr" {
				c.Push.Lang = "en"
			}
		}
		if err := s.Store.SetPush(d.ID, c.Push); err != nil {
			http.Error(w, "could not save", http.StatusInternalServerError)
			return
		}
	case "changes", "diff":
		ch, ok := s.Engine.(Changer)
		if !ok || !s.isProject(ctx, c.Project) {
			http.Error(w, "no such project", http.StatusNotFound)
			return
		}
		cs, err := ch.Changes(ctx, c.Project)
		if err != nil {
			http.Error(w, "no changes to show", http.StatusUnprocessableEntity)
			return
		}
		if c.Op == "changes" {
			s.reply(w, k, d.ID, map[string]any{"changes": cs})
			return
		}
		// Only a path the list gave may be read.
		i := slices.IndexFunc(cs, func(x Change) bool { return x.Path == c.Path })
		if i < 0 {
			http.Error(w, "not a changed file", http.StatusNotFound)
			return
		}
		diff, cut, err := ch.Diff(ctx, c.Project, c.Path, cs[i].Untracked)
		if err != nil {
			http.Error(w, "no diff", http.StatusUnprocessableEntity)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"path": c.Path, "diff": diff, "cut": cut})
		return
	case "files", "file", "file-save", "download", "git", "branches", "git-do":
		s.folder(w, r, k, d, c)
		return
	case "answer":
		// A permission prompt answered from a notification (D137).
		an, ok := s.Engine.(Answerer)
		a := s.agent(ctx, c.Pane)
		switch {
		case !ok:
			http.Error(w, "no answers here", http.StatusNotImplemented)
		case d.ReadOnly:
			http.Error(w, "this phone only watches", http.StatusForbidden)
		case a == nil || c.Yes == nil || c.Prompt == "":
			http.Error(w, "bad request", http.StatusBadRequest)
		default:
			err := an.Answer(ctx, c.Pane, a.CLI, *c.Yes, c.Prompt)
			switch {
			case errors.Is(err, ErrPromptChanged):
				http.Error(w, "the prompt changed", http.StatusConflict)
			case err != nil:
				http.Error(w, "not answered", http.StatusUnprocessableEntity)
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}
		return
	case "ask-challenge", "ask-answer":
		s.ask(ctx, w, k, d, c) // the Commander's question (D229)
		return
	case "conversation":
		// Only an agent's: the check above refused other panes (D126).
		cv, ok := s.Engine.(Conversationer)
		if !ok || c.Pane == "" {
			http.Error(w, "no conversation here", http.StatusNotImplemented)
			return
		}
		raw, err := cv.Conversation(ctx, c.Pane)
		if err != nil {
			http.Error(w, "no conversation found", http.StatusNotFound)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"conversation": raw})
		return
	case "envs":
		// The environments' names (D194), never their values: the owner's
		// with control only (a guest was refused above).
		if !s.envsFor(d) {
			if d.ReadOnly {
				http.Error(w, "this phone only watches", http.StatusForbidden)
			} else {
				http.Error(w, "no environments here", http.StatusNotImplemented)
			}
			return
		}
		names, err := s.Engine.(Enver).Envs(ctx)
		if err != nil {
			http.Error(w, "no environments", http.StatusBadGateway)
			return
		}
		if names == nil {
			names = []string{}
		}
		s.reply(w, k, d.ID, map[string]any{"envs": names})
		return
	case "limits":
		l, ok := s.Engine.(Limiter)
		if !ok {
			http.Error(w, "no limits here", http.StatusNotImplemented)
			return
		}
		raw, err := l.Limits(ctx)
		if err != nil {
			http.Error(w, "no limits", http.StatusBadGateway)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"limits": raw})
		return
	case "approve":
		a, ok := s.Engine.(ApproveSetter)
		switch {
		case !ok:
			http.Error(w, "no Auto-approve here", http.StatusNotImplemented)
			return
		case d.ReadOnly:
			http.Error(w, "this phone only watches", http.StatusForbidden)
			return
		case c.On == nil:
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := a.SetApprove(ctx, *c.On); err != nil {
			http.Error(w, "could not do it", http.StatusBadGateway)
			return
		}
	case "act":
		if code, msg := s.act(ctx, d, c); code != 0 {
			http.Error(w, msg, code)
			return
		}
		s.wake(d.ID)
	case "off":
		// Phone access off, from the phone (D133): answered first, as
		// nothing is left to answer once it is done.
		switch {
		case d.ReadOnly:
			http.Error(w, "this phone only watches", http.StatusForbidden)
			return
		case s.Off == nil:
			http.Error(w, "cannot turn off here", http.StatusNotImplemented)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go s.Off()
		return
	default:
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// streamRe is a stream's name (D165): none, or up to 32 URL-safe characters.
var streamRe = regexp.MustCompile(`^[A-Za-z0-9_-]{0,32}$`)

// watchKey is where a device's watch is kept: per stream when the stream
// names itself (D165), else the device's.
func watchKey(id, stream string) string {
	if stream == "" {
		return id
	}
	return id + "/" + stream
}

// guestOps are what a guest may ask (D160): watch an agent, read its
// earlier messages, type to it and answer it once allowed, notifications
// and its own lock. Everything else is the owner's.
var guestOps = map[string]bool{
	"watch": true, "send": true, "answer": true, "conversation": true,
	"push": true, "lock-set": true, "lock-off": true,
}

// forGuest is the projects as a guest sees them (D160): their agents, no
// terminals and no pane to start one in, nor the environments the agents
// run with (D194), and no Commander, which works on the owner's own windows
// (D229).
func forGuest(ps []Project) []Project {
	out := make([]Project, 0, len(ps))
	for _, p := range ps {
		p.Shells, p.Pane = nil, ""
		agents := make([]Agent, 0, len(p.Agents))
		for _, a := range p.Agents {
			if a.Commander {
				continue
			}
			a.Env = ""
			agents = append(agents, a)
		}
		p.Agents = agents
		out = append(out, p)
	}
	return out
}

// unwatchHidden ends the watch key when its pane is not in ps: a Commander is
// listed a moment before it is marked as one (D229).
func (s *Server) unwatchHidden(key string, ps []Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pane := s.watch[key].pane
	if pane != "" && !slices.ContainsFunc(ps, func(p Project) bool {
		return slices.ContainsFunc(p.Agents, func(a Agent) bool { return a.Pane == pane })
	}) {
		delete(s.watch, key)
	}
}

// act checks and runs an action (D116): an HTTP status and message when it
// is refused or fails, else 0.
func (s *Server) act(ctx context.Context, d *Device, c Cmd) (int, string) {
	m, ok := s.Engine.(Manager)
	if !ok {
		return http.StatusNotImplemented, "no actions here"
	}
	if d.ReadOnly {
		return http.StatusForbidden, "this phone only watches"
	}
	if c.Pane == "" {
		return http.StatusBadRequest, "bad request"
	}
	a := Action{Op: c.Act, Pane: c.Pane}
	switch c.Act {
	case "close":
	case "switch", "new":
		switch {
		case c.Act == "new" && c.CLI == "shell": // a terminal (D119)
		case !installed(m, c.CLI):
			return http.StatusBadRequest, "unknown CLI"
		case c.Act == "switch" && !s.isAgent(ctx, c.Pane):
			return http.StatusNotFound, "no such agent"
		}
		a.CLI = c.CLI
		if c.Commander { // D229
			i := slices.IndexFunc(m.Installed(), func(x CLI) bool { return x.ID == c.CLI && x.Commander })
			switch _, ok := s.asker(d); {
			case !ok || c.Act != "new" || i < 0:
				return http.StatusBadRequest, "no Commander here"
			case !d.Commands():
				return http.StatusPreconditionRequired, "lock this phone first"
			}
			a.Commander = true
		}
	case "rename":
		name := strings.TrimSpace(c.Name)
		if !validName(name) {
			return http.StatusBadRequest, "bad name"
		}
		a.Name = name
	case "env":
		// An environment by a name the computer lists, or none (D194): no
		// other word the phone sent reaches the command.
		en, ok := s.Engine.(Enver)
		if !ok {
			return http.StatusNotImplemented, "no environments here"
		}
		if c.Name != "" {
			if !envfile.ValidName(c.Name) {
				return http.StatusBadRequest, "bad name"
			}
			names, err := en.Envs(ctx)
			if err != nil {
				return http.StatusBadGateway, "could not do it"
			}
			if !slices.Contains(names, c.Name) {
				return http.StatusUnprocessableEntity, "no such environment"
			}
		}
		a.Name = c.Name
	default:
		return http.StatusBadRequest, "bad request"
	}
	if err := m.Act(ctx, a); err != nil {
		return http.StatusBadGateway, "could not do it"
	}
	return 0, ""
}

func installed(m Manager, id string) bool {
	for _, c := range m.Installed() {
		if c.ID == id && id != "" {
			return true
		}
	}
	return false
}

// validName is a name of 1–MaxName printable characters that no command
// line could take for a flag.
func validName(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > MaxName || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// isProject reports whether session is a project the phone may see.
func (s *Server) isProject(ctx context.Context, session string) bool {
	ps, err := s.Engine.Projects(ctx)
	if err != nil || session == "" {
		return false
	}
	return slices.ContainsFunc(ps, func(p Project) bool { return p.Session == session })
}

// isProjectPane reports whether pane is the one a project offers for a new
// agent (D118).
func (s *Server) isProjectPane(ctx context.Context, pane string) bool {
	ps, err := s.Engine.Projects(ctx)
	if err != nil || pane == "" {
		return false
	}
	return slices.ContainsFunc(ps, func(p Project) bool { return p.Pane == pane })
}

// folder answers the project folder's commands (D119): its files and its
// git.
func (s *Server) folder(w http.ResponseWriter, r *http.Request, k Key, d *Device, c Cmd) {
	ctx := r.Context()
	f, ok := s.Engine.(Folders)
	if !ok || !s.isProject(ctx, c.Project) {
		http.Error(w, "no such project", http.StatusNotFound)
		return
	}
	dir, err := f.ProjectDir(ctx, c.Project)
	if err != nil {
		http.Error(w, "no such project", http.StatusNotFound)
		return
	}
	switch c.Op {
	case "files":
		es, cut, err := listDir(dir, c.Path)
		if err != nil {
			http.Error(w, "no such folder", http.StatusNotFound)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"path": c.Path, "entries": es, "cut": cut})
	case "file":
		m, err := readFile(dir, c.Path)
		if err != nil {
			http.Error(w, "no such file", http.StatusNotFound)
			return
		}
		m["path"] = c.Path
		s.reply(w, k, d.ID, m)
	case "file-save":
		s.fileSave(w, k, d, c, dir)
	case "download":
		m, err := downloadFile(dir, c.Path)
		switch {
		case errors.Is(err, errTooLarge):
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		case err != nil:
			http.Error(w, "no such file", http.StatusNotFound)
		default:
			s.reply(w, k, d.ID, m)
		}
	case "git":
		m, err := gitState(ctx, dir)
		if err != nil {
			http.Error(w, "not a git repository", http.StatusUnprocessableEntity)
			return
		}
		s.reply(w, k, d.ID, m)
	case "branches":
		bs, cur, err := gitops.Branches(ctx, dir)
		if err != nil {
			http.Error(w, "not a git repository", http.StatusUnprocessableEntity)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"branches": bs, "current": cur})
	case "git-do":
		if d.ReadOnly {
			http.Error(w, "this phone only watches", http.StatusForbidden)
			return
		}
		out, err := gitDo(ctx, dir, c.Act, c.Message, c.Branch)
		if err != nil {
			s.reply(w, k, d.ID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s.reply(w, k, d.ID, map[string]any{"ok": true, "out": out})
	}
}

// fileSave takes a part of a save (D127); with the last, the file is
// written if it is still what the phone read.
func (s *Server) fileSave(w http.ResponseWriter, k Key, d *Device, c Cmd, dir string) {
	switch {
	case d.ReadOnly:
		http.Error(w, "this phone only watches", http.StatusForbidden)
		return
	case c.Save == "" || len(c.Save) > 32 || c.Path == "" || c.Hash == "" ||
		c.Parts < 1 || c.Parts > SaveParts || c.Part < 0 || c.Part >= c.Parts ||
		utf8.RuneCountInString(c.Text) > SavePart:
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	now := s.now()
	s.mu.Lock()
	if s.saves == nil {
		s.saves = map[string]*pendingSave{}
	}
	p := s.saves[d.ID]
	if p == nil || p.id != c.Save || now.Sub(p.at) > SaveFor {
		p = &pendingSave{id: c.Save, project: c.Project, path: c.Path, hash: c.Hash, crlf: c.CRLF, parts: make([]string, c.Parts), have: make([]bool, c.Parts), at: now}
		s.saves[d.ID] = p
	}
	if p.project != c.Project || p.path != c.Path || p.hash != c.Hash || len(p.parts) != c.Parts {
		delete(s.saves, d.ID)
		s.mu.Unlock()
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !p.have[c.Part] {
		p.have[c.Part] = true
		p.got++
	}
	p.size += len(c.Text) - len(p.parts[c.Part])
	p.parts[c.Part] = c.Text
	if p.size > MaxFileText*2 {
		delete(s.saves, d.ID)
		s.mu.Unlock()
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	}
	if p.got < len(p.parts) {
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	delete(s.saves, d.ID)
	s.mu.Unlock()
	hash, err := saveFile(dir, p.path, p.hash, strings.Join(p.parts, ""), p.crlf)
	switch {
	case errors.Is(err, errChanged):
		http.Error(w, "the file changed", http.StatusConflict)
	case errors.Is(err, errNotText):
		http.Error(w, "not a text file", http.StatusUnprocessableEntity)
	case err != nil:
		http.Error(w, "could not save", http.StatusNotFound)
	default:
		s.reply(w, k, d.ID, map[string]any{"path": p.path, "hash": hash})
	}
}

// isShell reports whether pane is a project's terminal (D119).
func (s *Server) isShell(ctx context.Context, pane string) bool {
	ps, err := s.Engine.Projects(ctx)
	if err != nil || pane == "" {
		return false
	}
	for _, p := range ps {
		if slices.ContainsFunc(p.Shells, func(x Shell) bool { return x.Pane == pane }) {
			return true
		}
	}
	return false
}

// isAgent reports whether pane is an agent pane the phone may see.
func (s *Server) isAgent(ctx context.Context, pane string) bool { return s.agent(ctx, pane) != nil }

// agent is pane's agent, or nil when it is none the phone may see.
func (s *Server) agent(ctx context.Context, pane string) *Agent {
	ps, err := s.Engine.Projects(ctx)
	if err != nil || pane == "" {
		return nil
	}
	for _, p := range ps {
		for _, a := range p.Agents {
			if a.Pane == pane {
				return &a
			}
		}
	}
	return nil
}

// wakeup is the channel closed at the next wake-up of device id's streams
// and polls (wake, wakeAll, T159.3). A stream takes it before it looks, so
// a wake-up while it looks is not lost.
func (s *Server) wakeup(id string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wakes == nil {
		s.wakes = map[string]chan struct{}{}
	}
	ch := s.wakes[id]
	if ch == nil {
		ch = make(chan struct{})
		s.wakes[id] = ch
	}
	return ch
}

// wake makes every stream and poll of device id look again now: it asked
// for something (a watch, a key sent, an action), each of its streams' own
// (D165).
func (s *Server) wake(id string) {
	s.mu.Lock()
	ch := s.wakes[id]
	delete(s.wakes, id)
	s.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

// wakeAll makes every stream and poll look again now: the devices changed
// (one removed, locked or made read only, D164).
func (s *Server) wakeAll() {
	s.mu.Lock()
	chs := s.wakes
	s.wakes = nil
	s.mu.Unlock()
	for _, ch := range chs {
		close(ch)
	}
}

// idleFor is how long a stream or a poll may wait before there is
// something to look at (T159.3): the agents' next look when due and the
// watched screen's (not while the device is locked: nothing goes out then),
// a whole window's pad (D178; not while locked either), the stream's
// heartbeat (beat; zero: none), and AgentsEvery at most. A request, a change
// of the devices or a whole window's output wakes it sooner.
func (s *Server) idleFor(f *feed, key string, beat time.Time) time.Duration {
	now := s.now()
	wait := s.agentsEvery()
	s.mu.Lock()
	watched := s.watch[key].pane != ""
	t := s.terms[key]
	s.mu.Unlock()
	if !f.locked {
		wait = min(wait, f.nextAgents.Sub(now))
		if watched {
			wait = min(wait, f.nextScreen.Sub(now))
		}
	}
	if !beat.IsZero() {
		wait = min(wait, beat.Sub(now))
	}
	if t != nil && !f.locked {
		if d, ok := t.padWait(now); ok {
			wait = min(wait, d)
		}
	}
	return max(wait, 0)
}

func (s *Server) agentsEvery() time.Duration {
	if s.AgentsEvery > 0 {
		return s.AgentsEvery
	}
	return 2 * time.Second
}

// events streams the device's sealed updates (Server-Sent Events): hello,
// the agents when they change, the watched pane's screen when it changes.
// The request proves the key with a sealed {"op":"events"} in a.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	d, k, code := s.device(r, r.URL.Query().Get("d"))
	if d == nil {
		http.Error(w, "not paired", code)
		return
	}
	// A stream may name itself (D165): its watch is then its own.
	stream := r.URL.Query().Get("s")
	if !streamRe.MatchString(stream) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var c Cmd
	if err := OpenChecked(k, d.ID, r.URL.Query().Get("a"), &s.guard, s.now(), &c); err != nil || c.Op != "events" {
		http.Error(w, "refused", http.StatusUnauthorized)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	s.Store.Touch(d.ID, s.now())
	// A named stream's watch and whole window are its own (D165, D168).
	var termWake chan struct{}
	if stream != "" {
		key := watchKey(d.ID, stream)
		termWake = s.openStream(key)
		defer s.closeStream(key, termWake)
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")

	send := func(v any) bool {
		sealed, err := sealJSON(k, d.ID, v)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", sealed); err != nil {
			return false
		}
		fl.Flush()
		return true
	}
	ctx := r.Context()
	f := &feed{stream: stream}
	key := watchKey(d.ID, stream)
	// It waits for a request, a change or a look that is due, not for a
	// tick (T159.3).
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	nextBeat := s.now().Add(15 * time.Second)
	for {
		woke := s.wakeup(d.ID)
		msgs, gone := s.collect(ctx, f, d)
		if gone {
			return // removed: it sees nothing more (D164)
		}
		for _, m := range msgs {
			if !send(m) {
				return
			}
		}
		if stream != "" && !s.sendTerm(ctx, d.ID, key, termWake, send) {
			return
		}
		if now := s.now(); !now.Before(nextBeat) {
			nextBeat = now.Add(15 * time.Second)
			if _, err := io.WriteString(w, ": beat\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
		timer.Reset(s.idleFor(f, key, nextBeat))
	wait:
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.Done:
				return
			case <-timer.C:
			case <-woke:
			case <-termWake:
				// The whole window's output, at once, without the rest (D168);
				// its pad may be due sooner now (D178).
				if !s.sendTerm(ctx, d.ID, key, termWake, send) {
					return
				}
				timer.Reset(s.idleFor(f, key, nextBeat))
				continue
			}
			break wait
		}
	}
}

func (s *Server) every() time.Duration {
	if s.Every > 0 {
		return s.Every
	}
	return 250 * time.Millisecond
}

// may is 0 while device id may see what was read for it, asked right before
// that is sent (D245): 401 once it is removed, 423 while it is locked. A
// devices file that cannot be read says nothing of it (D164).
func (s *Server) may(id string) int {
	switch d, err := s.Store.Lookup(id); {
	case err != nil:
		return 0
	case d == nil:
		return http.StatusUnauthorized
	case s.isLocked(d):
		return http.StatusLocked
	}
	return 0
}

// reply answers a command with what was read for it, if the device may
// still see it (D245).
func (s *Server) reply(w http.ResponseWriter, k Key, id string, v any) {
	switch s.may(id) {
	case http.StatusUnauthorized:
		http.Error(w, "not paired", http.StatusUnauthorized)
	case http.StatusLocked:
		http.Error(w, "locked", http.StatusLocked)
	default:
		s.answer(w, k, id, v)
	}
}

// answer answers a command with a sealed message: {"m": sealed}.
func (s *Server) answer(w http.ResponseWriter, k Key, id string, v any) {
	sealed, err := sealJSON(k, id, v)
	if err != nil {
		http.Error(w, "could not seal", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"m": sealed})
}

func derefCred(c *Cred) Cred {
	if c == nil {
		return Cred{}
	}
	return *c
}

func sealJSON(k Key, id string, v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return Seal(k, id, b)
}

// feed is what one device was last sent: its stream's, or its polls'
// between one poll and the next.
type feed struct {
	hello                  bool
	stream                 string // the stream it is (D165): its watched pane is its own
	locked                 bool   // its hello said locked (D117)
	readOnly               bool   // its hello said read only
	lastGen                int    // the watch whose screen was sent last
	lastAgents, lastScreen [32]byte
	lastPane               string
	nextAgents, nextScreen time.Time  // when the agents, the watched screen are looked at next
	used                   time.Time  // the last poll
	mu                     sync.Mutex // one poll at a time
}

// collect is what d has not been sent yet (look), if it may still see it
// once that has been read (D245): gone when it was removed meanwhile; locked
// meanwhile, it is told only that, and everything again after the unlock.
func (s *Server) collect(ctx context.Context, f *feed, d *Device) (msgs []any, gone bool) {
	for {
		msgs, gone = s.look(ctx, f, d)
		if gone || len(msgs) == 0 || f.locked {
			return msgs, gone
		}
		switch s.may(d.ID) {
		case http.StatusUnauthorized:
			return nil, true
		case http.StatusLocked:
			f.locked, f.hello = true, false // what was read is dropped
		default:
			return msgs, false
		}
	}
}

// look is what d has not been sent yet: hello first, then the agents
// when they changed (looked at every AgentsEvery), then the watched screen
// when it changed. gone reports a device removed since its stream or poll
// began: it is sent nothing more (D164).
func (s *Server) look(ctx context.Context, f *feed, d *Device) (msgs []any, gone bool) {
	var out []any
	now := s.now()
	// The device as it is now: a lock or an unlock since the stream began
	// counts (D117), and so does its removal (D164).
	switch cur, err := s.Store.Lookup(d.ID); {
	case err != nil:
		// Not read this time: the device as it was (D164).
	case cur == nil:
		return nil, true
	default:
		d = cur
	}
	if s.isLocked(d) {
		if f.locked && f.hello {
			return nil, false
		}
		f.hello, f.locked = true, true
		return []any{map[string]any{"t": "hello", "locked": true, "lock": true}}, false
	}
	if f.locked { // unlocked: everything again
		f.locked, f.hello = false, false
		f.lastAgents, f.lastScreen, f.lastPane, f.nextAgents = [32]byte{}, [32]byte{}, "", time.Time{}
	}
	if d.Lock != nil {
		s.keepUnlocked(d.ID) // its stream is open: it is in use
	}
	if f.hello && d.ReadOnly != f.readOnly {
		// Allowed control, or made read only, while it is connected: a
		// new hello says so at once (D160).
		f.hello = false
	}
	if !f.hello {
		f.hello, f.readOnly = true, d.ReadOnly
		hello := map[string]any{"t": "hello", "read_only": d.ReadOnly, "name": d.Name, "lock": d.Lock != nil}
		if d.Guest {
			hello["guest"] = true
		}
		if s.Look != nil {
			hello["theme"] = s.Look()
		}
		if m, ok := s.Engine.(Manager); ok && !d.Guest {
			hello["clis"] = m.Installed()
		}
		if s.Vapid != nil {
			hello["vapid"] = s.Vapid.Public()
			hello["push"] = d.Push != nil
		}
		if a, ok := s.Engine.(ApproveSetter); ok && !d.Guest {
			hello["approve"] = a.Approving()
		}
		if _, ok := s.asker(d); ok {
			hello["commander"] = true // once it is locked (D229)
		}
		if s.envsFor(d) {
			hello["envs"] = true // an environment applied from the phone (D194)
		}
		_, hello["changes"] = s.Engine.(Changer)
		_, hello["limits"] = s.Engine.(Limiter)
		_, hello["folders"] = s.Engine.(Folders)
		if d.Guest {
			hello["changes"], hello["limits"], hello["folders"] = false, false, false
		}
		_, hello["conversation"] = s.Engine.(Conversationer)
		if _, ok := s.Engine.(Attacher); ok && !d.Guest {
			hello["term"] = true // a project's whole window (D168)
			// Its typing numbered, its output deflated (D197).
			hello["term_seq"], hello["term_z"] = true, true
		}
		if s.Computer != "" {
			hello["computer"] = s.Computer
		}
		if s.Version != "" {
			hello["version"] = s.Version
		}
		out = append(out, hello)
	}
	if !now.Before(f.nextAgents) {
		agentsEvery := s.AgentsEvery
		if agentsEvery <= 0 {
			agentsEvery = 2 * time.Second
		}
		f.nextAgents = now.Add(agentsEvery)
		if ps, err := s.Engine.Projects(ctx); err == nil {
			if d.Guest {
				ps = forGuest(ps)
				s.unwatchHidden(watchKey(d.ID, f.stream), ps)
			}
			ps = s.withQuestions(ctx, ps, d)
			b, _ := json.Marshal(ps)
			if sum := sha256.Sum256(b); sum != f.lastAgents {
				f.lastAgents = sum
				out = append(out, map[string]any{"t": "agents", "projects": ps})
			}
		}
	}
	s.mu.Lock()
	wt := s.watch[watchKey(d.ID, f.stream)]
	s.mu.Unlock()
	if pane := wt.pane; pane != "" {
		// Every Every from when the look began, as a ticker kept it: a
		// slow look is not added to the wait (T159.3).
		f.nextScreen = now.Add(s.every())
		if sc, err := s.Engine.Screen(ctx, pane, wt.lines); err == nil {
			b, _ := json.Marshal(sc)
			if sum := sha256.Sum256(b); sum != f.lastScreen || pane != f.lastPane || wt.gen != f.lastGen {
				f.lastGen = wt.gen
				f.lastScreen, f.lastPane = sum, pane
				out = append(out, map[string]any{"t": "screen", "pane": pane, "screen": sc})
			}
		}
	}
	return out, false
}

// PollWait is the longest a poll waits for something new; FeedFor is how
// long a polling device's feed is kept after its last poll.
var (
	PollWait = 20 * time.Second
	FeedFor  = 2 * time.Minute
)

// poll is the stream for where a proxy holds it (D115): the sealed messages
// the stream would carry, at once when there is something new, else after
// PollWait with none. The request proves the key with a sealed
// {"op":"poll"} in a; "first" starts the device's feed over.
func (s *Server) poll(w http.ResponseWriter, r *http.Request) {
	d, k, code := s.device(r, r.URL.Query().Get("d"))
	if d == nil {
		http.Error(w, "not paired", code)
		return
	}
	var c struct {
		Op    string `json:"op"`
		First bool   `json:"first"`
	}
	if err := OpenChecked(k, d.ID, r.URL.Query().Get("a"), &s.guard, s.now(), &c); err != nil || c.Op != "poll" {
		http.Error(w, "refused", http.StatusUnauthorized)
		return
	}
	s.Store.Touch(d.ID, s.now())
	s.mu.Lock()
	if s.feeds == nil {
		s.feeds = map[string]*feed{}
	}
	for id, f := range s.feeds {
		if s.now().Sub(f.used) > FeedFor {
			delete(s.feeds, id)
		}
	}
	f := s.feeds[d.ID]
	if f == nil || c.First {
		f = &feed{}
		s.feeds[d.ID] = f
	}
	f.used = s.now()
	s.mu.Unlock()

	// One poll at a time per device works the feed.
	f.mu.Lock()
	defer f.mu.Unlock()
	ctx := r.Context()
	// It waits for a request, a change or a look that is due, not for a
	// tick (T159.3).
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	deadline := time.NewTimer(PollWait)
	defer deadline.Stop()
	var msgs []any
	for {
		woke := s.wakeup(d.ID)
		var gone bool
		msgs, gone = s.collect(ctx, f, d)
		if gone {
			// Removed while it waited (D164).
			http.Error(w, "not paired", http.StatusUnauthorized)
			return
		}
		if len(msgs) > 0 {
			break
		}
		timer.Reset(s.idleFor(f, watchKey(d.ID, f.stream), time.Time{}))
		select {
		case <-ctx.Done():
			return
		case <-s.Done:
		case <-deadline.C:
		case <-timer.C:
			continue
		case <-woke:
			continue
		}
		break
	}
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		sealed, err := sealJSON(k, d.ID, m)
		if err != nil {
			http.Error(w, "cannot seal", http.StatusInternalServerError)
			return
		}
		out = append(out, sealed)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string][]string{"m": out})
}
