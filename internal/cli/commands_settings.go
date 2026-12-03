package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"

	"github.com/hamzayogurtcuoglu/i-mux/internal/completion"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

func init() {
	register(&command{
		Name:    "settings",
		Summary: "cmd.settings",
		Args:    "[--pane P]",
		Run:     runSettingsOpen,
	})
	register(&command{
		Name:   "__settings",
		Args:   "set <key> <value> | menu [row] | edit  [--pane P] [--client C]",
		Hidden: true,
		Run:    runSettings,
	})
	register(&command{
		Name:   "__completion",
		Args:   "setup [--yes] | signin",
		Hidden: true,
		Run:    runCompletion,
	})
}

// settingKey is where a Settings row is kept in config.toml and which
// values it takes.
type settingKey struct {
	section, key string
	allowed      []string
	quote        bool
}

var settingKeys = map[string]settingKey{
	"icons":         {"workspace", "icons", []string{"auto", "nerd", "emoji"}, true},
	"on_arrival":    {"handoff", "on_arrival", []string{"wait", "continue"}, true},
	"on_limit":      {"", "on_limit", []string{"ask", "auto", "off"}, true},
	"on_permission": {"", "on_permission", []string{"wait", "approve"}, true}, // Auto-approve (D112)
	"editor_open":   {"", "editor_open", []string{"beside", "tab"}, true},     // where files open (D143)
	"completion":    {"completion", "enabled", []string{"on", "off"}, false},
	"notify":        {"notify", "enabled", []string{"on", "off"}, false},
	"notify_sound":  {"notify", "sound", []string{"on", "off"}, false},
	"paste_images":  {"paste", "images", []string{"on", "off"}, false},
	"hidden_files":  {"explorer", "show_hidden", []string{"on", "off"}, false}, // the explorer's ⋯ (D63)
	"theme_auto":    {"theme", "auto_switch", []string{"on", "off"}, false},    // follow the terminal's light/dark (D68)
	"hooks":         {"hooks", "enabled", []string{"on", "off"}, false},        // agents' states from their hooks (D71)
}

// runSettingsOpen opens the Settings menu on the client showing this pane
// (`imux settings`, ⚙ on the rail).
func runSettingsOpen(e *Env, args []string) error {
	fs := newFlags(e, "settings")
	paneF := fs.String("pane", "", "pane whose client shows the menu (default: this pane)")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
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
	return w.Show(ctx, w.SettingsMenu(p.ID, w.ClientFor(ctx, p)), w.ClientFor(ctx, p), p.ID)
}

// runSettings changes one setting and opens the menu again, shows a menu,
// or edits the config file (in a popup).
func runSettings(e *Env, args []string) error {
	fs := newFlags(e, "__settings")
	paneF := fs.String("pane", "", "pane the menu is shown for")
	clientF := fs.String("client", "", "client that shows it")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", "__settings set <key> <value> | menu [<row>] | edit")}
	if len(pos) == 0 {
		return usage
	}
	ctx := context.Background()
	switch pos[0] {
	case "set":
		if len(pos) != 3 {
			return usage
		}
		if err := setSetting(pos[1], pos[2]); err != nil {
			w, _, werr := newWorkspace(e, false)
			if werr == nil {
				w.Message(ctx, *clientF, *paneF, i18n.T("settings.failed", err.Error()))
			}
			return err
		}
		if pos[1] == "theme" || pos[1] == "theme_auto" {
			// The engine's colors at once (D68); the sidebars below, the popups
			// when they start.
			if w, cfg, err := newWorkspace(e, false); err == nil {
				_ = w.ApplyTheme(ctx, w.Palette(ctx))
				_ = cfg
			}
		}
		sidebar.RefreshAll(ctx, engine.New(paths.EngineConf()))
		return showSettings(e, *paneF, *clientF, "")
	case "menu":
		which := ""
		if len(pos) > 1 {
			which = pos[1]
		}
		return showSettings(e, *paneF, *clientF, which)
	case "edit":
		if _, err := os.Stat(paths.Config()); errors.Is(err, os.ErrNotExist) {
			if err := paths.Ensure(); err != nil {
				return err
			}
			if err := config.WriteTemplate(paths.Config(), false); err != nil {
				return err
			}
		}
		return editConfig(e, *paneF, *clientF)
	}
	return usage
}

// setSetting writes one Settings row's value into config.toml.
func setSetting(name, value string) error {
	switch name {
	case "editor":
		return setEditor(value)
	case "theme":
		return setTheme(value)
	case "notifications":
		return setNotifications(value)
	}
	k, ok := settingKeys[name]
	if !ok {
		return fmt.Errorf("unknown setting %q", name)
	}
	allowed := false
	for _, a := range k.allowed {
		allowed = allowed || a == value
	}
	if !allowed {
		return fmt.Errorf("%s: invalid value %q", name, value)
	}
	v := config.Str(value)
	if !k.quote {
		v = config.Bool(value == "on")
	}
	if err := paths.Ensure(); err != nil {
		return err
	}
	return config.Set(paths.Config(), k.section, k.key, v)
}

// setNotifications saves the Notifications row's choice (D93): sound (on,
// with sound), silent (on, no sound) or off.
func setNotifications(value string) error {
	on, sound := true, true
	switch value {
	case "sound":
	case "silent":
		sound = false
	case "off":
		on = false
	default:
		return fmt.Errorf("notifications: invalid value %q", value)
	}
	if err := paths.Ensure(); err != nil {
		return err
	}
	if err := config.Set(paths.Config(), "notify", "enabled", config.Bool(on)); err != nil {
		return err
	}
	if !on {
		return nil // the sound is kept for when they are turned on again
	}
	return config.Set(paths.Config(), "notify", "sound", config.Bool(sound))
}

// setEditor saves the Editor row's choice (D50): copilot turns AI
// completion on (its setup ran first); any other sets `editor` ("" for
// auto) and turns AI completion off.
func setEditor(value string) error {
	switch value {
	case "auto", "imux", "micro", "nano", "vim", "nvim", "copilot":
	default:
		return fmt.Errorf("editor: invalid value %q", value)
	}
	if err := paths.Ensure(); err != nil {
		return err
	}
	if value == "copilot" {
		return config.Set(paths.Config(), "completion", "enabled", config.Bool(true))
	}
	ed := value
	if value == "auto" || value == "imux" {
		ed = "" // i-mux's own, the default (D138)
	}
	if err := config.Set(paths.Config(), "", "editor", config.Str(ed)); err != nil {
		return err
	}
	return config.Set(paths.Config(), "completion", "enabled", config.Bool(false))
}

// showSettings shows the Settings menu (or a submenu) with a fresh config.
func showSettings(e *Env, pane, client, which string) error {
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	m := w.SettingsMenu(pane, client)
	if sub := w.SettingMenu(which, pane, client); sub != nil {
		m = sub
	}
	return w.Show(context.Background(), m, client, pane)
}

// runCompletion sets up AI completion in the editor or signs in to GitHub
// Copilot (D30). Both run in a popup: they talk to the user.
func runCompletion(e *Env, args []string) error {
	fs := newFlags(e, "__completion")
	yes := fs.Bool("yes", false, "answer yes to every question")
	_ = fs.String("pane", "", "pane the Settings menu was shown for")
	_ = fs.String("client", "", "client that showed it")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__completion setup|signin")}
	}
	in := bufio.NewReader(os.Stdin)
	done := func() {
		if !*yes {
			fmt.Fprint(e.Stdout, "\n"+i18n.T("completion.press_enter"))
			_, _ = in.ReadString('\n')
		}
	}
	run := func(name string, a ...string) error {
		cmd := exec.Command(name, a...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, e.Stdout, e.Stderr
		return cmd.Run()
	}
	switch pos[0] {
	case "setup":
		fmt.Fprintln(e.Stdout, i18n.T("completion.setting_up")+"\n")
		brew, _ := exec.LookPath("brew")
		s := &completion.Setup{Out: e.Stdout, In: in, Yes: *yes, Run: run, Brew: brew}
		if err := s.Do(); err != nil {
			fmt.Fprintln(e.Stdout, "\n"+i18n.T("completion.failed", err.Error()))
			done()
			return err
		}
		if err := paths.Ensure(); err != nil {
			return err
		}
		if err := config.Set(paths.Config(), "completion", "enabled", config.Bool(true)); err != nil {
			fmt.Fprintln(e.Stdout, i18n.T("settings.failed", err.Error()))
			done()
			return err
		}
		sidebar.RefreshAll(context.Background(), engine.New(paths.EngineConf()))
		fmt.Fprintln(e.Stdout, "\n"+i18n.T("completion.ready"))
		if !*yes && s.Ask("\n"+i18n.T("completion.signin_now")) {
			return signIn(e, run, done)
		}
		done()
		return nil
	case "signin":
		return signIn(e, run, done)
	}
	return &UsageError{Msg: i18n.T("cli.usage", "__completion setup|signin")}
}

// signIn opens Neovim in the profile on `:Copilot setup` (a GitHub device
// code; one time).
func signIn(e *Env, run func(string, ...string) error, done func()) error {
	nvim := completion.Nvim()
	if nvim == "" || !completion.Ready() {
		fmt.Fprintln(e.Stdout, i18n.T("completion.not_ready"))
		done()
		return completion.ErrNotReady
	}
	fmt.Fprintln(e.Stdout, i18n.T("completion.signin_help"))
	if err := os.Setenv("NVIM_APPNAME", completion.AppName); err != nil {
		return err
	}
	err := run(nvim, "+Copilot setup")
	done()
	return err
}

// setTheme saves the Theme row's choice (D68): the theme, and no more
// following the terminal's light/dark, as a manual choice does.
func setTheme(name string) error {
	n, ok := theme.Canonical(name)
	if !ok {
		return fmt.Errorf("theme: unknown theme %q", name)
	}
	if err := paths.Ensure(); err != nil {
		return err
	}
	if err := config.Set(paths.Config(), "theme", "name", config.Str(n)); err != nil {
		return err
	}
	return config.Set(paths.Config(), "theme", "auto_switch", config.Bool(false))
}

// editConfig opens config.toml (Settings → Config file): in the editor pane
// of pane's tab with i-mux's editor (D138), else in a popup with the
// editor chosen; from a terminal, here.
func editConfig(e *Env, pane, client string) error {
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	if pane == "" || isTerminal(os.Stdin) {
		return runEdit(e, []string{paths.Config()})
	}
	if builtinEditor(cfg) {
		return editBuiltin(e, cfg, paths.Config(), editpane.Request{}, pane, client)
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	return w.T.Spawn(append(append(c, "-E", "-w", "90%", "-h", "90%"), engine.Program(w.Self, "__edit", paths.Config())...))
}
