package envfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func TestParse(t *testing.T) {
	text := strings.Join([]string{
		"# a comment",
		"",
		"BASE_URL=https://example.test/api",
		"export TOKEN='fake key'",
		`QUOTED="say \"hi\" \\ there" # trailing comment`,
		"PLAIN=value # comment",
		"SPACED = padded ",
		"EMPTY=",
		"DUP=first",
		"DUP=second",
		"not a line",
		"1BAD=x",
		"PATH=/evil",
		"IMUX_PANE=%1",
		"OPEN='unclosed",
		"exported=lower",
		"\tINDENTED=yes\r",
	}, "\n")
	e := Parse("test", text)
	want := []Var{
		{"BASE_URL", "https://example.test/api"},
		{"TOKEN", "fake key"},
		{"QUOTED", `say "hi" \ there`},
		{"PLAIN", "value"},
		{"SPACED", "padded"},
		{"EMPTY", ""},
		{"DUP", "second"},
		{"exported", "lower"},
		{"INDENTED", "yes"},
	}
	if !reflect.DeepEqual(e.Vars, want) {
		t.Fatalf("vars\n got %q\nwant %q", e.Vars, want)
	}
	probs := []Problem{{11, BadLine}, {12, BadKey}, {13, ReservedKey}, {14, ReservedKey}, {15, BadQuote}}
	if !reflect.DeepEqual(e.Problems, probs) {
		t.Fatalf("problems %v", e.Problems)
	}
	if got := strings.Join(e.Keys(), " "); got != "BASE_URL TOKEN QUOTED PLAIN SPACED EMPTY DUP exported INDENTED" {
		t.Fatalf("keys %q", got)
	}
	if e.Map()["DUP"] != "second" {
		t.Fatal("map")
	}
}

func TestNames(t *testing.T) {
	for _, n := range []string{"glm", "z-ai", "open_router", "a1", strings.Repeat("a", 32)} {
		if !ValidName(n) {
			t.Errorf("%q should be valid", n)
		}
	}
	for _, n := range []string{"", "GLM", "-x", "_x", "a b", "a/b", "../x", ".apply-1", strings.Repeat("a", 33)} {
		if ValidName(n) {
			t.Errorf("%q should not be valid", n)
		}
	}
}

// TestSlug: what is typed in the New environment dialog becomes a valid
// name, or "".
func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"glm":                      "glm",
		"GLM Coding":               "glm-coding",
		"  Z.ai / GLM  ":           "z-ai-glm",
		"İş_proxy":                 "is_proxy",
		"Çalışma Ortamı":           "calisma-ortami",
		"Équipe":                   "equipe",
		"_x":                       "x",
		"a--b":                     "a-b",
		"日本":                       "",
		"":                         "",
		strings.Repeat("a", 40):    strings.Repeat("a", 32),
		strings.Repeat("abc-", 10): strings.TrimRight(strings.Repeat("abc-", 8), "-"),
		strings.Repeat("ab_", 11):  strings.Repeat("ab_", 10) + "ab",
	} {
		got := Slug(in)
		if got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
		if got != "" && !ValidName(got) {
			t.Errorf("Slug(%q) = %q is not a valid name", in, got)
		}
	}
}

// TestTemplateExamples: the template is all comments, and its examples,
// uncommented, set what they show (a trailing comment is not a value).
func TestTemplateExamples(t *testing.T) {
	defer i18n.SetLocale("en")
	example := regexp.MustCompile(`(?m)^# ([A-Z_]+=)`)
	for _, l := range []string{"en", "tr"} {
		i18n.SetLocale(l)
		text := Template("glm")
		if e := Parse("glm", text); len(e.Vars) != 0 || len(e.Problems) != 0 {
			t.Fatalf("%s: the template sets nothing: %+v", l, e)
		}
		e := Parse("glm", example.ReplaceAllString(text, "$1"))
		m := e.Map()
		if len(e.Problems) != 0 || m["HTTPS_PROXY"] != "http://proxy.example.com:8080" ||
			m["NO_PROXY"] != "localhost,127.0.0.1" || m["ANTHROPIC_BASE_URL"] != "https://openrouter.ai/api" ||
			strings.ContainsAny(m["GITHUB_TOKEN"], " #") || m["GITHUB_TOKEN"] == "" {
			t.Fatalf("%s: examples %+v", l, e)
		}
	}
}

// Files: made with the template (0600, in a 0700 folder), listed by name
// (apply files and other names left out), read, deleted.
func TestFiles(t *testing.T) {
	testutil.Isolate(t)
	i18n.SetLocale("en")
	if List() != nil {
		t.Fatal("no folder: no environments")
	}
	p, err := Create("glm")
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil || (testutil.ModesApply && fi.Mode().Perm() != 0o600) {
		t.Fatalf("file mode %v %v", fi, err)
	}
	if di, err := os.Stat(Dir()); err != nil || (testutil.ModesApply && di.Mode().Perm() != 0o700) {
		t.Fatalf("dir mode %v %v", di, err)
	}
	e, err := Read("glm")
	if err != nil || len(e.Vars) != 0 || len(e.Problems) != 0 {
		t.Fatalf("the template is all comments: %+v %v", e, err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "# ANTHROPIC_BASE_URL=") {
		t.Fatalf("template %q", b)
	}
	testutil.WriteFile(t, p, []byte("A=1\nB=2\n"))
	if _, err := Create("glm"); err != nil {
		t.Fatal(err)
	}
	if e, _ := Read("glm"); len(e.Vars) != 2 {
		t.Fatal("Create must keep an existing environment")
	}
	testutil.WriteFile(t, Path("alpha"), []byte("X=1\n"))
	testutil.WriteFile(t, filepath.Join(Dir(), ".apply-00"), []byte("x"))
	testutil.WriteFile(t, filepath.Join(Dir(), "Bad Name.env"), []byte("x"))
	testutil.WriteFile(t, filepath.Join(Dir(), "notes.txt"), []byte("x"))
	var names []string
	for _, e := range List() {
		names = append(names, e.Name)
	}
	if strings.Join(names, " ") != "alpha glm" {
		t.Fatalf("list %v", names)
	}
	// Names (D194): the same names from the files' names alone, a folder
	// named like one left out, sorted by name ("glm" before "glm-2").
	testutil.WriteFile(t, Path("glm-2"), []byte("Y=1\n"))
	if err := os.Mkdir(filepath.Join(Dir(), "folder.env"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(Names(), " "); got != "alpha glm glm-2" {
		t.Fatalf("names %q", got)
	}
	if err := Delete("glm-2"); err != nil {
		t.Fatal(err)
	}
	if !Exists("alpha") || Exists("nope") || Exists("../x") {
		t.Fatal("Exists")
	}
	if err := Delete("alpha"); err != nil || Exists("alpha") {
		t.Fatalf("delete %v", err)
	}
	if _, err := Create("Bad"); err != ErrName {
		t.Fatalf("bad name: %v", err)
	}
	if _, err := Read("../config"); err != ErrName {
		t.Fatalf("read bad name: %v", err)
	}
}

func TestScript(t *testing.T) {
	e := Parse("x", "A=1\nB=it's\n")
	got := Script(e, []string{"A", "OLD", "PATH", "bad key"}, ShellSh, "/h/.imux/env/.apply-1")
	want := "unset OLD\nexport A='1'\nexport B='it'\\''s'\nexport IMUX_ENV='x'\ncommand rm -f -- '/h/.imux/env/.apply-1'\n"
	if got != want {
		t.Fatalf("posix\n got %q\nwant %q", got, want)
	}
	got = Script(e, []string{"OLD"}, ShellFish, "/f")
	want = "set -e OLD\nset -gx A '1'\nset -gx B 'it\\'s'\nset -gx IMUX_ENV 'x'\ncommand rm -f -- '/f'\n"
	if got != want {
		t.Fatalf("fish\n got %q\nwant %q", got, want)
	}
	if got := Script(nil, []string{"A"}, ShellSh, "/f"); got != "unset A\nexport IMUX_ENV=''\ncommand rm -f -- '/f'\n" { // no environment now (D214)
		t.Fatalf("clear %q", got)
	}
}

// The apply file in a real POSIX shell: the values come back as they were,
// the variables left behind are unset, and the file deletes itself.
func TestScriptInShell(t *testing.T) {
	testutil.Isolate(t)
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	value := `it's "quoted" $HOME \n ` + "`x`; two\nlines"
	e := &Env{Vars: []Var{{"ENVTEST_A", value}, {"ENVTEST_B", "b"}}}
	p, err := WriteScript(e, []string{"ENVTEST_OLD"}, ShellSh)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(p); err != nil || (testutil.ModesApply && fi.Mode().Perm() != 0o600) {
		t.Fatalf("apply file %v %v", fi, err)
	}
	cmd := exec.Command(sh, "-c", `. "$1"; printf '%s|%s|%s' "$ENVTEST_A" "$ENVTEST_B" "${ENVTEST_OLD-unset}"`, "sh", p)
	cmd.Env = append(os.Environ(), "ENVTEST_OLD=old")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != value+"|b|unset" {
		t.Fatalf("got %q", out)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the apply file must delete itself")
	}
	if fish, err := exec.LookPath("fish"); err == nil {
		p, _ := WriteScript(e, nil, ShellFish)
		out, err := exec.Command(fish, "-c", `source $argv[1]; printf '%s|%s' "$ENVTEST_A" "$ENVTEST_B"`, p).Output()
		if err != nil || string(out) != value+"|b" {
			t.Fatalf("fish: %q %v", out, err)
		}
	}
}

func TestSweepScripts(t *testing.T) {
	testutil.Isolate(t)
	p, err := WriteScript(nil, nil, ShellSh)
	if err != nil {
		t.Fatal(err)
	}
	keep := Path("glm")
	testutil.WriteFile(t, keep, []byte("A=1\n"))
	SweepScripts(0)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("an old apply file goes")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("environments stay")
	}
}

func FuzzParse(f *testing.F) {
	f.Add("A=1\nexport B='x'\n# c\nC=\"q\\\"\"\n")
	f.Add("=\n'\n\"\nexport\nexport =1")
	f.Fuzz(func(t *testing.T, s string) {
		e := Parse("f", s)
		seen := map[string]bool{}
		for _, v := range e.Vars {
			if !keyRe.MatchString(v.Key) || Reserved(v.Key) || seen[v.Key] || strings.IndexByte(v.Value, 0) >= 0 {
				t.Fatalf("bad var %q", v)
			}
			seen[v.Key] = true
		}
	})
}

// The apply files for PowerShell and cmd.exe (§7.9, D84): values quoted for each, the old keys
// removed, the file deleting itself; only the file's path goes in the typed line.
func TestScriptWindowsShells(t *testing.T) {
	e := Parse("w", "A=\"it's 100% & <done> ^|\"\nB=x\"y\nOLD2=z\n")
	if e.Map()["A"] != "it's 100% & <done> ^|" {
		t.Fatalf("parsed %q", e.Map())
	}
	ps := Script(e, []string{"OLD", "B"}, ShellPowerShell, `C:\h\.apply-1.ps1`)
	for _, want := range []string{
		"Remove-Item Env:OLD -ErrorAction SilentlyContinue\n",
		"$env:A = '" + strings.ReplaceAll(e.Map()["A"], "'", "''") + "'\n",
		"$env:B = 'x\"y'\n",
		"$env:IMUX_ENV = 'w'\n", // the environment's name (D214)
		"Remove-Item -LiteralPath 'C:\\h\\.apply-1.ps1' -Force -ErrorAction SilentlyContinue\n",
	} {
		if !strings.Contains(ps, want) {
			t.Errorf("PowerShell script lacks %q:\n%s", want, ps)
		}
	}
	if strings.Contains(ps, "Env:B ") {
		t.Error("PowerShell removed a key it sets")
	}
	cmd := Script(e, []string{"OLD"}, ShellCmd, `C:\h\.apply-1.cmd`)
	for _, want := range []string{
		"@set \"OLD=\"\r\n",
		"@set \"A=" + strings.ReplaceAll(e.Map()["A"], "%", "%%") + "\"\r\n",
		"@set \"IMUX_ENV=w\"\r\n",
		"@(goto) 2>nul & del \"%~f0\"\r\n",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("cmd.exe script lacks %q:\n%s", want, cmd)
		}
	}
	for sh, line := range map[Shell]string{
		ShellPowerShell: " . ([scriptblock]::Create([IO.File]::ReadAllText('C:\\a b\\.apply-1.ps1')))",
		ShellCmd:        ` call "C:\a b\.apply-1.cmd"`,
	} {
		path := `C:\a b\.apply-1` + sh.ext()
		if got := sh.Line(path); got != line {
			t.Errorf("line %q, want %q", got, line)
		}
	}
	if ShellOf("cmd.exe") != ShellCmd || ShellOf("pwsh") != ShellPowerShell || ShellOf("PowerShell.exe") != ShellPowerShell || ShellOf("/bin/zsh") != ShellSh {
		t.Error("ShellOf")
	}
}
