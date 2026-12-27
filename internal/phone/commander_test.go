package phone

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/askbox"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// commandEngine is a project with an agent and a Commander.
type commandEngine struct {
	fakeEngine
	state string      // the Commander's
	plain atomic.Bool // it is not marked as one yet
}

func (e *commandEngine) Projects(context.Context) ([]Project, error) {
	return []Project{{Name: "api", Session: "api-1", Agents: []Agent{
		{Pane: "%1", CLI: "claude"}, {Pane: "%2", CLI: "claude", Name: "Boss", State: e.state, Commander: !e.plain.Load()},
	}}}, nil
}

// TestGuestNoCommander (D229): a guest, allowed control or not, does not see
// a Commander and may not watch, read, answer or type to one.
func TestGuestNoCommander(t *testing.T) {
	for _, control := range []bool{false, true} {
		eng := &commandEngine{fakeEngine: fakeEngine{screen: "private"}}
		s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
		g := pairGuest(t, s)
		if err := s.Store.SetReadOnly(g.id, !control); err != nil {
			t.Fatal(err)
		}
		for _, c := range []map[string]any{
			{"op": "watch", "pane": "%2"},
			{"op": "conversation", "pane": "%2"},
			{"op": "send", "pane": "%2", "text": "buy it"},
			{"op": "answer", "pane": "%2", "yes": true, "prompt": "9f"},
		} {
			if code := g.cmd(c); code != http.StatusNotFound {
				t.Errorf("control %v: a guest's %v on a Commander: %d", control, c["op"], code)
			}
		}
		if len(eng.sent) != 0 {
			t.Errorf("control %v: typed %v", control, eng.sent)
		}
		_, ms := g.pollOnce(true, "")
		b, _ := json.Marshal(ms)
		if strings.Contains(string(b), "%2") || strings.Contains(string(b), "Boss") || strings.Contains(string(b), "private") || !strings.Contains(string(b), "%1") {
			t.Errorf("control %v: a guest was sent %s", control, b)
		}
		if code := g.cmd(map[string]any{"op": "watch", "pane": "%1"}); code != http.StatusNoContent {
			t.Errorf("control %v: a guest's watch of an agent: %d", control, code)
		}
	}
}

// TestGuestUnwatched (D229): a guest that watched the Commander's pane before
// it was marked as one is sent its screen no more.
func TestGuestUnwatched(t *testing.T) {
	eng := &commandEngine{fakeEngine: fakeEngine{screen: "before"}}
	eng.plain.Store(true)
	s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	g := pairGuest(t, s)
	if code := g.cmd(map[string]any{"op": "watch", "pane": "%2"}); code != http.StatusNoContent {
		t.Fatalf("watch: %d", code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := g.events(ctx)
	next(t, ch, "screen")
	eng.plain.Store(false)
	time.Sleep(100 * time.Millisecond)
	eng.mu.Lock()
	eng.screen = "private"
	eng.mu.Unlock()
	for end := time.After(300 * time.Millisecond); ; {
		select {
		case m := <-ch:
			if b, _ := json.Marshal(m); strings.Contains(string(b), "private") {
				t.Fatalf("a guest was sent %s", b)
			}
		case <-end:
			return
		}
	}
}

// askEngine is commandEngine with questions, and the CLIs to open.
type askEngine struct {
	commandEngine
	acts []Action
}

func (e *askEngine) Installed() []CLI {
	return []CLI{{ID: "claude", Name: "Claude", Commander: true}, {ID: "other", Name: "Other"}}
}

func (e *askEngine) Act(_ context.Context, a Action) error {
	e.acts = append(e.acts, a)
	return nil
}
func (e *askEngine) Questions(context.Context) []askbox.Pending { return askbox.List(time.Now()) }
func (e *askEngine) AnswerQuestion(_ context.Context, id, hash string, r askbox.Reply) error {
	return askbox.Answer(id, hash, r)
}

// askPhone is a phone paired with an askEngine, its passkey, and a question
// that waits.
type askPhone struct {
	*phone
	t   *testing.T
	s   *Server
	eng *askEngine
	key *authenticator
	q   askbox.Pending
}

func newAskPhone(t *testing.T) *askPhone {
	t.Helper()
	testutil.Isolate(t)
	eng := &askEngine{}
	s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	p := &askPhone{phone: pairWith(t, s), t: t, s: s, eng: eng, key: newAuthenticator(t, AlgES256)}
	p.question("Buy the blue one?")
	return p
}

func (p *askPhone) question(text string) {
	p.t.Helper()
	if p.q.ID != "" {
		askbox.Discard(p.q.ID)
	}
	id, err := askbox.Save(askbox.Question{Title: "The Commander asks", Text: []string{text}, No: "No", Choices: []string{"Yes", "Yes, Auto"}, Pane: "%2", At: time.Now()})
	if err != nil {
		p.t.Fatal(err)
	}
	q, err := askbox.Load(id)
	if err != nil {
		p.t.Fatal(err)
	}
	p.q = *q
}

func (p *askPhone) lock() {
	p.t.Helper()
	_, m := p.reply(map[string]any{"op": "lock-challenge"})
	if code := p.cmd(map[string]any{"op": "lock-set", "cred": p.key.create(p.t, m["challenge"].(string))}); code != http.StatusNoContent {
		p.t.Fatalf("lock-set: %d", code)
	}
}

func (p *askPhone) msg(op string, n int) map[string]any {
	return map[string]any{"op": op, "pane": "%2", "ask": p.q.ID, "prompt": p.q.Hash, "choice": n}
}

// sign is the passkey's signature for choice n.
func (p *askPhone) sign(n int) map[string]any {
	p.t.Helper()
	code, m := p.reply(p.msg("ask-challenge", n))
	if code != http.StatusOK || m["id"] != p.key.id {
		p.t.Fatalf("ask-challenge: %d %v", code, m)
	}
	return p.key.get(p.t, m["challenge"].(string))
}

func (p *askPhone) answer(n int, cred any) int {
	m := p.msg("ask-answer", n)
	if cred != nil {
		m["cred"] = cred
	}
	return p.cmd(m)
}

func (p *askPhone) unanswered(what string) {
	p.t.Helper()
	if r, ok := askbox.Answered(p.q.ID); ok {
		p.t.Fatalf("%s: answered %+v", what, r)
	}
}

// TestAskSigned (D229): a yes counts with the passkey's signature for that
// question and that choice, once and in time; anything else is refused.
func TestAskSigned(t *testing.T) {
	p := newAskPhone(t)
	p.lock()
	refuse := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %d, want %d", what, got, want)
		}
		p.unanswered(what)
	}
	refuse("no signature", p.answer(0, nil), http.StatusForbidden)
	_, m := p.reply(map[string]any{"op": "lock-challenge"})
	refuse("an unlock's signature", p.answer(0, p.key.get(t, m["challenge"].(string))), http.StatusForbidden)
	refuse("another choice's", p.answer(1, p.sign(0)), http.StatusForbidden)
	old := p.sign(0)
	p.sign(0) // a newer challenge
	refuse("an older challenge's", p.answer(0, old), http.StatusForbidden)
	forged := newAuthenticator(t, AlgES256)
	_, m = p.reply(p.msg("ask-challenge", 0))
	refuse("another key's", p.answer(0, forged.get(t, m["challenge"].(string))), http.StatusForbidden)
	p.key.flags = 0x01 // touched, but no Face ID, fingerprint or PIN
	refuse("an unverified user's", p.answer(0, p.sign(0)), http.StatusForbidden)
	p.key.flags = 0x05
	late := p.sign(0)
	now := time.Now
	p.s.Now = func() time.Time { return now().Add(50 * time.Second) }
	if code := p.answer(0, late); code != http.StatusNoContent {
		t.Fatalf("in time: %d", code)
	}
	p.s.Now = nil
	if r, ok := askbox.Answered(p.q.ID); !ok || r.N != 0 || r.From == "" {
		t.Errorf("answered %+v %v", r, ok)
	}
	if code := p.answer(0, late); code != http.StatusConflict {
		t.Errorf("a second time: %d", code)
	}

	// The question changes after it was signed, the pane being the same.
	p.question("Buy the red one?")
	cred := p.sign(0)
	was := p.q
	p.question("Delete everything?")
	refuse("a changed question", p.answer(0, cred), http.StatusForbidden)
	mine := p.q
	p.q = was
	if code := p.answer(0, cred); code != http.StatusConflict {
		t.Errorf("a question gone: %d", code)
	}
	p.q = mine
	m2 := p.msg("ask-answer", -1)
	m2["pane"] = "%1"
	refuse("another agent's pane", p.cmd(m2), http.StatusConflict)
	refuse("no such choice", p.answer(2, nil), http.StatusBadRequest)
	if code := p.answer(-1, nil); code != http.StatusNoContent {
		t.Errorf("a no: %d", code)
	}
	if r, ok := askbox.Answered(p.q.ID); !ok || r.N != -1 {
		t.Errorf("a no answered %+v %v", r, ok)
	}
}

// TestAskLate: a signature after ChallengeFor is refused.
func TestAskLate(t *testing.T) {
	p := newAskPhone(t)
	p.lock()
	p.sign(0)
	purpose := askPurpose(p.id, &p.q, 0)
	p.s.mu.Lock()
	c := p.s.challenges[purpose]
	c.until = time.Now().Add(-time.Second)
	p.s.challenges[purpose] = c
	p.s.mu.Unlock()
	if code := p.answer(0, p.key.get(t, b64u.EncodeToString(c.value))); code != http.StatusForbidden {
		t.Errorf("late: %d", code)
	}
	p.unanswered("late")
}

// TestAskOtherPhone: one phone's signature is no answer from another.
func TestAskOtherPhone(t *testing.T) {
	p := newAskPhone(t)
	p.lock()
	b := &askPhone{phone: p.pairAnother(p.s), t: t, s: p.s, eng: p.eng, key: newAuthenticator(t, AlgES256), q: p.q}
	b.key.id = "cred-2"
	b.lock()
	if code := b.answer(0, p.sign(0)); code != http.StatusForbidden {
		t.Errorf("another phone's signature: %d", code)
	}
	p.unanswered("another phone's signature")
}

// TestAskWho (D229): only the owner's phone with control and a lock is sent
// the question, may answer it, and may open a Commander.
func TestAskWho(t *testing.T) {
	open := map[string]any{"op": "act", "act": "new", "pane": "%1", "cli": "claude", "commander": true}
	for _, c := range []struct {
		name                  string
		lock, readOnly, guest bool
		sent                  bool
		open, no              int
	}{
		{name: "locked", lock: true, sent: true, open: 204, no: 204},
		{name: "no lock", open: 428, no: 428},
		{name: "only watches", lock: true, readOnly: true, open: 403, no: 403},
		{name: "a guest", lock: true, guest: true, open: 403, no: 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newAskPhone(t)
			if c.lock {
				p.lock()
			}
			if err := p.s.Store.update(p.id, func(d *Device) { d.ReadOnly, d.Guest = c.readOnly, c.guest }); err != nil {
				t.Fatal(err)
			}
			_, ms := p.pollOnce(true, "")
			b, _ := json.Marshal(ms)
			if got := strings.Contains(string(b), "blue one"); got != c.sent {
				t.Errorf("sent the question: %v\n%s", got, b)
			}
			if got := p.cmd(open); got != c.open {
				t.Errorf("open: %d, want %d", got, c.open)
			}
			if want := c.open == 204; want != (len(p.eng.acts) == 1 && p.eng.acts[0].Commander) {
				t.Errorf("acts %+v", p.eng.acts)
			}
			if got := p.answer(-1, nil); got != c.no {
				t.Errorf("answer: %d, want %d", got, c.no)
			}
			if _, ok := askbox.Answered(p.q.ID); ok != (c.no == 204) {
				t.Errorf("answered: %v", ok)
			}
		})
	}
	p := newAskPhone(t)
	p.lock()
	bad := map[string]any{"op": "act", "act": "new", "pane": "%1", "cli": "other", "commander": true}
	if code := p.cmd(bad); code != http.StatusBadRequest || len(p.eng.acts) != 0 {
		t.Errorf("a CLI that cannot be one: %d %v", code, p.eng.acts)
	}
	// Locked again, it is sent nothing and may do nothing until unlocked.
	p.cmd(map[string]any{"op": "lock"})
	if code := p.answer(-1, nil); code != http.StatusLocked {
		t.Errorf("a locked phone's answer: %d", code)
	}
	p.unanswered("a locked phone")
}

// pairAnother pairs one more phone with p's server.
func (p *phone) pairAnother(s *Server) *phone {
	p.t.Helper()
	pend, err := s.Store.NewPairing(time.Now())
	if err != nil {
		p.t.Fatal(err)
	}
	d, err := s.Store.Pair(pend.Token, "another", false, time.Now())
	if err != nil {
		p.t.Fatal(err)
	}
	k, _ := ParseKey(pend.Key)
	return &phone{t: p.t, srv: p.srv, id: d.ID, key: k}
}

// TestAskNotify (D229): a question is told once, without a word of it, to
// the phones that may answer; a guest is told nothing about a Commander.
func TestAskNotify(t *testing.T) {
	svc := &pushService{}
	ps := httptest.NewTLSServer(svc)
	defer ps.Close()
	letPushHost(t, ps.URL)
	p := newAskPhone(t)
	p.lock()
	v, err := p.s.Store.VAPID()
	if err != nil {
		t.Fatal(err)
	}
	p.s.Vapid, p.s.PushClient = v, ps.Client()
	br, sub := newBrowser(t, ps.URL+"/push/mine")
	_, other := newBrowser(t, ps.URL+"/push/guest")
	guest := p.pairAnother(p.s)
	if err := p.s.Store.update(guest.id, func(d *Device) { d.Guest, d.Push = true, &other }); err != nil {
		t.Fatal(err)
	}
	if err := p.s.Store.SetPush(p.id, &sub); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	askbox.Discard(p.q.ID)
	last := p.s.notifyOnce(ctx, nil)
	p.question("Buy the blue one?")
	last = p.s.notifyOnce(ctx, last)
	last = p.s.notifyOnce(ctx, last)
	if svc.count() != 1 {
		t.Fatalf("pushes: %d, want 1", svc.count())
	}
	var n Notification
	if err := json.Unmarshal(br.open(t, svc.bodies[0]), &n); err != nil {
		t.Fatal(err)
	}
	if n.Title != "i-mux" || n.Body != "An agent needs you" || n.Pane != "%2" || n.Prompt != "" || len(n.Actions) != 0 {
		t.Errorf("notification %+v", n)
	}
	p.eng.state = "blocked" // the Commander's own CLI asks
	p.s.notifyOnce(ctx, last)
	if svc.count() != 2 {
		t.Errorf("pushes: %d, want the owner's one more only", svc.count())
	}
}

// TestCanAnswer: a phone is waited for only while phone access is on and one
// that may answer is paired.
func TestCanAnswer(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	pend, _ := st.NewPairing(time.Now())
	d, err := st.Pair(pend.Token, "mine", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, want bool) {
		t.Helper()
		if got := st.CanAnswer(); got != want {
			t.Errorf("%s: %v", what, got)
		}
	}
	_ = st.SetLock(d.ID, &Passkey{ID: "x"})
	check("off", false)
	_ = st.SetOn(true)
	check("on, no server", false)
	_ = st.write("server.json", Info{PID: os.Getpid()})
	check("on", true)
	_ = st.SetReadOnly(d.ID, true)
	check("only watches", false)
	_ = st.SetReadOnly(d.ID, false)
	_ = st.SetLock(d.ID, nil)
	check("no lock", false)
}
