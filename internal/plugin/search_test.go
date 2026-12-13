package plugin

import (
	"context"
	"errors"
	"strconv"
	"strings"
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

// TestSearchCollection (D196): a repository with the collection topic
// lists its top folders' plugins, each with its manifest's description and
// the repository's stars, installed from its folder; the search box's
// words narrow them (all when none matches); a folder whose manifest does
// not read, a deeper one and a large one are left out; a tree GitHub
// refuses leaves the repository's row; a repository without the topic is
// one row.
func TestSearchCollection(t *testing.T) {
	g, s := useGitHub(t)
	man := func(id, name, desc string) plugintest.File {
		return plugintest.File{Body: "id = \"" + id + "\"\nname = \"" + name + "\"\nversion = \"1.0.0\"\ndescription = \"" + desc + "\"\n"}
	}
	g.Push("ann", "imux-plugins", "main", map[string]plugintest.File{
		"README.md":                  {Body: "# plugins"},
		"notify/" + ManifestFile:     man("notify", "Notify", "A push notification on your phone"),
		"notify/notify.py":           {Body: "print()"},
		"reviewr/" + ManifestFile:    man("reviewr", "Reviewr", "Comment on an agent's changes"),
		"broken/" + ManifestFile:     {Body: "id = \n"},
		"large/" + ManifestFile:      {Body: "# " + strings.Repeat("x", maxRawManifest) + "\n" + man("large", "L", "l").Body},
		"deep/x/" + ManifestFile:     man("deep", "Deep", "too deep"),
		".github/workflows/test.yml": {Body: "on: push"},
	})
	g.Describe("ann", "imux-plugins", "Ann's plugins: phone notifications, reviews", 30, Topic, CollectionTopic)
	g.Push("bob", "notes", "main", map[string]plugintest.File{ManifestFile: man("notes", "Notes", "Notes")})
	g.Describe("bob", "notes", "Notes beside the agent, a push away", 90)
	ctx := context.Background()
	names := func(fs []Found) string {
		var out []string
		for _, f := range fs {
			out = append(out, f.Name()+" "+strconv.Itoa(f.Stars)+" "+f.Description)
		}
		return strings.Join(out, " | ")
	}
	found, err := Search(ctx, "")
	if want := "bob/notes 90 Notes beside the agent, a push away | ann/imux-plugins/notify 30 A push notification on your phone | ann/imux-plugins/reviewr 30 Comment on an agent's changes"; err != nil || names(found) != want {
		t.Fatalf("found %q %v, want %q", names(found), err, want)
	}
	if src, err := ParseSource(found[1].Name()); err != nil || src.Sub != "notify" || src.Repo != "imux-plugins" {
		t.Fatalf("source %+v %v", src, err)
	}
	if found, _ := Search(ctx, "PHONE"); names(found) != "ann/imux-plugins/notify 30 A push notification on your phone" {
		t.Fatalf("phone: %q", names(found))
	}
	if found, _ := Search(ctx, "ann"); !strings.Contains(names(found), "notify") || !strings.Contains(names(found), "reviewr") {
		t.Fatalf("the repository's own word: %q", names(found))
	}
	// Kept with the search's answer, as the rest.
	if r := s.SearchNow(ctx, ""); len(r.Found) != 3 || s.Cached("").Found[2].Path != "reviewr" {
		t.Fatalf("kept %+v", s.Cached(""))
	}
	// A tree that cannot be read: the repository's row.
	g.Untree("ann", "imux-plugins")
	if found, _ := Search(ctx, ""); names(found) != "bob/notes 90 Notes beside the agent, a push away | ann/imux-plugins 30 Ann's plugins: phone notifications, reviews" {
		t.Fatalf("no tree: %q", names(found))
	}
}
