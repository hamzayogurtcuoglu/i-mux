package commander

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/askbox"
	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// What i-mux itself asks the user, whatever the CLI's mode (D224): the
// model reads pages and screens that can try to fool it, and in its auto
// mode nobody reads each step first, so what cannot be undone waits for a
// box the model cannot answer. A message the user asked for is not asked in
// Auto (D226).

// AskWait is how long a question waits for the user.
const AskWait = askbox.Wait

// Question is what one box asks.
type Question = askbox.Question

// User is the person at i-mux's terminal, or at their phone (D229).
type User interface {
	// Ask shows q and waits for the choice: its place in Choices, or -1
	// for a no (No, the box closed, AskWait over).
	Ask(ctx context.Context, q Question) (int, error)
	// Away reports whether the last answer came from the user's phone (D229):
	// the window in front is then not the one they answered in.
	Away() bool
	// Mode is who approves the tool being called. It is asked once for each
	// acting call.
	Mode(ctx context.Context) Mode
	// GoAuto makes the calls after this one ModeAuto: the user's choice in
	// a ModeAsk box.
	GoAuto(ctx context.Context) error
}

// Mode is who approves an acting call.
type Mode int

const (
	// ModeUnknown: nothing told the mode. Nobody may have been asked, nor
	// chosen Auto: i-mux asks what it does in ModeAuto, and messages too.
	ModeUnknown Mode = iota
	// ModeAuto: the user chose not to be asked; i-mux asks only what it
	// always does.
	ModeAuto
	// ModeAsked: the CLI has asked the user (Claude Code's manual mode).
	ModeAsked
	// ModeAsk: the CLI does not ask; i-mux does, once for every call (D225).
	ModeAsk
)

// ErrNobody is a question nobody can see: no terminal shows i-mux, and no
// phone may answer.
var ErrNobody = errors.New("the user has no i-mux terminal open to be asked on, nor a paired phone locked with Face ID, a fingerprint or a PIN: nothing was done. Tell them this step needs their yes there")

var errNo = errors.New("the user said no to this step, or did not answer: nothing was done. Do not try it again; ask what they want instead")

// confirm asks the user to approve what, for the reason why.
func (s *Server) confirm(ctx context.Context, what, why string) error {
	_, err := s.ask(ctx, what, why, i18n.T("commander.ask_yes"))
	return err
}

// approveCall asks the user to approve a call the CLI did not ask about
// (ModeAsk); they may let the ones after it go on too.
func (s *Server) approveCall(ctx context.Context, what string) error {
	n, err := s.ask(ctx, what, "", i18n.T("commander.ask_yes"), i18n.T("commander.ask_auto"))
	if err != nil || n == 0 {
		return err
	}
	return s.User.GoAuto(ctx)
}

// ask shows what and why with the ways to say yes; the one chosen, or an
// error for a no.
func (s *Server) ask(ctx context.Context, what, why string, yes ...string) (int, error) {
	q := Question{Title: "🎙️ " + i18n.T("commander.ask_title"), Text: wrap(what, 64, 8), No: i18n.T("commander.ask_no"), Choices: yes}
	q.Text = append(q.Text, wrap(why, 64, 2)...)
	n, err := s.User.Ask(ctx, q)
	switch {
	case err != nil:
		return 0, err
	case ctx.Err() != nil:
		return 0, ctx.Err()
	case n < 0 || n >= len(yes):
		return 0, errNo
	}
	return n, nil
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

// Words of steps that buy, delete, install, sign in or allow, in English
// and Turkish, folded (fold): a word that starts with one of finalStarts, is
// one of finalWords, or one of finalPhrases in the text; those of a step
// that sends a message are apart (D226). fieldPhrases name a text field.
var (
	messageStarts = []string{"send", "reply", "tweet", "gonder", "yanitla", "cevapla"}
	messageWords  = []string{"post", "posting", "forward", "ilet"}
	fieldPhrases  = []string{"mesaj giris", "metin giris", "yazi giris", "giris alani", "giris kutusu"}

	finalStarts = []string{
		"submit", "publish", "shar", "upload", "invit", "purchas", "payment", "paying", "checkout", "donat", "transfer", "withdraw",
		"delet", "remov", "eras", "discard", "trash", "wipe", "uninstall", "install", "deploy", "merg", "signin", "signup", "login", "authori", "allow", "grant",
		"permi", "accept", "agree", "approv", "confirm", "subscrib", "unsubscrib", "reserv",
		"paylas", "yayinla", "yukle", "davet", "satin", "siparis", "odeme", "odeyin", "bagis", "havale",
		"sil", "kaldir", "bosalt", "sifirla", "kurulum", "giris", "oturum", "kaydol", "yetki", "izin", "izn", "kabul", "onay", "abone", "rezerv",
	}
	finalWords   = []string{"buy", "buying", "order", "pay", "money", "para", "book", "reset", "ode", "kur", "cop", "cope"}
	finalPhrases = []string{"sign in", "sign up", "log in", "check out", "place order", "kayit ol", "uye ol", "satin al"}
)

// Final reports whether a step's words say it cannot be undone.
func Final(what string) bool {
	line := foldWords(what)
	for _, p := range fieldPhrases {
		line = strings.ReplaceAll(line, " "+p, " ")
	}
	return says(line, finalStarts, finalWords) ||
		slices.ContainsFunc(finalPhrases, func(p string) bool { return strings.Contains(line, " "+p+" ") })
}

// Message reports whether a step's words say it sends a message.
func Message(what string) bool { return says(foldWords(what), messageStarts, messageWords) }

// foldWords is s's words, folded, each between blanks.
func foldWords(s string) string {
	words := strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return " " + strings.Join(words, " ") + " "
}

// says reports whether a word of line starts with one of starts or is one
// of whole.
func says(line string, starts, whole []string) bool {
	return slices.ContainsFunc(strings.Fields(line), func(w string) bool {
		return slices.Contains(whole, w) || slices.ContainsFunc(starts, func(p string) bool { return strings.HasPrefix(w, p) })
	})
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
		"terminal", "iterm", "warp", "kitty", "alacritty", "wezterm", "ghostty", "konsole", "xterm", "tilix", "terminator", "tabby", "conhost", "openconsole", "powershell", "mintty", "conemu", "cmder", "putty", "mobaxterm", "ptyxis", "guake", "yakuake", "terminology", "rxvt", "retro-term", "termius", "securecrt", "gnome.console", "blackbox",
		"visual studio", "devenv", "studio64", "vscod", "cursor", "windsurf", "sublime", "intellij", "idea", "pycharm", "goland", "webstorm", "phpstorm", "rubymine", "clion", "rider", "datagrip", "android studio", "xcode",
		"emacs", "neovide", "gvim", "macvim", "jupyter", "jetbrains", "notepad++", "script editor", "automator", "betik duzenleyici",
		"system settings", "system preferences", "systemsettings", "systemproperties", "sistem ayarlari", "sistem tercihleri", "control-center", "control panel", "denetim masasi", "rundll32", "gnome.settings", "gnome-control", "xfce4-settings", "cinnamon-settings", "dconf-editor",
		"registry editor", "regedit", "kayit defteri", "task manager", "taskmgr", "gorev yoneticisi", "activity monitor", "etkinlik monitoru", "disk utility", "disk izlencesi", "system monitor", "system-monitor", "systemmonitor", "taskmanager", "ksysguard", "gparted", "synaptic", "mmc",
		// The systems' own questions for a password or a permission.
		"securityagent", "coreautha", "usernotificationcenter", "universalaccessauthwarn", "consent", "credentialuibroker", "polkit", "gcr-prompter", "pinentry", "kdesu", "gksu",
		// Another computer's screen, or Linux's windows under WSL: what runs in them is not told (D243).
		"msrdc", "mstsc", "vmconnect", "wslsettings",
	}
	commandNames = []string{"code", "code - oss", "codium", "cmd", "pwsh", "zed", "hyper", "st", "foot", "rio", "vim", "nvim", "settings", "ayarlar", "shortcuts", "kestirmeler", "control", "wt", "nova", "kate", "geany", "kgx"}
)

// launchers are the programs in which a text typed can start another one:
// a search of the system's, File Explorer's address bar.
var launchers = []string{"explorer", "searchhost", "searchapp", "searchui", "startmenuexperiencehost", "spotlight", "raycast", "alfred", "krunner", "plasmashell", "gnome-shell", "rofi", "ulauncher", "albert", "xfce4-appfinder", "xfrun4", "gmrun", "dmenu", "kupfer", "synapse"}

// starts reports whether w is a launcher's.
func starts(w desktop.Window) bool {
	return slices.Contains(launchers, nameKey(w.App)) || slices.Contains(launchers, nameKey(w.Prog))
}

// nameKey is a program's name to compare: without case, marks and ".exe".
func nameKey(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) { // WhatsApp's name starts with one
			return -1
		}
		return r
	}, s)
	return strings.TrimSuffix(strings.TrimSpace(fold(s)), ".exe")
}

// Commands reports whether window w runs commands or changes the system.
func Commands(w desktop.Window) bool {
	is := func(name string) bool {
		n := strings.TrimSuffix(strings.TrimSpace(fold(name)), ".exe")
		return slices.Contains(commandNames, n) || slices.ContainsFunc(commandApps, func(p string) bool { return strings.Contains(n, p) })
	}
	// Windows runs its store apps, Settings too, in one host program.
	return is(w.App) || is(w.Prog) || (w.App == "" || strings.Contains(fold(w.App), "applicationframehost")) && is(w.Title)
}
