package plugin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
)

// TestSearch (D192): the repositories with the topic, the most stars first,
// the search box's words narrowing them; a repository without it is not
// one.
func TestSearch(t *testing.T) {
	g, _ := useGitHub(t)
	files := map[string]plugintest.File{ManifestFile: {Body: "id = \"x\"\nname = \"X\"\nversion = \"1.0.0\"\n"}}
	g.Push("acme", "reviewer", "main", files)
	g.Describe("acme", "reviewer", "Review an agent's diff", 40)
	g.Push("bob", "notes", "main", files)
	g.Describe("bob", "notes", "Notes beside the agent", 90)
	g.Push("carol", "other", "main", files)
	g.Describe("carol", "other", "Not a plugin", 500, "go")
	ctx := context.Background()
	found, err := Search(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].Name() != "bob/notes" || found[0].Stars != 90 || found[1].Name() != "acme/reviewer" || found[1].Description != "Review an agent's diff" {
		t.Fatalf("found %+v", found)
	}
	if found, err := Search(ctx, "  DIFF  "); err != nil || len(found) != 1 || found[0].Name() != "acme/reviewer" {
		t.Fatalf("diff: %+v %v", found, err)
	}
	if found, err := Search(ctx, "nothing-has-this"); err != nil || len(found) != 0 {
		t.Fatalf("no match: %+v %v", found, err)
	}
}

// TestSearchKept (D192): an answer is used again for SearchFresh, for the
// same words however typed, then asked again; GitHub's refusal is kept
// until its limit ends, and said as its limit.
func TestSearchKept(t *testing.T) {
	g, s := useGitHub(t)
	g.Push("acme", "reviewer", "main", map[string]plugintest.File{ManifestFile: {Body: "id = \"x\"\n"}})
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	ctx := context.Background()
	if c := s.Cached("x"); !c.At.IsZero() || c.Fresh(now) {
		t.Fatalf("kept before any search: %+v", c)
	}
	r := s.Lookup(ctx, "Review  ")
	if r.Error() != nil || len(r.Found) != 1 || g.Asked("/search") != 1 {
		t.Fatalf("first: %+v, asked %d", r, g.Asked("/search"))
	}
	now = now.Add(SearchFresh - time.Second)
	if r := s.Lookup(ctx, "review"); len(r.Found) != 1 || g.Asked("/search") != 1 {
		t.Fatalf("kept: %+v, asked %d", r, g.Asked("/search"))
	}
	now = now.Add(2 * time.Second)
	if c := s.Cached("review"); c.Fresh(now) {
		t.Fatal("fresh after SearchFresh")
	}
	g.Limited = true
	r = s.Lookup(ctx, "review")
	var le *LimitError
	if !errors.As(r.Error(), &le) || le.Until.Year() != 2100 || len(r.Found) != 0 {
		t.Fatalf("refused: %+v %v", r, r.Error())
	}
	g.Limited = false
	now = now.Add(time.Hour) // still before 2100
	if r := s.Lookup(ctx, "review"); !errors.As(r.Error(), &le) || g.Asked("/search") != 2 {
		t.Fatalf("the refusal kept: %+v, asked %d", r, g.Asked("/search"))
	}
	// Other errors are kept SearchFresh too, then asked again.
	GitHub = "http://127.0.0.1:1"
	if r := s.SearchNow(ctx, "other"); r.Error() == nil || r.Fresh(now.Add(SearchFresh)) || !r.Fresh(now) {
		t.Fatalf("an error: %+v", r)
	}
	for i := range maxSearches + 5 {
		now = now.Add(time.Second)
		s.SearchNow(ctx, "words "+string(rune('a'+i)))
	}
	if n := len(s.searches().Searches); n != maxSearches {
		t.Fatalf("%d searches kept", n)
	}
}
