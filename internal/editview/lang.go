package editview

import (
	"path/filepath"
	"strings"
)

// Lang is what the editor knows of a file's language: its name for the
// status bar, how Enter indents in it, and whether it is indented with
// tabs when the file does not say.
type Lang struct {
	ID          string // "go", "python" … ("" for plain text)
	Name        string // "Go", "Python" … as VS Code names them
	IndentAfter string // characters that, last on a line, indent the next one
	Tabs        bool   // tabs by default (Go, Makefile)
	Comment     string // a line comment's start
}

// plainText is a file of no language known.
var plainText = Lang{Name: "Plain Text"}

// code is the IndentAfter of most languages.
const code = "{(["

var langs = []struct {
	lang  Lang
	exts  []string // extensions, with the dot
	names []string // whole names
}{
	{Lang{ID: "go", Name: "Go", IndentAfter: code + ":", Tabs: true, Comment: "//"}, []string{".go"}, nil},
	{Lang{ID: "gomod", Name: "Go Module File", IndentAfter: "(", Tabs: true, Comment: "//"}, nil, []string{"go.mod", "go.sum", "go.work"}},
	{Lang{ID: "python", Name: "Python", IndentAfter: code + ":", Comment: "#"}, []string{".py", ".pyw", ".pyi"}, nil},
	{Lang{ID: "javascript", Name: "JavaScript", IndentAfter: code, Comment: "//"}, []string{".js", ".mjs", ".cjs"}, nil},
	{Lang{ID: "javascriptreact", Name: "JavaScript JSX", IndentAfter: code, Comment: "//"}, []string{".jsx"}, nil},
	{Lang{ID: "typescript", Name: "TypeScript", IndentAfter: code, Comment: "//"}, []string{".ts", ".mts", ".cts"}, nil},
	{Lang{ID: "typescriptreact", Name: "TypeScript JSX", IndentAfter: code, Comment: "//"}, []string{".tsx"}, nil},
	{Lang{ID: "json", Name: "JSON", IndentAfter: code}, []string{".json", ".jsonl", ".webmanifest"}, []string{".babelrc", ".eslintrc"}},
	{Lang{ID: "jsonc", Name: "JSON with Comments", IndentAfter: code, Comment: "//"}, []string{".jsonc"}, []string{"tsconfig.json", "jsconfig.json", "devcontainer.json", "settings.json", "launch.json", "tasks.json", "keybindings.json", "extensions.json"}},
	{Lang{ID: "yaml", Name: "YAML", IndentAfter: code + ":", Comment: "#"}, []string{".yaml", ".yml"}, nil},
	{Lang{ID: "toml", Name: "TOML", IndentAfter: code, Comment: "#"}, []string{".toml"}, []string{"Cargo.lock", "poetry.lock"}},
	{Lang{ID: "markdown", Name: "Markdown"}, []string{".md", ".markdown", ".mdx"}, nil},
	{Lang{ID: "shellscript", Name: "Shell Script", IndentAfter: code, Comment: "#"}, []string{".sh", ".bash", ".zsh", ".ksh", ".fish"}, []string{".bashrc", ".zshrc", ".profile", ".bash_profile", ".zprofile", ".envrc"}},
	{Lang{ID: "powershell", Name: "PowerShell", IndentAfter: code, Comment: "#"}, []string{".ps1", ".psm1", ".psd1"}, nil},
	{Lang{ID: "bat", Name: "Batch", Comment: "REM"}, []string{".bat", ".cmd"}, nil},
	{Lang{ID: "rust", Name: "Rust", IndentAfter: code, Comment: "//"}, []string{".rs"}, nil},
	{Lang{ID: "c", Name: "C", IndentAfter: code, Comment: "//"}, []string{".c", ".h"}, nil},
	{Lang{ID: "cpp", Name: "C++", IndentAfter: code, Comment: "//"}, []string{".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx", ".ino"}, nil},
	{Lang{ID: "csharp", Name: "C#", IndentAfter: code, Comment: "//"}, []string{".cs", ".csx"}, nil},
	{Lang{ID: "java", Name: "Java", IndentAfter: code, Comment: "//"}, []string{".java"}, nil},
	{Lang{ID: "kotlin", Name: "Kotlin", IndentAfter: code, Comment: "//"}, []string{".kt", ".kts"}, nil},
	{Lang{ID: "swift", Name: "Swift", IndentAfter: code, Comment: "//"}, []string{".swift"}, nil},
	{Lang{ID: "scala", Name: "Scala", IndentAfter: code, Comment: "//"}, []string{".scala", ".sc"}, nil},
	{Lang{ID: "dart", Name: "Dart", IndentAfter: code, Comment: "//"}, []string{".dart"}, nil},
	{Lang{ID: "php", Name: "PHP", IndentAfter: code, Comment: "//"}, []string{".php"}, nil},
	{Lang{ID: "ruby", Name: "Ruby", IndentAfter: code, Comment: "#"}, []string{".rb", ".rake", ".gemspec"}, []string{"Gemfile", "Rakefile", "Vagrantfile"}},
	{Lang{ID: "lua", Name: "Lua", IndentAfter: code, Comment: "--"}, []string{".lua"}, nil},
	{Lang{ID: "perl", Name: "Perl", IndentAfter: code, Comment: "#"}, []string{".pl", ".pm"}, nil},
	{Lang{ID: "r", Name: "R", IndentAfter: code, Comment: "#"}, []string{".r"}, nil},
	{Lang{ID: "sql", Name: "SQL", IndentAfter: "(", Comment: "--"}, []string{".sql"}, nil},
	{Lang{ID: "html", Name: "HTML", Comment: ""}, []string{".html", ".htm", ".xhtml", ".vue", ".svelte"}, nil},
	{Lang{ID: "xml", Name: "XML"}, []string{".xml", ".svg", ".xsd", ".xsl", ".plist", ".csproj", ".props", ".targets", ".xaml"}, nil},
	{Lang{ID: "css", Name: "CSS", IndentAfter: code}, []string{".css"}, nil},
	{Lang{ID: "scss", Name: "SCSS", IndentAfter: code, Comment: "//"}, []string{".scss", ".sass", ".less"}, nil},
	{Lang{ID: "makefile", Name: "Makefile", IndentAfter: ":", Tabs: true, Comment: "#"}, []string{".mk", ".mak"}, []string{"Makefile", "makefile", "GNUmakefile"}},
	{Lang{ID: "dockerfile", Name: "Dockerfile", Comment: "#"}, []string{".dockerfile"}, []string{"Dockerfile", "Containerfile"}},
	{Lang{ID: "ini", Name: "Ini", Comment: ";"}, []string{".ini", ".cfg", ".conf", ".properties", ".editorconfig"}, []string{".gitconfig", ".npmrc"}},
	{Lang{ID: "dotenv", Name: "Environment Variables", Comment: "#"}, []string{".env"}, []string{".env"}},
	{Lang{ID: "diff", Name: "Diff"}, []string{".diff", ".patch"}, nil},
	{Lang{ID: "ignore", Name: "Ignore", Comment: "#"}, nil, []string{".gitignore", ".dockerignore", ".npmignore", ".prettierignore", ".gitattributes"}},
	{Lang{ID: "proto", Name: "Protocol Buffers", IndentAfter: code, Comment: "//"}, []string{".proto"}, nil},
	{Lang{ID: "terraform", Name: "Terraform", IndentAfter: code, Comment: "#"}, []string{".tf", ".tfvars", ".hcl"}, nil},
	{Lang{ID: "plaintext", Name: "Plain Text"}, []string{".txt", ".log", ".text"}, nil},
}

// langOf is the language of the file at path, from its name.
func langOf(path string) Lang {
	base := filepath.Base(path)
	for _, l := range langs {
		for _, n := range l.names {
			if base == n {
				return l.lang
			}
		}
	}
	low := strings.ToLower(base)
	if strings.HasPrefix(low, ".env.") || strings.HasSuffix(low, ".env") {
		return langByID("dotenv")
	}
	if strings.HasPrefix(low, "dockerfile") {
		return langByID("dockerfile")
	}
	ext := strings.ToLower(filepath.Ext(base))
	for _, l := range langs {
		for _, e := range l.exts {
			if ext == e {
				return l.lang
			}
		}
	}
	return plainText
}

// quotes are the quotes typing closes in a language (T131.3): none in
// prose, `"` and `'` in most code, the backquote too where it quotes.
func (l Lang) quotes() string {
	switch l.ID {
	case "", "plaintext", "markdown", "diff", "ignore":
		return ""
	case "rust", "json", "jsonc", "bat":
		return `"`
	case "go", "javascript", "javascriptreact", "typescript", "typescriptreact", "shellscript", "makefile":
		return "\"'`"
	}
	return `"'`
}

// block is the block comment of a language without line comments, for
// Toggle Line Comment.
func (l Lang) block() [2]string {
	switch l.ID {
	case "css":
		return [2]string{"/*", "*/"}
	case "html", "xml", "markdown":
		return [2]string{"<!--", "-->"}
	}
	return [2]string{}
}

// langByID is the language id names.
func langByID(id string) Lang {
	for _, l := range langs {
		if l.lang.ID == id {
			return l.lang
		}
	}
	return plainText
}
