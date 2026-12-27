// Package askbox keeps the Commander's questions while they wait for the
// user (D224, D229): the computer's box and the phone's server read them
// from files only the user can read, and the first answer counts.
package askbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/popmenu"
)

// Wait is how long a question waits for the user.
const Wait = 10 * time.Minute

// Question is what one box asks: Text says what it is about, a line each;
// the first choice, where it starts, is always No, then Choices.
type Question struct {
	Title   string
	Text    []string
	No      string
	Choices []string
	Pane    string    // the Commander's that asks
	At      time.Time // when
}

// Pending is a question that waits. Hash is the SHA-256 of all it says.
type Pending struct {
	ID, Hash string
	Question
}

// Reply is an answer: N the choice's place in Choices, -1 for No; From the
// phone's name, "" the computer's box.
type Reply struct {
	N    int
	From string
}

// ErrGone is an answer to a question that was answered already, does not
// wait any more, or is not the one the answer is for.
var ErrGone = errors.New("the question does not wait any more")

func file(id string) string      { return filepath.Join(paths.Menus(), id+".ask.json") }
func replyFile(id string) string { return filepath.Join(paths.Menus(), id+".reply.json") }

// Save keeps q until Discard, under a new id.
func Save(q Question) (string, error) {
	id, err := popmenu.NewID()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(q)
	if err != nil {
		return "", err
	}
	return id, paths.WriteFile(file(id), b)
}

// Load is the question id, or ErrGone.
func Load(id string) (*Pending, error) {
	if !popmenu.ValidID(id) {
		return nil, ErrGone
	}
	b, err := os.ReadFile(file(id))
	if err != nil {
		return nil, ErrGone
	}
	p := Pending{ID: id}
	if err := json.Unmarshal(b, &p.Question); err != nil {
		return nil, ErrGone
	}
	sum := sha256.Sum256(b)
	p.Hash = hex.EncodeToString(sum[:])
	return &p, nil
}

// List is the questions that wait at now, the oldest first.
func List(now time.Time) []Pending {
	es, _ := os.ReadDir(paths.Menus())
	var out []Pending
	for _, e := range es {
		id, ok := strings.CutSuffix(e.Name(), ".ask.json")
		if !ok {
			continue
		}
		p, err := Load(id)
		if err != nil || now.Sub(p.At) > Wait {
			continue // what asked it ended without a word
		}
		if _, err := os.Stat(replyFile(id)); err == nil {
			continue
		}
		out = append(out, *p)
	}
	slices.SortStableFunc(out, func(a, b Pending) int { return a.At.Compare(b.At) })
	return out
}

// Answer answers the question id while it is the one of hash and nobody
// has; else ErrGone.
func Answer(id, hash string, r Reply) error {
	p, err := Load(id)
	if err != nil || p.Hash != hash || r.N < -1 || r.N >= len(p.Choices) {
		return ErrGone
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	// Made once: the first answer has it.
	f, err := os.OpenFile(replyFile(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, paths.FileMode)
	if errors.Is(err, os.ErrExist) {
		return ErrGone
	}
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if _, serr := os.Stat(file(id)); serr != nil { // given up meanwhile
		_ = os.Remove(replyFile(id))
		return ErrGone
	}
	return err
}

// Answered is the question id's answer, once it has one.
func Answered(id string) (Reply, bool) {
	r := Reply{N: -1}
	if !popmenu.ValidID(id) {
		return r, false
	}
	b, err := os.ReadFile(replyFile(id))
	if err != nil || json.Unmarshal(b, &r) != nil { // being written
		return Reply{N: -1}, false
	}
	return r, true
}

// Waits reports whether the question id still waits.
func Waits(id string) bool {
	if !popmenu.ValidID(id) {
		return false
	}
	_, err := os.Stat(file(id))
	_, rerr := os.Stat(replyFile(id))
	return err == nil && rerr != nil
}

// Discard removes the question id and its answer; a box that still shows it
// closes.
func Discard(id string) {
	if popmenu.ValidID(id) {
		_ = os.Remove(file(id))
		_ = os.Remove(replyFile(id))
	}
}
