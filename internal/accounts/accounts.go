// Package accounts is Claude's accounts (D217): Main, Claude without an
// environment, and every environment that gives Claude another login or
// provider. An account is an environment (D84), so applying one to a pane
// is what switches an agent's account; this package lists them, names them,
// makes a new login's folder and says how much of each is used.
package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
)

// ConfigVar is Claude Code's configuration folder: its settings,
// conversations, plugins and login.
const ConfigVar = "CLAUDE_CONFIG_DIR"

// ClaudeKeys are the variables that make an environment a Claude account:
// another login, or another provider or key. Only the keys are read.
var ClaudeKeys = []string{ConfigVar, "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"}

// Shared is what a new login's folder links from Main's: the conversations
// (so --resume finds one under either account), the settings, memory,
// agents, commands, skills, output styles and plugins. Never the login.
var Shared = []string{"projects", "settings.json", "CLAUDE.md", "agents", "commands", "skills", "output-styles", "plugins"}

// MaxLabel is the longest account name, in characters.
const MaxLabel = 32

// Account is one of Claude's accounts.
type Account struct {
	Env   string // the environment; "" for Main
	Label string // its name in i-mux
}

// Key is the account's key in limits, readings and names (D214).
func (a Account) Key() string { return state.LimitKey(string(session.Claude), a.Env) }

// Dir is where i-mux keeps the folders of the logins it made.
func Dir() string { return filepath.Join(paths.Home(), "accounts", "claude") }

// File holds the accounts' names.
func File() string { return filepath.Join(paths.Home(), "accounts.json") }

// IsClaude reports whether environment e is a Claude account.
func IsClaude(e *envfile.Env) bool {
	for _, k := range e.Keys() {
		if slices.Contains(ClaudeKeys, k) {
			return true
		}
	}
	return false
}

// Claude is Claude's accounts: Main first, then the environments that are
// Claude accounts, by name.
func Claude() []Account {
	labels := Labels()
	out := []Account{{Label: label(labels, "")}}
	for _, e := range envfile.List() {
		if IsClaude(e) {
			out = append(out, Account{Env: e.Name, Label: label(labels, e.Name)})
		}
	}
	return out
}

// Label is the name of the account of environment env.
func Label(env string) string { return label(Labels(), env) }

func label(labels map[string]string, env string) string {
	if l := labels[state.LimitKey(string(session.Claude), env)]; l != "" {
		return l
	}
	if env == "" {
		return i18n.T("account.main")
	}
	return strings.ToUpper(env[:1]) + env[1:]
}

// Labels are the names the user gave, by account key.
func Labels() map[string]string {
	var f struct {
		Labels map[string]string `json:"labels"`
	}
	if b, err := os.ReadFile(File()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if f.Labels == nil {
		f.Labels = map[string]string{}
	}
	return f.Labels
}

// ErrLabel is a name that cannot be an account's.
var ErrLabel = errors.New("an account's name is 1 to 32 printable characters")

// CleanLabel is label as an account's name: trimmed, printable, at most
// MaxLabel characters; ok is false when nothing is left.
func CleanLabel(label string) (string, bool) {
	label = strings.TrimSpace(label)
	if label == "" || strings.ContainsFunc(label, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", false
	}
	if r := []rune(label); len(r) > MaxLabel {
		label = strings.TrimSpace(string(r[:MaxLabel]))
	}
	return label, true
}

// SetLabel names the account of environment env; "" gives back its
// default name.
func SetLabel(env, label string) error {
	labels := Labels()
	key := state.LimitKey(string(session.Claude), env)
	if label == "" {
		delete(labels, key)
	} else {
		l, ok := CleanLabel(label)
		if !ok {
			return ErrLabel
		}
		labels[key] = l
	}
	b, err := json.MarshalIndent(struct {
		Labels map[string]string `json:"labels"`
	}{labels}, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFile(File(), append(b, '\n'))
}

// MainHome is Main's Claude folder: CLAUDE_CONFIG_DIR, unless it is one of
// i-mux's account folders (imux run from an account's pane), else
// ~/.claude.
func MainHome() string {
	if v := os.Getenv(ConfigVar); v != "" && !inside(Dir(), v) {
		return v
	}
	return filepath.Join(paths.UserHome(), ".claude")
}

func inside(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ErrExists is a name an environment already has.
var ErrExists = errors.New("an environment with this name exists")

// Add makes a new login's account name: its folder (0700) with links to
// what it shares with Main's folder (only what exists; the conversations'
// folder is made in Main's when missing), and the environment that points
// Claude at it. It returns the folder. Claude asks for the login itself on
// its first start there.
func Add(name string) (string, error) {
	if !envfile.ValidName(name) {
		return "", envfile.ErrName
	}
	if err := paths.EnsureDir(envfile.Dir()); err != nil {
		return "", err
	}
	// The name is taken first, so two adds never share it.
	f, err := os.OpenFile(envfile.Path(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, paths.FileMode)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", ErrExists
		}
		return "", err
	}
	_ = f.Close()
	dir := filepath.Join(Dir(), name)
	fail := func(err error) (string, error) {
		_ = os.Remove(envfile.Path(name))
		return "", err
	}
	if err := paths.EnsureDir(dir); err != nil {
		return fail(err)
	}
	main := MainHome()
	if err := os.MkdirAll(filepath.Join(main, "projects"), 0o700); err != nil {
		return fail(err)
	}
	for _, item := range Shared {
		src, dst := filepath.Join(main, item), filepath.Join(dir, item)
		st, err := os.Stat(src)
		if err != nil {
			continue
		}
		if _, err := os.Lstat(dst); err == nil {
			continue // linked already (an account added again after its environment was deleted)
		}
		if st.IsDir() {
			err = sysx.LinkDir(src, dst)
		} else {
			err = sysx.LinkFile(src, dst)
		}
		if err != nil && item == "projects" {
			return fail(fmt.Errorf("link %s: %w", item, err)) // without it no conversation moves
		}
	}
	text := "# " + i18n.T("account.env_comment") + "\n" + ConfigVar + "=" + quote(dir) + "\n"
	if err := paths.WriteFile(envfile.Path(name), []byte(text)); err != nil {
		return fail(err)
	}
	return dir, nil
}

// quote is a value in an environment file's double quotes.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// Use is how much of an account is used: the highest plan or spend window
// that still holds (D214).
type Use struct {
	Percent  float64
	ResetsAt time.Time
	Known    bool
}

// UseOf is the use of the account of environment env at now.
func UseOf(env string, now time.Time) Use {
	s := usage.Load(paths.ClaudeUsageOf(env))
	var u Use
	if s == nil {
		return u
	}
	consider := func(w *usage.Window) {
		if w == nil || (!w.ResetsAt.IsZero() && !w.ResetsAt.After(now)) {
			return
		}
		if !u.Known || w.UsedPercent > u.Percent {
			u = Use{Percent: w.UsedPercent, ResetsAt: w.ResetsAt, Known: true}
		}
	}
	consider(s.FiveHour)
	consider(s.Weekly)
	if s.Spend != nil {
		consider(&s.Spend.Window)
	}
	return u
}
