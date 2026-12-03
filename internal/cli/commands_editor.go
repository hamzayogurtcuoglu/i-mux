package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editor"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

func init() {
	register(&command{
		Name:    "editor",
		Summary: "cmd.editor",
		Args:    "[install [--yes] | use imux|micro|nano|vim|nvim]",
		Run:     runEditor,
	})
}

// runEditor says which editor files open in; `install` gets micro.
func runEditor(e *Env, args []string) error {
	fs := newFlags(e, "editor")
	yes := fs.Bool("yes", false, "get micro without asking")
	popup := fs.Bool("popup", false, "wait for Enter before closing (Settings)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	install := len(pos) == 1 && pos[0] == "install"
	use := len(pos) == 2 && pos[0] == "use"
	if len(pos) > 0 && !install && !use {
		return &UsageError{Msg: i18n.T("cli.usage", "editor [install [--yes] | use imux|micro|nano|vim|nvim]")}
	}
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	if in, ok := e.Stdin.(*os.File); *popup && ok {
		defer func() {
			fmt.Fprint(e.Stdout, "\n"+i18n.T("font.close"))
			_, _ = bufio.NewReader(in).ReadString('\n')
		}()
	}
	if install {
		return getMicro(e, *yes)
	}
	if use {
		return useEditor(e, pos[1])
	}
	if builtinEditor(cfg) {
		fmt.Fprintln(e.Stdout, i18n.T("editor.builtin"))
		return nil
	}
	argv, _ := editorCmd(cfg, "", 0)
	if argv == nil {
		fmt.Fprintln(e.Stdout, i18n.T("editor.none"))
	} else {
		fmt.Fprintln(e.Stdout, i18n.T("editor.status", strings.Join(argv[:len(argv)-1], " ")))
	}
	return nil
}

// getMicro gets micro into ~/.imux/tools: it says what and where, asks
// unless yes, then downloads it with its progress.
func getMicro(e *Env, yes bool) error {
	if m := editor.OurMicro(); m != "" {
		fmt.Fprintln(e.Stdout, i18n.T("editor.already", paths.Shorten(m)))
		return nil
	}
	fmt.Fprintln(e.Stdout, i18n.T("editor.intro", editor.MicroVersion))
	fmt.Fprintln(e.Stdout, i18n.T("editor.plan", editor.MicroMB, paths.Shorten(editor.MicroDir())))
	if !yes {
		in, _ := e.Stdin.(*os.File)
		if in == nil || !isTerminal(in) {
			fmt.Fprintln(e.Stdout, i18n.T("editor.no_terminal"))
			return nil
		}
		if !askYes(e, in, i18n.T("editor.ask_install")) {
			fmt.Fprintln(e.Stdout, i18n.T("font.skipped"))
			return nil
		}
	}
	fmt.Fprintln(e.Stdout)
	out, _ := e.Stdout.(*os.File)
	if err := editor.InstallMicro(context.Background(), e.Stdout, out != nil && isTerminal(out)); err != nil {
		return fmt.Errorf("%s: %w", i18n.T("editor.failed"), err)
	}
	fmt.Fprintln(e.Stdout, "\n"+i18n.T("editor.installed", editor.MicroVersion, paths.Shorten(editor.MicroDir())))
	return nil
}

// askYes asks q; Enter or y is a yes, no input at all a no.
func askYes(e *Env, in io.Reader, q string) bool {
	fmt.Fprint(e.Stdout, q)
	line, err := bufio.NewReader(in).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	if err != nil && a == "" {
		fmt.Fprintln(e.Stdout)
		return false
	}
	switch a {
	case "", "y", "yes", "e", "evet":
		return true
	}
	return false
}

// useEditor makes files open in name (Settings → Editor, D50): i-mux's
// own (imux, or auto: D138); micro, got first when missing; nano, Vim
// (D151) or Neovim, installed with apt-get or Homebrew when missing and the
// user says so, else it says how.
func useEditor(e *Env, name string) error {
	switch name {
	case "micro":
		if !editor.HasMicro() {
			if err := getMicro(e, true); err != nil {
				return err
			}
		}
	case "nano", "vim", "nvim":
		bin, pkg := name, name
		if name == "nvim" {
			pkg = "neovim"
		}
		if _, err := editor.LookPath(bin); err != nil && !installPackage(e, pkg) {
			fmt.Fprintln(e.Stdout, i18n.T("editor.missing", pkg))
			return nil
		}
	case "auto", "imux":
	default:
		return &UsageError{Msg: i18n.T("cli.usage", "editor use imux|micro|nano|vim|nvim")}
	}
	if err := setEditor(name); err != nil {
		return err
	}
	if cfg, _, err := config.Load(paths.Config()); err == nil {
		if builtinEditor(cfg) {
			fmt.Fprintln(e.Stdout, "\n"+i18n.T("editor.builtin"))
		} else if argv, _ := editorCmd(cfg, "", 0); argv != nil {
			fmt.Fprintln(e.Stdout, "\n"+i18n.T("editor.now", filepath.Base(argv[0])))
		}
	}
	return nil
}

// installPackage offers to install pkg with apt-get (sudo) or Homebrew and
// reports whether it did.
func installPackage(e *Env, pkg string) bool {
	in, _ := e.Stdin.(*os.File)
	if in == nil || !isTerminal(in) {
		return false
	}
	var argv []string
	switch {
	case lookPath("apt-get"):
		argv = []string{"sudo", "apt-get", "install", "-y", pkg}
		if os.Geteuid() == 0 {
			argv = argv[1:]
		}
	case lookPath("brew"):
		argv = []string{"brew", "install", pkg}
	default:
		return false
	}
	fmt.Fprintln(e.Stdout, i18n.T("editor.install_cmd", pkg, strings.Join(argv, " ")))
	if !askYes(e, in, i18n.T("editor.install_ask")) {
		return false
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = in, e.Stdout, e.Stderr
	return c.Run() == nil
}

func lookPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
