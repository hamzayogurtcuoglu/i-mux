package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/skilldialog"
	"github.com/hamzayogurtcuoglu/i-mux/internal/skills"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:   "__skill",
		Args:   "<op> [--client C] [--agent A | --here] [--template]",
		Hidden: true,
		Run:    runSkill,
	})
}

// The New skill dialog's popup: at most this big, inside the client.
const (
	dialogW = 78
	dialogH = 22
)

// skillCtx is what a Skills view action or menu item works on.
type skillCtx struct {
	ctx      context.Context
	e        *Env
	w        *workspace.WS
	client   string
	dir      string      // sidebar.OptSkill (the skill's folder, absolute)
	root     string      // sidebar.OptSkillRoot (the project root)
	pane     string      // sidebar.OptSkillPane (the target agent pane)
	text     string      // sidebar.OptSkillText (what the dialog was told)
	agent    string      // --agent: who writes the skill in a new pane
	here     bool        // --here: the target pane's agent writes it
	template bool        // --template: the dialog opens at the blank template
	slot     engine.Slot // the menu's own options (D124); "" the global ones
	sys      *fileops.System
}

// runSkill runs an operation of the Skills view (§9.3 "Skills"). The skill's
// folder, the project root and the target pane come from the options the
// sidebar set before opening the menu or the dialog.
func runSkill(e *Env, args []string) error {
	fs := newFlags(e, "__skill")
	clientF := fs.String("client", "", "client for messages, prompts and popups")
	agentF := fs.String("agent", "", "write: the agent that writes the skill in a new pane")
	hereF := fs.Bool("here", false, "write: the target pane's agent writes the skill")
	templateF := fs.Bool("template", false, "dialog: open at the blank template's name")
	// A confirmation's command names its skill itself: the options are the
	// whole server's, and another menu may set them meanwhile.
	dirF := fs.String("dir", "", "the skill's folder (instead of @imux_skill)")
	rootF := fs.String("root", "", "the project root (instead of @imux_skill_root)")
	slotF := fs.String("slot", "", "the menu's own options (D124)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__skill <op>")}
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	s := &skillCtx{ctx: context.Background(), e: e, w: w, client: *clientF, agent: *agentF, here: *hereF, template: *templateF, sys: &fileops.System{}}
	if engine.ValidSlot(*slotF) {
		s.slot = engine.Slot(*slotF)
	}
	out, err := w.T.Run(s.ctx,
		engine.DelimCmd("dir"), engine.Cmd{"show-options", "-gqv", s.slot.Name(sidebar.OptSkill)},
		engine.DelimCmd("root"), engine.Cmd{"show-options", "-gqv", s.slot.Name(sidebar.OptSkillRoot)},
		engine.DelimCmd("pane"), engine.Cmd{"show-options", "-gqv", s.slot.Name(sidebar.OptSkillPane)},
		engine.DelimCmd("text"), engine.Cmd{"show-options", "-gqv", s.slot.Name(sidebar.OptSkillText)})
	if err != nil {
		return err
	}
	sec := engine.Sections(out)
	val := func(k string) string { return strings.TrimRight(sec[k], "\n") }
	s.dir, s.root, s.pane, s.text = val("dir"), val("root"), val("pane"), val("text")
	if *dirF != "" {
		s.dir = *dirF
	}
	if *rootF != "" {
		s.root = *rootF
	}
	if s.root == "" {
		s.say(i18n.T("file.failed", "no project chosen"))
		return errors.New("no project chosen")
	}
	err = s.do(pos[0])
	if err != nil {
		s.say(i18n.T("file.failed", err.Error()))
	}
	return err
}

func (s *skillCtx) say(msg string) { s.w.Message(s.ctx, s.client, s.pane, msg) }

func (s *skillCtx) again(op string) []string {
	args := append([]string{"__skill", op}, s.slot.Flag()...)
	if s.client != "" {
		args = append(args, "--client", s.client)
	}
	return args
}

// named is again with this skill's folder and project root in the
// arguments: what a confirmation acts on is the skill it asked about.
func (s *skillCtx) named(op string) []string {
	// UICommand joins its words for sh: the paths are quoted (a space).
	return append(s.again(op), "--dir", engine.ShQuote(s.dir), "--root", engine.ShQuote(s.root))
}

func (s *skillCtx) rel(p string) string {
	if r, err := filepath.Rel(s.root, p); err == nil {
		return r
	}
	return p
}

// popup runs an imux command in a popup in the project root.
func (s *skillCtx) popup(args ...string) error {
	c := engine.Cmd{"display-popup"}
	if s.client != "" {
		c = append(c, "-c", s.client)
	}
	c = append(c, "-E", "-w", "90%", "-h", "90%", "-d", engine.EscapeFormat(s.root))
	return s.w.T.Spawn(append(c, engine.Program(append([]string{s.w.Self}, args...)...)...))
}

// dialog opens the New skill dialog (`__skill new`) in a popup sized to the
// client, in the project root.
func (s *skillCtx) dialog() error {
	w, h := "80%", "70%"
	if s.client != "" {
		out, err := s.w.T.Run(s.ctx, engine.Cmd{"display-message", "-p", "-c", s.client, "#{client_width}\t#{client_height}"})
		if f := strings.Split(strings.TrimSpace(out), "\t"); err == nil && len(f) == 2 {
			cw, _ := strconv.Atoi(f[0])
			ch, _ := strconv.Atoi(f[1])
			if cw > 0 && ch > 0 {
				w, h = strconv.Itoa(min(cw, dialogW)), strconv.Itoa(min(ch, dialogH))
			}
		}
	}
	args := append([]string{s.w.Self}, s.again("new")...)
	if s.template {
		args = append(args, "--template")
	}
	c := engine.Cmd{"display-popup"}
	if s.client != "" {
		c = append(c, "-c", s.client)
	}
	c = append(c, "-E", "-w", w, "-h", h, "-d", engine.EscapeFormat(s.root))
	return s.w.T.Spawn(append(c, engine.Program(args...)...))
}

// newSkill runs the New skill dialog on this terminal (the popup) and acts
// on its answer: a template is created and edited right here; an agent's
// answer goes to `__skill write`, which the engine runs once the popup is closed.
func (s *skillCtx) newSkill() error {
	ctx := s.ctx
	var cur session.AgentID
	if p, err := s.agentPane(); err == nil {
		cur = p.Agent
	}
	var agents []skilldialog.Agent
	for _, a := range agent.Ordered(s.w.Cfg) {
		agents = append(agents, skilldialog.Agent{ID: a.ID, Name: a.Short, Key: a.Key, Installed: s.w.Installed(a.ID), Limited: s.w.LimitedUntil(a.ID)})
	}
	m := skilldialog.New(skilldialog.Options{
		Agents: agents, Current: cur, Template: s.template,
		Exists: func(name string) bool { return skills.Exists(s.root, name) },
	})
	res, err := skilldialog.Run(m, os.Stdin, os.Stdout)
	if err != nil {
		return err
	}
	switch res.Kind {
	case skilldialog.Template:
		p, err := skills.Create(s.root, res.Text, "")
		if errors.Is(err, skills.ErrExists) {
			s.say(i18n.T("skills.exists", res.Text))
			return nil
		}
		if err != nil {
			return err
		}
		_, _ = s.w.T.Run(ctx, engine.Cmd{"set-option", "-g", s.slot.Name(sidebar.OptSkill), filepath.Dir(p)})
		sidebar.RefreshAll(ctx, s.w.T)
		return runEdit(s.e, []string{s.rel(p)})
	case skilldialog.NewPane, skilldialog.Here:
		args := s.again("write")
		if res.Kind == skilldialog.Here {
			args = append(args, "--here")
		} else {
			args = append(args, "--agent", string(res.Agent))
		}
		_, err := s.w.T.Run(ctx,
			engine.Cmd{"set-option", "-g", s.slot.Name(sidebar.OptSkillText), res.Text},
			engine.Cmd{"run-shell", "-b", engine.UICommand(s.w.Self, args...)})
		return err
	}
	return nil
}

// write has an agent write a new skill: i-mux's guide, then what the dialog
// was told. --here sends it to the target pane's agent; --agent opens that
// agent beside the target pane (or in the "No agents" pane), named for it.
func (s *skillCtx) write() error {
	ctx := s.ctx
	prompt := skills.WritePrompt(s.root, s.text, i18n.T("skills.language"))
	if s.here {
		p, err := s.agentPane()
		if err != nil {
			s.say(i18n.T("skills.no_agent"))
			return nil
		}
		if err := s.w.Paste(ctx, p.ID, prompt, true); err != nil {
			return err
		}
		_, _ = s.w.T.Run(ctx, engine.Cmd{"select-pane", "-t", p.ID})
		s.say(i18n.T("skills.writing", session.ShortName(p.Agent)))
		return nil
	}
	id, err := parseAgentFlag("agent", s.agent)
	if err != nil || id == "" {
		return &UsageError{Msg: i18n.T("cli.usage", "__skill write --agent <agent> | --here")}
	}
	if s.pane == "" {
		return errors.New("no pane chosen")
	}
	p, err := s.w.PaneTarget(ctx, s.pane)
	if err != nil {
		return err
	}
	if _, err := s.w.StartPrompt(ctx, p, id, prompt, i18n.T("skills.pane_name")); err != nil {
		s.say(workspace.SwitchError(id, err))
		return nil
	}
	s.say(i18n.T("skills.writing_new", session.ShortName(id)))
	return nil
}

// agentPane returns the target pane when it runs a live agent.
func (s *skillCtx) agentPane() (*workspace.Pane, error) {
	if s.pane == "" {
		return nil, errors.New("no agent")
	}
	p, err := s.w.PaneTarget(s.ctx, s.pane)
	if err != nil {
		return nil, err
	}
	if p.Agent == "" || p.Dead {
		return nil, errors.New("no agent")
	}
	return p, nil
}

func (s *skillCtx) file() string { return filepath.Join(s.dir, skills.File) }

func (s *skillCtx) do(op string) error {
	ctx := s.ctx
	switch op {
	case "dialog":
		return s.dialog()
	case "new":
		return s.newSkill()
	case "write":
		return s.write()
	}
	if s.dir == "" {
		return errors.New("no skill chosen")
	}
	switch op {
	case "open":
		return s.popup("__edit", s.rel(s.file()))
	case "view":
		return s.popup("__view", s.rel(s.file()))
	case "add":
		p, err := s.agentPane()
		if err != nil {
			s.say(i18n.T("skills.no_agent"))
			return nil
		}
		text := ImageText(p.Agent, []string{s.file()})
		_, err = s.w.T.Run(ctx,
			engine.Cmd{"set-buffer", "-b", "imux-skill", "--", text},
			engine.Cmd{"paste-buffer", "-p", "-d", "-b", "imux-skill", "-t", p.ID},
			engine.Cmd{"select-pane", "-t", p.ID})
		return err
	case "improve":
		p, err := s.agentPane()
		if err != nil {
			s.say(i18n.T("skills.no_agent"))
			return nil
		}
		if err := s.w.Paste(ctx, p.ID, skills.ImprovePrompt(s.file()), true); err != nil {
			return err
		}
		_, _ = s.w.T.Run(ctx, engine.Cmd{"select-pane", "-t", p.ID})
		s.say(i18n.T("skills.improving", session.ShortName(p.Agent)))
		return nil
	case "share":
		dst, err := skills.Share(s.root, s.dir)
		if errors.Is(err, skills.ErrExists) {
			s.say(i18n.T("skills.exists", filepath.Base(s.dir)))
			return nil
		}
		if err != nil {
			return err
		}
		// Its schedule (Jobs) goes with it: the id is the file's.
		if err := auto.Move(s.root, s.file(), filepath.Join(dst, skills.File)); err != nil {
			s.say(i18n.T("file.failed", err.Error()))
		}
		_, _ = s.w.T.Run(ctx, engine.Cmd{"set-option", "-g", s.slot.Name(sidebar.OptSkill), dst})
		sidebar.RefreshAll(ctx, s.w.T)
		s.say(i18n.T("skills.shared", filepath.Base(dst)))
		return nil
	case "delete":
		name := filepath.Base(s.dir)
		m := &workspace.Menu{
			Title: i18n.T("file.delete_title", name),
			Items: []workspace.MenuItem{
				{Name: i18n.T("file.delete_text"), Disabled: true},
				workspace.Separator(),
				{Name: i18n.T("file.trash"), Key: "y", Cmd: engine.RunShell(s.w.Self, s.named("trash")...)},
				{Name: i18n.T("click.cancel"), Key: "n"},
			},
		}
		return s.w.Show(ctx, m, s.client, "")
	case "trash":
		// The links are found while the folder is there, and taken away
		// after it went: the Jobs view's refresh links a skill whose link
		// is missing, so taking them first could leave one to nothing (D129).
		links := skills.Links(s.root, s.dir)
		if err := s.sys.Trash(ctx, s.dir); err != nil {
			m := &workspace.Menu{
				Title: i18n.T("file.trash_failed_title"),
				Items: []workspace.MenuItem{
					{Name: i18n.T("file.trash_failed", firstLine(err.Error())), Disabled: true},
					workspace.Separator(),
					{Name: i18n.T("file.delete_permanently"), Key: "d", Cmd: engine.RunShell(s.w.Self, s.named("delete-permanently")...)},
					{Name: i18n.T("click.cancel"), Key: "n"},
				},
			}
			return s.w.Show(ctx, m, s.client, "")
		}
		removeAll(links)
		sidebar.RefreshAll(ctx, s.w.T)
		return nil
	case "delete-permanently":
		links := skills.Links(s.root, s.dir)
		if err := os.RemoveAll(s.dir); err != nil {
			return err
		}
		removeAll(links)
		sidebar.RefreshAll(ctx, s.w.T)
		return nil
	}
	return &UsageError{Msg: i18n.T("cli.usage", "__skill <op>")}
}

// removeAll removes the files at paths, as far as it can.
func removeAll(paths []string) {
	for _, p := range paths {
		_ = os.Remove(p)
	}
}
