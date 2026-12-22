package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editor"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:   "__file",
		Args:   "<op> [--client C] [--pane P]",
		Hidden: true,
		Run:    runFile,
	})
}

// fileCtx is what an explorer menu's operation works on.
type fileCtx struct {
	ctx    context.Context
	w      *workspace.WS
	client string
	pane   string      // the sidebar's target pane
	path   string      // sidebar.OptFile
	root   string      // sidebar.OptFileRoot
	name   string      // sidebar.OptFileName (a prompt's answer)
	clip   string      // sidebar.OptFileClip
	cmp    string      // sidebar.OptCompare
	drop   string      // sidebar.OptFileDrop (D218)
	slot   engine.Slot // the menu's own options (D124); "" the global ones
	sys    *fileops.System
}

// runFile does what an explorer menu item asks (§9.3 "Explorer menus and
// hover"). The path comes from the options the sidebar set.
func runFile(e *Env, args []string) error {
	fs := newFlags(e, "__file")
	clientF := fs.String("client", "", "client for messages, prompts and popups")
	paneF := fs.String("pane", "", "the target pane (terminal, side, add)")
	slotF := fs.String("slot", "", "the menu's own options (D124)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__file <op>")}
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	f := &fileCtx{ctx: context.Background(), w: w, client: *clientF, pane: *paneF, sys: &fileops.System{}}
	if engine.ValidSlot(*slotF) {
		f.slot = engine.Slot(*slotF)
	}
	out, err := w.T.Run(f.ctx,
		engine.DelimCmd("file"), engine.Cmd{"show-options", "-gqv", f.slot.Name(sidebar.OptFile)},
		engine.DelimCmd("root"), engine.Cmd{"show-options", "-gqv", f.slot.Name(sidebar.OptFileRoot)},
		engine.DelimCmd("name"), engine.Cmd{"show-options", "-gqv", f.slot.Name(sidebar.OptFileName)},
		engine.DelimCmd("clip"), engine.Cmd{"show-options", "-gqv", sidebar.OptFileClip},
		engine.DelimCmd("cmp"), engine.Cmd{"show-options", "-gqv", sidebar.OptCompare},
		engine.DelimCmd("drop"), engine.Cmd{"show-options", "-gqv", f.slot.Name(sidebar.OptFileDrop)})
	if err != nil {
		return err
	}
	sec := engine.Sections(out)
	val := func(k string) string { return strings.TrimRight(sec[k], "\n") }
	f.path, f.root, f.name, f.clip, f.cmp, f.drop = val("file"), val("root"), val("name"), val("clip"), val("cmp"), sec["drop"]
	if f.path == "" || f.root == "" {
		return errors.New("no file chosen")
	}
	err = f.do(pos[0])
	if err != nil {
		f.say(i18n.T("file.failed", err.Error()))
	}
	return err
}

// isDir reports whether the menu's path is a folder.
func (f *fileCtx) isDir() bool {
	fi, err := os.Stat(f.path)
	return err == nil && fi.IsDir()
}

// dir is the folder new files and pastes go to: the path, or its folder.
func (f *fileCtx) dir() string {
	if f.isDir() {
		return f.path
	}
	return filepath.Dir(f.path)
}

func (f *fileCtx) rel(p string) string {
	r, err := filepath.Rel(f.root, p)
	if err != nil {
		return p
	}
	return r
}

func (f *fileCtx) say(msg string) { f.w.Message(f.ctx, f.client, f.pane, msg) }

// self is imux with args as a popup's or a pane's program (engine.Program).
func (f *fileCtx) self(args ...string) []string {
	return engine.Program(append([]string{f.w.Self}, args...)...)
}

// popup runs an imux command in a popup in folder dir.
func (f *fileCtx) popup(dir string, args ...string) error {
	return f.popupSized(dir, "90%", "90%", args...)
}

// popupSized is popup w wide and h high.
func (f *fileCtx) popupSized(dir, w, h string, args ...string) error {
	c := engine.Cmd{"display-popup"}
	if f.client != "" {
		c = append(c, "-c", f.client)
	}
	c = append(c, "-E", "-w", w, "-h", h, "-d", engine.EscapeFormat(dir))
	return f.w.T.Spawn(append(c, f.self(args...)...))
}

// prompt asks on the client for a name; the answer goes to OptFileName,
// then `imux __file <then>` runs.
func (f *fileCtx) prompt(label, initial, then string) error {
	c := engine.Cmd{"command-prompt"}
	if f.client != "" {
		c = append(c, "-t", f.client)
	}
	// -I is a comma-separated list (one per prompt): a name with a comma
	// would be cut, so it starts empty then.
	if initial != "" && !strings.Contains(initial, ",") {
		c = append(c, "-I", initial)
	}
	// The template turns "%1" into the answer, so no pane id goes in it
	// (%14 would become "<answer>4"); naming needs no pane.
	tpl := "set-option -g " + f.slot.Name(sidebar.OptFileName) + " \"%%%\" ; " + engine.RunShell(f.w.Self, f.again(then)...)
	_, err := f.w.T.Run(f.ctx, append(c, "-p", label, tpl))
	return err
}

// reveal makes the sidebars open the folders above p and select it.
func (f *fileCtx) reveal(p string) {
	f.signal("reveal", p)
}

func (f *fileCtx) signal(op, p string) {
	v := fmt.Sprintf("%d:%s:%s", time.Now().UnixNano(), op, p)
	_, _ = f.w.T.Run(f.ctx, engine.Cmd{"set-option", "-g", sidebar.OptReveal, v})
	sidebar.RefreshAll(f.ctx, f.w.T)
}

func (f *fileCtx) do(op string) error {
	ctx := f.ctx
	switch op {
	case "open":
		if f.builtin() {
			return editpane.Open(ctx, f.w.T, f.w.Self, f.target(), editpane.Request{Path: f.path})
		}
		return f.popup(f.root, "__edit", f.rel(f.path))
	case "view":
		return f.popup(f.root, append(f.paneArgs("__view"), f.rel(f.path))...)
	case "side":
		if f.builtin() {
			// A new editor pane beside the tab's (D138).
			return editpane.OpenSide(ctx, f.w.T, f.w.Self, f.target(), editpane.Request{Path: f.path})
		}
		// The editor in a new pane beside the target.
		c := engine.Cmd{"split-window", "-h"}
		if f.pane != "" {
			c = append(c, "-t", f.pane)
		}
		_, err := f.w.T.Run(ctx, append(append(c, "-c", engine.EscapeFormat(f.root)), f.self("__edit", f.path)...))
		return err
	case "preview":
		return webOpen(ctx, f.w, f.path, f.pane, f.client, "", false, "")
	case "preview-window":
		return webOpen(ctx, f.w, f.path, f.pane, f.client, "window", false, "")
	case "preview-tab":
		return webOpen(ctx, f.w, f.path, f.pane, f.client, "tab", false, "")
	case "vscode":
		code := editor.VSCode()
		if code == "" {
			return errors.New("VS Code not found")
		}
		return startDetached(code, "-g", f.path)
	case "add":
		return f.addToAgent()
	case "reveal":
		return f.sys.RevealFile(ctx, f.path)
	case "terminal":
		c := engine.Cmd{"split-window", "-v", "-l", "30%"}
		if f.pane != "" {
			c = append(c, "-t", f.pane)
		}
		_, err := f.w.T.Run(ctx, append(c, "-c", engine.EscapeFormat(f.dir())))
		return err
	case "find":
		return f.findIn()
	case "compare-select":
		_, err := f.w.T.Run(ctx, engine.Cmd{"set-option", "-g", sidebar.OptCompare, f.path})
		if err == nil {
			f.say(i18n.T("file.compare_selected", filepath.Base(f.path)))
		}
		return err
	case "compare":
		if f.cmp == "" {
			return errors.New("no file selected for compare")
		}
		c := engine.Cmd{"display-popup"}
		if f.client != "" {
			c = append(c, "-c", f.client)
		}
		c = append(c, "-E", "-w", "95%", "-h", "90%", "-d", engine.EscapeFormat(f.root))
		return f.w.T.Spawn(append(c, f.self("__diff", "--compare", f.cmp, f.path)...))
	case "cut", "copy":
		_, err := f.w.T.Run(ctx, engine.Cmd{"set-option", "-g", sidebar.OptFileClip, op + ":" + f.path})
		if err == nil {
			msg := i18n.T("file.copy_done", filepath.Base(f.path))
			if op == "cut" {
				msg = i18n.T("file.cut_done", filepath.Base(f.path))
			}
			f.say(msg)
		}
		return err
	case "paste":
		kind, src, ok := strings.Cut(f.clip, ":")
		if !ok || src == "" {
			return errors.New("nothing to paste")
		}
		to, err := fileops.Paste(src, f.dir(), kind == "cut")
		if err != nil {
			return err
		}
		if kind == "cut" {
			_, _ = f.w.T.Run(ctx, engine.Cmd{"set-option", "-gu", sidebar.OptFileClip})
		}
		f.reveal(to)
		return nil
	case "download":
		// Into the system's Downloads folder, shown there (D218).
		dir, err := f.sys.Downloads(ctx)
		if err != nil {
			return err
		}
		to, err := fileops.CopyInto(f.path, dir)
		if err != nil {
			return err
		}
		f.say(i18n.T("file.downloaded", filepath.Base(to), dir))
		_ = f.sys.RevealFile(ctx, to)
		return nil
	case "upload":
		paths, err := f.sys.PickFiles(ctx, i18n.T("file.upload_title", filepath.Base(f.dir())))
		if err != nil {
			return err
		}
		return f.copyIn(paths)
	case "drop":
		// Text pasted on the explorer: copied only when it is all paths
		// of files here, as a terminal pastes dropped files (D218).
		paths, ok := f.sys.DroppedPaths(ctx, f.drop)
		if !ok {
			return nil
		}
		return f.copyIn(paths)
	case "copy-path", "copy-relative-path":
		text := f.path
		if op == "copy-relative-path" {
			text = f.rel(f.path)
		}
		// The the engine buffer, sent on to the terminal's clipboard (OSC 52:
		// over SSH too), and the system clipboard.
		_, _ = f.w.T.Run(ctx, engine.Cmd{"set-buffer", "-w", "--", text})
		_ = f.sys.CopyText(ctx, text)
		f.say(i18n.T("file.copied", text))
		return nil
	case "new-file", "new-folder":
		label := "file.new_file_prompt"
		if op == "new-folder" {
			label = "file.new_folder_prompt"
		}
		return f.prompt(i18n.T(label), "", op+"-done")
	case "new-file-done", "new-folder-done":
		p, err := fileops.Create(f.dir(), f.name, op == "new-folder-done")
		if err != nil {
			return err
		}
		f.reveal(p)
		if op == "new-file-done" {
			if f.builtin() {
				return editpane.Open(ctx, f.w.T, f.w.Self, f.target(), editpane.Request{Path: p})
			}
			return f.popup(f.root, "__edit", f.rel(p))
		}
		return nil
	case "rename":
		return f.prompt(i18n.T("file.rename_prompt"), filepath.Base(f.path), "rename-done")
	case "rename-done":
		p, err := fileops.Rename(f.path, f.name)
		if err != nil {
			return err
		}
		_, _ = f.w.T.Run(ctx, engine.Cmd{"set-option", "-g", f.slot.Name(sidebar.OptFile), p})
		f.reveal(p)
		return nil
	case "delete":
		name := filepath.Base(f.path)
		m := &workspace.Menu{
			Title: i18n.T("file.delete_title", name),
			Items: []workspace.MenuItem{
				{Name: i18n.T("file.delete_text"), Disabled: true},
				workspace.Separator(),
				{Name: i18n.T("file.trash"), Key: "y", Cmd: engine.RunShell(f.w.Self, f.again("trash")...)},
				{Name: i18n.T("click.cancel"), Key: "n"},
			},
		}
		return f.w.Show(ctx, m, f.client, "")
	case "trash":
		if err := f.sys.Trash(ctx, f.path); err != nil {
			m := &workspace.Menu{
				Title: i18n.T("file.trash_failed_title"),
				Items: []workspace.MenuItem{
					{Name: i18n.T("file.trash_failed", firstLine(err.Error())), Disabled: true},
					workspace.Separator(),
					{Name: i18n.T("file.delete_permanently"), Key: "d", Cmd: engine.RunShell(f.w.Self, f.again("delete-permanently")...)},
					{Name: i18n.T("click.cancel"), Key: "n"},
				},
			}
			return f.w.Show(ctx, m, f.client, "")
		}
		f.done()
		return nil
	case "delete-permanently":
		if err := os.RemoveAll(f.path); err != nil {
			return err
		}
		f.done()
		return nil
	case "collapse":
		f.signal("collapse", f.root)
		return nil
	// The explorer title's ⋯ (D63).
	case "refresh":
		f.signal("refresh", f.root)
		return nil
	case "goto":
		return f.popupSized(f.root, "80%", "70%", f.paneArgs("__goto", "--run")...)
	case "show-hidden", "hide-hidden":
		// Saved as a Settings row is: every sidebar reads it again.
		v := "on"
		if op == "hide-hidden" {
			v = "off"
		}
		if err := setSetting("hidden_files", v); err != nil {
			return err
		}
		sidebar.RefreshAll(ctx, f.w.T)
		return nil
	}
	return &UsageError{Msg: i18n.T("cli.usage", "__file <op>")}
}

// copyIn copies paths into the menu's folder (Upload…, a drop), says how
// many and shows the last one.
func (f *fileCtx) copyIn(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	dir := f.dir()
	var last string
	for _, p := range paths {
		to, err := fileops.CopyInto(p, dir)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		last = to
	}
	where := f.rel(dir)
	if where == "." {
		where = filepath.Base(f.root)
	}
	if len(paths) == 1 {
		f.say(i18n.T("file.copied_in", filepath.Base(last), where))
	} else {
		f.say(i18n.T("file.copied_in_n", len(paths), where))
	}
	f.reveal(last)
	return nil
}

// builtin reports whether files open in i-mux's editor pane (D138): its
// editor, and a pane to find the tab by.
func (f *fileCtx) builtin() bool { return f.pane != "" && builtinEditor(f.w.Cfg) }

// target is where the editor pane is: the tab of the sidebar's target.
func (f *fileCtx) target() editpane.Target {
	return f.w.EditorTarget(f.pane, f.root, f.client)
}

// findIn shows the Search view of the target's tab with the folder to
// include and the cursor in its query box (Find in Folder…, D140): the
// request (OptSearchIn), the view, the panel open, and the tab's sidebar
// woken to take them.
func (f *fileCtx) findIn() error {
	if f.pane == "" {
		return errors.New("no pane")
	}
	v := strconv.FormatInt(time.Now().UnixNano(), 10) + " " + f.dir()
	out, err := f.w.T.Run(f.ctx,
		engine.Cmd{"set-option", "-w", "-t", f.pane, sidebar.OptSearchIn, v},
		engine.Cmd{"set-option", "-w", "-t", f.pane, sidebar.OptView, sidebar.ViewSearch},
		engine.Cmd{"set-option", "-w", "-u", "-t", f.pane, sidebar.OptClosed},
		engine.Cmd{"list-panes", "-t", f.pane, "-F", "#{" + sidebar.OptPID + "}"})
	if err != nil {
		return err
	}
	for _, l := range strings.Split(out, "\n") {
		if pid, err := strconv.Atoi(strings.TrimSpace(l)); err == nil && pid > 1 {
			_ = sysx.Wake(pid)
		}
	}
	return nil
}

// paneArgs is args with --pane for a popup whose file opens in the editor
// pane of the target's tab (D138).
func (f *fileCtx) paneArgs(args ...string) []string {
	if f.pane != "" {
		args = append(args, "--pane", f.pane)
	}
	return args
}

// again is the arguments of another __file operation for the same client.
func (f *fileCtx) again(op string) []string {
	args := append([]string{"__file", op}, f.slot.Flag()...)
	if f.client != "" {
		args = append(args, "--client", f.client)
	}
	return args
}

// done redraws the sidebars after a file went.
func (f *fileCtx) done() {
	_, _ = f.w.T.Run(f.ctx, engine.Cmd{"set-option", "-gu", sidebar.OptCompare})
	sidebar.RefreshAll(f.ctx, f.w.T)
}

// addToAgent pastes the path into the target agent, as a dropped file
// arrives, and goes to it.
func (f *fileCtx) addToAgent() error {
	if f.pane == "" {
		return errors.New("no agent")
	}
	out, err := f.w.T.Run(f.ctx, engine.Cmd{"display-message", "-p", "-t", f.pane, "#{@imux_agent}"})
	if err != nil {
		return err
	}
	agent := strings.TrimSpace(out)
	if agent == "" {
		return errors.New("no agent")
	}
	text := ImageText(session.AgentID(agent), []string{f.path})
	_, err = f.w.T.Run(f.ctx,
		engine.Cmd{"set-buffer", "-b", "imux-file", "--", text},
		engine.Cmd{"paste-buffer", "-p", "-d", "-b", "imux-file", "-t", f.pane},
		engine.Cmd{"select-pane", "-t", f.pane})
	return err
}

// startDetached starts a program without waiting for it.
func startDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
