package phone

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/askbox"
)

// The Commander from the phone (D229): the owner's phone with control and a
// lock opens one, sees the question i-mux asks for it and answers. A yes is
// the passkey's signature of a challenge made for that question and that
// choice.

// Asker is a Manager that has the Commander's questions.
type Asker interface {
	// Questions are the ones that wait.
	Questions(ctx context.Context) []askbox.Pending
	// AnswerQuestion answers question id while it is the one of hash and
	// nobody has; else askbox.ErrGone.
	AnswerQuestion(ctx context.Context, id, hash string, r askbox.Reply) error
}

// Ask is a Commander's question as the phone shows it.
type Ask struct {
	ID      string   `json:"id"`
	Hash    string   `json:"hash"`
	Title   string   `json:"title"`
	Text    []string `json:"text"`
	No      string   `json:"no"`
	Choices []string `json:"choices"`
}

// Commands reports whether d may open a Commander and answer its questions:
// the owner's, with control, and locked with a passkey.
func (d *Device) Commands() bool { return !d.Guest && !d.ReadOnly && d.Lock != nil }

// CanAnswer reports whether a phone may answer a Commander now: phone access
// is on, and one that may is paired.
func (s *Store) CanAnswer() bool {
	if !s.Settings().On || s.Running() == nil {
		return false
	}
	ds, err := s.Devices()
	if err != nil {
		return false
	}
	for i := range ds {
		if ds[i].Commands() {
			return true
		}
	}
	return false
}

// asker is the engine's questions when d may have a Commander at all, once
// it is locked.
func (s *Server) asker(d *Device) (Asker, bool) {
	a, ok := s.Engine.(Asker)
	_, m := s.Engine.(Manager)
	return a, ok && m && !d.Guest && !d.ReadOnly
}

// withQuestions puts the questions that wait on their Commanders, which then
// need the user, for a device that may answer them.
func (s *Server) withQuestions(ctx context.Context, ps []Project, d *Device) []Project {
	a, ok := s.asker(d)
	if !ok || !d.Commands() {
		return ps
	}
	qs := a.Questions(ctx)
	if len(qs) == 0 {
		return ps
	}
	out := make([]Project, len(ps))
	for i, p := range ps {
		p.Agents = append([]Agent{}, p.Agents...)
		for j := range p.Agents {
			if q := questionOf(qs, p.Agents[j]); q != nil {
				p.Agents[j].State = "blocked"
				p.Agents[j].Ask = &Ask{ID: q.ID, Hash: q.Hash, Title: q.Title, Text: q.Text, No: q.No, Choices: q.Choices}
			}
		}
		out[i] = p
	}
	return out
}

// questionOf is the question that waits on Commander a, or nil.
func questionOf(qs []askbox.Pending, a Agent) *askbox.Pending {
	if !a.Commander {
		return nil
	}
	for i := range qs {
		if qs[i].Pane == a.Pane {
			return &qs[i]
		}
	}
	return nil
}

// ask runs ask-challenge, which gives the challenge to sign for one choice
// of a question, and ask-answer, which answers it.
func (s *Server) ask(ctx context.Context, w http.ResponseWriter, k Key, d *Device, c Cmd) {
	a, ok := s.asker(d)
	switch {
	case !ok && d.ReadOnly:
		http.Error(w, "this phone only watches", http.StatusForbidden)
		return
	case !ok:
		http.Error(w, "no Commander here", http.StatusNotImplemented)
		return
	case !d.Commands():
		http.Error(w, "lock this phone first", http.StatusPreconditionRequired)
		return
	case c.Choice == nil || c.Prompt == "":
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	n := *c.Choice
	ag := s.agent(ctx, c.Pane)
	if ag == nil {
		http.Error(w, "no such agent", http.StatusNotFound)
		return
	}
	q := questionOf(a.Questions(ctx), *ag)
	if q == nil || q.ID != c.Ask || q.Hash != c.Prompt {
		http.Error(w, "the question changed", http.StatusConflict)
		return
	}
	if n < -1 || n >= len(q.Choices) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	purpose := askPurpose(d.ID, q, n)
	if c.Op == "ask-challenge" {
		s.dropChallenges(d.ID + askSep) // one at a time
		s.reply(w, k, d.ID, map[string]any{"challenge": b64u.EncodeToString(s.newChallenge(purpose)), "id": d.Lock.ID})
		return
	}
	// A no needs no signature: it does nothing.
	if n >= 0 && (c.Cred == nil || s.assert(purpose, d.Lock, *c.Cred) != nil) {
		http.Error(w, "refused", http.StatusForbidden)
		return
	}
	name := d.Name
	if name == "" {
		name = "?" // never the computer's own box
	}
	switch err := a.AnswerQuestion(ctx, q.ID, q.Hash, askbox.Reply{N: n, From: name}); {
	case errors.Is(err, askbox.ErrGone):
		http.Error(w, "the question changed", http.StatusConflict)
	case err != nil:
		http.Error(w, "not answered", http.StatusBadGateway)
	default:
		s.wake(d.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// askSep keeps a question's challenges apart from a device's unlock, whose
// name is the device's id alone (ids are base64: no NUL).
const askSep = "\x00ask\x00"

// askPurpose is what a challenge is for: device id's choice n of question q,
// as it is worded now. Only the same one takes it.
func askPurpose(id string, q *askbox.Pending, n int) string {
	sum := sha256.Sum256([]byte(q.ID + "\x00" + q.Hash + "\x00" + strconv.Itoa(n)))
	return id + askSep + hex.EncodeToString(sum[:])
}

// dropChallenges forgets the challenges whose name starts with prefix.
func (s *Server) dropChallenges(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.challenges {
		if strings.HasPrefix(k, prefix) {
			delete(s.challenges, k)
		}
	}
}

// Questions are the Commander's questions that wait on this computer.
func (e *CoreEngine) Questions(context.Context) []askbox.Pending { return askbox.List(time.Now()) }

// AnswerQuestion answers one; its box on the computer closes.
func (e *CoreEngine) AnswerQuestion(_ context.Context, id, hash string, r askbox.Reply) error {
	return askbox.Answer(id, hash, r)
}
