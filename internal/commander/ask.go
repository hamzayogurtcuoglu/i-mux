package commander

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// What i-mux itself asks the user, whatever the CLI's mode (D224): the
// model reads pages and screens that can try to fool it, and in its auto
// mode nobody reads each step first, so what cannot be undone waits for a
// box the model cannot answer.

// AskWait is how long a question waits for the user.
const AskWait = 10 * time.Minute

// Question is what one box asks: Text says what it is about, a line each;
// the first choice, where it starts, is always No, then Choices.
type Question struct {
	Title   string
	Text    []string
	No      string
	Choices []string
}

// User is the person at i-mux's terminal.
type User interface {
	// Ask shows q and waits for the choice: its place in Choices, or -1
	// for a no (No, the box closed, AskWait over).
	Ask(ctx context.Context, q Question) (int, error)
	// Auto reports whether the CLI ran the tool being called without
	// asking the user; a mode that is not known is one. It is asked once
	// for each acting call.
	Auto(ctx context.Context) bool
}

// ErrNobody is a question nobody can see: no terminal shows i-mux.
var ErrNobody = errors.New("the user has no i-mux terminal open to be asked on: nothing was done. Tell them this step needs their yes there")

var errNo = errors.New("the user said no to this step, or did not answer: nothing was done. Do not try it again; ask what they want instead")

// confirm asks the user to approve what, for the reason why.
func (s *Server) confirm(ctx context.Context, what, why string) error {
	q := Question{Title: "🎙️ " + i18n.T("commander.ask_title"), Text: wrap(what, 64, 8), No: i18n.T("commander.ask_no"), Choices: []string{i18n.T("commander.ask_yes")}}
	q.Text = append(q.Text, wrap(why, 64, 2)...)
	n, err := s.User.Ask(ctx, q)
	switch {
	case err != nil:
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	case n != 0:
		return errNo
	}
	return nil
}

// wrap breaks s into lines of at most w columns, at most n of them (the
// last ends with … when cut).
func wrap(s string, w, n int) []string {
	var out []string
	for _, para := range strings.Split(clean(s, true), "\n") {
		line := []rune(strings.TrimSpace(para))
		for sidebar.DisplayWidth(string(line)) > w {
			at := 0 // the characters that fit
			for used := 0; at < len(line); at++ {
				if used += sidebar.DisplayWidth(string(line[at])); used > w {
					break
				}
			}
			for i, most := at, at; i > most/2; i-- {
				if line[i] == ' ' {
					at = i
					break
				}
			}
			out = append(out, strings.TrimSpace(string(line[:at])))
			line = []rune(strings.TrimSpace(string(line[at:])))
		}
		if len(line) > 0 {
			out = append(out, string(line))
		}
	}
	if len(out) > n {
		out = out[:n]
		out[n-1] += " …"
	}
	return out
}

// Words of steps that send, buy, delete, install, sign in or allow, in
// English and Turkish, folded (fold): a word that starts with one of
// finalStarts, is one of finalWords, or one of finalPhrases in the text.
var (
	finalStarts = []string{
		"send", "submit", "publish", "shar", "reply", "tweet", "upload", "invit", "purchas", "payment", "paying", "checkout", "donat", "transfer", "withdraw",
		"delet", "remov", "eras", "discard", "trash", "wipe", "uninstall", "install", "deploy", "merg", "signin", "signup", "login", "authori", "allow", "grant",
		"permi", "accept", "agree", "approv", "confirm", "subscrib", "unsubscrib", "reserv",
		"gonder", "paylas", "yayinla", "yanitla", "cevapla", "yukle", "davet", "satin", "siparis", "odeme", "odeyin", "bagis", "havale",
		"sil", "kaldir", "bosalt", "sifirla", "kurulum", "giris", "oturum", "kaydol", "yetki", "izin", "izn", "kabul", "onay", "abone", "rezerv",
	}
	finalWords   = []string{"post", "posting", "buy", "buying", "order", "pay", "book", "reset", "forward", "ode", "ilet", "kur", "cop", "cope"}
	finalPhrases = []string{"sign in", "sign up", "log in", "check out", "place order", "kayit ol", "uye ol", "satin al"}
)

// Final reports whether a step's words say it cannot be undone.
func Final(what string) bool {
	words := strings.FieldsFunc(fold(what), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		if slices.Contains(finalWords, w) || slices.ContainsFunc(finalStarts, func(p string) bool { return strings.HasPrefix(w, p) }) {
			return true
		}
	}
	line := " " + strings.Join(words, " ") + " "
	return slices.ContainsFunc(finalPhrases, func(p string) bool { return strings.Contains(line, " "+p+" ") })
}

// fold is s in small letters without Turkish's own (ı, ş, ğ, ü, ö, ç),
// however it was typed.
func fold(s string) string {
	s = strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ş", "s", "ş", "s", "Ğ", "g", "ğ", "g", "Ü", "u", "ü", "u", "Ö", "o", "ö", "o", "Ç", "c", "ç", "c").Replace(s)
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) { // a letter and its mark apart (macOS)
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// Programs whose windows run commands or change the system: every step in
// them is asked. In commandApps a part of the program's name, in
// commandNames the whole of it.
var (
	commandApps = []string{
		"terminal", "iterm", "warp", "kitty", "alacritty", "wezterm", "ghostty", "konsole", "xterm", "tilix", "terminator", "tabby", "conhost", "powershell", "putty", "mobaxterm",
		"visual studio", "vscod", "cursor", "windsurf", "sublime", "intellij", "idea", "pycharm", "goland", "webstorm", "phpstorm", "rubymine", "clion", "rider", "datagrip", "android studio", "xcode",
		"emacs", "neovide", "gvim", "macvim", "jupyter", "notepad++", "script editor", "automator", "betik duzenleyici",
		"system settings", "system preferences", "systemsettings", "sistem ayarlari", "sistem tercihleri", "control-center", "control panel", "denetim masasi",
		"registry editor", "regedit", "kayit defteri", "task manager", "taskmgr", "gorev yoneticisi", "activity monitor", "etkinlik monitoru", "disk utility", "disk izlencesi", "system monitor", "gparted", "mmc",
	}
	commandNames = []string{"code", "code - oss", "codium", "cmd", "pwsh", "zed", "hyper", "st", "foot", "rio", "vim", "nvim", "settings", "ayarlar", "shortcuts", "kestirmeler", "control", "wt", "nova", "kate", "geany"}
)

// Commands reports whether window w runs commands or changes the system.
func Commands(w desktop.Window) bool {
	is := func(name string) bool {
		n := strings.TrimSuffix(strings.TrimSpace(fold(name)), ".exe")
		return slices.Contains(commandNames, n) || slices.ContainsFunc(commandApps, func(p string) bool { return strings.Contains(n, p) })
	}
	// Windows runs its store apps, Settings too, in one host program.
	return is(w.App) || (w.App == "" || strings.Contains(fold(w.App), "applicationframehost")) && is(w.Title)
}
