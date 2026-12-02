package syntax

import (
	"reflect"
	"testing"
)

var kindNames = map[Kind]string{
	Comment: "cmt", String: "str", Escape: "esc", Number: "num", Keyword: "kw", Storage: "st", Type: "type",
	Constant: "const", Function: "fn", Builtin: "bi", Tag: "tag", Attr: "attr", Heading: "head", Meta: "meta",
	Added: "add", Removed: "del", Code: "code", Link: "link",
}

// runs colors lines one after the other and lists each line's pieces that
// are not plain, as "kind:text".
func runs(id string, lines ...string) [][]string {
	l := For(id)
	var st State
	var all [][]string
	for _, line := range lines {
		r := []rune(line)
		out := make([]Kind, len(r))
		st = l.Line(r, st, out)
		var res []string
		for i := 0; i < len(r); {
			j := i
			for j < len(r) && out[j] == out[i] {
				j++
			}
			if out[i] != Plain {
				res = append(res, kindNames[out[i]]+":"+string(r[i:j]))
			}
			i = j
		}
		all = append(all, res)
	}
	return all
}

func TestLanguages(t *testing.T) {
	for _, c := range []struct {
		id    string
		lines []string
		want  [][]string
	}{
		{"go", []string{"func main() { x := \"a\\n\" // c", "n := 0x1F + 1.5e-3"}, [][]string{
			{"st:func", "fn:main", "str:\"a", "esc:\\n", "str:\"", "cmt:// c"},
			{"num:0x1F", "num:1.5e-3"},
		}},
		{"go", []string{"s := `raw", "still` + len(x) /* a", "b */ nil"}, [][]string{
			{"str:`raw"}, {"str:still`", "bi:len", "cmt:/* a"}, {"cmt:b */", "const:nil"},
		}},
		{"python", []string{"@app.route(\"/\")", "def f(self): return None  # x", `s = """doc`, `end""" + 'q'`}, [][]string{
			{"meta:@app", "fn:route", "str:\"/\""},
			{"st:def", "fn:f", "const:self", "kw:return", "const:None", "cmt:# x"},
			{`str:"""doc`},
			{`str:end"""`, "str:'q'"},
		}},
		{"typescript", []string{"const d = await fetch(`a${b}`) as Date"}, [][]string{
			{"st:const", "kw:await", "fn:fetch", "str:`a${b}`", "st:as", "type:Date"},
		}},
		{"rust", []string{"fn f<'a>(x: &'a str) -> Option<u8> { println!(\"{}\", 'c') }"}, [][]string{
			{"st:fn", "type:str", "type:Option", "type:u8", "bi:println!", "str:\"{}\"", "str:'c'"},
		}},
		{"c", []string{"#include <stdio.h>", "int main(void) { return 0; }"}, [][]string{
			{"meta:#include <stdio.h>"}, {"type:int", "fn:main", "type:void", "kw:return", "num:0"},
		}},
		{"sql", []string{"SELECT name FROM users WHERE id = 1 -- x"}, [][]string{
			{"kw:SELECT", "kw:FROM", "kw:WHERE", "num:1", "cmt:-- x"},
		}},
		{"shellscript", []string{`echo "$HOME" a#b ${X} # hi`}, [][]string{
			{"bi:echo", `str:"$HOME"`, "const:${X}", "cmt:# hi"},
		}},
		{"json", []string{`{"key": "v", "n": 12, "ok": true}`}, [][]string{
			{`attr:"key"`, `str:"v"`, `attr:"n"`, "num:12", `attr:"ok"`, "const:true"},
		}},
		{"yaml", []string{`- name: "x" # c`, "  enabled: true", "---"}, [][]string{
			{"kw:-", "attr:name", `str:"x"`, "cmt:# c"}, {"attr:enabled", "const:true"}, {"meta:---"},
		}},
		{"toml", []string{"[tool.x]", `key = "v" # c`, `doc = """a`, `b"""`}, [][]string{
			{"head:[tool.x]"}, {"attr:key", `str:"v"`, "cmt:# c"}, {"attr:doc", `str:"""a`}, {`str:b"""`},
		}},
		{"markdown", []string{"# Title", "- see `code` and [the docs](http://x)", "```go", "x := 1", "```"}, [][]string{
			{"head:# Title"},
			{"kw:-", "code:`code`", "link:the docs", "str:http://x"},
			{"code:```go"},
			{"code:x := 1"},
			{"code:```"},
		}},
		{"html", []string{`<div class="a">x &amp; y</div> <!-- c`, "d -->"}, [][]string{
			{"tag:<div", "attr:class", `str:"a"`, "tag:>", "const:&amp;", "tag:</div>", "cmt:<!-- c"}, {"cmt:d -->"},
		}},
		{"diff", []string{"@@ -1 +1 @@", "-old", "+new"}, [][]string{{"meta:@@ -1 +1 @@"}, {"del:-old"}, {"add:+new"}}},
		{"makefile", []string{"build: deps", "\tgo build $(FLAGS)"}, [][]string{{"fn:build"}, {"const:$(FLAGS)"}}},
		{"css", []string{".a:hover {", "  color: #fff;"}, [][]string{{"tag:.a:hover"}, {"attr:color", "num:#fff"}}},
		{"dockerfile", []string{"FROM golang AS build", "RUN echo $X # not a comment"}, [][]string{
			{"kw:FROM"}, {"kw:RUN", "const:$X", "cmt:# not a comment"},
		}},
		{"bat", []string{"REM hi", ":loop", "echo %PATH%"}, [][]string{{"cmt:REM hi"}, {"fn::loop"}, {"st:echo", "const:%PATH%"}}},
	} {
		if got := runs(c.id, c.lines...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q:\n got %q\nwant %q", c.id, c.lines, got, c.want)
		}
	}
}

func TestEveryLanguageColors(t *testing.T) {
	for id, l := range langs {
		if l == nil {
			t.Errorf("%s has no colorer", id)
			continue
		}
		// Nothing panics on odd lines, and every rune gets a kind.
		for _, line := range []string{"", "\"", "'", "/*", "<", "`", "#", "$", "${", "@", "1.", "0x", "\\", "<!--"} {
			r := []rune(line)
			out := make([]Kind, len(r))
			for st := State(0); st < 70; st += 7 {
				l.Line(r, st, out)
			}
		}
	}
	if For("plaintext") != nil || For("") != nil {
		t.Error("plain text is colored")
	}
}
