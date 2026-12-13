package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/handoff/clean"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/notify"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

// What plugins call besides i-mux's other commands (D190): a notification,
// a choice, a file in the editor.
func init() {
	register(&command{Name: "notify", Args: "<text> [--title T]", Summary: "cmd.notify", Run: runNotify})
	register(&command{Name: "choose", Args: "[--title T] [--pane P] [--client C] < lines", Summary: "cmd.choose", Run: runChoose})
	register(&command{Name: "edit", Args: "<file> [--line N] [--pane P] [--client C]", Summary: "cmd.edit", Run: runEditFile})
	register(&command{Name: "__choose", Args: "<id>", Summary: "cmd.internal", Hidden: true, Run: runChooseUI})
}

// callerPane is the pane a plugin's call is about: flag, else the plugin's
// IMUX_PANE, else the pane the caller runs in.
func callerPane(flag string) string {
	if flag != "" {
		return flag
	}
	if p := os.Getenv("IMUX_PANE"); p != "" {
		return p
	}
	return engine.PaneOfEnv()
}

// plainLine is s on one line with no control characters, at most max runes.
func plainLine(s string, max int) string {
	return clean.OneLine(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s), max)
}

// maxNotify bounds a notification's title and text.
const maxNotify = 300

// notifySystem shows m as a system notification, else in the clients'
// terminals (notifier.Send's way); tests replace it.
var notifySystem = func(ctx context.Context, cfg config.Notify, m notify.Message, clients []notify.Client) {
	n := &notify.Notifier{Command: strings.Fields(cfg.Command)}
	if _, err := n.System(ctx, m); err != nil {
		n.Terminals(clients, m)
	}
}

// runNotify is a plugin's notification (D190).
func runNotify(e *Env, args []string) error {
	fs := newFlags(e, "notify")
	title := fs.String("title", "", "its title (default: i-mux)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	text := plainLine(strings.Join(pos, " "), maxNotify)
	if text == "" {
		return &UsageError{Msg: i18n.T("cli.usage", "notify <text> [--title T]")}
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	m := notify.Message{Title: plainLine(*title, maxNotify), Body: text, Sound: cfg.Notify.Sound}
	notifyAll(context.Background(), w.T, cfg.Notify, m)
	return nil
}

// notifyAll shows m on the attached clients' status line, and as i-mux's
// notification when notifications are on (D190).
func notifyAll(ctx context.Context, t *engine.Client, cfg config.Notify, m notify.Message) {
	var clients []notify.Client
	var names []string
	out, err := t.Run(ctx,
		engine.DelimCmd("clients"), engine.Cmd{"list-clients", "-F", "#{client_tty}\t#{client_name}\t#{client_control_mode}"},
		engine.DelimCmd("term"), engine.Cmd{"show-options", "-gqv", "@imux_terminal"})
	if err == nil {
		sec := engine.Sections(out)
		program := strings.TrimSpace(sec["term"])
		for _, r := range engine.Rows(sec["clients"], 3) {
			if r[2] == "1" {
				continue // a control-mode client: no terminal, no status line
			}
			clients = append(clients, notify.Client{TTY: r[0], Program: program})
			names = append(names, r[1])
		}
	}
	say := "🔔 " + m.Body
	if m.Title != "" {
		say = "🔔 " + m.Title + ": " + m.Body
	}
	if cfg.Enabled {
		sys := m
		if sys.Title == "" {
			sys.Title = "i-mux"
		}
		notifySystem(ctx, cfg, sys, clients)
	}
	for _, c := range names {
		_, _ = t.Run(ctx, engine.Cmd{"display-message", "-c", c, engine.EscapeMessage(say)})
	}
}

// errNoChoice ends imux choose with exit 1 and no word: nothing chosen.
var errNoChoice = &ExitCodeError{Code: ExitError}

// maxChoices bounds the lines imux choose shows.
const maxChoices = 10000

// chooseTerminal shows pick on this process's terminal and returns the
// index chosen (-1: none); tests replace it, as it would draw on theirs.
var chooseTerminal = func(pick *quickpick.Pick) (int, error) {
	in, out, err := sysx.OpenTerminal()
	if err != nil {
		return -1, err
	}
	defer func() {
		_ = in.Close()
		if out != in {
			_ = out.Close()
		}
	}()
	// On the alternate screen: what the plugin showed is back after.
	_, _ = io.WriteString(out, "\x1b[?1049h")
	i, _, err := quickpick.Run(pick, in, out)
	_, _ = io.WriteString(out, "\x1b[?1049l")
	return i, err
}

// runChoose shows stdin's lines in a Quick Pick and prints the one chosen,
// exit 1 when none (D190): in the plugin's own terminal (plugin.EnvTerm),
// else in a popup on the window that shows the pane.
func runChoose(e *Env, args []string) error {
	fs := newFlags(e, "choose")
	title := fs.String("title", "", "the Quick Pick's title")
	paneF := fs.String("pane", "", "the pane whose window shows it (default: IMUX_PANE, this pane)")
	clientF := fs.String("client", "", "the client that shows it")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return &UsageError{Msg: i18n.T("cli.usage", "choose [--title T] [--pane P] [--client C] < lines")}
	}
	lines, err := readChoices(e.Stdin)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return errNoChoice
	}
	pick := &quickpick.Pick{Title: plainLine(*title, 100), Placeholder: i18n.T("choose.placeholder"), Empty: i18n.T("choose.empty")}
	if pick.Title == "" {
		pick.Title = i18n.T("choose.title")
	}
	for _, l := range lines {
		pick.Items = append(pick.Items, quickpick.Item{Label: plainLine(l, 200)})
	}
	var i int
	if os.Getenv(plugin.EnvTerm) == "1" {
		i, err = chooseTerminal(pick)
	} else {
		i, err = choosePopup(e, pick, callerPane(*paneF), *clientF)
	}
	if err != nil {
		return err
	}
	if i < 0 || i >= len(lines) {
		return errNoChoice
	}
	fmt.Fprintln(e.Stdout, lines[i])
	return nil
}

// readChoices is r's lines that hold more than spaces, maxChoices at most.
func readChoices(r io.Reader) ([]string, error) {
	var lines []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() && len(lines) < maxChoices {
		if l := strings.TrimSuffix(sc.Text(), "\r"); strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return lines, sc.Err()
}

// choosePopup shows pick in a popup on client, else on the window that
// shows pane, else on the one used last, and waits for it to close.
func choosePopup(e *Env, pick *quickpick.Pick, pane, client string) (int, error) {
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return -1, err
	}
	ctx := context.Background()
	p := &workspace.Pane{}
	if pane != "" {
		if pp, err := w.PaneTarget(ctx, pane); err == nil {
			p = pp
		}
	}
	if client == "" {
		client = w.ClientFor(ctx, p)
	}
	if client == "" {
		return -1, errors.New(i18n.T("choose.no_window"))
	}
	pick.Client, pick.Pane = client, p.ID
	i, err := w.Choose(ctx, pick)
	if errors.Is(err, workspace.ErrPopupOpen) {
		return -1, errors.New(i18n.T("choose.popup_open"))
	}
	return i, err
}

// runChooseUI is imux choose's popup: the Quick Pick it saved as id; -1
// kept as soon as it shows, then the index chosen.
func runChooseUI(e *Env, args []string) error {
	if len(args) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__choose <id>")}
	}
	pick, err := quickpick.Load(args[0])
	if err != nil {
		return err
	}
	if err := quickpick.SetChosen(args[0], -1); err != nil {
		return err
	}
	i, _, err := quickpick.Run(pick, os.Stdin, os.Stdout)
	if err != nil || i < 0 {
		return err
	}
	return quickpick.SetChosen(args[0], i)
}

// runEditFile opens a file as a click in Files does (D190), in the pane's
// project: i-mux's editor beside the pane or in the Editor tab; another
// editor in a popup, or here in a plugin's own terminal or with no pane.
func runEditFile(e *Env, args []string) error {
	fs := newFlags(e, "edit")
	line := fs.Int("line", 0, "the line to open at")
	paneF := fs.String("pane", "", "a pane of the project (default: IMUX_PANE, this pane)")
	clientF := fs.String("client", "", "the client a popup shows on")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "edit <file> [--line N] [--pane P] [--client C]")}
	}
	cwd, _ := os.Getwd()
	path := absPath(cwd, pos[0])
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return errors.New(i18n.T("edit.folder", path))
	}
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	pane := callerPane(*paneF)
	if builtinEditor(cfg) {
		return editBuiltin(e, cfg, path, editpane.Request{Line: *line}, pane, *clientF)
	}
	edit := []string{"__edit", "--line", strconv.Itoa(*line), path}
	if pane == "" || os.Getenv(plugin.EnvTerm) == "1" {
		return runEdit(e, edit[1:])
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	p, err := w.PaneTarget(ctx, pane)
	if err != nil {
		return err
	}
	client := *clientF
	if client == "" {
		client = w.ClientFor(ctx, p)
	}
	root := paneDir(ctx, w.T, p.ID)
	if root == "" {
		root = filepath.Dir(path)
	}
	return w.T.Spawn(editPopup(w.Self, client, root, edit))
}

// editPopup is the popup another editor opens a file in, as from Files: 90%
// of client's window, in the project's folder root.
func editPopup(self, client, root string, edit []string) engine.Cmd {
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	c = append(c, "-E", "-w", "90%", "-h", "90%", "-d", engine.EscapeFormat(root))
	return append(c, engine.Program(append([]string{self}, edit...)...)...)
}
