package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/accounts"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envdialog"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/popmenu"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

const accountUsage = "account [ls | add [<name>] | use <name|main> [--pane P] [--yes] | rename <name|main> [<label>] | menu [--pane P]]"

func init() {
	register(&command{
		Name:    "account",
		Args:    "[ls | add [<name>] | use <name|main> [--pane P] [--yes] | rename <name|main> [<label>] | menu [--pane P]]",
		Summary: "cmd.account",
		Run:     runAccount,
	})
}

// runAccount manages Claude's accounts (D217): an account is an
// environment (D84), Main is Claude without one.
func runAccount(e *Env, args []string) error {
	fl := newFlags(e, "account")
	paneF := fl.String("pane", "", "the pane (default: this pane)")
	clientF := fl.String("client", "", "the client to show it on")
	yes := fl.Bool("yes", false, "use: restart the agent without asking")
	pos, err := parseFlags(fl, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", accountUsage)}
	if len(pos) == 0 {
		pos = []string{"ls"}
	}
	// account is pos[1] as an environment: "main" is Main's "".
	account := func() (string, error) {
		if len(pos) < 2 {
			return "", usage
		}
		if pos[1] == "main" {
			return "", nil
		}
		if !envfile.ValidName(pos[1]) {
			return "", &UsageError{Msg: i18n.T("env.bad_name", pos[1])}
		}
		for _, a := range accounts.Claude() {
			if a.Env == pos[1] {
				return a.Env, nil
			}
		}
		return "", errors.New(i18n.T("account.not_found", pos[1]))
	}
	terminal := func() (*os.File, *os.File, bool) {
		in, inOK := e.Stdin.(*os.File)
		out, outOK := e.Stdout.(*os.File)
		return in, out, inOK && outOK && isTerminal(in) && isTerminal(out)
	}
	switch pos[0] {
	case "ls":
		return accountList(e)
	case "rename":
		env, err := account()
		if err != nil {
			return err
		}
		label := strings.Join(pos[2:], " ")
		if len(pos) < 3 {
			in, out, ok := terminal()
			if !ok {
				return usage
			}
			if label, err = envdialog.Run(envdialog.NewLabel(accounts.Label(env)), in, out); err != nil || label == "" {
				return err
			}
		}
		if err := accounts.SetLabel(env, label); err != nil {
			return err
		}
		if w, _, err := newWorkspace(e, false); err == nil {
			w.RefreshSidebars(context.Background())
		}
		return nil
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	client := *clientF
	switch pos[0] {
	case "add":
		name := ""
		if len(pos) >= 2 {
			name = pos[1]
			if !envfile.ValidName(name) {
				return &UsageError{Msg: i18n.T("env.bad_name", name)}
			}
		} else {
			in, out, ok := terminal()
			if !ok {
				return usage
			}
			if name, err = envdialog.Run(envdialog.NewAccount(envfile.Exists), in, out); err != nil || name == "" {
				return err
			}
		}
		dir, err := accounts.Add(name)
		if err != nil {
			if errors.Is(err, accounts.ErrExists) {
				err = errors.New(i18n.T("env.new.exists", name))
			}
			w.Message(ctx, client, "", i18n.T("file.failed", err.Error()))
			return err
		}
		fmt.Fprintln(e.Stdout, dir)
		w.RefreshSidebars(ctx)
		// A Claude with the new account beside the pane: it asks for the
		// login, in the browser, as on its first start.
		pane, err := targetPane(*paneF)
		if err != nil {
			return nil // made; no pane to open it in (a terminal outside i-mux)
		}
		p, err := w.PaneTarget(ctx, pane)
		if err != nil {
			return nil
		}
		if _, err := w.Split(ctx, p.ID, session.Claude, p.CWD, true, false, name); err != nil {
			w.Message(ctx, client, p.ID, workspace.SwitchError(session.Claude, err))
			return err
		}
		w.Message(ctx, client, p.ID, i18n.T("account.added", accounts.Label(name)))
		return nil
	case "use":
		env, err := account()
		if err != nil {
			return err
		}
		return applyEnvTo(e, w, cfg, env, *paneF, client, *yes)
	case "menu":
		pane, err := targetPane(*paneF)
		if err != nil {
			return err
		}
		p, err := w.PaneTarget(ctx, pane)
		if err != nil {
			return err
		}
		return w.Show(ctx, w.AccountMenu(ctx, p, client, time.Now()), client, p.ID)
	case "dialog", "rename-dialog":
		// Add account… and Rename… in a popup, as the Env view's + (T89.7).
		argv := []string{w.Self, "account", "add"}
		if pos[0] == "rename-dialog" {
			env, err := account()
			if err != nil {
				return err
			}
			argv = []string{w.Self, "account", "rename", workspace.AccountName(env)}
		}
		if *paneF != "" {
			argv = append(argv, "--pane", *paneF)
		}
		if client != "" {
			argv = append(argv, "--client", client)
		}
		cw, ch := 80, 24
		if client != "" {
			if out, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-c", client, "#{client_width}\t#{client_height}"}); err == nil {
				_, _ = fmt.Sscanf(strings.TrimSpace(out), "%d\t%d", &cw, &ch)
			}
		}
		return popmenu.Popup(ctx, w.T, client, "", min(cw, dialogW), min(ch, 16), "C", "C", argv)
	}
	return usage
}

// accountList prints Claude's accounts: the name `imux account use` takes,
// the account's name and its use; never a variable's value.
func accountList(e *Env) error {
	now := time.Now()
	for _, a := range accounts.Claude() {
		line := workspace.AccountName(a.Env) + "\t" + a.Label
		if u := accounts.UseOf(a.Env, now); u.Known {
			line += "\t" + strconv.Itoa(int(u.Percent+0.5)) + "%"
		}
		fmt.Fprintln(e.Stdout, line)
	}
	return nil
}
